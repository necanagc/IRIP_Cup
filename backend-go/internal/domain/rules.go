package domain

import (
	"time"

	"github.com/google/uuid"
)

func (r UserRole) Valid() bool {
	switch r {
	case RoleStudent, RoleTeacher, RoleAdmin:
		return true
	}
	return false
}

func (m DraftCheckMode) Valid() bool {
	switch m {
	case DraftModeGostOnly, DraftModeAiOnly, DraftModeGostAndAi:
		return true
	}
	return false
}

func (m DraftCheckMode) NeedsGost() bool {
	return m != DraftModeAiOnly
}

func (m DraftCheckMode) NeedsAI() bool {
	return m != DraftModeGostOnly
}

func DisplayStatus(status *SubmissionStatus) DisplaySubmissionStatus {
	switch {
	case status == nil:
		return DisplayStatusNotSubmitted
	case *status == SubmissionStatusEvaluated:
		return DisplayStatusEvaluated
	default:
		return DisplayStatusUngraded
	}
}

func (t Topic) IsDeadlinePassed(now time.Time) bool {
	return !now.Before(t.DeadlineAt)
}

func (s Submission) IsOwnedBy(userID uuid.UUID) bool {
	return s.StudentID == userID
}

func (c TeacherComment) IsForCurrentVersion(uploadedAt time.Time) bool {
	return c.SubmissionUploadedAt.Equal(uploadedAt)
}

func NewQueuedAiReport() AiReport {
	return AiReport{
		Status:        MlStatusQueued,
		FlaggedChunks: []FlaggedChunk{},
	}
}

func NewUnavailableAiReport(message string) AiReport {
	return AiReport{
		Status:        MlStatusUnavailable,
		FlaggedChunks: []FlaggedChunk{},
		Message:       &message,
	}
}
