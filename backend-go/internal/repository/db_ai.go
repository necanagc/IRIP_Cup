package repository

import (
	"backend-go/internal/domain"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GetSubmissionForAI возвращает сдачу (с ключом файла и версией) для ИИ-воркера.
func (r *DbRepository) GetSubmissionForAI(ctx context.Context, submissionID uuid.UUID) (domain.Submission, error) {
	s, err := scanSubmission(r.db.QueryRow(ctx,
		`SELECT `+submissionColumns+` FROM submissions s WHERE s.id = $1`, submissionID))
	if err != nil {
		return domain.Submission{}, fmt.Errorf("get submission for ai: %w", err)
	}
	return s, nil
}

// SaveSubmissionAIResult сохраняет итог ИИ-анализа, только если сдача не была перезагружена
// с момента постановки задачи (uploaded_at совпадает). Статус pending переводится в checked,
// evaluated не перезаписывается. Возвращает false, если результат устарел.
func (r *DbRepository) SaveSubmissionAIResult(ctx context.Context, submissionID uuid.UUID, expectedUploadedAt time.Time, report domain.AiReport) (bool, error) {
	chunks, err := json.Marshal(nonNil(report.FlaggedChunks))
	if err != nil {
		return false, fmt.Errorf("save ai result: %w", err)
	}

	var applied bool
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE check_reports r
			SET ml_status            = $3,
			    ai_probability_score = $4,
			    ai_band              = $5,
			    ai_confidence        = $6,
			    ml_model_version     = $7,
			    ml_message           = $8,
			    flagged_chunks_json  = $9
			FROM submissions s
			WHERE r.submission_id = s.id AND s.id = $1 AND s.uploaded_at = $2`,
			submissionID, expectedUploadedAt, string(report.Status), report.AiProbabilityScore,
			report.Band, report.Confidence, report.ModelVersion, report.Message, chunks)
		if err != nil {
			return err
		}
		if applied = tag.RowsAffected() == 1; !applied {
			return nil
		}
		_, err = tx.Exec(ctx,
			`UPDATE submissions SET status = 'checked' WHERE id = $1 AND status = 'pending'`, submissionID)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("save ai result: %w", err)
	}
	return applied, nil
}
