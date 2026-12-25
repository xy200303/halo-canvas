package database

import (
	"context"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"halo-canvas/internal/config"
	"halo-canvas/internal/shared/opregistry"
	"halo-canvas/internal/shared/uuidv7"
)

const (
	SeedRoleAdminID      = "01940000-0000-7000-8000-000000000001"
	SeedRoleUserID       = "01940000-0000-7000-8000-000000000002"
	SeedUserSuperAdminID = "01940000-0000-7000-8000-000000000011"
	SeedUserCreatorID    = "01940000-0000-7000-8000-000000000012"
	SeedWalletAdminID    = "01940000-0000-7000-8000-000000000021"
	SeedWalletCreatorID  = "01940000-0000-7000-8000-000000000022"
)

var requiredAdminAntiLockoutPerms = []string{
	"menu.dashboard",
	"dashboard:read",
	"menu.system.roles",
	"menu.system.users",
	"system:read",
	"system:write",
}

// SeedBaseline 幂等初始化内置角色、Casbin 权限规则、默认超管与创作者账号、零余额钱包以及内置数据字典。
func SeedBaseline(ctx context.Context, store *Store, cfg config.Config) error {
	if store == nil || store.DB == nil {
		return nil
	}
	tx := store.DB.WithContext(ctx)

	if err := tx.Exec(`
		INSERT INTO sys_roles (id, code, name, description, is_builtin, status)
		VALUES
			($1, 'admin', '管理员', '拥有运营管理后台与系统配置全部权限', TRUE, 'active'),
			($2, 'user',  '普通用户', '拥有客户端工作台与创作使用权限（不含运营后台权限；会员权益由订阅独立判定）', TRUE, 'active')
		ON CONFLICT (code) DO NOTHING
	`, SeedRoleAdminID, SeedRoleUserID).Error; err != nil {
		return err
	}

	var adminPolicyCount int64
	_ = tx.Table("casbin_rule").Where("ptype = 'p' AND v0 = 'role:admin'").Count(&adminPolicyCount).Error
	permsToSeed := requiredAdminAntiLockoutPerms
	if adminPolicyCount == 0 && ClaimSeedOnce(store.DB, "casbin_rule_admin_perms") {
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

	if err := tx.Exec(`
		INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
		VALUES ('p', 'role:user', 'client:workspace', 'exec', '', '', '')
		ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING
	`).Error; err != nil {
		return err
	}

	if err := seedAccountAndWallet(tx, SeedUserSuperAdminID, SeedWalletAdminID, cfg.AdminPhone, cfg.AdminPassword, cfg.AdminName, "系统管理员", "role:admin"); err != nil {
		return err
	}
	if err := seedAccountAndWallet(tx, SeedUserCreatorID, SeedWalletCreatorID, cfg.InitUserPhone, cfg.InitUserPassword, cfg.InitUserName, "默认创作者", "role:user"); err != nil {
		return err
	}

	return seedBuiltinDictionaries(tx)
}

func seedAccountAndWallet(tx *gorm.DB, seedUID, seedWID, rawPhone, rawPass, rawName, defaultName, casbinRole string) error {
	phone := strings.TrimSpace(rawPhone)
	pass := strings.TrimSpace(rawPass)
	if phone == "" || pass == "" {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = defaultName
	}
	if err := tx.Exec(`
		INSERT INTO users (id, phone, password_hash, nickname, preferred_locale, status)
		VALUES ($1, $2, $3, $4, 'zh-CN', 'active')
		ON CONFLICT (phone) DO NOTHING
	`, seedUID, phone, string(hash), name).Error; err != nil {
		return err
	}

	var actualUserID string
	if err := tx.Raw(`SELECT id::text FROM users WHERE phone = $1`, phone).Scan(&actualUserID).Error; err != nil || actualUserID == "" {
		return err
	}

	var existingGrouping int64
	_ = tx.Table("casbin_rule").Where("ptype = 'g' AND v0 = ?", actualUserID).Count(&existingGrouping).Error
	if existingGrouping == 0 || casbinRole == "role:admin" {
		if err := tx.Exec(`
			INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
			VALUES ('g', $1, $2, '', '', '', '')
			ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING
		`, actualUserID, casbinRole).Error; err != nil {
			return err
		}
	}

	return tx.Exec(`
		INSERT INTO wallet_accounts (id, user_id, currency, balance, frozen, ledger_seq, hold_seq, status)
		VALUES ($1, $2, 'CNY', 0, 0, 0, 0, 'active')
		ON CONFLICT (user_id) DO NOTHING
	`, seedWID, actualUserID).Error
}

func seedBuiltinDictionaries(tx *gorm.DB) error {
	var existing int64
	_ = tx.Table("sys_dict_types").Count(&existing).Error
	if existing > 0 {
		return nil
	}
	types := []struct {
		code, name, desc string
		order            int
	}{
		{"prompt_source_category", "外部词库渠道分类", "用于外部 JSON 词库订阅渠道的展示分类标签", 1},
		{"prompt_template_category", "官方提示词模板分类", "用于官方精选分镜与视觉提示词模板的场景分类", 2},
		{"media_modality", "生成媒体模态", "模型目录与提示词模板支持的六大生成媒体模态", 3},
		{"model_resolution", "模型分辨率规格", "视频与图像模型矩阵计价支持的分辨率规格", 4},
		{"provider_adapter", "上游通道协议", "模型网关支持的上游商业通道协议适配器", 5},
		{"release_platform", "客户端发布平台", "桌面客户端安装包分发的目标操作系统平台", 6},
	}
	for _, dt := range types {
		if err := tx.Exec(`
			INSERT INTO sys_dict_types (id, code, name, description, is_builtin, is_active, sort_order)
			VALUES ($1, $2, $3, $4, TRUE, TRUE, $5)
			ON CONFLICT (code) DO NOTHING
		`, uuidv7.New(), dt.code, dt.name, dt.desc, dt.order).Error; err != nil {
			return err
		}
	}

	items := []struct {
		dict, val, label, color string
		order                   int
	}{
		{"media_modality", "text", "文本对话 (text)", "blue", 1},
		{"media_modality", "image", "图像生成 (image)", "purple", 2},
		{"media_modality", "video", "视频生成 (video)", "cyan", 3},
		{"media_modality", "tts", "语音合成 (tts)", "green", 4},
		{"media_modality", "music", "配乐生成 (music)", "gold", 5},
		{"media_modality", "asr", "语音转写 (asr)", "default", 6},
		{"release_platform", "win32", "Windows x64 (win32)", "blue", 1},
		{"release_platform", "darwin", "macOS Apple Silicon (darwin)", "purple", 2},
		{"release_platform", "linux", "Linux x64 (linux)", "default", 3},
	}
	for _, it := range items {
		if err := tx.Exec(`
			INSERT INTO sys_dict_items (id, dict_code, item_value, item_label, tag_color, sort_order, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, TRUE)
			ON CONFLICT (dict_code, item_value) DO NOTHING
		`, uuidv7.New(), it.dict, it.val, it.label, it.color, it.order).Error; err != nil {
			return err
		}
	}
	return nil
}

// ClaimSeedOnce 在 sys_configs 中幂等声明一次性种子标记。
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
