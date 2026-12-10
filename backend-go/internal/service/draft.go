package service

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// CreateDraftCheck запускает черновую проверку без сохранения работы в PostgreSQL.
//   - gost_only: синхронно, без Redis (expires_at = nil, без ИИ-отчёта);
//   - ai_only, gost_and_ai: результат живёт в Redis с TTL, ИИ-анализ выполняет воркер.
//     Если Redis недоступен — ответ без сохранения, ai_report.status = unavailable.
func (s *SubmissionService) CreateDraftCheck(ctx context.Context, actor domain.Actor, input domain.DraftCheckInput) (domain.DraftCheck, error) {
	if !input.Mode.Valid() {
		return domain.DraftCheck{}, fmt.Errorf("%w: неизвестный режим проверки", domain.ErrValidation)
	}
	fileName, err := validateUpload(input.FileName, input.Data, s.limits)
	if err != nil {
		return domain.DraftCheck{}, err
	}

	check := domain.DraftCheck{
		ID:          uuid.New(),
		OwnerUserID: actor.UserID,
		Mode:        input.Mode,
		FileName:    fileName,
		CreatedAt:   s.now().UTC(),
	}

	if input.Mode.NeedsGost() {
		topic, err := s.db.GetCurrentTopic(ctx)
		if err != nil {
			return domain.DraftCheck{}, err
		}
		report, err := s.checkGost(ctx, topic.GostProfile, input.Data)
		if err != nil {
			return domain.DraftCheck{}, err
		}
		check.GostReport = &report
	}
	if !input.Mode.NeedsAI() {
		return check, nil
	}

	text, err := s.extractText(ctx, input.Data)
	if err != nil {
		return domain.DraftCheck{}, err
	}
	return s.queueDraftAI(ctx, check, text), nil
}

// GetDraftCheck возвращает черновую проверку только её владельцу (защита от IDOR).
func (s *SubmissionService) GetDraftCheck(ctx context.Context, actor domain.Actor, checkID uuid.UUID) (domain.DraftCheck, error) {
	check, err := s.redis.GetDraftCheck(ctx, checkID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.DraftCheck{}, domain.ErrNotFound
	}
	if err != nil {
		s.logger.Warn("get draft check failed", zap.Stringer("check_id", checkID), zap.Error(err))
		return domain.DraftCheck{}, domain.ErrServiceUnavailable
	}
	if check.OwnerUserID != actor.UserID {
		return domain.DraftCheck{}, domain.ErrForbidden
	}
	return check, nil
}

// queueDraftAI сохраняет черновик и текст в Redis и ставит ИИ-задачу.
// Любой сбой Redis деградирует ответ до ai_report.status = unavailable без expires_at.
func (s *SubmissionService) queueDraftAI(ctx context.Context, check domain.DraftCheck, text string) domain.DraftCheck {
	expiresAt := check.CreatedAt.Add(s.draftTTL)
	queued := check
	queued.ExpiresAt = &expiresAt
	report := domain.NewQueuedAiReport()
	queued.AiReport = &report

	if err := s.redis.SaveDraftText(ctx, check.ID, text, s.draftTTL); err != nil {
		return s.draftAIUnavailable(ctx, check, err)
	}
	if err := s.redis.SaveDraftCheck(ctx, queued, s.draftTTL); err != nil {
		return s.draftAIUnavailable(ctx, check, err)
	}
	job := domain.AIJob{Kind: domain.AIJobKindDraft, DraftCheckID: &check.ID}
	if err := s.redis.EnqueueAIJob(ctx, job); err != nil {
		// Черновик уже сохранён: фиксируем в нём недоступность ИИ, чтобы опрос не висел в queued.
		unavailable := s.draftAIUnavailable(ctx, check, err)
		if err := s.redis.UpdateDraftCheckAI(ctx, check.ID, *unavailable.AiReport); err == nil {
			unavailable.ExpiresAt = &expiresAt
		}
		return unavailable
	}
	return queued
}

func (s *SubmissionService) draftAIUnavailable(ctx context.Context, check domain.DraftCheck, cause error) domain.DraftCheck {
	s.logger.Warn("queue draft ai check failed", zap.Stringer("check_id", check.ID), zap.Error(cause))
	_ = s.redis.DeleteDraftText(ctx, check.ID)
	report := domain.NewUnavailableAiReport("ИИ-проверка временно недоступна")
	check.AiReport = &report
	check.ExpiresAt = nil
	return check
}
