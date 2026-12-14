package modelgw

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/database"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type providerAccountRow struct {
	ID              string          `gorm:"column:id;primaryKey"`
	ProviderCode    string          `gorm:"column:provider_code"`
	Modality        string          `gorm:"column:modality"`
	VendorPreset    string          `gorm:"column:vendor_preset"`
	Name            string          `gorm:"column:name"`
	BaseURL         string          `gorm:"column:base_url"`
	EncryptedAPIKey string          `gorm:"column:encrypted_api_key"`
	ExtraConfig     []byte          `gorm:"column:extra_config;type:jsonb"`
	Priority        int             `gorm:"column:priority"`
	Weight          int             `gorm:"column:weight"`
	QPSLimit        int             `gorm:"column:qps_limit"`
	CostFactor      decimal.Decimal `gorm:"column:cost_factor;type:numeric(10,4)"`
	SupportedModels []byte          `gorm:"column:supported_models;type:jsonb"`
	ModelMapping    []byte          `gorm:"column:model_mapping;type:jsonb"`
	IsActive        bool            `gorm:"column:is_active"`
	CreatedAt       time.Time       `gorm:"column:created_at"`
	UpdatedAt       time.Time       `gorm:"column:updated_at"`
}

func (providerAccountRow) TableName() string { return "provider_accounts" }

type modelCatalogRow struct {
	ID                      string           `gorm:"column:id;primaryKey"`
	ModelKey                string           `gorm:"column:model_key"`
	DisplayName             string           `gorm:"column:display_name"`
	DisplayNameI18n         []byte           `gorm:"column:display_name_i18n;type:jsonb"`
	MediaType               string           `gorm:"column:media_type"`
	ProviderAccountID       *string          `gorm:"column:provider_account_id"`
	UpstreamModelID         string           `gorm:"column:upstream_model_id"`
	MinTierLevel            int              `gorm:"column:min_tier_level"`
	AllowedPlanCodes        []byte           `gorm:"column:allowed_plan_codes;type:jsonb"`
	Capabilities            []byte           `gorm:"column:capabilities;type:jsonb"`
	PricingRule             []byte           `gorm:"column:pricing_rule;type:jsonb"`
	FollowDefaultMultiplier bool             `gorm:"column:follow_default_multiplier"`
	CustomMultiplier        *decimal.Decimal `gorm:"column:custom_multiplier;type:numeric(10,4)"`
	PriceSyncSource         string           `gorm:"column:price_sync_source"`
	PriceUpdatedAt          *time.Time       `gorm:"column:price_updated_at"`
	SortOrder               int              `gorm:"column:sort_order"`
	IsActive                bool             `gorm:"column:is_active"`
	CreatedAt               time.Time        `gorm:"column:created_at"`
	UpdatedAt               time.Time        `gorm:"column:updated_at"`
}

func (modelCatalogRow) TableName() string { return "model_catalog" }

