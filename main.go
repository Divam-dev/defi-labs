package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"
)

func main() {
	gateway, err := NewGateway("Edge-Node-Kyiv-01")
	if err != nil {
		log.Fatalf("failed to create gateway: %v", err)
	}

	signalCh := make(chan IoTSignal, 32)
	go gateway.RunListener(signalCh)

	var wg sync.WaitGroup
	trustScores := []float64{0.25, 0.30, 0.35, 0.40, 0.85, 0.90, 0.95, 1.00}

	// Simulate 8 healthy sensors with varying trust scores sending telemetry concurrently.
	for i := 0; i < len(trustScores); i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			signalCh <- IoTSignal{
				DeviceID:   fmt.Sprintf("sensor-%d", idx+1),
				Value:      20.6 + float64(idx)*0.1,
				TrustScore: trustScores[idx],
				Timestamp:  time.Now().Unix(),
			}
		}(i)
	}

	// Simulate 2 compromised sensors attempting data poisoning.
	wg.Add(2)
	go func() {
		defer wg.Done()
		signalCh <- IoTSignal{
			DeviceID:   "sensor-bad-1",
			Value:      -999.0,
			TrustScore: 0.90,
			Timestamp:  time.Now().Unix(),
		}
	}()
	go func() {
		defer wg.Done()
		signalCh <- IoTSignal{
			DeviceID:   "sensor-bad-2",
			Value:      5000.0,
			TrustScore: 0.90,
			Timestamp:  time.Now().Unix(),
		}
	}()

	wg.Wait()
	close(signalCh)
	<-gateway.Done()

	collected := gateway.Snapshot()
	sort.Slice(collected, func(i, j int) bool {
		return collected[i].DeviceID < collected[j].DeviceID
	})

	fmt.Println("=== Step 1: Concurrent Channel Telemetry Collection ===")
	fmt.Printf("Gateway ID    : %s\n", gateway.GatewayID)
	fmt.Printf("Public Key    : %s\n", hex.EncodeToString(gateway.PublicKey))
	fmt.Printf("Signals Total : %d (8 normal + 2 poisoned outliers)\n", len(collected))
	for _, sig := range collected {
		fmt.Printf("  %-12s | value=%8.2f | trust=%.2f\n", sig.DeviceID, sig.Value, sig.TrustScore)
	}

	naiveMean := arithmeticMean(collected)
	trimmedMean, err := trimmedUnweightedMean(collected, 0.10)
	if err != nil {
		log.Fatal(err)
	}
	trimmedWeighted, trimmedOut, err := calculateTrimmedWeightedMean(collected, 0.10)
	if err != nil {
		log.Fatal(err)
	}

	payload, err := gateway.ProcessBatch()
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("\n=== Step 2: Outlier Trimming & Trust-Weighted Aggregation ===")
	fmt.Printf("Naive Arithmetic Mean      : %.4f (corrupted by outliers)\n", naiveMean)
	fmt.Printf("Trimmed Mean (10%%)         : %.4f (removed %d outliers)\n", trimmedMean, trimmedOut)
	fmt.Printf("Trimmed Trust-Weighted Mean: %.4f (prioritizes high-trust sensors)\n", trimmedWeighted)

	jsonPayload, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Signed AggregatedPayload:\n%s\n", string(jsonPayload))

	fmt.Println("\n=== Step 3: Ed25519 Payload Signature Verification (L2 / Contract) ===")
	validOriginal := VerifyPayload(payload, gateway.PublicKey)
	fmt.Printf("Verify original payload : %v (VALID SIGNATURE)\n", validOriginal)

	tampered := *payload
	tampered.AggValue = 9999.99
	validTampered := VerifyPayload(&tampered, gateway.PublicKey)
	fmt.Printf("Verify tampered payload : %v (TAMPER DETECTED)\n", validTampered)

	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	validWrongKey := VerifyPayload(payload, otherPub)
	fmt.Printf("Verify with wrong key   : %v (UNTRUSTED KEY)\n", validWrongKey)
}
