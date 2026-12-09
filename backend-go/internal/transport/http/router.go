package http

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"backend-go/internal/transport/http/middleware"
	"crypto/rsa"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type RouterParams struct {
	Handler        openapi.StrictServerInterface
	Logger         *zap.Logger
	PublicKey      *rsa.PublicKey
	AllowedOrigins []string
}

func NewRouter(cfg RouterParams) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	r.Use(
		middleware.Logger(cfg.Logger),
		middleware.Recovery(cfg.Logger),
		middleware.CORS(cfg.AllowedOrigins),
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

	return r
}
