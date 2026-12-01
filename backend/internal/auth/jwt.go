package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"traceline/internal/domain"
)

var (
	ErrInvalidTokenClaims = errors.New("invalid token claims")
	ErrExpiredJWT         = errors.New("access token has expired")
	ErrMalformedJWT       = errors.New("malformed access token")
)

// AccessTokenClaims represents the JWT payload for authenticated users.
type AccessTokenClaims struct {
	UserID   string `json:"sub"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	jwt.RegisteredClaims
}

// TokenManager handles issuing and verifying JWT access tokens.
type TokenManager struct {
	secretKey     []byte
	issuer        string
	accessExpires time.Duration
}

// NewTokenManager creates a new JWT TokenManager.
func NewTokenManager(secret string, accessExpires time.Duration) *TokenManager {
	if accessExpires <= 0 {
		accessExpires = 15 * time.Minute
	}
	return &TokenManager{
		secretKey:     []byte(secret),
		issuer:        "traceline",
		accessExpires: accessExpires,
	}
}

// AccessExpires returns the configured access token lifetime.
func (tm *TokenManager) AccessExpires() time.Duration {
	return tm.accessExpires
}

// GenerateAccessToken signs a new short-lived stateless JWT for a user.
func (tm *TokenManager) GenerateAccessToken(user *domain.User) (string, error) {
	return tm.GenerateCustomAccessToken(user, tm.accessExpires)
}

// GenerateCustomAccessToken signs a JWT with a specified expiration duration (useful for tests or custom session lifetimes).
func (tm *TokenManager) GenerateCustomAccessToken(user *domain.User, expires time.Duration) (string, error) {
	now := time.Now()
	claims := AccessTokenClaims{
		UserID:   user.ID,
		Email:    user.Email,
		FullName: user.FullName,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tm.issuer,
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expires)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(tm.secretKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign access token: %w", err)
	}
	return signed, nil
}

// ValidateAccessToken verifies the token signature and returns claims if valid.
func (tm *TokenManager) ValidateAccessToken(tokenStr string) (*AccessTokenClaims, error) {
	parsedToken, err := jwt.ParseWithClaims(
		tokenStr,
		&AccessTokenClaims{},
		func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return tm.secretKey, nil
		},
	)

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredJWT
		}
		return nil, fmt.Errorf("%w: %v", ErrMalformedJWT, err)
	}

	claims, ok := parsedToken.Claims.(*AccessTokenClaims)
	if !ok || !parsedToken.Valid {
		return nil, ErrInvalidTokenClaims
	}

	return claims, nil
}

// ValidateTokenUserID validates the token and returns the UserID string.
func (tm *TokenManager) ValidateTokenUserID(tokenStr string) (string, error) {
	claims, err := tm.ValidateAccessToken(tokenStr)
	if err != nil {
		return "", err
	}
	return claims.UserID, nil
}
