package repository

import (
	"backend-go/internal/domain"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const submissionColumns = `s.id, s.student_id, s.topic_id, s.file_name, s.file_format, s.storage_ref,
	s.status, s.upload_count, s.uploaded_at, s.created_at, s.updated_at`

const reportColumns = `r.id, r.submission_id, r.gost_status, r.gost_errors_json, r.ml_status,
	r.ai_probability_score, r.ai_band, r.ai_confidence, r.ml_model_version, r.ml_message,
	r.flagged_chunks_json, r.created_at, r.updated_at`

// UpsertSubmissionWithReport создаёт сдачу или перезаписывает существующую (одна на студента
// в топике) вместе с отчётом проверки в одной транзакции. Время загрузки ставит БД (точность — мс),
// счётчик загрузок увеличивается, статус сбрасывается в pending.
// ReplacedStorageRef — ключ прежнего файла, который нужно удалить из хранилища.
func (r *DbRepository) UpsertSubmissionWithReport(ctx context.Context, sub domain.Submission, report domain.CheckReport) (domain.UpsertSubmissionResult, error) {
	var res domain.UpsertSubmissionResult
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var oldRef string
		err := tx.QueryRow(ctx, `
			SELECT storage_ref FROM submissions
			WHERE student_id = $1 AND topic_id = $2
			FOR UPDATE`, sub.StudentID, sub.TopicID,
		).Scan(&oldRef)
		switch {
		case err == nil:
			res.ReplacedStorageRef = &oldRef
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}

		res.Submission, err = scanSubmission(tx.QueryRow(ctx, `
			INSERT INTO submissions AS s (student_id, topic_id, file_name, file_format, storage_ref)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (student_id, topic_id) DO UPDATE
			SET file_name    = EXCLUDED.file_name,
			    file_format  = EXCLUDED.file_format,
			    storage_ref  = EXCLUDED.storage_ref,
			    status       = 'pending',
			    upload_count = s.upload_count + 1,
			    uploaded_at  = now()
			RETURNING `+submissionColumns,
			sub.StudentID, sub.TopicID, sub.FileName, string(sub.FileFormat), sub.StorageRef))
		if err != nil {
			return err
		}

		report.SubmissionID = res.Submission.ID
		res.Report, err = upsertReport(ctx, tx, report)
		return err
	})
	if err != nil {
		return domain.UpsertSubmissionResult{}, fmt.Errorf("upsert submission: %w", err)
	}
	return res, nil
}

func (r *DbRepository) GetSubmissionByStudentAndTopic(ctx context.Context, studentID, topicID uuid.UUID) (domain.SubmissionDetail, error) {
	d, err := r.getSubmissionDetail(ctx, `s.student_id = $1 AND s.topic_id = $2`, studentID, topicID)
	if err != nil {
		return domain.SubmissionDetail{}, fmt.Errorf("get submission by student: %w", err)
	}
	return d, nil
}

func (r *DbRepository) GetSubmissionByID(ctx context.Context, submissionID uuid.UUID) (domain.SubmissionDetail, error) {
	d, err := r.getSubmissionDetail(ctx, `s.id = $1`, submissionID)
	if err != nil {
		return domain.SubmissionDetail{}, fmt.Errorf("get submission by id: %w", err)
	}
	return d, nil
}

// ListStudentSubmissions возвращает всех студентов со статусом их сдачи в топике
// (студенты без сдачи — со всеми полями сдачи равными nil). Сортировка: группа, имя.
func (r *DbRepository) ListStudentSubmissions(ctx context.Context, topicID uuid.UUID, filter domain.SubmissionFilter) ([]domain.StudentSubmissionItem, error) {
	query := `
		SELECT u.id, u.display_name, coalesce(u.group_name, ''),
		       s.id, s.status, s.file_name, coalesce(s.upload_count, 0), s.uploaded_at,
		       r.gost_status, r.ml_status, r.ai_probability_score
		FROM users u
		LEFT JOIN submissions s   ON s.student_id = u.id AND s.topic_id = $1
		LEFT JOIN check_reports r ON r.submission_id = s.id
		WHERE u.role = 'student'
		  AND ($2::text IS NULL OR u.group_name = $2)`
	if filter.DisplayStatus != nil {
		cond, err := displayStatusCondition(*filter.DisplayStatus)
		if err != nil {
			return nil, err
		}
		query += ` AND ` + cond
	}
	query += ` ORDER BY u.group_name, u.display_name, u.id`

	rows, err := r.db.Query(ctx, query, topicID, filter.GroupName)
	if err != nil {
		return nil, fmt.Errorf("list student submissions: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.StudentSubmissionItem, error) {
		var it domain.StudentSubmissionItem
		err := row.Scan(&it.StudentID, &it.StudentDisplayName, &it.StudentGroupName,
			&it.SubmissionID, &it.SubmissionStatus, &it.FileName, &it.UploadCount, &it.UploadedAt,
			&it.GostStatus, &it.MlStatus, &it.AiProbabilityScore)
		return it, err
	})
	if err != nil {
		return nil, fmt.Errorf("list student submissions: %w", err)
	}
	return items, nil
}

