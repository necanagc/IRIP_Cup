package repository

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"go.uber.org/zap"
)

// storageRefPattern — формат ключа файла ({uuid}.docx), совпадает с CHECK в таблице submissions.
// Ключ генерирует сервер, но проверка исключает выход за пределы каталога хранилища.
var storageRefPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.docx$`)

// FileRepository хранит файлы сдач в локальном каталоге (STORAGE_LOCAL_DIR).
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

// Save пишет файл атомарно: во временный файл, затем rename.
func (r *FileRepository) Save(_ context.Context, storageRef string, data []byte) error {
	path, err := r.path(storageRef)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(r.baseDir, ".upload-*")
	if err != nil {
		return fmt.Errorf("save file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op после успешного rename

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("save file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("save file: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("save file: %w", err)
	}
	return nil
}

func (r *FileRepository) Read(_ context.Context, storageRef string) ([]byte, error) {
	path, err := r.path(storageRef)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", fileNotFound(err))
	}
	return data, nil
}

// Open открывает файл для потоковой отдачи; вызывающий обязан закрыть ReadCloser.
func (r *FileRepository) Open(_ context.Context, storageRef string) (io.ReadCloser, int64, error) {
	path, err := r.path(storageRef)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("open file: %w", fileNotFound(err))
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, fmt.Errorf("stat file: %w", err)
	}
	return f, info.Size(), nil
}

// Delete удаляет файл. Отсутствующий файл — не ошибка.
func (r *FileRepository) Delete(_ context.Context, storageRef string) error {
	path, err := r.path(storageRef)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete file: %w", err)
	}
	return nil
}

func (r *FileRepository) path(storageRef string) (string, error) {
	if !storageRefPattern.MatchString(storageRef) {
		return "", fmt.Errorf("invalid storage ref %q", storageRef)
	}
	return filepath.Join(r.baseDir, storageRef), nil
}

func fileNotFound(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return domain.ErrNotFound
	}
	return err
}
