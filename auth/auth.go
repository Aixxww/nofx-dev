package auth

import (
	cryptoRand "crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// JWTSecret is the JWT secret key, will be dynamically set from config
var JWTSecret []byte

// tokenBlacklist for logged out tokens (memory only, cleaned by expiration time)
var tokenBlacklist = struct {
	sync.RWMutex
	items map[string]time.Time
}{items: make(map[string]time.Time)}

// maxBlacklistEntries is the maximum capacity threshold for blacklist
const maxBlacklistEntries = 100_000

// Configurable TTLs
var (
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
)

// SetJWTSecret sets the JWT secret from config.Init().
// Generates a random secret if empty and logs a warning.
func SetJWTSecret(secret string) {
	if secret == "" {
		log.Printf("⚠️  auth: JWT_SECRET is empty — generating random secret (invalid on restart)")
		JWTSecret = []byte(generateSecureHex(32))
		return
	}
	if len(secret) < 32 {
		log.Printf("⚠️  auth: JWT_SECRET is only %d chars; recommend >= 32", len(secret))
	}
	JWTSecret = []byte(secret)
}

// SetTTLs configures access and refresh token TTLs (in hours).
// Zero values are ignored (default used).
func SetTTLs(accessHours, refreshHours int) {
	if accessHours > 0 {
		accessTokenTTL = time.Duration(accessHours) * time.Hour
	}
	if refreshHours > 0 {
		refreshTokenTTL = time.Duration(refreshHours) * time.Hour
	}
}

// getAccessTokenTTL returns the access token TTL (default 24h).
func getAccessTokenTTL() time.Duration {
	if accessTokenTTL > 0 {
		return accessTokenTTL
	}
	return 24 * time.Hour
}

// getRefreshTokenTTL returns the refresh token TTL (default 168h = 7 days).
func getRefreshTokenTTL() time.Duration {
	if refreshTokenTTL > 0 {
		return refreshTokenTTL
	}
	return 168 * time.Hour
}

// generateSecureHex returns a cryptographic random hex string of length 2*n.
func generateSecureHex(n int) string {
	b := make([]byte, n)
	_, _ = cryptoRand.Read(b)
	return hex.EncodeToString(b)
}

// BlacklistToken adds token to blacklist until expiration
func BlacklistToken(token string, exp time.Time) {
	tokenBlacklist.Lock()
	defer tokenBlacklist.Unlock()
	tokenBlacklist.items[token] = exp

	// If exceeds capacity threshold, perform expired cleanup; if still over limit, log warning
	if len(tokenBlacklist.items) > maxBlacklistEntries {
		now := time.Now()
		for t, e := range tokenBlacklist.items {
			if now.After(e) {
				delete(tokenBlacklist.items, t)
			}
		}
		if len(tokenBlacklist.items) > maxBlacklistEntries {
			log.Printf("auth: token blacklist size (%d) exceeds limit (%d) after sweep; consider reducing JWT TTL or using a shared persistent store",
				len(tokenBlacklist.items), maxBlacklistEntries)
		}
	}
}

// IsTokenBlacklisted checks if token is in blacklist (auto cleanup on expiration)
func IsTokenBlacklisted(token string) bool {
	tokenBlacklist.Lock()
	defer tokenBlacklist.Unlock()
	if exp, ok := tokenBlacklist.items[token]; ok {
		if time.Now().After(exp) {
			delete(tokenBlacklist.items, token)
			return false
		}
		return true
	}
	return false
}

// Claims represents JWT claims
type Claims struct {
	UserID    string `json:"user_id"`
	Email     string `json:"email"`
	TokenType string `json:"token_type"` // "access" or "refresh"
	jwt.RegisteredClaims
}

// HashPassword hashes the password
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}

// CheckPassword verifies the password
func CheckPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// GenerateJWT generates a single access token (legacy, backward-compatible).
// Prefer GenerateTokenPair for new auth flows that support refresh.
func GenerateJWT(userID, email string) (string, error) {
	claims := Claims{
		UserID:    userID,
		Email:     email,
		TokenType: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(getAccessTokenTTL())),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    "nofxAI",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(JWTSecret)
}

// TokenPair holds both access and refresh tokens.
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	AccessExp    time.Time `json:"access_exp"`
	RefreshExp   time.Time `json:"refresh_exp"`
}

// GenerateTokenPair creates a new access+refresh token pair for the given user.
func GenerateTokenPair(userID, email string) (*TokenPair, error) {
	now := time.Now()

	// Access token — short TTL
	accessClaims := Claims{
		UserID:    userID,
		Email:     email,
		TokenType: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(getAccessTokenTTL())),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    "nofxAI",
		},
	}
	accessJWT := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessToken, err := accessJWT.SignedString(JWTSecret)
	if err != nil {
		return nil, fmt.Errorf("sign access token: %w", err)
	}

	// Refresh token — long TTL, unique JTI for rotation
	refreshClaims := Claims{
		UserID:    userID,
		Email:     email,
		TokenType: "refresh",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(getRefreshTokenTTL())),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    "nofxAI",
			ID:        generateSecureHex(16),
		},
	}
	refreshJWT := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshToken, err := refreshJWT.SignedString(JWTSecret)
	if err != nil {
		return nil, fmt.Errorf("sign refresh token: %w", err)
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		AccessExp:    now.Add(getAccessTokenTTL()),
		RefreshExp:   now.Add(getRefreshTokenTTL()),
	}, nil
}

// ValidateJWT validates an access token. Rejects refresh tokens with a clear error.
func ValidateJWT(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return JWTSecret, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		if claims.TokenType != "" && claims.TokenType != "access" {
			return nil, fmt.Errorf("expected access token, got %s", claims.TokenType)
		}
		return claims, nil
	}

	return nil, fmt.Errorf("invalid token")
}

// ValidateRefreshToken validates a refresh token specifically.
// Returns the claims if the token is type="refresh" and not expired.
func ValidateRefreshToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return JWTSecret, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		if claims.TokenType != "refresh" {
			return nil, fmt.Errorf("expected refresh token, got %s", claims.TokenType)
		}
		return claims, nil
	}

	return nil, fmt.Errorf("invalid refresh token")
}
