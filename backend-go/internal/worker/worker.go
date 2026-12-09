package worker

import (
	"backend-go/internal/domain"
	"context"

	"go.uber.org/zap"
)

type Worker struct {
	db          domain.DBRepository
	files       domain.FileRepository
	redis       domain.RedisRepository
	ml          domain.MLClient
	concurrency int
	logger      *zap.Logger
}

func NewWorker(
	db domain.DBRepository,
	files domain.FileRepository,
	redis domain.RedisRepository,
	ml domain.MLClient,
	concurrency int,
	logger *zap.Logger,
) *Worker {
	return &Worker{
		db:          db,
		files:       files,
		redis:       redis,
		ml:          ml,
		concurrency: concurrency,
		logger:      logger,
	}
}

func (w *Worker) Run(ctx context.Context) error {
	return nil
}
