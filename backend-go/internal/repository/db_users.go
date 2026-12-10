package repository

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const userColumns = `id, login, password_hash, role, display_name, group_name, created_at`

func scanUser(row pgx.Row) (domain.User, error) {
	var u domain.User
	err := row.Scan(&u.ID, &u.Login, &u.PasswordHash, &u.Role, &u.DisplayName, &u.GroupName, &u.CreatedAt)
	return u, notFound(err)
}

// GetUserByLogin ищет пользователя по логину без учёта регистра.
func (r *DbRepository) GetUserByLogin(ctx context.Context, login string) (domain.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE lower(login) = lower($1)`, login))
	if err != nil {
		return domain.User{}, fmt.Errorf("get user by login: %w", err)
	}
	return u, nil
}

func (r *DbRepository) GetUserByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
	if err != nil {
		return domain.User{}, fmt.Errorf("get user by id: %w", err)
	}
	return u, nil
}

func (r *DbRepository) CreateRefreshToken(ctx context.Context, token domain.RefreshToken) error {
	if err := insertRefreshToken(ctx, r.db, token); err != nil {
		return fmt.Errorf("create refresh token: %w", err)
	}
	return nil
}

func (r *DbRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (domain.RefreshToken, error) {
	var t domain.RefreshToken
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, token_hash, expires_at, revoked_at, created_at
		FROM refresh_tokens WHERE token_hash = $1`, tokenHash,
	).Scan(&t.ID, &t.UserID, &t.TokenHash, &t.ExpiresAt, &t.RevokedAt, &t.CreatedAt)
	if err != nil {
		return domain.RefreshToken{}, fmt.Errorf("get refresh token: %w", notFound(err))
	}
	return t, nil
}

// RotateRefreshToken атомарно отзывает действующий токен и сохраняет новый для того же
// пользователя. Если старый токен неизвестен, истёк или уже отозван (в т. ч. параллельным
// запросом) — domain.ErrRefreshTokenInvalid.
func (r *DbRepository) RotateRefreshToken(ctx context.Context, oldTokenHash string, newToken domain.RefreshToken) error {
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var userID uuid.UUID
		err := tx.QueryRow(ctx, `
			UPDATE refresh_tokens SET revoked_at = now()
			WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()
			RETURNING user_id`, oldTokenHash,
		).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrRefreshTokenInvalid
		}
		if err != nil {
			return err
		}
		if userID != newToken.UserID {
			return domain.ErrRefreshTokenInvalid
		}
		return insertRefreshToken(ctx, tx, newToken)
	})
	if err != nil {
		return fmt.Errorf("rotate refresh token: %w", err)
	}
	return nil
}

// RevokeRefreshToken отзывает сессию. Идемпотентен: неизвестный или уже отозванный токен — не ошибка.
func (r *DbRepository) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

func insertRefreshToken(ctx context.Context, q querier, t domain.RefreshToken) error {
	_, err := q.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		t.UserID, t.TokenHash, t.ExpiresAt)
	return err
}
