package iam

import (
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
	LastLoginAt     *time.Time `gorm:"column:last_login_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (userRow) TableName() string { return "users" }

type adminUserRow struct {
	Phone        string    `gorm:"column:phone;primaryKey"`
	Name         string    `gorm:"column:name"`
	PasswordHash string    `gorm:"column:password_hash"`
	Role         string    `gorm:"column:role"`
	IsActive     bool      `gorm:"column:is_active"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

func (adminUserRow) TableName() string { return "admin_users" }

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

type sysRolePermRow struct {
	RoleCode  string    `gorm:"column:role_code;primaryKey"`
	PermCode  string    `gorm:"column:perm_code;primaryKey"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (sysRolePermRow) TableName() string { return "sys_role_perms" }

type sysUserRoleRow struct {
	UserPhone string    `gorm:"column:user_phone;primaryKey"`
	RoleCode  string    `gorm:"column:role_code;primaryKey"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (sysUserRoleRow) TableName() string { return "sys_user_roles" }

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

// AttachDB synchronizes Casbin RBAC roles, permissions, users, admins, and auth.register_enabled with PostgreSQL.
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

	// 2. Load or seed Casbin roles & role permissions
	var roleRows []sysRoleRow
	if err := db.Find(&roleRows).Error; err != nil {
		return err
	}
	var permRows []sysRolePermRow
	_ = db.Find(&permRows).Error
	permsByRole := make(map[string][]string)
	for _, pr := range permRows {
		permsByRole[pr.RoleCode] = append(permsByRole[pr.RoleCode], pr.PermCode)
	}

	for _, rr := range roleRows {
		perms := sanitizePerms(rr.Code, permsByRole[rr.Code])
		if rr.Code == "admin" && len(perms) < len(s.roles["admin"].Permissions) {
			// Ensure newly registered built-in permissions (e.g. community, invoices) are granted to built-in admin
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

	// 3. Load users & user role bindings (keeping bootstrap env accounts seeded if absent)
	var userRoles []sysUserRoleRow
	_ = db.Find(&userRoles).Error
	roleByUser := make(map[string]string, len(userRoles))
	for _, ur := range userRoles {
		roleByUser[ur.UserPhone] = normalizeRole(ur.RoleCode)
	}

	var uRows []userRow
	if err := db.Find(&uRows).Error; err != nil {
		return err
	}
	for _, ur := range uRows {
		roleCode := roleByUser[ur.Phone]
		if roleCode == "" {
			roleCode = "user"
		}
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

	var admRows []adminUserRow
	if err := db.Find(&admRows).Error; err != nil {
		return err
	}
	for _, ar := range admRows {
		rc := normalizeRole(ar.Role)
		s.admins[ar.Phone] = &AdminUser{
			Phone:        ar.Phone,
			Name:         ar.Name,
			Role:         rc,
			Permissions:  s.rolePermissionsLocked(rc),
			IsActive:     ar.IsActive,
			CreatedAt:    ar.CreatedAt,
			passwordHash: ar.PasswordHash,
		}
		if u, ok := s.users[ar.Phone]; ok && ar.IsActive {
			u.Role = rc
		}
	}

	// Persist any env-bootstrapped users/admins that weren't in DB yet
	for _, adm := range s.admins {
		s.persistAdminLocked(adm)
	}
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
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error

	rc := normalizeRole(u.Role)
	_ = s.db.Where("user_phone = ?", u.Phone).Delete(&sysUserRoleRow{}).Error
	ur := sysUserRoleRow{UserPhone: u.Phone, RoleCode: rc, CreatedAt: now}
	_ = s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&ur).Error
}

func (s *Service) persistAdminLocked(adm *AdminUser) {
	if s.db == nil || adm == nil {
		return
	}
	created := adm.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	row := adminUserRow{
		Phone:        adm.Phone,
		Name:         adm.Name,
		PasswordHash: adm.passwordHash,
		Role:         normalizeRole(adm.Role),
		IsActive:     adm.IsActive,
		CreatedAt:    created,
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

	_ = s.db.Where("role_code = ?", r.Code).Delete(&sysRolePermRow{}).Error
	if len(r.Permissions) > 0 {
		permRows := make([]sysRolePermRow, 0, len(r.Permissions))
		for _, p := range r.Permissions {
			permRows = append(permRows, sysRolePermRow{
				RoleCode:  r.Code,
				PermCode:  p,
				CreatedAt: now,
			})
		}
		_ = s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&permRows).Error
	}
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
	_ = s.db.Where("user_phone = ?", phone).Delete(&sysUserRoleRow{}).Error
	_ = s.db.Where("phone = ?", phone).Delete(&adminUserRow{}).Error
	_ = s.db.Where("phone = ?", phone).Delete(&userRow{}).Error
}
