package api

import (
	"net/http"

	"nofx/auth"
	"nofx/config"
	"nofx/logger"

	"github.com/gin-gonic/gin"
)

// handleRefreshToken exchanges a valid refresh token for a new access+refresh pair.
// POST /api/auth/refresh — does NOT require JWT (the refresh token in body is the credential).
func (s *Server) handleRefreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		SafeBadRequest(c, "refresh_token is required")
		return
	}

	// Validate the refresh token
	claims, err := auth.ValidateRefreshToken(req.RefreshToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired refresh token"})
		return
	}

	// Check blacklist (token was revoked after issue)
	if auth.IsTokenBlacklisted(req.RefreshToken) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Refresh token has been revoked"})
		return
	}

	// Generate a new pair
	tokenPair, err := auth.GenerateTokenPair(claims.UserID, claims.Email)
	if err != nil {
		SafeInternalError(c, "generate token pair", err)
		return
	}

	// Blacklist the old refresh token (rotation: each token can be used exactly once)
	exp := claims.ExpiresAt.Time
	auth.BlacklistToken(req.RefreshToken, exp)

	c.JSON(http.StatusOK, gin.H{
		"token":         tokenPair.AccessToken,
		"refresh_token": tokenPair.RefreshToken,
		"access_exp":    tokenPair.AccessExp,
		"refresh_exp":   tokenPair.RefreshExp,
		"user_id":       claims.UserID,
		"email":         claims.Email,
		"message":       "Token refreshed",
	})
}

// handleAuthGetConfig returns current auth TTL settings.
// GET /api/auth/config — requires valid JWT.
func (s *Server) handleAuthGetConfig(c *gin.Context) {
	cfg := config.Get()
	c.JSON(http.StatusOK, gin.H{
		"jwt_ttl_hours":         cfg.JWTTTLHours,
		"jwt_refresh_ttl_hours": cfg.JWTRefreshTTLHours,
		"has_secret":            len(cfg.JWTSecret) > 0,
	})
}

// handleAuthUpdateConfig updates JWT TTL settings at runtime (hot-reload).
// PUT /api/auth/config — requires valid JWT.
func (s *Server) handleAuthUpdateConfig(c *gin.Context) {
	var req struct {
		JWTTTLHours     *int `json:"jwt_ttl_hours"`
		RefreshTTLHours *int `json:"jwt_refresh_ttl_hours"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		SafeBadRequest(c, "Invalid request body")
		return
	}

	var updated []string

	if req.JWTTTLHours != nil {
		if *req.JWTTTLHours < 1 || *req.JWTTTLHours > 720 {
			SafeBadRequest(c, "jwt_ttl_hours must be between 1 and 720")
			return
		}
		updated = append(updated, "jwt_ttl_hours")
	}

	if req.RefreshTTLHours != nil {
		if *req.RefreshTTLHours < 1 || *req.RefreshTTLHours > 720 {
			SafeBadRequest(c, "jwt_refresh_ttl_hours must be between 1 and 720")
			return
		}
		updated = append(updated, "jwt_refresh_ttl_hours")
	}

	// Hot-reload TTLs (applies immediately, no restart required)
	accessH := 0
	refreshH := 0
	if req.JWTTTLHours != nil {
		accessH = *req.JWTTTLHours
	}
	if req.RefreshTTLHours != nil {
		refreshH = *req.RefreshTTLHours
	}
	auth.SetTTLs(accessH, refreshH)

	// Persist to config singleton
	cfg := config.Get()
	if req.JWTTTLHours != nil {
		cfg.JWTTTLHours = *req.JWTTTLHours
	}
	if req.RefreshTTLHours != nil {
		cfg.JWTRefreshTTLHours = *req.RefreshTTLHours
	}

	_ = updated // used for logging below
	logger.Infof("✓ Auth config updated: %v", updated)

	c.JSON(http.StatusOK, gin.H{
		"message":             "Auth config updated (applies immediately to new tokens)",
		"jwt_ttl_hours":       cfg.JWTTTLHours,
		"refresh_ttl_hours":   cfg.JWTRefreshTTLHours,
		"updated_fields":      updated,
	})
}
