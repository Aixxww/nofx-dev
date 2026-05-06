package binance

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// ─── Generic JSON fetcher ────────────────────────────────────────────────────
// Standalone generic function (Go 1.24 workaround: methods cannot have type parameters).

func FetchJSON[T any](c *Client, url string) (T, error) {
	c.waitRate()
	var zero T

	resp, err := c.HTTPClient.Get(url)
	if err != nil {
		return zero, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return zero, fmt.Errorf("GET %s: HTTP %d: %s", url, resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return zero, fmt.Errorf("read body %s: %w", url, err)
	}

	var result T
	if err := json.Unmarshal(body, &result); err != nil {
		return zero, fmt.Errorf("unmarshal %s: %w", url, err)
	}
	return result, nil
}

// ─── Open Interest ───────────────────────────────────────────────────────────

// FetchOIChange returns 24h OI change as a percentage (e.g. 15.3 for +15.3%).
// Both anomaly_scanner and smart_scorer use the same formula.
func (c *Client) FetchOIChange(symbol string) (float64, error) {
	url := fmt.Sprintf("%s/futures/data/openInterestHist?symbol=%s&period=1h&limit=24",
		BinanceFapiURL, symbol)

	data, err := FetchJSON[[]OIHistEntry](c, url)
	if err != nil {
		return 0, err
	}
	if len(data) < 2 {
		return 0, nil
	}
	first, _ := strconv.ParseFloat(data[0].SumOpenInterestValue, 64)
	last, _ := strconv.ParseFloat(data[len(data)-1].SumOpenInterestValue, 64)
	if first <= 0 {
		return 0, nil
	}
	return (last - first) / first * 100, nil
}

// ─── Funding Rate ────────────────────────────────────────────────────────────

// FetchFundingRate returns the current funding rate as a raw fraction
// (e.g. 0.0001 for 0.01%).  Callers that need a percentage should multiply by 100.
func (c *Client) FetchFundingRate(symbol string) (float64, error) {
	url := fmt.Sprintf("%s/fapi/v1/premiumIndex?symbol=%s", BinanceFapiURL, symbol)

	data, err := FetchJSON[PremiumIndex](c, url)
	if err != nil {
		return 0, err
	}
	fr, _ := strconv.ParseFloat(data.LastFundingRate, 64)
	return fr, nil
}

// ─── 24h Tickers ────────────────────────────────────────────────────────────

// FetchAllTickers fetches futures and spot 24h tickers in parallel.
func (c *Client) FetchAllTickers() (futures, spot []Ticker24h, err error) {
	var (
		wg       sync.WaitGroup
		fErr, sErr error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		futures, fErr = FetchJSON[[]Ticker24h](c, BinanceFapiURL+"/fapi/v1/ticker/24hr")
	}()
	go func() {
		defer wg.Done()
		spot, sErr = FetchJSON[[]Ticker24h](c, BinanceApiURL+"/api/v3/ticker/24hr")
	}()
	wg.Wait()
	if fErr != nil {
		return nil, nil, fmt.Errorf("futures: %w", fErr)
	}
	if sErr != nil {
		return nil, nil, fmt.Errorf("spot: %w", sErr)
	}
	return futures, spot, nil
}

// FetchSpotMap returns a map of symbol → spot quote volume,
// used for the futures/spot volume ratio in anomaly_scanner.
func (c *Client) FetchSpotMap() (map[string]float64, error) {
	_, spot, err := c.FetchAllTickers()
	if err != nil {
		return nil, err
	}
	m := make(map[string]float64, len(spot))
	for _, t := range spot {
		v, _ := strconv.ParseFloat(t.QuoteVolume, 64)
		m[strings.ToUpper(t.Symbol)] = v
	}
	return m, nil
}

// FetchFundingRateHistory returns historical funding rate records.
func (c *Client) FetchFundingRateHistory(symbol string, limit int) ([]PremiumIndex, error) {
	if limit <= 0 {
		limit = 30
	}
	url := fmt.Sprintf("%s/fapi/v1/fundingRate?symbol=%s&limit=%d",
		BinanceFapiURL, symbol, limit)
	return FetchJSON[[]PremiumIndex](c, url)
}

// FetchAllFundingRates fetches current funding rates for ALL perpetual futures symbols
// in a SINGLE API call to /fapi/v1/premiumIndex.
// Returns map[symbol]fundingRate (raw fraction, e.g. 0.0001 for 0.01%).
// This replaces per-symbol FetchFundingRate calls and eliminates ~100 API calls per scan.
func (c *Client) FetchAllFundingRates() (map[string]float64, error) {
	url := BinanceFapiURL + "/fapi/v1/premiumIndex"
	data, err := FetchJSON[[]PremiumIndex](c, url)
	if err != nil {
		return nil, fmt.Errorf("FetchAllFundingRates: %w", err)
	}
	m := make(map[string]float64, len(data))
	for _, pi := range data {
		fr, _ := strconv.ParseFloat(pi.LastFundingRate, 64)
		m[pi.Symbol] = fr
	}
	return m, nil
}

// FindFloat extracts a float64 from a json.RawMessage that may be a quoted string or a number.
// Used by callers when deserializing Binance API responses.
func FindFloat(raw json.RawMessage) float64 {
	s := strings.Trim(string(raw), `"`)
	v, _ := strconv.ParseFloat(s, 64)
	return v
}
