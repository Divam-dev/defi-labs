package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"p2p-dht/dht"
	pb "p2p-dht/proto"
)

func main() {
	port := flag.Int("port", 50051, "Port to listen on")
	target := flag.String("target", "", "Comma-separated peer addresses")
	k := flag.Int("k", 3, "Number of closest nodes returned by FindNode")
	flag.Parse()

	pub, priv, id, err := dht.GenerateIdentity()
	if err != nil {
		log.Fatalf("Failed to generate identity: %v", err)
	}

	listenAddr := fmt.Sprintf("localhost:%d", *port)
	node := &serverNode{
		id:         id,
		pubKey:     pub,
		privKey:    priv,
		listenAddr: listenAddr,
		k:          *k,
		table:      dht.NewRoutingTable(id),
	}

	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}
	go startServer(lis, node)

	var wg sync.WaitGroup
	for _, raw := range strings.Split(*target, ",") {
		addr := strings.TrimSpace(raw)
		if addr == "" {
			continue
		}
		wg.Add(1)
		go func(a string) {
			defer wg.Done()
			node.connectToPeer(a)
		}(addr)
	}
	wg.Wait()

	go node.console()
	select {}
}

func startServer(lis net.Listener, node *serverNode) {
	srv := grpc.NewServer()
	pb.RegisterP2PNodeServer(srv, node)
	log.Printf("Node [%s] listening on %s | ID: %x", dht.ShortID(node.id), lis.Addr(), node.id)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func (n *serverNode) connectToPeer(targetAddr string) bool {
	conn, err := grpc.NewClient(targetAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Printf("Failed to dial %s: %v", targetAddr, err)
		return false
	}
	defer conn.Close()

	client := pb.NewP2PNodeClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sig := ed25519.Sign(n.privKey, dht.HandshakePayload(n.id, n.listenAddr))
	log.Printf("Connecting to %s with signed Handshake...", targetAddr)
	res, err := client.Handshake(ctx, &pb.HandshakeRequest{
		NodeId:     n.id,
		PublicKey:  n.pubKey,
		ListenAddr: n.listenAddr,
		Signature:  sig,
	})
	if err != nil || !res.Success || !dht.VerifyIdentity(res.NodeId, res.PublicKey, res.Signature, n.listenAddr) {
		log.Printf("Handshake failed/rejected for %s: %v", targetAddr, err)
		return false
	}

	n.table.Add(res.NodeId, targetAddr)
	log.Printf("Handshake successful! Peer: %s (%s) [Ed25519 OK]", dht.ShortID(res.NodeId), targetAddr)

	pingRes, err := client.Ping(ctx, &pb.PingRequest{Message: "Hello!"})
	if err != nil {
		log.Printf("Ping error for %s: %v", targetAddr, err)
		return true
	}
	log.Printf("Ping response from %s: %s", dht.ShortID(res.NodeId), pingRes.Message)
	return true
}

func (n *serverNode) queryFindNode(addr string, targetID []byte) ([]*pb.Peer, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := pb.NewP2PNodeClient(conn).FindNode(ctx, &pb.FindNodeRequest{TargetId: targetID})
	if err != nil {
		return nil, err
	}
	return res.Nodes, nil
}

func (n *serverNode) iterativeFindNode(targetID []byte) {
	if bytes.Equal(targetID, n.id) {
		log.Printf("[Lookup] Target %s is local node (%s)", dht.ShortID(targetID), n.listenAddr)
		return
	}

	candidates := n.table.FindClosest(targetID, n.k)
	if len(candidates) == 0 {
		log.Printf("[Lookup] RoutingTable is empty")
		return
	}

	seen := map[string]bool{string(n.id): true}
	for _, c := range candidates {
		seen[string(c.ID)] = true
		if bytes.Equal(c.ID, targetID) {
			log.Printf("[Lookup] Target %s already known at %s", dht.ShortID(targetID), c.Addr)
			return
		}
	}

	queried := make(map[string]bool)
	hops := 0

	for {
		sort.Slice(candidates, func(i, j int) bool {
			return dht.CompareDistance(candidates[i].ID, candidates[j].ID, targetID) < 0
		})
		var next *dht.NodeInfo
		for i := range candidates {
			if !queried[string(candidates[i].ID)] {
				next = &candidates[i]
				break
			}
		}
		if next == nil {
			break
		}

		queried[string(next.ID)] = true
		hops++
		peers, err := n.queryFindNode(next.Addr, targetID)
		if err != nil {
			log.Printf("[Lookup] Hop %d query %s (%s) failed: %v", hops, dht.ShortID(next.ID), next.Addr, err)
			continue
		}
		log.Printf("[Lookup] Hop %d: queried %s (%s) -> received %d peer(s)", hops, dht.ShortID(next.ID), next.Addr, len(peers))

		for _, p := range peers {
			if len(p.NodeId) != sha256.Size || p.Address == "" {
				continue
			}
			if !seen[string(p.NodeId)] {
				seen[string(p.NodeId)] = true
				info := dht.NodeInfo{ID: bytes.Clone(p.NodeId), Addr: p.Address}
				candidates = append(candidates, info)
				n.table.Add(info.ID, info.Addr)
				log.Printf("[Lookup] Discovered peer %s (%s)", dht.ShortID(info.ID), info.Addr)
			}
			if bytes.Equal(p.NodeId, targetID) && n.connectToPeer(p.Address) {
				log.Printf("[Lookup] FOUND target %s at %s in %d hop(s)!", dht.ShortID(targetID), p.Address, hops)
				return
			}
		}
	}

	limit := min(n.k, len(candidates))
	log.Printf("[Lookup] Target %s not found; closest %d peer(s):", dht.ShortID(targetID), limit)
	for _, c := range candidates[:limit] {
		log.Printf("  %s (%s)", dht.ShortID(c.ID), c.Addr)
	}
}

func (n *serverNode) console() {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case line == "/peers":
			peers := n.table.All()
			log.Printf("RoutingTable (%d peer(s)):", len(peers))
			for _, p := range peers {
				log.Printf("  %s (%s) | id=%x", dht.ShortID(p.ID), p.Addr, p.ID)
			}
		case strings.HasPrefix(line, "/find "):
			rawHex := strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(line, "/find ")), "0x")
			targetID, err := hex.DecodeString(rawHex)
			if err != nil || len(targetID) != sha256.Size {
				log.Printf("Usage: /find <64-char hex node ID>")
				continue
			}
			n.iterativeFindNode(targetID)
		}
	}
}
