package middleware

import (
	"net/http"
	"sync"
	"time"

	"backend-go/internal/gen/openapi"

	"github.com/gin-gonic/gin"
)

type rateWindow struct {
	started time.Time
	count   int
}
type ipLimiter struct {
	mu      sync.Mutex
	entries map[string]rateWindow
	limit   int
	window  time.Duration
}

func LoginRateLimit(limit int, window time.Duration) gin.HandlerFunc {
	l := &ipLimiter{entries: make(map[string]rateWindow), limit: limit, window: window}
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodPost || c.FullPath() != "/api/v1/auth/login" {
			c.Next()
			return
		}
		if !l.allow(c.ClientIP()) {
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, openapi.ErrorResponse{Code: openapi.BADREQUEST, Message: "слишком много попыток входа"})
			return
		}
		c.Next()
	}
}

func (l *ipLimiter) allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) > 4096 {
		for key, w := range l.entries {
			if now.Sub(w.started) >= l.window {
				delete(l.entries, key)
			}
		}
		if len(l.entries) > 4096 {
			return false
		}
	}
	w := l.entries[ip]
	if now.Sub(w.started) >= l.window {
		w = rateWindow{started: now}
	}
	if w.count >= l.limit {
		l.entries[ip] = w
		return false
	}
	w.count++
	l.entries[ip] = w
	return true
}
