package service

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

const maxCommentLen = 5000

// SubmissionDeps — зависимости сервиса сдач.
// Gost и Text могут быть nil, пока модули docx/gost не подключены:
// тогда загрузка работ и черновые проверки отвечают domain.ErrServiceUnavailable.
type SubmissionDeps struct {
	DB       domain.DBRepository
	Files    domain.FileRepository
	Redis    domain.RedisRepository
	Gost     domain.GostChecker
	Text     domain.TextExtractor
	Limits   domain.UploadLimits
	DraftTTL time.Duration
	Logger   *zap.Logger
}

type SubmissionService struct {
	db       domain.DBRepository
	files    domain.FileRepository
	redis    domain.RedisRepository
	gost     domain.GostChecker
	text     domain.TextExtractor
	limits   domain.UploadLimits
	draftTTL time.Duration
	logger   *zap.Logger
	now      func() time.Time
}

var _ domain.SubmissionService = (*SubmissionService)(nil)

func NewSubmissionService(deps SubmissionDeps) *SubmissionService {
	return &SubmissionService{
		db:       deps.DB,
		files:    deps.Files,
		redis:    deps.Redis,
		gost:     deps.Gost,
		text:     deps.Text,
		limits:   deps.Limits,
		draftTTL: deps.DraftTTL,
		logger:   deps.Logger,
		now:      time.Now,
	}
}

// UpsertSubmission принимает или перезаписывает работу студента до дедлайна:
// синхронная ГОСТ-проверка, сохранение файла и отчёта, постановка ИИ-задачи в очередь.
func (s *SubmissionService) UpsertSubmission(ctx context.Context, actor domain.Actor, input domain.UpsertSubmissionInput) (domain.SubmissionDetail, error) {
	topic, err := s.db.GetCurrentTopic(ctx)
	if err != nil {
		return domain.SubmissionDetail{}, err
	}
	if topic.IsDeadlinePassed(s.now()) {
		return domain.SubmissionDetail{}, domain.ErrDeadlinePassed
	}
	fileName, err := validateUpload(input.FileName, input.Data, s.limits)
	if err != nil {
		return domain.SubmissionDetail{}, err
	}
	gostReport, err := s.checkGost(ctx, topic.GostProfile, input.Data)
	if err != nil {
		return domain.SubmissionDetail{}, err
	}

	storageRef := uuid.NewString() + ".docx"
	if err := s.files.Save(ctx, storageRef, input.Data); err != nil {
		return domain.SubmissionDetail{}, err
	}
	res, err := s.db.UpsertSubmissionWithReport(ctx,
		domain.Submission{
			StudentID:  actor.UserID,
			TopicID:    topic.ID,
			FileName:   fileName,
			FileFormat: domain.FileFormatDocx,
			StorageRef: storageRef,
		},
		domain.CheckReport{Gost: gostReport, AI: domain.NewQueuedAiReport()},
	)
	if err != nil {
		s.deleteFile(ctx, storageRef)
		return domain.SubmissionDetail{}, err
	}
	if res.ReplacedStorageRef != nil {
		s.deleteFile(ctx, *res.ReplacedStorageRef)
	}

	s.enqueueSubmissionAI(ctx, res.Submission)
	return s.db.GetSubmissionByID(ctx, res.Submission.ID)
}

func (s *SubmissionService) GetMySubmission(ctx context.Context, actor domain.Actor) (domain.SubmissionDetail, error) {
	return s.db.GetSubmissionByStudentAndTopic(ctx, actor.UserID, domain.DefaultTopicID)
}

func (s *SubmissionService) GetSubmissionByID(ctx context.Context, actor domain.Actor, submissionID uuid.UUID) (domain.SubmissionDetail, error) {
	detail, err := s.db.GetSubmissionByID(ctx, submissionID)
	if err != nil {
		return domain.SubmissionDetail{}, err
	}
	if err := authorizeRead(actor, detail.Submission); err != nil {
		return domain.SubmissionDetail{}, err
	}
	return detail, nil
}

