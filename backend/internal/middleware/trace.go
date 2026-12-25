package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/shared/i18n"
	"halo-canvas/internal/shared/response"
	"halo-canvas/internal/shared/uuidv7"
)

func TraceAndLocale() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := strings.TrimSpace(c.GetHeader("X-Request-Id"))
		if reqID == "" {
			reqID = uuidv7.New()
		}
		c.Set(response.CtxKeyRequestID, reqID)
		c.Header("X-Request-Id", reqID)

		rawLocale := c.GetHeader("X-Locale")
		if rawLocale == "" {
			rawLocale = c.GetHeader("Accept-Language")
		}
		c.Set(response.CtxKeyLocale, i18n.NormalizeLocale(rawLocale))

		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Locale, Accept-Language, X-Request-Id, Idempotency-Key, X-Idempotency-Key, x-goog-api-key, x-api-key, anthropic-version, anthropic-beta, X-DashScope-Async, X-File-Scene, X-File-Folder, X-File-Name, Range")
		c.Header("Access-Control-Expose-Headers", "X-Request-Id, Content-Range, Accept-Ranges, Content-Length")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
