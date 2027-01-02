package model

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casbin/casbin/v3"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/module/iam/service"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

type userRow struct {
	ID              string     `gorm:"column:id;primaryKey"`
	Phone           string     `gorm:"column:phone"`
	PasswordHash    string     `gorm:"column:password_hash"`
	Nickname        string     `gorm:"column:nickname"`
	Signature       string     `gorm:"column:signature"`
	AvatarURL       string     `gorm:"column:avatar_url"`
	WeChatOpenID    *string    `gorm:"column:wechat_open_id"`
	WeChatUnionID   *string    `gorm:"column:wechat_union_id"`
	PreferredLocale string     `gorm:"column:preferred_locale"`
	Status          string     `gorm:"column:status"`
	TokenVersion    int        `gorm:"column:token_version"`
	LastLoginAt     *time.Time `gorm:"column:last_login_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (userRow) TableName() string { return "users" }

type sysRoleRow struct {
	ID          string    `gorm:"column:id;primaryKey"`
	Code        string    `gorm:"column:code"`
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

func fromUserRow(r userRow) service.User {
	openID := derefStr(r.WeChatOpenID)
	unionID := derefStr(r.WeChatUnionID)
	ver := r.TokenVersion
	if ver <= 0 {
		ver = 1
	}
	return service.User{
		ID:              r.ID,
		Phone:           r.Phone,
		Nickname:        r.Nickname,
		Signature:       r.Signature,
		AvatarURL:       r.AvatarURL,
		WeChatBound:     openID != "" || unionID != "",
		WeChatOpenID:    openID,
		WeChatUnionID:   unionID,
		PreferredLocale: r.PreferredLocale,
		Status:          r.Status,
		TokenVersion:    ver,
		LastLoginAt:     r.LastLoginAt,
		CreatedAt:       r.CreatedAt,
		PasswordHash:    r.PasswordHash,
	}
}

type Repo struct {
	store *database.Store

	mu              sync.RWMutex
	hasRegSetting   bool
	registerEnabled bool
	roles           map[string]service.RoleRecord
	usersByID       map[string]service.User
	userIDByPhone   map[string]string
}

var _ service.Store = (*Repo)(nil)

func New(store *database.Store) *Repo {
	return &Repo{
		store:         store,
		roles:         make(map[string]service.RoleRecord),
		usersByID:     make(map[string]service.User),
		userIDByPhone: make(map[string]string),
	}
}

func (r *Repo) dbEnabled() bool {
	return r.store != nil && r.store.Enabled()
}

func (r *Repo) BindCasbin(enforcer *casbin.SyncedEnforcer) error {
	if !r.dbEnabled() || enforcer == nil {
		return nil
	}
	casbinDB := r.store.DB.Session(&gorm.Session{})
	gormadapter.TurnOffAutoMigrate(casbinDB)
	adapter, err := gormadapter.NewAdapterByDBUseTableName(casbinDB, "", "casbin_rule")
	if err != nil {
		return err
	}
	enforcer.SetAdapter(adapter)
	enforcer.EnableAutoSave(true)
	return enforcer.LoadPolicy()
}

func (r *Repo) LoadRegisterEnabled(ctx context.Context) (bool, bool, error) {
	if r.dbEnabled() {
		var row iamConfigRow
		if err := r.store.DB.WithContext(ctx).Where("key = ?", "auth.register_enabled").First(&row).Error; err != nil {
			return true, false, nil
		}
		parsed, err := strconv.ParseBool(strings.TrimSpace(row.ValueText))
		if err != nil {
			return true, false, nil
		}
		return parsed, true, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.hasRegSetting {
		return true, false, nil
	}
	return r.registerEnabled, true, nil
}

func (r *Repo) SaveRegisterEnabled(ctx context.Context, enabled bool) error {
	if r.dbEnabled() {
		row := iamConfigRow{
			Key:         "auth.register_enabled",
			ValueText:   strconv.FormatBool(enabled),
			Description: "是否允许新用户通过手机号自助注册账号",
			UpdatedAt:   time.Now(),
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
	}
	r.mu.Lock()
	r.registerEnabled = enabled
	r.hasRegSetting = true
	r.mu.Unlock()
	return nil
}

func (r *Repo) ListRoles(ctx context.Context) ([]service.RoleRecord, error) {
	if r.dbEnabled() {
		var rows []sysRoleRow
		if err := r.store.DB.WithContext(ctx).Order("is_builtin DESC, code ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.RoleRecord, 0, len(rows))
		for _, row := range rows {
			out = append(out, service.RoleRecord{
				ID:          row.ID,
				Code:        row.Code,
				Name:        row.Name,
				Description: row.Description,
				IsBuiltin:   row.IsBuiltin,
				Status:      row.Status,
				UpdatedAt:   row.UpdatedAt,
			})
		}
		return out, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]service.RoleRecord, 0, len(r.roles))
	for _, role := range r.roles {
		out = append(out, role)
	}
	return out, nil
}

func (r *Repo) SaveRole(ctx context.Context, role service.RoleRecord) error {
	if !uuidv7.IsValid(role.ID) {
		role.ID = uuidv7.New()
	}
	now := role.UpdatedAt
	if now.IsZero() {
		now = time.Now()
		role.UpdatedAt = now
	}
	if r.dbEnabled() {
		row := sysRoleRow{
			ID:          role.ID,
			Code:        role.Code,
			Name:        role.Name,
			Description: role.Description,
			IsBuiltin:   role.IsBuiltin,
			Status:      role.Status,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "description", "is_builtin", "status", "updated_at"}),
		}).Create(&row).Error
	}
	r.mu.Lock()
	r.roles[role.Code] = role
	r.mu.Unlock()
	return nil
}

func (r *Repo) DeleteRole(ctx context.Context, code string) error {
	if r.dbEnabled() {
		return r.store.DB.WithContext(ctx).Where("code = ?", code).Delete(&sysRoleRow{}).Error
	}
	r.mu.Lock()
	delete(r.roles, code)
	r.mu.Unlock()
	return nil
}

func (r *Repo) ListUsers(ctx context.Context, keyword string) ([]service.User, error) {
	kw := strings.TrimSpace(keyword)
	if r.dbEnabled() {
		q := r.store.DB.WithContext(ctx).Order("created_at DESC")
		if kw != "" {
			esc := "%" + bind.EscapeLike(kw) + "%"
			q = q.Where("(CAST(id AS TEXT) ILIKE ? OR phone ILIKE ? OR nickname ILIKE ?)", esc, esc, esc)
		}
		var rows []userRow
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.User, 0, len(rows))
		for _, row := range rows {
			out = append(out, fromUserRow(row))
		}
		return out, nil
	}

	r.mu.RLock()
	lowerKW := strings.ToLower(kw)
	out := make([]service.User, 0, len(r.usersByID))
	for _, u := range r.usersByID {
		if lowerKW == "" ||
			strings.Contains(strings.ToLower(u.Phone), lowerKW) ||
			strings.Contains(strings.ToLower(u.Nickname), lowerKW) ||
			strings.Contains(strings.ToLower(u.ID), lowerKW) {
			out = append(out, u)
		}
	}
	r.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (r *Repo) GetUser(ctx context.Context, idOrPhone string) (*service.User, error) {
	key := strings.TrimSpace(idOrPhone)
	if key == "" {
		return nil, errs.NotFound()
	}
	if r.dbEnabled() {
		var row userRow
		var err error
		if uuidv7.IsValid(key) {
			err = r.store.DB.WithContext(ctx).Where("id = ?", key).First(&row).Error
		} else {
			err = r.store.DB.WithContext(ctx).Where("phone = ?", key).First(&row).Error
		}
		if err != nil {
			return nil, errs.NotFound()
		}
		u := fromUserRow(row)
		return &u, nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	if u, ok := r.usersByID[key]; ok {
		return &u, nil
	}
	if uid, ok := r.userIDByPhone[key]; ok {
		if u, uOK := r.usersByID[uid]; uOK {
			return &u, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) GetUserByPhone(ctx context.Context, phone string) (*service.User, error) {
	ph := strings.TrimSpace(phone)
	if ph == "" {
		return nil, errs.NotFound()
	}
	if r.dbEnabled() {
		var row userRow
		if err := r.store.DB.WithContext(ctx).Where("phone = ?", ph).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		u := fromUserRow(row)
		return &u, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if uid, ok := r.userIDByPhone[ph]; ok {
		if u, uOK := r.usersByID[uid]; uOK {
			return &u, nil
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) GetUserByWeChat(ctx context.Context, unionID, openID string) (*service.User, error) {
	unionID = strings.TrimSpace(unionID)
	openID = strings.TrimSpace(openID)
	if r.dbEnabled() {
		if unionID != "" {
			var row userRow
			if err := r.store.DB.WithContext(ctx).
				Where("wechat_union_id = ?", unionID).
				First(&row).Error; err == nil {
				u := fromUserRow(row)
				return &u, nil
			}
		}
		if openID != "" {
			var row userRow
			if err := r.store.DB.WithContext(ctx).
				Where("wechat_open_id = ?", openID).
				First(&row).Error; err == nil {
				u := fromUserRow(row)
				return &u, nil
			}
		}
		return nil, errs.NotFound()
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	if unionID != "" {
		for _, u := range r.usersByID {
			if u.WeChatUnionID == unionID {
				cp := u
				return &cp, nil
			}
		}
	}
	if openID != "" {
		for _, u := range r.usersByID {
			if u.WeChatOpenID == openID {
				cp := u
				return &cp, nil
			}
		}
	}
	return nil, errs.NotFound()
}

func (r *Repo) GetUsersByKeys(ctx context.Context, idOrPhones []string) ([]service.User, error) {
	if len(idOrPhones) == 0 {
		return []service.User{}, nil
	}
	if r.dbEnabled() {
		uuids := make([]string, 0, len(idOrPhones))
		phones := make([]string, 0, len(idOrPhones))
		for _, k := range idOrPhones {
			trimmed := strings.TrimSpace(k)
			if trimmed == "" {
				continue
			}
			if uuidv7.IsValid(trimmed) {
				uuids = append(uuids, trimmed)
			} else {
				phones = append(phones, trimmed)
			}
		}
		if len(uuids) == 0 && len(phones) == 0 {
			return []service.User{}, nil
		}
		var rows []userRow
		q := r.store.DB.WithContext(ctx)
		switch {
		case len(uuids) > 0 && len(phones) > 0:
			q = q.Where("id IN ? OR phone IN ?", uuids, phones)
		case len(uuids) > 0:
			q = q.Where("id IN ?", uuids)
		default:
			q = q.Where("phone IN ?", phones)
		}
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.User, 0, len(rows))
		for _, row := range rows {
			out = append(out, fromUserRow(row))
		}
		return out, nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	seen := make(map[string]bool)
	out := make([]service.User, 0, len(idOrPhones))
	for _, k := range idOrPhones {
		trimmed := strings.TrimSpace(k)
		if u, ok := r.usersByID[trimmed]; ok && !seen[u.ID] {
			seen[u.ID] = true
			out = append(out, u)
			continue
		}
		if uid, ok := r.userIDByPhone[trimmed]; ok && !seen[uid] {
			if u, uOK := r.usersByID[uid]; uOK {
				seen[uid] = true
				out = append(out, u)
			}
		}
	}
	return out, nil
}

func (r *Repo) CountUsers(ctx context.Context) (int64, error) {
	if r.dbEnabled() {
		var cnt int64
		err := r.store.DB.WithContext(ctx).Model(&userRow{}).Count(&cnt).Error
		return cnt, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return int64(len(r.usersByID)), nil
}

func (r *Repo) SaveUser(ctx context.Context, u service.User) (*service.User, error) {
	u.Phone = strings.TrimSpace(u.Phone)
	if !uuidv7.IsValid(u.ID) {
		u.ID = uuidv7.New()
	}
	now := time.Now()
	if u.CreatedAt.IsZero() {
		u.CreatedAt = now
	}
	if u.Status == "" {
		u.Status = "active"
	}
	if u.PreferredLocale == "" {
		u.PreferredLocale = "zh-CN"
	}
	if u.TokenVersion <= 0 {
		u.TokenVersion = 1
	}

	if r.dbEnabled() {
		var existing userRow
		if err := r.store.DB.WithContext(ctx).Where("phone = ?", u.Phone).First(&existing).Error; err == nil {
			if existing.ID != u.ID {
				return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": u.Phone})
			}
			if u.CreatedAt.IsZero() {
				u.CreatedAt = existing.CreatedAt
			}
		}
		row := userRow{
			ID:              u.ID,
			Phone:           u.Phone,
			PasswordHash:    u.PasswordHash,
			Nickname:        u.Nickname,
			Signature:       u.Signature,
			AvatarURL:       u.AvatarURL,
			WeChatOpenID:    nullableStr(u.WeChatOpenID),
			WeChatUnionID:   nullableStr(u.WeChatUnionID),
			PreferredLocale: u.PreferredLocale,
			Status:          u.Status,
			TokenVersion:    u.TokenVersion,
			LastLoginAt:     u.LastLoginAt,
			CreatedAt:       u.CreatedAt,
			UpdatedAt:       now,
		}
		if err := r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"phone", "password_hash", "nickname", "signature", "avatar_url",
				"wechat_open_id", "wechat_union_id", "preferred_locale",
				"status", "token_version", "last_login_at", "updated_at",
			}),
		}).Create(&row).Error; err != nil {
			return nil, err
		}
		saved := fromUserRow(row)
		return &saved, nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if existingID, ok := r.userIDByPhone[u.Phone]; ok && existingID != "" && existingID != u.ID {
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": u.Phone})
	}
	if prev, existed := r.usersByID[u.ID]; existed && prev.Phone != "" && prev.Phone != u.Phone {
		if r.userIDByPhone[prev.Phone] == u.ID {
			delete(r.userIDByPhone, prev.Phone)
		}
	}
	u.WeChatBound = u.WeChatOpenID != "" || u.WeChatUnionID != ""
	r.usersByID[u.ID] = u
	r.userIDByPhone[u.Phone] = u.ID
	cp := u
	return &cp, nil
}

func (r *Repo) DeleteUser(ctx context.Context, userID string) error {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return errs.NotFound()
	}
	if r.dbEnabled() {
		if !uuidv7.IsValid(uid) {
			return errs.NotFound()
		}
		return r.store.DB.WithContext(ctx).Where("id = ?", uid).Delete(&userRow{}).Error
	}
	r.mu.Lock()
	if u, ok := r.usersByID[uid]; ok {
		delete(r.userIDByPhone, u.Phone)
		delete(r.usersByID, uid)
	}
	r.mu.Unlock()
	return nil
}
