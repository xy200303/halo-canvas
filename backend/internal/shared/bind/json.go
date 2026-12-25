package bind

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/shared/errs"
)

const DefaultMaxJSONBytes = 2 << 20

// JSON 绑定受限体积的请求 JSON，防止超大请求体耗尽内存。
func JSON(c *gin.Context, dst any) error {
	if c.Request == nil || c.Request.Body == nil {
		return errs.BadRequest()
	}
	dec := json.NewDecoder(io.LimitReader(c.Request.Body, DefaultMaxJSONBytes))
	if err := dec.Decode(dst); err != nil {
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
