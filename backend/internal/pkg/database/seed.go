package database

import (
	"context"
	"strings"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// SeedBaseline idempotently initializes essential bootstrap accounts (using phone as primary key)
// and security switches in PostgreSQL (`ON CONFLICT DO NOTHING`, zero destructive overwrites).
func SeedBaseline(ctx context.Context, db *gorm.DB, cfg config.Config) error {
	if db == nil {
		return nil
	}
	tx := db.WithContext(ctx)

	if adminPhone := strings.TrimSpace(cfg.AdminPhone); adminPhone != "" && strings.TrimSpace(cfg.AdminPassword) != "" {
		adminHash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		adminName := strings.TrimSpace(cfg.AdminName)
		if adminName == "" {
			adminName = "系统管理员"
		}
		if err := tx.Exec(`
			INSERT INTO admin_users (phone, name, password_hash, role, is_active)
			VALUES ($1, $2, $3, 'super_admin', TRUE)
			ON CONFLICT (phone) DO NOTHING
		`, adminPhone, adminName, string(adminHash)).Error; err != nil {
			return err
		}
	}

	if userPhone := strings.TrimSpace(cfg.InitUserPhone); userPhone != "" && strings.TrimSpace(cfg.InitUserPassword) != "" {
		userHash, err := bcrypt.GenerateFromPassword([]byte(cfg.InitUserPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		userName := strings.TrimSpace(cfg.InitUserName)
		if userName == "" {
			userName = "默认创作者"
		}
		if err := tx.Exec(`
			INSERT INTO users (phone, password_hash, nickname, preferred_locale, status)
			VALUES ($1, $2, $3, 'zh-CN', 'active')
			ON CONFLICT (phone) DO NOTHING
		`, userPhone, string(userHash), userName).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			INSERT INTO credit_wallets (user_phone, grant_available, grant_frozen, topup_available, topup_frozen, debt_credits)
			VALUES ($1, 0, 0, 0, 0, 0)
			ON CONFLICT (user_phone) DO NOTHING
		`, userPhone).Error; err != nil {
			return err
		}
	}

	return nil
}
