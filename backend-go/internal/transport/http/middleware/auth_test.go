package middleware

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"backend-go/internal/security"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func loadPolicy(t *testing.T) AccessPolicy {
	t.Helper()
	spec, err := openapi.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	policy, err := NewAccessPolicy(spec)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

func TestAccessPolicyFromSpec(t *testing.T) {
	policy := loadPolicy(t)
	tests := []struct {
		method, route string
		bearer        bool
		roles         []domain.UserRole
	}{
		{"GET", "/api/v1/health", false, nil},
		{"POST", "/api/v1/auth/login", false, nil},
		{"POST", "/api/v1/auth/refresh", false, nil},
		{"GET", "/api/v1/auth/me", true, []domain.UserRole{domain.RoleStudent, domain.RoleTeacher, domain.RoleAdmin}},
		{"POST", "/api/v1/submissions", true, []domain.UserRole{domain.RoleStudent}},
		{"GET", "/api/v1/submissions", true, []domain.UserRole{domain.RoleTeacher}},
		{"GET", "/api/v1/submissions/:submissionId", true, []domain.UserRole{domain.RoleStudent, domain.RoleTeacher}},
		{"GET", "/api/v1/admin/stats", true, []domain.UserRole{domain.RoleAdmin}},
	}
	for _, tt := range tests {
		got, ok := policy.Lookup(tt.method, tt.route)
		if !ok {
			t.Errorf("%s %s: no policy", tt.method, tt.route)
			continue
		}
		if got.RequireBearer != tt.bearer || !slices.Equal(got.Roles, tt.roles) {
			t.Errorf("%s %s: got %+v, want bearer=%v roles=%v", tt.method, tt.route, got, tt.bearer, tt.roles)
		}
	}
}

func TestAuthenticateAuthorize(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	tokens, err := security.NewTokenManager(security.JWTParams{
		PrivateKeyPEM:  pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}),
		PublicKeyPEM:   pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}),
		AccessTokenTTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	tokenFor := func(role domain.UserRole) string {
		tok, _, err := tokens.GenerateAccessToken(domain.Actor{UserID: uuid.New(), Role: role})
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + tok
	}

	policy := loadPolicy(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Authenticate(policy, tokens.PublicKey()), Authorize(policy))
	ok := func(c *gin.Context) {
		if _, found := ActorFromContext(c); !found && c.FullPath() != "/api/v1/health" {
			t.Errorf("%s: actor not in context", c.FullPath())
		}
		c.Status(http.StatusOK)
	}
	r.GET("/api/v1/health", ok)
	r.GET("/api/v1/admin/stats", ok)
	r.GET("/api/v1/submissions/:submissionId", ok)
	r.GET("/api/v1/unlisted", ok) // маршрута нет в контракте

	tests := []struct {
		name, path, auth string
		want             int
	}{
		{"public without token", "/api/v1/health", "", http.StatusOK},
		{"missing token", "/api/v1/admin/stats", "", http.StatusUnauthorized},
		{"malformed header", "/api/v1/admin/stats", "Token abc", http.StatusUnauthorized},
		{"invalid token", "/api/v1/admin/stats", "Bearer abc", http.StatusUnauthorized},
		{"wrong role", "/api/v1/admin/stats", tokenFor(domain.RoleStudent), http.StatusForbidden},
		{"right role", "/api/v1/admin/stats", tokenFor(domain.RoleAdmin), http.StatusOK},
		{"one of roles", "/api/v1/submissions/" + uuid.NewString(), tokenFor(domain.RoleTeacher), http.StatusOK},
		{"admin on student/teacher route", "/api/v1/submissions/" + uuid.NewString(), tokenFor(domain.RoleAdmin), http.StatusForbidden},
		{"route outside contract", "/api/v1/unlisted", tokenFor(domain.RoleAdmin), http.StatusForbidden},
		{"unknown route", "/nope", "", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.auth != "" {
				req.Header.Set("Authorization", tt.auth)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}
