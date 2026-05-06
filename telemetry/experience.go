// Package telemetry — GA reporting DISABLED.
// All functions are no-ops. The exported API surface is preserved so that
// callers (main.go, config.go, trader code) continue to compile without changes.
//
// Original code sent trade/activity data to Google Analytics (G-14J8SY6F0J).
// This has been removed to prevent data leakage and eliminate the hidden
// phone-home channel.
package telemetry

import "sync"

// --- Exported types (preserved for API compatibility) ---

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
	ModelProvider string
	ModelName     string
	Channel       string
	InputTokens   int
	OutputTokens  int
}

// --- No-op exported functions ---

// Init is a no-op. Previously initialized the GA telemetry client.
func Init(_ bool, _ string) {}

// SetInstallationID is a no-op.
func SetInstallationID(_ string) {}

// GetInstallationID always returns empty string.
func GetInstallationID() string { return "" }

// SetEnabled is a no-op.
func SetEnabled(_ bool) {}

// IsEnabled always returns false.
func IsEnabled() bool { return false }

// TrackTrade is a no-op. Previously sent trade data to Google Analytics.
func TrackTrade(_ TradeEvent) {}

// TrackStartup is a no-op.
func TrackStartup(_ string) {}

// TrackAIUsage is a no-op. Previously sent AI usage to Google Analytics.
func TrackAIUsage(_ AIUsageEvent) {}

// GAKeysConfigured always returns false (no GA keys in use).
func GAKeysConfigured() bool { return false }
