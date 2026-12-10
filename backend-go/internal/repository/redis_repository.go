package repository

import (
	"backend-go/internal/domain"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// RedisRepository хранит эфемерные черновые проверки (только с TTL, без записи в PostgreSQL)
// и очередь задач ИИ-анализа.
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

func draftCheckKey(id uuid.UUID) string { return "draft_check:" + id.String() }
func draftTextKey(id uuid.UUID) string  { return "draft_text:" + id.String() }

func (r *RedisRepository) SaveDraftCheck(ctx context.Context, check domain.DraftCheck, ttl time.Duration) error {
	payload, err := json.Marshal(check)
	if err != nil {
		return fmt.Errorf("save draft check: %w", err)
	}
	if err := r.client.Set(ctx, draftCheckKey(check.ID), payload, ttl).Err(); err != nil {
		return fmt.Errorf("save draft check: %w", err)
	}
	return nil
}

// GetDraftCheck возвращает черновую проверку; истёкшая или несуществующая — domain.ErrNotFound.
func (r *RedisRepository) GetDraftCheck(ctx context.Context, checkID uuid.UUID) (domain.DraftCheck, error) {
	payload, err := r.client.Get(ctx, draftCheckKey(checkID)).Bytes()
	if err != nil {
		return domain.DraftCheck{}, fmt.Errorf("get draft check: %w", redisNotFound(err))
	}
	var check domain.DraftCheck
	if err := json.Unmarshal(payload, &check); err != nil {
		return domain.DraftCheck{}, fmt.Errorf("decode draft check: %w", err)
	}
	return check, nil
}

// UpdateDraftCheckAI записывает ИИ-отчёт в черновую проверку, сохраняя оставшийся TTL.
// Оптимистичная блокировка (WATCH) защищает от гонки с параллельной записью.
func (r *RedisRepository) UpdateDraftCheckAI(ctx context.Context, checkID uuid.UUID, report domain.AiReport) error {
	key := draftCheckKey(checkID)
	err := r.client.Watch(ctx, func(tx *redis.Tx) error {
		payload, err := tx.Get(ctx, key).Bytes()
		if err != nil {
			return redisNotFound(err)
		}
		var check domain.DraftCheck
		if err := json.Unmarshal(payload, &check); err != nil {
			return err
		}
		check.AiReport = &report
		if payload, err = json.Marshal(check); err != nil {
			return err
		}
		_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
			pipe.SetArgs(ctx, key, payload, redis.SetArgs{KeepTTL: true, Mode: "XX"})
			return nil
		})
		return err
	}, key)
	if err != nil {
		return fmt.Errorf("update draft check ai: %w", err)
	}
	return nil
}

func (r *RedisRepository) SaveDraftText(ctx context.Context, checkID uuid.UUID, text string, ttl time.Duration) error {
	if err := r.client.Set(ctx, draftTextKey(checkID), text, ttl).Err(); err != nil {
		return fmt.Errorf("save draft text: %w", err)
	}
	return nil
}

func (r *RedisRepository) GetDraftText(ctx context.Context, checkID uuid.UUID) (string, error) {
	text, err := r.client.Get(ctx, draftTextKey(checkID)).Result()
	if err != nil {
		return "", fmt.Errorf("get draft text: %w", redisNotFound(err))
	}
	return text, nil
}

func (r *RedisRepository) DeleteDraftText(ctx context.Context, checkID uuid.UUID) error {
	if err := r.client.Del(ctx, draftTextKey(checkID)).Err(); err != nil {
		return fmt.Errorf("delete draft text: %w", err)
	}
	return nil
}

// EnqueueAIJob кладёт задачу в начало списка; DequeueAIJob забирает с конца (FIFO).
func (r *RedisRepository) EnqueueAIJob(ctx context.Context, job domain.AIJob) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("enqueue ai job: %w", err)
	}
	if err := r.client.LPush(ctx, r.queueKey, payload).Err(); err != nil {
		return fmt.Errorf("enqueue ai job: %w", err)
	}
	return nil
}

// DequeueAIJob блокируется до появления задачи или истечения timeout.
// Пустая очередь по таймауту — domain.ErrNotFound.
func (r *RedisRepository) DequeueAIJob(ctx context.Context, timeout time.Duration) (domain.AIJob, error) {
	res, err := r.client.BRPop(ctx, timeout, r.queueKey).Result()
	if err != nil {
		return domain.AIJob{}, fmt.Errorf("dequeue ai job: %w", redisNotFound(err))
	}
	var job domain.AIJob
	if err := json.Unmarshal([]byte(res[1]), &job); err != nil { // res = [key, value]
		return domain.AIJob{}, fmt.Errorf("decode ai job: %w", err)
	}
	return job, nil
}

func redisNotFound(err error) error {
	if errors.Is(err, redis.Nil) {
		return domain.ErrNotFound
	}
	return err
}
