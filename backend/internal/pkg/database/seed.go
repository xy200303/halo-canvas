package database

import (
	"context"
	"strings"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/opregistry"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var requiredAdminAntiLockoutPerms = []string{
	"menu.dashboard",
	"dashboard:read",
	"menu.system.roles",
	"menu.system.users",
	"system:read",
	"system:write",
}

// SeedBaseline idempotently initializes pure account identities in `users`, role display metadata in `sys_roles`,
// canonical Casbin `p` / `g` policies in `casbin_rule`, and baseline credit wallets in PostgreSQL.
func SeedBaseline(ctx context.Context, db *gorm.DB, cfg config.Config) error {
	if db == nil {
		return nil
	}
	tx := db.WithContext(ctx)

	// 1. Seed pure role display metadata (`admin` & `user`) in `sys_roles`
	if err := tx.Exec(`
		INSERT INTO sys_roles (code, name, description, is_builtin, status)
		VALUES
			('admin', '管理员', '拥有运营管理后台与系统配置全部权限', TRUE, 'active'),
			('user',  '普通用户', '拥有客户端工作台与创作使用权限（不含运营后台权限；会员权益由订阅独立判定）', TRUE, 'active')
		ON CONFLICT (code) DO NOTHING
	`).Error; err != nil {
		return err
	}

	// 2. Seed baseline Casbin `p` policies into `casbin_rule` once, and always enforce anti-lockout admin policies
	var adminPolicyCount int64
	_ = tx.Table("casbin_rule").Where("ptype = 'p' AND v0 = 'role:admin'").Count(&adminPolicyCount).Error
	permsToSeed := requiredAdminAntiLockoutPerms
	if adminPolicyCount == 0 && ClaimSeedOnce(db, "casbin_rule_admin_perms") {
		permsToSeed = opregistry.Default.AllCodes()
	}
	for _, perm := range permsToSeed {
		if err := tx.Exec(`
			INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
			VALUES ('p', 'role:admin', $1, 'exec', '', '', '')
			ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING
		`, perm).Error; err != nil {
			return err
		}
	}

	var userPolicyCount int64
	_ = tx.Table("casbin_rule").Where("ptype = 'p' AND v0 = 'role:user'").Count(&userPolicyCount).Error
	if userPolicyCount == 0 {
		if err := tx.Exec(`
			INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
			VALUES ('p', 'role:user', 'client:workspace', 'exec', '', '', '')
			ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING
		`).Error; err != nil {
			return err
		}
	}

	// 3. Seed initial admin account in `users` + `g` grouping policy in `casbin_rule`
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
			INSERT INTO users (phone, password_hash, nickname, preferred_locale, status)
			VALUES ($1, $2, $3, 'zh-CN', 'active')
			ON CONFLICT (phone) DO NOTHING
		`, adminPhone, string(adminHash), adminName).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
			VALUES ('g', $1, 'role:admin', '', '', '', '')
			ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING
		`, adminPhone).Error; err != nil {
			return err
		}
	}

	// 4. Seed initial creator user account in `users` + `g` grouping policy in `casbin_rule` + wallet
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
		var existingGrouping int64
		_ = tx.Table("casbin_rule").Where("ptype = 'g' AND v0 = ?", userPhone).Count(&existingGrouping).Error
		if existingGrouping == 0 {
			if err := tx.Exec(`
				INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
				VALUES ('g', $1, 'role:user', '', '', '', '')
				ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING
			`, userPhone).Error; err != nil {
				return err
			}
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
