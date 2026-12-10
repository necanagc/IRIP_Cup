package http

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"backend-go/internal/transport/http/middleware"
	"context"
	"strings"
	"unicode/utf8"
)

const (
	maxLoginLen    = 128
	maxPasswordLen = 1024 // ограничение защищает Argon2id от заведомо огромных входов
)

func (h *Handler) Login(ctx context.Context, request openapi.LoginRequestObject) (openapi.LoginResponseObject, error) {
	if request.Body == nil {
		return validationError("тело запроса обязательно"), nil
	}
	login := strings.TrimSpace(request.Body.Login)
	if login == "" || utf8.RuneCountInString(login) > maxLoginLen {
		return validationError("логин должен содержать от 1 до 128 символов"), nil
	}
	if request.Body.Password == "" || len(request.Body.Password) > maxPasswordLen {
		return validationError("некорректная длина пароля"), nil
	}

	res, err := h.auth.Login(ctx, login, request.Body.Password)
	if err != nil {
		return h.fail(err), nil
	}
	cookie := h.cookie.refreshCookie(res.RefreshToken, res.RefreshExpiresAt, h.now())
	return openapi.Login200JSONResponse{
		Body:    toAuthTokenResponse(res),
		Headers: openapi.Login200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (h *Handler) RefreshToken(ctx context.Context, request openapi.RefreshTokenRequestObject) (openapi.RefreshTokenResponseObject, error) {
	res, err := h.auth.Refresh(ctx, deref(request.Params.RefreshToken))
	if err != nil {
		return h.fail(err), nil
	}
	cookie := h.cookie.refreshCookie(res.RefreshToken, res.RefreshExpiresAt, h.now())
	return openapi.RefreshToken200JSONResponse{
		Body:    toAuthTokenResponse(res),
		Headers: openapi.RefreshToken200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (h *Handler) Logout(ctx context.Context, request openapi.LogoutRequestObject) (openapi.LogoutResponseObject, error) {
	if err := h.auth.Logout(ctx, deref(request.Params.RefreshToken)); err != nil {
		return h.fail(err), nil
	}
	cookie := h.cookie.clearCookie()
	return openapi.Logout204Response{Headers: openapi.Logout204ResponseHeaders{SetCookie: &cookie}}, nil
}

func (h *Handler) GetCurrentUser(ctx context.Context, _ openapi.GetCurrentUserRequestObject) (openapi.GetCurrentUserResponseObject, error) {
	actor, ok := middleware.ActorFromContext(ctx)
	if !ok {
		return h.fail(domain.ErrUnauthorized), nil
	}
	user, err := h.auth.GetCurrentUser(ctx, actor.UserID)
	if err != nil {
		return h.fail(err), nil
	}
	return openapi.GetCurrentUser200JSONResponse(toUser(user)), nil
}
