package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// processDraftJob выполняет асинхронный ИИ-анализ черновой проверки:
// забирает извлечённый текст из временного ключа Redis, отправляет его в ML-сервис,
// гарантированно удаляет временный ключ с текстом и обновляет отчёт черновика в Redis.
func (w *Worker) processDraftJob(ctx context.Context, job domain.AIJob, log *zap.Logger) {
	if job.DraftCheckID == nil {
		log.Error("draft AI job missing draft_check_id")
		return
	}

	checkID := *job.DraftCheckID
	jobLog := log.With(zap.String("kind", string(job.Kind)), zap.String("draft_check_id", checkID.String()))

	text, err := w.redis.GetDraftText(ctx, checkID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, redis.Nil) {
			jobLog.Debug("draft text not found or expired, skipping AI job")
			return
		}
		jobLog.Warn("failed to load draft text from Redis", zap.Error(err))
		return
	}

	report := w.analyzeToReport(ctx, checkID.String(), text, jobLog)

	// Временный ключ с текстом удаляем сразу после ответа ML, даже при отмене ctx.
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.cfg.CleanupTimeout)
	defer cancel()
	if delErr := w.redis.DeleteDraftText(cleanupCtx, checkID); delErr != nil {
		jobLog.Warn("failed to delete temporary draft text", zap.Error(delErr))
	}

	if ctx.Err() != nil {
		return
	}

	if err := w.redis.UpdateDraftCheckAI(ctx, checkID, report); err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, redis.Nil) {
			jobLog.Debug("draft check expired before AI result could be saved")
			return
		}
		jobLog.Warn("failed to update draft check AI result", zap.Error(err))
		return
	}

	jobLog.Info("saved draft check AI result", zap.String("ml_status", string(report.Status)))
}

// truncateUTF8 обрезает текст до maxBytes по границам UTF-8 рун,
// не разрывая многобайтовые символы перед отправкой в ML-сервис.
func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
