package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"oracle-lab/oracle"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	defaultWSURL        = "ws://127.0.0.1:8545"
	defaultAnvilKey     = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"
	defaultTriggerKey   = "59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d"
	defaultPollInterval = 5 * time.Minute
)

// ChainClient abstracts ethclient.Client and simulated.Client for contract interactions.
type ChainClient interface {
	bind.ContractBackend
	NonceSource
	ChainID(ctx context.Context) (*big.Int, error)
}

// OracleService coordinates event listening, price fetching, nonce management, and contract writes.
type OracleService struct {
	client       ChainClient
	contract     *oracle.Oracle
	contractAddr common.Address
	privateKey   *ecdsa.PrivateKey
	chainID      *big.Int
	nonces       *NonceManager
	fetcher      *PriceFetcher
}

// NewOracleService constructs an OracleService bound to a deployed SimpleOracle contract.
func NewOracleService(
	client ChainClient,
	contractAddr common.Address,
	privateKey *ecdsa.PrivateKey,
	chainID *big.Int,
	fetcher *PriceFetcher,
) (*OracleService, error) {
	instance, err := oracle.NewOracle(contractAddr, client)
	if err != nil {
		return nil, err
	}
	sender := crypto.PubkeyToAddress(privateKey.PublicKey)
	return &OracleService{
		client:       client,
		contract:     instance,
		contractAddr: contractAddr,
		privateKey:   privateKey,
		chainID:      chainID,
		nonces:       NewNonceManager(client, sender),
		fetcher:      fetcher,
	}, nil
}

// sendPriceToContract fetches the latest BTC/USDT price and submits an UpdatePrice transaction.
func (s *OracleService) sendPriceToContract(ctx context.Context, reason string) error {
	price, rawPrice, err := s.fetcher.FetchBTCPrice(ctx)
	if err != nil {
		return fmt.Errorf("fetch price: %w", err)
	}

	nonce, err := s.nonces.Next(ctx)
	if err != nil {
		return fmt.Errorf("allocate nonce: %w", err)
	}

	auth, err := bind.NewKeyedTransactorWithChainID(s.privateKey, s.chainID)
	if err != nil {
		s.nonces.Reset()
		return fmt.Errorf("create transactor: %w", err)
	}

	gasPrice, err := s.client.SuggestGasPrice(ctx)
	if err != nil {
		s.nonces.Reset()
		return fmt.Errorf("suggest gas price: %w", err)
	}

	auth.Context = ctx
	auth.Nonce = new(big.Int).SetUint64(nonce)
	auth.GasPrice = gasPrice

	tx, err := s.contract.UpdatePrice(auth, price)
	if err != nil {
		s.nonces.Reset()
		return fmt.Errorf("submit UpdatePrice: %w", err)
	}

	log.Printf(
		"[oracle] reason=%s btc_usd=%s onchain=%s nonce=%d tx=%s",
		reason, rawPrice, price.String(), nonce, tx.Hash().Hex(),
	)
	return nil
}

// startPeriodicUpdater launches a background goroutine that invokes onTick on every ticker interval.
func startPeriodicUpdater(ctx context.Context, interval time.Duration, onTick func(context.Context)) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				onTick(ctx)
			}
		}
	}()
}

func runDeploy(ctx context.Context, wsURL, privKeyHex string) error {
	client, privateKey, chainID, err := dialWithKey(ctx, wsURL, privKeyHex)
	if err != nil {
		return err
	}
	defer client.Close()

	auth, err := bind.NewKeyedTransactorWithChainID(privateKey, chainID)
	if err != nil {
		return err
	}
	auth.Context = ctx

	addr, tx, contract, err := oracle.DeployOracle(auth, client)
	if err != nil {
		return err
	}
	deployedAddr, err := bind.WaitDeployed(ctx, client, tx)
	if err != nil {
		return err
	}
	owner, err := contract.Owner(&bind.CallOpts{Context: ctx})
	if err != nil {
		return err
	}

	log.Printf("[deploy] contract=%s owner=%s tx=%s", deployedAddr.Hex(), owner.Hex(), tx.Hash().Hex())
	_ = addr
	return nil
}

