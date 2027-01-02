package model

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm/clause"
	"halo-canvas/internal/infrastructure/database"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/module/system/service"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

const sysSettingsConfigKey = "sys.system_settings_json"

type sysConfigRow struct {
	Key         string    `gorm:"column:key;primaryKey"`
	ValueText   string    `gorm:"column:value_text"`
	Description string    `gorm:"column:description"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (sysConfigRow) TableName() string { return "sys_configs" }

type dictTypeRow struct {
	ID          string    `gorm:"column:id;primaryKey"`
	Code        string    `gorm:"column:code"`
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

type appReleaseRow struct {
	ID           string    `gorm:"column:id;primaryKey"`
	Platform     string    `gorm:"column:platform"`
	Channel      string    `gorm:"column:channel"`
	Version      string    `gorm:"column:version"`
	MinVersion   string    `gorm:"column:min_version"`
	DownloadURL  string    `gorm:"column:download_url"`
	SHA256       string    `gorm:"column:sha256"`
	ReleaseNotes string    `gorm:"column:release_notes"`
	IsMandatory  bool      `gorm:"column:is_mandatory"`
	IsActive     bool      `gorm:"column:is_active"`
	PublishedAt  time.Time `gorm:"column:published_at"`
}

func (appReleaseRow) TableName() string { return "app_releases" }

type auditLogRow struct {
	ID            string    `gorm:"column:id;primaryKey"`
	OperatorID    *string   `gorm:"column:operator_id"`
	OperatorPhone string    `gorm:"column:operator_phone"`
	Action        string    `gorm:"column:action"`
	TargetType    string    `gorm:"column:target_type"`
	TargetID      string    `gorm:"column:target_id"`
	Detail        []byte    `gorm:"column:detail;type:jsonb"`
	IP            string    `gorm:"column:ip"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (auditLogRow) TableName() string { return "audit_logs" }

type Repo struct {
	store *database.Store

	mu          sync.RWMutex
	hasSettings bool
	settings    systemcontract.SystemSettings
	seeds       map[string]bool
	dictTypes   map[string]service.DictType
	dictItems   map[string][]service.DictItem
	releases    []service.AppRelease
	audits      []service.AuditLog
}

var _ service.Store = (*Repo)(nil)

func New(store *database.Store) *Repo {
	return &Repo{
		store:     store,
		seeds:     make(map[string]bool),
		dictTypes: make(map[string]service.DictType),
		dictItems: make(map[string][]service.DictItem),
	}
}

func (r *Repo) dbEnabled() bool {
	return r.store != nil && r.store.Enabled()
}

func (r *Repo) ClaimSeedOnce(_ context.Context, seedKey string) bool {
	if r.dbEnabled() {
		return database.ClaimSeedOnce(r.store.DB, seedKey)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seeds[seedKey] {
		return false
	}
	r.seeds[seedKey] = true
	return true
}

func (r *Repo) LoadSettings(ctx context.Context) (*systemcontract.SystemSettings, bool, error) {
	if r.dbEnabled() {
		var row sysConfigRow
		if err := r.store.DB.WithContext(ctx).Where("key = ?", sysSettingsConfigKey).First(&row).Error; err != nil {
			return nil, false, nil
		}
		var parsed systemcontract.SystemSettings
		if err := json.Unmarshal([]byte(row.ValueText), &parsed); err != nil {
			return nil, false, err
		}
		return &parsed, true, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.hasSettings {
		return nil, false, nil
	}
	cp := r.settings
	return &cp, true, nil
}

func (r *Repo) SaveSettings(ctx context.Context, settings systemcontract.SystemSettings) error {
	if r.dbEnabled() {
		raw, err := json.Marshal(settings)
		if err != nil {
			return err
		}
		now := time.Now()
		rows := []sysConfigRow{
			{
				Key:         sysSettingsConfigKey,
				ValueText:   string(raw),
				Description: "Dynamic business system settings",
				UpdatedAt:   now,
			},
			{
				Key:         "billing.display_mode",
				ValueText:   settings.BillingDisplayMode,
				Description: "客户端金额展示单位：credits | cny",
				UpdatedAt:   now,
			},
			{
				Key:         "billing.credits_per_yuan",
				ValueText:   settings.CreditsPerYuan.String(),
				Description: "每 1 元人民币对应的客户端展示积分数",
				UpdatedAt:   now,
			},
			{
				Key:         "billing.new_user_welcome_yuan",
				ValueText:   settings.NewUserWelcomeYuan.StringFixed(2),
				Description: "新用户首次注册赠送的体验金额（元）",
				UpdatedAt:   now,
			},
		}
		for _, row := range rows {
			if err := r.store.DB.WithContext(ctx).
				Clauses(clause.OnConflict{UpdateAll: true}).
				Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	}
	r.mu.Lock()
	r.settings = settings
	r.hasSettings = true
	r.mu.Unlock()
	return nil
}

func (r *Repo) ListDictTypes(ctx context.Context) ([]service.DictType, error) {
	if r.dbEnabled() {
		var rows []dictTypeRow
		if err := r.store.DB.WithContext(ctx).Order("sort_order ASC, code ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		type countPair struct {
			DictCode string `gorm:"column:dict_code"`
			Cnt      int    `gorm:"column:cnt"`
		}
		var counts []countPair
		_ = r.store.DB.WithContext(ctx).
			Model(&dictItemRow{}).
			Select("dict_code, COUNT(*) AS cnt").
			Group("dict_code").
			Scan(&counts).Error
		countMap := make(map[string]int, len(counts))
		for _, c := range counts {
			countMap[c.DictCode] = c.Cnt
		}

		out := make([]service.DictType, 0, len(rows))
		for _, row := range rows {
			out = append(out, service.DictType{
				ID:          row.ID,
				Code:        row.Code,
				Name:        row.Name,
				Description: row.Description,
				IsBuiltin:   row.IsBuiltin,
				IsActive:    row.IsActive,
				SortOrder:   row.SortOrder,
				ItemCount:   countMap[row.Code],
				UpdatedAt:   row.UpdatedAt,
			})
		}
		return out, nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]service.DictType, 0, len(r.dictTypes))
	for _, dt := range r.dictTypes {
		dt.ItemCount = len(r.dictItems[dt.Code])
		out = append(out, dt)
	}
	return out, nil
}

func (r *Repo) GetDictType(ctx context.Context, code string) (*service.DictType, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, errs.NotFound()
	}
	if r.dbEnabled() {
		var row dictTypeRow
		if err := r.store.DB.WithContext(ctx).Where("code = ?", code).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		var cnt int64
		_ = r.store.DB.WithContext(ctx).Model(&dictItemRow{}).Where("dict_code = ?", code).Count(&cnt).Error
		return &service.DictType{
			ID:          row.ID,
			Code:        row.Code,
			Name:        row.Name,
			Description: row.Description,
			IsBuiltin:   row.IsBuiltin,
			IsActive:    row.IsActive,
			SortOrder:   row.SortOrder,
			ItemCount:   int(cnt),
			UpdatedAt:   row.UpdatedAt,
		}, nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	dt, ok := r.dictTypes[code]
	if !ok {
		return nil, errs.NotFound()
	}
	dt.ItemCount = len(r.dictItems[code])
	return &dt, nil
}

func (r *Repo) SaveDictType(ctx context.Context, dt service.DictType) error {
	if !uuidv7.IsValid(dt.ID) {
		dt.ID = uuidv7.New()
	}
	if r.dbEnabled() {
		row := dictTypeRow{
			ID:          dt.ID,
			Code:        dt.Code,
			Name:        dt.Name,
			Description: dt.Description,
			IsBuiltin:   dt.IsBuiltin,
			IsActive:    dt.IsActive,
			SortOrder:   dt.SortOrder,
			UpdatedAt:   dt.UpdatedAt,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "description", "is_builtin", "is_active", "sort_order", "updated_at"}),
		}).Create(&row).Error
	}
	r.mu.Lock()
	r.dictTypes[dt.Code] = dt
	r.mu.Unlock()
	return nil
}

