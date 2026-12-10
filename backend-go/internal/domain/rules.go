package domain

import (
	"time"

	"github.com/google/uuid"
)

// Valid сообщает, является ли роль одной из поддерживаемых.
func (r UserRole) Valid() bool {
	switch r {
	case RoleStudent, RoleTeacher, RoleAdmin:
		return true
	}
	return false
}

// Valid сообщает, является ли режим черновой проверки поддерживаемым.
func (m DraftCheckMode) Valid() bool {
	switch m {
	case DraftModeGostOnly, DraftModeAiOnly, DraftModeGostAndAi:
		return true
	}
	return false
}

// NeedsGost сообщает, входит ли ГОСТ-проверка в режим.
func (m DraftCheckMode) NeedsGost() bool { return m != DraftModeAiOnly }

// NeedsAI сообщает, входит ли ИИ-проверка в режим.
func (m DraftCheckMode) NeedsAI() bool { return m != DraftModeGostOnly }

// DisplayStatus переводит статус сдачи в статус для интерфейса:
// нет сдачи → «Не сдана»; pending/checked → «Не оценена»; evaluated → «Оценена».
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

// IsDeadlinePassed сообщает, закрыт ли приём работ к моменту now.
func (t Topic) IsDeadlinePassed(now time.Time) bool { return !now.Before(t.DeadlineAt) }

// IsOwnedBy сообщает, принадлежит ли сдача пользователю.
func (s Submission) IsOwnedBy(userID uuid.UUID) bool { return s.StudentID == userID }

// IsForCurrentVersion сообщает, оставлен ли комментарий к актуальной версии сдачи.
func (c TeacherComment) IsForCurrentVersion(uploadedAt time.Time) bool {
	return c.SubmissionUploadedAt.Equal(uploadedAt)
}

// NewQueuedAiReport — состояние ИИ-блока сразу после загрузки: задача в очереди.
func NewQueuedAiReport() AiReport {
	return AiReport{Status: MlStatusQueued, FlaggedChunks: []FlaggedChunk{}}
}

// NewUnavailableAiReport — ИИ-проверка временно недоступна (Redis или ML-сервис).
func NewUnavailableAiReport(message string) AiReport {
	return AiReport{Status: MlStatusUnavailable, FlaggedChunks: []FlaggedChunk{}, Message: &message}
}
