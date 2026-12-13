package handlers

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"go.uber.org/zap"
)

type errorMapping struct {
	err    error
	status int
	code   openapi.ErrorCode
}

var errorMappings = []errorMapping{
	{domain.ErrValidation, http.StatusBadRequest, openapi.VALIDATIONERROR},
	{domain.ErrInvalidFileFormat, http.StatusBadRequest, openapi.INVALIDFILEFORMAT},
	{domain.ErrInvalidDocx, http.StatusBadRequest, openapi.INVALIDDOCX},
	{domain.ErrBadRequest, http.StatusBadRequest, openapi.BADREQUEST},
	{domain.ErrPayloadTooLarge, http.StatusRequestEntityTooLarge, openapi.PAYLOADTOOLARGE},
	{domain.ErrInvalidCredentials, http.StatusUnauthorized, openapi.INVALIDCREDENTIALS},
	{domain.ErrRefreshTokenInvalid, http.StatusUnauthorized, openapi.REFRESHTOKENINVALID},
	{domain.ErrUnauthorized, http.StatusUnauthorized, openapi.UNAUTHORIZED},
	{domain.ErrDeadlinePassed, http.StatusForbidden, openapi.DEADLINEPASSED},
	{domain.ErrForbidden, http.StatusForbidden, openapi.FORBIDDEN},
	{domain.ErrNotFound, http.StatusNotFound, openapi.NOTFOUND},
	{domain.ErrVersionConflict, http.StatusConflict, openapi.VERSIONCONFLICT},
	{domain.ErrServiceUnavailable, http.StatusServiceUnavailable, openapi.SERVICEUNAVAILABLE},
	{domain.ErrRateLimited, http.StatusTooManyRequests, openapi.BADREQUEST},
}

type errorResponse struct {
	status int
	body   openapi.ErrorResponse
}

func (h *Handler) fail(err error) errorResponse {
	for _, m := range errorMappings {
		if errors.Is(err, m.err) {
			if m.status >= http.StatusInternalServerError && h.logger != nil {
				h.logger.Error("service unavailable", zap.Error(err))
			}
			return errorResponse{
				status: m.status,
				body: openapi.ErrorResponse{
					Code:    m.code,
					Message: clientMessage(err, m.err),
				},
			}
		}
	}
	if h.logger != nil {
		h.logger.Error("request failed", zap.Error(err))
	}
	return errorResponse{
		status: http.StatusInternalServerError,
		body: openapi.ErrorResponse{
			Code:    openapi.INTERNALERROR,
			Message: domain.ErrInternal.Error(),
		},
	}
}

// Оставляем детали сервиса ("<sentinel>: ..."), скрываем внутренние префиксы.
func clientMessage(err, sentinel error) string {
	if msg := err.Error(); strings.HasPrefix(msg, sentinel.Error()) {
		return msg
	}
	return sentinel.Error()
}

func validationError(detail string) errorResponse {
	return errorResponse{
		status: http.StatusBadRequest,
		body: openapi.ErrorResponse{
			Code:    openapi.VALIDATIONERROR,
			Message: domain.ErrValidation.Error() + ": " + detail,
		},
	}
}

func (r errorResponse) write(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(r.status)
	return json.NewEncoder(w).Encode(r.body)
}

func (r errorResponse) VisitGetAdminDashboardStatsResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitLoginResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitLogoutResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitGetCurrentUserResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitRefreshTokenResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitCreateDraftCheckResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitGetDraftCheckResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitListStudentSubmissionsResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitUpsertSubmissionResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitGetMySubmissionResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitGetSubmissionByIdResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitAddSubmissionCommentResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitDownloadSubmissionFileResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r errorResponse) VisitGetCurrentTopicResponse(w http.ResponseWriter) error {
	return r.write(w)
}
