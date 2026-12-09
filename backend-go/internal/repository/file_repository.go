package repository

import (
	"backend-go/internal/domain"
	"context"
	"io"

	"go.uber.org/zap"
)

type FileRepository struct {
	baseDir string
	logger  *zap.Logger
}

var _ domain.FileRepository = (*FileRepository)(nil)

func NewFileRepository(baseDir string, logger *zap.Logger) *FileRepository {
	return &FileRepository{
		baseDir: baseDir,
		logger:  logger,
	}
}

func (r *FileRepository) Save(ctx context.Context, storageRef string, data []byte) error {
	return nil
}

func (r *FileRepository) Read(ctx context.Context, storageRef string) ([]byte, error) {
	return nil, nil
}

func (r *FileRepository) Open(ctx context.Context, storageRef string) (io.ReadCloser, int64, error) {
	return nil, 0, nil
}

func (r *FileRepository) Delete(ctx context.Context, storageRef string) error {
	return nil
}
