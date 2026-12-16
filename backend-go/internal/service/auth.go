package service

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type AuthService struct {
	db         domain.DBRepository
	hasher     domain.PasswordHasher
	tokens     domain.TokenManager
	refreshTTL time.Duration
	logger     *zap.Logger

	// Защита от перебора логинов по времени ответа.
	dummyHash     string
	dummyHashOnce sync.Once
	argonSlots    chan struct{}
	loginMu       sync.Mutex
	loginAttempts map[string]loginWindow
}

type loginWindow struct {
	started time.Time
	count   int
}

var _ domain.AuthService = (*AuthService)(nil)

func NewAuthService(
	db domain.DBRepository,
	hasher domain.PasswordHasher,
	tokens domain.TokenManager,
	refreshTTL time.Duration,
	logger *zap.Logger,
) *AuthService {
	return &AuthService{
		db:            db,
		hasher:        hasher,
		tokens:        tokens,
		refreshTTL:    refreshTTL,
		logger:        logger,
		argonSlots:    make(chan struct{}, 8),
		loginAttempts: make(map[string]loginWindow),
	}
}

func (s *AuthService) Login(ctx context.Context, login, password string) (domain.AuthResult, error) {
	login = strings.ToLower(strings.TrimSpace(login))
	if !s.allowLogin(login) {
		return domain.AuthResult{}, domain.ErrRateLimited
	}
	select {
	case s.argonSlots <- struct{}{}:
		defer func() { <-s.argonSlots }()
	case <-ctx.Done():
		return domain.AuthResult{}, ctx.Err()
	}
	user, err := s.db.GetUserByLogin(ctx, strings.TrimSpace(login))
	if errors.Is(err, domain.ErrNotFound) {
		s.verifyDummy(password)
		return domain.AuthResult{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return domain.AuthResult{}, err
	}

	ok, err := s.hasher.Verify(password, user.PasswordHash)
	if err != nil {
		return domain.AuthResult{}, fmt.Errorf("verify password for user %s: %w", user.ID, err)
	}
	if !ok {
		return domain.AuthResult{}, domain.ErrInvalidCredentials
	}

	rawRefresh, refresh, err := s.newRefreshToken(user.ID)
	if err != nil {
		return domain.AuthResult{}, err
	}
	if err := s.db.CreateRefreshToken(ctx, refresh); err != nil {
		return domain.AuthResult{}, err
	}
	return s.authResult(user, rawRefresh, refresh)
}

// allowLogin throttles each normalized account identifier and bounds limiter memory.
func (s *AuthService) allowLogin(login string) bool {
	now := time.Now()
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if len(s.loginAttempts) > 4096 {
		for key, w := range s.loginAttempts {
			if now.Sub(w.started) >= time.Minute {
				delete(s.loginAttempts, key)
			}
		}
		if len(s.loginAttempts) > 4096 {
			return false
		}
	}
	w := s.loginAttempts[login]
	if now.Sub(w.started) >= time.Minute {
		w = loginWindow{started: now}
	}
	if w.count >= 5 {
		s.loginAttempts[login] = w
		return false
	}
	w.count++
	s.loginAttempts[login] = w
	return true
}

func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (domain.AuthResult, error) {
	if rawRefreshToken == "" {
		return domain.AuthResult{}, domain.ErrRefreshTokenInvalid
	}
	oldHash := s.tokens.HashRefreshToken(rawRefreshToken)

	current, err := s.db.GetRefreshTokenByHash(ctx, oldHash)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.AuthResult{}, domain.ErrRefreshTokenInvalid
	}
	if err != nil {
		return domain.AuthResult{}, err
	}
	if current.RevokedAt != nil || !time.Now().Before(current.ExpiresAt) {
		return domain.AuthResult{}, domain.ErrRefreshTokenInvalid
	}

	user, err := s.db.GetUserByID(ctx, current.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.AuthResult{}, domain.ErrRefreshTokenInvalid
	}
	if err != nil {
		return domain.AuthResult{}, err
	}

	rawRefresh, refresh, err := s.newRefreshToken(user.ID)
	if err != nil {
		return domain.AuthResult{}, err
	}
	if err := s.db.RotateRefreshToken(ctx, oldHash, refresh); err != nil {
		return domain.AuthResult{}, err
	}
	return s.authResult(user, rawRefresh, refresh)
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	if rawRefreshToken == "" {
		return nil
	}
	return s.db.RevokeRefreshToken(ctx, s.tokens.HashRefreshToken(rawRefreshToken))
}

func (s *AuthService) GetCurrentUser(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	user, err := s.db.GetUserByID(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, domain.ErrUnauthorized // токен валиден, но пользователь удалён
	}
	return user, err
}

func (s *AuthService) newRefreshToken(userID uuid.UUID) (string, domain.RefreshToken, error) {
	raw, hash, err := s.tokens.GenerateRefreshToken()
	if err != nil {
		return "", domain.RefreshToken{}, err
	}
	return raw, domain.RefreshToken{
		UserID:    userID,
		TokenHash: hash,
		ExpiresAt: time.Now().Add(s.refreshTTL),
	}, nil
}

func (s *AuthService) authResult(user domain.User, rawRefresh string, refresh domain.RefreshToken) (domain.AuthResult, error) {
	access, expiresIn, err := s.tokens.GenerateAccessToken(domain.Actor{UserID: user.ID, Role: user.Role})
	if err != nil {
		return domain.AuthResult{}, err
	}
	return domain.AuthResult{
		AccessToken:      access,
		ExpiresIn:        expiresIn,
		RefreshToken:     rawRefresh,
		RefreshExpiresAt: refresh.ExpiresAt,
		User:             user,
	}, nil
}

func (s *AuthService) verifyDummy(password string) {
	s.dummyHashOnce.Do(func() {
		hash, err := s.hasher.Hash(uuid.NewString())
		if err != nil {
			s.logger.Error("generate dummy password hash", zap.Error(err))
			return
		}
		s.dummyHash = hash
	})
	if s.dummyHash != "" {
		_, _ = s.hasher.Verify(password, s.dummyHash)
	}
}
