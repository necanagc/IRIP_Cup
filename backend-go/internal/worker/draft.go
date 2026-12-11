package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"unicode/utf8"

	"go.uber.org/zap"
)

func (w *Worker) processDraftJob(ctx context.Context, job domain.AIJob, log *zap.Logger) {
	if job.DraftCheckID == nil {
		log.Error("draft AI job missing draft_check_id")
		return
	}

	checkID := *job.DraftCheckID
	jobLog := log.With(zap.String("kind", string(job.Kind)), zap.String("draft_check_id", checkID.String()))

	text, err := w.redis.GetDraftText(ctx, checkID)
	if err != nil {
		if ctx.Err() != nil {
			w.requeueJob(ctx, job, jobLog)
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			jobLog.Debug("draft text not found or expired, skipping AI job")
			return
		}
		jobLog.Warn("failed to load draft text from Redis", zap.Error(err))
		return
	}

	// для черновика 1 попытка без ретраев (по спеке)
	report := w.analyzeToReport(ctx, checkID.String(), text, 1, jobLog)
	if ctx.Err() != nil {
		w.requeueJob(ctx, job, jobLog)
		return
	}

	// WithoutCancel: удаляем временный текст и сохраняем результат даже при shutdown.
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.cfg.CleanupTimeout)
	defer cancel()

	if delErr := w.redis.DeleteDraftText(cleanupCtx, checkID); delErr != nil {
		jobLog.Warn("failed to delete temporary draft text", zap.Error(delErr))
	}

	if err := w.redis.UpdateDraftCheckAI(cleanupCtx, checkID, report); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			jobLog.Debug("draft check expired before AI result could be saved")
			return
		}
		jobLog.Warn("failed to update draft check AI result", zap.Error(err))
		return
	}

	jobLog.Info("saved draft check AI result", zap.String("ml_status", string(report.Status)))
}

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
