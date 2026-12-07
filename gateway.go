package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"time"
)

// AggregatedPayload is the signed batch packet forwarded to an L2 node or blockchain.
type AggregatedPayload struct {
	GatewayID   string  `json:"gateway_id"`
	AggValue    float64 `json:"agg_value"`
	DeviceCount int     `json:"device_count"`
	Timestamp   int64   `json:"timestamp"`
	Signature   []byte  `json:"signature"`
}

type batchRequest struct {
	clear bool
	reply chan []IoTSignal
}

// EdgeGateway ingests IoT signals via a channel and produces signed robust aggregates.
type EdgeGateway struct {
	GatewayID  string
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
	signals    []IoTSignal
	batchReq   chan batchRequest
	done       chan struct{}
}

// NewGateway initializes an EdgeGateway with a fresh Ed25519 keypair.
func NewGateway(id string) (*EdgeGateway, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &EdgeGateway{
		GatewayID:  id,
		PrivateKey: priv,
		PublicKey:  pub,
		signals:    make([]IoTSignal, 0),
		batchReq:   make(chan batchRequest),
		done:       make(chan struct{}),
	}, nil
}

// RunListener consumes telemetry signals from ch and serves batch snapshots without mutex locks.
func (gw *EdgeGateway) RunListener(ch <-chan IoTSignal) {
	defer close(gw.done)

	for {
		select {
		case sig, ok := <-ch:
			if !ok {
				return
			}
			gw.signals = append(gw.signals, sig)
		case req := <-gw.batchReq:
			snap := make([]IoTSignal, len(gw.signals))
			copy(snap, gw.signals)
			if req.clear {
				gw.signals = make([]IoTSignal, 0)
			}
			req.reply <- snap
		}
	}
}

// Done returns a channel closed once RunListener has drained the input channel and exited.
func (gw *EdgeGateway) Done() <-chan struct{} {
	return gw.done
}

func (gw *EdgeGateway) collectBatch(clear bool) []IoTSignal {
	reply := make(chan []IoTSignal, 1)
	select {
	case gw.batchReq <- batchRequest{clear: clear, reply: reply}:
		return <-reply
	case <-gw.done:
		snap := make([]IoTSignal, len(gw.signals))
		copy(snap, gw.signals)
		if clear {
			gw.signals = make([]IoTSignal, 0)
		}
		return snap
	}
}

// Snapshot returns a copy of currently buffered signals without clearing the pool.
func (gw *EdgeGateway) Snapshot() []IoTSignal {
	return gw.collectBatch(false)
}

// ProcessBatch trims outliers, computes the trust-weighted average, and signs the payload.
func (gw *EdgeGateway) ProcessBatch() (*AggregatedPayload, error) {
	currentSignals := gw.collectBatch(true)
	if len(currentSignals) == 0 {
		return nil, fmt.Errorf("no new signals in gateway buffer")
	}

	aggValue, _, err := calculateTrimmedWeightedMean(currentSignals, 0.10)
	if err != nil {
		return nil, err
	}

	payload := &AggregatedPayload{
		GatewayID:   gw.GatewayID,
		AggValue:    aggValue,
		DeviceCount: len(currentSignals),
		Timestamp:   time.Now().Unix(),
	}
	payload.Signature = ed25519.Sign(gw.PrivateKey, canonicalPayloadBytes(payload))
	return payload, nil
}

func canonicalPayloadBytes(payload *AggregatedPayload) []byte {
	msg := fmt.Sprintf("%s:%.6f:%d:%d", payload.GatewayID, payload.AggValue, payload.DeviceCount, payload.Timestamp)
	return []byte(msg)
}

// VerifyPayload checks the Ed25519 signature of an AggregatedPayload using pubKey.
func VerifyPayload(payload *AggregatedPayload, pubKey ed25519.PublicKey) bool {
	if payload == nil || len(pubKey) != ed25519.PublicKeySize || len(payload.Signature) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pubKey, canonicalPayloadBytes(payload), payload.Signature)
}
