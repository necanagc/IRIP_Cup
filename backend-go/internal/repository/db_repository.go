package repository

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// DbRepository — доступ к PostgreSQL. Методы разнесены по файлам db_*.go по сущностям.
// Здесь только SQL и маппинг ошибок; бизнес-правила — в internal/service.
type DbRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

var _ domain.DBRepository = (*DbRepository)(nil)

func NewDbRepository(db *pgxpool.Pool, logger *zap.Logger) *DbRepository {
	return &DbRepository{
		db:     db,
		logger: logger,
	}
}

func (r *DbRepository) Ping(ctx context.Context) error {
	return r.db.Ping(ctx)
}

// querier — общий интерфейс пула и транзакции.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// inTx выполняет fn в транзакции: коммит при nil, иначе откат.
func (r *DbRepository) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op после Commit

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// notFound переводит pgx.ErrNoRows в domain.ErrNotFound.
func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}
