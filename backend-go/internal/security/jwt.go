package security

import (
	"backend-go/internal/domain"
	"crypto/rsa"
	"time"
)

type TokenManager struct {
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	accessTTL  time.Duration
	refreshTTL time.Duration
}

var _ domain.TokenManager = (*TokenManager)(nil)

func NewTokenManager(privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey, accessTTL, refreshTTL time.Duration) *TokenManager {
	return &TokenManager{
		privateKey: privateKey,
		publicKey:  publicKey,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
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
