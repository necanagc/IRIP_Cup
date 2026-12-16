package service

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeDB struct {
	domain.DBRepository
	topic     domain.Topic
	upserted  *domain.CheckReport
	aiResults []domain.AiReport
	detail    domain.SubmissionDetail
}

func (f *fakeDB) GetCurrentTopic(context.Context) (domain.Topic, error) {
	return f.topic, nil
}

func (f *fakeDB) UpsertSubmissionWithReport(_ context.Context, sub domain.Submission, rep domain.CheckReport) (domain.UpsertSubmissionResult, error) {
	f.upserted = &rep
	sub.ID = uuid.New()
	sub.UploadedAt = time.Now()
	f.detail = domain.SubmissionDetail{Submission: sub, Report: rep}
	return domain.UpsertSubmissionResult{Submission: sub, Report: rep}, nil
}

func (f *fakeDB) GetSubmissionByID(context.Context, uuid.UUID) (domain.SubmissionDetail, error) {
	return f.detail, nil
}

func (f *fakeDB) SaveSubmissionAIResult(_ context.Context, _ uuid.UUID, _ time.Time, rep domain.AiReport) (bool, error) {
	f.aiResults = append(f.aiResults, rep)
	return true, nil
}

type fakeFiles struct {
	domain.FileRepository
	saved map[string][]byte
}

func (f *fakeFiles) Save(_ context.Context, ref string, data []byte) error {
	f.saved[ref] = data
	return nil
}

type fakeRedis struct {
	domain.RedisRepository
	down   bool
	checks map[uuid.UUID]domain.DraftCheck
	jobs   []domain.AIJob
}

func (f *fakeRedis) AllowDraftCheck(context.Context, uuid.UUID, int64, time.Duration) (bool, error) {
	return true, nil
}

var errRedisDown = errors.New("redis: connection refused")

func (f *fakeRedis) EnqueueAIJob(_ context.Context, job domain.AIJob) error {
	if f.down {
		return errRedisDown
	}
	f.jobs = append(f.jobs, job)
	return nil
}

func (f *fakeRedis) SaveDraftText(context.Context, uuid.UUID, string, time.Duration) error {
	if f.down {
		return errRedisDown
	}
	return nil
}

func (f *fakeRedis) DeleteDraftText(context.Context, uuid.UUID) error {
	return nil
}

func (f *fakeRedis) SaveDraftCheck(_ context.Context, c domain.DraftCheck, _ time.Duration) error {
	f.checks[c.ID] = c
	return nil
}

func (f *fakeRedis) GetDraftCheck(_ context.Context, id uuid.UUID) (domain.DraftCheck, error) {
	c, ok := f.checks[id]
	if !ok {
		return domain.DraftCheck{}, domain.ErrNotFound
	}
	return c, nil
}

type fakeGost struct{}

func (fakeGost) Check(context.Context, domain.GostProfile, []byte) (domain.GostReport, error) {
	return domain.GostReport{Status: domain.GostStatusPassed, Issues: []domain.GostIssue{}}, nil
}

type fakeText struct{}

func (fakeText) ExtractText(context.Context, []byte) (string, error) {
	return "текст работы", nil
}

type fixture struct {
	svc   *SubmissionService
	db    *fakeDB
	files *fakeFiles
	redis *fakeRedis
}

func newFixture(gost domain.GostChecker, deadline time.Time) fixture {
	f := fixture{
		db:    &fakeDB{topic: domain.Topic{ID: domain.DefaultTopicID, DeadlineAt: deadline}},
		files: &fakeFiles{saved: map[string][]byte{}},
		redis: &fakeRedis{checks: map[uuid.UUID]domain.DraftCheck{}},
	}
	f.svc = NewSubmissionService(SubmissionDeps{
		DB:       f.db,
		Files:    f.files,
		Redis:    f.redis,
		Gost:     gost,
		Text:     fakeText{},
		Limits:   testLimits,
		DraftTTL: 15 * time.Minute,
		Logger:   zap.NewNop(),
	})
	return f
}

var student = domain.Actor{UserID: uuid.New(), Role: domain.RoleStudent}

func TestUpsertSubmission(t *testing.T) {
	input := func(t *testing.T) domain.UpsertSubmissionInput {
		return domain.UpsertSubmissionInput{FileName: "work.docx", Data: minimalDocx(t)}
	}
	future := time.Now().Add(time.Hour)

	t.Run("accepted and queued for AI", func(t *testing.T) {
		f := newFixture(fakeGost{}, future)
		detail, err := f.svc.UpsertSubmission(context.Background(), student, input(t))
		if err != nil {
			t.Fatal(err)
		}
		if detail.Submission.StudentID != student.UserID || len(f.files.saved) != 1 {
			t.Fatal("submission or file not saved")
		}
		if f.db.upserted.AI.Status != domain.MlStatusQueued || len(f.redis.jobs) != 1 {
			t.Fatal("AI job not queued")
		}
	})

	t.Run("redis down marks AI unavailable but keeps submission", func(t *testing.T) {
		f := newFixture(fakeGost{}, future)
		f.redis.down = true
		if _, err := f.svc.UpsertSubmission(context.Background(), student, input(t)); err != nil {
			t.Fatal(err)
		}
		if len(f.db.aiResults) != 1 || f.db.aiResults[0].Status != domain.MlStatusUnavailable {
			t.Fatalf("expected unavailable AI result, got %+v", f.db.aiResults)
		}
	})

	t.Run("deadline passed", func(t *testing.T) {
		f := newFixture(fakeGost{}, time.Now().Add(-time.Minute))
		if _, err := f.svc.UpsertSubmission(context.Background(), student, input(t)); !errors.Is(err, domain.ErrDeadlinePassed) {
			t.Fatalf("err = %v, want ErrDeadlinePassed", err)
		}
	})

	t.Run("gost module not connected", func(t *testing.T) {
		f := newFixture(nil, future)
		if _, err := f.svc.UpsertSubmission(context.Background(), student, input(t)); !errors.Is(err, domain.ErrServiceUnavailable) {
			t.Fatalf("err = %v, want ErrServiceUnavailable", err)
		}
		if len(f.files.saved) != 0 {
			t.Fatal("file must not be stored when check is unavailable")
		}
	})
}