// DownloadSubmissionFile открывает файл работы; вызывающий обязан закрыть Content.
func (s *SubmissionService) DownloadSubmissionFile(ctx context.Context, actor domain.Actor, submissionID uuid.UUID) (domain.SubmissionFile, error) {
	detail, err := s.GetSubmissionByID(ctx, actor, submissionID)
	if err != nil {
		return domain.SubmissionFile{}, err
	}
	content, size, err := s.files.Open(ctx, detail.Submission.StorageRef)
	if err != nil {
		return domain.SubmissionFile{}, err
	}
	return domain.SubmissionFile{FileName: detail.Submission.FileName, Size: size, Content: content}, nil
}

func (s *SubmissionService) ListStudentSubmissions(ctx context.Context, filter domain.SubmissionFilter) (domain.StudentSubmissionList, error) {
	topic, err := s.db.GetCurrentTopic(ctx)
	if err != nil {
		return domain.StudentSubmissionList{}, err
	}
	items, err := s.db.ListStudentSubmissions(ctx, topic.ID, filter)
	if err != nil {
		return domain.StudentSubmissionList{}, err
	}
	return domain.StudentSubmissionList{Topic: topic, Items: items}, nil
}

// AddSubmissionComment сохраняет комментарий преподавателя к актуальной версии работы
// (иначе domain.ErrVersionConflict) и переводит работу в статус «Оценена».
func (s *SubmissionService) AddSubmissionComment(ctx context.Context, actor domain.Actor, input domain.AddCommentInput) (domain.TeacherComment, error) {
	text := strings.TrimSpace(input.CommentText)
	if text == "" || utf8.RuneCountInString(text) > maxCommentLen {
		return domain.TeacherComment{}, fmt.Errorf("%w: комментарий должен содержать от 1 до %d символов", domain.ErrValidation, maxCommentLen)
	}
	return s.db.AddTeacherComment(ctx, domain.TeacherComment{
		SubmissionID:         input.SubmissionID,
		TeacherID:            actor.UserID,
		CommentText:          text,
		SubmissionUploadedAt: input.SubmissionUploadedAt.UTC().Truncate(time.Millisecond),
	})
}

// authorizeRead: преподаватель видит любые работы, студент — только свою.
func authorizeRead(actor domain.Actor, sub domain.Submission) error {
	switch actor.Role {
	case domain.RoleTeacher:
		return nil
	case domain.RoleStudent:
		if sub.IsOwnedBy(actor.UserID) {
			return nil
		}
	}
	return domain.ErrForbidden
}

func (s *SubmissionService) checkGost(ctx context.Context, profile domain.GostProfile, data []byte) (domain.GostReport, error) {
	if s.gost == nil {
		return domain.GostReport{}, fmt.Errorf("%w: модуль проверки ГОСТ не подключён", domain.ErrServiceUnavailable)
	}
	return s.gost.Check(ctx, profile, data)
}

func (s *SubmissionService) extractText(ctx context.Context, data []byte) (string, error) {
	if s.text == nil {
		return "", fmt.Errorf("%w: модуль извлечения текста не подключён", domain.ErrServiceUnavailable)
	}
	return s.text.ExtractText(ctx, data)
}

// enqueueSubmissionAI ставит ИИ-задачу. При сбое Redis работа остаётся принятой,
// а ИИ-блок помечается как unavailable.
func (s *SubmissionService) enqueueSubmissionAI(ctx context.Context, sub domain.Submission) {
	uploadedAt := sub.UploadedAt
	job := domain.AIJob{Kind: domain.AIJobKindSubmission, SubmissionID: &sub.ID, UploadedAt: &uploadedAt}
	err := s.redis.EnqueueAIJob(ctx, job)
	if err == nil {
		return
	}
	s.logger.Warn("enqueue submission ai job failed", zap.Stringer("submission_id", sub.ID), zap.Error(err))

	report := domain.NewUnavailableAiReport("ИИ-проверка временно недоступна")
	if _, err := s.db.SaveSubmissionAIResult(ctx, sub.ID, uploadedAt, report); err != nil {
		s.logger.Error("mark submission ai unavailable failed", zap.Stringer("submission_id", sub.ID), zap.Error(err))
	}
}

func (s *SubmissionService) deleteFile(ctx context.Context, storageRef string) {
	if err := s.files.Delete(ctx, storageRef); err != nil && !errors.Is(err, domain.ErrNotFound) {
		s.logger.Error("delete submission file failed", zap.String("storage_ref", storageRef), zap.Error(err))
	}
}
