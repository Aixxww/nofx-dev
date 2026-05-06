package binance

// Ticker24h is the unification of anomaly_scanner.ticker24h and smartscorer.binanceTicker.
type Ticker24h struct {
	Symbol       string `json:"symbol"`
	LastPrice    string `json:"lastPrice"`
	HighPrice    string `json:"highPrice"`
	LowPrice     string `json:"lowPrice"`
	PriceChange  string `json:"priceChangePercent"`
	QuoteVolume  string `json:"quoteVolume"`
}

// OIHistEntry is the superset of both scanner's OI history structs.
type OIHistEntry struct {
	Symbol               string `json:"symbol"`
	OpenInterest         string `json:"openInterest"`
	SumOpenInterestValue string `json:"sumOpenInterestValue"`
	Timestamp            int64  `json:"timestamp"`
}

// PremiumIndex is the superset of both scanner's premium/funding structs.
type PremiumIndex struct {
	Symbol          string `json:"symbol"`
	LastFundingRate string `json:"lastFundingRate"`
}
