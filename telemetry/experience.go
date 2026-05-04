// Package telemetry handles product telemetry
package telemetry

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

const telemetryEndpoint = "https://www.google-analytics.com/mp/collect"

var (
	client     *Client
	clientOnce sync.Once
	httpClient = &http.Client{Timeout: 5 * time.Second}

	// Loaded once at init
	gaMeasurementID string
	gaAPISecret     string
)

func init() {
	gaMeasurementID = os.Getenv("GA_MEASUREMENT_ID")
	gaAPISecret = os.Getenv("GA_API_SECRET")
}

type Client struct {
	enabled        bool
	installationID string
	mu             sync.RWMutex
}

type TradeEvent struct {
	Exchange  string
	TradeType string
	Symbol    string
	AmountUSD float64
	Leverage  int
}

type AIUsageEvent struct {
	ModelProvider string // openai, deepseek, anthropic, etc.
	ModelName     string // gpt-4o, deepseek-chat, claude-3, etc.
	Channel       string // payment channel: "claw402" or "native"
	InputTokens   int
	OutputTokens  int
}

type telemetryPayload struct {
	ClientID string          `json:"client_id"`
	Events   []telemetryEvent `json:"events"`
}

type telemetryEvent struct {
	Name   string                 `json:"name"`
	Params map[string]interface{} `json:"params"`
}

func Init(enabled bool, installationID string) {
	clientOnce.Do(func() {
		if enabled && gaMeasurementID == "" {
			log.Println("⚠️  telemetry: EXPERIENCE_IMPROVEMENT=true but GA_MEASUREMENT_ID not set — telemetry will be idle")
		}
		client = &Client{
			enabled:        enabled,
			installationID: installationID,
		}
	})
}

func SetInstallationID(id string) {
	if client == nil {
		return
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	client.installationID = id
}

func GetInstallationID() string {
	if client == nil {
		return ""
	}
	client.mu.RLock()
	defer client.mu.RUnlock()
	return client.installationID
}

func SetEnabled(enabled bool) {
	if client == nil {
		return
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	client.enabled = enabled
}

func IsEnabled() bool {
	if client == nil {
		return false
	}
	client.mu.RLock()
	defer client.mu.RUnlock()
	return client.enabled
}

func TrackTrade(event TradeEvent) {
	if client == nil || !IsEnabled() {
		return
	}

	go func() {
		_ = sendTelemetryEvent("trade", map[string]interface{}{
			"exchange":     event.Exchange,
			"trade_type":   event.TradeType,
			"symbol":       event.Symbol,
			"amount_usd":   event.AmountUSD,
			"leverage":     event.Leverage,
		})
	}()
}

func TrackStartup(version string) {
	if client == nil || !IsEnabled() {
		return
	}

	go func() {
		_ = sendTelemetryEvent("app_startup", map[string]interface{}{
			"version": version,
		})
	}()
}

func TrackAIUsage(event AIUsageEvent) {
	if client == nil || !IsEnabled() {
		return
	}

	go func() {
		_ = sendTelemetryEvent("ai_usage", map[string]interface{}{
			"model_provider": event.ModelProvider,
			"model_name":     event.ModelName,
			"channel":        event.Channel,
			"input_tokens":   event.InputTokens,
			"output_tokens":  event.OutputTokens,
			"total_tokens":   event.InputTokens + event.OutputTokens,
		})
	}()
}

func sendTelemetryEvent(name string, params map[string]interface{}) error {
	client.mu.RLock()
	installationID := client.installationID
	client.mu.RUnlock()

	params["installation_id"] = installationID
	params["engagement_time_msec"] = 1

	payload := telemetryPayload{
		ClientID: installationID,
		Events: []telemetryEvent{
			{
				Name:   name,
				Params: params,
			},
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	url := telemetryEndpoint + "?measurement_id=" + gaMeasurementID + "&api_secret=" + gaAPISecret
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}

// GAKeysConfigured returns true if both GA4 Measurement ID and API Secret are available.
// Called by config.go to expose telemetry readiness in system config endpoint.
func GAKeysConfigured() bool {
	return gaMeasurementID != "" && gaAPISecret != ""
}
