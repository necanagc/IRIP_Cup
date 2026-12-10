package middleware

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
)

// Authorize проверяет роль пользователя по x-roles операции (после Authenticate).
// Владение конкретным объектом проверяет сервисный слой.
func Authorize(policy AccessPolicy) gin.HandlerFunc {
	return func(c *gin.Context) {
		access, ok := policy.Lookup(c.Request.Method, c.FullPath())
		if !ok || len(access.Roles) == 0 {
			c.Next()
			return
		}
		actor, ok := ActorFromContext(c)
		if !ok {
			abort(c, http.StatusUnauthorized, openapi.UNAUTHORIZED, domain.ErrUnauthorized)
			return
		}
		if !slices.Contains(access.Roles, actor.Role) {
			abort(c, http.StatusForbidden, openapi.FORBIDDEN, domain.ErrForbidden)
			return
		}
		c.Next()
	}
}
