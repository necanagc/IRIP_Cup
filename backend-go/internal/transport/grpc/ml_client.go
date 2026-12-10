package grpc

import (
	"backend-go/internal/domain"
	mlpb "backend-go/internal/gen/proto/ml"
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
)

type MLClient struct {
	client  mlpb.MLServiceClient
	timeout time.Duration
	logger  *zap.Logger
}

var _ domain.MLClient = (*MLClient)(nil)

func NewMLClient(client mlpb.MLServiceClient, timeout time.Duration, logger *zap.Logger) *MLClient {
	return &MLClient{
		client:  client,
		timeout: timeout,
		logger:  logger,
	}
}

func (c *MLClient) Analyze(ctx context.Context, req domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	response, err := c.client.Analyze(callCtx, &mlpb.AnalyzeRequest{
		RequestId:    req.RequestID,
		Text:         req.Text,
		Language:     req.Language,
		ModelVersion: req.ModelVersion,
	})
	if err != nil {
		c.logger.Warn("ML analyze RPC failed", zap.String("request_id", req.RequestID), zap.Error(err))
		return domain.MLAnalyzeResult{}, fmt.Errorf("ML analyze RPC: %w", err)
	}

	result := domain.MLAnalyzeResult{
		Status:            mapMLStatus(response.GetStatus()),
		ModelVersion:      response.GetModelVersion(),
		AiProbability:     response.GetAiProbability(),
		AnalyzedChars:     response.GetAnalyzedChars(),
		AnalyzedFragments: response.GetAnalyzedFragments(),
		InferenceMs:       response.GetInferenceMs(),
		Message:           response.GetMessage(),
		Evidence:          make([]domain.FlaggedChunk, 0, len(response.GetEvidence())),
	}
	if band := mapMLBand(response.GetBand()); band != nil {
		result.Band = band
	}
	if confidence := mapMLConfidence(response.GetConfidence()); confidence != nil {
		result.Confidence = confidence
	}
	for _, span := range response.GetEvidence() {
		result.Evidence = append(result.Evidence, domain.FlaggedChunk{
			StartChar:     int(span.GetStartChar()),
			EndChar:       int(span.GetEndChar()),
			Quote:         span.GetQuote(),
			AiProbability: span.GetAiProbability(),
		})
	}
	return result, nil
}

func (c *MLClient) Health(ctx context.Context) (domain.MLHealth, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	response, err := c.client.Health(callCtx, &mlpb.HealthRequest{})
	if err != nil {
		c.logger.Warn("ML health RPC failed", zap.Error(err))
		return domain.MLHealth{}, fmt.Errorf("ML health RPC: %w", err)
	}
	return domain.MLHealth{
		Ready:        response.GetReady(),
		ModelVersion: response.GetModelVersion(),
	}, nil
}

func mapMLStatus(status mlpb.AnalyzeResponse_Status) domain.MLAnalyzeStatus {
	switch status {
	case mlpb.AnalyzeResponse_OK:
		return domain.MLAnalyzeStatusOK
	case mlpb.AnalyzeResponse_INSUFFICIENT_TEXT:
		return domain.MLAnalyzeStatusInsufficientText
	case mlpb.AnalyzeResponse_INVALID_ARGUMENT:
		return domain.MLAnalyzeStatusInvalidArgument
	case mlpb.AnalyzeResponse_MODEL_UNAVAILABLE:
		return domain.MLAnalyzeStatusModelUnavailable
	case mlpb.AnalyzeResponse_INTERNAL:
		return domain.MLAnalyzeStatusInternal
	default:
		return domain.MLAnalyzeStatusInternal
	}
}

func mapMLBand(band mlpb.AnalyzeResponse_Band) *domain.AiBand {
	var value domain.AiBand
	switch band {
	case mlpb.AnalyzeResponse_BAND_LOW:
		value = domain.AiBandLow
	case mlpb.AnalyzeResponse_BAND_REVIEW:
		value = domain.AiBandReview
	case mlpb.AnalyzeResponse_BAND_HIGH:
		value = domain.AiBandHigh
	default:
		return nil
	}
	return &value
}

func mapMLConfidence(confidence mlpb.AnalyzeResponse_Confidence) *domain.AiConfidence {
	var value domain.AiConfidence
	switch confidence {
	case mlpb.AnalyzeResponse_CONFIDENCE_LOW:
		value = domain.AiConfidenceLow
	case mlpb.AnalyzeResponse_CONFIDENCE_NORMAL:
		value = domain.AiConfidenceNormal
	default:
		return nil
	}
	return &value
}