func runListen(ctx context.Context, wsURL, contractHex, privKeyHex, apiURL string, interval time.Duration) error {
	if !common.IsHexAddress(contractHex) {
		return fmt.Errorf("valid -contract address or CONTRACT_ADDRESS is required")
	}

	client, privateKey, chainID, err := dialWithKey(ctx, wsURL, privKeyHex)
	if err != nil {
		return err
	}
	defer client.Close()

	contractAddr := common.HexToAddress(contractHex)
	svc, err := NewOracleService(client, contractAddr, privateKey, chainID, NewPriceFetcher(apiURL))
	if err != nil {
		return err
	}

	reqLogs := make(chan *oracle.OraclePriceRequested, 16)
	reqSub, err := svc.contract.WatchPriceRequested(&bind.WatchOpts{Context: ctx}, reqLogs)
	if err != nil {
		return fmt.Errorf("watch PriceRequested: %w", err)
	}
	defer reqSub.Unsubscribe()

	updLogs := make(chan *oracle.OraclePriceUpdated, 16)
	updSub, err := svc.contract.WatchPriceUpdated(&bind.WatchOpts{Context: ctx}, updLogs)
	if err != nil {
		return fmt.Errorf("watch PriceUpdated: %w", err)
	}
	defer updSub.Unsubscribe()

	log.Printf(
		"[listen] ws=%s contract=%s oracle=%s interval=%s",
		wsURL, contractAddr.Hex(), crypto.PubkeyToAddress(privateKey.PublicKey).Hex(), interval,
	)

	startPeriodicUpdater(ctx, interval, func(tickCtx context.Context) {
		if err := svc.sendPriceToContract(tickCtx, "periodic-ticker"); err != nil {
			log.Printf("[ticker] update failed: %v", err)
		}
	})

	for {
		select {
		case <-ctx.Done():
			log.Println("[listen] shutting down")
			return nil
		case err := <-reqSub.Err():
			return fmt.Errorf("PriceRequested subscription error: %w", err)
		case err := <-updSub.Err():
			return fmt.Errorf("PriceUpdated subscription error: %w", err)
		case ev := <-reqLogs:
			log.Printf("[event] PriceRequested caller=%s tx=%s", ev.Caller.Hex(), ev.Raw.TxHash.Hex())
			go func(caller common.Address) {
				if err := svc.sendPriceToContract(ctx, "event:"+caller.Hex()[:10]); err != nil {
					log.Printf("[oracle] event update failed: %v", err)
				}
			}(ev.Caller)
		case ev := <-updLogs:
			log.Printf("[event] PriceUpdated price=%s timestamp=%s tx=%s", ev.NewPrice.String(), ev.Timestamp.String(), ev.Raw.TxHash.Hex())
		}
	}
}

func runTrigger(ctx context.Context, wsURL, contractHex, privKeyHex string, burst int) error {
	if !common.IsHexAddress(contractHex) {
		return fmt.Errorf("valid -contract address or CONTRACT_ADDRESS is required")
	}

	client, privateKey, chainID, err := dialWithKey(ctx, wsURL, privKeyHex)
	if err != nil {
		return err
	}
	defer client.Close()

	contract, err := oracle.NewOracle(common.HexToAddress(contractHex), client)
	if err != nil {
		return err
	}
	nonces := NewNonceManager(client, crypto.PubkeyToAddress(privateKey.PublicKey))

	for i := 0; i < burst; i++ {
		nonce, err := nonces.Next(ctx)
		if err != nil {
			return err
		}
		auth, err := bind.NewKeyedTransactorWithChainID(privateKey, chainID)
		if err != nil {
			return err
		}
		auth.Context = ctx
		auth.Nonce = new(big.Int).SetUint64(nonce)

		tx, err := contract.RequestPriceUpdate(auth)
		if err != nil {
			return err
		}
		log.Printf("[trigger] sent RequestPriceUpdate #%d nonce=%d tx=%s", i+1, nonce, tx.Hash().Hex())
	}
	return nil
}

