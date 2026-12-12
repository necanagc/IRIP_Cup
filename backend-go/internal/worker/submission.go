package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

func (w *Worker) processSubmissionJob(ctx context.Context, job domain.AIJob, log *zap.Logger) {
	if job.SubmissionID == nil {
		log.Error("submission AI job missing submission_id")
		return
	}

	subID := *job.SubmissionID
	jobLog := log.With(zap.String("kind", string(job.Kind)), zap.String("submission_id", subID.String()))

	sub, err := w.db.GetSubmissionForAI(ctx, subID)
	if err != nil {
		if ctx.Err() != nil {
			w.requeueJob(ctx, job, jobLog)
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			jobLog.Debug("submission not found, skipping AI job")
			return
		}
		jobLog.Error("failed to load submission for AI", zap.Error(err))
		return
	}

	if job.UploadedAt != nil && !sameUploadTimestamp(sub.UploadedAt, *job.UploadedAt) {
		jobLog.Debug(
			"skipping stale submission AI job",
			zap.Time("job_uploaded_at", *job.UploadedAt),
			zap.Time("current_uploaded_at", sub.UploadedAt),
		)
		return
	}

	data, err := w.files.Read(ctx, sub.StorageRef)
	if err != nil {
		if ctx.Err() != nil {
			w.requeueJob(ctx, job, jobLog)
			return
		}
		jobLog.Warn("failed to read submission file for AI", zap.String("storage_ref", sub.StorageRef), zap.Error(err))
		report := newUnavailableReport("")
		if errors.Is(err, domain.ErrNotFound) {
			report = newFailedReport("", "файл работы не найден в хранилище")
		}
		w.saveSubmissionReport(ctx, sub, report, jobLog)
		return
	}

	var text string
	if w.cfg.DomainTextExtractor != nil {
		text, err = w.cfg.DomainTextExtractor.ExtractText(ctx, data)
	} else {
		text, err = w.cfg.ExtractText(data)
	}
	if err != nil {
		if ctx.Err() != nil {
			w.requeueJob(ctx, job, jobLog)
			return
		}
		jobLog.Warn("failed to extract text from submission docx", zap.Error(err))
		w.saveSubmissionReport(ctx, sub, newFailedReport("", "не удалось извлечь текст из файла .docx"), jobLog)
		return
	}

	report := w.analyzeToReport(ctx, sub.ID.String(), text, w.cfg.MLMaxAttempts, jobLog)
	if ctx.Err() != nil {
		w.requeueJob(ctx, job, jobLog)
		return
	}

	w.saveSubmissionReport(ctx, sub, report, jobLog)
}

// WithoutCancel: сохраняем уже посчитанный результат ML даже при shutdown.
func (w *Worker) saveSubmissionReport(ctx context.Context, sub domain.Submission, report domain.AiReport, log *zap.Logger) {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.cfg.CleanupTimeout)
	defer cancel()

	updated, err := w.db.SaveSubmissionAIResult(saveCtx, sub.ID, sub.UploadedAt, report)
	if err != nil {
		log.Error("failed to save submission AI result", zap.Error(err))
		return
	}
	if !updated {
		log.Debug("submission was updated before AI result could be saved, skipping")
		return
	}
	log.Info("saved submission AI result", zap.String("ml_status", string(report.Status)))
}

// В PostgreSQL uploaded_at хранится как timestamptz(3).
func sameUploadTimestamp(a, b time.Time) bool {
	return a.UTC().Truncate(time.Millisecond).Equal(b.UTC().Truncate(time.Millisecond))
}
