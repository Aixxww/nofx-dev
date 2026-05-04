package okx

import "fmt"

// Ticker represents 24h ticker data from OKX.
type Ticker struct {
	InstID    string `json:"instId"`
	InstType  string `json:"instType"`
	Last      string `json:"last"`       // Latest price
	LastSz    string `json:"lastSz"`     // Latest size
	AskPx     string `json:"askPx"`      // Best ask price
	AskSz     string `json:"askSz"`      // Best ask size
	BidPx     string `json:"bidPx"`      // Best bid price
	BidSz     string `json:"bidSz"`      // Best bid size
	Open24h   string `json:"open24h"`    // Open price 24h ago
	High24h   string `json:"high24h"`    // Highest price 24h
	Low24h    string `json:"low24h"`     // Lowest price 24h
	VolCcy24h string `json:"volCcy24h"`  // 24h volume in quote currency
	Vol24h    string `json:"vol24h"`     // 24h volume in base currency
	TS        string `json:"ts"`         // Timestamp (ms)
}

// GainerItem is a simplified structure for top gainers/losers.
type GainerItem struct {
	Symbol      string  // Normalized XXXUSDT symbol
	InstID      string  // OKX instId
	Price       float64 // Current price
	Change24h   float64 // 24h price change percent
	Volume24h   float64 // 24h volume (quote currency)
	High24h     float64 // 24h high
	Low24h      float64 // 24h low
}

// GetTickers fetches all tickers for a given instrument type (SWAP, SPOT, FUTURES).
func (c *Client) GetTickers(instType string) ([]Ticker, error) {
	path := fmt.Sprintf("/api/v5/market/tickers?instType=%s", instType)
	var tickers []Ticker
	if err := c.doGET(path, &tickers); err != nil {
		return nil, err
	}
	return tickers, nil
}

// GetTicker fetches a single ticker by instId.
func (c *Client) GetTicker(instID string) (*Ticker, error) {
	path := fmt.Sprintf("/api/v5/market/ticker?instId=%s", instID)
	var tickers []Ticker
	if err := c.doGET(path, &tickers); err != nil {
		return nil, err
	}
	if len(tickers) == 0 {
		return nil, fmt.Errorf("okx: no ticker data for %s", instID)
	}
	return &tickers[0], nil
}

// GetGainers fetches SWAP tickers and returns top N by 24h price change.
// Positive change = gainers, negative = losers.
func (c *Client) GetGainers(limit int) ([]GainerItem, error) {
	tickers, err := c.GetTickers("SWAP")
	if err != nil {
		return nil, err
	}

	var items []GainerItem
	for _, t := range tickers {
		openPx := parseFloat(t.Open24h)
		lastPx := parseFloat(t.Last)
		if openPx <= 0 || lastPx <= 0 {
			continue
		}
		changePct := ((lastPx - openPx) / openPx) * 100

		items = append(items, GainerItem{
			Symbol:    FromInstID(t.InstID),
			InstID:    t.InstID,
			Price:     lastPx,
			Change24h: changePct,
			Volume24h: parseFloat(t.VolCcy24h),
			High24h:   parseFloat(t.High24h),
			Low24h:    parseFloat(t.Low24h),
		})
	}

	// Sort by change descending (top gainers first)
	sortGainersDesc(items)

	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

// GetLosers fetches SWAP tickers and returns bottom N by 24h price change.
func (c *Client) GetLosers(limit int) ([]GainerItem, error) {
	tickers, err := c.GetTickers("SWAP")
	if err != nil {
		return nil, err
	}

	var items []GainerItem
	for _, t := range tickers {
		openPx := parseFloat(t.Open24h)
		lastPx := parseFloat(t.Last)
		if openPx <= 0 || lastPx <= 0 {
			continue
		}
		changePct := ((lastPx - openPx) / openPx) * 100

		items = append(items, GainerItem{
			Symbol:    FromInstID(t.InstID),
			InstID:    t.InstID,
			Price:     lastPx,
			Change24h: changePct,
			Volume24h: parseFloat(t.VolCcy24h),
			High24h:   parseFloat(t.High24h),
			Low24h:    parseFloat(t.Low24h),
		})
	}

	// Sort by change ascending (biggest losers first)
	sortGainersAsc(items)

	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

// GetTopVolumeSymbols returns the top N symbols by 24h volume (SWAP).
func (c *Client) GetTopVolumeSymbols(limit int) ([]string, error) {
	tickers, err := c.GetTickers("SWAP")
	if err != nil {
		return nil, err
	}

	items := make([]struct {
		instID string
		vol    float64
	}, 0, len(tickers))

	for _, t := range tickers {
		vol := parseFloat(t.VolCcy24h)
		if vol <= 0 {
			continue
		}
		items = append(items, struct {
			instID string
			vol    float64
		}{t.InstID, vol})
	}

	// Sort by volume descending
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].vol > items[i].vol {
				items[i], items[j] = items[j], items[i]
			}
		}
	}

	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}

	symbols := make([]string, len(items))
	for i, item := range items {
		symbols[i] = FromInstID(item.instID)
	}
	return symbols, nil
}

// sortGainersDesc sorts slice by Change24h descending.
func sortGainersDesc(items []GainerItem) {
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].Change24h > items[i].Change24h {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
}

// sortGainersAsc sorts slice by Change24h ascending.
func sortGainersAsc(items []GainerItem) {
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].Change24h < items[i].Change24h {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
}
