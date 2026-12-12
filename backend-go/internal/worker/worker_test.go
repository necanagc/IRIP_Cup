package worker

import (
	"backend-go/internal/domain"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockDBRepo struct {
	domain.DBRepository
	getSubmissionForAIFn     func(ctx context.Context, submissionID uuid.UUID) (domain.Submission, error)
	saveSubmissionAIResultFn func(ctx context.Context, submissionID uuid.UUID, expectedUploadedAt time.Time, report domain.AiReport) (bool, error)
}

func (m *mockDBRepo) GetSubmissionForAI(ctx context.Context, submissionID uuid.UUID) (domain.Submission, error) {
	if m.getSubmissionForAIFn == nil {
		return domain.Submission{}, nil
	}
	return m.getSubmissionForAIFn(ctx, submissionID)
}

func (m *mockDBRepo) SaveSubmissionAIResult(ctx context.Context, submissionID uuid.UUID, expectedUploadedAt time.Time, report domain.AiReport) (bool, error) {
	if m.saveSubmissionAIResultFn == nil {
		return true, nil
	}
	return m.saveSubmissionAIResultFn(ctx, submissionID, expectedUploadedAt, report)
}

type mockFileRepo struct {
	domain.FileRepository
	readFn func(ctx context.Context, storageRef string) ([]byte, error)
}

func (m *mockFileRepo) Read(ctx context.Context, storageRef string) ([]byte, error) {
	if m.readFn == nil {
		return nil, nil
	}
	return m.readFn(ctx, storageRef)
}

func (m *mockFileRepo) Open(_ context.Context, _ string) (io.ReadCloser, int64, error) {
	return nil, 0, nil
}

type mockRedisRepo struct {
	domain.RedisRepository
	enqueueFn          func(ctx context.Context, job domain.AIJob) error
	dequeueFn          func(ctx context.Context, timeout time.Duration) (domain.AIJob, error)
	getDraftTextFn     func(ctx context.Context, checkID uuid.UUID) (string, error)
	deleteDraftTextFn  func(ctx context.Context, checkID uuid.UUID) error
	updateDraftCheckFn func(ctx context.Context, checkID uuid.UUID, report domain.AiReport) error
}

func (m *mockRedisRepo) EnqueueAIJob(ctx context.Context, job domain.AIJob) error {
	if m.enqueueFn == nil {
		return nil
	}
	return m.enqueueFn(ctx, job)
}

func (m *mockRedisRepo) DequeueAIJob(ctx context.Context, timeout time.Duration) (domain.AIJob, error) {
	if m.dequeueFn == nil {
		<-ctx.Done()
		return domain.AIJob{}, ctx.Err()
	}
	return m.dequeueFn(ctx, timeout)
}

func (m *mockRedisRepo) GetDraftText(ctx context.Context, checkID uuid.UUID) (string, error) {
	if m.getDraftTextFn == nil {
		return "", nil
	}
	return m.getDraftTextFn(ctx, checkID)
}

func (m *mockRedisRepo) DeleteDraftText(ctx context.Context, checkID uuid.UUID) error {
	if m.deleteDraftTextFn == nil {
		return nil
	}
	return m.deleteDraftTextFn(ctx, checkID)
}

func (m *mockRedisRepo) UpdateDraftCheckAI(ctx context.Context, checkID uuid.UUID, report domain.AiReport) error {
	if m.updateDraftCheckFn == nil {
		return nil
	}
	return m.updateDraftCheckFn(ctx, checkID, report)
}

type mockMLClient struct {
	domain.MLClient
	analyzeFn func(ctx context.Context, req domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error)
}

func (m *mockMLClient) Analyze(ctx context.Context, req domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
	if m.analyzeFn == nil {
		return domain.MLAnalyzeResult{}, nil
	}
	return m.analyzeFn(ctx, req)
}

func singleJobDequeue(job domain.AIJob) func(context.Context, time.Duration) (domain.AIJob, error) {
	var served atomic.Bool
	return func(ctx context.Context, _ time.Duration) (domain.AIJob, error) {
		if served.CompareAndSwap(false, true) {
			return job, nil
		}
		<-ctx.Done()
		return domain.AIJob{}, ctx.Err()
	}
}

func TestWorker_NilDependencies(t *testing.T) {
	w := NewWorker(nil, nil, nil, nil, 2, nil)
	if err := w.Run(context.Background()); !errors.Is(err, errNilDependencies) {
		t.Fatalf("expected errNilDependencies, got %v", err)
	}
}

func TestWorker_WithErrorBackoff(t *testing.T) {
	cases := []struct {
		name        string
		initial     time.Duration
		max         time.Duration
		wantInitial time.Duration
		wantMax     time.Duration
	}{
		{
			name:        "both valid",
			initial:     10 * time.Millisecond,
			max:         50 * time.Millisecond,
			wantInitial: 10 * time.Millisecond,
			wantMax:     50 * time.Millisecond,
		},
		{
			name:        "initial above default max bumps max",
			initial:     10 * time.Second,
			max:         0,
			wantInitial: 10 * time.Second,
			wantMax:     10 * time.Second,
		},
		{
			name:        "max below default initial clamped to initial",
			initial:     0,
			max:         50 * time.Millisecond,
			wantInitial: defaultInitialBackoff,
			wantMax:     defaultInitialBackoff,
		},
		{
			name:        "max below initial clamped to initial",
			initial:     time.Second,
			max:         100 * time.Millisecond,
			wantInitial: time.Second,
			wantMax:     time.Second,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, &mockRedisRepo{}, &mockMLClient{}, 1, nil, WithErrorBackoff(tc.initial, tc.max))
			if w.cfg.InitialBackoff != tc.wantInitial || w.cfg.MaxBackoff != tc.wantMax {
				t.Fatalf("got (%v, %v), want (%v, %v)", w.cfg.InitialBackoff, w.cfg.MaxBackoff, tc.wantInitial, tc.wantMax)
			}
		})
	}
}

