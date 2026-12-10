package security

import (
	"backend-go/internal/domain"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	tokenIssuer   = "gostcontrol-backend"
	tokenAudience = "gostcontrol-api"
	// clockSkew — допустимое расхождение часов при проверке exp/nbf/iat.
	clockSkew = 30 * time.Second
	// refreshTokenBytes — 256 бит энтропии refresh-токена.
	refreshTokenBytes = 32
)

// ErrInvalidAccessToken — access-токен невалиден (подпись, срок, формат, claims).
var ErrInvalidAccessToken = errors.New("security: invalid access token")

type JWTParams struct {
	PrivateKeyPEM   []byte
	PublicKeyPEM    []byte
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
}

type TokenManager struct {
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	accessTTL  time.Duration
	refreshTTL time.Duration
}

var _ domain.TokenManager = (*TokenManager)(nil)

type accessClaims struct {
	Role domain.UserRole `json:"role"`
	jwt.RegisteredClaims
}

func NewTokenManager(params JWTParams) (*TokenManager, error) {
	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM(params.PrivateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse rsa private key: %w", err)
	}
	publicKey, err := jwt.ParseRSAPublicKeyFromPEM(params.PublicKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse rsa public key: %w", err)
	}
	if !privateKey.PublicKey.Equal(publicKey) {
		return nil, errors.New("jwt public key does not match private key")
	}

	return &TokenManager{
		privateKey: privateKey,
		publicKey:  publicKey,
		accessTTL:  params.AccessTokenTTL,
		refreshTTL: params.RefreshTokenTTL,
	}, nil
}

func (m *TokenManager) PublicKey() *rsa.PublicKey {
	return m.publicKey
}

// GenerateAccessToken выпускает RS256 access-токен. Возвращает токен и время жизни в секундах.
func (m *TokenManager) GenerateAccessToken(actor domain.Actor) (string, int64, error) {
	now := time.Now().UTC()
	claims := accessClaims{
		Role: actor.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   actor.UserID.String(),
			Audience:  jwt.ClaimStrings{tokenAudience},
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
			NotBefore: jwt.NewNumericDate(now),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        uuid.NewString(),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(m.privateKey)
	if err != nil {
		return "", 0, fmt.Errorf("sign access token: %w", err)
	}
	return token, int64(m.accessTTL.Seconds()), nil
}

func (m *TokenManager) ParseAccessToken(token string) (domain.Actor, error) {
	return ParseAccessToken(m.publicKey, token)
}

// ParseAccessToken проверяет access-токен публичным ключом: только RS256
// (защита от alg=none и подмены на HS256), iss, aud, обязательный exp.
func ParseAccessToken(publicKey *rsa.PublicKey, token string) (domain.Actor, error) {
	claims := &accessClaims{}
	_, err := jwt.ParseWithClaims(token, claims,
		func(*jwt.Token) (any, error) { return publicKey, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(clockSkew),
	)
	if err != nil {
		return domain.Actor{}, fmt.Errorf("%w: %v", ErrInvalidAccessToken, err)
	}
	userID, err := uuid.Parse(claims.Subject)
	if err != nil || !claims.Role.Valid() {
		return domain.Actor{}, ErrInvalidAccessToken
	}
	return domain.Actor{UserID: userID, Role: claims.Role}, nil
}

// GenerateRefreshToken возвращает непрозрачный refresh-токен (base64url) и его SHA-256 hex.
// В БД хранится только хеш.
func (m *TokenManager) GenerateRefreshToken() (string, string, error) {
	buf := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	return raw, m.HashRefreshToken(raw), nil
}

// HashRefreshToken — SHA-256 (hex). Медленный хеш не нужен: токен случайный, 256 бит.
func (m *TokenManager) HashRefreshToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}
