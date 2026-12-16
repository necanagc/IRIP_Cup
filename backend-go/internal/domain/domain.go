package domain

import (
	"context"
	"io"
	"time"

	"github.com/google/uuid"
)

const DefaultGostProfileCode = "gost_7_32_base"

var (
	DefaultGostProfileID = uuid.MustParse("00000000-0000-0000-0000-000000000732")
	DefaultTopicID       = uuid.MustParse("00000000-0000-0000-0000-000000000001")
)

type UserRole string

const (
	RoleStudent UserRole = "student"
	RoleTeacher UserRole = "teacher"
	RoleAdmin   UserRole = "admin"
)

type FileFormat string

const (
	FileFormatDocx FileFormat = "docx"
)

type SubmissionStatus string

const (
	SubmissionStatusPending   SubmissionStatus = "pending"
	SubmissionStatusChecked   SubmissionStatus = "checked"
	SubmissionStatusEvaluated SubmissionStatus = "evaluated"
)

type DisplaySubmissionStatus string

const (
	DisplayStatusNotSubmitted DisplaySubmissionStatus = "not_submitted"
	DisplayStatusUngraded     DisplaySubmissionStatus = "ungraded"
	DisplayStatusEvaluated    DisplaySubmissionStatus = "evaluated"
)

type GostStatus string

const (
	GostStatusPassed   GostStatus = "passed"
	GostStatusWarnings GostStatus = "warnings"
	GostStatusFailed   GostStatus = "failed"
)

type IssueSeverity string

const (
	SeverityError   IssueSeverity = "error"
	SeverityWarning IssueSeverity = "warning"
)

type MlStatus string

const (
	MlStatusQueued      MlStatus = "queued"
	MlStatusDone        MlStatus = "done"
	MlStatusFailed      MlStatus = "failed"
	MlStatusUnavailable MlStatus = "unavailable"
)

type AiBand string

const (
	AiBandLow    AiBand = "low"
	AiBandReview AiBand = "review"
	AiBandHigh   AiBand = "high"
)

type AiConfidence string

const (
	AiConfidenceLow    AiConfidence = "low"
	AiConfidenceNormal AiConfidence = "normal"
)

type DraftCheckMode string

const (
	DraftModeGostOnly  DraftCheckMode = "gost_only"
	DraftModeAiOnly    DraftCheckMode = "ai_only"
	DraftModeGostAndAi DraftCheckMode = "gost_and_ai"
)

type AIJobKind string

const (
	AIJobKindSubmission AIJobKind = "submission"
	AIJobKindDraft      AIJobKind = "draft"
)

type MLAnalyzeStatus string

const (
	MLAnalyzeStatusOK               MLAnalyzeStatus = "OK"
	MLAnalyzeStatusInsufficientText MLAnalyzeStatus = "INSUFFICIENT_TEXT"
	MLAnalyzeStatusInvalidArgument  MLAnalyzeStatus = "INVALID_ARGUMENT"
	MLAnalyzeStatusModelUnavailable MLAnalyzeStatus = "MODEL_UNAVAILABLE"
	MLAnalyzeStatusInternal         MLAnalyzeStatus = "INTERNAL"
)

type Actor struct {
	UserID uuid.UUID
	Role   UserRole
}

type User struct {
	ID           uuid.UUID
	Login        string
	PasswordHash string
	Role         UserRole
	DisplayName  string
	GroupName    *string
	CreatedAt    time.Time
}

type StudentSummary struct {
	ID          uuid.UUID
	DisplayName string
	GroupName   string
}

type RefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

type AuthResult struct {
	AccessToken      string
	ExpiresIn        int64
	RefreshToken     string
	RefreshExpiresAt time.Time
	User             User
}

type GostProfile struct {
	ID         uuid.UUID
	Code       string
	Name       string
	Department string
	YAMLRules  string
	UpdatedAt  time.Time
}

type Topic struct {
	ID            uuid.UUID
	Title         string
	GostProfileID uuid.UUID
	GostProfile   GostProfile
	DeadlineAt    time.Time
	CreatedAt     time.Time
}

type GostIssue struct {
	RuleCode       string        `json:"rule_code"`
	Severity       IssueSeverity `json:"severity"`
	Message        string        `json:"message"`
	Chapter        *string       `json:"chapter"`
	Quote          *string       `json:"quote"`
	Expected       *string       `json:"expected,omitempty"`
	Actual         *string       `json:"actual,omitempty"`
	ParagraphIndex *int          `json:"paragraph_index,omitempty"`
}

type GostReport struct {
	Status        GostStatus  `json:"status"`
	ErrorsCount   int         `json:"errors_count"`
	WarningsCount int         `json:"warnings_count"`
	Issues        []GostIssue `json:"issues"`
}

