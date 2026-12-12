package handlers

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"backend-go/internal/transport/http/middleware"
	"context"
	"strings"
)

const modeFieldName = "mode"

func (h *Handler) CreateDraftCheck(ctx context.Context, request openapi.CreateDraftCheckRequestObject) (openapi.CreateDraftCheckResponseObject, error) {
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return h.fail(domain.ErrUnauthorized), nil
	}
	form, err := readUploadForm(request.Body, h.maxUploadBytes, modeFieldName)
	if err != nil {
		return h.fail(err), nil
	}
	check, err := h.submissions.CreateDraftCheck(ctx, actor, domain.DraftCheckInput{
		Mode:     domain.DraftCheckMode(strings.TrimSpace(form.fields[modeFieldName])),
		FileName: form.fileName,
		Data:     form.data,
	})
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.CreateDraftCheck200JSONResponse(toDraftCheck(check)), nil
}

func (h *Handler) GetDraftCheck(ctx context.Context, request openapi.GetDraftCheckRequestObject) (openapi.GetDraftCheckResponseObject, error) {
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return h.fail(domain.ErrUnauthorized), nil
	}
	check, err := h.submissions.GetDraftCheck(ctx, actor, request.CheckId)
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.GetDraftCheck200JSONResponse(toDraftCheck(check)), nil
}
