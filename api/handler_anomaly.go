package api

import (
	"net/http"
	"strings"
	"time"

	"nofx/store"

	"github.com/gin-gonic/gin"
)

// handlePushAnomalySignals accepts structural anomaly signal data pushed from
// external scanners (e.g. SKILL 4D scanner) and persists it to the anomaly_signals table.
//
// POST /api/anomaly/signals
//
// Request body (JSON array):
//
//	[
//	  {
//	    "symbol":        "PEPEUSDT",
//	    "anomaly_score": 92.5,
//	    "phase":         "拉升前夕",
//	    "vol_ratio_score":    30,
//	    "oi_score":           30,
//	    "funding_rate_score": 20,
//	    "wick_score":         20,
//	    "vol_ratio":       8.5,
//	    "oi_change_rate":  0.25,
//	    "funding_rate":    -0.0008,
//	    "wick_detected":   true,
//	    "entry_low":       0.0000085,
//	    "entry_high":      0.0000105,
//	    "stop_loss":       0.0000078
//	  }
//	]
func (s *Server) handlePushAnomalySignals(c *gin.Context) {
	var incoming []struct {
		Symbol           string  `json:"symbol"`
		AnomalyScore     float64 `json:"anomaly_score"`
		Phase            string  `json:"phase"`
		VolRatioScore    float64 `json:"vol_ratio_score"`
		OIScore          float64 `json:"oi_score"`
		FundingRateScore float64 `json:"funding_rate_score"`
		WickScore        float64 `json:"wick_score"`
		VolRatio         float64 `json:"vol_ratio"`
		OIChangeRate     float64 `json:"oi_change_rate"`
		FundingRate      float64 `json:"funding_rate"`
		WickDetected     bool    `json:"wick_detected"`
		EntryLow         float64 `json:"entry_low"`
		EntryHigh        float64 `json:"entry_high"`
		StopLoss         float64 `json:"stop_loss"`
	}

	if err := c.ShouldBindJSON(&incoming); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		return
	}
	if len(incoming) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "empty array"})
		return
	}

	anomaly := s.store.Anomaly()
	if anomaly == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "anomaly store not initialised"})
		return
	}

	now := time.Now()
	signals := make([]*store.AnomalySignal, 0, len(incoming))
	for _, r := range incoming {
		sym := strings.ToUpper(strings.TrimSpace(r.Symbol))
		if sym == "" {
			continue
		}
		signals = append(signals, &store.AnomalySignal{
			Symbol:          sym,
			AnomalyScore:    r.AnomalyScore,
			Phase:           r.Phase,
			VolRatioScore:   r.VolRatioScore,
			OIScore:         r.OIScore,
			FundingRateScore: r.FundingRateScore,
			WickScore:       r.WickScore,
			VolRatio:        r.VolRatio,
			OIChangeRate:    r.OIChangeRate,
			FundingRate:     r.FundingRate,
			WickDetected:    r.WickDetected,
			EntryLow:        r.EntryLow,
			EntryHigh:       r.EntryHigh,
			StopLoss:        r.StopLoss,
			RecordedAt:      now,
		})
	}

	if err := anomaly.SaveSignals(signals); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"saved": len(signals)})
}
