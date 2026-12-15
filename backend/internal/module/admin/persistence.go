package admin

import (
	"encoding/json"
	"time"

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

	// 1. Load authoritative single-key system settings (`sys.system_settings_json`) without preserving static `.env` uploadMode
	envUploadMode := s.settings.UploadMode
	var cfgRow sysConfigRow
	if err := db.Where("key = ?", sysSettingsConfigKey).First(&cfgRow).Error; err == nil {
		var parsed SystemSettings
		if json.Unmarshal([]byte(cfgRow.ValueText), &parsed) == nil {
			parsed.UploadMode = envUploadMode
			s.settings = parsed
		}
	} else {
		s.persistSettingsLocked()
	}

	// 2. Load data dictionaries (small hot config table)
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

	// Note: `admin_audit_logs` is queried directly from PostgreSQL on demand (zero startup memory preload).
	return nil
}

func (s *Service) persistSettingsLocked() {
	if s.db == nil {
		return
	}
	raw, err := json.Marshal(s.settings)
	if err != nil {
		return
	}
	row := sysConfigRow{
		Key:         sysSettingsConfigKey,
		ValueText:   string(raw),
		Description: "Dynamic business system settings",
		UpdatedAt:   time.Now(),
	}
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) insertAuditDB(entry *AuditLog) bool {
	if s.db == nil || entry == nil {
		return false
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
	if err := s.db.Create(&row).Error; err == nil {
		entry.ID = row.ID
		return true
	}
	return false
}

func (s *Service) queryAuditLogsDB(limit int) ([]AuditLog, error) {
	var rows []auditLogRow
	if err := s.db.Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]AuditLog, 0, len(rows))
	for _, r := range rows {
		var det map[string]any
		if len(r.Detail) > 0 {
			_ = json.Unmarshal(r.Detail, &det)
		}
		out = append(out, AuditLog{
			ID:         r.ID,
			AdminID:    r.AdminPhone,
			Action:     r.Action,
			TargetType: r.TargetType,
			TargetID:   r.TargetID,
			Detail:     det,
			IP:         r.IP,
			CreatedAt:  r.CreatedAt,
		})
	}
	return out, nil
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
