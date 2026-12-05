package main

import (
	"context"
	"testing"
	"time"

	pb "raft-node/proto"
)

func TestRequestVoteRules(t *testing.T) {
	rn := &RaftNode{
		id:            "Node-1",
		currentTerm:   2,
		state:         Follower,
		electionReset: time.Now(),
	}

	res, err := rn.RequestVote(context.Background(), &pb.VoteRequest{Term: 1, CandidateId: "Node-2"})
	if err != nil || res.VoteGranted {
		t.Fatalf("expected stale term vote rejection, got granted=%v err=%v", res.VoteGranted, err)
	}

	res, _ = rn.RequestVote(context.Background(), &pb.VoteRequest{Term: 2, CandidateId: "Node-2"})
	if !res.VoteGranted || res.Term != 2 {
		t.Fatalf("expected vote granted in term 2, got %+v", res)
	}

	res, _ = rn.RequestVote(context.Background(), &pb.VoteRequest{Term: 2, CandidateId: "Node-3"})
	if res.VoteGranted {
		t.Fatalf("expected second candidate in same term to be rejected")
	}

	rn.state = Candidate
	res, _ = rn.RequestVote(context.Background(), &pb.VoteRequest{Term: 3, CandidateId: "Node-3"})
	if !res.VoteGranted || rn.state != Follower || rn.currentTerm != 3 {
		t.Fatalf("expected step-down and grant in term 3, got state=%v term=%d res=%+v", rn.state, rn.currentTerm, res)
	}
}

func TestAppendEntriesResetsTimerAndStepsDown(t *testing.T) {
	oldTime := time.Now().Add(-time.Second)
	rn := &RaftNode{
		id:            "Node-1",
		currentTerm:   3,
		state:         Candidate,
		electionReset: oldTime,
	}

	res, err := rn.AppendEntries(context.Background(), &pb.AppendRequest{Term: 2, LeaderId: "Node-2"})
	if err != nil || res.Success {
		t.Fatalf("expected stale AppendEntries rejection, got success=%v err=%v", res.Success, err)
	}

	res, _ = rn.AppendEntries(context.Background(), &pb.AppendRequest{Term: 3, LeaderId: "Node-2"})
	if !res.Success || rn.state != Follower || rn.leaderID != "Node-2" || !rn.electionReset.After(oldTime) {
		t.Fatalf("expected Candidate to follow Node-2 and reset timer, got state=%v leader=%s", rn.state, rn.leaderID)
	}
}
