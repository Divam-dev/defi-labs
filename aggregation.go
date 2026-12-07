package main

import (
	"fmt"
	"sort"
)

// IoTSignal represents a single telemetry reading from an edge sensor.
type IoTSignal struct {
	DeviceID   string  `json:"device_id"`
	Value      float64 `json:"value"`
	TrustScore float64 `json:"trust_score"`
	Timestamp  int64   `json:"timestamp"`
}

// calculateTrimmedWeightedMean sorts signals by Value, trims trimPercent outliers from both ends,
// and computes the TrustScore-weighted average over the remaining readings.
func calculateTrimmedWeightedMean(signals []IoTSignal, trimPercent float64) (float64, int, error) {
	if len(signals) == 0 {
		return 0, 0, fmt.Errorf("no signals provided for aggregation")
	}
	if trimPercent < 0 || trimPercent >= 0.5 {
		return 0, 0, fmt.Errorf("trimPercent %.2f must be in [0.0, 0.5)", trimPercent)
	}
	for _, sig := range signals {
		if sig.TrustScore < 0 || sig.TrustScore > 1 {
			return 0, 0, fmt.Errorf("device %s has invalid trust score %.2f", sig.DeviceID, sig.TrustScore)
		}
	}

	sorted := make([]IoTSignal, len(signals))
	copy(sorted, signals)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Value < sorted[j].Value
	})

	trimmedCount := 0
	kept := sorted
	if len(sorted) >= 3 {
		trimCount := int(float64(len(sorted)) * trimPercent)
		if trimCount*2 >= len(sorted) {
			return 0, 0, fmt.Errorf("trim percentage %.2f leaves no elements", trimPercent)
		}
		trimmedCount = trimCount * 2
		kept = sorted[trimCount : len(sorted)-trimCount]
	}

	var weightedSum, weightTotal float64
	for _, sig := range kept {
		weightedSum += sig.Value * sig.TrustScore
		weightTotal += sig.TrustScore
	}
	if weightTotal == 0 {
		return 0, 0, fmt.Errorf("total trust score of retained signals is zero")
	}

	return weightedSum / weightTotal, trimmedCount, nil
}

func arithmeticMean(signals []IoTSignal) float64 {
	if len(signals) == 0 {
		return 0
	}
	var sum float64
	for _, sig := range signals {
		sum += sig.Value
	}
	return sum / float64(len(signals))
}

func trimmedUnweightedMean(signals []IoTSignal, trimPercent float64) (float64, error) {
	uniform := make([]IoTSignal, len(signals))
	for i, sig := range signals {
		sig.TrustScore = 1.0
		uniform[i] = sig
	}
	val, _, err := calculateTrimmedWeightedMean(uniform, trimPercent)
	return val, err
}
