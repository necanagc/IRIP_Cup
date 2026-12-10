package worker

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type mockDBRepo struct {
	domain.DBRepository
	getSubmissionForAIFn     func(ctx context.Context, submissionID uuid.UUID) (domain.Submission, error)
	saveSubmissionAIResultFn func(ctx context.Context, submissionID uuid.UUID, expectedUploadedAt time.Time, report domain.AiReport) (bool, error)
}

func (m *mockDBRepo) GetSubmissionForAI(ctx context.Context, submissionID uuid.UUID) (domain.Submission, error) {
	return m.getSubmissionForAIFn(ctx, submissionID)
}

func (m *mockDBRepo) SaveSubmissionAIResult(ctx context.Context, submissionID uuid.UUID, expectedUploadedAt time.Time, report domain.AiReport) (bool, error) {
	return m.saveSubmissionAIResultFn(ctx, submissionID, expectedUploadedAt, report)
}

type mockFileRepo struct {
	domain.FileRepository
	readFn func(ctx context.Context, storageRef string) ([]byte, error)
}

func (m *mockFileRepo) Read(ctx context.Context, storageRef string) ([]byte, error) {
	return m.readFn(ctx, storageRef)
}

func (m *mockFileRepo) Open(_ context.Context, _ string) (io.ReadCloser, int64, error) {
	return nil, 0, nil
}

type mockRedisRepo struct {
	domain.RedisRepository
	dequeueFn          func(ctx context.Context, timeout time.Duration) (domain.AIJob, error)
	getDraftTextFn     func(ctx context.Context, checkID uuid.UUID) (string, error)
	deleteDraftTextFn  func(ctx context.Context, checkID uuid.UUID) error
	updateDraftCheckFn func(ctx context.Context, checkID uuid.UUID, report domain.AiReport) error
}

func (m *mockRedisRepo) DequeueAIJob(ctx context.Context, timeout time.Duration) (domain.AIJob, error) {
	return m.dequeueFn(ctx, timeout)
}

func (m *mockRedisRepo) GetDraftText(ctx context.Context, checkID uuid.UUID) (string, error) {
	return m.getDraftTextFn(ctx, checkID)
}

func (m *mockRedisRepo) DeleteDraftText(ctx context.Context, checkID uuid.UUID) error {
	return m.deleteDraftTextFn(ctx, checkID)
}

func (m *mockRedisRepo) UpdateDraftCheckAI(ctx context.Context, checkID uuid.UUID, report domain.AiReport) error {
	return m.updateDraftCheckFn(ctx, checkID, report)
}

type mockMLClient struct {
	domain.MLClient
	analyzeFn func(ctx context.Context, req domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error)
}

func (m *mockMLClient) Analyze(ctx context.Context, req domain.MLAnalyzeRequest) (domain.MLAnalyzeResult, error) {
	return m.analyzeFn(ctx, req)
}

func TestWorker_NilDependencies(t *testing.T) {
	w := NewWorker(nil, nil, nil, nil, 2, nil)
	if err := w.Run(context.Background()); !errors.Is(err, errNilDependencies) {
		t.Fatalf("expected errNilDependencies, got %v", err)
	}
}

