package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

// processSubmissionJob выполняет полный цикл ИИ-проверки официальной сдачи студента:
// сверяет версию файла по uploaded_at, читает .docx из хранилища, извлекает текст,
// отправляет его в ML-сервис и сохраняет итоговый отчёт в PostgreSQL.
func (w *Worker) processSubmissionJob(ctx context.Context, job domain.AIJob, log *zap.Logger) {
	if job.SubmissionID == nil {
		log.Error("submission AI job missing submission_id")
		return
	}

	subID := *job.SubmissionID
	jobLog := log.With(zap.String("kind", string(job.Kind)), zap.String("submission_id", subID.String()))

	sub, err := w.db.GetSubmissionForAI(ctx, subID)
	if err != nil {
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
		jobLog.Warn("failed to read submission file for AI", zap.String("storage_ref", sub.StorageRef), zap.Error(err))
		msg := "сервис анализа ИИ временно недоступен"
		status := domain.MlStatusUnavailable
		if errors.Is(err, domain.ErrNotFound) {
			msg = "файл работы не найден в хранилище"
			status = domain.MlStatusFailed
		}
		w.saveSubmissionReport(ctx, sub, domain.AiReport{
			Status:        status,
			FlaggedChunks: []domain.FlaggedChunk{},
			Message:       &msg,
		}, jobLog)
		return
	}

	text, err := w.cfg.ExtractText(data)
	if err != nil {
		jobLog.Warn("failed to extract text from submission docx", zap.Error(err))
		msg := "не удалось извлечь текст из файла .docx"
		w.saveSubmissionReport(ctx, sub, domain.AiReport{
			Status:        domain.MlStatusFailed,
			FlaggedChunks: []domain.FlaggedChunk{},
			Message:       &msg,
		}, jobLog)
		return
	}

	report := w.analyzeToReport(ctx, sub.ID.String(), text, jobLog)
	if ctx.Err() != nil {
		return
	}

	w.saveSubmissionReport(ctx, sub, report, jobLog)
}

// saveSubmissionReport фиксирует результат ИИ-проверки в PostgreSQL только если
// версия сдачи (uploaded_at) не изменилась за время анализа, защищая от гонок с перезаливкой.
func (w *Worker) saveSubmissionReport(ctx context.Context, sub domain.Submission, report domain.AiReport, log *zap.Logger) {
	updated, err := w.db.SaveSubmissionAIResult(ctx, sub.ID, sub.UploadedAt, report)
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

// sameUploadTimestamp сравнивает метки времени с точностью до миллисекунд,
// соответствующей типу timestamptz(3) в схеме PostgreSQL.
func sameUploadTimestamp(a, b time.Time) bool {
	return a.UTC().Truncate(time.Millisecond).Equal(b.UTC().Truncate(time.Millisecond))
}
