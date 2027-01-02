// Package tokencount 基于离线内嵌 BPE 词表（tiktoken o200k_base）提供确定性 Token 计数，零运行时外网请求。
package tokencount

import (
	"encoding/json"
	"sync"
	"unicode/utf8"

	"github.com/pkoukk/tiktoken-go"
	tiktoken_loader "github.com/pkoukk/tiktoken-go-loader"
)

var loadEncoder = sync.OnceValue(func() *tiktoken.Tiktoken {
	tiktoken.SetBpeLoader(tiktoken_loader.NewOfflineLoader())
	if enc, err := tiktoken.GetEncoding("o200k_base"); err == nil && enc != nil {
		return enc
	}
	if enc, err := tiktoken.GetEncoding("cl100k_base"); err == nil && enc != nil {
		return enc
	}
	return nil
})

// Text 使用离线 tiktoken (o200k_base) 计算普通文本的 BPE Token 数量；任何特殊标记字面量（如 <|endoftext|>）均按普通文本安全编码。
func Text(s string) int {
	if s == "" {
		return 0
	}
	if enc := loadEncoder(); enc != nil {
		n := len(enc.EncodeOrdinary(s))
		if n > 0 {
			return n
		}
	}
	return max(1, (len(s)+utf8.RuneCountInString(s))/3)
}

// JSON 序列化任意结构并按离线 tiktoken 计算其 Token 开销。
func JSON(v any) int {
	if v == nil {
		return 0
	}
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 {
		return 0
	}
	return Text(string(raw))
}
