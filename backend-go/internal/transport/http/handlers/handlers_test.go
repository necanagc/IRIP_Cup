package handlers

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type stubAuthService struct {
	domain.AuthService
	loginFn   func(ctx context.Context, login, password string) (domain.AuthResult, error)
	refreshFn func(ctx context.Context, rawRefreshToken string) (domain.AuthResult, error)
	logoutFn  func(ctx context.Context, rawRefreshToken string) error
}

func (s stubAuthService) Login(ctx context.Context, login, password string) (domain.AuthResult, error) {
	return s.loginFn(ctx, login, password)
}

func (s stubAuthService) Refresh(ctx context.Context, rawRefreshToken string) (domain.AuthResult, error) {
	return s.refreshFn(ctx, rawRefreshToken)
}

func (s stubAuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	return s.logoutFn(ctx, rawRefreshToken)
}

type stubSubmissionService struct {
	domain.SubmissionService
	commentCalled bool
}

func (s *stubSubmissionService) AddSubmissionComment(context.Context, domain.Actor, domain.AddCommentInput) (domain.TeacherComment, error) {
	s.commentCalled = true
	return domain.TeacherComment{}, nil
}

func newAuthHandler(auth domain.AuthService, cookie CookieSettings) *Handler {
	return NewHandler(HandlerParams{
		Auth:   auth,
		Cookie: cookie,
		Logger: zap.NewNop(),
	})
}

func TestLoginValidation(t *testing.T) {
	called := false
	h := newAuthHandler(stubAuthService{
		loginFn: func(_ context.Context, login, password string) (domain.AuthResult, error) {
			called = true
			return domain.AuthResult{
				AccessToken:      "tok",
				ExpiresIn:        900,
				RefreshToken:     "ref",
				RefreshExpiresAt: time.Now().Add(time.Hour),
				User:             domain.User{ID: uuid.New(), Login: login, Role: domain.RoleStudent},
			}, nil
		},
	}, CookieSettings{Name: "refresh_token", Path: "/api/v1/auth", HTTPOnly: true, SameSite: "lax"})

	invalid := []struct {
		name     string
		login    string
		password string
	}{
		{"whitespace password", "student", "   "},
		{"password over 256 runes", "student", strings.Repeat("а", 257)},
		{"raw login over 128 runes", " " + strings.Repeat("a", 128), "secret"},
		{"whitespace login", "   ", "secret"},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			called = false
			resp, err := h.Login(context.Background(), openapi.LoginRequestObject{
				Body: &openapi.LoginJSONRequestBody{Login: tt.login, Password: tt.password},
			})
			if err != nil {
				t.Fatal(err)
			}
			if called {
				t.Fatal("auth service must not be called on invalid input")
			}
			rec := httptest.NewRecorder()
			if err := resp.VisitLoginResponse(rec); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			var body openapi.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Code != openapi.VALIDATIONERROR {
				t.Fatalf("code = %q, want %q", body.Code, openapi.VALIDATIONERROR)
			}
		})
	}

	t.Run("256-rune password accepted", func(t *testing.T) {
		called = false
		resp, err := h.Login(context.Background(), openapi.LoginRequestObject{
			Body: &openapi.LoginJSONRequestBody{Login: "student", Password: strings.Repeat("а", 256)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !called {
			t.Fatal("expected auth service call")
		}
		rec := httptest.NewRecorder()
		if err := resp.VisitLoginResponse(rec); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})
}

func TestCustomRefreshCookieName(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var gotRefresh, gotLogout string
	h := newAuthHandler(stubAuthService{
		refreshFn: func(_ context.Context, token string) (domain.AuthResult, error) {
			gotRefresh = token
			return domain.AuthResult{
				AccessToken:      "tok",
				ExpiresIn:        900,
				RefreshToken:     "new-ref",
				RefreshExpiresAt: time.Now().Add(time.Hour),
				User:             domain.User{ID: uuid.New(), Login: "u", Role: domain.RoleStudent},
			}, nil
		},
		logoutFn: func(_ context.Context, token string) error {
			gotLogout = token
			return nil
		},
	}, CookieSettings{Name: "__Host-refresh", Path: "/", Secure: true, HTTPOnly: true, SameSite: "lax"})

	makeCtx := func(cookieValue string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
		req.AddCookie(&http.Cookie{Name: "__Host-refresh", Value: cookieValue})
		c.Request = req
		return c
	}

	if _, err := h.RefreshToken(makeCtx("tok-1"), openapi.RefreshTokenRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if gotRefresh != "tok-1" {
		t.Fatalf("refresh token = %q, want tok-1", gotRefresh)
	}

	if _, err := h.Logout(makeCtx("tok-2"), openapi.LogoutRequestObject{}); err != nil {
		t.Fatal(err)
	}
	if gotLogout != "tok-2" {
		t.Fatalf("logout token = %q, want tok-2", gotLogout)
	}
}

func TestAddSubmissionCommentRequiresUploadedAt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &stubSubmissionService{}
	h := NewHandler(HandlerParams{Submissions: svc, Logger: zap.NewNop()})

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("auth.actor", domain.Actor{UserID: uuid.New(), Role: domain.RoleTeacher})

	resp, err := h.AddSubmissionComment(c, openapi.AddSubmissionCommentRequestObject{
		SubmissionId: uuid.New(),
		Body:         &openapi.AddSubmissionCommentJSONRequestBody{CommentText: "ok"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if svc.commentCalled {
		t.Fatal("service must not be called when submission_uploaded_at is missing")
	}

	rec := httptest.NewRecorder()
	if err := resp.VisitAddSubmissionCommentResponse(rec); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	var body openapi.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != openapi.VALIDATIONERROR {
		t.Fatalf("code = %q, want %q", body.Code, openapi.VALIDATIONERROR)
	}
}

func TestFailServiceUnavailableHidesInternalDetails(t *testing.T) {
	h := NewHandler(HandlerParams{Logger: zap.NewNop()})
	err := fmt.Errorf("get user by login: postgres unavailable (%v): %w", errors.New("dial tcp 10.0.0.5:5432: refused"), domain.ErrServiceUnavailable)

	resp := h.fail(err)
	rec := httptest.NewRecorder()
	if err := resp.VisitLoginResponse(rec); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var body openapi.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != openapi.SERVICEUNAVAILABLE || body.Message != domain.ErrServiceUnavailable.Error() {
		t.Fatalf("unexpected error body: %+v", body)
	}
}
