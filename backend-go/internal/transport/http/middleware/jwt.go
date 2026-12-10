package middleware

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"backend-go/internal/security"
	"context"
	"crypto/rsa"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// actorKey — ключ gin-контекста. Строковый, чтобы ctx.Value в обработчиках strict-сервера
// (им передаётся *gin.Context) находил значение через c.Get.
const actorKey = "auth.actor"

// ActorFromContext возвращает аутентифицированного пользователя запроса.
func ActorFromContext(ctx context.Context) (domain.Actor, bool) {
	actor, ok := ctx.Value(actorKey).(domain.Actor)
	return actor, ok
}

// Authenticate проверяет access JWT (Authorization: Bearer) для операций, которым он нужен
// по контракту, и кладёт domain.Actor в контекст. Маршрут без политики отклоняется.
func Authenticate(policy AccessPolicy, publicKey *rsa.PublicKey) gin.HandlerFunc {
	return func(c *gin.Context) {
		route := c.FullPath()
		if route == "" { // маршрут не найден — ответит gin (404/405)
			c.Next()
			return
		}
		access, ok := policy.Lookup(c.Request.Method, route)
		if !ok {
			abort(c, http.StatusForbidden, openapi.FORBIDDEN, domain.ErrForbidden)
			return
		}
		if !access.RequireBearer {
			c.Next()
			return
		}

		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			abort(c, http.StatusUnauthorized, openapi.UNAUTHORIZED, domain.ErrUnauthorized)
			return
		}
		actor, err := security.ParseAccessToken(publicKey, token)
		if err != nil {
			abort(c, http.StatusUnauthorized, openapi.UNAUTHORIZED, domain.ErrUnauthorized)
			return
		}
		c.Set(actorKey, actor)
		c.Next()
	}
}

func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

func abort(c *gin.Context, status int, code openapi.ErrorCode, err error) {
	c.AbortWithStatusJSON(status, openapi.ErrorResponse{Code: code, Message: err.Error()})
}
