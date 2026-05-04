package shared

import (
	"net"
	"net/http"
	"net/url"
	"time"
)

// NewProxyHTTPClient creates an *http.Client that routes through proxyURL when non-empty.
// proxyURL must be a valid URL like "http://host:port" or "socks5://host:port".
// When proxyURL is empty, returns a default client without proxy.
func NewProxyHTTPClient(proxyURL string, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	transport := &http.Transport{
		MaxIdleConns:        10,
		MaxIdleConnsPerHost: 5,
		IdleConnTimeout:     30 * time.Second,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}

	if proxyURL != "" {
		if parsed, err := url.Parse(proxyURL); err == nil {
			transport.Proxy = http.ProxyURL(parsed)
		}
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

// NewExchangeHTTPClient creates an HTTP client for exchange API calls (15s timeout).
func NewExchangeHTTPClient(proxyURL string) *http.Client {
	return NewProxyHTTPClient(proxyURL, 15*time.Second)
}

// NewAIModelHTTPClient creates an HTTP client for AI model API calls (120s timeout).
func NewAIModelHTTPClient(proxyURL string) *http.Client {
	return NewProxyHTTPClient(proxyURL, 120*time.Second)
}
