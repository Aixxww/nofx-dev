// Package nofxos provides data access to the NofxOS API (https://nofxos.ai)
// for quantitative trading data including AI500 scores, OI rankings,
// fund flow (NetFlow), price rankings, and coin details.
package nofxos

import (
	"io/ioutil"
	"net/http"
	"nofx/security"
	"os"
	"strings"
	"sync"
	"time"
)

// Default configuration
const (
	DefaultBaseURL = "https://nofxos.ai"
	DefaultTimeout = 30 * time.Second
	// DefaultAuthKey is the fallback when NOFXOS_API_KEY env var is not set.
	// Set NOFXOS_API_KEY in .env to override.
	DefaultAuthKey = ""
	// DataRouteDirect means requests go directly to NofxOS API
	DataRouteDirect = "direct"
	// DataRouteClaw402 means requests route through Claw402 payment gateway
	DataRouteClaw402 = "claw402"
)

// Client is the NofxOS API client
type Client struct {
	BaseURL   string
	AuthKey   string
	Timeout   time.Duration
	dataRoute string // "direct" (default) or "claw402"
	mu        sync.RWMutex
	claw402   *Claw402DataClient // If set and dataRoute=="claw402", routes requests through claw402
}

var (
	defaultClient *Client
	clientOnce    sync.Once
)

// DefaultClient returns the singleton default client
func DefaultClient() *Client {
	clientOnce.Do(func() {
		authKey := os.Getenv("NOFXOS_API_KEY")
		if authKey == "" {
			authKey = DefaultAuthKey
		}
		defaultClient = &Client{
			BaseURL:   DefaultBaseURL,
			AuthKey:   authKey,
			Timeout:   DefaultTimeout,
			dataRoute: getEnvDataRoute(),
		}
	})
	return defaultClient
}

// NewClient creates a new NofxOS API client
func NewClient(baseURL, authKey string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if authKey == "" {
		authKey = os.Getenv("NOFXOS_API_KEY")
	}
	if authKey == "" {
		authKey = DefaultAuthKey
	}
	return &Client{
		BaseURL:   baseURL,
		AuthKey:   authKey,
		Timeout:   DefaultTimeout,
		dataRoute: getEnvDataRoute(),
	}
}

// getEnvDataRoute reads NOFXOS_DATA_ROUTE env var, defaults to "direct"
func getEnvDataRoute() string {
	route := strings.ToLower(os.Getenv("NOFXOS_DATA_ROUTE"))
	switch route {
	case DataRouteClaw402:
		return DataRouteClaw402
	default:
		return DataRouteDirect
	}
}

// SetClaw402 enables routing requests through claw402 payment gateway.
// Also sets dataRoute to "claw402" if currently "direct".
func (c *Client) SetClaw402(claw402Client *Claw402DataClient) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.claw402 = claw402Client
	// Auto-switch to claw402 route only if user hasn't explicitly set direct
	if c.dataRoute != DataRouteDirect || os.Getenv("NOFXOS_DATA_ROUTE") == "" {
		c.dataRoute = DataRouteClaw402
	}
}

// SetDataRoute controls whether requests go direct or through claw402.
// Valid values: "direct" (default), "claw402"
func (c *Client) SetDataRoute(route string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch strings.ToLower(route) {
	case DataRouteClaw402:
		c.dataRoute = DataRouteClaw402
	default:
		c.dataRoute = DataRouteDirect
	}
}

// GetDataRoute returns the current data route mode
func (c *Client) GetDataRoute() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.dataRoute
}

// SetConfig updates client configuration
func (c *Client) SetConfig(baseURL, authKey string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if baseURL != "" {
		c.BaseURL = baseURL
	}
	if authKey != "" {
		c.AuthKey = authKey
	}
}

// GetBaseURL returns the current base URL
func (c *Client) GetBaseURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.BaseURL
}

// GetAuthKey returns the current auth key
func (c *Client) GetAuthKey() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.AuthKey
}

// doRequest performs an HTTP GET request with authentication.
// Routes through claw402 only if dataRoute is "claw402" AND claw402 client is configured.
func (c *Client) doRequest(endpoint string) ([]byte, error) {
	c.mu.RLock()
	claw402Client := c.claw402
	route := c.dataRoute
	baseURL := c.BaseURL
	authKey := c.AuthKey
	timeout := c.Timeout
	c.mu.RUnlock()

	// Route through claw402 only when explicitly configured
	if route == DataRouteClaw402 && claw402Client != nil {
		return claw402Client.DoRequest(endpoint)
	}

	// Direct route to NofxOS API
	url := baseURL + endpoint
	if !strings.Contains(url, "auth=") {
		if strings.Contains(url, "?") {
			url += "&auth=" + authKey
		} else {
			url += "?auth=" + authKey
		}
	}

	resp, err := security.SafeGet(url, timeout)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return body, &APIError{
			StatusCode: resp.StatusCode,
			Message:    string(body),
		}
	}

	return body, nil
}

// APIError represents an API error response
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return e.Message
}

// ExtractAuthKey extracts auth key from a URL string
func ExtractAuthKey(url string) string {
	if idx := strings.Index(url, "auth="); idx != -1 {
		authKey := url[idx+5:]
		if ampIdx := strings.Index(authKey, "&"); ampIdx != -1 {
			authKey = authKey[:ampIdx]
		}
		return authKey
	}
	return ""
}
