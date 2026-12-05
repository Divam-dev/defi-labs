package main

import (
	"context"
	"log"
	"math/rand"
	"sync"
	"time"

	"google.golang.org/grpc"
	pb "raft-node/proto"
)

type State int

const (
	Follower State = iota
	Candidate
	Leader
)

func (s State) String() string {
	switch s {
	case Follower:
		return "Follower"
	case Candidate:
		return "Candidate"
	case Leader:
		return "Leader"
	default:
		return "Unknown"
	}
}

type peerClient struct {
	addr   string
	conn   *grpc.ClientConn
	client pb.RaftNodeClient
}

type RaftNode struct {
	pb.UnimplementedRaftNodeServer
	mu sync.Mutex

	id    string
	peers []*peerClient

	currentTerm int32
	votedFor    string
	leaderID    string
	entries     []string

	state           State
	electionReset   time.Time
	heartbeatsSeen  int
	lastElectionLog time.Time
}

func (rn *RaftNode) resetElectionTimer() time.Duration {
	timeout := time.Duration(250+rand.Intn(250)) * time.Millisecond
	rn.electionReset = time.Now()
	return timeout
}

func (rn *RaftNode) becomeFollower(term int32) {
	rn.state = Follower
	rn.currentTerm = term
	rn.votedFor = ""
	rn.leaderID = ""
	rn.electionReset = time.Now()
}

func (rn *RaftNode) runElectionTimer() {
	rn.mu.Lock()
	timeout := rn.resetElectionTimer()
	rn.mu.Unlock()

	for {
		time.Sleep(10 * time.Millisecond)
		rn.mu.Lock()
		if rn.state == Leader {
			rn.mu.Unlock()
			continue
		}
		if time.Since(rn.electionReset) >= timeout {
			rn.startElection()
			timeout = rn.resetElectionTimer()
		}
		rn.mu.Unlock()
	}
}

func (rn *RaftNode) startElection() {
	rn.state = Candidate
	rn.currentTerm++
	rn.votedFor = rn.id
	rn.leaderID = ""

	savedTerm := rn.currentTerm
	lastLogIdx := int32(len(rn.entries))
	votes := 1
	majority := (len(rn.peers)+1)/2 + 1

	if time.Since(rn.lastElectionLog) >= 1500*time.Millisecond {
		rn.lastElectionLog = time.Now()
		log.Printf("[%s] Election timeout -> Candidate (term %d)", rn.id, savedTerm)
	}

	if votes >= majority {
		rn.becomeLeader()
		return
	}

	req := &pb.VoteRequest{
		Term:         savedTerm,
		CandidateId:  rn.id,
		LastLogIndex: lastLogIdx,
	}

	for _, p := range rn.peers {
		go func(peer *peerClient) {
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
			defer cancel()

			resp, err := peer.client.RequestVote(ctx, req)
			if err != nil {
				return
			}

			rn.mu.Lock()
			defer rn.mu.Unlock()

			if resp.Term > rn.currentTerm {
				rn.becomeFollower(resp.Term)
				log.Printf("[%s] Higher term %d from peer -> Follower", rn.id, resp.Term)
				return
			}
			if rn.state != Candidate || rn.currentTerm != savedTerm {
				return
			}
			if resp.VoteGranted {
				votes++
				log.Printf("[%s] Vote granted for term %d (%d/%d)", rn.id, savedTerm, votes, majority)
				if votes >= majority {
					rn.becomeLeader()
				}
			}
		}(p)
	}
}

func (rn *RaftNode) becomeLeader() {
	rn.state = Leader
	rn.leaderID = rn.id
	term := rn.currentTerm
	log.Printf("[%s] Elected LEADER for term %d! Sending heartbeats every 50ms", rn.id, term)
	go rn.runHeartbeats(term)
}

func (rn *RaftNode) runHeartbeats(term int32) {
	sendRound := func() bool {
		rn.mu.Lock()
		if rn.state != Leader || rn.currentTerm != term {
			rn.mu.Unlock()
			return false
		}
		req := &pb.AppendRequest{Term: term, LeaderId: rn.id}
		peers := rn.peers
		rn.mu.Unlock()

		for _, p := range peers {
			go func(peer *peerClient) {
				ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
				defer cancel()

				resp, err := peer.client.AppendEntries(ctx, req)
				if err != nil {
					return
				}
				if resp.Term > term {
					rn.mu.Lock()
					if resp.Term > rn.currentTerm {
						rn.becomeFollower(resp.Term)
						log.Printf("[%s] Stepped down to Follower (higher term %d)", rn.id, resp.Term)
					}
					rn.mu.Unlock()
				}
			}(p)
		}
		return true
	}

	if !sendRound() {
		return
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		if !sendRound() {
			return
		}
	}
}

func (rn *RaftNode) RequestVote(ctx context.Context, req *pb.VoteRequest) (*pb.VoteResponse, error) {
	rn.mu.Lock()
	defer rn.mu.Unlock()

	if req.Term < rn.currentTerm {
		return &pb.VoteResponse{Term: rn.currentTerm, VoteGranted: false}, nil
	}
	if req.Term > rn.currentTerm {
		rn.becomeFollower(req.Term)
	}
	if rn.votedFor == "" || rn.votedFor == req.CandidateId {
		rn.votedFor = req.CandidateId
		rn.electionReset = time.Now()
		log.Printf("[%s] Voted for %s (term %d)", rn.id, req.CandidateId, rn.currentTerm)
		return &pb.VoteResponse{Term: rn.currentTerm, VoteGranted: true}, nil
	}
	return &pb.VoteResponse{Term: rn.currentTerm, VoteGranted: false}, nil
}

func (rn *RaftNode) AppendEntries(ctx context.Context, req *pb.AppendRequest) (*pb.AppendResponse, error) {
	rn.mu.Lock()
	defer rn.mu.Unlock()

	if req.Term < rn.currentTerm {
		return &pb.AppendResponse{Term: rn.currentTerm, Success: false}, nil
	}

	prevLeader := rn.leaderID
	prevTerm := rn.currentTerm
	if req.Term > rn.currentTerm {
		rn.votedFor = ""
		rn.currentTerm = req.Term
	}
	rn.state = Follower
	rn.leaderID = req.LeaderId
	rn.electionReset = time.Now()
	rn.heartbeatsSeen++

	if len(req.Entries) > 0 {
		rn.entries = append(rn.entries, req.Entries...)
	}

	if prevLeader != req.LeaderId || prevTerm != req.Term {
		log.Printf("[%s] Following Leader [%s] (term %d)", rn.id, req.LeaderId, rn.currentTerm)
	} else if rn.heartbeatsSeen%40 == 0 {
		log.Printf("[%s] Heartbeat OK from Leader [%s] (term %d, total=%d)", rn.id, req.LeaderId, rn.currentTerm, rn.heartbeatsSeen)
	}
	return &pb.AppendResponse{Term: rn.currentTerm, Success: true}, nil
}
