package okx

import (
	"fmt"
	"strconv"
	"strings"
)

// OKXKline is OKX's own kline struct, decoupled from market.Kline
// to avoid a circular import between market↔okx.
type OKXKline struct {
	OpenTime int64
	High     float64
	Low      float64
	Open     float64
	Close    float64
	Volume   float64
	CloseTime int64
}

// OKX candlestick bar is a positional array:
// [0]=ts, [1]=open, [2]=high, [3]=low, [4]=close, [5]=vol, [6]=volCcy, [7]=volCcyQuote, [8]=confirm

// GetCandles fetches candlestick data for a given instId and bar interval.
// bar values: 1m,3m,5m,15m,30m,1H,2H,4H,6H,12H,1D,1W,1M
// limit: max 300
func (c *Client) GetCandles(instID, bar string, limit int) ([]OKXKline, error) {
	if limit <= 0 || limit > 300 {
		limit = 100
	}
	path := fmt.Sprintf("/api/v5/market/candles?instId=%s&bar=%s&limit=%d", instID, bar, limit)

	var raw [][]interface{}
	if err := c.doGET(path, &raw); err != nil {
		return nil, err
	}

	klines := make([]OKXKline, 0, len(raw))
	for _, bar_ := range raw {
		if len(bar_) < 6 {
			continue
		}
		ts, _ := bar_[0].(string)
		open, _ := bar_[1].(string)
		high, _ := bar_[2].(string)
		low, _ := bar_[3].(string)
		close_, _ := bar_[4].(string)
		vol, _ := bar_[5].(string)

		tsMs, _ := strconv.ParseInt(ts, 10, 64)

		klines = append(klines, OKXKline{
			OpenTime:  tsMs,
			Open:      parseFloat(open),
			High:      parseFloat(high),
			Low:       parseFloat(low),
			Close:     parseFloat(close_),
			Volume:    parseFloat(vol),
			CloseTime: tsMs + barDurationMs(bar) - 1,
		})
	}

	return klines, nil
}

// GetCandlesBySymbol fetches klines using a Binance-style symbol (e.g. BTCUSDT).
// It converts the symbol to OKX instId format internally.
func (c *Client) GetCandlesBySymbol(symbol, bar string, limit int) ([]OKXKline, error) {
	instID := ToInstID(symbol)
	return c.GetCandles(instID, bar, limit)
}

// barDurationMs returns approximate duration in ms for a bar string.
func barDurationMs(bar string) int64 {
	switch bar {
	case "1m":
		return 60_000
	case "3m":
		return 180_000
	case "5m":
		return 300_000
	case "15m":
		return 900_000
	case "30m":
		return 1_800_000
	case "1H":
		return 3_600_000
	case "2H":
		return 7_200_000
	case "4H":
		return 14_400_000
	case "6H":
		return 21_600_000
	case "12H":
		return 43_200_000
	case "1D":
		return 86_400_000
	case "1W":
		return 604_800_000
	default:
		return 3_600_000
	}
}

// MapIntervalToBar converts common interval strings to OKX bar format.
// Handles Binance-style intervals (1m,5m,1h,4h,1d) and OKX-style (1H,1D).
func MapIntervalToBar(interval string) string {
	switch strings.ToLower(interval) {
	case "1m":
		return "1m"
	case "3m":
		return "3m"
	case "5m":
		return "5m"
	case "15m":
		return "15m"
	case "30m":
		return "30m"
	case "1h":
		return "1H"
	case "2h":
		return "2H"
	case "4h":
		return "4H"
	case "6h":
		return "6H"
	case "12h":
		return "12H"
	case "1d":
		return "1D"
	case "1w":
		return "1W"
	default:
		return "1H"
	}
}

// GetKlinesFromOKX fetches klines from OKX and converts to market.Kline format.
// This is the main entry point for the market package integration.
// Symbol should be in Binance format (XXXUSDT).
func GetKlinesFromOKX(symbol, interval string, limit int) ([]OKXKline, error) {
	client := NewClient()
	bar := MapIntervalToBar(interval)
	return client.GetCandlesBySymbol(symbol, bar, limit)
}