// AddTeacherComment сохраняет комментарий и переводит сдачу в статус evaluated.
// Если студент перезагрузил работу после того, как преподаватель её открыл
// (uploaded_at не совпадает), возвращает domain.ErrVersionConflict.
func (r *DbRepository) AddTeacherComment(ctx context.Context, comment domain.TeacherComment) (domain.TeacherComment, error) {
	var saved domain.TeacherComment
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var current domain.Submission
		err := tx.QueryRow(ctx,
			`SELECT uploaded_at FROM submissions WHERE id = $1 FOR UPDATE`, comment.SubmissionID,
		).Scan(&current.UploadedAt)
		if err != nil {
			return notFound(err)
		}
		if !current.UploadedAt.Equal(comment.SubmissionUploadedAt) {
			return domain.ErrVersionConflict
		}

		err = tx.QueryRow(ctx, `
			WITH c AS (
				INSERT INTO teacher_comments (submission_id, teacher_id, comment_text, submission_uploaded_at)
				VALUES ($1, $2, $3, $4)
				RETURNING id, submission_id, teacher_id, comment_text, submission_uploaded_at, created_at
			)
			SELECT c.id, c.submission_id, c.teacher_id, t.display_name, c.comment_text,
			       c.submission_uploaded_at, c.created_at
			FROM c JOIN users t ON t.id = c.teacher_id`,
			comment.SubmissionID, comment.TeacherID, comment.CommentText, current.UploadedAt,
		).Scan(&saved.ID, &saved.SubmissionID, &saved.TeacherID, &saved.TeacherDisplayName,
			&saved.CommentText, &saved.SubmissionUploadedAt, &saved.CreatedAt)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `UPDATE submissions SET status = 'evaluated' WHERE id = $1`, comment.SubmissionID)
		return err
	})
	if err != nil {
		return domain.TeacherComment{}, fmt.Errorf("add teacher comment: %w", err)
	}
	return saved, nil
}

func (r *DbRepository) getSubmissionDetail(ctx context.Context, where string, args ...any) (domain.SubmissionDetail, error) {
	var d domain.SubmissionDetail
	row := r.db.QueryRow(ctx, `
		SELECT `+submissionColumns+`, u.display_name, coalesce(u.group_name, ''), `+reportColumns+`
		FROM submissions s
		JOIN users u         ON u.id = s.student_id
		JOIN check_reports r ON r.submission_id = s.id
		WHERE `+where, args...)

	s := &d.Submission
	var rep reportRow
	err := row.Scan(&s.ID, &s.StudentID, &s.TopicID, &s.FileName, &s.FileFormat, &s.StorageRef,
		&s.Status, &s.UploadCount, &s.UploadedAt, &s.CreatedAt, &s.UpdatedAt,
		&d.Student.DisplayName, &d.Student.GroupName,
		&rep.ID, &rep.SubmissionID, &rep.GostStatus, &rep.GostIssues, &rep.MlStatus,
		&rep.AiScore, &rep.AiBand, &rep.AiConfidence, &rep.ModelVersion, &rep.MlMessage,
		&rep.FlaggedChunks, &rep.CreatedAt, &rep.UpdatedAt)
	if err != nil {
		return domain.SubmissionDetail{}, notFound(err)
	}
	d.Student.ID = s.StudentID
	if d.Report, err = rep.toDomain(); err != nil {
		return domain.SubmissionDetail{}, err
	}

	rows, err := r.db.Query(ctx, `
		SELECT c.id, c.submission_id, c.teacher_id, t.display_name, c.comment_text,
		       c.submission_uploaded_at, c.created_at
		FROM teacher_comments c
		JOIN users t ON t.id = c.teacher_id
		WHERE c.submission_id = $1
		ORDER BY c.created_at, c.id`, s.ID)
	if err != nil {
		return domain.SubmissionDetail{}, err
	}
	d.Comments, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.TeacherComment, error) {
		var c domain.TeacherComment
		err := row.Scan(&c.ID, &c.SubmissionID, &c.TeacherID, &c.TeacherDisplayName,
			&c.CommentText, &c.SubmissionUploadedAt, &c.CreatedAt)
		return c, err
	})
	return d, err
}

