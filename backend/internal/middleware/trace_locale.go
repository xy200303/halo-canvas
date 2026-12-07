package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
)

func TraceAndLocale() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := c.GetHeader("X-Request-Id")
		if reqID == "" {
			reqID = uuid.NewString()
		}
		c.Set(response.CtxKeyRequestID, reqID)
		c.Header("X-Request-Id", reqID)

		rawLocale := c.GetHeader("X-Locale")
		if rawLocale == "" {
			rawLocale = c.GetHeader("Accept-Language")
		}
		c.Set(response.CtxKeyLocale, i18n.NormalizeLocale(rawLocale))

		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Locale, Accept-Language, X-Request-Id, Idempotency-Key")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
