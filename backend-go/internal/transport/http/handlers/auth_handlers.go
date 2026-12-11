package handlers

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"backend-go/internal/transport/http/middleware"
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const (
	maxLoginLen              = 128
	maxPasswordLen           = 256
	defaultRefreshCookieName = "refresh_token"
)

func (h *Handler) Login(ctx context.Context, request openapi.LoginRequestObject) (openapi.LoginResponseObject, error) {
	if request.Body == nil {
		return validationError("тело запроса обязательно"), nil
	}
	login := strings.TrimSpace(request.Body.Login)
	if login == "" || utf8.RuneCountInString(request.Body.Login) > maxLoginLen {
		return validationError("логин должен содержать от 1 до 128 символов"), nil
	}
	if strings.TrimSpace(request.Body.Password) == "" || utf8.RuneCountInString(request.Body.Password) > maxPasswordLen {
		return validationError("пароль должен содержать от 1 до 256 символов"), nil
	}

	res, err := h.auth.Login(ctx, login, request.Body.Password)
	if err != nil {
		return h.fail(err), nil
	}
	cookie := h.cookie.refreshCookie(res.RefreshToken, res.RefreshExpiresAt, time.Now())
	return openapi.Login200JSONResponse{
		Body:    toAuthTokenResponse(res),
		Headers: openapi.Login200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (h *Handler) RefreshToken(ctx context.Context, request openapi.RefreshTokenRequestObject) (openapi.RefreshTokenResponseObject, error) {
	token := h.refreshCookieValue(ctx, request.Params.RefreshToken)
	res, err := h.auth.Refresh(ctx, token)
	if err != nil {
		return h.fail(err), nil
	}
	cookie := h.cookie.refreshCookie(res.RefreshToken, res.RefreshExpiresAt, time.Now())
	return openapi.RefreshToken200JSONResponse{
		Body:    toAuthTokenResponse(res),
		Headers: openapi.RefreshToken200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (h *Handler) Logout(ctx context.Context, request openapi.LogoutRequestObject) (openapi.LogoutResponseObject, error) {
	token := h.refreshCookieValue(ctx, request.Params.RefreshToken)
	if err := h.auth.Logout(ctx, token); err != nil {
		return h.fail(err), nil
	}
	cookie := h.cookie.clearCookie()
	return openapi.Logout204Response{Headers: openapi.Logout204ResponseHeaders{SetCookie: &cookie}}, nil
}

// oapi-codegen читает cookie по имени refresh_token из контракта; если COOKIE_NAME переопределён, читаем его из gin.
func (h *Handler) refreshCookieValue(ctx context.Context, fromParam *string) string {
	name := h.cookie.cookieName()
	if name != defaultRefreshCookieName {
		if c, ok := ctx.(*gin.Context); ok {
			v, err := c.Cookie(name)
			if err != nil {
				return ""
			}
			return v
		}
	}
	return deref(fromParam)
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
