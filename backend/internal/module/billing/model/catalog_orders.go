package model

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	billingservice "halo-canvas/internal/module/billing/service"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

// ---------------- PG Row Definitions for Catalog, Subscriptions, Devices, Orders, Redeems, Invoices ----------------

type planRow struct {
	ID               string           `gorm:"column:id;primaryKey"`
	Code             string           `gorm:"column:code"`
	TierLevel        int              `gorm:"column:tier_level"`
	Name             string           `gorm:"column:name"`
	NameI18n         string           `gorm:"column:name_i18n;type:jsonb"`
	Description      string           `gorm:"column:description"`
	DescriptionI18n  string           `gorm:"column:description_i18n;type:jsonb"`
	DurationUnit     string           `gorm:"column:duration_unit"`
	DurationValue    int              `gorm:"column:duration_value"`
	IsPurchasable    bool             `gorm:"column:is_purchasable"`
	PriceYuan        decimal.Decimal  `gorm:"column:price_yuan"`
	PromoPriceYuan   *decimal.Decimal `gorm:"column:promo_price_yuan"`
	PromoLimit       int              `gorm:"column:promo_limit"`
	PromoReserved    int              `gorm:"column:promo_reserved"`
	PromoSold        int              `gorm:"column:promo_sold"`
	InitialGrantYuan decimal.Decimal  `gorm:"column:initial_grant_yuan"`
	CycleGrantYuan   decimal.Decimal  `gorm:"column:cycle_grant_yuan"`
	GrantCyclesLimit int              `gorm:"column:grant_cycles_limit"`
	EntitlementsJSON string           `gorm:"column:entitlements;type:jsonb"`
	SortOrder        int              `gorm:"column:sort_order"`
	IsRecommended    bool             `gorm:"column:is_recommended"`
	IsActive         bool             `gorm:"column:is_active"`
	UpdatedAt        time.Time        `gorm:"column:updated_at"`
}

func (planRow) TableName() string { return "plans" }

func (r planRow) toDomain() billingservice.Plan {
	nameMap := map[string]string{}
	descMap := map[string]string{}
	var ent crypto.EntitlementSet
	_ = json.Unmarshal([]byte(r.NameI18n), &nameMap)
	_ = json.Unmarshal([]byte(r.DescriptionI18n), &descMap)
	_ = json.Unmarshal([]byte(r.EntitlementsJSON), &ent)
	return billingservice.Plan{
		ID:               r.ID,
		Code:             r.Code,
		TierLevel:        r.TierLevel,
		Name:             r.Name,
		NameI18n:         nameMap,
		Description:      r.Description,
		DescriptionI18n:  descMap,
		DurationUnit:     r.DurationUnit,
		DurationValue:    r.DurationValue,
		IsPurchasable:    r.IsPurchasable,
		PriceYuan:        r.PriceYuan.Round(2),
		PromoPriceYuan:   r.PromoPriceYuan,
		PromoLimit:       r.PromoLimit,
		PromoReserved:    r.PromoReserved,
		PromoSold:        r.PromoSold,
		InitialGrantYuan: r.InitialGrantYuan.Round(2),
		CycleGrantYuan:   r.CycleGrantYuan.Round(2),
		GrantCyclesLimit: r.GrantCyclesLimit,
		Entitlements:     ent,
		SortOrder:        r.SortOrder,
		IsRecommended:    r.IsRecommended,
		IsActive:         r.IsActive,
	}
}

type packRow struct {
	ID           string          `gorm:"column:id;primaryKey"`
	Code         string          `gorm:"column:code"`
	Name         string          `gorm:"column:name"`
	NameI18n     string          `gorm:"column:name_i18n;type:jsonb"`
	AmountYuan   decimal.Decimal `gorm:"column:amount_yuan"`
	BonusYuan    decimal.Decimal `gorm:"column:bonus_yuan"`
	PriceYuan    decimal.Decimal `gorm:"column:price_yuan"`
	MinTierLevel int             `gorm:"column:min_tier_level"`
	SortOrder    int             `gorm:"column:sort_order"`
	IsActive     bool            `gorm:"column:is_active"`
	UpdatedAt    time.Time       `gorm:"column:updated_at"`
}

func (packRow) TableName() string { return "credit_packs" }

func (r packRow) toDomain() billingservice.CreditPack {
	nameMap := map[string]string{}
	_ = json.Unmarshal([]byte(r.NameI18n), &nameMap)
	return billingservice.CreditPack{
		ID:           r.ID,
		Code:         r.Code,
		Name:         r.Name,
		NameI18n:     nameMap,
		AmountYuan:   r.AmountYuan.Round(2),
		BonusYuan:    r.BonusYuan.Round(2),
		PriceYuan:    r.PriceYuan.Round(2),
		MinTierLevel: r.MinTierLevel,
		SortOrder:    r.SortOrder,
		IsActive:     r.IsActive,
	}
}

type subRow struct {
	ID                       string          `gorm:"column:id;primaryKey"`
	UserID                   string          `gorm:"column:user_id"`
	PlanCode                 string          `gorm:"column:plan_code"`
	TierLevel                int             `gorm:"column:tier_level"`
	OrderID                  *string         `gorm:"column:order_id"`
	PaidAmountYuan           decimal.Decimal `gorm:"column:paid_amount_yuan"`
	Source                   string          `gorm:"column:source"`
	Status                   string          `gorm:"column:status"`
	UpgradedToID             *string         `gorm:"column:upgraded_to_id"`
	StartedAt                time.Time       `gorm:"column:started_at"`
	ExpiresAt                *time.Time      `gorm:"column:expires_at"`
	NextGrantAt              *time.Time      `gorm:"column:next_grant_at"`
	MaxGrantCycles           int             `gorm:"column:max_grant_cycles"`
	GrantedCycles            int             `gorm:"column:granted_cycles"`
	TotalGrantedYuan         decimal.Decimal `gorm:"column:total_granted_yuan"`
	CurrentCycleGrantYuan    decimal.Decimal `gorm:"column:current_cycle_grant_yuan"`
	CurrentCycleConsumedYuan decimal.Decimal `gorm:"column:current_cycle_consumed_yuan"`
	RebindUsedCount          int             `gorm:"column:rebind_used_count"`
	RebindResetAt            *time.Time      `gorm:"column:rebind_reset_at"`
	CreatedAt                time.Time       `gorm:"column:created_at"`
	UpdatedAt                time.Time       `gorm:"column:updated_at"`
}

func (subRow) TableName() string { return "subscriptions" }

func (r subRow) toDomain() billingservice.Subscription {
	out := billingservice.Subscription{
		ID:                       r.ID,
		UserID:                   r.UserID,
		PlanCode:                 r.PlanCode,
		TierLevel:                r.TierLevel,
		PaidAmountYuan:           r.PaidAmountYuan.Round(2),
		Source:                   r.Source,
		Status:                   r.Status,
		StartedAt:                r.StartedAt,
		ExpiresAt:                r.ExpiresAt,
		NextGrantAt:              r.NextGrantAt,
		MaxGrantCycles:           r.MaxGrantCycles,
		GrantedCycles:            r.GrantedCycles,
		TotalGrantedYuan:         r.TotalGrantedYuan.Round(6),
		CurrentCycleGrantYuan:    r.CurrentCycleGrantYuan.Round(6),
		CurrentCycleConsumedYuan: r.CurrentCycleConsumedYuan.Round(6),
		RebindUsedCount:          r.RebindUsedCount,
		RebindResetAt:            r.RebindResetAt,
	}
	if r.OrderID != nil {
		out.OrderID = *r.OrderID
	}
	if r.UpgradedToID != nil {
		out.UpgradedToID = *r.UpgradedToID
	}
	return out
}

type deviceRow struct {
	ID                string     `gorm:"column:id;primaryKey"`
	UserID            string     `gorm:"column:user_id"`
	DeviceFingerprint string     `gorm:"column:device_fingerprint"`
	DeviceName        string     `gorm:"column:device_name"`
	Platform          string     `gorm:"column:platform"`
	IsActive          bool       `gorm:"column:is_active"`
	BoundAt           time.Time  `gorm:"column:bound_at"`
	LastSeenAt        time.Time  `gorm:"column:last_seen_at"`
	UnboundAt         *time.Time `gorm:"column:unbound_at"`
}

func (deviceRow) TableName() string { return "user_devices" }

type orderRow struct {
	ID           string          `gorm:"column:id;primaryKey"`
	OrderNo      string          `gorm:"column:order_no"`
	UserID       string          `gorm:"column:user_id"`
	OrderType    string          `gorm:"column:order_type"`
	TargetCode   string          `gorm:"column:target_code"`
	OriginalYuan decimal.Decimal `gorm:"column:original_yuan"`
	DiscountYuan decimal.Decimal `gorm:"column:discount_yuan"`
	PayableYuan  decimal.Decimal `gorm:"column:payable_yuan"`
	IsPromo      bool            `gorm:"column:is_promo"`
	TosVersion   string          `gorm:"column:tos_version"`
	PayChannel   string          `gorm:"column:pay_channel"`
	ChannelTxID  string          `gorm:"column:channel_tx_id"`
	CodeURL      string          `gorm:"column:code_url"`
	Status       string          `gorm:"column:status"`
	ExpiresAt    time.Time       `gorm:"column:expires_at"`
	PaidAt       *time.Time      `gorm:"column:paid_at"`
	RefundedAt   *time.Time      `gorm:"column:refunded_at"`
	RefundReason string          `gorm:"column:refund_reason"`
	RefundTxID   string          `gorm:"column:refund_tx_id"`
	CreatedAt    time.Time       `gorm:"column:created_at"`
	UpdatedAt    time.Time       `gorm:"column:updated_at"`
}

