package api

import (
	"net/http"
	"strings"
	"time"

	"nofx/store"

	"github.com/gin-gonic/gin"
)

// handlePushHeatScores accepts social heat score data pushed from external
// scrapers (e.g. Binance Square Monitor) and persists it to the square_heat_scores table.
//
// POST /api/social/heat-scores
//
// Request body (JSON array):
//
//	[
//	  {
//	    "token":        "BTC",        // raw symbol, will be normalised to BTCUSDT
//	    "score":        85.5,         // raw heat score from the scraper
//	    "mentions":     12,
//	    "unique_posts": 8,
//	    "unique_authors": 6,
//	    "total_likes":    45,
//	    "total_comments": 23,
//	    "total_shares":    5
//	  }
//	]
func (s *Server) handlePushHeatScores(c *gin.Context) {
	var incoming []struct {
		Token         string  `json:"token"`
		Score         float64 `json:"score"`
		Mentions      int     `json:"mentions"`
		UniquePosts   int     `json:"unique_posts"`
		UniqueAuthors int     `json:"unique_authors"`
		TotalLikes    int     `json:"total_likes"`
		TotalComments int     `json:"total_comments"`
		TotalShares   int     `json:"total_shares"`
		Trend         string  `json:"trend"`
		TrendPct      float64 `json:"trend_pct"`
	}

	if err := c.ShouldBindJSON(&incoming); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		return
	}
	if len(incoming) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "empty array"})
		return
	}

	social := s.store.Social()
	if social == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "social store not initialised"})
		return
	}

	now := time.Now()
	scores := make([]*store.SquareHeatScore, 0, len(incoming))
	for _, r := range incoming {
		symbol := normaliseSymbol(r.Token)
		if symbol == "" {
			continue
		}
		scores = append(scores, &store.SquareHeatScore{
			Symbol:        symbol,
			HeatScore:     r.Score,
			Mentions:      r.Mentions,
			UniquePosts:   r.UniquePosts,
			UniqueAuthors: r.UniqueAuthors,
			TotalLikes:    r.TotalLikes,
			TotalComments: r.TotalComments,
			TotalShares:   r.TotalShares,
			Trend:         r.Trend,
			TrendPct:      r.TrendPct,
			RecordedAt:    now,
		})
	}

	if err := social.SaveHeatScores(scores); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"saved": len(scores)})
}

// normaliseSymbol converts raw tokens like "BTC" → "BTCUSDT".
func normaliseSymbol(raw string) string {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	if raw == "" {
		return ""
	}
	if strings.HasSuffix(raw, "USDT") {
		return raw
	}
	return raw + "USDT"
}
