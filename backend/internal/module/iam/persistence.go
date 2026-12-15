package iam

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type userRow struct {
	Phone           string     `gorm:"column:phone;primaryKey"`
	PasswordHash    string     `gorm:"column:password_hash"`
	Nickname        string     `gorm:"column:nickname"`
	AvatarURL       string     `gorm:"column:avatar_url"`
	WeChatOpenID    *string    `gorm:"column:wechat_open_id"`
	WeChatUnionID   *string    `gorm:"column:wechat_union_id"`
	PreferredLocale string     `gorm:"column:preferred_locale"`
	Status          string     `gorm:"column:status"`
	RoleCode        string     `gorm:"column:role_code"`
	LastLoginAt     *time.Time `gorm:"column:last_login_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (userRow) TableName() string { return "users" }

type sysRoleRow struct {
	Code        string    `gorm:"column:code;primaryKey"`
	Name        string    `gorm:"column:name"`
	Description string    `gorm:"column:description"`
	IsBuiltin   bool      `gorm:"column:is_builtin"`
	Status      string    `gorm:"column:status"`
	Permissions []byte    `gorm:"column:permissions;type:jsonb"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (sysRoleRow) TableName() string { return "sys_roles" }

type iamConfigRow struct {
	Key         string    `gorm:"column:key;primaryKey"`
	ValueText   string    `gorm:"column:value_text"`
	Description string    `gorm:"column:description"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (iamConfigRow) TableName() string { return "sys_configs" }

func nullableStr(v string) *string {
	t := strings.TrimSpace(v)
	if t == "" {
		return nil
	}
	return &t
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// AttachDB synchronizes Casbin RBAC roles (`sys_roles.permissions`), unified `users` (`role_code`), and `auth.register_enabled`.
func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db

	// 1. Load auth.register_enabled
	var cfg iamConfigRow
	if err := db.Where("key = ?", "auth.register_enabled").First(&cfg).Error; err == nil {
		if parsed, pErr := strconv.ParseBool(strings.TrimSpace(cfg.ValueText)); pErr == nil {
			s.registerEnabled = parsed
		}
	}

	// 2. Load or seed Casbin roles from `sys_roles.permissions`
	var roleRows []sysRoleRow
	if err := db.Find(&roleRows).Error; err != nil {
		return err
	}
	for _, rr := range roleRows {
		var rawPerms []string
		if len(rr.Permissions) > 0 {
			_ = json.Unmarshal(rr.Permissions, &rawPerms)
		}
		perms := sanitizePerms(rr.Code, rawPerms)
		if rr.Code == "admin" && len(perms) < len(s.roles["admin"].Permissions) {
			perms = s.roles["admin"].Permissions
		}
		if rr.Code == "user" && len(perms) == 0 {
			perms = []string{"client:workspace"}
		}
		s.roles[rr.Code] = &RoleRecord{
			Code:        rr.Code,
			Name:        rr.Name,
			Description: rr.Description,
			IsBuiltin:   rr.IsBuiltin,
			Status:      rr.Status,
			Permissions: perms,
			UpdatedAt:   rr.UpdatedAt,
		}
	}
	for _, role := range s.roles {
		s.persistRoleLocked(role)
	}
	s.reloadCasbinPoliciesLocked()

	// 3. Load unified `users` table (creators & admins share the sole `users` table)
	var uRows []userRow
	if err := db.Find(&uRows).Error; err != nil {
		return err
	}
	for _, ur := range uRows {
		roleCode := normalizeRole(ur.RoleCode)
		openID := derefStr(ur.WeChatOpenID)
		unionID := derefStr(ur.WeChatUnionID)
		s.users[ur.Phone] = &User{
			Phone:           ur.Phone,
			Nickname:        ur.Nickname,
			AvatarURL:       ur.AvatarURL,
			Role:            roleCode,
			WeChatBound:     openID != "" || unionID != "",
			WeChatOpenID:    openID,
			WeChatUnionID:   unionID,
			PreferredLocale: ur.PreferredLocale,
			Status:          ur.Status,
			CreatedAt:       ur.CreatedAt,
			passwordHash:    ur.PasswordHash,
		}
	}

	// Persist any env-bootstrapped accounts that weren't in DB yet
	for _, u := range s.users {
		s.persistUserLocked(u)
	}
	return nil
}

func (s *Service) persistRegisterSettingLocked() {
	if s.db == nil {
		return
	}
	row := iamConfigRow{
		Key:         "auth.register_enabled",
		ValueText:   strconv.FormatBool(s.registerEnabled),
		Description: "是否允许新用户通过手机号自助注册账号",
		UpdatedAt:   time.Now(),
	}
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) persistUserLocked(u *User) {
	if s.db == nil || u == nil {
		return
	}
	now := time.Now()
	created := u.CreatedAt
	if created.IsZero() {
		created = now
	}
	u.Role = normalizeRole(u.Role)
	row := userRow{
		Phone:           u.Phone,
		PasswordHash:    u.passwordHash,
		Nickname:        u.Nickname,
		AvatarURL:       u.AvatarURL,
		WeChatOpenID:    nullableStr(u.WeChatOpenID),
		WeChatUnionID:   nullableStr(u.WeChatUnionID),
		PreferredLocale: u.PreferredLocale,
		Status:          u.Status,
		RoleCode:        u.Role,
		CreatedAt:       created,
		UpdatedAt:       now,
	}
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) persistRoleLocked(r *RoleRecord) {
	if s.db == nil || r == nil {
		return
	}
	now := r.UpdatedAt
	if now.IsZero() {
		now = time.Now()
	}
	permsJSON, _ := json.Marshal(r.Permissions)
	if len(permsJSON) == 0 || string(permsJSON) == "null" {
		permsJSON = []byte("[]")
	}
	row := sysRoleRow{
		Code:        r.Code,
		Name:        r.Name,
		Description: r.Description,
		IsBuiltin:   r.IsBuiltin,
		Status:      r.Status,
		Permissions: permsJSON,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_ = s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "description", "is_builtin", "status", "permissions", "updated_at"}),
	}).Create(&row).Error
}

func (s *Service) deletePersistedRoleLocked(code string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("code = ?", code).Delete(&sysRoleRow{}).Error
}

func (s *Service) deletePersistedUserLocked(phone string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("phone = ?", phone).Delete(&userRow{}).Error
}
