package main

import (
	"context"
	"sync"

	"github.com/ethereum/go-ethereum/common"
)

// NonceSource abstracts PendingNonceAt so NonceManager works with both ethclient and test mocks.
type NonceSource interface {
	PendingNonceAt(ctx context.Context, account common.Address) (uint64, error)
}

// NonceManager caches and increments transaction nonces safely across concurrent goroutines.
type NonceManager struct {
	mu          sync.Mutex
	client      NonceSource
	address     common.Address
	next        uint64
	initialized bool
}

// NewNonceManager creates a concurrency-safe nonce allocator for address.
func NewNonceManager(client NonceSource, address common.Address) *NonceManager {
	return &NonceManager{
		client:  client,
		address: address,
	}
}

// Next returns the next unique nonce, syncing from PendingNonceAt on first call or after Reset.
func (m *NonceManager) Next(ctx context.Context) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.initialized {
		pending, err := m.client.PendingNonceAt(ctx, m.address)
		if err != nil {
			return 0, err
		}
		m.next = pending
		m.initialized = true
	}

	nonce := m.next
	m.next++
	return nonce, nil
}

// Reset clears the cached nonce so the next call re-synchronizes with PendingNonceAt.
func (m *NonceManager) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.initialized = false
}