func TestWorker_SubmissionJob_Success(t *testing.T) {
	subID := uuid.New()
	uploadedAt := time.Date(2026, 12, 10, 12, 0, 0, 123000000, time.UTC)
	band := domain.AiBandReview
	conf := domain.AiConfidenceNormal

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		gotSubID    uuid.UUID
		gotBytes    []byte
		gotReq      domain.MLAnalyzeRequest
		savedReport domain.AiReport
		savedAt     time.Time
	)

	redisRepo := &mockRedisRepo{
		dequeueFn: singleJobDequeue(domain.AIJob{
			Kind:         domain.AIJobKindSubmission,
			SubmissionID: &subID,
			UploadedAt:   &uploadedAt,
		}),
	}

	dbRepo := &mockDBRepo{
		getSubmissionForAIFn: func(_ context.Context, id uuid.UUID) (domain.Submission, error) {
			gotSubID = id
			return domain.Submission{
				ID:         subID,
				StorageRef: subID.String() + ".docx",
				UploadedAt: uploadedAt,
			}, nil
		},
		saveSubmissionAIResultFn: func(_ context.Context, _ uuid.UUID, expected time.Time, report domain.AiReport) (bool, error) {
			savedAt = expected
			savedReport = report
			cancel()
			return true, nil
		},
	}

	fileRepo := &mockFileRepo{
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return []byte("fake-docx-bytes"), nil
		},
	}

	mlClient := &mockMLClient{
		analyzeFn: func(_ context.Context, req domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
			gotReq = req
			return domain.MLAnalyzeResult{
				Status:        domain.MLAnalyzeStatusOK,
				ModelVersion:  " v1.0.0 ",
				AiProbability: 0.654321,
				Band:          &band,
				Confidence:    &conf,
				Evidence: []domain.FlaggedChunk{
					{StartChar: 0, EndChar: 10, Quote: "Извлечённый", AiProbability: 0.71234},
				},
			}, nil
		},
	}

	w := NewWorker(
		dbRepo,
		fileRepo,
		redisRepo,
		mlClient,
		1,
		zap.NewNop(),
		WithDequeueTimeout(10*time.Millisecond),
		WithTextExtractor(func(data []byte) (string, error) {
			gotBytes = data
			return "Извлечённый текст работы", nil
		}),
	)

	err := w.Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if gotSubID != subID {
		t.Fatalf("unexpected submission id %s", gotSubID)
	}
	if string(gotBytes) != "fake-docx-bytes" {
		t.Fatalf("unexpected file bytes %q", string(gotBytes))
	}
	if gotReq.Language != "ru" || gotReq.Text != "Извлечённый текст работы" {
		t.Fatalf("unexpected ML request: %+v", gotReq)
	}
	if !savedAt.Equal(uploadedAt) {
		t.Fatalf("expected savedAt %v, got %v", uploadedAt, savedAt)
	}
	if savedReport.Status != domain.MlStatusDone {
		t.Fatalf("expected status done, got %s", savedReport.Status)
	}
	if savedReport.ModelVersion == nil || *savedReport.ModelVersion != "v1.0.0" {
		t.Fatalf("expected trimmed model version v1.0.0, got %v", savedReport.ModelVersion)
	}
	if savedReport.AiProbabilityScore == nil || *savedReport.AiProbabilityScore != 0.6543 {
		t.Fatalf("expected rounded score 0.6543, got %v", savedReport.AiProbabilityScore)
	}
	if len(savedReport.FlaggedChunks) != 1 || savedReport.FlaggedChunks[0].AiProbability != 0.7123 {
		t.Fatalf("unexpected flagged chunks: %+v", savedReport.FlaggedChunks)
	}
}

