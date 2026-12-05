package dht

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"sync"
)

type NodeInfo struct {
	ID   []byte
	Addr string
}

type RoutingTable struct {
	mu     sync.RWMutex
	selfID []byte
	peers  []NodeInfo
}

func GenerateIdentity() (ed25519.PublicKey, ed25519.PrivateKey, []byte, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, nil, err
	}
	sum := sha256.Sum256(pub)
	return pub, priv, sum[:], nil
}

func HandshakePayload(nodeID []byte, listenAddr string) []byte {
	payload := make([]byte, 0, len(nodeID)+len(listenAddr))
	payload = append(payload, nodeID...)
	payload = append(payload, listenAddr...)
	return payload
}

func VerifyIdentity(nodeID, pubKey, sig []byte, listenAddr string) bool {
	if len(pubKey) != ed25519.PublicKeySize || len(nodeID) != sha256.Size || len(sig) != ed25519.SignatureSize {
		return false
	}
	sum := sha256.Sum256(pubKey)
	if !bytes.Equal(sum[:], nodeID) {
		return false
	}
	return ed25519.Verify(pubKey, HandshakePayload(nodeID, listenAddr), sig)
}

func XOR(a, b []byte) []byte {
	if len(a) != len(b) {
		panic("hashes must have the same length")
	}
	result := make([]byte, len(a))
	for i := range a {
		result[i] = a[i] ^ b[i]
	}
	return result
}

func CompareDistance(n1, n2, target []byte) int {
	return bytes.Compare(XOR(n1, target), XOR(n2, target))
}

func ShortID(id []byte) string {
	if len(id) < 4 {
		return hex.EncodeToString(id)
	}
	return hex.EncodeToString(id[:4])
}

func NewRoutingTable(selfID []byte) *RoutingTable {
	return &RoutingTable{selfID: bytes.Clone(selfID)}
}

func (rt *RoutingTable) Add(id []byte, addr string) bool {
	if len(id) != sha256.Size || bytes.Equal(id, rt.selfID) || addr == "" {
		return false
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	for i, p := range rt.peers {
		if bytes.Equal(p.ID, id) {
			rt.peers[i].Addr = addr
			return false
		}
	}
	rt.peers = append(rt.peers, NodeInfo{ID: bytes.Clone(id), Addr: addr})
	return true
}

func (rt *RoutingTable) All() []NodeInfo {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	out := make([]NodeInfo, len(rt.peers))
	for i, p := range rt.peers {
		out[i] = NodeInfo{ID: bytes.Clone(p.ID), Addr: p.Addr}
	}
	return out
}

func (rt *RoutingTable) FindClosest(targetID []byte, k int) []NodeInfo {
	if len(targetID) != sha256.Size || k <= 0 {
		return nil
	}
	nodes := rt.All()
	sort.Slice(nodes, func(i, j int) bool {
		return CompareDistance(nodes[i].ID, nodes[j].ID, targetID) < 0
	})
	if len(nodes) > k {
		nodes = nodes[:k]
	}
	return nodes
}
