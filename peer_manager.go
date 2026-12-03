package main

import (
	"context"
	"log"
	"sync"
	"time"

	"google.golang.org/grpc"
	pb "p2p-node/proto"
)

type peer struct {
	id, addr string
	conn     *grpc.ClientConn
	client   pb.P2PNodeClient
	misses   int
}

type peerManager struct {
	mu    sync.RWMutex
	peers map[string]*peer
}

func (m *peerManager) add(id, addr string, conn *grpc.ClientConn) {
	m.mu.Lock()
	old := m.peers[id]
	m.peers[id] = &peer{id: id, addr: addr, conn: conn, client: pb.NewP2PNodeClient(conn)}
	m.mu.Unlock()
	if old != nil {
		old.conn.Close()
	}
	log.Printf("Peer added: %s (%s)", id, addr)
}

func (m *peerManager) snapshot() []*peer {
	m.mu.RLock()
	defer m.mu.RUnlock()
	peers := make([]*peer, 0, len(m.peers))
	for _, p := range m.peers {
		peers = append(peers, p)
	}
	return peers
}

func (m *peerManager) ping(p *peer) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	response, err := p.client.Ping(ctx, &pb.PingRequest{Message: "Ping"})
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.peers[p.id] != p {
		return
	}
	if err == nil {
		p.misses = 0
		log.Printf("%s", response.Message)
		return
	}
	p.misses++
	log.Printf("Missed Ping from %s: %d/3", p.id, p.misses)
	if p.misses == 3 {
		delete(m.peers, p.id)
		p.conn.Close()
		log.Printf("Peer removed: %s", p.id)
	}
}

func parallel[T any](items []T, run func(T)) {
	var wg sync.WaitGroup
	for _, item := range items {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run(item)
		}()
	}
	wg.Wait()
}

func (m *peerManager) heartbeat() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		parallel(m.snapshot(), m.ping)
	}
}
