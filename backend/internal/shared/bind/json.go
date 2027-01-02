package bind

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/shared/errs"
)

const DefaultMaxJSONBytes = 2 << 20

// JSON 绑定受限体积（默认 2MB）的请求 JSON，防止超大请求体耗尽内存。
func JSON(c *gin.Context, dst any) error {
	return JSONWithLimit(c, dst, DefaultMaxJSONBytes)
}

// JSONWithLimit 按指定字节上限读取并反序列化请求 JSON，超出 maxBytes 确定性返回 400 BAD_REQUEST。
func JSONWithLimit(c *gin.Context, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxJSONBytes
	}
	if c == nil || c.Request == nil || c.Request.Body == nil {
		return errs.BadRequest()
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxBytes+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > maxBytes {
		return errs.BadRequest()
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return errs.BadRequest()
	}
	return nil
}

// EscapeLike 转义 SQL ILIKE / LIKE 查询中的通配符。
func EscapeLike(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}
