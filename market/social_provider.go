package market

import "time"

// SocialDataProvider defines the interface for social sentiment data providers.
// Implementations may source data from Binance Square, Twitter/X, etc.
type SocialDataProvider interface {
	// Name returns the provider identifier (e.g., "binance_square").
	Name() string

	// GetSocialHeat returns the top social heat entries, sorted by score descending.
	// windowMinutes controls the time window (e.g., 15 for a 15-minute heat window).
	// limit caps the number of entries returned (e.g., 20).
	GetSocialHeat(windowMinutes, limit int) ([]SocialHeatEntry, error)

	// GetTokenHeat returns social heat data for a single token.
	// Returns nil if no data is available for the symbol.
	GetTokenHeat(symbol string) (*SocialHeatData, error)

	// Start begins the background data collection goroutine.
	Start()

	// Stop signals the background collection to halt.
	Stop()
}

// SocialHeatEntry represents an aggregated social heat score for a single token.
type SocialHeatEntry struct {
	Symbol        string  `json:"symbol"`
	HeatScore     float64 `json:"heat_score"`
	Trend         string  `json:"trend"`          // ↑↑, ↑, —, ↓↓, ↓, 🆕
	TrendPctChange float64 `json:"trend_pct_change"` // percentage change vs previous window
}

// SocialHeatData represents detailed social metrics for a single token.
type SocialHeatData struct {
	Symbol        string    `json:"symbol"`
	HeatScore     float64   `json:"heat_score"`
	Mentions      int       `json:"mentions"`       // total post mentions
	UniquePosts   int       `json:"unique_posts"`
	UniqueAuthors int       `json:"unique_authors"`
	TotalLikes    int       `json:"total_likes"`
	TotalComments int       `json:"total_comments"`
	TotalShares   int       `json:"total_shares"`
	Trend         string    `json:"trend"`
	TrendPctChange float64  `json:"trend_pct_change"`
	WindowStart   time.Time `json:"window_start"`
	WindowEnd     time.Time `json:"window_end"`
	RecordedAt    time.Time `json:"recorded_at"`
}
