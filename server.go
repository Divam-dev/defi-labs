package main

import (
	"context"
	"log"
	"net"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "p2p-node/proto"
)

type serverNode struct {
	pb.UnimplementedP2PNodeServer
	nodeID string
	peers  *peerManager
}

func (s *serverNode) Handshake(ctx context.Context, req *pb.HandshakeRequest) (*pb.HandshakeResponse, error) {
	log.Printf("Received Handshake from %s (addr: %s)", req.NodeId, req.ListenAddr)
	if req.NodeId == "" || req.NodeId == s.nodeID {
		return nil, status.Error(codes.InvalidArgument, "Unique node ID required")
	}
	if _, _, err := net.SplitHostPort(req.ListenAddr); err != nil {
		return nil, status.Error(codes.InvalidArgument, "Invalid listen address")
	}

	conn, err := dialPeer(req.ListenAddr)
	if err != nil {
		return nil, err
	}
	s.peers.add(req.NodeId, req.ListenAddr, conn)

	return &pb.HandshakeResponse{
		NodeId:  s.nodeID,
		Success: true,
	}, nil
}

func (s *serverNode) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingResponse, error) {
	log.Printf("Received Ping: %s", req.Message)
	return &pb.PingResponse{
		Message: "Pong from " + s.nodeID,
	}, nil
}

func (s *serverNode) Broadcast(ctx context.Context, req *pb.BroadcastRequest) (*pb.BroadcastResponse, error) {
	log.Printf("Broadcast from %s: %s", req.SenderId, req.Message)
	return &pb.BroadcastResponse{}, nil
}
