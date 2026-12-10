//go:build integration

// Интеграционные тесты репозитория на реальном PostgreSQL с применёнными миграциями.
// Запуск: TEST_POSTGRES_DSN=postgres://user:pass@localhost:5432/db go test -tags integration ./internal/repository/
package repository

import (
	"backend-go/internal/domain"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type itEnv struct {
	repo    *DbRepository
	pool    *pgxpool.Pool
	topicID uuid.UUID
	group   string
}

func setup(t *testing.T) itEnv {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	env := itEnv{repo: NewDbRepository(pool, zap.NewNop()), pool: pool, group: "IT-" + uuid.NewString()[:8]}
	err = pool.QueryRow(ctx, `INSERT INTO topics (title, gost_profile_id, deadline_at)
		VALUES ('integration', $1, now() + interval '1 day') RETURNING id`, domain.DefaultGostProfileID).Scan(&env.topicID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer pool.Close()
		ctx := context.Background()
		// Порядок важен: комментарии держат преподавателей (RESTRICT), сдачи — топик.
		for _, q := range []struct {
			sql string
			arg any
		}{
			{`DELETE FROM submissions WHERE topic_id = $1`, env.topicID},
			{`DELETE FROM users WHERE login LIKE $1`, env.group + "-%"},
			{`DELETE FROM topics WHERE id = $1`, env.topicID},
		} {
			if _, err := pool.Exec(ctx, q.sql, q.arg); err != nil {
				t.Errorf("cleanup %q: %v", q.sql, err)
			}
		}
	})
	return env
}