func TestWorker_SubmissionJob_Success(t *testing.T) {
	subID := uuid.New()
	uploadedAt := time.Date(2026, 12, 10, 12, 0, 0, 123000000, time.UTC)
	band := domain.AiBandReview
	conf := domain.AiConfidenceNormal

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var jobServed atomic.Bool
	var savedReport domain.AiReport
	var savedAt time.Time

	redisRepo := &mockRedisRepo{
		dequeueFn: func(ctx context.Context, _ time.Duration) (domain.AIJob, error) {
			if jobServed.CompareAndSwap(false, true) {
				return domain.AIJob{
					Kind:         domain.AIJobKindSubmission,
					SubmissionID: &subID,
					UploadedAt:   &uploadedAt,
				}, nil
			}
			<-ctx.Done()
			return domain.AIJob{}, ctx.Err()
		},
	}

	dbRepo := &mockDBRepo{
		getSubmissionForAIFn: func(_ context.Context, id uuid.UUID) (domain.Submission, error) {
			if id != subID {
				t.Fatalf("unexpected submission id %s", id)
			}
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
			if req.Language != "ru" {
				t.Fatalf("expected language ru, got %q", req.Language)
			}
			if req.Text != "Извлечённый текст работы" {
				t.Fatalf("unexpected text %q", req.Text)
			}
			return domain.MLAnalyzeResult{
				Status:        domain.MLAnalyzeStatusOK,
				ModelVersion:  "v1.0.0",
				AiProbability: 0.654321,
				Band:          &band,
				Confidence:    &conf,
				Evidence: []domain.FlaggedChunk{
					{StartChar: 0, EndChar: 10, Quote: "Извлечённый", AiProbability: 0.7},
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
			if string(data) != "fake-docx-bytes" {
				t.Fatalf("unexpected file bytes %q", string(data))
			}
			return "Извлечённый текст работы", nil
		}),
	)

	err := w.Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if !savedAt.Equal(uploadedAt) {
		t.Fatalf("expected savedAt %v, got %v", uploadedAt, savedAt)
	}
	if savedReport.Status != domain.MlStatusDone {
		t.Fatalf("expected status done, got %s", savedReport.Status)
	}
	if savedReport.AiProbabilityScore == nil || *savedReport.AiProbabilityScore != 0.6543 {
		t.Fatalf("expected rounded score 0.6543, got %v", savedReport.AiProbabilityScore)
	}
	if len(savedReport.FlaggedChunks) != 1 {
		t.Fatalf("expected 1 flagged chunk, got %d", len(savedReport.FlaggedChunks))
	}
}

func TestWorker_SubmissionJob_StaleSkipped(t *testing.T) {
	subID := uuid.New()
	oldUploadedAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	newUploadedAt := oldUploadedAt.Add(5 * time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var jobServed atomic.Bool
	var fileReadCalled atomic.Bool

	redisRepo := &mockRedisRepo{
		dequeueFn: func(ctx context.Context, _ time.Duration) (domain.AIJob, error) {
			if jobServed.CompareAndSwap(false, true) {
				return domain.AIJob{
					Kind:         domain.AIJobKindSubmission,
					SubmissionID: &subID,
					UploadedAt:   &oldUploadedAt,
				}, nil
			}
			<-ctx.Done()
			return domain.AIJob{}, ctx.Err()
		},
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
			t.Fatal("SaveSubmissionAIResult must not be called for stale job")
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
}

func TestWorker_SubmissionJob_ExtractorError(t *testing.T) {
	subID := uuid.New()
	uploadedAt := time.Now().UTC()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var jobServed atomic.Bool
	var savedReport domain.AiReport

	redisRepo := &mockRedisRepo{
		dequeueFn: func(ctx context.Context, _ time.Duration) (domain.AIJob, error) {
			if jobServed.CompareAndSwap(false, true) {
				return domain.AIJob{
					Kind:         domain.AIJobKindSubmission,
					SubmissionID: &subID,
					UploadedAt:   &uploadedAt,
				}, nil
			}
			<-ctx.Done()
			return domain.AIJob{}, ctx.Err()
		},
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
			t.Fatal("ML Analyze must not be called when text extraction fails")
			return domain.MLAnalyzeResult{}, nil
		},
	}

	w := NewWorker(dbRepo, fileRepo, redisRepo, mlClient, 1, zap.NewNop())
	_ = w.Run(ctx)

	if savedReport.Status != domain.MlStatusFailed {
		t.Fatalf("expected failed status, got %s", savedReport.Status)
	}
}

func TestWorker_DraftJob_SuccessAndDeletesText(t *testing.T) {
	checkID := uuid.New()
	band := domain.AiBandLow
	conf := domain.AiConfidenceNormal

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var jobServed atomic.Bool
	var textDeleted atomic.Bool
	var updatedReport domain.AiReport

	redisRepo := &mockRedisRepo{
		dequeueFn: func(ctx context.Context, _ time.Duration) (domain.AIJob, error) {
			if jobServed.CompareAndSwap(false, true) {
				return domain.AIJob{
					Kind:         domain.AIJobKindDraft,
					DraftCheckID: &checkID,
				}, nil
			}
			<-ctx.Done()
			return domain.AIJob{}, ctx.Err()
		},
		getDraftTextFn: func(_ context.Context, id uuid.UUID) (string, error) {
			if id != checkID {
				t.Fatalf("unexpected checkID %s", id)
			}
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

		report := w.analyzeToReport(context.Background(), "req-1", "text", zap.NewNop())
		if report.Status != domain.MlStatusDone {
			t.Fatalf("expected done, got %s", report.Status)
		}
		if attempts.Load() != 2 {
			t.Fatalf("expected 2 attempts, got %d", attempts.Load())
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

		report := w.analyzeToReport(context.Background(), "req-2", "text", zap.NewNop())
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

		report := w.analyzeToReport(context.Background(), "req-3", "text", zap.NewNop())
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

	t.Run("malformed OK without band -> failed", func(t *testing.T) {
		conf := domain.AiConfidenceNormal
		report := mapAnalyzeResultToReport(domain.MLAnalyzeResult{
			Status:        domain.MLAnalyzeStatusOK,
			ModelVersion:  "v1",
			AiProbability: 0.5,
			Confidence:    &conf,
		}, nil)
		if report.Status != domain.MlStatusFailed {
			t.Fatalf("expected failed for malformed OK, got %s", report.Status)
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

	var processed atomic.Int32
	var panickedOnce atomic.Bool
	var mu sync.Mutex
	seen := make(map[uuid.UUID]struct{})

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
			return nil
		},
		updateDraftCheckFn: func(_ context.Context, id uuid.UUID, _ domain.AiReport) error {
			mu.Lock()
			seen[id] = struct{}{}
			mu.Unlock()
			if processed.Add(1) == totalJobs-1 {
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
	if processed.Load() != totalJobs-1 {
		t.Fatalf("expected %d processed jobs after 1 panic, got %d", totalJobs-1, processed.Load())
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
