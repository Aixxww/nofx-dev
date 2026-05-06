package store

import (
	"time"

	"gorm.io/gorm"
)

// AnomalySignal represents a structural anomaly signal from the 4D scanner.
type AnomalySignal struct {
	ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Symbol      string    `gorm:"column:symbol;index:idx_anomaly_symbol_time" json:"symbol"`
	AnomalyScore float64  `gorm:"column:anomaly_score" json:"anomaly_score"` // 0-100
	Phase       string    `gorm:"column:phase" json:"phase"`                 // "拉升前夕" / "诱空蓄势" / "底仓潜伏"
	// Dimension scores
	VolRatioScore     float64 `gorm:"column:vol_ratio_score" json:"vol_ratio_score"`
	OIScore           float64 `gorm:"column:oi_score" json:"oi_score"`
	FundingRateScore  float64 `gorm:"column:funding_rate_score" json:"funding_rate_score"`
	WickScore         float64 `gorm:"column:wick_score" json:"wick_score"`
	// Raw values
	VolRatio       float64 `gorm:"column:vol_ratio" json:"vol_ratio"`
	OIChangeRate   float64 `gorm:"column:oi_change_rate" json:"oi_change_rate"`
	FundingRate    float64 `gorm:"column:funding_rate" json:"funding_rate"`
	WickDetected   bool    `gorm:"column:wick_detected" json:"wick_detected"`
	// Actionable data
	EntryLow   float64 `gorm:"column:entry_low" json:"entry_low"`
	EntryHigh  float64 `gorm:"column:entry_high" json:"entry_high"`
	StopLoss   float64 `gorm:"column:stop_loss" json:"stop_loss"`
	RecordedAt time.Time `gorm:"column:recorded_at;autoCreateTime;index:idx_anomaly_symbol_time" json:"recorded_at"`
}

func (AnomalySignal) TableName() string { return "anomaly_signals" }

// AnomalyStore provides CRUD operations for anomaly signals.
type AnomalyStore struct {
	db *gorm.DB
}

// NewAnomalyStore creates a new AnomalyStore.
func NewAnomalyStore(db *gorm.DB) *AnomalyStore {
	return &AnomalyStore{db: db}
}

// InitAnomalyTables auto-migrates anomaly tables.
func InitAnomalyTables(gdb *gorm.DB) error {
	return gdb.AutoMigrate(&AnomalySignal{})
}

// SaveSignals stores a list of anomaly signals.
func (as *AnomalyStore) SaveSignals(signals []*AnomalySignal) error {
	if len(signals) == 0 {
		return nil
	}
	return as.db.Create(&signals).Error
}

// GetLatestSignals returns the most recent anomaly signals for each symbol.
func (as *AnomalyStore) GetLatestSignals(limit int) ([]*AnomalySignal, error) {
	var signals []*AnomalySignal
	var latestTime time.Time
	if err := as.db.Model(&AnomalySignal{}).
		Select("recorded_at").
		Order("recorded_at DESC").
		Limit(1).
		Find(&latestTime).Error; err != nil {
		return nil, err
	}
	if latestTime.IsZero() {
		return signals, nil
	}
	err := as.db.Where("recorded_at = ?", latestTime).
		Order("anomaly_score DESC").
		Limit(limit).
		Find(&signals).Error
	return signals, err
}

// GetSignalsForSymbol returns anomaly signals for a specific symbol within a time window.
func (as *AnomalyStore) GetSignalsForSymbol(symbol string, since time.Time) ([]*AnomalySignal, error) {
	var signals []*AnomalySignal
	err := as.db.Where("symbol = ? AND recorded_at >= ?", symbol, since).
		Order("recorded_at ASC").
		Find(&signals).Error
	return signals, err
}

// CleanOlderThan removes anomaly signals older than the specified duration.
// Returns the number of rows deleted.
func (as *AnomalyStore) CleanOlderThan(maxAge time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-maxAge)
	result := as.db.Where("recorded_at < ?", cutoff).Delete(&AnomalySignal{})
	return result.RowsAffected, result.Error
}