func TestWorker_SubmissionJob_StaleSkipped(t *testing.T) {
	subID := uuid.New()
	oldUploadedAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	newUploadedAt := oldUploadedAt.Add(5 * time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		fileReadCalled atomic.Bool
		saveCalled     atomic.Bool
	)

	redisRepo := &mockRedisRepo{
		dequeueFn: singleJobDequeue(domain.AIJob{
			Kind:         domain.AIJobKindSubmission,
			SubmissionID: &subID,
			UploadedAt:   &oldUploadedAt,
		}),
	}

	dbRepo := &mockDBRepo{
		getSubmissionForAIFn: func(_ context.Context, _ uuid.UUID) (domain.Submission, error) {
			cancel()
			return domain.Submission{
				ID:         subID,
				StorageRef: "ref.docx",
				UploadedAt: newUploadedAt,
			}, nil
		},
		saveSubmissionAIResultFn: func(_ context.Context, _ uuid.UUID, _ time.Time, _ domain.AiReport) (bool, error) {
			saveCalled.Store(true)
			return false, nil
		},
	}

	fileRepo := &mockFileRepo{
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			fileReadCalled.Store(true)
			return nil, nil
		},
	}

	w := NewWorker(dbRepo, fileRepo, redisRepo, &mockMLClient{}, 1, zap.NewNop())
	_ = w.Run(ctx)

	if fileReadCalled.Load() {
		t.Fatal("file read should not be called for stale job")
	}
	if saveCalled.Load() {
		t.Fatal("SaveSubmissionAIResult must not be called for stale job")
	}
}

func TestWorker_SubmissionJob_FileErrors(t *testing.T) {
	cases := []struct {
		name       string
		readErr    error
		wantStatus domain.MlStatus
	}{
		{name: "not found -> failed", readErr: domain.ErrNotFound, wantStatus: domain.MlStatusFailed},
		{name: "io error -> unavailable", readErr: errors.New("disk timeout"), wantStatus: domain.MlStatusUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subID := uuid.New()
			uploadedAt := time.Now().UTC()

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			var savedReport domain.AiReport
			redisRepo := &mockRedisRepo{
				dequeueFn: singleJobDequeue(domain.AIJob{
					Kind:         domain.AIJobKindSubmission,
					SubmissionID: &subID,
					UploadedAt:   &uploadedAt,
				}),
			}
			dbRepo := &mockDBRepo{
				getSubmissionForAIFn: func(_ context.Context, _ uuid.UUID) (domain.Submission, error) {
					return domain.Submission{ID: subID, StorageRef: "missing.docx", UploadedAt: uploadedAt}, nil
				},
				saveSubmissionAIResultFn: func(_ context.Context, _ uuid.UUID, _ time.Time, report domain.AiReport) (bool, error) {
					savedReport = report
					cancel()
					return true, nil
				},
			}
			fileRepo := &mockFileRepo{
				readFn: func(_ context.Context, _ string) ([]byte, error) {
					return nil, tc.readErr
				},
			}

			w := NewWorker(dbRepo, fileRepo, redisRepo, &mockMLClient{}, 1, zap.NewNop())
			_ = w.Run(ctx)

			if savedReport.Status != tc.wantStatus {
				t.Fatalf("got status %s, want %s", savedReport.Status, tc.wantStatus)
			}
			if savedReport.FlaggedChunks == nil || len(savedReport.FlaggedChunks) != 0 {
				t.Fatalf("expected non-nil empty FlaggedChunks, got %#v", savedReport.FlaggedChunks)
			}
		})
	}
}

