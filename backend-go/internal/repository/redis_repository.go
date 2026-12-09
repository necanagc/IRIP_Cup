package repository

import (
	"backend-go/internal/domain"
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type RedisRepository struct {
	client   *redis.Client
	queueKey string
	logger   *zap.Logger
}

var _ domain.RedisRepository = (*RedisRepository)(nil)

func NewRedisRepository(client *redis.Client, queueKey string, logger *zap.Logger) *RedisRepository {
	return &RedisRepository{
		client:   client,
		queueKey: queueKey,
		logger:   logger,
	}
}

func (r *RedisRepository) SaveDraftCheck(ctx context.Context, check domain.DraftCheck, ttl time.Duration) error {
	return nil
}

func (r *RedisRepository) GetDraftCheck(ctx context.Context, checkID uuid.UUID) (domain.DraftCheck, error) {
	return domain.DraftCheck{}, nil
}

func (r *RedisRepository) UpdateDraftCheckAI(ctx context.Context, checkID uuid.UUID, report domain.AiReport) error {
	return nil
}

func (r *RedisRepository) SaveDraftText(ctx context.Context, checkID uuid.UUID, text string, ttl time.Duration) error {
	return nil
}

func (r *RedisRepository) GetDraftText(ctx context.Context, checkID uuid.UUID) (string, error) {
	return "", nil
}

func (r *RedisRepository) DeleteDraftText(ctx context.Context, checkID uuid.UUID) error {
	return nil
}

func (r *RedisRepository) EnqueueAIJob(ctx context.Context, job domain.AIJob) error {
	return nil
}

func (r *RedisRepository) DequeueAIJob(ctx context.Context, timeout time.Duration) (domain.AIJob, error) {
	return domain.AIJob{}, nil
}
