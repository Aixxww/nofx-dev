package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ──────────────────────────────────────────────────────────────────────────────
// Types
// ──────────────────────────────────────────────────────────────────────────────

// AnomalySignal holds the result of a 4‑D anomaly scan for a single symbol.
type AnomalySignal struct {
	Symbol        string    `json:"symbol"`
	AnomalyScore  float64   `json:"anomaly_score"`
	Phase         string    `json:"phase"`
	VolRatioScore float64   `json:"vol_ratio_score"`
	OIScore       float64   `json:"oi_score"`
	FundingScore  float64   `json:"funding_rate_score"`
	WickScore     float64   `json:"wick_score"`
	Price         float64   `json:"price"`
	Change24h     float64   `json:"change_24h"`
	Volume24h     float64   `json:"volume_24h"`
	OIChangeRate  float64   `json:"oi_change_rate"`
	FundingRate   float64   `json:"funding_rate"`
	WickDetected  bool      `json:"wick_detected"`
	EntryLow      float64   `json:"entry_low"`
	EntryHigh     float64   `json:"entry_high"`
	StopLoss      float64   `json:"stop_loss"`
	High24h       float64   `json:"high_24h"`
	Low24h        float64   `json:"low_24h"`
	WickLow       float64   `json:"wick_low,omitempty"`
	RecordedAt    time.Time `json:"recorded_at"`
}

// candidate is the internal representation after macro filtering.
type candidate struct {
	Symbol     string
	Price      float64
	High       float64
	Low        float64
	Change     float64
	Volume     float64 // futures quoteVolume
	VolRatio   float64
	Amplitude  float64
}

// ──────────────────────────────────────────────────────────────────────────────
// AnomalyScanner
// ──────────────────────────────────────────────────────────────────────────────

// AnomalyScanner performs a 4‑dimensional anomaly scan on Binance futures.
type AnomalyScanner struct {
	httpClient *http.Client
	excluded   map[string]bool

	// Configurable thresholds (read from env vars with sensible defaults).
	volRatioThreshold    float64 // min vol ratio to qualify (default 5.0)
	oiSurgeThreshold     float64 // min OI change % (default 20.0)
	fundingRateThreshold float64 // max funding rate % to flag squeeze (default -0.05)
	maxAmplitudePct      float64 // max candle amplitude % (default 10.0)
	minFuturesVol        float64 // min futures quoteVolume (default 500000)
	maxFuturesVol        float64 // max futures quoteVolume (default 500000000)
	topN                 int     // final output count (default 10)
	wickBodyRatio        float64 // min wick/body ratio (default 2.5)
	alertScoreThreshold  int     // min score to be "interesting" (default 75)
}

// NewAnomalyScanner constructs a scanner with thresholds read from env vars.
// Env vars: ANOMALY_VOL_RATIO, ANOMALY_OI_SURGE, ANOMALY_FUNDING_RATE,
// ANOMALY_MAX_AMP, ANOMALY_MIN_FVOL, ANOMALY_MAX_FVOL, ANOMALY_TOP_N,
// ANOMALY_WICK_BODY, ANOMALY_ALERT_SCORE.
func NewAnomalyScanner() *AnomalyScanner {
	return &AnomalyScanner{
		httpClient:           &http.Client{Timeout: 15 * time.Second},
		excluded:             defaultExcluded(),
		volRatioThreshold:    envFloat("ANOMALY_VOL_RATIO", 5.0),
		oiSurgeThreshold:     envFloat("ANOMALY_OI_SURGE", 20.0),
		fundingRateThreshold: envFloat("ANOMALY_FUNDING_RATE", -0.05),
		maxAmplitudePct:      envFloat("ANOMALY_MAX_AMP", 10.0),
		minFuturesVol:        envFloat("ANOMALY_MIN_FVOL", 500000),
		maxFuturesVol:        envFloat("ANOMALY_MAX_FVOL", 500000000),
		topN:                 envInt("ANOMALY_TOP_N", 10),
		wickBodyRatio:        envFloat("ANOMALY_WICK_BODY", 2.5),
		alertScoreThreshold:  envInt("ANOMALY_ALERT_SCORE", 75),
	}
}

