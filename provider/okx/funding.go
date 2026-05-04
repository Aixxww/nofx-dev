package okx

import "fmt"

// FundingRate represents current funding rate data from OKX.
type FundingRate struct {
	InstID          string `json:"instId"`
	InstType        string `json:"instType"`
	FundingRate     string `json:"fundingRate"`      // Current funding rate
	FundingTime     string `json:"fundingTime"`       // Current funding time (ms)
	NextFundingRate string `json:"nextFundingRate"`   // Next predicted funding rate
	NextFundingTime string `json:"nextFundingTime"`   // Next funding time (ms)
	Method          string `json:"method"`            // current_period
	TS              string `json:"ts"`
}

// FundingRateHistory represents a historical funding rate record.
type FundingRateHistory struct {
	InstID      string `json:"instId"`
	FundingRate string `json:"fundingRate"`
	FundingTime string `json:"fundingTime"`
	RealizedRate string `json:"realizedRate,omitempty"`
}

// GetFundingRate fetches the current funding rate for a swap instrument.
func (c *Client) GetFundingRate(instID string) (*FundingRate, error) {
	path := fmt.Sprintf("/api/v5/public/funding-rate?instId=%s", instID)
	var items []FundingRate
	if err := c.doGET(path, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("okx: no funding rate for %s", instID)
	}
	return &items[0], nil
}

// GetFundingRateBySymbol fetches funding rate using Binance-style symbol (BTCUSDT).
func (c *Client) GetFundingRateBySymbol(symbol string) (float64, error) {
	instID := ToInstID(symbol)
	fr, err := c.GetFundingRate(instID)
	if err != nil {
		return 0, err
	}
	return parseFloat(fr.FundingRate), nil
}

// GetFundingRateHistory fetches historical funding rate records.
// limit: max 100
func (c *Client) GetFundingRateHistory(instID string, limit int) ([]FundingRateHistory, error) {
	if limit <= 0 {
		limit = 30
	}
	path := fmt.Sprintf("/api/v5/public/funding-rate-history?instId=%s&limit=%d", instID, limit)
	var items []FundingRateHistory
	if err := c.doGET(path, &items); err != nil {
		return nil, err
	}
	return items, nil
}
