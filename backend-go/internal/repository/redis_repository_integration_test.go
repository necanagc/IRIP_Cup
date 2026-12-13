//go:build integration

// Запуск: TEST_REDIS_ADDR=localhost:6379 go test -tags integration ./internal/repository/
package repository

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func setupRedis(t *testing.T) (*RedisRepository, *redis.Client) {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR is not set")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	queue := "it_queue_" + uuid.NewString()
	t.Cleanup(func() {
		_ = client.Del(context.Background(), queue).Err()
		_ = client.Close()
	})
	return NewRedisRepository(client, queue, zap.NewNop()), client
}

func TestDraftCheckStorage(t *testing.T) {
	repo, client := setupRedis(t)
	ctx := context.Background()
	check := domain.DraftCheck{
		ID:          uuid.New(),
		OwnerUserID: uuid.New(),
		Mode:        domain.DraftModeAiOnly,
		FileName:    "d.docx",
		CreatedAt:   time.Now().UTC(),
	}
	queued := domain.NewQueuedAiReport()
	check.AiReport = &queued

	if err := repo.SaveDraftCheck(ctx, check, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateDraftCheckAI(ctx, check.ID, domain.NewUnavailableAiReport("x")); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetDraftCheck(ctx, check.ID)
	if err != nil || got.OwnerUserID != check.OwnerUserID || got.AiReport.Status != domain.MlStatusUnavailable {
		t.Fatalf("got %+v, err=%v", got, err)
	}
	if ttl := client.TTL(ctx, draftCheckKey(check.ID)).Val(); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("TTL lost after update: %v", ttl)
	}
	if _, err := repo.GetDraftCheck(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing draft: err = %v", err)
	}
	if err := repo.UpdateDraftCheckAI(ctx, uuid.New(), queued); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("update missing draft: err = %v", err)
	}

	if err := repo.SaveDraftText(ctx, check.ID, "текст", time.Minute); err != nil {
		t.Fatal(err)
	}
	if text, err := repo.GetDraftText(ctx, check.ID); err != nil || text != "текст" {
		t.Fatalf("text = %q, err=%v", text, err)
	}
	if err := repo.DeleteDraftText(ctx, check.ID); err != nil {
		t.Fatal(err)
	}
	_ = client.Del(ctx, draftCheckKey(check.ID)).Err()
}

func TestAIQueueFIFO(t *testing.T) {
	repo, _ := setupRedis(t)
	ctx := context.Background()
	first := uuid.New()
	second := uuid.New()
	for _, id := range []uuid.UUID{first, second} {
		if err := repo.EnqueueAIJob(ctx, domain.AIJob{Kind: domain.AIJobKindDraft, DraftCheckID: &id}); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []uuid.UUID{first, second} {
		job, err := repo.DequeueAIJob(ctx, time.Second)
		if err != nil || *job.DraftCheckID != want {
			t.Fatalf("job = %+v, err=%v, want %s", job, err, want)
		}
	}
	if _, err := repo.DequeueAIJob(ctx, 100*time.Millisecond); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("empty queue: err = %v", err)
	}
}

func TestDraftRateLimitAndQueueCapacity(t *testing.T) {
	repo, client := setupRedis(t)
	ctx := context.Background()
	userID := uuid.New()
	defer client.Del(ctx, "draft_rate:"+userID.String())
	for i := int64(0); i < 2; i++ {
		allowed, err := repo.AllowDraftCheck(ctx, userID, 2, time.Minute)
		if err != nil || !allowed { t.Fatalf("attempt %d allowed=%v err=%v", i, allowed, err) }
	}
	if allowed, err := repo.AllowDraftCheck(ctx, userID, 2, time.Minute); err != nil || allowed {
		t.Fatalf("over limit allowed=%v err=%v", allowed, err)
	}
	for i := 0; i < 64; i++ {
		id := uuid.New()
		if err := repo.EnqueueAIJob(ctx, domain.AIJob{Kind: domain.AIJobKindDraft, DraftCheckID: &id}); err != nil { t.Fatalf("enqueue %d: %v", i, err) }
	}
	id := uuid.New()
	if err := repo.EnqueueAIJob(ctx, domain.AIJob{Kind: domain.AIJobKindDraft, DraftCheckID: &id}); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("queue overflow error=%v", err)
	}
}
