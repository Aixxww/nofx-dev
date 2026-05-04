package okx

import "fmt"

// OISnapshot represents open interest data from OKX.
type OISnapshot struct {
	InstID   string `json:"instId"`
	InstType string `json:"instType"`
	OI       string `json:"oi"`      // Open interest in contracts
	OICcy    string `json:"oiCcy"`   // Open interest in base currency
	OIUsd    string `json:"oiUsd"`   // Open interest in USD
	TS       string `json:"ts"`      // Timestamp (ms)
}

// OIHistoryItem represents a single OI history data point.
// OKX returns positional arrays: [ts, oi, oiCcy, oiUsd]
type OIHistoryItem struct {
	Timestamp int64
	OI        float64
	OIUsd     float64
}

// GetOpenInterest fetches current open interest for a swap instrument.
func (c *Client) GetOpenInterest(instID string) (*OISnapshot, error) {
	path := fmt.Sprintf("/api/v5/public/open-interest?instType=SWAP&instId=%s", instID)
	var items []OISnapshot
	if err := c.doGET(path, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("okx: no OI data for %s", instID)
	}
	return &items[0], nil
}

// GetOpenInterestBySymbol fetches OI using Binance-style symbol (BTCUSDT).
func (c *Client) GetOpenInterestBySymbol(symbol string) (float64, error) {
	instID := ToInstID(symbol)
	snapshot, err := c.GetOpenInterest(instID)
	if err != nil {
		return 0, err
	}
	return parseFloat(snapshot.OIUsd), nil
}

// GetOIHistory fetches historical OI data for a swap instrument.
// period: 5m, 1H, 8H, 1D
// limit: max 1440
func (c *Client) GetOIHistory(instID, period string, limit int) ([]OIHistoryItem, error) {
	if limit <= 0 {
		limit = 72
	}
	path := fmt.Sprintf("/api/v5/rubik/stat/contracts/open-interest-history?instId=%s&period=%s&limit=%d",
		instID, period, limit)

	var raw [][]interface{}
	if err := c.doGET(path, &raw); err != nil {
		return nil, err
	}

	items := make([]OIHistoryItem, 0, len(raw))
	for _, point := range raw {
		if len(point) < 4 {
			continue
		}
		ts, _ := point[0].(string)
		oiVal, _ := point[1].(string)
		oiUsd, _ := point[3].(string)

		items = append(items, OIHistoryItem{
			Timestamp: parseInt64(ts),
			OI:        parseFloat(oiVal),
			OIUsd:     parseFloat(oiUsd),
		})
	}

	return items, nil
}
