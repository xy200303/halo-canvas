package migrations

import "embed"

// FS 内嵌全库 Goose SQL 迁移脚本（严禁使用 GORM AutoMigrate）。
//
//go:embed *.sql
var FS embed.FS
