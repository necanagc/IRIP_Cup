package grpc

import (
	"backend-go/internal/domain"
	mlpb "backend-go/internal/gen/proto/ml"
	"context"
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
	return domain.MLAnalyzeResult{}, nil
}

func (c *MLClient) Health(ctx context.Context) (domain.MLHealth, error) {
	return domain.MLHealth{}, nil
}