// defaultExcluded returns symbols that should always be skipped.
func defaultExcluded() map[string]bool {
	return map[string]bool{
		"BNBUSDT":  true,
		"FDUSDUSDT": true,
		"BTCSTUSDT": true,
	}
}

// ──────────────────────────────────────────────────────────────────────────────
// Scan — main entry point
// ──────────────────────────────────────────────────────────────────────────────

// Scan runs the full 4‑D anomaly scan and returns up to `limit` signals sorted
// by score descending. If limit <= 0, the scanner's configured topN is used.
func (s *AnomalyScanner) Scan(limit int) ([]AnomalySignal, error) {
	if limit <= 0 {
		limit = s.topN
	}
	log.Printf("🔍 [AnomalyScanner] Starting 4D scan (limit=%d)", limit)

	// Step 1 — fetch raw data.
	futuresTickers, spotTickers, err := s.fetchTickers()
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}
	log.Printf("📊 Fetched %d futures + %d spot tickers", len(futuresTickers), len(spotTickers))

	// Step 2 — macro filter.
	candidates := s.macroFilter(futuresTickers, spotTickers, 50)
	if len(candidates) == 0 {
		log.Printf("⚠️  [AnomalyScanner] No candidates passed macro filter")
		return nil, nil
	}
	log.Printf("✅ %d candidates passed macro filter", len(candidates))

	// Step 3 — deep analysis (parallel).
	signals := s.deepAnalysis(candidates)
	log.Printf("🔬 Deep analysis complete: %d signals", len(signals))

	// Step 4 + 5 — scoring & phasing already done inside deepAnalysis.
	// Sort by score descending.
	sort.Slice(signals, func(i, j int) bool {
		return signals[i].AnomalyScore > signals[j].AnomalyScore
	})

	// Trim to limit.
	if len(signals) > limit {
		signals = signals[:limit]
	}

	alerts := 0
	for _, sig := range signals {
		if int(sig.AnomalyScore) >= s.alertScoreThreshold {
			alerts++
		}
	}
	log.Printf("🏁 [AnomalyScanner] Scan complete: %d signals, %d above threshold %d",
		len(signals), alerts, s.alertScoreThreshold)
	return signals, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Step 1 — Fetch Tickers
// ──────────────────────────────────────────────────────────────────────────────

type ticker24h struct {
	Symbol        string `json:"symbol"`
	LastPrice     string `json:"lastPrice"`
	HighPrice     string `json:"highPrice"`
	LowPrice      string `json:"lowPrice"`
	PriceChange   string `json:"priceChangePercent"`
	QuoteVolume   string `json:"quoteVolume"`
}

