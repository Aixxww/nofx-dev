package binance

// DefaultExcluded returns the default excluded symbols for Binance public data.
func DefaultExcluded() map[string]bool {
	return map[string]bool{
		"BNBUSDT":   true,
		"FDUSDUSDT": true,
		"BTCSTUSDT": true,
	}
}

// Constants used by fetch functions.
const (
	BinanceFapiURL = "https://fapi.binance.com"
	BinanceApiURL  = "https://api.binance.com"
)
