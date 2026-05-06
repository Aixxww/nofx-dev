// Package binance provides a shared Binance Futures public API client.
// Consolidates duplicated fetch logic from anomaly_scanner.go and smart_scorer.go.
package binance

import (
	"net/http"
	"sync"
	"time"
)

// Client is a Binance Futures API client with rate limiting and symbol exclusions.
type Client struct {
	HTTPClient *http.Client
	rateTk     *time.Ticker // 83 ms/req ≈ 12 req/s, stays under 1200/min
	Excluded   map[string]bool
}

var (
	defaultClient     *Client
	defaultClientOnce sync.Once
)

// DefaultClient returns a package-level singleton Client (83ms rate limit).
// All consumers share the same rate limiter instead of competing independently.
func DefaultClient() *Client {
	defaultClientOnce.Do(func() {
		defaultClient = New()
	})
	return defaultClient
}

// New creates a default Client (83 ms rate limit, 15 s HTTP timeout,
// excludes BNBUSDT / FDUSDUSDT / BTCSTUSDT).
func New() *Client {
	rateTk := time.NewTicker(83 * time.Millisecond)
	rateTk.Stop() // drained on first call to waitRate
	return &Client{
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
		rateTk:     rateTk,
		Excluded:   DefaultExcluded(),
	}
}

// NewWithRateMs creates a Client with a custom rate‑limit interval (in ms).
func NewWithRateMs(rateMs int) *Client {
	rateTk := time.NewTicker(time.Duration(rateMs) * time.Millisecond)
	rateTk.Stop()
	return &Client{
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
		rateTk:     rateTk,
		Excluded:   DefaultExcluded(),
	}
}

// waitRate blocks until the next rate‑limit slot.
func (c *Client) waitRate() { <-c.rateTk.C }