func (s *AnomalyScanner) fetchTickers() ([]ticker24h, []ticker24h, error) {
	var (
		futures []ticker24h
		spot    []ticker24h
		wg      sync.WaitGroup
		errs    [2]error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		futures, errs[0] = fetchJSON[[]ticker24h](s.httpClient,
			"https://fapi.binance.com/fapi/v1/ticker/24hr")
	}()
	go func() {
		defer wg.Done()
		spot, errs[1] = fetchJSON[[]ticker24h](s.httpClient,
			"https://api.binance.com/api/v3/ticker/24hr")
	}()
	wg.Wait()
	if errs[0] != nil {
		return nil, nil, fmt.Errorf("futures: %w", errs[0])
	}
	if errs[1] != nil {
		return nil, nil, fmt.Errorf("spot: %w", errs[1])
	}
	return futures, spot, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Step 2 — Macro Filter
// ──────────────────────────────────────────────────────────────────────────────

// normalizeSymbol strips numeric prefixes like "1000" → PEPE from "1000PEPEUSDT".
var reNumericPrefix = regexp.MustCompile(`^\d+`)

func normalizeSymbol(raw string) string {
	return reNumericPrefix.ReplaceAllString(raw, "")
}

func (s *AnomalyScanner) macroFilter(futures, spot []ticker24h, capN int) []candidate {
	// Build spot index: symbol → quoteVolume.
	spotMap := make(map[string]float64, len(spot))
	for _, t := range spot {
		v, _ := strconv.ParseFloat(t.QuoteVolume, 64)
		spotMap[t.Symbol] = v
	}

	var out []candidate
	for _, ft := range futures {
		sym := ft.Symbol
		// Skip non-perpetual contracts (contain underscore).
		if strings.Contains(sym, "_") {
			continue
		}
		if s.excluded[sym] {
			continue
		}

		price, _ := strconv.ParseFloat(ft.LastPrice, 64)
		high, _ := strconv.ParseFloat(ft.HighPrice, 64)
		low, _ := strconv.ParseFloat(ft.LowPrice, 64)
		chg, _ := strconv.ParseFloat(ft.PriceChange, 64)
		qVol, _ := strconv.ParseFloat(ft.QuoteVolume, 64)

		// Volume guard.
		if qVol < s.minFuturesVol || qVol > s.maxFuturesVol {
			continue
		}
		if high <= 0 || low <= 0 || price <= 0 {
			continue
		}

		amplitude := (high - low) / low * 100
		if amplitude > s.maxAmplitudePct {
			continue
		}

		// Spot volume lookup for ratio.
		spotSym := sym // default: same
		normalized := normalizeSymbol(sym)
		if normalized != sym {
			// Try normalized (e.g. 1000PEPEUSDT → PEPEUSDT).
			if _, ok := spotMap[normalized+"USDT"]; ok {
				spotSym = normalized + "USDT"
			}
		}
		spotVol := spotMap[spotSym]
		if spotVol <= 0 {
			continue
		}

		volRatio := qVol / spotVol
		if volRatio < s.volRatioThreshold {
			continue
		}

		out = append(out, candidate{
			Symbol:    sym,
			Price:     price,
			High:      high,
			Low:       low,
			Change:    chg,
			Volume:    qVol,
			VolRatio:  volRatio,
			Amplitude: amplitude,
		})
	}

	// Sort by vol ratio descending, cap.
	sort.Slice(out, func(i, j int) bool {
		return out[i].VolRatio > out[j].VolRatio
	})
	if len(out) > capN {
		out = out[:capN]
	}
	return out
}

// ──────────────────────────────────────────────────────────────────────────────
// Step 3 — Deep Analysis (parallel)
// ──────────────────────────────────────────────────────────────────────────────

type deepResult struct {
	signal     AnomalySignal
	oiChange   float64
	fundingRate float64
	wickLow    float64
	wickDet    bool
}

func (s *AnomalyScanner) deepAnalysis(cands []candidate) []AnomalySignal {
	results := make([]deepResult, len(cands))

	// Semaphore: max 10 goroutines.
	sem := make(chan struct{}, 10)
	var wg sync.WaitGroup

	for i, c := range cands {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, cd candidate) {
			defer func() { <-sem; wg.Done() }()
			results[idx] = s.analyzeSymbol(cd, idx, len(cands))
		}(i, c)
	}
	wg.Wait()

	// Score & phase.
	signals := make([]AnomalySignal, 0, len(results))
	for _, r := range results {
		sig := r.signal
		// Step 4 — Scoring.
		sig.VolRatioScore, sig.OIScore, sig.FundingScore, sig.WickScore =
			s.computeScores(sig)
		total := sig.VolRatioScore + sig.OIScore + sig.FundingScore + sig.WickScore
		sig.AnomalyScore = math.Min(total, 100)

		// Step 5 — Phase & action levels.
		sig.Phase, sig.EntryLow, sig.EntryHigh, sig.StopLoss =
			s.computePhaseAndLevels(sig, r)
		sig.RecordedAt = time.Now().UTC()

		signals = append(signals, sig)
	}
	return signals
}