func runRead(ctx context.Context, wsURL, contractHex string) error {
	if !common.IsHexAddress(contractHex) {
		return fmt.Errorf("valid -contract address or CONTRACT_ADDRESS is required")
	}
	client, err := ethclient.DialContext(ctx, wsURL)
	if err != nil {
		return err
	}
	defer client.Close()

	contract, err := oracle.NewOracle(common.HexToAddress(contractHex), client)
	if err != nil {
		return err
	}
	opts := &bind.CallOpts{Context: ctx}
	owner, err := contract.Owner(opts)
	if err != nil {
		return err
	}
	price, err := contract.BtcPrice(opts)
	if err != nil {
		return err
	}
	log.Printf("[read] contract=%s owner=%s btcPrice=%s", contractHex, owner.Hex(), price.String())
	return nil
}

func dialWithKey(ctx context.Context, wsURL, privKeyHex string) (*ethclient.Client, *ecdsa.PrivateKey, *big.Int, error) {
	cleaned := strings.TrimPrefix(strings.TrimSpace(privKeyHex), "0x")
	privateKey, err := crypto.HexToECDSA(cleaned)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("invalid private key: %w", err)
	}
	client, err := ethclient.DialContext(ctx, wsURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("dial %s: %w", wsURL, err)
	}
	chainID, err := client.ChainID(ctx)
	if err != nil {
		client.Close()
		return nil, nil, nil, fmt.Errorf("chain id: %w", err)
	}
	return client, privateKey, chainID, nil
}

func loadDotEnv(path string) {
	file, err := os.Open(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("[env] warning: unable to read %s: %v", path, err)
		}
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if os.Getenv(key) == "" && val != "" {
			_ = os.Setenv(key, val)
		}
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseDurationEnv(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func main() {
	loadDotEnv(".env")

	mode := flag.String("mode", "listen", "run mode: deploy, listen, trigger, or read")
	wsURL := flag.String("ws", envOrDefault("ETH_WS_URL", defaultWSURL), "WebSocket Ethereum RPC URL")
	contractAddr := flag.String("contract", os.Getenv("CONTRACT_ADDRESS"), "SimpleOracle contract address")
	privKey := flag.String("key", "", "hex private key override")
	apiURL := flag.String("api", envOrDefault("BINANCE_API_URL", defaultBinanceURL), "BTC price API URL")
	interval := flag.Duration("interval", parseDurationEnv("POLL_INTERVAL", defaultPollInterval), "periodic price update interval")
	burst := flag.Int("burst", 3, "number of rapid events to send in trigger mode")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch *mode {
	case "deploy":
		key := *privKey
		if key == "" {
			key = envOrDefault("ORACLE_PRIVATE_KEY", defaultAnvilKey)
		}
		err = runDeploy(ctx, *wsURL, key)
	case "listen":
		key := *privKey
		if key == "" {
			key = envOrDefault("ORACLE_PRIVATE_KEY", defaultAnvilKey)
		}
		err = runListen(ctx, *wsURL, *contractAddr, key, *apiURL, *interval)
	case "trigger":
		key := *privKey
		if key == "" {
			key = envOrDefault("TRIGGER_PRIVATE_KEY", defaultTriggerKey)
		}
		err = runTrigger(ctx, *wsURL, *contractAddr, key, *burst)
	case "read":
		err = runRead(ctx, *wsURL, *contractAddr)
	default:
		err = fmt.Errorf("unknown mode %q: expected deploy, listen, trigger, or read", *mode)
	}

	if err != nil {
		log.Fatal(err)
	}
}
