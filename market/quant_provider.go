package market

import "fmt"

// QuantDataProvider defines the interface for quantitative data providers.
// Implementations include NofxOS (paid, feature-rich) and OKX (free, basic).
type QuantDataProvider interface {
	// Name returns the provider identifier (e.g., "nofxos", "okx")
	Name() string

	// GetCoinData fetches quantitative data for a single coin symbol.
	// Returns nil if data is not available for the given symbol.
	GetCoinData(symbol string, include string) (*QuantCoinData, error)

	// GetAIRatedCoins returns AI-rated top coins (equivalent to AI500).
	// Returns an empty list if the provider does not support this feature.
	GetAIRatedCoins(limit int) ([]string, error)

	// GetOIRanking returns open interest ranking data.
	// Returns nil if the provider does not support this feature.
	GetOIRanking(duration string, limit int) (*OIRankingResult, error)

	// GetNetFlowRanking returns fund flow ranking data.
	// Returns nil if the provider does not support this feature.
	GetNetFlowRanking(duration string, limit int) (*NetFlowRankingResult, error)

	// GetPriceRanking returns price gainers/losers ranking.
	// Returns nil if the provider does not support this feature.
	GetPriceRanking(duration string, limit int) (*PriceRankingResult, error)
}

// QuantCoinData represents quantitative data for a single coin
type QuantCoinData struct {
	Symbol      string
	Price       float64
	PriceChange map[string]float64 // duration → change%
	OI          map[string]*QuantOIData
	Netflow     *QuantNetflowData
}

// QuantOIData represents open interest data
type QuantOIData struct {
	CurrentOI float64
	Delta     map[string]*QuantOIDelta
}

// QuantOIDelta represents OI change data
type QuantOIDelta struct {
	OIDelta        float64
	OIDeltaValue   float64
	OIDeltaPercent float64
}

// QuantNetflowData represents fund flow data
type QuantNetflowData struct {
	Institution *QuantFlowType
	Personal    *QuantFlowType
}

// QuantFlowType represents flow data by type
type QuantFlowType struct {
	Future map[string]float64
	Spot   map[string]float64
}

// OIRankingResult represents OI ranking response
type OIRankingResult struct {
	TopPositions  []QuantRankEntry
	LowPositions  []QuantRankEntry
}

// NetFlowRankingResult represents net flow ranking response
type NetFlowRankingResult struct {
	InstitutionFutureTop []QuantRankEntry
	InstitutionFutureLow []QuantRankEntry
	PersonalFutureTop    []QuantRankEntry
	PersonalFutureLow    []QuantRankEntry
}

// PriceRankingResult represents price ranking response
type PriceRankingResult struct {
	Durations map[string]*PriceRankDuration
}

// PriceRankDuration represents price ranking for a duration
type PriceRankDuration struct {
	Gainers []QuantRankEntry
	Losers  []QuantRankEntry
}

// QuantRankEntry represents a single ranking entry
type QuantRankEntry struct {
	Symbol           string
	Rank             int
	Value            float64
	ChangePercent    float64
	PriceChangePercent float64
}

// UnsupportedFeatureError indicates a provider does not support the requested feature
type UnsupportedFeatureError struct {
	Provider string
	Feature  string
}

func (e *UnsupportedFeatureError) Error() string {
	return fmt.Sprintf("provider %q does not support feature %q", e.Provider, e.Feature)
}

// nofxosProvider wraps the existing NofxOS client as a QuantDataProvider
// OKX provider can be added similarly when integrated into the kernel