func (orderRow) TableName() string { return "orders" }

func (r orderRow) toDomain() billingservice.Order {
	return billingservice.Order{
		ID:           r.ID,
		OrderNo:      r.OrderNo,
		UserID:       r.UserID,
		OrderType:    r.OrderType,
		TargetCode:   r.TargetCode,
		OriginalYuan: r.OriginalYuan.Round(2),
		DiscountYuan: r.DiscountYuan.Round(2),
		PayableYuan:  r.PayableYuan.Round(2),
		IsPromo:      r.IsPromo,
		TosVersion:   r.TosVersion,
		PayChannel:   r.PayChannel,
		ChannelTxID:  r.ChannelTxID,
		CodeURL:      r.CodeURL,
		Status:       r.Status,
		ExpiresAt:    r.ExpiresAt,
		PaidAt:       r.PaidAt,
		RefundedAt:   r.RefundedAt,
		RefundReason: r.RefundReason,
		RefundTxID:   r.RefundTxID,
		CreatedAt:    r.CreatedAt,
	}
}

type redeemCodeRow struct {
	ID         string          `gorm:"column:id;primaryKey"`
	BatchNo    string          `gorm:"column:batch_no"`
	CodeHash   string          `gorm:"column:code_hash"`
	RewardType string          `gorm:"column:reward_type"`
	PlanCode   string          `gorm:"column:plan_code"`
	GrantYuan  decimal.Decimal `gorm:"column:grant_yuan"`
	MaxUses    int             `gorm:"column:max_uses"`
	UsedCount  int             `gorm:"column:used_count"`
	IsActive   bool            `gorm:"column:is_active"`
	ExpiresAt  *time.Time      `gorm:"column:expires_at"`
	CreatedAt  time.Time       `gorm:"column:created_at"`
}

func (redeemCodeRow) TableName() string { return "redeem_codes" }

type invoiceRow struct {
	ID         string          `gorm:"column:id;primaryKey"`
	UserID     string          `gorm:"column:user_id"`
	OrderNo    string          `gorm:"column:order_no"`
	InvoiceNo  string          `gorm:"column:invoice_no"`
	TitleType  string          `gorm:"column:title_type"`
	TitleName  string          `gorm:"column:title_name"`
	TaxNo      string          `gorm:"column:tax_no"`
	AmountYuan decimal.Decimal `gorm:"column:amount_yuan"`
	Email      string          `gorm:"column:email"`
	Remark     string          `gorm:"column:remark"`
	Status     string          `gorm:"column:status"`
	PDFFileID  string          `gorm:"column:pdf_file_id"`
	EmailSent  bool            `gorm:"column:email_sent"`
	EmailError string          `gorm:"column:email_error"`
	IssuedAt   *time.Time      `gorm:"column:issued_at"`
	CreatedAt  time.Time       `gorm:"column:created_at"`
}

func (invoiceRow) TableName() string { return "invoice_requests" }

func (r invoiceRow) toDomain() billingservice.InvoiceRequest {
	return billingservice.InvoiceRequest{
		ID:         r.ID,
		UserID:     r.UserID,
		OrderNo:    r.OrderNo,
		InvoiceNo:  r.InvoiceNo,
		TitleType:  r.TitleType,
		TitleName:  r.TitleName,
		TaxNo:      r.TaxNo,
		AmountYuan: r.AmountYuan.Round(2),
		Email:      r.Email,
		Remark:     r.Remark,
		Status:     r.Status,
		PDFFileID:  r.PDFFileID,
		EmailSent:  r.EmailSent,
		EmailError: r.EmailError,
		IssuedAt:   r.IssuedAt,
		CreatedAt:  r.CreatedAt,
	}
}

// ---------------- Plans & Packs ----------------

