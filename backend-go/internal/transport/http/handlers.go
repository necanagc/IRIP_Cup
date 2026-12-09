package http

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"context"
	"errors"

	"go.uber.org/zap"
)

type Handler struct {
	auth        domain.AuthService
	submissions domain.SubmissionService
	management  domain.ManagementService
	logger      *zap.Logger
}

var _ openapi.StrictServerInterface = (*Handler)(nil)

func NewHandler(
	auth domain.AuthService,
	submissions domain.SubmissionService,
	management domain.ManagementService,
	logger *zap.Logger,
) *Handler {
	return &Handler{
		auth:        auth,
		submissions: submissions,
		management:  management,
		logger:      logger,
	}
}

func (h *Handler) GetAdminDashboardStats(ctx context.Context, request openapi.GetAdminDashboardStatsRequestObject) (openapi.GetAdminDashboardStatsResponseObject, error) {
	return nil, nil
}

func (h *Handler) Login(ctx context.Context, request openapi.LoginRequestObject) (openapi.LoginResponseObject, error) {
	return nil, nil
}

func (h *Handler) Logout(ctx context.Context, request openapi.LogoutRequestObject) (openapi.LogoutResponseObject, error) {
	return nil, nil
}

func (h *Handler) GetCurrentUser(ctx context.Context, request openapi.GetCurrentUserRequestObject) (openapi.GetCurrentUserResponseObject, error) {
	return nil, nil
}

func (h *Handler) RefreshToken(ctx context.Context, request openapi.RefreshTokenRequestObject) (openapi.RefreshTokenResponseObject, error) {
	return nil, nil
}

func (h *Handler) CreateDraftCheck(ctx context.Context, request openapi.CreateDraftCheckRequestObject) (openapi.CreateDraftCheckResponseObject, error) {
	return nil, nil
}

func (h *Handler) GetDraftCheck(ctx context.Context, request openapi.GetDraftCheckRequestObject) (openapi.GetDraftCheckResponseObject, error) {
	return nil, nil
}

func (h *Handler) GetHealth(ctx context.Context, _ openapi.GetHealthRequestObject) (openapi.GetHealthResponseObject, error) {
	if err := h.management.Health(ctx); err != nil {
		if errors.Is(err, domain.ErrServiceUnavailable) {
			return openapi.GetHealth503JSONResponse{
				ServiceUnavailableJSONResponse: openapi.ServiceUnavailableJSONResponse{
					Code:    openapi.SERVICEUNAVAILABLE,
					Message: err.Error(),
				},
			}, nil
		}
		return openapi.GetHealth500JSONResponse{
			InternalErrorJSONResponse: openapi.InternalErrorJSONResponse{
				Code:    openapi.INTERNALERROR,
				Message: domain.ErrInternal.Error(),
			},
		}, nil
	}

	return openapi.GetHealth200JSONResponse{Status: openapi.Ok}, nil
}

func (h *Handler) ListStudentSubmissions(ctx context.Context, request openapi.ListStudentSubmissionsRequestObject) (openapi.ListStudentSubmissionsResponseObject, error) {
	return nil, nil
}

func (h *Handler) UpsertSubmission(ctx context.Context, request openapi.UpsertSubmissionRequestObject) (openapi.UpsertSubmissionResponseObject, error) {
	return nil, nil
}

func (h *Handler) GetMySubmission(ctx context.Context, request openapi.GetMySubmissionRequestObject) (openapi.GetMySubmissionResponseObject, error) {
	return nil, nil
}

func (h *Handler) GetSubmissionById(ctx context.Context, request openapi.GetSubmissionByIdRequestObject) (openapi.GetSubmissionByIdResponseObject, error) {
	return nil, nil
}

func (h *Handler) AddSubmissionComment(ctx context.Context, request openapi.AddSubmissionCommentRequestObject) (openapi.AddSubmissionCommentResponseObject, error) {
	return nil, nil
}

func (h *Handler) DownloadSubmissionFile(ctx context.Context, request openapi.DownloadSubmissionFileRequestObject) (openapi.DownloadSubmissionFileResponseObject, error) {
	return nil, nil
}

func (h *Handler) GetCurrentTopic(ctx context.Context, request openapi.GetCurrentTopicRequestObject) (openapi.GetCurrentTopicResponseObject, error) {
	return nil, nil
}
