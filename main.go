package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	pb "p2p-node/proto"
)

func main() {
	listenPort := flag.Int("port", 50051, "Port to listen on")
	targetAddr := flag.String("target", "", "Comma-separated peer addresses")
	nodeID := flag.String("id", "Node-1", "Unique node ID")
	flag.Parse()

	listenAddr := fmt.Sprintf("localhost:%d", *listenPort)
	peers := &peerManager{peers: make(map[string]*peer)}
	node := &serverNode{nodeID: *nodeID, peers: peers}

	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	go startServer(lis, node)
	go peers.heartbeat()

	parallel(strings.Split(*targetAddr, ","), func(addr string) {
		addr = strings.TrimSpace(addr)
		if addr != "" {
			connectToPeer(addr, *nodeID, listenAddr, peers)
		}
	})

	go node.console()
	select {}
}

func startServer(lis net.Listener, node *serverNode) {
	grpcServer := grpc.NewServer()
	pb.RegisterP2PNodeServer(grpcServer, node)
	log.Printf("Node [%s] server listening on %s", node.nodeID, lis.Addr())
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func connectToPeer(targetAddr, myNodeID, myListenAddr string, peers *peerManager) {
	conn, err := dialPeer(targetAddr)
	if err != nil {
		log.Printf("Failed to connect to peer %s: %v", targetAddr, err)
		return
	}

	client := pb.NewP2PNodeClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	log.Printf("Connecting to %s...", targetAddr)
	hsRes, err := client.Handshake(ctx, &pb.HandshakeRequest{
		NodeId:     myNodeID,
		ListenAddr: myListenAddr,
	})
	if err != nil {
		conn.Close()
		log.Printf("Handshake error: %v", err)
		return
	}
	if !hsRes.Success || hsRes.NodeId == "" || hsRes.NodeId == myNodeID {
		conn.Close()
		log.Printf("Handshake rejected: %s", targetAddr)
		return
	}

	peers.add(hsRes.NodeId, targetAddr, conn)
	log.Printf("Handshake successful! Peer ID: %s", hsRes.NodeId)

	pingRes, err := client.Ping(ctx, &pb.PingRequest{Message: "Hello!"})
	if err != nil {
		log.Printf("Ping error: %v", err)
		return
	}
	log.Printf("Ping response: %s", pingRes.Message)
}

func dialPeer(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}

func (s *serverNode) console() {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		peers := s.peers.snapshot()
		if line == "/peers" {
			log.Printf("Active peers: %d", len(peers))
			for _, p := range peers {
				log.Printf("%s %s", p.id, p.addr)
			}
			continue
		}
		if line == "" {
			continue
		}
		parallel(peers, func(p *peer) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, err := p.client.Broadcast(ctx, &pb.BroadcastRequest{SenderId: s.nodeID, Message: line})
			if err != nil {
				log.Printf("Broadcast error to %s: %v", p.id, err)
			}
		})
	}
	if err := scanner.Err(); err != nil {
		log.Print(err)
	}
}
