// Package smartscorer provides a local multi-factor coin scoring engine
// using Binance public APIs only — no API key, no external dependency.
// Replaces the deprecated NofxOS AI500 data source.
//
// 4-factor model:
//   - Volume (30%): 24h quote volume rank
//   - Momentum (25%): 24h price change %
//   - OI Buildup (30%): 24h OI change rate
//   - Funding Sentiment (15%): negative funding = long fuel
package smartscorer

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	binanceFAPI = "https://fapi.binance.com"
	binanceAPI  = "https://api.binance.com"
	httpTimeout = 15 * time.Second

	// Filter thresholds (same as anomaly scanner)
	minQuoteVolume = 500_000.0     // Minimum 24h quote volume in USDT
	maxQuoteVolume = 500_000_000.0 // Maximum (avoid whale caps)
	maxAmplitude   = 15.0          // Max (high-low)/low in %

	// Default weights
	wVolume   = 0.30
	wMomentum = 0.25
	wOI       = 0.30
	wFunding  = 0.15
)

// excludeSymbolsUSDT are non-trading coins
var excludeSymbolsUSDT = map[string]bool{
	"BNBUSDT":   true,
	"FDUSDUSDT": true,
	"BTCSTUSDT": true,
}

// ScoredCoin holds all scoring data and raw market metrics for a coin.
type ScoredCoin struct {
	Symbol        string
	Score         float64 // Composite 0-100
	VolumeScore   float64 // 0-1
	MomentumScore float64 // 0-1
	OIScore       float64 // 0-1
	FundingScore  float64 // 0-1
	Price         float64
	Change24h     float64 // %
	Volume24h     float64 // quote volume
	OIChangeRate  float64 // 24h OI change %
	FundingRate   float64 // current funding rate (fractional)
}

// SmartScorer is the local multi-factor coin scorer.
type SmartScorer struct {
	httpClient *http.Client
	excluded   map[string]bool
}

// New creates a SmartScorer with default config.
func New() *SmartScorer {
	return &SmartScorer{
		httpClient: &http.Client{Timeout: httpTimeout},
		excluded:   excludeSymbolsUSDT,
	}
}

// GetTopCoins returns top N coins ranked by composite multi-factor score.
// Uses Binance public APIs only — no API key required.
func (s *SmartScorer) GetTopCoins(limit int) ([]ScoredCoin, error) {
	if limit <= 0 {
		limit = 10
	}

	// Step 1: Fetch all Binance Futures 24hr tickers
	candidates, err := s.fetchAndFilter()
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}
	if len(candidates) == 0 {
		return []ScoredCoin{}, nil
	}

	// Cap at 50 candidates to be nice to Binance API (OI fetch is per-symbol)
	if len(candidates) > 50 {
		candidates = candidates[:50]
	}

	// Step 2: Deep analysis — parallel OI + funding fetch
	s.deepAnalyze(candidates)

	// Step 3: Normalize and score
	s.computeScores(candidates)

	// Sort by score descending
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Score > candidates[j].Score
	})

	// Return top N
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates, nil
}

// ── Binance Ticker Types ────────────────────────────────────────────────

type binanceTicker struct {
	Symbol          string `json:"symbol"`
	LastPrice       string `json:"lastPrice"`
	HighPrice       string `json:"highPrice"`
	LowPrice        string `json:"lowPrice"`
	QuoteVolume     string `json:"quoteVolume"`
	PriceChangePct  string `json:"priceChangePercent"`
}

// ── Step 1: Fetch & Filter ───────────────────────────────────────────────

func (s *SmartScorer) fetchAndFilter() ([]ScoredCoin, error) {
	var tickers []binanceTicker
	url := binanceFAPI + "/fapi/v1/ticker/24hr"
	if err := s.getJSON(url, &tickers); err != nil {
		return nil, err
	}

	// Also fetch spot for volume ratio (optional enrichment)
	spotMap, _ := s.fetchSpotMap()

	var out []ScoredCoin
	for _, t := range tickers {
		sym := strings.ToUpper(t.Symbol)

		// Skip non-perpetual (contains underscore: e.g. BTCUSDT_240329)
		if strings.Contains(sym, "_") {
			continue
		}
		if !strings.HasSuffix(sym, "USDT") {
			continue
		}
		if s.excluded[sym] {
			continue
		}

		quoteVol := parseFloat(t.QuoteVolume)
		if quoteVol < minQuoteVolume || quoteVol > maxQuoteVolume {
			continue
		}
		high := parseFloat(t.HighPrice)
		low := parseFloat(t.LowPrice)
		if low <= 0 || high <= 0 {
			continue
		}
		amplitude := (high - low) / low * 100
		if amplitude > maxAmplitude {
			continue
		}

		changePct := parseFloat(t.PriceChangePct)
		last := parseFloat(t.LastPrice)

		// Penalize extremely volatile coins (set momentum to 0)
		// But still include them in candidates for volume/OI scoring

		c := ScoredCoin{
			Symbol:    sym,
			Price:     last,
			Change24h: changePct,
			Volume24h: quoteVol,
		}

		_ = spotMap // reserved for futures/spot ratio scoring

		out = append(out, c)
	}

	// Sort by volume descending to pick top 50 for deep analysis
	sort.Slice(out, func(i, j int) bool {
		return out[i].Volume24h > out[j].Volume24h
	})

	return out, nil
}

func (s *SmartScorer) fetchSpotMap() (map[string]float64, error) {
	type spotTicker struct {
		Symbol      string `json:"symbol"`
		QuoteVolume string `json:"quoteVolume"`
	}
	var tickers []spotTicker
	if err := s.getJSON(binanceAPI+"/api/v3/ticker/24hr", &tickers); err != nil {
		return nil, err
	}
	m := make(map[string]float64, len(tickers))
	for _, t := range tickers {
		m[strings.ToUpper(t.Symbol)] = parseFloat(t.QuoteVolume)
	}
	return m, nil
}

