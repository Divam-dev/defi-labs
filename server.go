package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"log"
	"net"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"p2p-dht/dht"
	pb "p2p-dht/proto"
)

type serverNode struct {
	pb.UnimplementedP2PNodeServer
	id         []byte
	pubKey     ed25519.PublicKey
	privKey    ed25519.PrivateKey
	listenAddr string
	k          int
	table      *dht.RoutingTable
}

func (s *serverNode) Handshake(ctx context.Context, req *pb.HandshakeRequest) (*pb.HandshakeResponse, error) {
	if _, _, err := net.SplitHostPort(req.ListenAddr); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid listen address")
	}
	if bytes.Equal(req.NodeId, s.id) {
		return nil, status.Error(codes.InvalidArgument, "cannot handshake with self")
	}
	if !dht.VerifyIdentity(req.NodeId, req.PublicKey, req.Signature, req.ListenAddr) {
		log.Printf("Rejected Handshake from %s: invalid Ed25519 signature", req.ListenAddr)
		return nil, status.Error(codes.Unauthenticated, "invalid Ed25519 signature or node_id")
	}

	s.table.Add(req.NodeId, req.ListenAddr)
	log.Printf("Verified Handshake from %s (%s) [Ed25519 OK]", dht.ShortID(req.NodeId), req.ListenAddr)

	sig := ed25519.Sign(s.privKey, dht.HandshakePayload(s.id, req.ListenAddr))
	return &pb.HandshakeResponse{
		NodeId:    s.id,
		PublicKey: s.pubKey,
		Signature: sig,
		Success:   true,
	}, nil
}

func (s *serverNode) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingResponse, error) {
	log.Printf("Received Ping: %s", req.Message)
	return &pb.PingResponse{Message: "Pong from " + dht.ShortID(s.id)}, nil
}

func (s *serverNode) FindNode(ctx context.Context, req *pb.FindNodeRequest) (*pb.FindNodeResponse, error) {
	if len(req.TargetId) != sha256.Size {
		return nil, status.Error(codes.InvalidArgument, "target_id must be 32 bytes")
	}
	closest := s.table.FindClosest(req.TargetId, s.k)
	nodes := make([]*pb.Peer, len(closest))
	for i, p := range closest {
		nodes[i] = &pb.Peer{NodeId: p.ID, Address: p.Addr}
	}
	log.Printf("FindNode(%s) -> returning %d closest peer(s)", dht.ShortID(req.TargetId), len(nodes))
	return &pb.FindNodeResponse{Nodes: nodes}, nil
}
