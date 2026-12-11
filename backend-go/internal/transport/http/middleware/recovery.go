package middleware

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"io"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func Recovery(logger *zap.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, err any) {
		if logger != nil {
			logger.Error(
				"panic recovered",
				zap.String("method", c.Request.Method),
				zap.String("path", c.Request.URL.Path),
				zap.String("route", c.FullPath()),
				zap.String("query", c.Request.URL.RawQuery),
				zap.String("host", c.Request.Host),
				zap.String("client_ip", c.ClientIP()),
				zap.String("user_agent", c.Request.UserAgent()),
				zap.Any("error", err),
				zap.ByteString("stack", debug.Stack()),
			)
		}

		c.AbortWithStatusJSON(http.StatusInternalServerError, openapi.ErrorResponse{
			Code:    openapi.INTERNALERROR,
			Message: domain.ErrInternal.Error(),
		})
	})
}