type modelgwConfigRow struct {
	Key         string    `gorm:"column:key;primaryKey"`
	ValueText   string    `gorm:"column:value_text"`
	Description string    `gorm:"column:description"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (modelgwConfigRow) TableName() string { return "sys_configs" }

const pricingSyncConfigKey = "pricing_sync_full_json"

func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db

	// 1. Load pricing sync config
	var cfgRow modelgwConfigRow
	if err := db.Where("key = ?", pricingSyncConfigKey).First(&cfgRow).Error; err == nil {
		var parsed PricingSyncConfig
		if json.Unmarshal([]byte(cfgRow.ValueText), &parsed) == nil && parsed.PriceSource != "" {
			s.pricingCfg = parsed
		}
	}

	// 2. Load provider accounts
	var accRows []providerAccountRow
	if err := db.Find(&accRows).Error; err != nil {
		return err
	}
	if len(accRows) == 0 {
		if database.ClaimSeedOnce(db, "provider_accounts") {
			for _, acc := range s.accounts {
				s.persistProviderAccountLocked(acc)
			}
		} else {
			s.accounts = make(map[string]*ProviderAccount)
		}
	} else {
		_ = database.ClaimSeedOnce(db, "provider_accounts")
		s.accounts = make(map[string]*ProviderAccount, len(accRows))
		for _, r := range accRows {
			var sup []string
			var mapping map[string]string
			_ = json.Unmarshal(r.SupportedModels, &sup)
			_ = json.Unmarshal(r.ModelMapping, &mapping)
			if mapping == nil {
				mapping = make(map[string]string)
			}
			plainRaw, _ := s.vault.Decrypt(r.EncryptedAPIKey)
			keys := splitPlainKeys(plainRaw)
			keyCnt := max(1, len(keys))
			masked := "****"
			if plainRaw == "sk-seed-placeholder-configure-in-admin" {
				masked = "sk-s****dmin"
			} else if len(keys) > 0 {
				masked = maskKeyPool(keys)
			}
			if _, ok := s.providers[r.ProviderCode]; !ok && r.ProviderCode != "" {
				s.providers[r.ProviderCode] = &declarativeProvider{
					code:              r.ProviderCode,
					mediaHost:         s.mediaHost,
					storage:           s.storage,
					allowDemoFallback: s.allowDemoFallback,
				}
			}
			acc := &ProviderAccount{
				ID:              r.ID,
				Modality:        NormalizeModality(r.Modality),
				ProviderCode:    r.ProviderCode,
				Protocol:        r.ProviderCode,
				VendorPreset:    r.VendorPreset,
				Name:            r.Name,
				BaseURL:         r.BaseURL,
				MaskedAPIKey:    masked,
				KeyCount:        keyCnt,
				Priority:        r.Priority,
				Weight:          r.Weight,
				QPSLimit:        r.QPSLimit,
				CostFactor:      r.CostFactor,
				SupportedModels: sup,
				ModelMapping:    mapping,
				IsActive:        r.IsActive,
				HealthStatus:    "healthy",
				encryptedAPIKey: r.EncryptedAPIKey,
			}
			if !acc.IsActive {
				acc.HealthStatus = "disabled"
			}
			s.accounts[acc.ID] = acc
		}
	}

	// 3. Load model catalog
	var mcRows []modelCatalogRow
	if err := db.Order("sort_order ASC").Find(&mcRows).Error; err != nil {
		return err
	}
	if len(mcRows) == 0 {
		if database.ClaimSeedOnce(db, "model_catalog") {
			for _, m := range s.models {
				s.persistModelLocked(m)
			}
		} else {
			s.models = make(map[string]*ModelCatalogItem)
		}
	} else {
		_ = database.ClaimSeedOnce(db, "model_catalog")
		s.models = make(map[string]*ModelCatalogItem, len(mcRows))
		for _, r := range mcRows {
			var nameI18n map[string]string
			var allowed []string
			var caps ModelCapabilities
			var rule PricingRule
			_ = json.Unmarshal(r.DisplayNameI18n, &nameI18n)
			_ = json.Unmarshal(r.AllowedPlanCodes, &allowed)
			_ = json.Unmarshal(r.Capabilities, &caps)
			_ = json.Unmarshal(r.PricingRule, &rule)
			provAccID := ""
			provCode := ""
			if r.ProviderAccountID != nil {
				provAccID = *r.ProviderAccountID
				if acc, ok := s.accounts[provAccID]; ok {
					provCode = acc.ProviderCode
				}
			}
			s.models[r.ModelKey] = &ModelCatalogItem{
				ID:                      r.ID,
				ModelKey:                r.ModelKey,
				DisplayName:             r.DisplayName,
				DisplayNameI18n:         nameI18n,
				MediaType:               NormalizeModality(r.MediaType),
				ProviderAccountID:       provAccID,
				ProviderCode:            provCode,
				UpstreamModelID:         r.UpstreamModelID,
				MinTierLevel:            r.MinTierLevel,
				AllowedPlanCodes:        allowed,
				Capabilities:            caps,
				PricingRule:             rule,
				FollowDefaultMultiplier: r.FollowDefaultMultiplier,
				CustomMultiplier:        r.CustomMultiplier,
				PriceSyncSource:         r.PriceSyncSource,
				PriceUpdatedAt:          r.PriceUpdatedAt,
				SortOrder:               r.SortOrder,
				IsActive:                r.IsActive,
			}
		}
	}
	return nil
}

func toJSONB(v any, empty string) []byte {
	if v == nil {
		return []byte(empty)
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return []byte(empty)
	}
	return b
}

func (s *Service) persistProviderAccountLocked(acc *ProviderAccount) {
	if s.db == nil || acc == nil {
		return
	}
	now := time.Now()
	cf := acc.CostFactor
	if !cf.IsPositive() {
		cf = dec("1.00")
	}
	row := providerAccountRow{
		ID:              acc.ID,
		ProviderCode:    acc.ProviderCode,
		Modality:        NormalizeModality(acc.Modality),
		VendorPreset:    acc.VendorPreset,
		Name:            acc.Name,
		BaseURL:         acc.BaseURL,
		EncryptedAPIKey: acc.encryptedAPIKey,
		ExtraConfig:     []byte("{}"),
		Priority:        acc.Priority,
		Weight:          acc.Weight,
		QPSLimit:        acc.QPSLimit,
		CostFactor:      cf,
		SupportedModels: toJSONB(acc.SupportedModels, "[]"),
		ModelMapping:    toJSONB(acc.ModelMapping, "{}"),
		IsActive:        acc.IsActive,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	_ = s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"provider_code", "modality", "vendor_preset", "name", "base_url",
			"encrypted_api_key", "priority", "weight", "qps_limit", "cost_factor",
			"supported_models", "model_mapping", "is_active", "updated_at",
		}),
	}).Create(&row).Error
}

func (s *Service) deletePersistedProviderLocked(id string) {
	if s.db == nil {
		return
	}
	_ = s.db.Model(&modelCatalogRow{}).Where("provider_account_id = ?", id).Update("provider_account_id", nil).Error
	_ = s.db.Where("id = ?", id).Delete(&providerAccountRow{}).Error
}

func (s *Service) persistModelLocked(item *ModelCatalogItem) {
	if s.db == nil || item == nil {
		return
	}
	now := time.Now()
	var provAccPtr *string
	if strings.TrimSpace(item.ProviderAccountID) != "" {
		if _, ok := s.accounts[item.ProviderAccountID]; ok {
			pid := item.ProviderAccountID
			provAccPtr = &pid
		}
	}
	row := modelCatalogRow{
		ID:                      item.ID,
		ModelKey:                item.ModelKey,
		DisplayName:             item.DisplayName,
		DisplayNameI18n:         toJSONB(item.DisplayNameI18n, "{}"),
		MediaType:               NormalizeModality(item.MediaType),
		ProviderAccountID:       provAccPtr,
		UpstreamModelID:         item.UpstreamModelID,
		MinTierLevel:            item.MinTierLevel,
		AllowedPlanCodes:        toJSONB(item.AllowedPlanCodes, "[]"),
		Capabilities:            toJSONB(item.Capabilities, "{}"),
		PricingRule:             toJSONB(item.PricingRule, "{}"),
		FollowDefaultMultiplier: item.FollowDefaultMultiplier,
		CustomMultiplier:        item.CustomMultiplier,
		PriceSyncSource:         item.PriceSyncSource,
		PriceUpdatedAt:          item.PriceUpdatedAt,
		SortOrder:               item.SortOrder,
		IsActive:                item.IsActive,
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	_ = s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "model_key"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"display_name", "display_name_i18n", "media_type", "provider_account_id",
			"upstream_model_id", "min_tier_level", "allowed_plan_codes", "capabilities",
			"pricing_rule", "follow_default_multiplier", "custom_multiplier",
			"price_sync_source", "price_updated_at", "sort_order", "is_active", "updated_at",
		}),
	}).Create(&row).Error
}

func (s *Service) deletePersistedModelLocked(modelKey string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("model_key = ?", modelKey).Delete(&modelCatalogRow{}).Error
}

func (s *Service) persistPricingSyncConfigLocked() {
	if s.db == nil {
		return
	}
	raw, err := json.Marshal(s.pricingCfg)
	if err != nil {
		return
	}
	row := modelgwConfigRow{
		Key:         pricingSyncConfigKey,
		ValueText:   string(raw),
		Description: "Serialized public model pricing sync configuration",
		UpdatedAt:   time.Now(),
	}
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}