func (s *AnomalyScanner) analyzeSymbol(cd candidate, idx, total int) deepResult {
	log.Printf("🔬 [%d/%d] Analyzing %s (vol_ratio=%.1f)", idx+1, total, cd.Symbol, cd.VolRatio)

	r := deepResult{
		signal: AnomalySignal{
			Symbol:        cd.Symbol,
			Price:         cd.Price,
			Change24h:     cd.Change,
			Volume24h:     cd.Volume,
			High24h:       cd.High,
			Low24h:        cd.Low,
			VolRatioScore: cd.VolRatio, // carry raw ratio; overwritten by scoring
		},
	}

	var wg sync.WaitGroup

	// OI history.
	wg.Add(1)
	go func() {
		defer wg.Done()
		oiRate, err := s.fetchOIChange(cd.Symbol)
		if err != nil {
			log.Printf("  ⚠️ OI error for %s: %v", cd.Symbol, err)
			return
		}
		r.oiChange = oiRate
	}()
	time.Sleep(50 * time.Millisecond)

	// Funding rate.
	wg.Add(1)
	go func() {
		defer wg.Done()
		fr, err := s.fetchFundingRate(cd.Symbol)
		if err != nil {
			log.Printf("  ⚠️ Funding error for %s: %v", cd.Symbol, err)
			return
		}
		r.fundingRate = fr
	}()
	time.Sleep(50 * time.Millisecond)

	// Wick detection.
	wg.Add(1)
	go func() {
		defer wg.Done()
		low, detected, err := s.fetchWickDetection(cd.Symbol)
		if err != nil {
			log.Printf("  ⚠️ Wick error for %s: %v", cd.Symbol, err)
			return
		}
		r.wickLow = low
		r.wickDet = detected
	}()

	wg.Wait()

	r.signal.OIChangeRate = r.oiChange
	r.signal.FundingRate = r.fundingRate
	r.signal.WickDetected = r.wickDet
	r.signal.WickLow = r.wickLow
	return r
}

// ──────────────────────────────────────────────────────────────────────────────
// Binance API Fetchers
// ──────────────────────────────────────────────────────────────────────────────

type oiHistEntry struct {
	Symbol               string `json:"symbol"`
	OpenInterest         string `json:"openInterest"`
	SumOpenInterestValue string `json:"sumOpenInterestValue"`
	Timestamp            int64  `json:"timestamp"`
}

func (s *AnomalyScanner) fetchOIChange(symbol string) (float64, error) {
	url := fmt.Sprintf("https://fapi.binance.com/futures/data/openInterestHist?symbol=%s&period=1h&limit=24", symbol)
	data, err := fetchJSON[[]oiHistEntry](s.httpClient, url)
	if err != nil {
		return 0, err
	}
	if len(data) < 2 {
		return 0, nil
	}
	firstVal, _ := strconv.ParseFloat(data[0].SumOpenInterestValue, 64)
	lastVal, _ := strconv.ParseFloat(data[len(data)-1].SumOpenInterestValue, 64)
	if firstVal <= 0 {
		return 0, nil
	}
	return (lastVal - firstVal) / firstVal * 100, nil
}

type premiumIndex struct {
	Symbol          string `json:"symbol"`
	LastFundingRate string `json:"lastFundingRate"`
}

func (s *AnomalyScanner) fetchFundingRate(symbol string) (float64, error) {
	url := fmt.Sprintf("https://fapi.binance.com/fapi/v1/premiumIndex?symbol=%s", symbol)
	data, err := fetchJSON[premiumIndex](s.httpClient, url)
	if err != nil {
		return 0, err
	}
	fr, _ := strconv.ParseFloat(data.LastFundingRate, 64)
	return fr * 100, // return as percentage
		nil
}

