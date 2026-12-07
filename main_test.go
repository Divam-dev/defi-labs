package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"
)

func TestTrimmedWeightedMeanFiltersOutliersAndWeightsTrust(t *testing.T) {
	signals := []IoTSignal{
		{DeviceID: "s1", Value: 20.0, TrustScore: 0.2},
		{DeviceID: "s2", Value: 21.0, TrustScore: 0.2},
		{DeviceID: "s3", Value: 22.0, TrustScore: 1.0},
		{DeviceID: "s4", Value: 23.0, TrustScore: 1.0},
		{DeviceID: "bad-low", Value: -500.0, TrustScore: 1.0},
		{DeviceID: "bad-high", Value: 9999.0, TrustScore: 1.0},
	}

	// Trimming 20% of 6 elements drops 1 from each side (-500 and 9999).
	got, trimmed, err := calculateTrimmedWeightedMean(signals, 0.20)
	if err != nil {
		t.Fatalf("calculateTrimmedWeightedMean failed: %v", err)
	}
	if trimmed != 2 {
		t.Fatalf("expected 2 trimmed outliers, got %d", trimmed)
	}

	expected := (20.0*0.2 + 21.0*0.2 + 22.0*1.0 + 23.0*1.0) / (0.2 + 0.2 + 1.0 + 1.0)
	if math.Abs(got-expected) > 1e-6 {
		t.Fatalf("expected %.6f, got %.6f", expected, got)
	}
	t.Logf("[trimmed-weighted] trimmed=%d result=%.4f (expected=%.4f)", trimmed, got, expected)
}

func TestChannelListenerConcurrentIngestion(t *testing.T) {
	gw, err := NewGateway("Test-Gateway")
	if err != nil {
		t.Fatal(err)
	}

	ch := make(chan IoTSignal, 64)
	go gw.RunListener(ch)

	const producers = 100
	var wg sync.WaitGroup
	wg.Add(producers)
	for i := 0; i < producers; i++ {
		go func(id int) {
			defer wg.Done()
			ch <- IoTSignal{
				DeviceID:   fmt.Sprintf("dev-%d", id),
				Value:      25.0,
				TrustScore: 0.8,
				Timestamp:  time.Now().Unix(),
			}
		}(i)
	}
	wg.Wait()
	close(ch)
	<-gw.Done()

	payload, err := gw.ProcessBatch()
	if err != nil {
		t.Fatalf("ProcessBatch failed: %v", err)
	}
	if payload.DeviceCount != producers || math.Abs(payload.AggValue-25.0) > 1e-6 {
		t.Fatalf("unexpected batch payload: %+v", payload)
	}
	if !VerifyPayload(payload, gw.PublicKey) {
		t.Fatalf("expected valid signature on batch payload")
	}
	t.Logf("[channel-listener] ingested=%d agg=%.2f sig_valid=true", payload.DeviceCount, payload.AggValue)
}

func TestVerifyPayloadValidTamperedAndWrongKey(t *testing.T) {
	gw, err := NewGateway("Sign-Gateway")
	if err != nil {
		t.Fatal(err)
	}

	ch := make(chan IoTSignal, 4)
	go gw.RunListener(ch)
	ch <- IoTSignal{DeviceID: "s1", Value: 42.5, TrustScore: 1.0, Timestamp: 100}
	close(ch)
	<-gw.Done()

	payload, err := gw.ProcessBatch()
	if err != nil {
		t.Fatal(err)
	}

	if !VerifyPayload(payload, gw.PublicKey) {
		t.Fatalf("expected valid payload signature")
	}

	tampered := *payload
	tampered.AggValue = 100.0
	if VerifyPayload(&tampered, gw.PublicKey) {
		t.Fatalf("expected tampered payload verification to fail")
	}

	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if VerifyPayload(payload, otherPub) {
		t.Fatalf("expected verification with wrong public key to fail")
	}
	t.Logf("[verify-payload] original=true tampered=false wrong_key=false")
}

func TestProcessBatchEmptyReturnsError(t *testing.T) {
	gw, err := NewGateway("Empty-Gateway")
	if err != nil {
		t.Fatal(err)
	}

	ch := make(chan IoTSignal)
	go gw.RunListener(ch)
	close(ch)
	<-gw.Done()

	if _, err := gw.ProcessBatch(); err == nil {
		t.Fatalf("expected error on empty batch")
	}
	t.Logf("[empty-batch] returned expected error on empty signal buffer")
}
