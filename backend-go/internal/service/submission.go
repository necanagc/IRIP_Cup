package service

import (
	"backend-go/internal/domain"
	"context"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type SubmissionService struct {
	db       domain.DBRepository
	files    domain.FileRepository
	redis    domain.RedisRepository
	draftTTL time.Duration
	logger   *zap.Logger
}

var _ domain.SubmissionService = (*SubmissionService)(nil)

func NewSubmissionService(
	db domain.DBRepository,
	files domain.FileRepository,
	redis domain.RedisRepository,
	draftTTL time.Duration,
	logger *zap.Logger,
) *SubmissionService {
	return &SubmissionService{
		db:       db,
		files:    files,
		redis:    redis,
		draftTTL: draftTTL,
		logger:   logger,
	}
}

func (s *SubmissionService) CreateDraftCheck(ctx context.Context, actor domain.Actor, input domain.DraftCheckInput) (domain.DraftCheck, error) {
	return domain.DraftCheck{}, nil
}

func (s *SubmissionService) GetDraftCheck(ctx context.Context, actor domain.Actor, checkID uuid.UUID) (domain.DraftCheck, error) {
	return domain.DraftCheck{}, nil
}

func (s *SubmissionService) UpsertSubmission(ctx context.Context, actor domain.Actor, input domain.UpsertSubmissionInput) (domain.SubmissionDetail, error) {
	return domain.SubmissionDetail{}, nil
}

func (s *SubmissionService) GetMySubmission(ctx context.Context, actor domain.Actor) (domain.SubmissionDetail, error) {
	return domain.SubmissionDetail{}, nil
}

func (s *SubmissionService) GetSubmissionByID(ctx context.Context, actor domain.Actor, submissionID uuid.UUID) (domain.SubmissionDetail, error) {
	return domain.SubmissionDetail{}, nil
}

func (s *SubmissionService) DownloadSubmissionFile(ctx context.Context, actor domain.Actor, submissionID uuid.UUID) (domain.SubmissionFile, error) {
	return domain.SubmissionFile{}, nil
}

func (s *SubmissionService) ListStudentSubmissions(ctx context.Context, filter domain.SubmissionFilter) (domain.StudentSubmissionList, error) {
	return domain.StudentSubmissionList{}, nil
}

func (s *SubmissionService) AddSubmissionComment(ctx context.Context, actor domain.Actor, input domain.AddCommentInput) (domain.TeacherComment, error) {
	return domain.TeacherComment{}, nil
}
