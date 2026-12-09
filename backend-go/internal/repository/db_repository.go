package repository

import (
	"backend-go/internal/domain"
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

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

func (r *DbRepository) GetUserByLogin(ctx context.Context, login string) (domain.User, error) {
	return domain.User{}, nil
}

func (r *DbRepository) GetUserByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return domain.User{}, nil
}

func (r *DbRepository) CreateRefreshToken(ctx context.Context, token domain.RefreshToken) error {
	return nil
}

func (r *DbRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (domain.RefreshToken, error) {
	return domain.RefreshToken{}, nil
}

func (r *DbRepository) RotateRefreshToken(ctx context.Context, oldTokenHash string, newToken domain.RefreshToken) error {
	return nil
}

func (r *DbRepository) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	return nil
}

func (r *DbRepository) UpsertGostProfile(ctx context.Context, profile domain.GostProfile) error {
	return nil
}

func (r *DbRepository) GetCurrentTopic(ctx context.Context) (domain.Topic, error) {
	return domain.Topic{}, nil
}

func (r *DbRepository) UpsertSubmissionWithReport(ctx context.Context, sub domain.Submission, report domain.CheckReport) (domain.UpsertSubmissionResult, error) {
	return domain.UpsertSubmissionResult{}, nil
}

func (r *DbRepository) GetSubmissionByStudentAndTopic(ctx context.Context, studentID, topicID uuid.UUID) (domain.SubmissionDetail, error) {
	return domain.SubmissionDetail{}, nil
}

func (r *DbRepository) GetSubmissionByID(ctx context.Context, submissionID uuid.UUID) (domain.SubmissionDetail, error) {
	return domain.SubmissionDetail{}, nil
}

func (r *DbRepository) ListStudentSubmissions(ctx context.Context, topicID uuid.UUID, filter domain.SubmissionFilter) ([]domain.StudentSubmissionItem, error) {
	return nil, nil
}

func (r *DbRepository) AddTeacherComment(ctx context.Context, comment domain.TeacherComment) (domain.TeacherComment, error) {
	return domain.TeacherComment{}, nil
}

func (r *DbRepository) GetSubmissionForAI(ctx context.Context, submissionID uuid.UUID) (domain.Submission, error) {
	return domain.Submission{}, nil
}

func (r *DbRepository) SaveSubmissionAIResult(ctx context.Context, submissionID uuid.UUID, expectedUploadedAt time.Time, report domain.AiReport) (bool, error) {
	return false, nil
}

func (r *DbRepository) GetAdminDashboardStats(ctx context.Context, topicID uuid.UUID) (domain.AdminDashboardStats, error) {
	return domain.AdminDashboardStats{}, nil
}