func TestWorker_SubmissionJob_ExtractorError(t *testing.T) {
	subID := uuid.New()
	uploadedAt := time.Now().UTC()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		mlCalled    atomic.Bool
		savedReport domain.AiReport
	)

	redisRepo := &mockRedisRepo{
		dequeueFn: singleJobDequeue(domain.AIJob{
			Kind:         domain.AIJobKindSubmission,
			SubmissionID: &subID,
			UploadedAt:   &uploadedAt,
		}),
	}

	dbRepo := &mockDBRepo{
		getSubmissionForAIFn: func(_ context.Context, _ uuid.UUID) (domain.Submission, error) {
			return domain.Submission{ID: subID, StorageRef: "bad.docx", UploadedAt: uploadedAt}, nil
		},
		saveSubmissionAIResultFn: func(_ context.Context, _ uuid.UUID, _ time.Time, report domain.AiReport) (bool, error) {
			savedReport = report
			cancel()
			return true, nil
		},
	}

	fileRepo := &mockFileRepo{
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return []byte("corrupted"), nil
		},
	}

	mlClient := &mockMLClient{
		analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
			mlCalled.Store(true)
			return domain.MLAnalyzeResult{}, nil
		},
	}

	w := NewWorker(dbRepo, fileRepo, redisRepo, mlClient, 1, zap.NewNop())
	_ = w.Run(ctx)

	if mlCalled.Load() {
		t.Fatal("ML Analyze must not be called when text extraction fails")
	}
	if savedReport.Status != domain.MlStatusFailed {
		t.Fatalf("expected failed status, got %s", savedReport.Status)
	}
}

func TestWorker_SubmissionJob_PanicMarksFailed(t *testing.T) {
	subID := uuid.New()
	uploadedAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var savedReport domain.AiReport
	redisRepo := &mockRedisRepo{
		dequeueFn: singleJobDequeue(domain.AIJob{
			Kind:         domain.AIJobKindSubmission,
			SubmissionID: &subID,
			UploadedAt:   &uploadedAt,
		}),
	}
	dbRepo := &mockDBRepo{
		getSubmissionForAIFn: func(_ context.Context, _ uuid.UUID) (domain.Submission, error) {
			return domain.Submission{ID: subID, StorageRef: "panic.docx", UploadedAt: uploadedAt}, nil
		},
		saveSubmissionAIResultFn: func(_ context.Context, _ uuid.UUID, _ time.Time, report domain.AiReport) (bool, error) {
			savedReport = report
			cancel()
			return true, nil
		},
	}
	fileRepo := &mockFileRepo{
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return []byte("zip-bomb"), nil
		},
	}

	w := NewWorker(
		dbRepo,
		fileRepo,
		redisRepo,
		&mockMLClient{},
		1,
		zap.NewNop(),
		WithTextExtractor(func(_ []byte) (string, error) {
			panic("malformed xml")
		}),
	)
	_ = w.Run(ctx)

	if savedReport.Status != domain.MlStatusFailed {
		t.Fatalf("expected failed status after panic, got %s", savedReport.Status)
	}
}

func TestWorker_SubmissionJob_RequeuesOnShutdown(t *testing.T) {
	subID := uuid.New()
	uploadedAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		requeued   atomic.Bool
		saveCalled atomic.Bool
	)

	redisRepo := &mockRedisRepo{
		dequeueFn: singleJobDequeue(domain.AIJob{
			Kind:         domain.AIJobKindSubmission,
			SubmissionID: &subID,
			UploadedAt:   &uploadedAt,
		}),
		enqueueFn: func(eqCtx context.Context, job domain.AIJob) error {
			if eqCtx.Err() == nil && job.SubmissionID != nil && *job.SubmissionID == subID {
				requeued.Store(true)
			}
			return nil
		},
	}
	dbRepo := &mockDBRepo{
		getSubmissionForAIFn: func(_ context.Context, _ uuid.UUID) (domain.Submission, error) {
			return domain.Submission{ID: subID, StorageRef: "work.docx", UploadedAt: uploadedAt}, nil
		},
		saveSubmissionAIResultFn: func(_ context.Context, _ uuid.UUID, _ time.Time, _ domain.AiReport) (bool, error) {
			saveCalled.Store(true)
			return true, nil
		},
	}
	fileRepo := &mockFileRepo{
		readFn: func(_ context.Context, _ string) ([]byte, error) {
			return []byte("docx"), nil
		},
	}
	mlClient := &mockMLClient{
		analyzeFn: func(callCtx context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
			cancel()
			return domain.MLAnalyzeResult{}, callCtx.Err()
		},
	}

	w := NewWorker(
		dbRepo,
		fileRepo,
		redisRepo,
		mlClient,
		1,
		zap.NewNop(),
		WithTextExtractor(func(_ []byte) (string, error) { return "text", nil }),
	)
	_ = w.Run(ctx)

	if !requeued.Load() {
		t.Fatal("expected interrupted submission job to be requeued on shutdown")
	}
	if saveCalled.Load() {
		t.Fatal("must not overwrite submission report when job was interrupted by shutdown")
	}
}

