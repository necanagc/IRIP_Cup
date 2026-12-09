package http

import (
	"backend-go/internal/gen/openapi"
	"crypto/rsa"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type RouterParams struct {
	Handler   openapi.StrictServerInterface
	Logger    *zap.Logger
	PublicKey *rsa.PublicKey
}

func NewRouter(cfg RouterParams) *gin.Engine {
	return nil
}
