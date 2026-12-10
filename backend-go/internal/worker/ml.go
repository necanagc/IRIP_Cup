package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"go.uber.org/zap"
)

const (
	defaultFailedMessage      = "ошибка анализа текста ИИ-моделью"
	defaultInsufficientMsg    = "недостаточно текста для анализа ИИ"
	defaultUnavailableMessage = "сервис анализа ИИ временно недоступен"
)

// analyzeToReport отправляет текст в ML-сервис с ограниченным числом повторов
// при транзиентных сбоях (ошибки gRPC или MODEL_UNAVAILABLE) и возвращает готовый AiReport.
func (w *Worker) analyzeToReport(ctx context.Context, requestID, text string, log *zap.Logger) domain.AiReport {
	var (
		res domain.MLAnalyzeResult
		err error
	)

	req := domain.MLAnalyzeRequest{
		RequestID: requestID,
		Text:      truncateUTF8(text, w.cfg.MaxTextBytes),
		Language:  "ru",
	}

	for attempt := 1; attempt <= w.cfg.MLMaxAttempts; attempt++ {
		if ctx.Err() != nil {
			return newUnavailableReport(defaultUnavailableMessage)
		}

		res, err = w.ml.Analyze(ctx, req)
		if !shouldRetryML(res, err) || attempt == w.cfg.MLMaxAttempts {
			break
		}

		delay := w.cfg.MLRetryBackoff * time.Duration(attempt)
		log.Warn(
			"transient ML error, retrying",
			zap.Int("attempt", attempt),
			zap.Int("max_attempts", w.cfg.MLMaxAttempts),
			zap.Duration("retry_in", delay),
			zap.Error(err),
			zap.String("ml_status", string(res.Status)),
		)
		if !sleepWithContext(ctx, delay) {
			return newUnavailableReport(defaultUnavailableMessage)
		}
	}

	report := mapAnalyzeResultToReport(res, err)
	if err != nil {
		log.Warn("ML analyze failed after retries", zap.Error(err))
	} else if report.Status != domain.MlStatusDone {
		log.Info(
			"ML analyze finished with non-done status",
			zap.String("ml_status", string(report.Status)),
			zap.String("raw_status", string(res.Status)),
		)
	}
	return report
}

// shouldRetryML определяет, имеет ли смысл повторять запрос к ML-сервису
// (повторяем только сетевые/транспортные ошибки и MODEL_UNAVAILABLE).
func shouldRetryML(res domain.MLAnalyzeResult, err error) bool {
	if err != nil {
		return !errors.Is(err, context.Canceled)
	}
	return res.Status == domain.MLAnalyzeStatusModelUnavailable
}

// mapAnalyzeResultToReport преобразует технический ответ gRPC ML-сервиса (или ошибку вызова)
// в доменную модель AiReport с соблюдением инвариантов PostgreSQL (check_reports_ml_state_check)
// и OpenAPI-контракта.
func mapAnalyzeResultToReport(res domain.MLAnalyzeResult, err error) domain.AiReport {
	if err != nil {
		return newUnavailableReport(defaultUnavailableMessage)
	}

	switch res.Status {
	case domain.MLAnalyzeStatusOK:
		if strings.TrimSpace(res.ModelVersion) == "" || res.Band == nil || res.Confidence == nil {
			return newFailedReport(res.ModelVersion, "некорректный ответ ML-сервиса")
		}
		score := roundScore4(clamp01(res.AiProbability))
		chunks := res.Evidence
		if chunks == nil {
			chunks = []domain.FlaggedChunk{}
		}
		modelVer := res.ModelVersion
		report := domain.AiReport{
			Status:             domain.MlStatusDone,
			AiProbabilityScore: &score,
			Band:               res.Band,
			Confidence:         res.Confidence,
			ModelVersion:       &modelVer,
			FlaggedChunks:      chunks,
		}
		if msg := strings.TrimSpace(res.Message); msg != "" {
			report.Message = &msg
		}
		return report

	case domain.MLAnalyzeStatusModelUnavailable:
		msg := strings.TrimSpace(res.Message)
		if msg == "" {
			msg = defaultUnavailableMessage
		}
		return newUnavailableReport(msg)

	case domain.MLAnalyzeStatusInsufficientText:
		msg := strings.TrimSpace(res.Message)
		if msg == "" {
			msg = defaultInsufficientMsg
		}
		return newFailedReport(res.ModelVersion, msg)

	case domain.MLAnalyzeStatusInvalidArgument, domain.MLAnalyzeStatusInternal:
		msg := strings.TrimSpace(res.Message)
		if msg == "" {
			msg = defaultFailedMessage
		}
		return newFailedReport(res.ModelVersion, msg)

	default:
		msg := strings.TrimSpace(res.Message)
		if msg == "" {
			msg = defaultFailedMessage
		}
		return newFailedReport(res.ModelVersion, msg)
	}
}

// newFailedReport формирует отчёт со статусом failed (без score/band/confidence и с пустым массивом фрагментов).
func newFailedReport(modelVersion, message string) domain.AiReport {
	msg := strings.TrimSpace(message)
	if msg == "" {
		msg = defaultFailedMessage
	}
	report := domain.AiReport{
		Status:        domain.MlStatusFailed,
		FlaggedChunks: []domain.FlaggedChunk{},
		Message:       &msg,
	}
	if ver := strings.TrimSpace(modelVersion); ver != "" {
		report.ModelVersion = &ver
	}
	return report
}

// newUnavailableReport формирует отчёт со статусом unavailable при недоступности ML-сервиса.
func newUnavailableReport(message string) domain.AiReport {
	msg := strings.TrimSpace(message)
	if msg == "" {
		msg = defaultUnavailableMessage
	}
	return domain.AiReport{
		Status:        domain.MlStatusUnavailable,
		FlaggedChunks: []domain.FlaggedChunk{},
		Message:       &msg,
	}
}

// roundScore4 округляет вероятность ИИ до 4 знаков после запятой (требование OpenAPI).
func roundScore4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// clamp01 ограничивает значение вероятности диапазоном [0, 1] и защищает от NaN.
func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