func (e itEnv) user(t *testing.T, role domain.UserRole) domain.User {
	t.Helper()
	u := domain.User{Login: e.group + "-" + uuid.NewString()[:8], Role: role, DisplayName: string(role)}
	var group *string
	if role == domain.RoleStudent {
		group = &e.group
	}
	err := e.pool.QueryRow(context.Background(), `INSERT INTO users (login, password_hash, role, display_name, group_name)
		VALUES ($1, 'x', $2, $3, $4) RETURNING id`, u.Login, string(role), u.DisplayName, group).Scan(&u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (e itEnv) upload(t *testing.T, studentID uuid.UUID, gost domain.GostStatus) domain.UpsertSubmissionResult {
	t.Helper()
	res, err := e.repo.UpsertSubmissionWithReport(context.Background(),
		domain.Submission{StudentID: studentID, TopicID: e.topicID, FileName: "work.docx",
			FileFormat: domain.FileFormatDocx, StorageRef: uuid.NewString() + ".docx"},
		domain.CheckReport{
			Gost: domain.GostReport{Status: gost, Issues: []domain.GostIssue{{RuleCode: "R1", Severity: domain.SeverityWarning, Message: "m"}}},
			AI:   domain.NewQueuedAiReport(),
		})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestSubmissionLifecycle(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	student, teacher := e.user(t, domain.RoleStudent), e.user(t, domain.RoleTeacher)

	first := e.upload(t, student.ID, domain.GostStatusWarnings)
	if first.ReplacedStorageRef != nil || first.Submission.UploadCount != 1 || first.Submission.Status != domain.SubmissionStatusPending {
		t.Fatalf("unexpected first upload: %+v", first)
	}
	if first.Report.Gost.WarningsCount != 1 {
		t.Fatalf("warnings count = %d", first.Report.Gost.WarningsCount)
	}

	// Комментарий к актуальной версии переводит работу в evaluated.
	comment, err := e.repo.AddTeacherComment(ctx, domain.TeacherComment{
		SubmissionID: first.Submission.ID, TeacherID: teacher.ID, CommentText: "ok",
		SubmissionUploadedAt: first.Submission.UploadedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	if comment.TeacherDisplayName != teacher.DisplayName {
		t.Fatalf("teacher name = %q", comment.TeacherDisplayName)
	}

	// Перезагрузка: тот же id, счётчик +1, статус снова pending, старый файл к удалению.
	time.Sleep(5 * time.Millisecond)
	second := e.upload(t, student.ID, domain.GostStatusPassed)
	if second.Submission.ID != first.Submission.ID || second.Submission.UploadCount != 2 ||
		second.Submission.Status != domain.SubmissionStatusPending ||
		second.ReplacedStorageRef == nil || *second.ReplacedStorageRef != first.Submission.StorageRef {
		t.Fatalf("unexpected re-upload: %+v", second)
	}

	// Комментарий к устаревшей версии — 409.
	_, err = e.repo.AddTeacherComment(ctx, domain.TeacherComment{
		SubmissionID: first.Submission.ID, TeacherID: teacher.ID, CommentText: "late",
		SubmissionUploadedAt: first.Submission.UploadedAt,
	})
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("err = %v, want ErrVersionConflict", err)
	}

	// Результат ИИ для старой версии игнорируется, для актуальной — сохраняется.
	score, band, conf, model := 0.42, domain.AiBandReview, domain.AiConfidenceNormal, "m-1"
	done := domain.AiReport{Status: domain.MlStatusDone, AiProbabilityScore: &score, Band: &band,
		Confidence: &conf, ModelVersion: &model, FlaggedChunks: []domain.FlaggedChunk{{StartChar: 0, EndChar: 5, Quote: "abc", AiProbability: 0.9}}}
	if ok, err := e.repo.SaveSubmissionAIResult(ctx, first.Submission.ID, first.Submission.UploadedAt, done); err != nil || ok {
		t.Fatalf("stale AI result applied: ok=%v err=%v", ok, err)
	}
	if ok, err := e.repo.SaveSubmissionAIResult(ctx, first.Submission.ID, second.Submission.UploadedAt, done); err != nil || !ok {
		t.Fatalf("AI result not applied: ok=%v err=%v", ok, err)
	}

	detail, err := e.repo.GetSubmissionByID(ctx, first.Submission.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Submission.Status != domain.SubmissionStatusChecked || detail.Report.AI.Status != domain.MlStatusDone ||
		len(detail.Report.AI.FlaggedChunks) != 1 || len(detail.Comments) != 1 ||
		detail.Comments[0].IsForCurrentVersion(detail.Submission.UploadedAt) || detail.Student.GroupName != e.group {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	// Список и статистика по группе.
	e.user(t, domain.RoleStudent) // студент той же группы без сдачи
	ungraded := domain.DisplayStatusUngraded
	items, err := e.repo.ListStudentSubmissions(ctx, e.topicID, domain.SubmissionFilter{GroupName: &e.group})
	if err != nil || len(items) != 2 {
		t.Fatalf("list: %d items, err=%v", len(items), err)
	}
	items, err = e.repo.ListStudentSubmissions(ctx, e.topicID, domain.SubmissionFilter{GroupName: &e.group, DisplayStatus: &ungraded})
	if err != nil || len(items) != 1 || items[0].StudentID != student.ID || *items[0].AiProbabilityScore != score {
		t.Fatalf("filtered list: %+v, err=%v", items, err)
	}

	stats, err := e.repo.GetAdminDashboardStats(ctx, e.topicID)
	if err != nil {
		t.Fatal(err)
	}
	var group *domain.MetricsSummary
	for i := range stats.Groups {
		if stats.Groups[i].GroupName == e.group {
			group = &stats.Groups[i].Metrics
		}
	}
	if group == nil || group.TotalStudents != 2 || group.SubmittedCount != 1 || group.GostPassedCount != 1 ||
		group.AiCheckedCount != 1 || group.AverageAiPercent == nil || *group.AverageAiPercent != score {
		t.Fatalf("group stats: %+v", group)
	}
	if stats.Overall.TotalStudents < 2 {
		t.Fatalf("overall stats: %+v", stats.Overall)
	}
}

func TestRefreshTokenRotation(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	u := e.user(t, domain.RoleAdmin)

	oldHash := hash()
	if err := e.repo.CreateRefreshToken(ctx, domain.RefreshToken{UserID: u.ID, TokenHash: oldHash, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	newHash := hash()
	if err := e.repo.RotateRefreshToken(ctx, oldHash, domain.RefreshToken{UserID: u.ID, TokenHash: newHash, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	// Повторная ротация того же токена (например, гонка двух вкладок) — отказ.
	err := e.repo.RotateRefreshToken(ctx, oldHash, domain.RefreshToken{UserID: u.ID, TokenHash: hash(), ExpiresAt: time.Now().Add(time.Hour)})
	if !errors.Is(err, domain.ErrRefreshTokenInvalid) {
		t.Fatalf("err = %v, want ErrRefreshTokenInvalid", err)
	}
	old, err := e.repo.GetRefreshTokenByHash(ctx, oldHash)
	if err != nil || old.RevokedAt == nil {
		t.Fatalf("old token not revoked: %+v, %v", old, err)
	}
	if err := e.repo.RevokeRefreshToken(ctx, newHash); err != nil {
		t.Fatal(err)
	}
	if err := e.repo.RevokeRefreshToken(ctx, newHash); err != nil {
		t.Fatalf("revoke must be idempotent: %v", err)
	}
}

// hash — случайный SHA-256 hex, как у настоящих refresh-токенов.
func hash() string {
	sum := sha256.Sum256([]byte(uuid.NewString()))
	return hex.EncodeToString(sum[:])
}