func (r *Repo) DeleteDictType(ctx context.Context, code string) error {
	if r.dbEnabled() {
		return r.store.DB.WithContext(ctx).Where("code = ?", code).Delete(&dictTypeRow{}).Error
	}
	r.mu.Lock()
	delete(r.dictTypes, code)
	delete(r.dictItems, code)
	r.mu.Unlock()
	return nil
}

func (r *Repo) ListDictItems(ctx context.Context, dictCode string, activeOnly bool) ([]service.DictItem, error) {
	if r.dbEnabled() {
		q := r.store.DB.WithContext(ctx).Where("dict_code = ?", dictCode).Order("sort_order ASC, item_value ASC")
		if activeOnly {
			q = q.Where("is_active = TRUE")
		}
		var rows []dictItemRow
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.DictItem, 0, len(rows))
		for _, row := range rows {
			out = append(out, service.DictItem{
				ID:        row.ID,
				DictCode:  row.DictCode,
				ItemValue: row.ItemValue,
				ItemLabel: row.ItemLabel,
				TagColor:  row.TagColor,
				SortOrder: row.SortOrder,
				IsActive:  row.IsActive,
				Remark:    row.Remark,
				UpdatedAt: row.UpdatedAt,
			})
		}
		return out, nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	items := r.dictItems[dictCode]
	out := make([]service.DictItem, 0, len(items))
	for _, it := range items {
		if activeOnly && !it.IsActive {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

func (r *Repo) SaveDictItem(ctx context.Context, item service.DictItem) error {
	if !uuidv7.IsValid(item.ID) {
		item.ID = uuidv7.New()
	}
	if r.dbEnabled() {
		row := dictItemRow{
			ID:        item.ID,
			DictCode:  item.DictCode,
			ItemValue: item.ItemValue,
			ItemLabel: item.ItemLabel,
			TagColor:  item.TagColor,
			SortOrder: item.SortOrder,
			IsActive:  item.IsActive,
			Remark:    item.Remark,
			UpdatedAt: item.UpdatedAt,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "dict_code"}, {Name: "item_value"}},
			DoUpdates: clause.AssignmentColumns([]string{"item_label", "tag_color", "sort_order", "is_active", "remark", "updated_at"}),
		}).Create(&row).Error
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.dictItems[item.DictCode]
	for i, cur := range list {
		if cur.ID == item.ID || cur.ItemValue == item.ItemValue {
			item.ID = cur.ID
			list[i] = item
			r.dictItems[item.DictCode] = list
			return nil
		}
	}
	r.dictItems[item.DictCode] = append(list, item)
	return nil
}

func (r *Repo) DeleteDictItem(ctx context.Context, dictCode, itemID string) error {
	if r.dbEnabled() {
		if !uuidv7.IsValid(itemID) {
			return errs.NotFound()
		}
		res := r.store.DB.WithContext(ctx).Where("dict_code = ? AND id = ?", dictCode, itemID).Delete(&dictItemRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.dictItems[dictCode]
	for i, cur := range list {
		if cur.ID == itemID {
			r.dictItems[dictCode] = append(list[:i], list[i+1:]...)
			return nil
		}
	}
	return errs.NotFound()
}

func (r *Repo) ListReleases(ctx context.Context) ([]service.AppRelease, error) {
	if r.dbEnabled() {
		var rows []appReleaseRow
		if err := r.store.DB.WithContext(ctx).Order("published_at DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]service.AppRelease, 0, len(rows))
		for _, row := range rows {
			ch := strings.TrimSpace(row.Channel)
			if ch == "" {
				ch = "stable"
			}
			out = append(out, service.AppRelease{
				ID:           row.ID,
				Platform:     row.Platform,
				Channel:      ch,
				Version:      row.Version,
				MinVersion:   row.MinVersion,
				DownloadURL:  row.DownloadURL,
				SHA256:       row.SHA256,
				ReleaseNotes: row.ReleaseNotes,
				IsMandatory:  row.IsMandatory,
				IsActive:     row.IsActive,
				PublishedAt:  row.PublishedAt,
			})
		}
		return out, nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]service.AppRelease, len(r.releases))
	copy(out, r.releases)
	return out, nil
}

func (r *Repo) SaveRelease(ctx context.Context, rel service.AppRelease) error {
	if !uuidv7.IsValid(rel.ID) {
		rel.ID = uuidv7.New()
	}
	if strings.TrimSpace(rel.Channel) == "" {
		rel.Channel = "stable"
	}
	if r.dbEnabled() {
		row := appReleaseRow{
			ID:           rel.ID,
			Platform:     rel.Platform,
			Channel:      rel.Channel,
			Version:      rel.Version,
			MinVersion:   rel.MinVersion,
			DownloadURL:  rel.DownloadURL,
			SHA256:       rel.SHA256,
			ReleaseNotes: rel.ReleaseNotes,
			IsMandatory:  rel.IsMandatory,
			IsActive:     rel.IsActive,
			PublishedAt:  rel.PublishedAt,
		}
		return r.store.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "platform"}, {Name: "version"}},
			DoUpdates: clause.AssignmentColumns([]string{"channel", "min_version", "download_url", "sha256", "release_notes", "is_mandatory", "is_active", "published_at"}),
		}).Create(&row).Error
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for i, cur := range r.releases {
		if cur.ID == rel.ID || (cur.Platform == rel.Platform && cur.Version == rel.Version) {
			rel.ID = cur.ID
			r.releases[i] = rel
			return nil
		}
	}
	r.releases = append(r.releases, rel)
	return nil
}