func (s *Store) ListPlans(ctx context.Context) ([]billingservice.Plan, error) {
	if s.pgEnabled() {
		var rows []planRow
		if err := s.db.DB.WithContext(ctx).Order("sort_order ASC, tier_level ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.Plan, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.Plan, 0, len(s.plans))
	for _, p := range s.plans {
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) GetPlan(ctx context.Context, code string) (*billingservice.Plan, bool) {
	clean := strings.ToLower(strings.TrimSpace(code))
	if s.pgEnabled() {
		var r planRow
		if err := s.db.DB.WithContext(ctx).Where("code = ?", clean).First(&r).Error; err != nil {
			return nil, false
		}
		dom := r.toDomain()
		return &dom, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[clean]
	if !ok {
		return nil, false
	}
	return &p, true
}

func (s *Store) SavePlan(ctx context.Context, p billingservice.Plan) error {
	if s.pgEnabled() {
		nameJSON, _ := json.Marshal(nonNilMap(p.NameI18n))
		descJSON, _ := json.Marshal(nonNilMap(p.DescriptionI18n))
		entJSON, _ := json.Marshal(p.Entitlements)
		row := planRow{
			ID:               p.ID,
			Code:             p.Code,
			TierLevel:        p.TierLevel,
			Name:             p.Name,
			NameI18n:         string(nameJSON),
			Description:      p.Description,
			DescriptionI18n:  string(descJSON),
			DurationUnit:     p.DurationUnit,
			DurationValue:    p.DurationValue,
			IsPurchasable:    p.IsPurchasable,
			PriceYuan:        p.PriceYuan,
			PromoPriceYuan:   p.PromoPriceYuan,
			PromoLimit:       p.PromoLimit,
			PromoReserved:    p.PromoReserved,
			PromoSold:        p.PromoSold,
			InitialGrantYuan: p.InitialGrantYuan,
			CycleGrantYuan:   p.CycleGrantYuan,
			GrantCyclesLimit: p.GrantCyclesLimit,
			EntitlementsJSON: string(entJSON),
			SortOrder:        p.SortOrder,
			IsRecommended:    p.IsRecommended,
			IsActive:         p.IsActive,
			UpdatedAt:        time.Now().UTC(),
		}
		return s.db.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"tier_level", "name", "name_i18n", "description", "description_i18n",
				"duration_unit", "duration_value", "is_purchasable", "price_yuan",
				"promo_price_yuan", "promo_limit", "initial_grant_yuan", "cycle_grant_yuan",
				"grant_cycles_limit", "entitlements", "sort_order", "is_recommended", "is_active", "updated_at",
			}),
		}).Create(&row).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plans[p.Code] = p
	return nil
}

func (s *Store) DeletePlan(ctx context.Context, code string) error {
	if s.pgEnabled() {
		var inUse int64
		_ = s.db.DB.WithContext(ctx).Model(&subRow{}).Where("plan_code = ? AND status = 'active'", code).Count(&inUse).Error
		if inUse > 0 {
			return errs.Conflict(errs.CodeResourceInUse)
		}
		res := s.db.DB.WithContext(ctx).Where("code = ?", code).Delete(&planRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sub := range s.subs {
		if sub.PlanCode == code && sub.Status == "active" {
			return errs.Conflict(errs.CodeResourceInUse)
		}
	}
	if _, ok := s.plans[code]; !ok {
		return errs.NotFound()
	}
	delete(s.plans, code)
	return nil
}

func (s *Store) ListPacks(ctx context.Context) ([]billingservice.CreditPack, error) {
	if s.pgEnabled() {
		var rows []packRow
		if err := s.db.DB.WithContext(ctx).Order("sort_order ASC, price_yuan ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.CreditPack, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.CreditPack, 0, len(s.packs))
	for _, pk := range s.packs {
		out = append(out, pk)
	}
	return out, nil
}

func (s *Store) GetPack(ctx context.Context, code string) (*billingservice.CreditPack, bool) {
	clean := strings.ToLower(strings.TrimSpace(code))
	if s.pgEnabled() {
		var r packRow
		if err := s.db.DB.WithContext(ctx).Where("code = ?", clean).First(&r).Error; err != nil {
			return nil, false
		}
		dom := r.toDomain()
		return &dom, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pk, ok := s.packs[clean]
	if !ok {
		return nil, false
	}
	return &pk, true
}

func (s *Store) SavePack(ctx context.Context, pk billingservice.CreditPack) error {
	if s.pgEnabled() {
		nameJSON, _ := json.Marshal(nonNilMap(pk.NameI18n))
		row := packRow{
			ID:           pk.ID,
			Code:         pk.Code,
			Name:         pk.Name,
			NameI18n:     string(nameJSON),
			AmountYuan:   pk.AmountYuan,
			BonusYuan:    pk.BonusYuan,
			PriceYuan:    pk.PriceYuan,
			MinTierLevel: pk.MinTierLevel,
			SortOrder:    pk.SortOrder,
			IsActive:     pk.IsActive,
			UpdatedAt:    time.Now().UTC(),
		}
		return s.db.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name", "name_i18n", "amount_yuan", "bonus_yuan", "price_yuan", "min_tier_level", "sort_order", "is_active", "updated_at",
			}),
		}).Create(&row).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.packs[pk.Code] = pk
	return nil
}

func (s *Store) DeletePack(ctx context.Context, code string) error {
	if s.pgEnabled() {
		res := s.db.DB.WithContext(ctx).Where("code = ?", code).Delete(&packRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.packs[code]; !ok {
		return errs.NotFound()
	}
	delete(s.packs, code)
	return nil
}

// ---------------- Subscriptions, Trial & Devices ----------------

func (s *Store) GetActiveSubscription(ctx context.Context, userID string, now time.Time) (*billingservice.Subscription, error) {
	if s.pgEnabled() {
		var r subRow
		err := s.db.DB.WithContext(ctx).Where("user_id = ? AND status = 'active'", userID).First(&r).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil, nil
			}
			return nil, err
		}
		if r.ExpiresAt != nil && !r.ExpiresAt.After(now) {
			_ = s.db.DB.WithContext(ctx).Model(&subRow{}).Where("id = ?", r.ID).Updates(map[string]any{
				"status":     "expired",
				"updated_at": now,
			}).Error
			return nil, nil
		}
		dom := r.toDomain()
		return &dom, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := s.activeSubLocked(userID, now)
	if sub == nil {
		return nil, nil
	}
	cp := *sub
	return &cp, nil
}

func (s *Store) activeSubLocked(userID string, now time.Time) *billingservice.Subscription {
	for _, sub := range s.subs {
		if sub.UserID == userID && sub.Status == "active" {
			if sub.ExpiresAt != nil && !sub.ExpiresAt.After(now) {
				sub.Status = "expired"
				continue
			}
			return sub
		}
	}
	return nil
}

func (s *Store) ListAllSubscriptions(ctx context.Context) ([]billingservice.Subscription, error) {
	if s.pgEnabled() {
		var rows []subRow
		if err := s.db.DB.WithContext(ctx).Order("created_at DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.Subscription, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.Subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		out = append(out, *sub)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	return out, nil
}

func (s *Store) DeleteSubscription(ctx context.Context, id string) error {
	if s.pgEnabled() {
		res := s.db.DB.WithContext(ctx).Where("id = ?", id).Delete(&subRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[id]; !ok {
		return errs.NotFound()
	}
	delete(s.subs, id)
	return nil
}

func (s *Store) ActivateTrial(ctx context.Context, userID, deviceFP, clientIP string, plan billingservice.Plan, now time.Time) (*billingservice.Subscription, error) {
	if s.pgEnabled() {
		var out billingservice.Subscription
		err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var devClaimed int64
			if err := tx.Table("trial_device_claims").Where("device_fingerprint = ? OR user_id = ?", deviceFP, userID).Count(&devClaimed).Error; err != nil {
				return err
			}
			if devClaimed > 0 {
				return errs.Conflict(errs.CodeTrialAlreadyClaimed)
			}
			var existingSub int64
			if err := tx.Model(&subRow{}).Where("user_id = ? AND status = 'active'", userID).Count(&existingSub).Error; err != nil {
				return err
			}
			if existingSub > 0 {
				return errs.Conflict(errs.CodeSubscriptionHigherTier)
			}
			if err := tx.Exec(`
				INSERT INTO trial_device_claims (device_fingerprint, user_id, claim_ip, claimed_at)
				VALUES ($1, $2, $3, $4)
			`, deviceFP, userID, clientIP, now).Error; err != nil {
				return errs.Conflict(errs.CodeTrialAlreadyClaimed)
			}

			sub, grantYuan := buildActivatedSubscription(userID, "", decimal.Zero, "trial", plan, now)
			r := domainToSubRow(sub, now)
			if err := tx.Create(&r).Error; err != nil {
				return err
			}
			if grantYuan.IsPositive() {
				if err := postCreditInTxPG(tx, userID, "sub_init:"+sub.ID, "grant", grantYuan, "", "", "trial_grant", "26h trial credit grant", now); err != nil {
					return err
				}
			}
			out = sub
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &out, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, claimed := s.trialDevices[deviceFP]; claimed {
		return nil, errs.Conflict(errs.CodeTrialAlreadyClaimed)
	}
	for _, u := range s.trialDevices {
		if u == userID {
			return nil, errs.Conflict(errs.CodeTrialAlreadyClaimed)
		}
	}
	if s.activeSubLocked(userID, now) != nil {
		return nil, errs.Conflict(errs.CodeSubscriptionHigherTier)
	}
	s.trialDevices[deviceFP] = userID
	sub, grantYuan := buildActivatedSubscription(userID, "", decimal.Zero, "trial", plan, now)
	s.subs[sub.ID] = &sub
	if grantYuan.IsPositive() {
		s.postCreditLocked(userID, "sub_init:"+sub.ID, "grant", grantYuan, "", "", "trial_grant", "26h trial credit grant", now)
	}
	return &sub, nil
}

func buildActivatedSubscription(userID, orderID string, paidYuan decimal.Decimal, source string, plan billingservice.Plan, now time.Time) (billingservice.Subscription, decimal.Decimal) {
	exp := billingservice.CalculatePlanExpiry(plan, now)
	grantNow := plan.InitialGrantYuan.Round(6)
	grantedCycles := 0
	var nextGrantAt *time.Time
	cycleGrant := decimal.Zero

	if plan.GrantCyclesLimit > 0 {
		grantedCycles = 1
		cycleGrant = plan.CycleGrantYuan.Round(6)
		grantNow = grantNow.Add(cycleGrant).Round(6)
		if plan.GrantCyclesLimit > 1 {
			nxt := now.Add(billingservice.CycleWindow)
			nextGrantAt = &nxt
		}
	} else if grantNow.IsPositive() {
		cycleGrant = grantNow
	}

	var rebindReset *time.Time
	if exp == nil {
		rst := now.Add(365 * 24 * time.Hour)
		rebindReset = &rst
	}

	sub := billingservice.Subscription{
		ID:                       uuidv7.New(),
		UserID:                   userID,
		PlanCode:                 plan.Code,
		TierLevel:                plan.TierLevel,
		OrderID:                  orderID,
		PaidAmountYuan:           paidYuan.Round(2),
		Source:                   source,
		Status:                   "active",
		StartedAt:                now,
		ExpiresAt:                exp,
		NextGrantAt:              nextGrantAt,
		MaxGrantCycles:           plan.GrantCyclesLimit,
		GrantedCycles:            grantedCycles,
		TotalGrantedYuan:         grantNow,
		CurrentCycleGrantYuan:    cycleGrant,
		CurrentCycleConsumedYuan: decimal.Zero,
		RebindUsedCount:          0,
		RebindResetAt:            rebindReset,
	}
	return sub, grantNow
}

func domainToSubRow(sub billingservice.Subscription, now time.Time) subRow {
	return subRow{
		ID:                       sub.ID,
		UserID:                   sub.UserID,
		PlanCode:                 sub.PlanCode,
		TierLevel:                sub.TierLevel,
		OrderID:                  nullableUUIDPtr(sub.OrderID),
		PaidAmountYuan:           sub.PaidAmountYuan,
		Source:                   sub.Source,
		Status:                   sub.Status,
		UpgradedToID:             nullableUUIDPtr(sub.UpgradedToID),
		StartedAt:                sub.StartedAt,
		ExpiresAt:                sub.ExpiresAt,
		NextGrantAt:              sub.NextGrantAt,
		MaxGrantCycles:           sub.MaxGrantCycles,
		GrantedCycles:            sub.GrantedCycles,
		TotalGrantedYuan:         sub.TotalGrantedYuan,
		CurrentCycleGrantYuan:    sub.CurrentCycleGrantYuan,
		CurrentCycleConsumedYuan: sub.CurrentCycleConsumedYuan,
		RebindUsedCount:          sub.RebindUsedCount,
		RebindResetAt:            sub.RebindResetAt,
		CreatedAt:                now,
		UpdatedAt:                now,
	}
}

func (s *Store) ListDevices(ctx context.Context, userID string) ([]billingservice.DeviceRecord, error) {
	if s.pgEnabled() {
		var rows []deviceRow
		if err := s.db.DB.WithContext(ctx).Where("user_id = ? AND is_active = TRUE", userID).Order("bound_at ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.DeviceRecord, 0, len(rows))
		for _, r := range rows {
			out = append(out, billingservice.DeviceRecord{
				ID:                r.ID,
				UserID:            r.UserID,
				DeviceFingerprint: r.DeviceFingerprint,
				DeviceName:        r.DeviceName,
				Platform:          r.Platform,
				IsActive:          r.IsActive,
				BoundAt:           r.BoundAt,
				LastSeenAt:        r.LastSeenAt,
			})
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.DeviceRecord, 0)
	for _, d := range s.devices[userID] {
		if d.IsActive {
			out = append(out, d)
		}
	}
	return out, nil
}

func (s *Store) BindDeviceWithLimit(ctx context.Context, dev billingservice.DeviceRecord, maxDevices int, now time.Time) ([]billingservice.DeviceRecord, error) {
	if maxDevices <= 0 {
		maxDevices = 1
	}
	if s.pgEnabled() {
		var out []billingservice.DeviceRecord
		err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if _, err := s.ensureWalletPG(tx, dev.UserID, now); err != nil {
				return err
			}
			var w walletRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", dev.UserID).First(&w).Error; err != nil {
				return err
			}
			var rows []deviceRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND is_active = TRUE", dev.UserID).Order("bound_at ASC").Find(&rows).Error; err != nil {
				return err
			}
			alreadyBound := false
			for _, r := range rows {
				if r.DeviceFingerprint == dev.DeviceFingerprint {
					alreadyBound = true
					break
				}
			}
			if !alreadyBound && len(rows) >= maxDevices {
				return errs.Conflict(errs.CodeDeviceLimitReached, map[string]string{
					"max_devices": fmt.Sprintf("%d", maxDevices),
				})
			}
			if err := tx.Exec(`
				INSERT INTO user_devices (id, user_id, device_fingerprint, device_name, platform, is_active, bound_at, last_seen_at)
				VALUES ($1, $2, $3, $4, $5, TRUE, $6, $6)
				ON CONFLICT (user_id, device_fingerprint) DO UPDATE
				SET device_name = EXCLUDED.device_name,
				    platform = EXCLUDED.platform,
				    is_active = TRUE,
				    last_seen_at = EXCLUDED.last_seen_at,
				    unbound_at = NULL
			`, dev.ID, dev.UserID, dev.DeviceFingerprint, dev.DeviceName, dev.Platform, dev.LastSeenAt).Error; err != nil {
				return err
			}
			var updated []deviceRow
			if err := tx.Where("user_id = ? AND is_active = TRUE", dev.UserID).Order("bound_at ASC").Find(&updated).Error; err != nil {
				return err
			}
			out = make([]billingservice.DeviceRecord, 0, len(updated))
			for _, r := range updated {
				out = append(out, billingservice.DeviceRecord{
					ID:                r.ID,
					UserID:            r.UserID,
					DeviceFingerprint: r.DeviceFingerprint,
					DeviceName:        r.DeviceName,
					Platform:          r.Platform,
					IsActive:          r.IsActive,
					BoundAt:           r.BoundAt,
					LastSeenAt:        r.LastSeenAt,
				})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.ensureWalletLocked(dev.UserID, now)
	list := s.devices[dev.UserID]
	activeCount := 0
	foundIdx := -1
	for i := range list {
		if list[i].DeviceFingerprint == dev.DeviceFingerprint {
			foundIdx = i
		}
		if list[i].IsActive {
			activeCount++
		}
	}
	alreadyActive := foundIdx >= 0 && list[foundIdx].IsActive
	if !alreadyActive && activeCount >= maxDevices {
		return nil, errs.Conflict(errs.CodeDeviceLimitReached, map[string]string{
			"max_devices": fmt.Sprintf("%d", maxDevices),
		})
	}
	if foundIdx >= 0 {
		list[foundIdx].IsActive = true
		list[foundIdx].DeviceName = dev.DeviceName
		list[foundIdx].Platform = dev.Platform
		list[foundIdx].LastSeenAt = dev.LastSeenAt
		s.devices[dev.UserID] = list
	} else {
		s.devices[dev.UserID] = append(list, dev)
	}
	out := make([]billingservice.DeviceRecord, 0, len(s.devices[dev.UserID]))
	for _, d := range s.devices[dev.UserID] {
		if d.IsActive {
			out = append(out, d)
		}
	}
	return out, nil
}

func (s *Store) SaveDevice(ctx context.Context, dev billingservice.DeviceRecord) error {
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Exec(`
			INSERT INTO user_devices (id, user_id, device_fingerprint, device_name, platform, is_active, bound_at, last_seen_at)
			VALUES ($1, $2, $3, $4, $5, TRUE, $6, $6)
			ON CONFLICT (user_id, device_fingerprint) DO UPDATE
			SET device_name = EXCLUDED.device_name,
			    platform = EXCLUDED.platform,
			    is_active = TRUE,
			    last_seen_at = EXCLUDED.last_seen_at,
			    unbound_at = NULL
		`, dev.ID, dev.UserID, dev.DeviceFingerprint, dev.DeviceName, dev.Platform, dev.LastSeenAt).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.devices[dev.UserID]
	for i := range list {
		if list[i].DeviceFingerprint == dev.DeviceFingerprint {
			list[i].IsActive = true
			list[i].DeviceName = dev.DeviceName
			list[i].Platform = dev.Platform
			list[i].LastSeenAt = dev.LastSeenAt
			s.devices[dev.UserID] = list
			return nil
		}
	}
	s.devices[dev.UserID] = append(list, dev)
	return nil
}

func (s *Store) RebindDevice(ctx context.Context, userID, oldFP string, newDev billingservice.DeviceRecord, maxRebinds int, now time.Time) error {
	if maxRebinds <= 0 {
		return errs.Forbidden(errs.CodeDeviceRebindExhausted)
	}
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var sub subRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND status = 'active'", userID).First(&sub).Error; err != nil {
				return errs.Forbidden(errs.CodeDeviceRebindExhausted)
			}
			domSub := sub.toDomain()
			billingservice.RefreshLifetimeRebindWindow(&domSub, now)
			if domSub.RebindUsedCount >= maxRebinds {
				return errs.Conflict(errs.CodeDeviceRebindExhausted)
			}
			res := tx.Model(&deviceRow{}).Where("user_id = ? AND device_fingerprint = ? AND is_active = TRUE", userID, oldFP).Updates(map[string]any{
				"is_active":  false,
				"unbound_at": now,
			})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errs.NotFound()
			}
			if err := tx.Exec(`
				INSERT INTO user_devices (id, user_id, device_fingerprint, device_name, platform, is_active, bound_at, last_seen_at)
				VALUES ($1, $2, $3, $4, $5, TRUE, $6, $6)
				ON CONFLICT (user_id, device_fingerprint) DO UPDATE
				SET device_name = EXCLUDED.device_name,
				    platform = EXCLUDED.platform,
				    is_active = TRUE,
				    bound_at = EXCLUDED.bound_at,
				    last_seen_at = EXCLUDED.last_seen_at,
				    unbound_at = NULL
			`, newDev.ID, userID, newDev.DeviceFingerprint, newDev.DeviceName, newDev.Platform, now).Error; err != nil {
				return err
			}
			return tx.Model(&subRow{}).Where("id = ?", sub.ID).Updates(map[string]any{
				"rebind_used_count": domSub.RebindUsedCount + 1,
				"rebind_reset_at":   domSub.RebindResetAt,
				"updated_at":        now,
			}).Error
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	sub := s.activeSubLocked(userID, now)
	if sub == nil {
		return errs.Forbidden(errs.CodeDeviceRebindExhausted)
	}
	billingservice.RefreshLifetimeRebindWindow(sub, now)
	if sub.RebindUsedCount >= maxRebinds {
		return errs.Conflict(errs.CodeDeviceRebindExhausted)
	}
	found := false
	list := s.devices[userID]
	for i := range list {
		if list[i].DeviceFingerprint == oldFP && list[i].IsActive {
			list[i].IsActive = false
			found = true
		}
	}
	if !found {
		return errs.NotFound()
	}
	sub.RebindUsedCount++
	s.devices[userID] = append(list, newDev)
	return nil
}

// ---------------- Orders, Payment Confirmation & Refund ----------------

func (s *Store) CreateOrder(ctx context.Context, ord billingservice.Order, reservePromoPlanCode string) error {
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// 先自动过期该用户已超时的 pending 订单并释放其早鸟预留名额
			var staleOrders []orderRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND status = 'pending' AND expires_at <= ?", ord.UserID, ord.CreatedAt).
				Find(&staleOrders).Error; err != nil {
				return err
			}
			for _, stale := range staleOrders {
				if stale.IsPromo && stale.OrderType == "plan" {
					if err := tx.Exec(`UPDATE plans SET promo_reserved = GREATEST(promo_reserved - 1, 0), updated_at = $1 WHERE code = $2`, ord.CreatedAt, stale.TargetCode).Error; err != nil {
						return err
					}
				}
				if err := tx.Model(&orderRow{}).Where("id = ?", stale.ID).Updates(map[string]any{
					"status":     "expired",
					"updated_at": ord.CreatedAt,
				}).Error; err != nil {
					return err
				}
			}

			var pendingCount int64
			if err := tx.Model(&orderRow{}).Where("user_id = ? AND status = 'pending'", ord.UserID).Count(&pendingCount).Error; err != nil {
				return err
			}
			if pendingCount > 0 {
				return errs.Conflict(errs.CodeOrderAlreadyPending)
			}
			if reservePromoPlanCode != "" {
				var p planRow
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", reservePromoPlanCode).First(&p).Error; err != nil {
					return err
				}
				if p.PromoLimit > 0 && (p.PromoSold+p.PromoReserved) >= p.PromoLimit {
					return errs.Conflict(errs.CodePromoSoldOut)
				}
				if err := tx.Model(&planRow{}).Where("id = ?", p.ID).Updates(map[string]any{
					"promo_reserved": p.PromoReserved + 1,
					"updated_at":     ord.CreatedAt,
				}).Error; err != nil {
					return err
				}
			}
			row := orderRow{
				ID:           ord.ID,
				OrderNo:      ord.OrderNo,
				UserID:       ord.UserID,
				OrderType:    ord.OrderType,
				TargetCode:   ord.TargetCode,
				OriginalYuan: ord.OriginalYuan,
				DiscountYuan: ord.DiscountYuan,
				PayableYuan:  ord.PayableYuan,
				IsPromo:      ord.IsPromo,
				TosVersion:   ord.TosVersion,
				PayChannel:   ord.PayChannel,
				ChannelTxID:  ord.ChannelTxID,
				CodeURL:      ord.CodeURL,
				Status:       ord.Status,
				ExpiresAt:    ord.ExpiresAt,
				CreatedAt:    ord.CreatedAt,
				UpdatedAt:    ord.CreatedAt,
			}
			return tx.Create(&row).Error
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.orders {
		if existing.UserID == ord.UserID && existing.Status == "pending" {
			if !existing.ExpiresAt.After(ord.CreatedAt) {
				if existing.IsPromo && existing.OrderType == "plan" {
					if p, exists := s.plans[existing.TargetCode]; exists && p.PromoReserved > 0 {
						p.PromoReserved--
						s.plans[existing.TargetCode] = p
					}
				}
				existing.Status = "expired"
				continue
			}
			return errs.Conflict(errs.CodeOrderAlreadyPending)
		}
	}
	if reservePromoPlanCode != "" {
		p, ok := s.plans[reservePromoPlanCode]
		if !ok {
			return errs.NotFound()
		}
		if p.PromoLimit > 0 && (p.PromoSold+p.PromoReserved) >= p.PromoLimit {
			return errs.Conflict(errs.CodePromoSoldOut)
		}
		p.PromoReserved++
		s.plans[reservePromoPlanCode] = p
	}
	cp := ord
	s.orders[ord.OrderNo] = &cp
	return nil
}

func (s *Store) GetOrder(ctx context.Context, orderNo string) (*billingservice.Order, bool) {
	if s.pgEnabled() {
		var r orderRow
		if err := s.db.DB.WithContext(ctx).Where("order_no = ?", orderNo).First(&r).Error; err != nil {
			return nil, false
		}
		dom := r.toDomain()
		return &dom, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[orderNo]
	if !ok {
		return nil, false
	}
	cp := *ord
	return &cp, true
}

func (s *Store) ListOrders(ctx context.Context, userID string) ([]billingservice.Order, error) {
	if s.pgEnabled() {
		q := s.db.DB.WithContext(ctx).Model(&orderRow{})
		if userID != "" {
			if !uuidv7.IsValid(userID) {
				return []billingservice.Order{}, nil
			}
			q = q.Where("user_id = ?", userID)
		}
		var rows []orderRow
		if err := q.Order("created_at DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.Order, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.Order, 0, len(s.orders))
	for _, ord := range s.orders {
		if userID != "" && ord.UserID != userID {
			continue
		}
		out = append(out, *ord)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) UpdateOrderSession(ctx context.Context, orderNo, payChannel, codeURL string) (*billingservice.Order, error) {
	now := time.Now().UTC()
	if s.pgEnabled() {
		if err := s.db.DB.WithContext(ctx).Model(&orderRow{}).Where("order_no = ?", orderNo).Updates(map[string]any{
			"pay_channel": payChannel,
			"code_url":    codeURL,
			"updated_at":  now,
		}).Error; err != nil {
			return nil, err
		}
		ord, _ := s.GetOrder(ctx, orderNo)
		return ord, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[orderNo]
	if !ok {
		return nil, errs.NotFound()
	}
	ord.PayChannel = payChannel
	ord.CodeURL = codeURL
	cp := *ord
	return &cp, nil
}

func (s *Store) CancelOrder(ctx context.Context, userID, orderNo string) error {
	now := time.Now().UTC()
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var ord orderRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_no = ?", orderNo).First(&ord).Error; err != nil {
				return errs.NotFound()
			}
			if userID != "" && ord.UserID != userID {
				return errs.Forbidden(errs.CodeForbidden)
			}
			if ord.Status != "pending" {
				return nil
			}
			if ord.IsPromo && ord.OrderType == "plan" {
				_ = tx.Exec(`UPDATE plans SET promo_reserved = GREATEST(promo_reserved - 1, 0), updated_at = $1 WHERE code = $2`, now, ord.TargetCode).Error
			}
			return tx.Model(&orderRow{}).Where("id = ?", ord.ID).Updates(map[string]any{
				"status":     "cancelled",
				"updated_at": now,
			}).Error
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[orderNo]
	if !ok {
		return errs.NotFound()
	}
	if userID != "" && ord.UserID != userID {
		return errs.Forbidden(errs.CodeForbidden)
	}
	if ord.Status != "pending" {
		return nil
	}
	if ord.IsPromo && ord.OrderType == "plan" {
		if p, exists := s.plans[ord.TargetCode]; exists && p.PromoReserved > 0 {
			p.PromoReserved--
			s.plans[ord.TargetCode] = p
		}
	}
	ord.Status = "cancelled"
	return nil
}

func (s *Store) ConfirmOrderPaid(ctx context.Context, orderNo, payChannel, channelTxID string, now time.Time) (*billingservice.Order, error) {
	if s.pgEnabled() {
		var out billingservice.Order
		err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var ord orderRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_no = ?", orderNo).First(&ord).Error; err != nil {
				return errs.NotFound()
			}
			if ord.Status == "paid" {
				out = ord.toDomain()
				return nil
			}
			if ord.Status != "pending" && ord.Status != "expired" {
				return errs.BadRequest()
			}
			wasPending := ord.Status == "pending"

			switch ord.OrderType {
			case "plan":
				var p planRow
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", ord.TargetCode).First(&p).Error; err != nil {
					return err
				}
				domPlan := p.toDomain()
				if ord.IsPromo {
					res := p.PromoReserved
					if wasPending && res > 0 {
						res--
					}
					if err := tx.Model(&planRow{}).Where("id = ?", p.ID).Updates(map[string]any{
						"promo_reserved": res,
						"promo_sold":     p.PromoSold + 1,
						"updated_at":     now,
					}).Error; err != nil {
						return err
					}
				}
				effectivePaid := ord.PayableYuan.Add(ord.DiscountYuan).Round(2)
				newSub, grantYuan := buildActivatedSubscription(ord.UserID, ord.ID, effectivePaid, "order", domPlan, now)
				// 先创建新订阅（temporarily inactive or upgrade existing active sub first to satisfy single-active unique index!）
				if err := tx.Model(&subRow{}).Where("user_id = ? AND status = 'active'", ord.UserID).Updates(map[string]any{
					"status":     "upgraded",
					"updated_at": now,
				}).Error; err != nil {
					return err
				}
				newSubRow := domainToSubRow(newSub, now)
				if err := tx.Create(&newSubRow).Error; err != nil {
					return err
				}
				if err := tx.Model(&subRow{}).Where("user_id = ? AND status = 'upgraded' AND upgraded_to_id IS NULL AND id <> ?", ord.UserID, newSub.ID).
					Update("upgraded_to_id", newSub.ID).Error; err != nil {
					return err
				}

				if grantYuan.IsPositive() {
					if err := postCreditInTxPG(tx, ord.UserID, "order_plan:"+ord.OrderNo, "grant", grantYuan, ord.OrderNo, "", "plan_grant", "subscription plan initial/cycle grant", now); err != nil {
						return err
					}
				}

			case "credit_pack":
				var pk packRow
				if err := tx.Where("code = ?", ord.TargetCode).First(&pk).Error; err != nil {
					return err
				}
				if err := postCreditInTxPG(tx, ord.UserID, "order_topup:"+ord.OrderNo, "topup", pk.AmountYuan.Round(6), ord.OrderNo, "", "pack_topup", "credit pack purchase", now); err != nil {
					return err
				}
				if pk.BonusYuan.IsPositive() {
					if err := postCreditInTxPG(tx, ord.UserID, "order_bonus:"+ord.OrderNo, "grant", pk.BonusYuan.Round(6), ord.OrderNo, "", "pack_bonus", "credit pack bonus grant", now); err != nil {
						return err
					}
				}
			}

			ch := ord.PayChannel
			if payChannel != "" {
				ch = payChannel
			}
			if err := tx.Model(&orderRow{}).Where("id = ?", ord.ID).Updates(map[string]any{
				"status":        "paid",
				"pay_channel":   ch,
				"channel_tx_id": channelTxID,
				"paid_at":       now,
				"updated_at":    now,
			}).Error; err != nil {
				return err
			}
			ord.Status = "paid"
			ord.PayChannel = ch
			ord.ChannelTxID = channelTxID
			ord.PaidAt = &now
			out = ord.toDomain()
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &out, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[orderNo]
	if !ok {
		return nil, errs.NotFound()
	}
	if ord.Status == "paid" {
		cp := *ord
		return &cp, nil
	}
	if ord.Status != "pending" && ord.Status != "expired" {
		return nil, errs.BadRequest()
	}
	wasPending := ord.Status == "pending"
	switch ord.OrderType {
	case "plan":
		plan, exists := s.plans[ord.TargetCode]
		if !exists {
			return nil, errs.NotFound()
		}
		if ord.IsPromo {
			if wasPending && plan.PromoReserved > 0 {
				plan.PromoReserved--
			}
			plan.PromoSold++
			s.plans[ord.TargetCode] = plan
		}
		effectivePaid := ord.PayableYuan.Add(ord.DiscountYuan).Round(2)
		newSub, grantYuan := buildActivatedSubscription(ord.UserID, ord.ID, effectivePaid, "order", plan, now)
		if oldSub := s.activeSubLocked(ord.UserID, now); oldSub != nil {
			oldSub.Status = "upgraded"
			oldSub.UpgradedToID = newSub.ID
		}
		s.subs[newSub.ID] = &newSub
		if grantYuan.IsPositive() {
			s.postCreditLocked(ord.UserID, "order_plan:"+ord.OrderNo, "grant", grantYuan, ord.OrderNo, "", "plan_grant", "subscription plan initial/cycle grant", now)
		}
	case "credit_pack":
		pk, exists := s.packs[ord.TargetCode]
		if !exists {
			return nil, errs.NotFound()
		}
		s.postCreditLocked(ord.UserID, "order_topup:"+ord.OrderNo, "topup", pk.AmountYuan.Round(6), ord.OrderNo, "", "pack_topup", "credit pack purchase", now)
		if pk.BonusYuan.IsPositive() {
			s.postCreditLocked(ord.UserID, "order_bonus:"+ord.OrderNo, "grant", pk.BonusYuan.Round(6), ord.OrderNo, "", "pack_bonus", "credit pack bonus grant", now)
		}
	}
	if payChannel != "" {
		ord.PayChannel = payChannel
	}
	ord.ChannelTxID = channelTxID
	ord.Status = "paid"
	ord.PaidAt = &now
	cp := *ord
	return &cp, nil
}

func postCreditInTxPG(tx *gorm.DB, userID, opKey, kind string, amt decimal.Decimal, orderNo, operatorID, reasonCode, remark string, now time.Time) error {
	cleanAmt := amt.Round(6)
	if cleanAmt.IsZero() {
		return nil
	}
	newWID := uuidv7.New()
	if err := tx.Exec(`
		INSERT INTO wallet_accounts (id, user_id, currency, balance, frozen, ledger_seq, hold_seq, status, created_at, updated_at)
		VALUES ($1, $2, 'CNY', 0, 0, 0, 0, 'active', $3, $3)
		ON CONFLICT (user_id) DO NOTHING
	`, newWID, userID, now).Error; err != nil {
		return err
	}
	var w walletRow
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&w).Error; err != nil {
		return err
	}
	var exist int64
	if err := tx.Model(&ledgerRow{}).Where("operation_key = ?", opKey).Count(&exist).Error; err != nil {
		return err
	}
	if exist > 0 {
		return nil
	}
	balBefore := w.Balance.Round(6)
	balAfter := balBefore.Add(cleanAmt).Round(6)
	if balAfter.LessThan(w.Frozen.Round(6)) {
		balAfter = w.Frozen.Round(6)
		cleanAmt = balAfter.Sub(balBefore).Round(6)
		if cleanAmt.IsZero() {
			return nil
		}
	}
	nextSeq := w.LedgerSeq + 1
	entry := ledgerRow{
		ID:            uuidv7.New(),
		WalletID:      w.ID,
		UserID:        w.UserID,
		Seq:           nextSeq,
		OperationKey:  opKey,
		Currency:      w.Currency,
		Kind:          kind,
		BalanceBefore: balBefore,
		Amount:        cleanAmt,
		BalanceAfter:  balAfter,
		OrderNo:       orderNo,
		OperatorID:    nullableUUIDPtr(operatorID),
		ReasonCode:    reasonCode,
		Remark:        remark,
		CreatedAt:     now,
	}
	if err := tx.Create(&entry).Error; err != nil {
		return err
	}
	return tx.Model(&walletRow{}).Where("id = ?", w.ID).Updates(map[string]any{
		"balance":    balAfter,
		"ledger_seq": nextSeq,
		"updated_at": now,
	}).Error
}

func (s *Store) postCreditLocked(userID, opKey, kind string, amt decimal.Decimal, orderNo, operatorID, reasonCode, remark string, now time.Time) {
	cleanAmt := amt.Round(6)
	if cleanAmt.IsZero() || s.opKeys[opKey] {
		return
	}
	w := s.ensureWalletLocked(userID, now)
	balBefore := w.Balance.Round(6)
	balAfter := balBefore.Add(cleanAmt).Round(6)
	if balAfter.LessThan(w.Frozen.Round(6)) {
		balAfter = w.Frozen.Round(6)
		cleanAmt = balAfter.Sub(balBefore).Round(6)
		if cleanAmt.IsZero() {
			return
		}
	}
	w.LedgerSeq++
	w.Balance = balAfter
	w.UpdatedAt = now
	s.opKeys[opKey] = true
	s.ledger = append(s.ledger, billingservice.LedgerEntry{
		ID:            uuidv7.New(),
		WalletID:      w.ID,
		UserID:        w.UserID,
		Seq:           w.LedgerSeq,
		OperationKey:  opKey,
		Currency:      w.Currency,
		Kind:          kind,
		BalanceBefore: balBefore,
		Amount:        cleanAmt,
		BalanceAfter:  balAfter,
		OrderNo:       orderNo,
		OperatorID:    operatorID,
		ReasonCode:    reasonCode,
		Remark:        remark,
		CreatedAt:     now,
	})
}

func (s *Store) RefundOrder(ctx context.Context, operatorID, orderNo, reason, refundTxID string, now time.Time) error {
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var ord orderRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_no = ?", orderNo).First(&ord).Error; err != nil {
				return errs.NotFound()
			}
			if ord.Status != "paid" {
				return nil
			}
			// 冲正该订单发放的余额（最多冲正至可用余额为 0，确保不破坏 balance >= frozen 不变式）
			var grantedSum decimal.Decimal
			if err := tx.Raw(`SELECT COALESCE(SUM(amount), 0) FROM wallet_ledger WHERE order_no = $1 AND amount > 0`, ord.OrderNo).Scan(&grantedSum).Error; err != nil {
				return err
			}
			if grantedSum.IsPositive() {
				if err := postCreditInTxPG(tx, ord.UserID, "order_reversal:"+ord.OrderNo, "reversal", grantedSum.Neg(), ord.OrderNo, operatorID, "order_refund", reason, now); err != nil {
					return err
				}
			}
			if ord.OrderType == "plan" {
				if err := tx.Model(&subRow{}).Where("order_id = ? AND status = 'active'", ord.ID).Updates(map[string]any{
					"status":     "revoked",
					"updated_at": now,
				}).Error; err != nil {
					return err
				}
			}
			return tx.Model(&orderRow{}).Where("id = ?", ord.ID).Updates(map[string]any{
				"status":        "refunded",
				"refunded_at":   now,
				"refund_reason": reason,
				"refund_tx_id":  refundTxID,
				"updated_at":    now,
			}).Error
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[orderNo]
	if !ok {
		return errs.NotFound()
	}
	if ord.Status != "paid" {
		return nil
	}
	grantedSum := decimal.Zero
	for _, l := range s.ledger {
		if l.OrderNo == ord.OrderNo && l.Amount.IsPositive() {
			grantedSum = grantedSum.Add(l.Amount)
		}
	}
	if grantedSum.IsPositive() {
		s.postCreditLocked(ord.UserID, "order_reversal:"+ord.OrderNo, "reversal", grantedSum.Neg(), ord.OrderNo, operatorID, "order_refund", reason, now)
	}
	for _, sub := range s.subs {
		if sub.OrderID == ord.ID && sub.Status == "active" {
			sub.Status = "revoked"
		}
	}
	ord.Status = "refunded"
	ord.RefundedAt = &now
	ord.RefundReason = reason
	ord.RefundTxID = refundTxID
	return nil
}

func (s *Store) DeleteOrder(ctx context.Context, orderNo string) error {
	now := time.Now().UTC()
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var ord orderRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_no = ?", orderNo).First(&ord).Error; err != nil {
				return errs.NotFound()
			}
			if ord.Status == "paid" {
				return errs.Forbidden(errs.CodePaidOrderProtected)
			}
			if ord.Status == "pending" && ord.IsPromo && ord.OrderType == "plan" {
				if err := tx.Exec(`UPDATE plans SET promo_reserved = GREATEST(promo_reserved - 1, 0), updated_at = $1 WHERE code = $2`, now, ord.TargetCode).Error; err != nil {
					return err
				}
			}
			return tx.Where("id = ?", ord.ID).Delete(&orderRow{}).Error
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[orderNo]
	if !ok {
		return errs.NotFound()
	}
	if ord.Status == "paid" {
		return errs.Forbidden(errs.CodePaidOrderProtected)
	}
	if ord.Status == "pending" && ord.IsPromo && ord.OrderType == "plan" {
		if p, exists := s.plans[ord.TargetCode]; exists && p.PromoReserved > 0 {
			p.PromoReserved--
			s.plans[ord.TargetCode] = p
		}
	}
	delete(s.orders, orderNo)
	return nil
}

func (s *Store) HasPaidHistory(ctx context.Context, userID string) (bool, error) {
	if s.pgEnabled() {
		var cnt int64
		if err := s.db.DB.WithContext(ctx).Model(&orderRow{}).Where("user_id = ? AND status = 'paid'", userID).Count(&cnt).Error; err != nil {
			return false, err
		}
		return cnt > 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ord := range s.orders {
		if ord.UserID == userID && ord.Status == "paid" {
			return true, nil
		}
	}
	return false, nil
}

// ---------------- Redeem Codes & Electronic Invoices & Periodic Sweep ----------------

func (s *Store) CreateRedeemCodes(ctx context.Context, items []billingservice.RedeemCode) error {
	if s.pgEnabled() {
		rows := make([]redeemCodeRow, 0, len(items))
		for _, it := range items {
			rows = append(rows, redeemCodeRow{
				ID:         it.ID,
				BatchNo:    it.BatchNo,
				CodeHash:   it.CodeHash,
				RewardType: it.RewardType,
				PlanCode:   it.PlanCode,
				GrantYuan:  it.GrantYuan,
				MaxUses:    it.MaxUses,
				UsedCount:  it.UsedCount,
				IsActive:   it.IsActive,
				ExpiresAt:  it.ExpiresAt,
				CreatedAt:  it.CreatedAt,
			})
		}
		return s.db.DB.WithContext(ctx).Create(&rows).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range items {
		cp := it
		s.redeemCodes[it.ID] = &cp
	}
	return nil
}

func (s *Store) RedeemCode(ctx context.Context, userID, codeHash, clientIP string, now time.Time) (string, error) {
	if s.pgEnabled() {
		var summary string
		err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if _, err := s.ensureWalletPG(tx, userID, now); err != nil {
				return err
			}
			var w walletRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&w).Error; err != nil {
				return err
			}
			var rc redeemCodeRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code_hash = ? AND is_active = TRUE", codeHash).First(&rc).Error; err != nil {
				return errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
			}
			if rc.ExpiresAt != nil && !rc.ExpiresAt.After(now) {
				return errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
			}
			if rc.UsedCount >= rc.MaxUses {
				return errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
			}
			var already int64
			if err := tx.Table("redeem_logs").Where("redeem_code_id = ? AND user_id = ?", rc.ID, userID).Count(&already).Error; err != nil {
				return err
			}
			if already > 0 {
				return errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
			}

			var domPlan *billingservice.Plan
			if rc.RewardType == "plan" && rc.PlanCode != "" {
				var p planRow
				if err := tx.Where("code = ?", rc.PlanCode).First(&p).Error; err != nil {
					return err
				}
				dp := p.toDomain()
				domPlan = &dp

				var activeSub subRow
				if subErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND status = 'active'", userID).First(&activeSub).Error; subErr == nil {
					if activeSub.ExpiresAt != nil && !activeSub.ExpiresAt.After(now) {
						if err := tx.Model(&subRow{}).Where("id = ?", activeSub.ID).Updates(map[string]any{
							"status":     "expired",
							"updated_at": now,
						}).Error; err != nil {
							return err
						}
					} else if activeSub.TierLevel > domPlan.TierLevel {
						return errs.Conflict(errs.CodeSubscriptionHigherTier, map[string]string{
							"current_plan": activeSub.PlanCode,
						})
					}
				}
			}

			if err := tx.Exec(`
				INSERT INTO redeem_logs (id, redeem_code_id, user_id, redeemed_ip, created_at)
				VALUES ($1, $2, $3, $4, $5)
			`, uuidv7.New(), rc.ID, userID, clientIP, now).Error; err != nil {
				return errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
			}
			if err := tx.Model(&redeemCodeRow{}).Where("id = ?", rc.ID).Update("used_count", rc.UsedCount+1).Error; err != nil {
				return err
			}

			if domPlan != nil {
				newSub, grantYuan := buildActivatedSubscription(userID, "", decimal.Zero, "redeem", *domPlan, now)
				if err := tx.Model(&subRow{}).Where("user_id = ? AND status = 'active'", userID).Updates(map[string]any{"status": "upgraded", "updated_at": now}).Error; err != nil {
					return err
				}
				newSubR := domainToSubRow(newSub, now)
				if err := tx.Create(&newSubR).Error; err != nil {
					return err
				}
				_ = tx.Model(&subRow{}).Where("user_id = ? AND status = 'upgraded' AND upgraded_to_id IS NULL AND id <> ?", userID, newSub.ID).
					Update("upgraded_to_id", newSub.ID).Error
				totalGrant := grantYuan.Add(rc.GrantYuan).Round(6)
				if totalGrant.IsPositive() {
					if err := postCreditInTxPG(tx, userID, fmt.Sprintf("redeem:%s:%s", rc.ID, userID), "grant", totalGrant, "", "", "redeem_grant", "redeem code plan + credit", now); err != nil {
						return err
					}
				}
				summary = domPlan.Name
				return nil
			}
			if err := postCreditInTxPG(tx, userID, fmt.Sprintf("redeem:%s:%s", rc.ID, userID), "grant", rc.GrantYuan, "", "", "redeem_grant", "redeem code credit", now); err != nil {
				return err
			}
			summary = "¥" + rc.GrantYuan.StringFixed(2)
			return nil
		})
		return summary, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	var found *billingservice.RedeemCode
	for _, rc := range s.redeemCodes {
		if rc.CodeHash == codeHash && rc.IsActive {
			found = rc
			break
		}
	}
	if found == nil || found.UsedCount >= found.MaxUses {
		return "", errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
	}
	if found.ExpiresAt != nil && !found.ExpiresAt.After(now) {
		return "", errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
	}
	logKey := found.ID + "|" + userID
	if s.redeemLogs[logKey] {
		return "", errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
	}
	if found.RewardType == "plan" && found.PlanCode != "" {
		plan, exists := s.plans[found.PlanCode]
		if !exists {
			return "", errs.NotFound()
		}
		if activeSub := s.activeSubLocked(userID, now); activeSub != nil && activeSub.TierLevel > plan.TierLevel {
			return "", errs.Conflict(errs.CodeSubscriptionHigherTier, map[string]string{
				"current_plan": activeSub.PlanCode,
			})
		}
		s.redeemLogs[logKey] = true
		found.UsedCount++
		newSub, grantYuan := buildActivatedSubscription(userID, "", decimal.Zero, "redeem", plan, now)
		if old := s.activeSubLocked(userID, now); old != nil {
			old.Status = "upgraded"
			old.UpgradedToID = newSub.ID
		}
		s.subs[newSub.ID] = &newSub
		totalGrant := grantYuan.Add(found.GrantYuan).Round(6)
		if totalGrant.IsPositive() {
			s.postCreditLocked(userID, fmt.Sprintf("redeem:%s:%s", found.ID, userID), "grant", totalGrant, "", "", "redeem_grant", "redeem code plan + credit", now)
		}
		return plan.Name, nil
	}
	s.redeemLogs[logKey] = true
	found.UsedCount++
	s.postCreditLocked(userID, fmt.Sprintf("redeem:%s:%s", found.ID, userID), "grant", found.GrantYuan, "", "", "redeem_grant", "redeem code credit", now)
	return "¥" + found.GrantYuan.StringFixed(2), nil
}

func (s *Store) ListRedeemCodes(ctx context.Context) ([]billingservice.RedeemCode, error) {
	if s.pgEnabled() {
		var rows []redeemCodeRow
		if err := s.db.DB.WithContext(ctx).Order("created_at DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.RedeemCode, 0, len(rows))
		for _, r := range rows {
			out = append(out, billingservice.RedeemCode{
				ID:         r.ID,
				BatchNo:    r.BatchNo,
				RewardType: r.RewardType,
				PlanCode:   r.PlanCode,
				GrantYuan:  r.GrantYuan.Round(2),
				MaxUses:    r.MaxUses,
				UsedCount:  r.UsedCount,
				IsActive:   r.IsActive,
				ExpiresAt:  r.ExpiresAt,
				CreatedAt:  r.CreatedAt,
			})
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.RedeemCode, 0, len(s.redeemCodes))
	for _, rc := range s.redeemCodes {
		out = append(out, *rc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) DeleteRedeemCode(ctx context.Context, id string) error {
	if s.pgEnabled() {
		res := s.db.DB.WithContext(ctx).Where("id = ?", id).Delete(&redeemCodeRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.redeemCodes[id]; !ok {
		return errs.NotFound()
	}
	delete(s.redeemCodes, id)
	return nil
}

func (s *Store) CreateInvoice(ctx context.Context, inv billingservice.InvoiceRequest) (*billingservice.InvoiceRequest, error) {
	if s.pgEnabled() {
		row := invoiceRow{
			ID:         inv.ID,
			UserID:     inv.UserID,
			OrderNo:    inv.OrderNo,
			InvoiceNo:  inv.InvoiceNo,
			TitleType:  inv.TitleType,
			TitleName:  inv.TitleName,
			TaxNo:      inv.TaxNo,
			AmountYuan: inv.AmountYuan,
			Email:      inv.Email,
			Remark:     inv.Remark,
			Status:     inv.Status,
			CreatedAt:  inv.CreatedAt,
		}
		if err := s.db.DB.WithContext(ctx).Create(&row).Error; err != nil {
			return nil, errs.Conflict(errs.CodeResourceInUse)
		}
		dom := row.toDomain()
		return &dom, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.invoices {
		if existing.OrderNo == inv.OrderNo {
			return nil, errs.Conflict(errs.CodeResourceInUse)
		}
	}
	cp := inv
	s.invoices[inv.ID] = &cp
	return &cp, nil
}

func (s *Store) GetInvoice(ctx context.Context, id string) (*billingservice.InvoiceRequest, bool) {
	if s.pgEnabled() {
		var r invoiceRow
		if err := s.db.DB.WithContext(ctx).Where("id = ?", id).First(&r).Error; err != nil {
			return nil, false
		}
		dom := r.toDomain()
		return &dom, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, ok := s.invoices[id]
	if !ok {
		return nil, false
	}
	cp := *inv
	return &cp, true
}

func (s *Store) ListInvoices(ctx context.Context, userID string) ([]billingservice.InvoiceRequest, error) {
	if s.pgEnabled() {
		q := s.db.DB.WithContext(ctx).Model(&invoiceRow{})
		if userID != "" {
			if !uuidv7.IsValid(userID) {
				return []billingservice.InvoiceRequest{}, nil
			}
			q = q.Where("user_id = ?", userID)
		}
		var rows []invoiceRow
		if err := q.Order("created_at DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.InvoiceRequest, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.InvoiceRequest, 0, len(s.invoices))
	for _, inv := range s.invoices {
		if userID != "" && inv.UserID != userID {
			continue
		}
		out = append(out, *inv)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) UpdateInvoice(ctx context.Context, inv billingservice.InvoiceRequest) error {
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Model(&invoiceRow{}).Where("id = ?", inv.ID).Updates(map[string]any{
			"invoice_no":  inv.InvoiceNo,
			"remark":      inv.Remark,
			"status":      inv.Status,
			"pdf_file_id": inv.PDFFileID,
			"email_sent":  inv.EmailSent,
			"email_error": inv.EmailError,
			"issued_at":   inv.IssuedAt,
		}).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := inv
	s.invoices[inv.ID] = &cp
	return nil
}

func (s *Store) DeleteInvoice(ctx context.Context, id string) error {
	if s.pgEnabled() {
		res := s.db.DB.WithContext(ctx).Where("id = ?", id).Delete(&invoiceRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.invoices[id]; !ok {
		return errs.NotFound()
	}
	delete(s.invoices, id)
	return nil
}

// SweepExpired 定期清理超时未支付订单、释放长期未发起请求的僵尸冻结单，并执行季卡/年卡每 30 天有限期数滚动发放（严格遵守 granted_cycles <= max_grant_cycles）。
func (s *Store) SweepExpired(ctx context.Context, holdTimeout time.Duration, now time.Time) ([]string, int, error) {
	cutoff := now.Add(-holdTimeout)
	releasedHolds := make([]string, 0)
	rollingGrants := 0

	if s.pgEnabled() {
		tx := s.db.DB.WithContext(ctx)
		// 1. Expire overdue pending orders & release promo reservations
		var overdueOrders []orderRow
		_ = tx.Where("status = 'pending' AND expires_at <= ?", now).Find(&overdueOrders).Error
		for _, ord := range overdueOrders {
			_ = tx.Transaction(func(otx *gorm.DB) error {
				var locked orderRow
				if err := otx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = 'pending'", ord.ID).First(&locked).Error; err != nil {
					return nil
				}
				if locked.IsPromo && locked.OrderType == "plan" {
					_ = otx.Exec(`UPDATE plans SET promo_reserved = GREATEST(promo_reserved - 1, 0), updated_at = $1 WHERE code = $2`, now, locked.TargetCode).Error
				}
				return otx.Model(&orderRow{}).Where("id = ?", locked.ID).Updates(map[string]any{"status": "expired", "updated_at": now}).Error
			})
		}

		// 2. Release stale undispatched holds, review-expired pending_usage holds, or long-abandoned dispatched holds past review_deadline
		var staleHolds []holdRow
		_ = tx.Where("(state = 'reserved' AND created_at <= ?) OR (state IN ('pending_usage', 'review', 'dispatched') AND review_deadline <= ?)", cutoff, now).Find(&staleHolds).Error
		for _, h := range staleHolds {
			_ = tx.Transaction(func(htx *gorm.DB) error {
				var lockedH holdRow
				if err := htx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", h.ID).First(&lockedH).Error; err != nil {
					return nil
				}
				domH := lockedH.toDomain()
				if domH.State != "reserved" && domH.State != "pending_usage" && domH.State != "review" && domH.State != "dispatched" {
					return nil
				}
				var w walletRow
				if err := htx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", domH.WalletID).First(&w).Error; err != nil {
					return err
				}
				reason := "sweep_timeout"
				if lockedH.State == "dispatched" {
					reason = "sweep_dispatched_timeout"
				}
				if err := releaseOutstandingPG(htx, &w, &domH, reason, now); err != nil {
					return err
				}
				nextState := "cancelled"
				if lockedH.State != "reserved" {
					nextState = "released_review"
				}
				releasedHolds = append(releasedHolds, domH.ID)
				return htx.Model(&holdRow{}).Where("id = ?", domH.ID).Updates(map[string]any{
					"outstanding_hold": decimal.Zero,
					"state":            nextState,
					"reason_code":      reason,
					"settled_at":       now,
					"updated_at":       now,
				}).Error
			})
		}

		// 3. Expire ended subscriptions & roll finite 30-day cycle grants
		_ = tx.Model(&subRow{}).Where("status = 'active' AND expires_at IS NOT NULL AND expires_at <= ?", now).
			Updates(map[string]any{"status": "expired", "updated_at": now}).Error

		var dueSubs []subRow
		_ = tx.Where("status = 'active' AND next_grant_at IS NOT NULL AND next_grant_at <= ? AND granted_cycles < max_grant_cycles", now).Find(&dueSubs).Error
		for _, sub := range dueSubs {
			_ = tx.Transaction(func(stx *gorm.DB) error {
				var lockedSub subRow
				if err := stx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = 'active'", sub.ID).First(&lockedSub).Error; err != nil {
					return nil
				}
				if lockedSub.GrantedCycles >= lockedSub.MaxGrantCycles || lockedSub.NextGrantAt == nil || lockedSub.NextGrantAt.After(now) {
					return nil
				}
				var p planRow
				if err := stx.Where("code = ?", lockedSub.PlanCode).First(&p).Error; err != nil {
					return nil
				}
				newCycleNum := lockedSub.GrantedCycles + 1
				var nextGrant *time.Time
				if newCycleNum < lockedSub.MaxGrantCycles {
					nxt := lockedSub.NextGrantAt.Add(billingservice.CycleWindow)
					nextGrant = &nxt
				}
				grantAmt := p.CycleGrantYuan.Round(6)
				if grantAmt.IsPositive() {
					opKey := fmt.Sprintf("sub_cycle:%s:%d", lockedSub.ID, newCycleNum)
					if err := postCreditInTxPG(stx, lockedSub.UserID, opKey, "grant", grantAmt, "", "", "cycle_grant", fmt.Sprintf("rolling cycle %d/%d grant", newCycleNum, lockedSub.MaxGrantCycles), now); err != nil {
						return err
					}
				}
				rollingGrants++
				return stx.Model(&subRow{}).Where("id = ?", lockedSub.ID).Updates(map[string]any{
					"granted_cycles":              newCycleNum,
					"next_grant_at":               nextGrant,
					"total_granted_yuan":          lockedSub.TotalGrantedYuan.Add(grantAmt),
					"current_cycle_grant_yuan":    grantAmt,
					"current_cycle_consumed_yuan": decimal.Zero,
					"updated_at":                  now,
				}).Error
			})
		}
		return releasedHolds, rollingGrants, nil
	}

	// In-memory sweep
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ord := range s.orders {
		if ord.Status == "pending" && !ord.ExpiresAt.After(now) {
			if ord.IsPromo && ord.OrderType == "plan" {
				if p, exists := s.plans[ord.TargetCode]; exists && p.PromoReserved > 0 {
					p.PromoReserved--
					s.plans[ord.TargetCode] = p
				}
			}
			ord.Status = "expired"
		}
	}
	for _, h := range s.holds {
		if (h.State == "reserved" && !h.CreatedAt.After(cutoff)) ||
			((h.State == "pending_usage" || h.State == "review" || h.State == "dispatched") && !h.ReviewDeadline.After(now)) {
			w := s.ensureWalletLocked(h.UserID, now)
			reason := "sweep_timeout"
			if h.State == "dispatched" {
				reason = "sweep_dispatched_timeout"
			}
			s.releaseOutstandingLocked(w, h, reason, now)
			if h.State == "reserved" {
				h.State = "cancelled"
			} else {
				h.State = "released_review"
			}
			h.ReasonCode = reason
			h.SettledAt = &now
			h.UpdatedAt = now
			releasedHolds = append(releasedHolds, h.ID)
		}
	}
	for _, sub := range s.subs {
		if sub.Status != "active" {
			continue
		}
		if sub.ExpiresAt != nil && !sub.ExpiresAt.After(now) {
			sub.Status = "expired"
			continue
		}
		if sub.NextGrantAt != nil && !sub.NextGrantAt.After(now) && sub.GrantedCycles < sub.MaxGrantCycles {
			if p, exists := s.plans[sub.PlanCode]; exists {
				sub.GrantedCycles++
				grantAmt := p.CycleGrantYuan.Round(6)
				if sub.GrantedCycles < sub.MaxGrantCycles {
					nxt := sub.NextGrantAt.Add(billingservice.CycleWindow)
					sub.NextGrantAt = &nxt
				} else {
					sub.NextGrantAt = nil
				}
				sub.TotalGrantedYuan = sub.TotalGrantedYuan.Add(grantAmt)
				sub.CurrentCycleGrantYuan = grantAmt
				sub.CurrentCycleConsumedYuan = decimal.Zero
				if grantAmt.IsPositive() {
					opKey := fmt.Sprintf("sub_cycle:%s:%d", sub.ID, sub.GrantedCycles)
					s.postCreditLocked(sub.UserID, opKey, "grant", grantAmt, "", "", "cycle_grant", fmt.Sprintf("rolling cycle %d/%d grant", sub.GrantedCycles, sub.MaxGrantCycles), now)
				}
				rollingGrants++
			}
		}
	}
	return releasedHolds, rollingGrants, nil
}

func nonNilMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