func TestWorker_DraftJob_SuccessAndDeletesText(t *testing.T) {
	checkID := uuid.New()
	band := domain.AiBandLow
	conf := domain.AiConfidenceNormal

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		gotCheckID    uuid.UUID
		textDeleted   atomic.Bool
		updatedReport domain.AiReport
	)

	redisRepo := &mockRedisRepo{
		dequeueFn: singleJobDequeue(domain.AIJob{
			Kind:         domain.AIJobKindDraft,
			DraftCheckID: &checkID,
		}),
		getDraftTextFn: func(_ context.Context, id uuid.UUID) (string, error) {
			gotCheckID = id
			return "Текст черновика", nil
		},
		deleteDraftTextFn: func(_ context.Context, id uuid.UUID) error {
			if id == checkID {
				textDeleted.Store(true)
			}
			return nil
		},
		updateDraftCheckFn: func(_ context.Context, _ uuid.UUID, report domain.AiReport) error {
			updatedReport = report
			cancel()
			return nil
		},
	}

	mlClient := &mockMLClient{
		analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
			return domain.MLAnalyzeResult{
				Status:        domain.MLAnalyzeStatusOK,
				ModelVersion:  "v1.0.0",
				AiProbability: 0.12,
				Band:          &band,
				Confidence:    &conf,
			}, nil
		},
	}

	w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, redisRepo, mlClient, 1, zap.NewNop())
	_ = w.Run(ctx)

	if gotCheckID != checkID {
		t.Fatalf("unexpected checkID %s", gotCheckID)
	}
	if !textDeleted.Load() {
		t.Fatal("expected temporary draft text to be deleted")
	}
	if updatedReport.Status != domain.MlStatusDone {
		t.Fatalf("expected status done, got %s", updatedReport.Status)
	}
	if updatedReport.FlaggedChunks == nil {
		t.Fatal("expected non-nil empty FlaggedChunks slice")
	}
}

func TestWorker_DraftJob_NoRetryOnUnavailable(t *testing.T) {
	checkID := uuid.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		attempts      atomic.Int32
		updatedReport domain.AiReport
	)

	redisRepo := &mockRedisRepo{
		dequeueFn: singleJobDequeue(domain.AIJob{
			Kind:         domain.AIJobKindDraft,
			DraftCheckID: &checkID,
		}),
		getDraftTextFn: func(_ context.Context, _ uuid.UUID) (string, error) {
			return "Текст черновика", nil
		},
		updateDraftCheckFn: func(_ context.Context, _ uuid.UUID, report domain.AiReport) error {
			updatedReport = report
			cancel()
			return nil
		},
	}
	mlClient := &mockMLClient{
		analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
			attempts.Add(1)
			return domain.MLAnalyzeResult{Status: domain.MLAnalyzeStatusModelUnavailable}, nil
		},
	}

	w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, redisRepo, mlClient, 1, zap.NewNop(), WithMLRetry(3, time.Millisecond))
	_ = w.Run(ctx)

	if attempts.Load() != 1 {
		t.Fatalf("expected 1 attempt for draft check, got %d", attempts.Load())
	}
	if updatedReport.Status != domain.MlStatusUnavailable {
		t.Fatalf("expected unavailable status, got %s", updatedReport.Status)
	}
}

func TestWorker_DraftJob_RequeuesOnShutdownWithoutDeletingText(t *testing.T) {
	checkID := uuid.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		requeued    atomic.Bool
		textDeleted atomic.Bool
	)

	redisRepo := &mockRedisRepo{
		dequeueFn: singleJobDequeue(domain.AIJob{
			Kind:         domain.AIJobKindDraft,
			DraftCheckID: &checkID,
		}),
		getDraftTextFn: func(_ context.Context, _ uuid.UUID) (string, error) {
			return "Текст черновика", nil
		},
		deleteDraftTextFn: func(_ context.Context, _ uuid.UUID) error {
			textDeleted.Store(true)
			return nil
		},
		enqueueFn: func(eqCtx context.Context, job domain.AIJob) error {
			if eqCtx.Err() == nil && job.DraftCheckID != nil && *job.DraftCheckID == checkID {
				requeued.Store(true)
			}
			return nil
		},
	}
	mlClient := &mockMLClient{
		analyzeFn: func(callCtx context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
			cancel()
			return domain.MLAnalyzeResult{}, callCtx.Err()
		},
	}

	w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, redisRepo, mlClient, 1, zap.NewNop())
	_ = w.Run(ctx)

	if !requeued.Load() {
		t.Fatal("expected draft job to be requeued on shutdown")
	}
	if textDeleted.Load() {
		t.Fatal("draft text must not be deleted when job is requeued for restart")
	}
}

