package dht

import (
	"bytes"
	"crypto/ed25519"
	"testing"
)

func TestVerifyIdentity(t *testing.T) {
	pub, priv, id, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity: %v", err)
	}
	sig := ed25519.Sign(priv, HandshakePayload(id, "localhost:50051"))
	if !VerifyIdentity(id, pub, sig, "localhost:50051") {
		t.Fatal("expected valid signature to pass")
	}
	if VerifyIdentity(id, pub, sig, "localhost:59999") {
		t.Fatal("expected different address to fail verification")
	}
	badSig := append([]byte(nil), sig...)
	badSig[0] ^= 0xff
	if VerifyIdentity(id, pub, badSig, "localhost:50051") {
		t.Fatal("expected tampered signature to fail verification")
	}
}

func TestRoutingTableFindClosest(t *testing.T) {
	self := make([]byte, 32)
	rt := NewRoutingTable(self)

	target := make([]byte, 32)
	target[31] = 0x10

	far := make([]byte, 32)
	far[0] = 0x80
	mid := make([]byte, 32)
	mid[31] = 0x13
	near := make([]byte, 32)
	near[31] = 0x11

	rt.Add(self, "localhost:50050")
	rt.Add(far, "localhost:50051")
	rt.Add(mid, "localhost:50052")
	rt.Add(near, "localhost:50053")

	closest := rt.FindClosest(target, 2)
	if len(closest) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(closest))
	}
	if !bytes.Equal(closest[0].ID, near) || !bytes.Equal(closest[1].ID, mid) {
		t.Fatalf("unexpected XOR ordering: got %s then %s", closest[0].Addr, closest[1].Addr)
	}
}
