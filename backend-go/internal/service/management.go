package service

import (
	"backend-go/internal/domain"
	"context"

	"go.uber.org/zap"
)

type ManagementService struct {
	db     domain.DBRepository
	logger *zap.Logger
}

var _ domain.ManagementService = (*ManagementService)(nil)

func NewManagementService(db domain.DBRepository, logger *zap.Logger) *ManagementService {
	return &ManagementService{
		db:     db,
		logger: logger,
	}
}

func (s *ManagementService) Health(ctx context.Context) error {
	if err := s.db.Ping(ctx); err != nil {
		s.logger.Error("postgres health check failed", zap.Error(err))
		return domain.ErrServiceUnavailable
	}
	return nil
}

func (s *ManagementService) GetCurrentTopic(ctx context.Context) (domain.Topic, error) {
	return domain.Topic{}, nil
}

func (s *ManagementService) GetAdminDashboardStats(ctx context.Context) (domain.AdminDashboardStats, error) {
	return domain.AdminDashboardStats{}, nil
}
