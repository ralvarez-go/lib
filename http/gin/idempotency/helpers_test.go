package idempotency_test

import (
	"log/slog"

	"github.com/gin-gonic/gin"
)

func engine(mw ...gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(mw...)

	return e
}

func quietLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