// ── Step 2: Deep Analysis (OI + Funding) ─────────────────────────────────

func (s *SmartScorer) deepAnalyze(candidates []ScoredCoin) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8) // max 8 parallel requests

	for i := range candidates {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			sym := candidates[idx].Symbol

			// OI 24h change
			oiRate, _ := s.fetchOIChange(sym)
			candidates[idx].OIChangeRate = oiRate

			// Funding rate
			fr, _ := s.fetchFundingRate(sym)
			candidates[idx].FundingRate = fr
		}(i)
	}
	wg.Wait()
}

// fetchOIChange returns 24h OI change rate (%) using /futures/data/openInterestHist
func (s *SmartScorer) fetchOIChange(symbol string) (float64, error) {
	url := fmt.Sprintf("%s/futures/data/openInterestHist?symbol=%s&period=1h&limit=24",
		binanceFAPI, symbol)

	type oiEntry struct {
		SumOpenInterestValue string `json:"sumOpenInterestValue"`
	}
	var data []oiEntry
	if err := s.getJSON(url, &data); err != nil || len(data) < 2 {
		return 0, err
	}

	first := parseFloat(data[0].SumOpenInterestValue)
	last := parseFloat(data[len(data)-1].SumOpenInterestValue)
	if first <= 0 {
		return 0, nil
	}
	return (last - first) / first * 100, nil // %
}

// fetchFundingRate returns the current funding rate (fractional)
func (s *SmartScorer) fetchFundingRate(symbol string) (float64, error) {
	url := fmt.Sprintf("%s/fapi/v1/premiumIndex?symbol=%s", binanceFAPI, symbol)

	type premium struct {
		LastFundingRate string `json:"lastFundingRate"`
	}
	var data premium
	if err := s.getJSON(url, &data); err != nil {
		return 0, err
	}
	return parseFloat(data.LastFundingRate), nil
}

// ── Step 3: Normalize & Score ────────────────────────────────────────────

func (s *SmartScorer) computeScores(coins []ScoredCoin) {
	if len(coins) == 0 {
		return
	}

	// Normalize each factor to 0-1 range
	volMin, volMax := minMaxVolume(coins)
	momMin, momMax := minMaxMomentum(coins)
	oiMin, oiMax := minMaxOI(coins)
	frMin, frMax := minMaxFunding(coins)

	for i := range coins {
		c := &coins[i]

		// Volume: higher is better
		c.VolumeScore = normalize(volMin, volMax, c.Volume24h)

		// Momentum: absolute change % (both up and down are interesting)
		absMom := math.Abs(c.Change24h)
		c.MomentumScore = normalize(momMin, momMax, absMom)

		// OI: higher OI change = more accumulation/distribution
		// Positive OI + negative funding = bullish setup (shorts building + negative funding = squeeze fuel)
		c.OIScore = normalize(oiMin, oiMax, c.OIChangeRate)

		// Funding: negative funding is better for longs (squeeze fuel)
		// More negative = better for long setup → use negative normalization
		// So funding score = how much below 0 (more negative = higher score)
		// Convert: score = 1 - normalize(frMin, frMax, rate)  -> wrong
		// Actually: we want negative rates to score high
		// Invert: use (max - val) to flip
		if frMax == frMin {
			c.FundingScore = 0.5
		} else {
			c.FundingScore = (frMax - c.FundingRate) / (frMax - frMin)
		}

		// Composite score (0-100)
		c.Score = (c.VolumeScore*wVolume +
			c.MomentumScore*wMomentum +
			c.OIScore*wOI +
			c.FundingScore*wFunding) * 100

		// Round to 2 decimal places
		c.Score = math.Round(c.Score*100) / 100
	}
}

// ── Helpers ───────────────────────────────────────────────────────────────

func normalize(min, max, val float64) float64 {
	if max <= min {
		return 0.5
	}
	n := (val - min) / (max - min)
	if n < 0 {
		return 0
	}
	if n > 1 {
		return 1
	}
	return n
}

func minMaxVolume(coins []ScoredCoin) (float64, float64) {
	min, max := math.MaxFloat64, -math.MaxFloat64
	for _, c := range coins {
		if c.Volume24h < min {
			min = c.Volume24h
		}
		if c.Volume24h > max {
			max = c.Volume24h
		}
	}
	return min, max
}

func minMaxMomentum(coins []ScoredCoin) (float64, float64) {
	min, max := math.MaxFloat64, -math.MaxFloat64
	for _, c := range coins {
		v := math.Abs(c.Change24h)
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	return min, max
}

func minMaxOI(coins []ScoredCoin) (float64, float64) {
	min, max := math.MaxFloat64, -math.MaxFloat64
	for _, c := range coins {
		if c.OIChangeRate < min {
			min = c.OIChangeRate
		}
		if c.OIChangeRate > max {
			max = c.OIChangeRate
		}
	}
	return min, max
}

func minMaxFunding(coins []ScoredCoin) (float64, float64) {
	min, max := math.MaxFloat64, -math.MaxFloat64
	for _, c := range coins {
		if c.FundingRate < min {
			min = c.FundingRate
		}
		if c.FundingRate > max {
			max = c.FundingRate
		}
	}
	return min, max
}

func (s *SmartScorer) getJSON(url string, out interface{}) error {
	resp, err := s.httpClient.Get(url)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func parseFloat(s string) float64 {
	var v float64
	fmt.Sscanf(s, "%f", &v)
	return v
}
