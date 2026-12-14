package admin

import (
	"encoding/json"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const sysSettingsConfigKey = "sys.system_settings_json"

type sysConfigRow struct {
	Key         string    `gorm:"column:key;primaryKey"`
	ValueText   string    `gorm:"column:value_text"`
	Description string    `gorm:"column:description"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (sysConfigRow) TableName() string { return "sys_configs" }

type auditLogRow struct {
	ID         int64     `gorm:"column:id;primaryKey;autoIncrement"`
	AdminPhone string    `gorm:"column:admin_phone"`
	Action     string    `gorm:"column:action"`
	TargetType string    `gorm:"column:target_type"`
	TargetID   string    `gorm:"column:target_id"`
	Detail     []byte    `gorm:"column:detail;type:jsonb"`
	IP         string    `gorm:"column:ip"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (auditLogRow) TableName() string { return "admin_audit_logs" }

type dictTypeRow struct {
	Code        string    `gorm:"column:code;primaryKey"`
	Name        string    `gorm:"column:name"`
	Description string    `gorm:"column:description"`
	IsBuiltin   bool      `gorm:"column:is_builtin"`
	IsActive    bool      `gorm:"column:is_active"`
	SortOrder   int       `gorm:"column:sort_order"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (dictTypeRow) TableName() string { return "sys_dict_types" }

type dictItemRow struct {
	ID        string    `gorm:"column:id;primaryKey"`
	DictCode  string    `gorm:"column:dict_code"`
	ItemValue string    `gorm:"column:item_value"`
	ItemLabel string    `gorm:"column:item_label"`
	TagColor  string    `gorm:"column:tag_color"`
	SortOrder int       `gorm:"column:sort_order"`
	IsActive  bool      `gorm:"column:is_active"`
	Remark    string    `gorm:"column:remark"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (dictItemRow) TableName() string { return "sys_dict_items" }

func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db

	// 1. Load system settings from sys_configs
	var cfgRows []sysConfigRow
	if err := db.Find(&cfgRows).Error; err != nil {
		return err
	}
	var hasFullSettingsJSON bool
	for _, r := range cfgRows {
		switch r.Key {
		case sysSettingsConfigKey:
			var parsed SystemSettings
			if json.Unmarshal([]byte(r.ValueText), &parsed) == nil && parsed.UploadMode != "" {
				s.settings = parsed
				hasFullSettingsJSON = true
			}
		case "new_user_welcome_yuan":
			if !hasFullSettingsJSON {
				if d, err := decimal.NewFromString(r.ValueText); err == nil && !d.IsNegative() {
					s.settings.NewUserWelcomeYuan = d
				}
			}
		case "default_trial_yuan":
			if !hasFullSettingsJSON {
				if d, err := decimal.NewFromString(r.ValueText); err == nil && !d.IsNegative() {
					s.settings.DefaultTrialYuan = d
				}
			}
		case "billing_display_mode":
			if !hasFullSettingsJSON && (r.ValueText == "credits" || r.ValueText == "cny") {
				s.settings.BillingDisplayMode = r.ValueText
			}
		case "credits_per_yuan":
			if !hasFullSettingsJSON {
				if d, err := decimal.NewFromString(r.ValueText); err == nil && d.IsPositive() {
					s.settings.CreditsPerYuan = d
				}
			}
		}
	}
	if !hasFullSettingsJSON {
		s.persistSettingsLocked()
	}

	// 2. Load data dictionaries
	var dtRows []dictTypeRow
	if err := db.Order("sort_order ASC").Find(&dtRows).Error; err == nil && len(dtRows) > 0 {
		s.dictTypes = make(map[string]*DictType, len(dtRows))
		for _, r := range dtRows {
			s.dictTypes[r.Code] = &DictType{
				Code:        r.Code,
				Name:        r.Name,
				Description: r.Description,
				IsBuiltin:   r.IsBuiltin,
				IsActive:    r.IsActive,
				SortOrder:   r.SortOrder,
				UpdatedAt:   r.UpdatedAt,
			}
		}
		var diRows []dictItemRow
		if err := db.Order("sort_order ASC").Find(&diRows).Error; err == nil {
			s.dictItems = make(map[string][]*DictItem)
			for _, r := range diRows {
				it := &DictItem{
					ID:        r.ID,
					DictCode:  r.DictCode,
					ItemValue: r.ItemValue,
					ItemLabel: r.ItemLabel,
					TagColor:  r.TagColor,
					SortOrder: r.SortOrder,
					IsActive:  r.IsActive,
					Remark:    r.Remark,
					UpdatedAt: r.UpdatedAt,
				}
				s.dictItems[r.DictCode] = append(s.dictItems[r.DictCode], it)
			}
		}
	}

	// 3. Load recent audit logs
	var auditRows []auditLogRow
	if err := db.Order("id ASC").Limit(1000).Find(&auditRows).Error; err == nil && len(auditRows) > 0 {
		s.audits = make([]AuditLog, 0, len(auditRows))
		for _, r := range auditRows {
			var det map[string]any
			if len(r.Detail) > 0 {
				_ = json.Unmarshal(r.Detail, &det)
			}
			s.audits = append(s.audits, AuditLog{
				ID:         r.ID,
				AdminID:    r.AdminPhone,
				Action:     r.Action,
				TargetType: r.TargetType,
				TargetID:   r.TargetID,
				Detail:     det,
				IP:         r.IP,
				CreatedAt:  r.CreatedAt,
			})
			if r.ID >= s.nextID {
				s.nextID = r.ID + 1
			}
		}
	}
	return nil
}

func (s *Service) persistSettingsLocked() {
	if s.db == nil {
		return
	}
	now := time.Now()
	raw, err := json.Marshal(s.settings)
	if err != nil {
		return
	}
	rows := []sysConfigRow{
		{Key: sysSettingsConfigKey, ValueText: string(raw), Description: "Serialized admin system settings", UpdatedAt: now},
		{Key: "new_user_welcome_yuan", ValueText: s.settings.NewUserWelcomeYuan.StringFixed(2), Description: "Welcome balance (CNY)", UpdatedAt: now},
		{Key: "default_trial_yuan", ValueText: s.settings.DefaultTrialYuan.StringFixed(2), Description: "Trial balance (CNY)", UpdatedAt: now},
		{Key: "billing_display_mode", ValueText: s.settings.BillingDisplayMode, Description: "Client billing display mode", UpdatedAt: now},
		{Key: "credits_per_yuan", ValueText: s.settings.CreditsPerYuan.String(), Description: "Credits per CNY ratio", UpdatedAt: now},
	}
	for _, r := range rows {
		row := r
		_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
	}
}

func (s *Service) persistAuditLocked(entry *AuditLog) {
	if s.db == nil || entry == nil {
		return
	}
	detBytes := []byte("{}")
	if entry.Detail != nil {
		if b, err := json.Marshal(entry.Detail); err == nil {
			detBytes = b
		}
	}
	row := auditLogRow{
		AdminPhone: entry.AdminID,
		Action:     entry.Action,
		TargetType: entry.TargetType,
		TargetID:   entry.TargetID,
		Detail:     detBytes,
		IP:         entry.IP,
		CreatedAt:  entry.CreatedAt,
	}
	if err := s.db.Create(&row).Error; err == nil && row.ID > 0 {
		entry.ID = row.ID
		if row.ID >= s.nextID {
			s.nextID = row.ID + 1
		}
	}
}

func (s *Service) persistDictTypeLocked(dt *DictType) {
	if s.db == nil || dt == nil {
		return
	}
	row := dictTypeRow{
		Code:        dt.Code,
		Name:        dt.Name,
		Description: dt.Description,
		IsBuiltin:   dt.IsBuiltin,
		IsActive:    dt.IsActive,
		SortOrder:   dt.SortOrder,
		UpdatedAt:   dt.UpdatedAt,
	}
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) deletePersistedDictTypeLocked(code string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("code = ?", code).Delete(&dictTypeRow{}).Error
}

func (s *Service) persistDictItemLocked(it *DictItem) {
	if s.db == nil || it == nil {
		return
	}
	row := dictItemRow{
		ID:        it.ID,
		DictCode:  it.DictCode,
		ItemValue: it.ItemValue,
		ItemLabel: it.ItemLabel,
		TagColor:  it.TagColor,
		SortOrder: it.SortOrder,
		IsActive:  it.IsActive,
		Remark:    it.Remark,
		UpdatedAt: it.UpdatedAt,
	}
	_ = s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "dict_code"}, {Name: "item_value"}},
		DoUpdates: clause.AssignmentColumns([]string{"item_label", "tag_color", "sort_order", "is_active", "remark", "updated_at"}),
	}).Create(&row).Error
}

func (s *Service) deletePersistedDictItemLocked(dictCode, itemID string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("dict_code = ? AND id = ?", dictCode, itemID).Delete(&dictItemRow{}).Error
}