type FlaggedChunk struct {
	StartChar     int     `json:"start_char"`
	EndChar       int     `json:"end_char"`
	Quote         string  `json:"quote"`
	AiProbability float64 `json:"ai_probability"`
}

type AiReport struct {
	Status             MlStatus       `json:"status"`
	AiProbabilityScore *float64       `json:"ai_probability_score"`
	Band               *AiBand        `json:"band,omitempty"`
	Confidence         *AiConfidence  `json:"confidence,omitempty"`
	ModelVersion       *string        `json:"model_version,omitempty"`
	FlaggedChunks      []FlaggedChunk `json:"flagged_chunks"`
	Message            *string        `json:"message,omitempty"`
}

type Submission struct {
	ID          uuid.UUID
	StudentID   uuid.UUID
	TopicID     uuid.UUID
	FileName    string
	FileFormat  FileFormat
	StorageRef  string
	Status      SubmissionStatus
	UploadCount int
	UploadedAt  time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CheckReport struct {
	ID           uuid.UUID
	SubmissionID uuid.UUID
	Gost         GostReport
	AI           AiReport
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type TeacherComment struct {
	ID                   uuid.UUID
	SubmissionID         uuid.UUID
	TeacherID            uuid.UUID
	TeacherDisplayName   string
	CommentText          string
	SubmissionUploadedAt time.Time
	CreatedAt            time.Time
}

type SubmissionDetail struct {
	Submission Submission
	Student    StudentSummary
	Report     CheckReport
	Comments   []TeacherComment
}

type StudentSubmissionItem struct {
	StudentID          uuid.UUID
	StudentDisplayName string
	StudentGroupName   string
	SubmissionID       *uuid.UUID
	SubmissionStatus   *SubmissionStatus
	FileName           *string
	UploadCount        int
	UploadedAt         *time.Time
	GostStatus         *GostStatus
	MlStatus           *MlStatus
	AiProbabilityScore *float64
}

type StudentSubmissionList struct {
	Topic Topic
	Items []StudentSubmissionItem
}

type SubmissionFilter struct {
	GroupName     *string
	DisplayStatus *DisplaySubmissionStatus
}

type UpsertSubmissionInput struct {
	FileName string
	Data     []byte
}

type UpsertSubmissionResult struct {
	Submission         Submission
	Report             CheckReport
	ReplacedStorageRef *string
}

type SubmissionFile struct {
	FileName string
	Size     int64
	Content  io.ReadCloser
}

type AddCommentInput struct {
	SubmissionID         uuid.UUID
	CommentText          string
	SubmissionUploadedAt time.Time
}

type DraftCheckInput struct {
	Mode     DraftCheckMode
	FileName string
	Data     []byte
}

type DraftCheck struct {
	ID          uuid.UUID      `json:"id"`
	OwnerUserID uuid.UUID      `json:"owner_user_id"`
	Mode        DraftCheckMode `json:"mode"`
	FileName    string         `json:"file_name"`
	GostReport  *GostReport    `json:"gost_report,omitempty"`
	AiReport    *AiReport      `json:"ai_report,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	ExpiresAt   *time.Time     `json:"expires_at"`
}

type AIJob struct {
	Kind         AIJobKind  `json:"kind"`
	SubmissionID *uuid.UUID `json:"submission_id,omitempty"`
	UploadedAt   *time.Time `json:"uploaded_at,omitempty"`
	DraftCheckID *uuid.UUID `json:"draft_check_id,omitempty"`
}

type MetricsSummary struct {
	TotalStudents     int
	SubmittedCount    int
	EvaluatedCount    int
	GostPassedCount   int
	AiCheckedCount    int
	SubmittedPercent  *float64
	GostPassedPercent *float64
	AverageAiPercent  *float64
}

type GroupStats struct {
	GroupName string
	Metrics   MetricsSummary
}

type AdminDashboardStats struct {
	TopicID    uuid.UUID
	TopicTitle string
	DeadlineAt time.Time
	Overall    MetricsSummary
	Groups     []GroupStats
}

type MLAnalyzeRequest struct {
	RequestID    string
	Text         string
	Language     string
	ModelVersion string
}

type MLAnalyzeResult struct {
	Status            MLAnalyzeStatus
	ModelVersion      string
	AiProbability     float64
	Band              *AiBand
	Confidence        *AiConfidence
	AnalyzedChars     uint32
	AnalyzedFragments uint32
	InferenceMs       uint64
	Evidence          []FlaggedChunk
	Message           string
}

type MLHealth struct {
	Ready        bool
	ModelVersion string
}

type DBRepository interface {
	Ping(ctx context.Context) error

	GetUserByLogin(ctx context.Context, login string) (User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (User, error)
	CreateRefreshToken(ctx context.Context, token RefreshToken) error
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (RefreshToken, error)
	RotateRefreshToken(ctx context.Context, oldTokenHash string, newToken RefreshToken) error
	RevokeRefreshToken(ctx context.Context, tokenHash string) error

	UpsertGostProfile(ctx context.Context, profile GostProfile) error
	GetCurrentTopic(ctx context.Context) (Topic, error)

	UpsertSubmissionWithReport(ctx context.Context, sub Submission, report CheckReport) (UpsertSubmissionResult, error)
	GetSubmissionByStudentAndTopic(ctx context.Context, studentID, topicID uuid.UUID) (SubmissionDetail, error)
	GetSubmissionByID(ctx context.Context, submissionID uuid.UUID) (SubmissionDetail, error)
	ListStudentSubmissions(ctx context.Context, topicID uuid.UUID, filter SubmissionFilter) ([]StudentSubmissionItem, error)
	AddTeacherComment(ctx context.Context, comment TeacherComment) (TeacherComment, error)

	GetSubmissionForAI(ctx context.Context, submissionID uuid.UUID) (Submission, error)
	SaveSubmissionAIResult(ctx context.Context, submissionID uuid.UUID, expectedUploadedAt time.Time, report AiReport) (bool, error)

	GetAdminDashboardStats(ctx context.Context, topicID uuid.UUID) (AdminDashboardStats, error)
}

type FileRepository interface {
	Save(ctx context.Context, storageRef string, data []byte) error
	Read(ctx context.Context, storageRef string) ([]byte, error)
	Open(ctx context.Context, storageRef string) (io.ReadCloser, int64, error)
	Delete(ctx context.Context, storageRef string) error
}

type RedisRepository interface {
	AllowDraftCheck(ctx context.Context, userID uuid.UUID, limit int64, window time.Duration) (bool, error)
	SaveDraftCheck(ctx context.Context, check DraftCheck, ttl time.Duration) error
	GetDraftCheck(ctx context.Context, checkID uuid.UUID) (DraftCheck, error)
	UpdateDraftCheckAI(ctx context.Context, checkID uuid.UUID, report AiReport) error
	SaveDraftText(ctx context.Context, checkID uuid.UUID, text string, ttl time.Duration) error
	GetDraftText(ctx context.Context, checkID uuid.UUID) (string, error)
	DeleteDraftText(ctx context.Context, checkID uuid.UUID) error
	EnqueueAIJob(ctx context.Context, job AIJob) error
	DequeueAIJob(ctx context.Context, timeout time.Duration) (AIJob, error)
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encodedHash string) (bool, error)
}

type TokenManager interface {
	GenerateAccessToken(actor Actor) (token string, expiresInSec int64, err error)
	ParseAccessToken(token string) (Actor, error)
	GenerateRefreshToken() (rawToken, tokenHash string, err error)
	HashRefreshToken(rawToken string) string
}

type MLClient interface {
	Analyze(ctx context.Context, req MLAnalyzeRequest) (MLAnalyzeResult, error)
	Health(ctx context.Context) (MLHealth, error)
}

type AuthService interface {
	Login(ctx context.Context, login, password string) (AuthResult, error)
	Refresh(ctx context.Context, rawRefreshToken string) (AuthResult, error)
	Logout(ctx context.Context, rawRefreshToken string) error
	GetCurrentUser(ctx context.Context, userID uuid.UUID) (User, error)
}

type SubmissionService interface {
	CreateDraftCheck(ctx context.Context, actor Actor, input DraftCheckInput) (DraftCheck, error)
	GetDraftCheck(ctx context.Context, actor Actor, checkID uuid.UUID) (DraftCheck, error)
	UpsertSubmission(ctx context.Context, actor Actor, input UpsertSubmissionInput) (SubmissionDetail, error)
	GetMySubmission(ctx context.Context, actor Actor) (SubmissionDetail, error)
	GetSubmissionByID(ctx context.Context, actor Actor, submissionID uuid.UUID) (SubmissionDetail, error)
	DownloadSubmissionFile(ctx context.Context, actor Actor, submissionID uuid.UUID) (SubmissionFile, error)
	ListStudentSubmissions(ctx context.Context, filter SubmissionFilter) (StudentSubmissionList, error)
	AddSubmissionComment(ctx context.Context, actor Actor, input AddCommentInput) (TeacherComment, error)
}

type ManagementService interface {
	Health(ctx context.Context) error
	GetCurrentTopic(ctx context.Context) (Topic, error)
	GetAdminDashboardStats(ctx context.Context) (AdminDashboardStats, error)
}
