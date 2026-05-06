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
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	bn "nofx/provider/binance"
)

const (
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

const defaultCacheTTL = 5 * time.Minute

// SmartScorer is the local multi-factor coin scorer.
type SmartScorer struct {
	binanceClient *bn.Client
	excluded      map[string]bool

	// TTL cache to avoid re-scanning Binance every call
	cache     []ScoredCoin
	cacheTime time.Time
	cacheTTL  time.Duration
}

// New creates a SmartScorer backed by the shared Binance client.
func New() *SmartScorer {
	return &SmartScorer{
		binanceClient: bn.DefaultClient(),
		excluded:      bn.DefaultExcluded(),
		cacheTTL:      defaultCacheTTL,
	}
}

// GetTopCoins returns top N coins ranked by composite multi-factor score.
// Uses Binance public APIs only — no API key required.
// Results are cached for cacheTTL (default 5min) to avoid hammering Binance.
func (s *SmartScorer) GetTopCoins(limit int) ([]ScoredCoin, error) {
	if limit <= 0 {
		limit = 10
	}

	// ── TTL cache check ──────────────────────────────────────────────────
	if len(s.cache) > 0 && time.Since(s.cacheTime) < s.cacheTTL {
		result := s.cache
		if len(result) > limit {
			result = result[:limit]
		}
		log.Printf("✅ [SmartScorer] Serving %d coins from cache (%s ago, limit=%d)",
			len(result), time.Since(s.cacheTime).Round(time.Second), limit)
		return result, nil
	}

	// ── Live scan ────────────────────────────────────────────────────────
	log.Printf("🔍 [SmartScorer] Running live scan (limit=%d)...", limit)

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

	// Store full scored list in cache (before trimming to limit)
	s.cache = make([]ScoredCoin, len(candidates))
	copy(s.cache, candidates)
	s.cacheTime = time.Now()

	log.Printf("✅ [SmartScorer] Scan complete: %d scored coins, returning top %d", len(candidates), limit)

	// Return top N
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates, nil
}

// ── Step 1: Fetch & Filter (via shared Binance client) ─────────────────────

func (s *SmartScorer) fetchAndFilter() ([]ScoredCoin, error) {
	futures, spot, err := s.binanceClient.FetchAllTickers()
	if err != nil {
		return nil, err
	}

	// Build spot volume map for potential ratio scoring.
	spotMap := make(map[string]float64, len(spot))
	for _, t := range spot {
		spotMap[strings.ToUpper(t.Symbol)] = parseFloat(t.QuoteVolume)
	}

	var out []ScoredCoin
	for _, t := range futures {
		sym := strings.ToUpper(t.Symbol)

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

		changePct := parseFloat(t.PriceChange)
		last := parseFloat(t.LastPrice)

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

// ── Step 2: Deep Analysis (OI + Funding via shared Binance client) ────────

func (s *SmartScorer) deepAnalyze(candidates []ScoredCoin) {
	// Bulk-fetch funding rates once (ONE API call for ALL symbols)
	allFunding, err := s.binanceClient.FetchAllFundingRates()
	if err != nil {
		log.Printf("⚠️ [SmartScorer] Bulk funding fetch failed: %v (will use zero)", err)
		allFunding = make(map[string]float64)
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)

	for i := range candidates {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			sym := candidates[idx].Symbol

			// OI 24h change (returns %) — still per-symbol (Binance limitation)
			oiRate, _ := s.binanceClient.FetchOIChange(sym)
			candidates[idx].OIChangeRate = oiRate

			// Funding rate from bulk map — no more per-symbol API call!
			candidates[idx].FundingRate = allFunding[sym]
		}(i)
	}
	wg.Wait()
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

func parseFloat(s string) float64 {
	var v float64
	fmt.Sscanf(s, "%f", &v)
	return v
}
