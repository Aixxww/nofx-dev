package store

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SquarePost represents a Binance Square social media post.
type SquarePost struct {
	PostID     string    `gorm:"primaryKey;column:post_id" json:"post_id"`
	UserID     string    `gorm:"column:user_id;index:idx_sq_post_user" json:"user_id"`
	AuthorName string    `gorm:"column:author_name" json:"author_name"`
	Content    string    `gorm:"column:content" json:"content"`
	Likes      int       `gorm:"column:likes" json:"likes"`
	Comments   int       `gorm:"column:comments" json:"comments"`
	Shares     int       `gorm:"column:shares" json:"shares"`
	PostedAt   time.Time `gorm:"column:posted_at" json:"posted_at"`
	TokensJSON string    `gorm:"column:tokens_json" json:"tokens_json"`
	FirstSeen  time.Time `gorm:"column:first_seen;autoCreateTime" json:"first_seen"`
}

func (SquarePost) TableName() string { return "square_posts" }

// SquareHeatScore represents an aggregated heat score for a token window.
type SquareHeatScore struct {
	ID            int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Symbol        string    `gorm:"column:symbol;index:idx_heat_symbol_time" json:"symbol"`
	HeatScore     float64   `gorm:"column:heat_score" json:"heat_score"`
	Mentions      int       `gorm:"column:mentions" json:"mentions"`
	UniquePosts   int       `gorm:"column:unique_posts" json:"unique_posts"`
	UniqueAuthors int       `gorm:"column:unique_authors" json:"unique_authors"`
	TotalLikes    int       `gorm:"column:total_likes" json:"total_likes"`
	TotalComments int       `gorm:"column:total_comments" json:"total_comments"`
	TotalShares   int       `gorm:"column:total_shares" json:"total_shares"`
	Trend         string    `gorm:"column:trend" json:"trend"`
	TrendPct      float64   `gorm:"column:trend_pct" json:"trend_pct"`
	RecordedAt    time.Time `gorm:"column:recorded_at;autoCreateTime;index:idx_heat_symbol_time" json:"recorded_at"`
}

func (SquareHeatScore) TableName() string { return "square_heat_scores" }

// SocialStore provides CRUD operations for Binance Square social data.
type SocialStore struct {
	db *gorm.DB
}

// NewSocialStore creates a new SocialStore using the given *gorm.DB.
func NewSocialStore(db *gorm.DB) *SocialStore {
	return &SocialStore{db: db}
}

// initTables auto-migrates social tables.
func (ss *SocialStore) initTables() error {
	return ss.db.AutoMigrate(
		&SquarePost{},
		&SquareHeatScore{},
	)
}

// InitTablesForStore is a package-level variant for store.go integration.
func InitTablesForStore(gdb *gorm.DB) error {
	return gdb.AutoMigrate(
		&SquarePost{},
		&SquareHeatScore{},
	)
}

// UpsertPost inserts or updates a Binance Square post (upsert).
func (ss *SocialStore) UpsertPost(post *SquarePost) error {
	return ss.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "post_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"content", "likes", "comments", "shares", "first_seen"}),
	}).Create(post).Error
}

// UpsertPosts batch inserts posts using upsert.
func (ss *SocialStore) UpsertPosts(posts []*SquarePost) error {
	if len(posts) == 0 {
		return nil
	}
	batchSize := 100
	for i := 0; i < len(posts); i += batchSize {
		end := i + batchSize
		if end > len(posts) {
			end = len(posts)
		}
		batch := posts[i:end]
		if err := ss.db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "post_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"content", "likes", "comments", "shares"}),
		}).Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}

// SaveHeatScores stores a list of heat score entries.
func (ss *SocialStore) SaveHeatScores(scores []*SquareHeatScore) error {
	return ss.db.Create(&scores).Error
}

// GetLatestHeatScores returns the most recent heat scores for each symbol.
// It returns up to `limit` entries from the latest recorded_at timestamp.
func (ss *SocialStore) GetLatestHeatScores(limit int) ([]*SquareHeatScore, error) {
	var scores []*SquareHeatScore
	// Get distinct symbols from the latest record time
	var latestTime time.Time
	if err := ss.db.Model(&SquareHeatScore{}).
		Select("recorded_at").
		Order("recorded_at DESC").
		Limit(1).
		Find(&latestTime).Error; err != nil {
		return nil, err
	}
	if latestTime.IsZero() {
		return scores, nil
	}
	err := ss.db.Where("recorded_at = ?", latestTime).
		Order("heat_score DESC").
		Limit(limit).
		Find(&scores).Error
	return scores, err
}

// GetHeatScores returns heat scores for a specific symbol within a time window.
func (ss *SocialStore) GetHeatScores(symbol string, since time.Time) ([]*SquareHeatScore, error) {
	var scores []*SquareHeatScore
	err := ss.db.Where("symbol = ? AND recorded_at >= ?", symbol, since).
		Order("recorded_at ASC").
		Find(&scores).Error
	return scores, err
}

// GetLatestPerSymbol returns the most recent heat score for each distinct symbol.
// This is used to compute trend deltas between consecutive poll rounds.
func (ss *SocialStore) GetLatestPerSymbol(windowCount int) ([]*SquareHeatScore, error) {
	var scores []*SquareHeatScore
	if windowCount < 1 {
		windowCount = 1
	}

	// Find the most recent timestamp(s) in the table
	var latestTime time.Time
	if err := ss.db.Model(&SquareHeatScore{}).
		Order("recorded_at DESC").
		Pluck("recorded_at", &latestTime).
		Error; err != nil {
		return nil, err
	}
	if latestTime.IsZero() {
		return scores, nil
	}

	err := ss.db.Where("recorded_at = ?", latestTime).
		Order("heat_score DESC").
		Find(&scores).Error
	return scores, err
}

// CleanupOldPosts deletes posts older than the given duration.
func (ss *SocialStore) CleanupOldPosts(olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	result := ss.db.Where("posted_at < ?", cutoff).Delete(&SquarePost{})
	return result.RowsAffected, result.Error
}

// CleanupOldHeatScores deletes heat score records older than given duration.
func (ss *SocialStore) CleanupOldHeatScores(olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	result := ss.db.Where("recorded_at < ?", cutoff).Delete(&SquareHeatScore{})
	return result.RowsAffected, result.Error
}

// GetPostsInWindow returns all posts posted within the specified minutes window.
func (ss *SocialStore) GetPostsInWindow(windowMinutes int) ([]*SquarePost, error) {
	var posts []*SquarePost
	cutoff := time.Now().Add(-time.Duration(windowMinutes) * time.Hour)
	err := ss.db.Where("posted_at >= ?", cutoff).
		Order("posted_at DESC").
		Find(&posts).Error
	return posts, err
}

// CountPostsInWindow returns the number of posts within the specified minutes window.
func (ss *SocialStore) CountPostsInWindow(windowMinutes int) (int, error) {
	var count int64
	cutoff := time.Now().Add(-time.Duration(windowMinutes) * time.Hour)
	err := ss.db.Model(&SquarePost{}).Where("posted_at >= ?", cutoff).Count(&count).Error
	return int(count), err
}