// kline: [openTime, open, high, low, close, volume, closeTime, ...]
func (s *AnomalyScanner) fetchWickDetection(symbol string) (wickLow float64, detected bool, err error) {
	url := fmt.Sprintf("https://fapi.binance.com/fapi/v1/klines?symbol=%s&interval=4h&limit=42", symbol)
	data, err := fetchJSON[[][]json.RawMessage](s.httpClient, url)
	if err != nil {
		return 0, false, err
	}

	for _, k := range data {
		if len(k) < 5 {
			continue
		}
		open := jsonToFloat(k[1])
		high := jsonToFloat(k[2])
		low := jsonToFloat(k[3])
		close_ := jsonToFloat(k[4])

		if high <= 0 || low <= 0 || open <= 0 || close_ <= 0 {
			continue
		}

		body := math.Abs(close_ - open)
		if body < 1e-12 {
			body = 1e-12 // avoid division by zero
		}

		// Lower wick = min(open, close) - low.
		lowerWick := math.Min(open, close_) - low
		// Upper wick = high - max(open, close).
		upperWick := high - math.Max(open, close_)

		// Detect a liquidity sweep: long lower wick relative to body.
		if lowerWick > body*s.wickBodyRatio {
			detected = true
			if wickLow == 0 || low < wickLow {
				wickLow = low
			}
		}
		// Also catch upper wick sweeps (sell-side liquidity grab).
		if upperWick > body*s.wickBodyRatio {
			detected = true
			if wickLow == 0 || low < wickLow {
				wickLow = low
			}
		}
	}
	return wickLow, detected, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Step 4 — Scoring
// ──────────────────────────────────────────────────────────────────────────────

func (s *AnomalyScanner) computeScores(sig AnomalySignal) (vol, oi, funding, wick float64) {
	// Volume Ratio (max 30).
	if sig.Volume24h > 0 {
		ratio := sig.VolRatioScore // attached from candidate below; fallback via recalc
		_ = ratio
	}
	// Compute vol ratio score: we stored it in VolRatioScore during candidate pass.
	// Actually — recompute from signal fields that are set.
	// We'll set VolRatioScore properly here based on the candidate's volRatio
	// which we need to carry through. For now, use the ratio we stored.
	vol = 0
	if sig.VolRatioScore >= s.volRatioThreshold*2 {
		vol = 30
	} else if sig.VolRatioScore >= s.volRatioThreshold {
		vol = 15
	}

	// OI Stealth (max 30).
	oi = 0
	oiRate := sig.OIChangeRate
	if oiRate >= 20 {
		oi = 30
	} else if oiRate >= 12 {
		oi = 18
	}

	// Funding Squeeze (max 20). Negative funding = shorts pay longs.
	funding = 0
	if sig.FundingRate <= s.fundingRateThreshold {
		funding = 20
	} else if sig.FundingRate <= s.fundingRateThreshold/2 {
		funding = 10
	}

	// Wick Sweep (max 20).
	wick = 0
	if sig.WickDetected {
		wick = 20
	}
	return
}

// ──────────────────────────────────────────────────────────────────────────────
// Step 5 — Phase & Action Levels
// ──────────────────────────────────────────────────────────────────────────────

func (s *AnomalyScanner) computePhaseAndLevels(sig AnomalySignal, r deepResult) (phase string, entryLow, entryHigh, stopLoss float64) {
	score := sig.AnomalyScore

	switch {
	case score >= 90 && sig.WickDetected:
		phase = "拉升前夕"
	case score >= 80 && sig.OIChangeRate >= s.oiSurgeThreshold:
		phase = "诱空蓄势末期"
	case score >= float64(s.alertScoreThreshold):
		phase = "底仓潜伏吸筹"
	default:
		if score >= 50 {
			phase = "初筛通过"
		} else {
			phase = "信号不足"
		}
	}

	price := sig.Price
	ampPct := (sig.High24h - sig.Low24h)
	if sig.Low24h > 0 {
		ampPct = ampPct / sig.Low24h * 100
	}

	if score >= float64(s.alertScoreThreshold) {
		entryLow = price * (1 - ampPct/200) // half amplitude below
		entryHigh = price * 1.01

		if r.wickLow > 0 {
			stopLoss = r.wickLow * 0.98
		} else if sig.Low24h > 0 {
			stopLoss = sig.Low24h * 0.97
		}
	}
	return
}

// ──────────────────────────────────────────────────────────────────────────────
// Helpers
// ──────────────────────────────────────────────────────────────────────────────

// fetchJSON performs a GET request and unmarshals the JSON response.
func fetchJSON[T any](client *http.Client, url string) (T, error) {
	var zero T
	resp, err := client.Get(url)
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

// jsonToFloat extracts a float64 from a json.RawMessage that may be a
// quoted string or a number.
func jsonToFloat(raw json.RawMessage) float64 {
	s := strings.Trim(string(raw), `"`)
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// envFloat reads a float64 from env with fallback.
func envFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

// envInt reads an int from env with fallback.
func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// ──────────────────────────────────────────────────────────────────────────────
// VolRatioField — helper to carry the raw ratio through scoring.
// The computeScores function needs the actual ratio, not just the allocated
// score. We store the raw ratio in VolRatioScore and overwrite it with the
// final "points" value during scoring. This is a deliberate side‑effect.
// ──────────────────────────────────────────────────────────────────────────────

// The Scan pipeline uses VolRatioScore in a dual‑purpose way:
//   1. Before scoring: holds the raw vol_ratio (e.g. 8.3)
//   2. After scoring:  holds the points (0 / 15 / 30)
//
// This matches the Python scanner's approach where one field carries both
// meanings across pipeline stages. A cleaner approach would use separate
// fields, but we mirror scanner.py for fidelity.
