package handlers

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"backend-go/internal/transport/http/middleware"
	"context"
	"mime"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	downloadCacheControl = "private, no-store"
	maxGroupNameLen      = 64
)

func (h *Handler) UpsertSubmission(ctx context.Context, request openapi.UpsertSubmissionRequestObject) (openapi.UpsertSubmissionResponseObject, error) {
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return h.fail(domain.ErrUnauthorized), nil
	}
	form, err := readUploadForm(request.Body, h.maxUploadBytes)
	if err != nil {
		return h.fail(err), nil
	}
	detail, err := h.submissions.UpsertSubmission(ctx, actor, domain.UpsertSubmissionInput{
		FileName: form.fileName,
		Data:     form.data,
	})
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.UpsertSubmission200JSONResponse(toSubmissionDetail(detail)), nil
}

func (h *Handler) GetMySubmission(ctx context.Context, _ openapi.GetMySubmissionRequestObject) (openapi.GetMySubmissionResponseObject, error) {
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return h.fail(domain.ErrUnauthorized), nil
	}
	detail, err := h.submissions.GetMySubmission(ctx, actor)
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.GetMySubmission200JSONResponse(toSubmissionDetail(detail)), nil
}

func (h *Handler) GetSubmissionById(ctx context.Context, request openapi.GetSubmissionByIdRequestObject) (openapi.GetSubmissionByIdResponseObject, error) {
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return h.fail(domain.ErrUnauthorized), nil
	}
	detail, err := h.submissions.GetSubmissionByID(ctx, actor, request.SubmissionId)
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.GetSubmissionById200JSONResponse(toSubmissionDetail(detail)), nil
}

func (h *Handler) DownloadSubmissionFile(ctx context.Context, request openapi.DownloadSubmissionFileRequestObject) (openapi.DownloadSubmissionFileResponseObject, error) {
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return h.fail(domain.ErrUnauthorized), nil
	}
	file, err := h.submissions.DownloadSubmissionFile(ctx, actor, request.SubmissionId)
	if err != nil {
		return h.fail(err), nil
	}
	// Сгенерированный ответ сам закрывает Body после отправки.
	disposition := contentDisposition(file.FileName)
	cacheControl := downloadCacheControl
	return openapi.DownloadSubmissionFile200ApplicationvndOpenxmlformatsOfficedocumentWordprocessingmlDocumentResponse{
		Body:          file.Content,
		ContentLength: file.Size,
		Headers: openapi.DownloadSubmissionFile200ResponseHeaders{
			CacheControl:       &cacheControl,
			ContentDisposition: &disposition,
		},
	}, nil
}

func (h *Handler) ListStudentSubmissions(ctx context.Context, request openapi.ListStudentSubmissionsRequestObject) (openapi.ListStudentSubmissionsResponseObject, error) {
	var filter domain.SubmissionFilter
	if request.Params.GroupName != nil {
		rawGroup := *request.Params.GroupName
		if !utf8.ValidString(rawGroup) || utf8.RuneCountInString(rawGroup) > maxGroupNameLen {
			return validationError("некорректное название группы"), nil
		}
		if g := strings.TrimSpace(rawGroup); g != "" {
			filter.GroupName = &g
		}
	}
	if s := request.Params.DisplayStatus; s != nil {
		if !s.Valid() {
			return validationError("неизвестный display_status"), nil
		}
		status := domain.DisplaySubmissionStatus(*s)
		filter.DisplayStatus = &status
	}

	list, err := h.submissions.ListStudentSubmissions(ctx, filter)
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.ListStudentSubmissions200JSONResponse(toStudentSubmissionList(list, time.Now())), nil
}

func (h *Handler) AddSubmissionComment(ctx context.Context, request openapi.AddSubmissionCommentRequestObject) (openapi.AddSubmissionCommentResponseObject, error) {
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return h.fail(domain.ErrUnauthorized), nil
	}
	if request.Body == nil {
		return validationError("тело запроса обязательно"), nil
	}
	if request.Body.SubmissionUploadedAt.IsZero() {
		return validationError("поле submission_uploaded_at обязательно"), nil
	}
	comment, err := h.submissions.AddSubmissionComment(ctx, actor, domain.AddCommentInput{
		SubmissionID:         request.SubmissionId,
		CommentText:          request.Body.CommentText,
		SubmissionUploadedAt: request.Body.SubmissionUploadedAt,
	})
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.AddSubmissionComment201JSONResponse(toTeacherComment(comment, comment.SubmissionUploadedAt)), nil
}

func contentDisposition(fileName string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": fileName}); v != "" {
		return v
	}
	return "attachment"
}
