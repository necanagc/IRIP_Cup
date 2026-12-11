package http

import (
	"backend-go/internal/gen/openapi"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/zap"
)

type noopStrictServer struct {
	openapi.StrictServerInterface
}

func TestRouterNoRouteAndNoMethodJSON(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRouter(RouterParams{
		Handler:   noopStrictServer{},
		Logger:    zap.NewNop(),
		PublicKey: &key.PublicKey,
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantCode   openapi.ErrorCode
	}{
		{"unknown route", http.MethodGet, "/api/v1/does-not-exist", http.StatusNotFound, openapi.NOTFOUND},
		{"method not allowed", http.MethodDelete, "/api/v1/health", http.StatusMethodNotAllowed, openapi.BADREQUEST},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			var body openapi.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("invalid json %q: %v", rec.Body.String(), err)
			}
			if body.Code != tt.wantCode || body.Message == "" {
				t.Fatalf("unexpected body: %+v", body)
			}
		})
	}
}