func scanSubmission(row pgx.Row) (domain.Submission, error) {
	var s domain.Submission
	err := row.Scan(&s.ID, &s.StudentID, &s.TopicID, &s.FileName, &s.FileFormat, &s.StorageRef,
		&s.Status, &s.UploadCount, &s.UploadedAt, &s.CreatedAt, &s.UpdatedAt)
	return s, notFound(err)
}

// upsertReport создаёт или полностью перезаписывает отчёт проверки сдачи.
func upsertReport(ctx context.Context, q querier, report domain.CheckReport) (domain.CheckReport, error) {
	issues, err := json.Marshal(nonNil(report.Gost.Issues))
	if err != nil {
		return domain.CheckReport{}, err
	}
	chunks, err := json.Marshal(nonNil(report.AI.FlaggedChunks))
	if err != nil {
		return domain.CheckReport{}, err
	}
	err = q.QueryRow(ctx, `
		INSERT INTO check_reports (submission_id, gost_status, gost_errors_json, ml_status,
		                           ai_probability_score, ai_band, ai_confidence, ml_model_version,
		                           ml_message, flagged_chunks_json)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (submission_id) DO UPDATE
		SET gost_status          = EXCLUDED.gost_status,
		    gost_errors_json     = EXCLUDED.gost_errors_json,
		    ml_status            = EXCLUDED.ml_status,
		    ai_probability_score = EXCLUDED.ai_probability_score,
		    ai_band              = EXCLUDED.ai_band,
		    ai_confidence        = EXCLUDED.ai_confidence,
		    ml_model_version     = EXCLUDED.ml_model_version,
		    ml_message           = EXCLUDED.ml_message,
		    flagged_chunks_json  = EXCLUDED.flagged_chunks_json
		RETURNING id, created_at, updated_at`,
		report.SubmissionID, string(report.Gost.Status), issues, string(report.AI.Status),
		report.AI.AiProbabilityScore, report.AI.Band, report.AI.Confidence, report.AI.ModelVersion,
		report.AI.Message, chunks,
	).Scan(&report.ID, &report.CreatedAt, &report.UpdatedAt)
	if err != nil {
		return domain.CheckReport{}, err
	}
	report.Gost = withCounts(report.Gost)
	return report, nil
}

// reportRow — строка check_reports в «сыром» виде (JSON ещё не разобран).
type reportRow struct {
	ID            uuid.UUID
	SubmissionID  uuid.UUID
	GostStatus    domain.GostStatus
	GostIssues    []byte
	MlStatus      domain.MlStatus
	AiScore       *float64
	AiBand        *domain.AiBand
	AiConfidence  *domain.AiConfidence
	ModelVersion  *string
	MlMessage     *string
	FlaggedChunks []byte
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (row reportRow) toDomain() (domain.CheckReport, error) {
	rep := domain.CheckReport{
		ID:           row.ID,
		SubmissionID: row.SubmissionID,
		Gost:         domain.GostReport{Status: row.GostStatus},
		AI: domain.AiReport{
			Status:             row.MlStatus,
			AiProbabilityScore: row.AiScore,
			Band:               row.AiBand,
			Confidence:         row.AiConfidence,
			ModelVersion:       row.ModelVersion,
			Message:            row.MlMessage,
		},
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal(row.GostIssues, &rep.Gost.Issues); err != nil {
		return domain.CheckReport{}, fmt.Errorf("decode gost issues: %w", err)
	}
	if err := json.Unmarshal(row.FlaggedChunks, &rep.AI.FlaggedChunks); err != nil {
		return domain.CheckReport{}, fmt.Errorf("decode flagged chunks: %w", err)
	}
	rep.Gost = withCounts(rep.Gost)
	rep.AI.FlaggedChunks = nonNil(rep.AI.FlaggedChunks)
	return rep, nil
}

// withCounts пересчитывает число ошибок и предупреждений по списку замечаний.
func withCounts(g domain.GostReport) domain.GostReport {
	g.Issues = nonNil(g.Issues)
	g.ErrorsCount, g.WarningsCount = 0, 0
	for _, issue := range g.Issues {
		switch issue.Severity {
		case domain.SeverityError:
			g.ErrorsCount++
		case domain.SeverityWarning:
			g.WarningsCount++
		}
	}
	return g
}

// displayStatusCondition — SQL-условие фильтра по статусу для интерфейса (см. domain.DisplayStatus).
func displayStatusCondition(status domain.DisplaySubmissionStatus) (string, error) {
	switch status {
	case domain.DisplayStatusNotSubmitted:
		return `s.id IS NULL`, nil
	case domain.DisplayStatusUngraded:
		return `s.status IN ('pending', 'checked')`, nil
	case domain.DisplayStatusEvaluated:
		return `s.status = 'evaluated'`, nil
	}
	return "", fmt.Errorf("%w: unknown display status %q", domain.ErrValidation, status)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
