package service

import (
	"backend-go/internal/domain"
	"context"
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
	return domain.AuthResult{}, nil
}

func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (domain.AuthResult, error) {
	return domain.AuthResult{}, nil
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	return nil
}

func (s *AuthService) GetCurrentUser(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	return domain.User{}, nil
}
