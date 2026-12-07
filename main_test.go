package main

import (
	"context"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"oracle-lab/oracle"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient/simulated"
)

type stubNonceSource struct {
	mu      sync.Mutex
	pending uint64
}

func (s *stubNonceSource) PendingNonceAt(_ context.Context, _ common.Address) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending, nil
}

func TestFetchBTCPriceFromBinanceMock(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"symbol":"BTCUSDT","price":"95432.78000000"}`))
	}))
	defer api.Close()

	fetcher := NewPriceFetcher(api.URL)
	priceInt, rawPrice, err := fetcher.FetchBTCPrice(context.Background())
	if err != nil {
		t.Fatalf("FetchBTCPrice failed: %v", err)
	}
	if rawPrice != "95432.78000000" || priceInt.Cmp(big.NewInt(95433)) != 0 {
		t.Fatalf("unexpected price: raw=%s int=%s", rawPrice, priceInt.String())
	}
	t.Logf("[binance-mock] raw=%s parsed_onchain=%s", rawPrice, priceInt.String())
}

func TestNonceManagerConcurrency(t *testing.T) {
	src := &stubNonceSource{pending: 5}
	nm := NewNonceManager(src, common.HexToAddress("0x1234"))

	const workers = 10
	results := make(chan uint64, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			n, err := nm.Next(context.Background())
			if err != nil {
				t.Errorf("Next failed: %v", err)
				return
			}
			results <- n
		}()
	}
	wg.Wait()
	close(results)

	seen := make(map[uint64]bool)
	for n := range results {
		seen[n] = true
	}
	for expected := uint64(5); expected < 5+workers; expected++ {
		if !seen[expected] {
			t.Fatalf("missing nonce %d in concurrent allocation: %v", expected, seen)
		}
	}

	src.mu.Lock()
	src.pending = 42
	src.mu.Unlock()
	nm.Reset()

	resynced, err := nm.Next(context.Background())
	if err != nil {
		t.Fatalf("Next after Reset failed: %v", err)
	}
	if resynced != 42 {
		t.Fatalf("expected resynced nonce 42, got %d", resynced)
	}
	t.Logf("[nonce-manager] allocated 10 concurrent nonces (5..14), after reset=%d", resynced)
}

func TestOracleEndToEndSimulated(t *testing.T) {
	ownerKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	userKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}

	ownerAddr := crypto.PubkeyToAddress(ownerKey.PublicKey)
	userAddr := crypto.PubkeyToAddress(userKey.PublicKey)
	balance := new(big.Int).Mul(big.NewInt(10), big.NewInt(1e18))

	backend := simulated.NewBackend(types.GenesisAlloc{
		ownerAddr: {Balance: balance},
		userAddr:  {Balance: balance},
	})
	defer func() { _ = backend.Close() }()

	client := backend.Client()
	ctx := context.Background()
	chainID, err := client.ChainID(ctx)
	if err != nil {
		t.Fatal(err)
	}

	ownerAuth, err := bind.NewKeyedTransactorWithChainID(ownerKey, chainID)
	if err != nil {
		t.Fatal(err)
	}
	contractAddr, _, contract, err := oracle.DeployOracle(ownerAuth, client)
	if err != nil {
		t.Fatal(err)
	}
	backend.Commit()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"symbol":"BTCUSDT","price":"95432.78000000"}`))
	}))
	defer api.Close()

	svc, err := NewOracleService(client, contractAddr, ownerKey, chainID, NewPriceFetcher(api.URL))
	if err != nil {
		t.Fatal(err)
	}

	userAuth, err := bind.NewKeyedTransactorWithChainID(userKey, chainID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := contract.RequestPriceUpdate(userAuth); err != nil {
		t.Fatal(err)
	}
	backend.Commit()

	if err := svc.sendPriceToContract(ctx, "event:simulated"); err != nil {
		t.Fatalf("sendPriceToContract failed: %v", err)
	}
	backend.Commit()

	storedPrice, err := contract.BtcPrice(&bind.CallOpts{Context: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if storedPrice.Cmp(big.NewInt(95433)) != 0 {
		t.Fatalf("expected on-chain btcPrice 95433, got %s", storedPrice.String())
	}

	iter, err := contract.FilterPriceUpdated(&bind.FilterOpts{Context: ctx})
	if err != nil {
		t.Fatal(err)
	}
	defer iter.Close()
	if !iter.Next() || iter.Event.NewPrice.Cmp(big.NewInt(95433)) != 0 {
		t.Fatalf("expected PriceUpdated event with 95433")
	}
	t.Logf("[simulated-e2e] contract=%s onchain_btcPrice=%s timestamp=%s", contractAddr.Hex(), storedPrice.String(), iter.Event.Timestamp.String())
}

func TestPeriodicTickerTriggersUpdates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var ticks atomic.Int32

	startPeriodicUpdater(ctx, 20*time.Millisecond, func(_ context.Context) {
		ticks.Add(1)
	})

	time.Sleep(85 * time.Millisecond)
	cancel()
	countAtCancel := ticks.Load()
	if countAtCancel < 3 {
		t.Fatalf("expected at least 3 periodic ticks, got %d", countAtCancel)
	}

	time.Sleep(40 * time.Millisecond)
	if afterStop := ticks.Load(); afterStop > countAtCancel+1 {
		t.Fatalf("ticker kept firing after cancel: before=%d after=%d", countAtCancel, afterStop)
	}
	t.Logf("[periodic-ticker] ticks=%d stopped cleanly on cancel", countAtCancel)
}