func TestWorker_MLRetryAndStatusMapping(t *testing.T) {
	t.Run("retries transient error and succeeds", func(t *testing.T) {
		var attempts atomic.Int32
		band := domain.AiBandHigh
		conf := domain.AiConfidenceNormal

		w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, &mockRedisRepo{}, &mockMLClient{
			analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
				if attempts.Add(1) == 1 {
					return domain.MLAnalyzeResult{}, errors.New("connection reset")
				}
				return domain.MLAnalyzeResult{
					Status:        domain.MLAnalyzeStatusOK,
					ModelVersion:  "v1",
					AiProbability: 0.9,
					Band:          &band,
					Confidence:    &conf,
				}, nil
			},
		}, 1, zap.NewNop(), WithMLRetry(3, time.Millisecond))

		report := w.analyzeToReport(context.Background(), "req-1", "text", 3, zap.NewNop())
		if report.Status != domain.MlStatusDone {
			t.Fatalf("expected done, got %s", report.Status)
		}
		if attempts.Load() != 2 {
			t.Fatalf("expected 2 attempts, got %d", attempts.Load())
		}
	})

	t.Run("does not retry context.DeadlineExceeded", func(t *testing.T) {
		var attempts atomic.Int32
		w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, &mockRedisRepo{}, &mockMLClient{
			analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
				attempts.Add(1)
				return domain.MLAnalyzeResult{}, fmt.Errorf("rpc: %w", context.DeadlineExceeded)
			},
		}, 1, zap.NewNop(), WithMLRetry(3, time.Millisecond))

		report := w.analyzeToReport(context.Background(), "req-deadline", "text", 3, zap.NewNop())
		if report.Status != domain.MlStatusUnavailable {
			t.Fatalf("expected unavailable, got %s", report.Status)
		}
		if attempts.Load() != 1 {
			t.Fatalf("expected 1 attempt on deadline exceeded, got %d", attempts.Load())
		}
	})

	t.Run("does not retry wrapped gRPC DeadlineExceeded", func(t *testing.T) {
		var attempts atomic.Int32
		w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, &mockRedisRepo{}, &mockMLClient{
			analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
				attempts.Add(1)
				return domain.MLAnalyzeResult{}, fmt.Errorf("ML analyze RPC: %w", status.Error(codes.DeadlineExceeded, "timeout"))
			},
		}, 1, zap.NewNop(), WithMLRetry(3, time.Millisecond))

		report := w.analyzeToReport(context.Background(), "req-grpc-deadline", "text", 3, zap.NewNop())
		if report.Status != domain.MlStatusUnavailable {
			t.Fatalf("expected unavailable, got %s", report.Status)
		}
		if attempts.Load() != 1 {
			t.Fatalf("expected 1 attempt on gRPC deadline exceeded, got %d", attempts.Load())
		}
	})

	t.Run("exhausts retries on MODEL_UNAVAILABLE -> unavailable", func(t *testing.T) {
		var attempts atomic.Int32
		w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, &mockRedisRepo{}, &mockMLClient{
			analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
				attempts.Add(1)
				return domain.MLAnalyzeResult{Status: domain.MLAnalyzeStatusModelUnavailable}, nil
			},
		}, 1, zap.NewNop(), WithMLRetry(3, time.Millisecond))

		report := w.analyzeToReport(context.Background(), "req-2", "text", 3, zap.NewNop())
		if report.Status != domain.MlStatusUnavailable {
			t.Fatalf("expected unavailable, got %s", report.Status)
		}
		if attempts.Load() != 3 {
			t.Fatalf("expected 3 attempts, got %d", attempts.Load())
		}
	})

	t.Run("INSUFFICIENT_TEXT -> failed without retry", func(t *testing.T) {
		var attempts atomic.Int32
		w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, &mockRedisRepo{}, &mockMLClient{
			analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
				attempts.Add(1)
				return domain.MLAnalyzeResult{
					Status:       domain.MLAnalyzeStatusInsufficientText,
					ModelVersion: "v1",
					Message:      "too short",
				}, nil
			},
		}, 1, zap.NewNop(), WithMLRetry(3, time.Millisecond))

		report := w.analyzeToReport(context.Background(), "req-3", "text", 3, zap.NewNop())
		if report.Status != domain.MlStatusFailed {
			t.Fatalf("expected failed, got %s", report.Status)
		}
		if report.AiProbabilityScore != nil || report.Band != nil || report.Confidence != nil {
			t.Fatal("expected nil score/band/confidence on failed report")
		}
		if attempts.Load() != 1 {
			t.Fatalf("expected 1 attempt, got %d", attempts.Load())
		}
	})

	t.Run("malformed OK without band or invalid band -> failed", func(t *testing.T) {
		conf := domain.AiConfidenceNormal
		badBand := domain.AiBand("unknown")

		for _, band := range []*domain.AiBand{nil, &badBand} {
			report := mapAnalyzeResultToReport(domain.MLAnalyzeResult{
				Status:        domain.MLAnalyzeStatusOK,
				ModelVersion:  "v1",
				AiProbability: 0.5,
				Band:          band,
				Confidence:    &conf,
			}, nil)
			if report.Status != domain.MlStatusFailed {
				t.Fatalf("expected failed for malformed OK, got %s", report.Status)
			}
		}
	})

	t.Run("sanitizes FlaggedChunks NaN, Inf, bounds and rounding", func(t *testing.T) {
		band := domain.AiBandHigh
		conf := domain.AiConfidenceNormal
		report := mapAnalyzeResultToReport(domain.MLAnalyzeResult{
			Status:        domain.MLAnalyzeStatusOK,
			ModelVersion:  "v1",
			AiProbability: math.NaN(),
			Band:          &band,
			Confidence:    &conf,
			Evidence: []domain.FlaggedChunk{
				{StartChar: -5, EndChar: -10, Quote: "a", AiProbability: math.NaN()},
				{StartChar: 10, EndChar: 5, Quote: "b", AiProbability: math.Inf(1)},
				{StartChar: 0, EndChar: 20, Quote: "c", AiProbability: 0.123456},
			},
		}, nil)

		if report.Status != domain.MlStatusDone {
			t.Fatalf("expected done, got %s", report.Status)
		}
		if *report.AiProbabilityScore != 0 {
			t.Fatalf("expected 0 for NaN score, got %v", *report.AiProbabilityScore)
		}
		if _, err := json.Marshal(report); err != nil {
			t.Fatalf("sanitized report must marshal to JSON cleanly: %v", err)
		}
		got := report.FlaggedChunks
		if got[0].StartChar != 0 || got[0].EndChar != 0 || got[0].AiProbability != 0 {
			t.Fatalf("unexpected chunk[0]: %+v", got[0])
		}
		if got[1].StartChar != 10 || got[1].EndChar != 10 || got[1].AiProbability != 1 {
			t.Fatalf("unexpected chunk[1]: %+v", got[1])
		}
		if got[2].AiProbability != 0.1235 {
			t.Fatalf("unexpected chunk[2]: %+v", got[2])
		}
	})
}

