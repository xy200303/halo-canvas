// Package uuidv7 统一生成与校验符合 RFC 9562 的标准 36 字符无前缀 UUIDv7 标识。
package uuidv7

import (
	"encoding/hex"

	"github.com/google/uuid"
)

// New 返回标准 36 字符 UUIDv7 字符串（毫秒级单调时间前缀 + 74 位加密随机熵）。
func New() string {
	return uuid.Must(uuid.NewV7()).String()
}

// Compact 返回去掉连字符的 32 位小写十六进制 UUIDv7 字符串。
func Compact() string {
	u := uuid.Must(uuid.NewV7())
	var buf [32]byte
	hex.Encode(buf[:], u[:])
	return string(buf[:])
}

// IsValid 校验字符串是否为合法的非零标准 36 字符规范 UUID。
func IsValid(raw string) bool {
	if len(raw) != 36 {
		return false
	}
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed != uuid.Nil && parsed.String() == raw
}
