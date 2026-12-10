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

	// dummyHash — хеш для проверки пароля несуществующего пользователя: время ответа
	// не выдаёт, существует ли логин.
	dummyHash     string
	dummyHashOnce sync.Once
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
		db:         db,
		hasher:     hasher,
		tokens:     tokens,
		refreshTTL: refreshTTL,
		logger:     logger,
	}
}

func (s *AuthService) Login(ctx context.Context, login, password string) (domain.AuthResult, error) {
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

// Refresh обменивает действующий refresh-токен на новую пару (ротация: старый отзывается).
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

// Logout отзывает refresh-токен. Отсутствующий или неизвестный токен — не ошибка.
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