func TestDraftCheck(t *testing.T) {
	f := newFixture(fakeGost{}, time.Now().Add(time.Hour))
	ctx := context.Background()
	in := domain.DraftCheckInput{Mode: domain.DraftModeGostAndAi, FileName: "draft.docx", Data: minimalDocx(t)}

	check, err := f.svc.CreateDraftCheck(ctx, student, in)
	if err != nil {
		t.Fatal(err)
	}
	if check.GostReport == nil || check.AiReport.Status != domain.MlStatusQueued || check.ExpiresAt == nil {
		t.Fatalf("unexpected draft: %+v", check)
	}

	if _, err := f.svc.GetDraftCheck(ctx, student, check.ID); err != nil {
		t.Fatalf("owner must see draft: %v", err)
	}
	other := domain.Actor{UserID: uuid.New(), Role: domain.RoleStudent}
	if _, err := f.svc.GetDraftCheck(ctx, other, check.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("IDOR: err = %v, want ErrForbidden", err)
	}

	gostOnly, err := f.svc.CreateDraftCheck(ctx, student, domain.DraftCheckInput{Mode: domain.DraftModeGostOnly, FileName: "d.docx", Data: in.Data})
	if err != nil || gostOnly.AiReport != nil || gostOnly.ExpiresAt != nil {
		t.Fatalf("gost_only must be synchronous without AI: %+v, %v", gostOnly, err)
	}

	f.redis.down = true
	degraded, err := f.svc.CreateDraftCheck(ctx, student, in)
	if err != nil || degraded.AiReport.Status != domain.MlStatusUnavailable || degraded.ExpiresAt != nil {
		t.Fatalf("redis down must degrade to unavailable: %+v, %v", degraded, err)
	}

	if _, err := f.svc.CreateDraftCheck(ctx, student, domain.DraftCheckInput{Mode: "full", FileName: "d.docx", Data: in.Data}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("unknown mode: err = %v", err)
	}
}

func TestAuthorizeRead(t *testing.T) {
	sub := domain.Submission{StudentID: student.UserID}
	cases := []struct {
		actor domain.Actor
		want  error
	}{
		{student, nil},
		{domain.Actor{UserID: uuid.New(), Role: domain.RoleStudent}, domain.ErrForbidden},
		{domain.Actor{UserID: uuid.New(), Role: domain.RoleTeacher}, nil},
		{domain.Actor{UserID: uuid.New(), Role: domain.RoleAdmin}, domain.ErrForbidden},
	}
	for _, c := range cases {
		if err := authorizeRead(c.actor, sub); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.actor.Role, err, c.want)
		}
	}
}

func TestAddSubmissionCommentValidation(t *testing.T) {
	f := newFixture(fakeGost{}, time.Now().Add(time.Hour))
	teacher := domain.Actor{UserID: uuid.New(), Role: domain.RoleTeacher}

	_, err := f.svc.AddSubmissionComment(context.Background(), teacher, domain.AddCommentInput{
		SubmissionID: uuid.New(),
		CommentText:  "ok",
	})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("zero uploaded_at: err = %v, want ErrValidation", err)
	}

	_, err = f.svc.AddSubmissionComment(context.Background(), teacher, domain.AddCommentInput{
		SubmissionID:         uuid.New(),
		CommentText:          " " + strings.Repeat("a", maxCommentLen),
		SubmissionUploadedAt: time.Now(),
	})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("over 5000 raw runes: err = %v, want ErrValidation", err)
	}
}

type fakeCombinedGost struct {
	combinedCalls int
	checkCalls    int
}

func (f *fakeCombinedGost) Check(context.Context, domain.GostProfile, []byte) (domain.GostReport, error) {
	f.checkCalls++
	return domain.GostReport{Status: domain.GostStatusPassed, Issues: []domain.GostIssue{}}, nil
}

func (f *fakeCombinedGost) CheckAndExtractText(context.Context, domain.GostProfile, []byte) (domain.GostReport, string, error) {
	f.combinedCalls++
	return domain.GostReport{Status: domain.GostStatusPassed, Issues: []domain.GostIssue{}}, "объединённый текст", nil
}

func TestDraftCheck_UsesSinglePassCombinedChecker(t *testing.T) {
	comb := &fakeCombinedGost{}
	f := newFixture(comb, time.Now().Add(time.Hour))
	in := domain.DraftCheckInput{Mode: domain.DraftModeGostAndAi, FileName: "draft.docx", Data: minimalDocx(t)}

	check, err := f.svc.CreateDraftCheck(context.Background(), student, in)
	if err != nil {
		t.Fatalf("CreateDraftCheck failed: %v", err)
	}
	if check.GostReport == nil || check.AiReport == nil || check.AiReport.Status != domain.MlStatusQueued {
		t.Fatalf("unexpected draft check: %+v", check)
	}
	if comb.combinedCalls != 1 || comb.checkCalls != 0 {
		t.Fatalf("expected 1 combined call and 0 separate Check calls, got combined=%d check=%d", comb.combinedCalls, comb.checkCalls)
	}
}