func TestWorker_ConcurrencyAndPanicRecovery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const totalJobs = 5
	jobs := make(chan domain.AIJob, totalJobs)
	for i := 0; i < totalJobs; i++ {
		id := uuid.New()
		jobs <- domain.AIJob{Kind: domain.AIJobKindDraft, DraftCheckID: &id}
	}

	var (
		panickedOnce atomic.Bool
		mu           sync.Mutex
		doneCount    int
		failedCount  int
		seen         = make(map[uuid.UUID]struct{})
		deletedCount atomic.Int32
	)

	band := domain.AiBandLow
	conf := domain.AiConfidenceNormal

	redisRepo := &mockRedisRepo{
		dequeueFn: func(ctx context.Context, _ time.Duration) (domain.AIJob, error) {
			select {
			case j := <-jobs:
				return j, nil
			case <-ctx.Done():
				return domain.AIJob{}, ctx.Err()
			default:
				time.Sleep(5 * time.Millisecond)
				return domain.AIJob{}, domain.ErrNotFound
			}
		},
		getDraftTextFn: func(_ context.Context, _ uuid.UUID) (string, error) {
			if panickedOnce.CompareAndSwap(false, true) {
				panic("simulated panic")
			}
			return "text", nil
		},
		deleteDraftTextFn: func(_ context.Context, _ uuid.UUID) error {
			deletedCount.Add(1)
			return nil
		},
		updateDraftCheckFn: func(_ context.Context, id uuid.UUID, report domain.AiReport) error {
			mu.Lock()
			seen[id] = struct{}{}
			if report.Status == domain.MlStatusDone {
				doneCount++
			} else if report.Status == domain.MlStatusFailed {
				failedCount++
			}
			finished := len(seen) == totalJobs
			mu.Unlock()
			if finished {
				cancel()
			}
			return nil
		},
	}

	mlClient := &mockMLClient{
		analyzeFn: func(_ context.Context, _ domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
			return domain.MLAnalyzeResult{
				Status:        domain.MLAnalyzeStatusOK,
				ModelVersion:  "v1",
				AiProbability: 0.1,
				Band:          &band,
				Confidence:    &conf,
			}, nil
		},
	}

	w := NewWorker(&mockDBRepo{}, &mockFileRepo{}, redisRepo, mlClient, 3, zap.NewNop())
	err := w.Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if len(seen) != totalJobs {
		t.Fatalf("expected %d unique jobs handled, got %d", totalJobs, len(seen))
	}
	if doneCount != totalJobs-1 || failedCount != 1 {
		t.Fatalf("expected %d done and 1 failed, got %d done and %d failed", totalJobs-1, doneCount, failedCount)
	}
	if deletedCount.Load() != totalJobs {
		t.Fatalf("expected %d draft text deletions, got %d", totalJobs, deletedCount.Load())
	}
}

