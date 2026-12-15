package iam

import (
	"strconv"
	"strings"
	"time"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/opregistry"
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

// AttachDB binds official Casbin `gorm-adapter/v3` onto `casbin_rule` (with GORM AutoMigrate strictly disabled),
// loads pure role display metadata (`sys_roles`), and synchronizes pure account identities (`users`).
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

	// 2. Bind official Casbin gorm-adapter/v3 to `casbin_rule` without AutoMigrate
	casbinDB := db.Session(&gorm.Session{})
	gormadapter.TurnOffAutoMigrate(casbinDB)
	adapter, err := gormadapter.NewAdapterByDBUseTableName(casbinDB, "", "casbin_rule")
	if err != nil {
		return err
	}
	s.enforcer.SetAdapter(adapter)
	s.enforcer.EnableAutoSave(true)
	if err := s.enforcer.LoadPolicy(); err != nil {
		return err
	}

	// 3. Load pure role display metadata from `sys_roles`
	var roleRows []sysRoleRow
	if err := db.Find(&roleRows).Error; err != nil {
		return err
	}
	for _, rr := range roleRows {
		s.roles[rr.Code] = &RoleRecord{
			Code:        rr.Code,
			Name:        rr.Name,
			Description: rr.Description,
			IsBuiltin:   rr.IsBuiltin,
			Status:      rr.Status,
			UpdatedAt:   rr.UpdatedAt,
		}
	}
	for _, role := range s.roles {
		s.persistRoleLocked(role)
	}

	// Ensure baseline policies & anti-lockout admin rules exist in `casbin_rule`
	if existingAdminPerms := s.rolePermissionsLocked("admin"); len(existingAdminPerms) == 0 {
		s.setRolePermissionsCasbinLocked("admin", opregistry.Default.AllCodes())
	} else {
		merged := sanitizePerms("admin", existingAdminPerms)
		if len(merged) != len(existingAdminPerms) {
			s.setRolePermissionsCasbinLocked("admin", merged)
		}
	}
	if existingUserPerms := s.rolePermissionsLocked("user"); len(existingUserPerms) == 0 {
		s.setRolePermissionsCasbinLocked("user", []string{"client:workspace"})
	}

	// 4. Load pure `users` identity table and resolve live roles directly from `casbin_rule`
	envRoleHints := make(map[string]string, len(s.users))
	for ph, u := range s.users {
		envRoleHints[ph] = normalizeRole(u.Role)
	}
	var uRows []userRow
	if err := db.Find(&uRows).Error; err != nil {
		return err
	}
	for _, ur := range uRows {
		openID := derefStr(ur.WeChatOpenID)
		unionID := derefStr(ur.WeChatUnionID)
		if existingRoles, _ := s.enforcer.GetRolesForUser(ur.Phone); len(existingRoles) == 0 {
			fallback := envRoleHints[ur.Phone]
			if fallback == "" {
				fallback = "user"
			}
			_, _ = s.enforcer.AddGroupingPolicy(ur.Phone, roleSubject(fallback))
		}
		s.users[ur.Phone] = &User{
			Phone:           ur.Phone,
			Nickname:        ur.Nickname,
			AvatarURL:       ur.AvatarURL,
			Role:            s.primaryRoleLocked(ur.Phone),
			WeChatBound:     openID != "" || unionID != "",
			WeChatOpenID:    openID,
			WeChatUnionID:   unionID,
			PreferredLocale: ur.PreferredLocale,
			Status:          ur.Status,
			CreatedAt:       ur.CreatedAt,
			passwordHash:    ur.PasswordHash,
		}
	}

	// Persist any env-bootstrapped accounts not yet in DB and ensure their `g` rule exists in `casbin_rule`
	for _, u := range s.users {
		s.persistUserLocked(u)
		if existingRoles, _ := s.enforcer.GetRolesForUser(u.Phone); len(existingRoles) == 0 {
			s.assignUserRoleCasbinLocked(u.Phone, u.Role)
		} else {
			u.Role = s.primaryRoleLocked(u.Phone)
		}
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
	row := userRow{
		Phone:           u.Phone,
		PasswordHash:    u.passwordHash,
		Nickname:        u.Nickname,
		AvatarURL:       u.AvatarURL,
		WeChatOpenID:    nullableStr(u.WeChatOpenID),
		WeChatUnionID:   nullableStr(u.WeChatUnionID),
		PreferredLocale: u.PreferredLocale,
		Status:          u.Status,
		CreatedAt:       created,
		UpdatedAt:       now,
	}
	_ = s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "phone"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"password_hash", "nickname", "avatar_url", "wechat_open_id",
			"wechat_union_id", "preferred_locale", "status", "updated_at",
		}),
	}).Create(&row).Error
}

func (s *Service) persistRoleLocked(r *RoleRecord) {
	if s.db == nil || r == nil {
		return
	}
	now := r.UpdatedAt
	if now.IsZero() {
		now = time.Now()
	}
	row := sysRoleRow{
		Code:        r.Code,
		Name:        r.Name,
		Description: r.Description,
		IsBuiltin:   r.IsBuiltin,
		Status:      r.Status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_ = s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "description", "is_builtin", "status", "updated_at"}),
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
