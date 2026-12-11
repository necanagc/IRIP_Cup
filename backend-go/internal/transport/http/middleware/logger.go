package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func Logger(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if logger == nil {
			c.Next()
			return
		}

		start := time.Now()
		c.Next()
		latency := time.Since(start)

		httpStatusCode := c.Writer.Status()

		fields := []zap.Field{
			zap.Int("status", httpStatusCode),
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.String("route", c.FullPath()),
			zap.String("query", c.Request.URL.RawQuery),
			zap.String("host", c.Request.Host),
			zap.Duration("latency", latency),
			zap.String("client_ip", c.ClientIP()),
			zap.String("user_agent", c.Request.UserAgent()),
		}

		if len(c.Errors) > 0 {
			fields = append(fields, zap.String("error", c.Errors.String()))
		}

		if c.Request.URL.Path == "/api/v1/health" && httpStatusCode == http.StatusOK {
			logger.Debug("Health check", fields...)
			return
		}

		switch {
		case httpStatusCode >= 500:
			logger.Error("Internal server error", fields...)
		case httpStatusCode >= 400:
			logger.Warn("Client error", fields...)
		case httpStatusCode >= 300:
			logger.Info("Redirect", fields...)
		case httpStatusCode >= 200:
			logger.Info("Success", fields...)
		case httpStatusCode >= 100:
			logger.Debug("Informational", fields...)
		default:
			logger.Error("Network error", fields...)
		}
	}
}
