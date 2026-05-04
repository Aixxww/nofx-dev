// Package okx provides free public market data from OKX API v5.
// No API key required — all endpoints are public.
package okx

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultBaseURL = "https://www.okx.com"
	DefaultTimeout = 10 * time.Second
)

// Client is the OKX public data API client.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient creates an OKX data client.
func NewClient() *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		HTTPClient: &http.Client{
			Timeout: DefaultTimeout,
		},
	}
}

// OKX API standard response wrapper.
type response struct {
	Code string          `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// doGET performs a GET request and unmarshals the data field.
func (c *Client) doGET(path string, out interface{}) error {
	url := c.BaseURL + path

	resp, err := c.HTTPClient.Get(url)
	if err != nil {
		return fmt.Errorf("okx GET %s: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("okx read body: %w", err)
	}

	var wrapper response
	if err := json.Unmarshal(body, &wrapper); err != nil {
		return fmt.Errorf("okx parse response: %w", err)
	}

	if wrapper.Code != "0" {
		return fmt.Errorf("okx API error: code=%s msg=%s", wrapper.Code, wrapper.Msg)
	}

	if err := json.Unmarshal(wrapper.Data, out); err != nil {
		return fmt.Errorf("okx parse data: %w", err)
	}

	return nil
}

// ── Symbol helpers ──────────────────────────────────────────────────────────

// ToInstID converts Binance-style symbol (BTCUSDT) to OKX instId (BTC-USDT-SWAP).
func ToInstID(symbol string) string {
	s := strings.ToUpper(symbol)
	s = strings.TrimSuffix(s, "USDT")
	return s + "-USDT-SWAP"
}

// ToSpotInstID converts Binance-style symbol to OKX spot instId (BTC-USDT).
func ToSpotInstID(symbol string) string {
	s := strings.ToUpper(symbol)
	s = strings.TrimSuffix(s, "USDT")
	return s + "-USDT"
}

// FromInstID converts OKX instId (BTC-USDT-SWAP or BTC-USDT) to Binance-style (BTCUSDT).
func FromInstID(instID string) string {
	s := strings.TrimSuffix(instID, "-SWAP")
	s = strings.TrimSuffix(s, "-USDT")
	s = strings.ReplaceAll(s, "-", "")
	return strings.ToUpper(s) + "USDT"
}

// parseFloat is a helper for parsing OKX string numbers.
func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// parseInt64 is a helper for parsing OKX string timestamps.
func parseInt64(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}