func (r *Repo) DeleteRelease(ctx context.Context, id string) error {
	if r.dbEnabled() {
		if !uuidv7.IsValid(id) {
			return errs.NotFound()
		}
		res := r.store.DB.WithContext(ctx).Where("id = ?", id).Delete(&appReleaseRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for i, cur := range r.releases {
		if cur.ID == id {
			r.releases = append(r.releases[:i], r.releases[i+1:]...)
			return nil
		}
	}
	return errs.NotFound()
}

func (r *Repo) InsertAuditLog(ctx context.Context, entry service.AuditLog) error {
	if !uuidv7.IsValid(entry.ID) {
		entry.ID = uuidv7.New()
	}
	if r.dbEnabled() {
		var opIDPtr *string
		if uuidv7.IsValid(entry.OperatorID) {
			v := entry.OperatorID
			opIDPtr = &v
		}
		detBytes := []byte("{}")
		if len(entry.Detail) > 0 {
			if b, err := json.Marshal(entry.Detail); err == nil {
				detBytes = b
			}
		}
		row := auditLogRow{
			ID:            entry.ID,
			OperatorID:    opIDPtr,
			OperatorPhone: entry.OperatorPhone,
			Action:        entry.Action,
			TargetType:    entry.TargetType,
			TargetID:      entry.TargetID,
			Detail:        detBytes,
			IP:            entry.IP,
			CreatedAt:     entry.CreatedAt,
		}
		return r.store.DB.WithContext(ctx).Create(&row).Error
	}

	r.mu.Lock()
	r.audits = append([]service.AuditLog{entry}, r.audits...)
	if len(r.audits) > 2000 {
		r.audits = r.audits[:2000]
	}
	r.mu.Unlock()
	return nil
}

func fromAuditLogRow(row auditLogRow) service.AuditLog {
	var det map[string]any
	if len(row.Detail) > 0 {
		_ = json.Unmarshal(row.Detail, &det)
	}
	if det == nil {
		det = map[string]any{}
	}
	opID := ""
	if row.OperatorID != nil {
		opID = *row.OperatorID
	}
	admDisplay := row.OperatorPhone
	if admDisplay == "" {
		admDisplay = opID
	}
	return service.AuditLog{
		ID:            row.ID,
		OperatorID:    opID,
		OperatorPhone: row.OperatorPhone,
		AdminID:       admDisplay,
		Action:        row.Action,
		TargetType:    row.TargetType,
		TargetID:      row.TargetID,
		Detail:        det,
		IP:            row.IP,
		CreatedAt:     row.CreatedAt,
	}
}

func matchAuditLogMemory(item service.AuditLog, actionLower, targetType, kwLower string) bool {
	if actionLower != "" && !strings.Contains(strings.ToLower(item.Action), actionLower) {
		return false
	}
	if targetType != "" && item.TargetType != targetType {
		return false
	}
	if kwLower != "" {
		hay := strings.ToLower(item.OperatorID + " " + item.OperatorPhone + " " + item.AdminID + " " + item.Action + " " + item.TargetID + " " + item.TargetType)
		if !strings.Contains(hay, kwLower) {
			return false
		}
	}
	return true
}

func (r *Repo) ListAuditLogs(ctx context.Context, action, targetType, keyword string, limit int) ([]service.AuditLog, error) {
	if limit <= 0 {
		limit = 1000
	}
	list, _, err := r.ListAuditLogsPage(ctx, action, targetType, keyword, 1, limit)
	return list, err
}

func (r *Repo) ListAuditLogsPage(ctx context.Context, action, targetType, keyword string, page, pageSize int) ([]service.AuditLog, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	if r.dbEnabled() {
		q := r.store.DB.WithContext(ctx).Model(&auditLogRow{})
		if action != "" {
			q = q.Where("action ILIKE ?", "%"+bind.EscapeLike(action)+"%")
		}
		if targetType != "" {
			q = q.Where("target_type = ?", targetType)
		}
		if keyword != "" {
			esc := "%" + bind.EscapeLike(keyword) + "%"
			q = q.Where("(COALESCE(CAST(operator_id AS TEXT), '') ILIKE ? OR operator_phone ILIKE ? OR action ILIKE ? OR target_id ILIKE ? OR target_type ILIKE ?)", esc, esc, esc, esc, esc)
		}
		var total int64
		if err := q.Count(&total).Error; err != nil {
			return nil, 0, err
		}
		if total == 0 || int64(offset) >= total {
			return []service.AuditLog{}, total, nil
		}
		var rows []auditLogRow
		if err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&rows).Error; err != nil {
			return nil, 0, err
		}
		out := make([]service.AuditLog, 0, len(rows))
		for _, row := range rows {
			out = append(out, fromAuditLogRow(row))
		}
		return out, total, nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	actLower := strings.ToLower(action)
	kwLower := strings.ToLower(keyword)
	matched := make([]service.AuditLog, 0, len(r.audits))
	for _, item := range r.audits {
		if matchAuditLogMemory(item, actLower, targetType, kwLower) {
			matched = append(matched, item)
		}
	}
	total := int64(len(matched))
	if offset >= len(matched) {
		return []service.AuditLog{}, total, nil
	}
	end := offset + pageSize
	if end > len(matched) {
		end = len(matched)
	}
	out := make([]service.AuditLog, end-offset)
	copy(out, matched[offset:end])
	return out, total, nil
}
