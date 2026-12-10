package service

import (
	"backend-go/internal/domain"
	"context"
	"math"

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
	return s.db.GetCurrentTopic(ctx)
}

// GetAdminDashboardStats дополняет счётчики из БД процентами:
// % сдавших — от числа студентов; % строго соответствующих ГОСТ — от числа сданных;
// средний % ИИ — по успешно завершённым проверкам. Пустая выборка — nil («Нет данных»).
func (s *ManagementService) GetAdminDashboardStats(ctx context.Context) (domain.AdminDashboardStats, error) {
	stats, err := s.db.GetAdminDashboardStats(ctx, domain.DefaultTopicID)
	if err != nil {
		return domain.AdminDashboardStats{}, err
	}
	stats.Overall = withPercents(stats.Overall)
	for i := range stats.Groups {
		stats.Groups[i].Metrics = withPercents(stats.Groups[i].Metrics)
	}
	return stats, nil
}

// withPercents ожидает в AverageAiPercent среднюю вероятность ИИ в долях (0..1).
func withPercents(m domain.MetricsSummary) domain.MetricsSummary {
	m.SubmittedPercent = percent(m.SubmittedCount, m.TotalStudents)
	m.GostPassedPercent = percent(m.GostPassedCount, m.SubmittedCount)
	if m.AverageAiPercent != nil {
		avg := round2(*m.AverageAiPercent * 100)
		m.AverageAiPercent = &avg
	}
	return m
}

func percent(part, total int) *float64 {
	if total == 0 {
		return nil
	}
	p := round2(float64(part) * 100 / float64(total))
	return &p
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
