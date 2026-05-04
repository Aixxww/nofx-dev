package okx

import "fmt"

// LongShortRatio represents OKX Rubik long/short ratio data.
type LongShortRatio struct {
	Timestamp  int64   // Unix ms
	LongRatio  float64 // Long ratio (0-1)
	ShortRatio float64 // Short ratio (0-1)
}

// TakerVolume represents OKX Rubik taker buy/sell volume data.
type TakerVolume struct {
	Timestamp int64   // Unix ms
	BuyVol    float64 // Taker buy volume
	SellVol   float64 // Taker sell volume
}

// OIVolumeItem represents OI and volume data point.
type OIVolumeItem struct {
	Timestamp int64
	OI        float64
	Volume    float64
}

// GetLongShortRatio fetches margin long/short account ratio for a swap.
// period: 5m, 1H, 8H, 1D
// limit: max 1440
func (c *Client) GetLongShortRatio(instID, period string, limit int) ([]LongShortRatio, error) {
	if limit <= 0 {
		limit = 72
	}
	path := fmt.Sprintf(
		"/api/v5/rubik/stat/contracts/long-short-account-ratio?instId=%s&period=%s&limit=%d",
		instID, period, limit,
	)

	var raw [][]interface{}
	if err := c.doGET(path, &raw); err != nil {
		return nil, err
	}

	items := make([]LongShortRatio, 0, len(raw))
	for _, point := range raw {
		if len(point) < 2 {
			continue
		}
		ts, _ := point[0].(string)
		ratio, _ := point[1].(string)

		longR := parseFloat(ratio)
		items = append(items, LongShortRatio{
			Timestamp:  parseInt64(ts),
			LongRatio:  longR,
			ShortRatio: 1 - longR,
		})
	}

	return items, nil
}

// GetTopTraderRatio fetches top trader long/short ratio (by account).
func (c *Client) GetTopTraderRatio(instID, period string, limit int) ([]LongShortRatio, error) {
	if limit <= 0 {
		limit = 72
	}
	path := fmt.Sprintf(
		"/api/v5/rubik/stat/contracts/long-short-account-ratio-top-trader?instId=%s&period=%s&limit=%d",
		instID, period, limit,
	)

	var raw [][]interface{}
	if err := c.doGET(path, &raw); err != nil {
		return nil, err
	}

	items := make([]LongShortRatio, 0, len(raw))
	for _, point := range raw {
		if len(point) < 2 {
			continue
		}
		ts, _ := point[0].(string)
		ratio, _ := point[1].(string)

		longR := parseFloat(ratio)
		items = append(items, LongShortRatio{
			Timestamp:  parseInt64(ts),
			LongRatio:  longR,
			ShortRatio: 1 - longR,
		})
	}

	return items, nil
}

// GetTakerVolume fetches taker buy/sell volume ratio.
// ccy: base currency e.g. "BTC"
// instType: SPOT, SWAP
// limit: max 1440
func (c *Client) GetTakerVolume(ccy, instType string, limit int) ([]TakerVolume, error) {
	if limit <= 0 {
		limit = 72
	}
	path := fmt.Sprintf(
		"/api/v5/rubik/stat/taker-volume?ccy=%s&instType=%s&limit=%d",
		ccy, instType, limit,
	)

	var raw [][]interface{}
	if err := c.doGET(path, &raw); err != nil {
		return nil, err
	}

	items := make([]TakerVolume, 0, len(raw))
	for _, point := range raw {
		if len(point) < 3 {
			continue
		}
		ts, _ := point[0].(string)
		buyVol, _ := point[1].(string)
		sellVol, _ := point[2].(string)

		items = append(items, TakerVolume{
			Timestamp: parseInt64(ts),
			BuyVol:    parseFloat(buyVol),
			SellVol:   parseFloat(sellVol),
		})
	}

	return items, nil
}

// GetOIAndVolume fetches OI and volume data for a currency (Rubik API).
// ccy: base currency e.g. "BTC"
// period: 5m, 1H, 8H, 1D
// limit: max 1440
func (c *Client) GetOIAndVolume(ccy, period string, limit int) ([]OIVolumeItem, error) {
	if limit <= 0 {
		limit = 72
	}
	path := fmt.Sprintf(
		"/api/v5/rubik/stat/contracts/open-interest-volume?ccy=%s&period=%s&limit=%d",
		ccy, period, limit,
	)

	var raw [][]interface{}
	if err := c.doGET(path, &raw); err != nil {
		return nil, err
	}

	items := make([]OIVolumeItem, 0, len(raw))
	for _, point := range raw {
		if len(point) < 3 {
			continue
		}
		ts, _ := point[0].(string)
		oi, _ := point[1].(string)
		vol, _ := point[2].(string)

		items = append(items, OIVolumeItem{
			Timestamp: parseInt64(ts),
			OI:        parseFloat(oi),
			Volume:    parseFloat(vol),
		})
	}

	return items, nil
}
