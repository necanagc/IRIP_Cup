package handlers

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"context"
	"errors"

	"go.uber.org/zap"
)

type HandlerParams struct {
	Auth           domain.AuthService
	Submissions    domain.SubmissionService
	Management     domain.ManagementService
	Cookie         CookieSettings
	MaxUploadBytes int64
	Logger         *zap.Logger
}

type Handler struct {
	auth           domain.AuthService
	submissions    domain.SubmissionService
	management     domain.ManagementService
	cookie         CookieSettings
	maxUploadBytes int64
	logger         *zap.Logger
}

var _ openapi.StrictServerInterface = (*Handler)(nil)

func NewHandler(p HandlerParams) *Handler {
	return &Handler{
		auth:           p.Auth,
		submissions:    p.Submissions,
		management:     p.Management,
		cookie:         p.Cookie,
		maxUploadBytes: p.MaxUploadBytes,
		logger:         p.Logger,
	}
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
