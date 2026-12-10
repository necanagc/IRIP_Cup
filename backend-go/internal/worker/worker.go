package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"sync"
	"time"

	"go.uber.org/zap"
)

var errNilDependencies = errors.New("worker dependencies must not be nil")

// Worker управляет пулом фоновых горутин, которые забирают задачи из Redis
// и координируют асинхронный ИИ-анализ сдач и черновиков.
type Worker struct {
	db     domain.DBRepository
	files  domain.FileRepository
	redis  domain.RedisRepository
	ml     domain.MLClient
	cfg    Config
	logger *zap.Logger
}

func NewWorker(
	db domain.DBRepository,
	files domain.FileRepository,
	redisRepo domain.RedisRepository,
	ml domain.MLClient,
	concurrency int,
	logger *zap.Logger,
	opts ...Option,
) *Worker {
	if logger == nil {
		logger = zap.NewNop()
	}

	w := &Worker{
		db:     db,
		files:  files,
		redis:  redisRepo,
		ml:     ml,
		cfg:    defaultConfig(concurrency),
		logger: logger,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(w)
		}
	}
	return w
}

// Run запускает concurrency горутин-воркеров и блокируется до отмены ctx
// и корректного завершения всех активных обработчиков (graceful shutdown).
func (w *Worker) Run(ctx context.Context) error {
	if w.db == nil || w.files == nil || w.redis == nil || w.ml == nil {
		return errNilDependencies
	}

	w.logger.Info("starting AI worker pool", zap.Int("concurrency", w.cfg.Concurrency))

	var wg sync.WaitGroup
	for i := 0; i < w.cfg.Concurrency; i++ {
		workerID := i + 1
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			w.workerLoop(ctx, id)
		}(workerID)
	}

	wg.Wait()
	w.logger.Info("AI worker pool stopped")
	return ctx.Err()
}

func (w *Worker) workerLoop(ctx context.Context, workerID int) {
	log := w.logger.With(zap.Int("worker_id", workerID))
	backoff := w.cfg.InitialBackoff

	for {
		if ctx.Err() != nil {
			return
		}

		job, err := w.redis.DequeueAIJob(ctx, w.cfg.DequeueTimeout)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return
			}
			if errors.Is(err, domain.ErrNotFound) {
				backoff = w.cfg.InitialBackoff
				continue
			}

			log.Warn("failed to dequeue AI job", zap.Error(err), zap.Duration("backoff", backoff))
			if !sleepWithContext(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, w.cfg.MaxBackoff)
			continue
		}

		backoff = w.cfg.InitialBackoff
		w.processJobSafe(ctx, job, log)
	}
}

// processJobSafe служит границей безопасности при выполнении задачи: перехватывает паники,
// чтобы ошибка в одном документе не остановила воркер, и маршрутизирует по job.Kind.
func (w *Worker) processJobSafe(ctx context.Context, job domain.AIJob, log *zap.Logger) {
	defer func() {
		if r := recover(); r != nil {
			log.Error("panic recovered in AI worker", zap.Any("panic", r), zap.String("kind", string(job.Kind)))
			w.failJobAfterPanic(ctx, job, log)
		}
	}()

	switch job.Kind {
	case domain.AIJobKindSubmission:
		w.processSubmissionJob(ctx, job, log)
	case domain.AIJobKindDraft:
		w.processDraftJob(ctx, job, log)
	default:
		log.Warn("unknown AI job kind, skipping", zap.String("kind", string(job.Kind)))
	}
}

// failJobAfterPanic не даёт задаче после паники навсегда остаться в статусе queued.
func (w *Worker) failJobAfterPanic(ctx context.Context, job domain.AIJob, log *zap.Logger) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.cfg.CleanupTimeout)
	defer cancel()

	report := newFailedReport("", defaultFailedMessage)

	switch job.Kind {
	case domain.AIJobKindSubmission:
		if job.SubmissionID == nil {
			return
		}
		uploadedAt := time.Time{}
		if job.UploadedAt != nil {
			uploadedAt = *job.UploadedAt
		} else {
			sub, err := w.db.GetSubmissionForAI(cleanupCtx, *job.SubmissionID)
			if err != nil {
				log.Error("failed to load submission after panic", zap.Error(err))
				return
			}
			uploadedAt = sub.UploadedAt
		}
		if _, err := w.db.SaveSubmissionAIResult(cleanupCtx, *job.SubmissionID, uploadedAt, report); err != nil {
			log.Error("failed to mark submission failed after panic", zap.Error(err))
		}

	case domain.AIJobKindDraft:
		if job.DraftCheckID == nil {
			return
		}
		if err := w.redis.DeleteDraftText(cleanupCtx, *job.DraftCheckID); err != nil {
			log.Warn("failed to delete draft text after panic", zap.Error(err))
		}
		if err := w.redis.UpdateDraftCheckAI(cleanupCtx, *job.DraftCheckID, report); err != nil && !errors.Is(err, domain.ErrNotFound) {
			log.Warn("failed to mark draft failed after panic", zap.Error(err))
		}
	}
}

// requeueJob возвращает прерванную при остановке задачу обратно в Redis,
// чтобы она не потерялась в статусе queued.
func (w *Worker) requeueJob(ctx context.Context, job domain.AIJob, log *zap.Logger) {
	requeueCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.cfg.CleanupTimeout)
	defer cancel()

	if err := w.redis.EnqueueAIJob(requeueCtx, job); err != nil {
		log.Warn("failed to requeue interrupted AI job", zap.Error(err))
	}
}

// sleepWithContext выполняет паузу, которая немедленно прерывается при отмене контекста.
func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
