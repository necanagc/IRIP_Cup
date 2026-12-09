package security

import (
	"backend-go/internal/domain"
	"crypto/rsa"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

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

func NewTokenManager(params JWTParams) (*TokenManager, error) {
	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM(params.PrivateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse rsa private key: %w", err)
	}
	publicKey, err := jwt.ParseRSAPublicKeyFromPEM(params.PublicKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse rsa public key: %w", err)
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

func (m *TokenManager) GenerateAccessToken(actor domain.Actor) (string, int64, error) {
	return "", 0, nil
}

func (m *TokenManager) ParseAccessToken(token string) (domain.Actor, error) {
	return domain.Actor{}, nil
}

func (m *TokenManager) GenerateRefreshToken() (string, string, error) {
	return "", "", nil
}

func (m *TokenManager) HashRefreshToken(rawToken string) string {
	return ""
}
