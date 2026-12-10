package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

var errNilDependencies = errors.New("worker dependencies must not be nil")

// Worker управляет пулом фоновых горутин, которые забирают задачи из Redis
// и координируют асинхронный ИИ-анализ сдач и черновиков.
type Worker struct {
	// Чтение метаданных сдачи и сохранение отчёта по ИИ в PostgreSQL
	db domain.DBRepository
	// Чтение .docx-файлов сданных работ из хранилища
	files domain.FileRepository
	// Очередь AIJob, временные тексты и результаты черновиков
	redis domain.RedisRepository
	// gRPC-клиент к Python ML-сервису
	ml domain.MLClient
	// Параметры работы пула, таймауты, ретраи и экстрактор текста
	cfg Config
	// Структурированный логгер воркера
	logger *zap.Logger
}

// NewWorker создаёт пул воркеров с базовыми настройками и применяет переданные опции.
// Вызывается на этапе сборки зависимостей в app.Run.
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

// workerLoop реализует транспортный цикл одного воркера: извлекает задачу из Redis,
// сдерживает нагрузку через backoff при сбоях очереди и передаёт задачу на обработку.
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
			if errors.Is(err, domain.ErrNotFound) || errors.Is(err, redis.Nil) {
				backoff = w.cfg.InitialBackoff
				continue
			}

			log.Warn("failed to dequeue AI job", zap.Error(err), zap.Duration("backoff", backoff))
			if !sleepWithContext(ctx, backoff) {
				return
			}
			backoff *= 2
			if backoff > w.cfg.MaxBackoff {
				backoff = w.cfg.MaxBackoff
			}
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

// sleepWithContext выполняет паузу, которая немедленно прерывается при отмене контекста,
// чтобы воркер не задерживал остановку приложения.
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
