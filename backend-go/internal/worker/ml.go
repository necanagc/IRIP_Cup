package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	defaultFailedMessage      = "ошибка анализа текста ИИ-моделью"
	defaultInsufficientMsg    = "недостаточно текста для анализа ИИ"
	defaultUnavailableMessage = "сервис анализа ИИ временно недоступен"
)

// analyzeToReport отправляет текст в ML-сервис с ограниченным числом повторов
// при транзиентных сбоях (транспортные ошибки gRPC или MODEL_UNAVAILABLE) и возвращает готовый AiReport.
func (w *Worker) analyzeToReport(ctx context.Context, requestID, text string, maxAttempts int, log *zap.Logger) domain.AiReport {
	if maxAttempts <= 0 {
		maxAttempts = 1
	}

	req := domain.MLAnalyzeRequest{
		RequestID: requestID,
		Text:      truncateUTF8(text, w.cfg.MaxTextBytes),
		Language:  "ru",
	}

	var (
		res domain.MLAnalyzeResult
		err error
	)

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return newUnavailableReport("")
		}

		res, err = w.ml.Analyze(ctx, req)
		if !shouldRetryML(res, err) || attempt == maxAttempts {
			break
		}

		delay := w.cfg.MLRetryBackoff * time.Duration(attempt)
		log.Warn(
			"transient ML error, retrying",
			zap.Int("attempt", attempt),
			zap.Int("max_attempts", maxAttempts),
			zap.Duration("retry_in", delay),
			zap.Error(err),
			zap.String("ml_status", string(res.Status)),
		)
		if !sleepWithContext(ctx, delay) {
			return newUnavailableReport("")
		}
	}

	report := mapAnalyzeResultToReport(res, err)
	if err != nil {
		log.Warn("ML analyze failed", zap.Error(err))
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
// (повторяем только транзиентные ошибки и MODEL_UNAVAILABLE; отмену, DeadlineExceeded и InvalidArgument не повторяем).
func shouldRetryML(res domain.MLAnalyzeResult, err error) bool {
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return false
		}
		var grpcErr interface{ GRPCStatus() *status.Status }
		if errors.As(err, &grpcErr) {
			switch grpcErr.GRPCStatus().Code() {
			case codes.Canceled, codes.DeadlineExceeded, codes.InvalidArgument:
				return false
			}
		}
		return true
	}
	return res.Status == domain.MLAnalyzeStatusModelUnavailable
}

// mapAnalyzeResultToReport преобразует технический ответ gRPC ML-сервиса (или ошибку вызова)
// в доменную модель AiReport с соблюдением инвариантов PostgreSQL (check_reports_ml_state_check)
// и OpenAPI-контракта.
func mapAnalyzeResultToReport(res domain.MLAnalyzeResult, err error) domain.AiReport {
	if err != nil {
		return newUnavailableReport("")
	}

	switch res.Status {
	case domain.MLAnalyzeStatusOK:
		modelVer := strings.TrimSpace(res.ModelVersion)
		if modelVer == "" || !validBand(res.Band) || !validConfidence(res.Confidence) {
			return newFailedReport(res.ModelVersion, "некорректный ответ ML-сервиса")
		}
		score := roundScore4(clamp01(res.AiProbability))
		report := domain.AiReport{
			Status:             domain.MlStatusDone,
			AiProbabilityScore: &score,
			Band:               res.Band,
			Confidence:         res.Confidence,
			ModelVersion:       &modelVer,
			FlaggedChunks:      sanitizeChunks(res.Evidence),
		}
		if msg := strings.TrimSpace(res.Message); msg != "" {
			report.Message = &msg
		}
		return report

	case domain.MLAnalyzeStatusModelUnavailable:
		return newUnavailableReport(res.Message)

	case domain.MLAnalyzeStatusInsufficientText:
		msg := strings.TrimSpace(res.Message)
		if msg == "" {
			msg = defaultInsufficientMsg
		}
		return newFailedReport(res.ModelVersion, msg)

	default:
		return newFailedReport(res.ModelVersion, res.Message)
	}
}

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

func sanitizeChunks(src []domain.FlaggedChunk) []domain.FlaggedChunk {
	out := make([]domain.FlaggedChunk, 0, len(src))
	for _, ch := range src {
		start := max(ch.StartChar, 0)
		end := max(ch.EndChar, start)
		out = append(out, domain.FlaggedChunk{
			StartChar:     start,
			EndChar:       end,
			Quote:         ch.Quote,
			AiProbability: roundScore4(clamp01(ch.AiProbability)),
		})
	}
	return out
}

func validBand(b *domain.AiBand) bool {
	if b == nil {
		return false
	}
	switch *b {
	case domain.AiBandLow, domain.AiBandReview, domain.AiBandHigh:
		return true
	default:
		return false
	}
}

func validConfidence(c *domain.AiConfidence) bool {
	if c == nil {
		return false
	}
	switch *c {
	case domain.AiConfidenceLow, domain.AiConfidenceNormal:
		return true
	default:
		return false
	}
}

// roundScore4 округляет вероятность ИИ до 4 знаков после запятой (требование OpenAPI).
func roundScore4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// clamp01 ограничивает значение вероятности диапазоном [0, 1] и защищает от NaN/Inf.
func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
