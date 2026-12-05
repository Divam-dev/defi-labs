package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	pb "raft-node/proto"
)

func main() {
	id := flag.String("id", "Node-1", "Unique node ID")
	port := flag.Int("port", 5001, "Port to listen on")
	peersFlag := flag.String("peers", "", "Comma-separated peer addresses")
	flag.Parse()

	listenAddr := fmt.Sprintf("localhost:%d", *port)
	var peers []*peerClient
	var peerAddrs []string

	for _, raw := range strings.Split(*peersFlag, ",") {
		addr := strings.TrimSpace(raw)
		if addr == "" || addr == listenAddr {
			continue
		}
		conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			log.Fatalf("Failed to configure client for %s: %v", addr, err)
		}
		defer conn.Close()
		peers = append(peers, &peerClient{
			addr:   addr,
			conn:   conn,
			client: pb.NewRaftNodeClient(conn),
		})
		peerAddrs = append(peerAddrs, addr)
	}

	rn := &RaftNode{
		id:    *id,
		peers: peers,
		state: Follower,
	}

	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("Failed to listen on %s: %v", listenAddr, err)
	}

	srv := grpc.NewServer()
	pb.RegisterRaftNodeServer(srv, rn)
	go func() {
		if err := srv.Serve(lis); err != nil {
			log.Fatalf("gRPC server error: %v", err)
		}
	}()

	log.Printf("[%s] Listening on %s | peers: %v", rn.id, lis.Addr(), peerAddrs)
	go rn.runElectionTimer()
	go rn.console()

	select {}
}

func (rn *RaftNode) console() {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		if strings.TrimSpace(scanner.Text()) != "/status" {
			continue
		}
		rn.mu.Lock()
		log.Printf("[%s] State: %s | Term: %d | Leader: %s | Heartbeats: %d",
			rn.id, rn.state, rn.currentTerm, rn.leaderID, rn.heartbeatsSeen)
		rn.mu.Unlock()
	}
}
