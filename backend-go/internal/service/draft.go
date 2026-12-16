package service

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

func (s *SubmissionService) CreateDraftCheck(ctx context.Context, actor domain.Actor, input domain.DraftCheckInput) (domain.DraftCheck, error) {
	if !input.Mode.Valid() {
		return domain.DraftCheck{}, fmt.Errorf("%w: неизвестный режим проверки", domain.ErrValidation)
	}
	fileName, err := validateUpload(input.FileName, input.Data, s.limits)
	if err != nil {
		return domain.DraftCheck{}, err
	}
	if input.Mode.NeedsAI() {
		allowed, err := s.redis.AllowDraftCheck(ctx, actor.UserID, 5, time.Minute)
		if err != nil {
			return domain.DraftCheck{}, domain.ErrServiceUnavailable
		}
		if !allowed {
			return domain.DraftCheck{}, domain.ErrRateLimited
		}
	}

	check := domain.DraftCheck{
		ID:          uuid.New(),
		OwnerUserID: actor.UserID,
		Mode:        input.Mode,
		FileName:    fileName,
		CreatedAt:   time.Now().UTC(),
	}

	if input.Mode.NeedsGost() && input.Mode.NeedsAI() {
		if combined, ok := s.gost.(domain.GostAndTextChecker); ok && s.text != nil {
			topic, err := s.db.GetCurrentTopic(ctx)
			if err != nil {
				return domain.DraftCheck{}, err
			}
			report, text, err := combined.CheckAndExtractText(ctx, topic.GostProfile, input.Data)
			if err != nil {
				return domain.DraftCheck{}, err
			}
			check.GostReport = &report
			return s.queueDraftAI(ctx, check, text), nil
		}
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

func (s *SubmissionService) queueDraftAI(ctx context.Context, check domain.DraftCheck, text string) domain.DraftCheck {
	const maxDraftTextBytes = 2 * 1024 * 1024
	if len(text) > maxDraftTextBytes {
		cut := maxDraftTextBytes
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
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
	job := domain.AIJob{
		Kind:         domain.AIJobKindDraft,
		DraftCheckID: &check.ID,
	}
	if err := s.redis.EnqueueAIJob(ctx, job); err != nil {
		// Черновик уже в Redis: помечаем ИИ недоступным, чтобы опрос не висел в queued.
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