func TestWorker_DequeueErrorBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	redisRepo := &mockRedisRepo{
		dequeueFn: func(ctx context.Context, _ time.Duration) (domain.AIJob, error) {
			if calls.Add(1) >= 3 {
				cancel()
				return domain.AIJob{}, ctx.Err()
			}
			return domain.AIJob{}, errors.New("redis connection refused")
		},
	}

	w := NewWorker(
		&mockDBRepo{},
		&mockFileRepo{},
		redisRepo,
		&mockMLClient{},
		1,
		zap.NewNop(),
		WithErrorBackoff(5*time.Millisecond, 20*time.Millisecond),
	)
	err := w.Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if calls.Load() < 3 {
		t.Fatalf("expected at least 3 dequeue attempts, got %d", calls.Load())
	}
}

func TestTruncateUTF8(t *testing.T) {
	// "Привет" is 12 bytes in UTF-8 (2 bytes per Cyrillic rune).
	got := truncateUTF8("Привет", 5)
	if got != "Пр" || !utf8.ValidString(got) {
		t.Fatalf("expected valid UTF-8 %q, got %q", "Пр", got)
	}
	if truncateUTF8("hello", 10) != "hello" {
		t.Fatal("string shorter than limit must remain unchanged")
	}
	if truncateUTF8("Привет", 1) != "" {
		t.Fatalf("expected empty string when limit cuts first rune, got %q", truncateUTF8("Привет", 1))
	}
}

func TestSameUploadTimestamp(t *testing.T) {
	base := time.Date(2026, 12, 10, 12, 0, 0, 123000000, time.UTC)
	subMs := time.Date(2026, 12, 10, 12, 0, 0, 123999999, time.UTC)
	nextMs := time.Date(2026, 12, 10, 12, 0, 0, 124000000, time.UTC)
	tzPlus3 := base.In(time.FixedZone("MSK", 3*3600))

	if !sameUploadTimestamp(base, subMs) {
		t.Fatal("timestamps within the same millisecond must match")
	}
	if !sameUploadTimestamp(base, tzPlus3) {
		t.Fatal("same instant in different timezones must match")
	}
	if sameUploadTimestamp(base, nextMs) {
		t.Fatal("timestamps differing by 1ms must not match")
	}
}

type stubDomainExtractor struct {
	gotCtx  bool
	gotData []byte
	text    string
	err     error
}

func (s *stubDomainExtractor) ExtractText(ctx context.Context, data []byte) (string, error) {
	s.gotCtx = ctx != nil
	s.gotData = data
	return s.text, s.err
}

func TestWorker_SubmissionJob_WithDomainTextExtractor(t *testing.T) {
	subID := uuid.New()
	uploadedAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	band := domain.AiBandLow
	conf := domain.AiConfidenceNormal

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ext := &stubDomainExtractor{text: "Текст из domain.TextExtractor"}
	var gotText string

	w := NewWorker(
		&mockDBRepo{
			getSubmissionForAIFn: func(_ context.Context, _ uuid.UUID) (domain.Submission, error) {
				return domain.Submission{ID: subID, StorageRef: "work.docx", UploadedAt: uploadedAt}, nil
			},
			saveSubmissionAIResultFn: func(_ context.Context, _ uuid.UUID, _ time.Time, _ domain.AiReport) (bool, error) {
				cancel()
				return true, nil
			},
		},
		&mockFileRepo{readFn: func(_ context.Context, _ string) ([]byte, error) { return []byte("docx-bytes"), nil }},
		&mockRedisRepo{dequeueFn: singleJobDequeue(domain.AIJob{Kind: domain.AIJobKindSubmission, SubmissionID: &subID, UploadedAt: &uploadedAt})},
		&mockMLClient{analyzeFn: func(_ context.Context, req domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
			gotText = req.Text
			return domain.MLAnalyzeResult{Status: domain.MLAnalyzeStatusOK, ModelVersion: "v1", AiProbability: 0.1, Band: &band, Confidence: &conf}, nil
		}},
		1,
		zap.NewNop(),
		WithDomainTextExtractor(ext),
	)

	if err := w.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if !ext.gotCtx || string(ext.gotData) != "docx-bytes" || gotText != ext.text {
		t.Fatalf("domain extractor not used properly: ctx=%v data=%q mlText=%q", ext.gotCtx, string(ext.gotData), gotText)
	}
}
