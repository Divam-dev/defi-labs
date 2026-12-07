package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const defaultBinanceURL = "https://api.binance.com/api/v3/ticker/price?symbol=BTCUSDT"

// BinanceTickerResponse represents the ticker payload returned by Binance API.
type BinanceTickerResponse struct {
	Symbol string `json:"symbol"`
	Price  string `json:"price"`
}

// PriceFetcher retrieves the live BTC/USDT price from a Web2 HTTP endpoint.
type PriceFetcher struct {
	apiURL     string
	httpClient *http.Client
}

// NewPriceFetcher constructs a PriceFetcher targeting apiURL.
func NewPriceFetcher(apiURL string) *PriceFetcher {
	if strings.TrimSpace(apiURL) == "" {
		apiURL = defaultBinanceURL
	}
	return &PriceFetcher{
		apiURL:     apiURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// FetchBTCPrice fetches the latest BTC price and converts it to a rounded integer USD big.Int.
func (f *PriceFetcher) FetchBTCPrice(ctx context.Context) (*big.Int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.apiURL, nil)
	if err != nil {
		return nil, "", err
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, "", fmt.Errorf("price API returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var ticker BinanceTickerResponse
	if err := json.NewDecoder(resp.Body).Decode(&ticker); err != nil {
		return nil, "", fmt.Errorf("failed to decode price JSON: %w", err)
	}

	parsed, err := strconv.ParseFloat(strings.TrimSpace(ticker.Price), 64)
	if err != nil || parsed <= 0 {
		return nil, "", fmt.Errorf("invalid price value %q", ticker.Price)
	}

	rounded := int64(math.Round(parsed))
	return big.NewInt(rounded), ticker.Price, nil
}
