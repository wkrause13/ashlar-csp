package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Token duration constants
const (
	AccessTokenDuration     = 1 * time.Hour
	RefreshTokenMaxLifetime = 90 * 24 * time.Hour // 90 days absolute max
	RefreshTokenIdleTimeout = 30 * 24 * time.Hour // 30 days idle timeout
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token has expired")
)

// Claims represents the JWT claims for an authenticated user
type Claims struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Picture  string `json:"picture"`
	Role     string `json:"role"`
	TenantID string `json:"tenant_id"`
	jwt.RegisteredClaims
}

// User represents an authenticated user
type User struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Picture  string `json:"picture"`
	Role     string `json:"role"`
	TenantID string `json:"tenant_id"`
}

// IsAdmin returns true if the user has the admin role
func (u *User) IsAdmin() bool {
	return u.Role == "admin"
}

// IsPending returns true if the user's account is pending approval
func (u *User) IsPending() bool {
	return u.Role == "pending"
}

// JWTManager handles JWT token operations
type JWTManager struct {
	secretKey     []byte
	tokenDuration time.Duration
}

// NewJWTManager creates a new JWT manager
func NewJWTManager(secretKey string, tokenDuration time.Duration) *JWTManager {
	return &JWTManager{
		secretKey:     []byte(secretKey),
		tokenDuration: tokenDuration,
	}
}

// GenerateToken creates a new JWT token for a user
func (m *JWTManager) GenerateToken(email, name, picture, role, tenantID string) (string, time.Time, error) {
	expiresAt := time.Now().Add(m.tokenDuration)

	claims := &Claims{
		Email:    email,
		Name:     name,
		Picture:  picture,
		Role:     role,
		TenantID: tenantID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "customer360",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(m.secretKey)
	if err != nil {
		return "", time.Time{}, err
	}

	return tokenString, expiresAt, nil
}

// ValidateToken validates a JWT token and returns the claims
func (m *JWTManager) ValidateToken(tokenString string) (*User, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return m.secretKey, nil
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}

	return &User{
		Email:    claims.Email,
		Name:     claims.Name,
		Picture:  claims.Picture,
		Role:     claims.Role,
		TenantID: claims.TenantID,
	}, nil
}

// GenerateRefreshToken creates a cryptographically secure random token
// Returns the raw token (to send to client) and its hash (to store in DB)
func GenerateRefreshToken() (rawToken string, tokenHash string, err error) {
	// Generate 32 bytes of random data
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", "", err
	}

	// Encode as hex string for the raw token
	rawToken = hex.EncodeToString(tokenBytes)

	// Hash for storage
	tokenHash = HashRefreshToken(rawToken)

	return rawToken, tokenHash, nil
}

// HashRefreshToken creates a SHA-256 hash of a refresh token for secure storage
func HashRefreshToken(rawToken string) string {
	hash := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(hash[:])
}

// CalculateRefreshTokenExpiry returns the expiry time for a new refresh token
// Uses the minimum of the absolute max lifetime and idle timeout
func CalculateRefreshTokenExpiry() time.Time {
	// For a new token, idle timeout is effectively the initial expiry
	// The absolute max is enforced by checking created_at + MaxLifetime
	return time.Now().Add(RefreshTokenIdleTimeout)
}

// IsRefreshTokenIdle checks if a token has exceeded its idle timeout
func IsRefreshTokenIdle(lastUsedAt time.Time) bool {
	return time.Since(lastUsedAt) > RefreshTokenIdleTimeout
}

// IsRefreshTokenExpiredAbsolute checks if a token has exceeded its absolute max lifetime
func IsRefreshTokenExpiredAbsolute(createdAt time.Time) bool {
	return time.Since(createdAt) > RefreshTokenMaxLifetime
}
