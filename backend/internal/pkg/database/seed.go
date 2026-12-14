package database

import (
	"context"
	"strings"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/opregistry"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// SeedBaseline idempotently initializes essential bootstrap accounts (using phone as primary key),
// the two core Casbin RBAC roles (`admin` & `user` — completely decoupled from membership plans),
// and baseline credit wallets in PostgreSQL (`ON CONFLICT DO NOTHING`, zero destructive overwrites).
func SeedBaseline(ctx context.Context, db *gorm.DB, cfg config.Config) error {
	if db == nil {
		return nil
	}
	tx := db.WithContext(ctx)

	// 1. Seed the two core Casbin RBAC roles: `admin` (管理员) and `user` (普通用户)
	if err := tx.Exec(`
		INSERT INTO sys_roles (code, name, description, is_builtin, status)
		VALUES
			('admin', '管理员', '拥有运营管理后台与系统配置全部权限', TRUE, 'active'),
			('user',  '普通用户', '拥有客户端工作台与创作使用权限（不含运营后台权限；会员权益由订阅独立判定）', TRUE, 'active')
		ON CONFLICT (code) DO NOTHING
	`).Error; err != nil {
		return err
	}

	for _, code := range opregistry.Default.AllCodes() {
		if err := tx.Exec(`
			INSERT INTO sys_role_perms (role_code, perm_code)
			VALUES ('admin', $1)
			ON CONFLICT (role_code, perm_code) DO NOTHING
		`, code).Error; err != nil {
			return err
		}
	}
	if err := tx.Exec(`
		INSERT INTO sys_role_perms (role_code, perm_code)
		VALUES ('user', 'client:workspace')
		ON CONFLICT (role_code, perm_code) DO NOTHING
	`).Error; err != nil {
		return err
	}

	// 2. Seed initial admin account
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
			VALUES ($1, $2, $3, 'admin', TRUE)
			ON CONFLICT (phone) DO NOTHING
		`, adminPhone, adminName, string(adminHash)).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			INSERT INTO sys_user_roles (user_phone, role_code)
			VALUES ($1, 'admin')
			ON CONFLICT (user_phone, role_code) DO NOTHING
		`, adminPhone).Error; err != nil {
			return err
		}
	}

	// 3. Seed initial creator user account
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
			INSERT INTO sys_user_roles (user_phone, role_code)
			VALUES ($1, 'user')
			ON CONFLICT (user_phone, role_code) DO NOTHING
		`, userPhone).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			INSERT INTO credit_wallets (user_phone, available_yuan, frozen_yuan, debt_yuan)
			VALUES ($1, 0, 0, 0)
			ON CONFLICT (user_phone) DO NOTHING
		`, userPhone).Error; err != nil {
			return err
		}
	}

	return nil
}

// ClaimSeedOnce records a one-time initial seed marker in sys_configs.
// It returns true only the first time seedKey is claimed on a database,
// ensuring that if an admin later deletes all seeded rows, they will not respawn on restart.
func ClaimSeedOnce(db *gorm.DB, seedKey string) bool {
	if db == nil || strings.TrimSpace(seedKey) == "" {
		return false
	}
	key := "seed_init:" + strings.TrimSpace(seedKey)
	var count int64
	if err := db.Table("sys_configs").Where("key = ?", key).Count(&count).Error; err == nil && count > 0 {
		return false
	}
	_ = db.Exec(`
		INSERT INTO sys_configs (key, value_text, description)
		VALUES ($1, '1', 'one-time initial seed marker')
		ON CONFLICT (key) DO NOTHING
	`, key).Error
	return true
}
