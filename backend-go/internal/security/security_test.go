package security

import (
	"backend-go/internal/domain"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestArgonHasher(t *testing.T) {
	h := NewArgonHasher(8*1024, 1, 1, 16, 32) // облегчённые параметры для теста

	hash, err := h.Hash("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=8192,t=1,p=1$") {
		t.Fatalf("unexpected PHC format: %s", hash)
	}
	if ok, err := h.Verify("s3cret", hash); err != nil || !ok {
		t.Fatalf("correct password rejected: ok=%v err=%v", ok, err)
	}
	if ok, _ := h.Verify("wrong", hash); ok {
		t.Fatal("wrong password accepted")
	}
	// Параметры берутся из хеша: другой экземпляр хешера проверяет старый пароль.
	if ok, _ := NewArgonHasher(64*1024, 3, 2, 16, 32).Verify("s3cret", hash); !ok {
		t.Fatal("hash with other params rejected")
	}
	if _, err := h.Verify("x", "$bcrypt$..."); !errors.Is(err, ErrMalformedHash) {
		t.Fatalf("expected ErrMalformedHash, got %v", err)
	}
}

func newTestTokenManager(t *testing.T, accessTTL time.Duration) *TokenManager {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewTokenManager(JWTParams{
		PrivateKeyPEM:   pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}),
		PublicKeyPEM:    pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}),
		AccessTokenTTL:  accessTTL,
		RefreshTokenTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAccessTokenRoundTrip(t *testing.T) {
	m := newTestTokenManager(t, 15*time.Minute)
	actor := domain.Actor{UserID: uuid.New(), Role: domain.RoleTeacher}

	token, expiresIn, err := m.GenerateAccessToken(actor)
	if err != nil {
		t.Fatal(err)
	}
	if expiresIn != 900 {
		t.Fatalf("expires_in = %d, want 900", expiresIn)
	}
	got, err := m.ParseAccessToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if got != actor {
		t.Fatalf("actor = %+v, want %+v", got, actor)
	}
}

func TestAccessTokenRejected(t *testing.T) {
	m := newTestTokenManager(t, 15*time.Minute)
	other := newTestTokenManager(t, 15*time.Minute)
	actor := domain.Actor{UserID: uuid.New(), Role: domain.RoleStudent}

	expired, _, _ := newTestTokenManagerWithKey(m, -time.Hour).GenerateAccessToken(actor)
	foreign, _, _ := other.GenerateAccessToken(actor)
	hs256, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		Role: domain.RoleAdmin,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: tokenIssuer, Audience: jwt.ClaimStrings{tokenAudience}, Subject: actor.UserID.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte("secret"))
	badRole, _, _ := m.GenerateAccessToken(domain.Actor{UserID: actor.UserID, Role: "root"})

	for name, token := range map[string]string{
		"expired": expired, "foreign key": foreign, "hs256": hs256, "unknown role": badRole, "garbage": "a.b.c",
	} {
		if _, err := m.ParseAccessToken(token); !errors.Is(err, ErrInvalidAccessToken) {
			t.Errorf("%s: expected ErrInvalidAccessToken, got %v", name, err)
		}
	}
}

func newTestTokenManagerWithKey(m *TokenManager, accessTTL time.Duration) *TokenManager {
	clone := *m
	clone.accessTTL = accessTTL
	return &clone
}

func TestRefreshToken(t *testing.T) {
	m := newTestTokenManager(t, time.Minute)
	raw, hash, err := m.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(hash) {
		t.Fatalf("hash %q does not match DB constraint", hash)
	}
	if m.HashRefreshToken(raw) != hash {
		t.Fatal("hash is not deterministic")
	}
	raw2, _, _ := m.GenerateRefreshToken()
	if raw == raw2 {
		t.Fatal("refresh tokens repeat")
	}
}
