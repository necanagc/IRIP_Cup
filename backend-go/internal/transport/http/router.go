package http

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"backend-go/internal/transport/http/middleware"
	"crypto/rsa"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type RouterParams struct {
	Handler        openapi.StrictServerInterface
	Logger         *zap.Logger
	PublicKey      *rsa.PublicKey
	AllowedOrigins []string
}

func NewRouter(cfg RouterParams) (*gin.Engine, error) {
	spec, err := openapi.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load openapi spec: %w", err)
	}
	policy, err := middleware.NewAccessPolicy(spec)
	if err != nil {
		return nil, fmt.Errorf("build access policy: %w", err)
	}

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}); err != nil {
		return nil, fmt.Errorf("set trusted proxies: %w", err)
	}
	// Отменяем контекст хендлера при разрыве соединения клиента.
	r.ContextWithFallback = true
	r.HandleMethodNotAllowed = true

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, openapi.ErrorResponse{
			Code:    openapi.NOTFOUND,
			Message: domain.ErrNotFound.Error(),
		})
	})
	r.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, openapi.ErrorResponse{
			Code:    openapi.BADREQUEST,
			Message: domain.ErrBadRequest.Error(),
		})
	})

	r.Use(
		middleware.Logger(cfg.Logger),
		middleware.Recovery(cfg.Logger),
		middleware.CORS(cfg.AllowedOrigins),
		middleware.LoginRateLimit(10, time.Minute),
		middleware.Authenticate(policy, cfg.PublicKey),
		middleware.Authorize(policy),
	)

	strictHandler := openapi.NewStrictHandlerWithOptions(cfg.Handler, nil, openapi.StrictGinServerOptions{
		RequestErrorHandlerFunc: func(c *gin.Context, err error) {
			c.JSON(http.StatusBadRequest, openapi.ErrorResponse{
				Code:    openapi.BADREQUEST,
				Message: err.Error(),
			})
		},
		HandlerErrorFunc: func(c *gin.Context, err error) {
			if cfg.Logger != nil {
				cfg.Logger.Error("handler error", zap.Error(err))
			}
			c.JSON(http.StatusInternalServerError, openapi.ErrorResponse{
				Code:    openapi.INTERNALERROR,
				Message: domain.ErrInternal.Error(),
			})
		},
		ResponseErrorHandlerFunc: func(c *gin.Context, err error) {
			if cfg.Logger != nil {
				cfg.Logger.Error("response error", zap.Error(err))
			}
			c.JSON(http.StatusInternalServerError, openapi.ErrorResponse{
				Code:    openapi.INTERNALERROR,
				Message: domain.ErrInternal.Error(),
			})
		},
	})

	openapi.RegisterHandlersWithOptions(r, strictHandler, openapi.GinServerOptions{
		ErrorHandler: func(c *gin.Context, err error, statusCode int) {
			c.JSON(statusCode, openapi.ErrorResponse{
				Code:    openapi.BADREQUEST,
				Message: err.Error(),
			})
		},
	})

	return r, nil
}
