package billing

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/database"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type planRow struct {
	ID               string           `gorm:"column:id;primaryKey"`
	Code             string           `gorm:"column:code"`
	TierLevel        int              `gorm:"column:tier_level"`
	Name             string           `gorm:"column:name"`
	NameI18n         []byte           `gorm:"column:name_i18n;type:jsonb"`
	Description      string           `gorm:"column:description"`
	DescriptionI18n  []byte           `gorm:"column:description_i18n;type:jsonb"`
	DurationUnit     string           `gorm:"column:duration_unit"`
	DurationValue    int              `gorm:"column:duration_value"`
	IsPurchasable    bool             `gorm:"column:is_purchasable"`
	PriceYuan        decimal.Decimal  `gorm:"column:price_yuan;type:numeric(20,6)"`
	PromoPriceYuan   *decimal.Decimal `gorm:"column:promo_price_yuan;type:numeric(20,6)"`
	PromoLimit       int              `gorm:"column:promo_limit"`
	PromoReserved    int              `gorm:"column:promo_reserved"`
	PromoSold        int              `gorm:"column:promo_sold"`
	InitialGrantYuan decimal.Decimal  `gorm:"column:initial_grant_yuan;type:numeric(20,6)"`
	CycleGrantYuan   decimal.Decimal  `gorm:"column:cycle_grant_yuan;type:numeric(20,6)"`
	GrantCyclesLimit int              `gorm:"column:grant_cycles_limit"`
	Entitlements     []byte           `gorm:"column:entitlements;type:jsonb"`
	SortOrder        int              `gorm:"column:sort_order"`
	IsRecommended    bool             `gorm:"column:is_recommended"`
	IsActive         bool             `gorm:"column:is_active"`
	CreatedAt        time.Time        `gorm:"column:created_at"`
	UpdatedAt        time.Time        `gorm:"column:updated_at"`
}

func (planRow) TableName() string { return "plans" }

type creditPackRow struct {
	ID           string          `gorm:"column:id;primaryKey"`
	Code         string          `gorm:"column:code"`
	Name         string          `gorm:"column:name"`
	NameI18n     []byte          `gorm:"column:name_i18n;type:jsonb"`
	PriceYuan    decimal.Decimal `gorm:"column:price_yuan;type:numeric(20,6)"`
	AmountYuan   decimal.Decimal `gorm:"column:amount_yuan;type:numeric(20,6)"`
	BonusYuan    decimal.Decimal `gorm:"column:bonus_yuan;type:numeric(20,6)"`
	MinTierLevel int             `gorm:"column:min_tier_level"`
	SortOrder    int             `gorm:"column:sort_order"`
	IsActive     bool            `gorm:"column:is_active"`
	CreatedAt    time.Time       `gorm:"column:created_at"`
	UpdatedAt    time.Time       `gorm:"column:updated_at"`
}

func (creditPackRow) TableName() string { return "credit_packs" }

type subscriptionRow struct {
	ID                       string          `gorm:"column:id;primaryKey"`
	UserPhone                string          `gorm:"column:user_phone"`
	PlanID                   string          `gorm:"column:plan_id"`
	PlanCode                 string          `gorm:"column:plan_code"`
	TierLevel                int             `gorm:"column:tier_level"`
	OrderID                  *string         `gorm:"column:order_id"`
	PaidAmountYuan           decimal.Decimal `gorm:"column:paid_amount_yuan;type:numeric(20,6)"`
	Source                   string          `gorm:"column:source"`
	Status                   string          `gorm:"column:status"`
	UpgradedToID             *string         `gorm:"column:upgraded_to_id"`
	StartedAt                time.Time       `gorm:"column:started_at"`
	ExpiresAt                *time.Time      `gorm:"column:expires_at"`
	NextGrantAt              *time.Time      `gorm:"column:next_grant_at"`
	MaxGrantCycles           int             `gorm:"column:max_grant_cycles"`
	GrantedCycles            int             `gorm:"column:granted_cycles"`
	TotalGrantedYuan         decimal.Decimal `gorm:"column:total_granted_yuan;type:numeric(20,6)"`
	CurrentCycleGrantYuan    decimal.Decimal `gorm:"column:current_cycle_grant_yuan;type:numeric(20,6)"`
	CurrentCycleConsumedYuan decimal.Decimal `gorm:"column:current_cycle_consumed_yuan;type:numeric(20,6)"`
	RebindUsedCount          int             `gorm:"column:rebind_used_count"`
	RebindResetAt            *time.Time      `gorm:"column:rebind_reset_at"`
	OverrideEntitlements     []byte          `gorm:"column:override_entitlements;type:jsonb"`
	AutoRenew                bool            `gorm:"column:auto_renew"`
	CreatedAt                time.Time       `gorm:"column:created_at"`
	UpdatedAt                time.Time       `gorm:"column:updated_at"`
}

func (subscriptionRow) TableName() string { return "subscriptions" }

type userDeviceRow struct {
	ID                string     `gorm:"column:id;primaryKey"`
	UserPhone         string     `gorm:"column:user_phone"`
	DeviceFingerprint string     `gorm:"column:device_fingerprint"`
	DeviceName        string     `gorm:"column:device_name"`
	Platform          string     `gorm:"column:platform"`
	IsActive          bool       `gorm:"column:is_active"`
	BoundAt           time.Time  `gorm:"column:bound_at"`
	LastSeenAt        time.Time  `gorm:"column:last_seen_at"`
	UnboundAt         *time.Time `gorm:"column:unbound_at"`
}

func (userDeviceRow) TableName() string { return "user_devices" }

type orderRow struct {
	ID           string          `gorm:"column:id;primaryKey"`
	OrderNo      string          `gorm:"column:order_no"`
	UserPhone    string          `gorm:"column:user_phone"`
	OrderType    string          `gorm:"column:order_type"`
	TargetID     string          `gorm:"column:target_id"`
	OriginalYuan decimal.Decimal `gorm:"column:original_yuan;type:numeric(20,6)"`
	DiscountYuan decimal.Decimal `gorm:"column:discount_yuan;type:numeric(20,6)"`
	PayableYuan  decimal.Decimal `gorm:"column:payable_yuan;type:numeric(20,6)"`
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

type walletRow struct {
	UserPhone     string          `gorm:"column:user_phone;primaryKey"`
	AvailableYuan decimal.Decimal `gorm:"column:available_yuan;type:numeric(20,6)"`
	FrozenYuan    decimal.Decimal `gorm:"column:frozen_yuan;type:numeric(20,6)"`
	DebtYuan      decimal.Decimal `gorm:"column:debt_yuan;type:numeric(20,6)"`
	UpdatedAt     time.Time       `gorm:"column:updated_at"`
}

func (walletRow) TableName() string { return "credit_wallets" }

type creditHoldRow struct {
	ID                   string          `gorm:"column:id;primaryKey"`
	UserPhone            string          `gorm:"column:user_phone"`
	TaskID               string          `gorm:"column:task_id"`
	SourceSubscriptionID *string         `gorm:"column:source_subscription_id"`
	AmountYuan           decimal.Decimal `gorm:"column:amount_yuan;type:numeric(20,6)"`
	SubCyclePortionYuan  decimal.Decimal `gorm:"column:sub_cycle_portion_yuan;type:numeric(20,6)"`
	Status               string          `gorm:"column:status"`
	CreatedAt            time.Time       `gorm:"column:created_at"`
	ResolvedAt           *time.Time      `gorm:"column:resolved_at"`
}

func (creditHoldRow) TableName() string { return "credit_holds" }

type creditLedgerRow struct {
	ID                int64           `gorm:"column:id;primaryKey;autoIncrement"`
	UserPhone         string          `gorm:"column:user_phone"`
	IdempotencyKey    string          `gorm:"column:idempotency_key"`
	TxType            string          `gorm:"column:tx_type"`
	BalanceBeforeYuan decimal.Decimal `gorm:"column:balance_before_yuan;type:numeric(20,6)"`
	DeltaYuan         decimal.Decimal `gorm:"column:delta_yuan;type:numeric(20,6)"`
	BalanceAfterYuan  decimal.Decimal `gorm:"column:balance_after_yuan;type:numeric(20,6)"`
	RefType           string          `gorm:"column:ref_type"`
	RefID             string          `gorm:"column:ref_id"`
	Remark            string          `gorm:"column:remark"`
	CreatedAt         time.Time       `gorm:"column:created_at"`
}

func (creditLedgerRow) TableName() string { return "credit_ledger" }

type trialClaimRow struct {
	DeviceFingerprint string    `gorm:"column:device_fingerprint;primaryKey"`
	UserPhone         string    `gorm:"column:user_phone"`
	ClaimIP           string    `gorm:"column:claim_ip"`
	ClaimedAt         time.Time `gorm:"column:claimed_at"`
}

func (trialClaimRow) TableName() string { return "trial_device_claims" }

type redeemCodeRow struct {
	ID         string          `gorm:"column:id;primaryKey"`
	BatchNo    string          `gorm:"column:batch_no"`
	CodeHash   string          `gorm:"column:code_hash"`
	CodeType   string          `gorm:"column:code_type"`
	RewardType string          `gorm:"column:reward_type"`
	PlanID     *string         `gorm:"column:plan_id"`
	PlanCode   string          `gorm:"column:plan_code"`
	GrantYuan  decimal.Decimal `gorm:"column:grant_yuan;type:numeric(20,6)"`
	MaxUses    int             `gorm:"column:max_uses"`
	UsedCount  int             `gorm:"column:used_count"`
	ExpiresAt  *time.Time      `gorm:"column:expires_at"`
	IsActive   bool            `gorm:"column:is_active"`
	CreatedAt  time.Time       `gorm:"column:created_at"`
}

func (redeemCodeRow) TableName() string { return "redeem_codes" }

type redeemLogRow struct {
	ID           int64     `gorm:"column:id;primaryKey;autoIncrement"`
	RedeemCodeID string    `gorm:"column:redeem_code_id"`
	UserPhone   string    `gorm:"column:user_phone"`
	RedeemedIP   string    `gorm:"column:redeemed_ip"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

func (redeemLogRow) TableName() string { return "redeem_logs" }

type invoiceRequestRow struct {
	ID         string          `gorm:"column:id;primaryKey"`
	UserPhone  string          `gorm:"column:user_phone"`
	OrderID    *string         `gorm:"column:order_id"`
	OrderNo    string          `gorm:"column:order_no"`
	TitleType  string          `gorm:"column:title_type"`
	TitleName  string          `gorm:"column:title_name"`
	TaxNo      string          `gorm:"column:tax_no"`
	AmountYuan decimal.Decimal `gorm:"column:amount_yuan;type:numeric(20,6)"`
	Email      string          `gorm:"column:email"`
	Status     string          `gorm:"column:status"`
	PDFFileID  string          `gorm:"column:pdf_file_id"`
	EmailSent  bool            `gorm:"column:email_sent"`
	EmailError string          `gorm:"column:email_error"`
	IssuedAt   *time.Time      `gorm:"column:issued_at"`
	CreatedAt  time.Time       `gorm:"column:created_at"`
}

func (invoiceRequestRow) TableName() string { return "invoice_requests" }

func jsonBytesOr(v any, empty string) []byte {
	if v == nil {
		return []byte(empty)
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return []byte(empty)
	}
	return b
}

func optStr(raw string) *string {
	t := strings.TrimSpace(raw)
	if t == "" {
		return nil
	}
	return &t
}

func valStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// AttachDB binds GORM PostgreSQL persistence and loads existing plans, packs, subscriptions,
// single-bucket CNY wallets, holds, orders, devices, redeems, invoices, and ledger entries.
func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db

	// 1. Plans
	var pRows []planRow
	if err := db.Order("sort_order ASC").Find(&pRows).Error; err != nil {
		return err
	}
	planByID := make(map[string]*Plan)
	if len(pRows) == 0 {
		for _, p := range s.plans {
			s.persistPlanWithTxLocked(db, p)
			planByID[p.ID] = p
		}
	} else {
		s.plans = make(map[string]*Plan, len(pRows))
		for _, r := range pRows {
			var nMap, dMap map[string]string
			var ent crypto.EntitlementSet
			_ = json.Unmarshal(r.NameI18n, &nMap)
			_ = json.Unmarshal(r.DescriptionI18n, &dMap)
			_ = json.Unmarshal(r.Entitlements, &ent)
			pl := &Plan{
				ID:               r.ID,
				Code:             r.Code,
				TierLevel:        r.TierLevel,
				Name:             r.Name,
				NameI18n:         nMap,
				Description:      r.Description,
				DescriptionI18n:  dMap,
				DurationUnit:     r.DurationUnit,
				DurationValue:    r.DurationValue,
				IsPurchasable:    r.IsPurchasable,
				PriceYuan:        r.PriceYuan,
				PromoPriceYuan:   r.PromoPriceYuan,
				PromoLimit:       r.PromoLimit,
				PromoReserved:    r.PromoReserved,
				PromoSold:        r.PromoSold,
				InitialGrantYuan: r.InitialGrantYuan,
				CycleGrantYuan:   r.CycleGrantYuan,
				GrantCyclesLimit: r.GrantCyclesLimit,
				Entitlements:     ent,
				SortOrder:        r.SortOrder,
				IsRecommended:    r.IsRecommended,
				IsActive:         r.IsActive,
			}
			s.plans[pl.Code] = pl
			planByID[pl.ID] = pl
		}
	}

	// 2. Credit packs
	var pkRows []creditPackRow
	if err := db.Order("sort_order ASC").Find(&pkRows).Error; err != nil {
		return err
	}
	if len(pkRows) == 0 {
		if database.ClaimSeedOnce(db, "credit_packs") {
			for _, pk := range s.packs {
				s.persistPackWithTxLocked(db, pk)
			}
		} else {
			s.packs = make(map[string]*CreditPack)
		}
	} else {
		_ = database.ClaimSeedOnce(db, "credit_packs")
		s.packs = make(map[string]*CreditPack, len(pkRows))
		for _, r := range pkRows {
			var nMap map[string]string
			_ = json.Unmarshal(r.NameI18n, &nMap)
			s.packs[r.Code] = &CreditPack{
				ID:           r.ID,
				Code:         r.Code,
				Name:         r.Name,
				NameI18n:     nMap,
				PriceYuan:    r.PriceYuan,
				AmountYuan:   r.AmountYuan,
				BonusYuan:    r.BonusYuan,
				MinTierLevel: r.MinTierLevel,
				SortOrder:    r.SortOrder,
				IsActive:     r.IsActive,
			}
		}
	}

	// 3. Wallets
	var wRows []walletRow
	if err := db.Find(&wRows).Error; err != nil {
		return err
	}
	for _, r := range wRows {
		s.wallets[r.UserPhone] = &CreditWallet{
			UserID:        r.UserPhone,
			AvailableYuan: r.AvailableYuan,
			FrozenYuan:    r.FrozenYuan,
			DebtYuan:      r.DebtYuan,
			UpdatedAt:     r.UpdatedAt,
		}
	}

	// 4. Subscriptions
	var subRows []subscriptionRow
	if err := db.Order("created_at ASC").Find(&subRows).Error; err != nil {
		return err
	}
	s.allSubs = make([]*Subscription, 0, len(subRows))
	s.activeSubs = make(map[string]*Subscription)
	for _, r := range subRows {
		pCode := r.PlanCode
		tier := r.TierLevel
		if pCode == "" {
			if pl, ok := planByID[r.PlanID]; ok {
				pCode = pl.Code
				tier = pl.TierLevel
			}
		}
		var ov map[string]any
		if len(r.OverrideEntitlements) > 0 {
			_ = json.Unmarshal(r.OverrideEntitlements, &ov)
		}
		sub := &Subscription{
			ID:                       r.ID,
			UserID:                   r.UserPhone,
			PlanID:                   r.PlanID,
			PlanCode:                 pCode,
			TierLevel:                tier,
			OrderID:                  valStr(r.OrderID),
			PaidAmountYuan:           r.PaidAmountYuan,
			Source:                   r.Source,
			Status:                   r.Status,
			UpgradedToID:             valStr(r.UpgradedToID),
			StartedAt:                r.StartedAt,
			ExpiresAt:                r.ExpiresAt,
			NextGrantAt:              r.NextGrantAt,
			MaxGrantCycles:           r.MaxGrantCycles,
			GrantedCycles:            r.GrantedCycles,
			TotalGrantedYuan:         r.TotalGrantedYuan,
			RebindUsedCount:          r.RebindUsedCount,
			RebindResetAt:            r.RebindResetAt,
			OverrideEntitlements:     ov,
			currentCycleGrantYuan:    r.CurrentCycleGrantYuan,
			currentCycleConsumedYuan: r.CurrentCycleConsumedYuan,
		}
		s.allSubs = append(s.allSubs, sub)
		if sub.Status == "active" {
			s.activeSubs[sub.UserID] = sub
		}
	}

	// 5. Orders
	var ordRows []orderRow
	if err := db.Order("created_at ASC").Find(&ordRows).Error; err != nil {
		return err
	}
	orderNoByID := make(map[string]string, len(ordRows))
	for _, r := range ordRows {
		ord := &Order{
			ID:           r.ID,
			OrderNo:      r.OrderNo,
			UserID:       r.UserPhone,
			OrderType:    r.OrderType,
			TargetID:     r.TargetID,
			OriginalYuan: r.OriginalYuan,
			DiscountYuan: r.DiscountYuan,
			PayableYuan:  r.PayableYuan,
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
		s.orders[ord.OrderNo] = ord
		orderNoByID[ord.ID] = ord.OrderNo
	}

	// 6. Holds
	var hRows []creditHoldRow
	if err := db.Find(&hRows).Error; err != nil {
		return err
	}
	for _, r := range hRows {
		s.holds[r.TaskID] = &CreditHold{
			ID:                   r.ID,
			UserID:               r.UserPhone,
			TaskID:               r.TaskID,
			SourceSubscriptionID: r.SourceSubscriptionID,
			AmountYuan:           r.AmountYuan,
			Status:               r.Status,
			CreatedAt:            r.CreatedAt,
			subCyclePortionYuan:  r.SubCyclePortionYuan,
		}
	}

	// 7. Ledger
	var lRows []creditLedgerRow
	if err := db.Order("id ASC").Find(&lRows).Error; err != nil {
		return err
	}
	s.ledger = make([]LedgerEntry, 0, len(lRows))
	for _, r := range lRows {
		before := r.BalanceBeforeYuan
		if before.IsZero() && !r.BalanceAfterYuan.Sub(r.DeltaYuan).IsZero() {
			before = r.BalanceAfterYuan.Sub(r.DeltaYuan).Round(6)
		}
		s.ledger = append(s.ledger, LedgerEntry{
			ID:                r.ID,
			UserID:            r.UserPhone,
			IdempotencyKey:    r.IdempotencyKey,
			TxType:            r.TxType,
			BalanceBeforeYuan: before,
			DeltaYuan:         r.DeltaYuan,
			BalanceAfterYuan:  r.BalanceAfterYuan,
			RefType:           r.RefType,
			RefID:             r.RefID,
			Remark:            r.Remark,
			CreatedAt:         r.CreatedAt,
		})
		if r.TxType == "SIGNUP_WELCOME" || strings.HasPrefix(r.IdempotencyKey, "welcome:") {
			s.welcomeIssued[r.UserPhone] = true
		}
		if r.ID >= s.nextLedger {
			s.nextLedger = r.ID + 1
		}
	}

	// 8. Devices & trial claims
	var devRows []userDeviceRow
	if err := db.Order("bound_at ASC").Find(&devRows).Error; err == nil {
		for _, r := range devRows {
			s.devices[r.UserPhone] = append(s.devices[r.UserPhone], &DeviceRecord{
				ID:                r.ID,
				UserID:            r.UserPhone,
				DeviceFingerprint: r.DeviceFingerprint,
				DeviceName:        r.DeviceName,
				Platform:          r.Platform,
				IsActive:          r.IsActive,
				BoundAt:           r.BoundAt,
				LastSeenAt:        r.LastSeenAt,
			})
		}
	}
	var tcRows []trialClaimRow
	if err := db.Find(&tcRows).Error; err == nil {
		for _, r := range tcRows {
			s.trialClaims[r.DeviceFingerprint] = r.UserPhone
		}
	}

	// 9. Redeem codes & logs
	var rcRows []redeemCodeRow
	if err := db.Find(&rcRows).Error; err == nil {
		var rlRows []redeemLogRow
		_ = db.Find(&rlRows).Error
		usedMap := make(map[string]map[string]bool)
		for _, rl := range rlRows {
			if usedMap[rl.RedeemCodeID] == nil {
				usedMap[rl.RedeemCodeID] = make(map[string]bool)
			}
			usedMap[rl.RedeemCodeID][rl.UserPhone] = true
		}
		for _, r := range rcRows {
			pCode := r.PlanCode
			if pCode == "" && r.PlanID != nil {
				if pl, ok := planByID[*r.PlanID]; ok {
					pCode = pl.Code
				}
			}
			ub := usedMap[r.ID]
			if ub == nil {
				ub = make(map[string]bool)
			}
			s.redeems[r.CodeHash] = &redeemRecord{
				ID:         r.ID,
				BatchNo:    r.BatchNo,
				CodeHash:   r.CodeHash,
				RewardType: r.RewardType,
				PlanCode:   pCode,
				GrantYuan:  r.GrantYuan,
				MaxUses:    r.MaxUses,
				UsedBy:     ub,
				IsActive:   r.IsActive,
				CreatedAt:  r.CreatedAt,
			}
		}
	}

	// 10. Invoice requests
	var invRows []invoiceRequestRow
	if err := db.Order("created_at ASC").Find(&invRows).Error; err == nil {
		for _, r := range invRows {
			oNo := r.OrderNo
			if oNo == "" && r.OrderID != nil {
				oNo = orderNoByID[*r.OrderID]
			}
			s.invoices[r.ID] = &InvoiceRequest{
				ID:         r.ID,
				UserPhone:  r.UserPhone,
				OrderNo:    oNo,
				TitleType:  r.TitleType,
				TitleName:  r.TitleName,
				TaxNo:      r.TaxNo,
				AmountYuan: r.AmountYuan,
				Email:      r.Email,
				Status:     r.Status,
				PDFFileID:  r.PDFFileID,
				EmailSent:  r.EmailSent,
				EmailError: r.EmailError,
				IssuedAt:   r.IssuedAt,
				CreatedAt:  r.CreatedAt,
			}
		}
	}

	return nil
}

// lockUserWalletInTx ensures the user's wallet row exists in PostgreSQL and acquires a row-level
// `SELECT ... FOR UPDATE` lock, syncing the authoritative DB balance into s.wallets[userPhone].
func (s *Service) lockUserWalletInTx(tx *gorm.DB, userPhone string, now time.Time) (*CreditWallet, error) {
	w := s.getOrCreateWalletLocked(userPhone)
	seedRow := walletRow{
		UserPhone:     userPhone,
		AvailableYuan: w.AvailableYuan,
		FrozenYuan:    w.FrozenYuan,
		DebtYuan:      w.DebtYuan,
		UpdatedAt:     now,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seedRow).Error; err != nil {
		return nil, err
	}
	var locked walletRow
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_phone = ?", userPhone).First(&locked).Error; err != nil {
		return nil, err
	}
	w.AvailableYuan = locked.AvailableYuan
	w.FrozenYuan = locked.FrozenYuan
	w.DebtYuan = locked.DebtYuan
	w.UpdatedAt = locked.UpdatedAt
	return w, nil
}

// withUserWalletTx executes fn inside a PostgreSQL transaction holding `SELECT ... FOR UPDATE`
// on the user's `credit_wallets` row, flushing all newly appended ledger entries atomically.
func (s *Service) withUserWalletTx(userPhone string, fn func(tx *gorm.DB) error) error {
	if s.db == nil {
		return fn(nil)
	}
	ledgerMark := len(s.ledger)
	err := s.db.Transaction(func(tx *gorm.DB) error {
		s.activeTx = tx
		defer func() { s.activeTx = nil }()

		if userPhone != "" {
			if _, lockErr := s.lockUserWalletInTx(tx, userPhone, s.nowFn()); lockErr != nil {
				return lockErr
			}
		}
		if runErr := fn(tx); runErr != nil {
			return runErr
		}
		if userPhone != "" {
			if w, ok := s.wallets[userPhone]; ok {
				if pErr := s.persistWalletWithTxLocked(tx, w); pErr != nil {
					return pErr
				}
			}
		}
		for i := ledgerMark; i < len(s.ledger); i++ {
			if pErr := s.persistLedgerEntryWithTxLocked(tx, &s.ledger[i]); pErr != nil {
				return pErr
			}
		}
		return nil
	})
	if err != nil && len(s.ledger) > ledgerMark {
		s.ledger = s.ledger[:ledgerMark]
	}
	return err
}

func (s *Service) txOrDB(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	if s.activeTx != nil {
		return s.activeTx
	}
	return s.db
}

func (s *Service) persistPlanWithTxLocked(tx *gorm.DB, p *Plan) {
	conn := s.txOrDB(tx)
	if conn == nil || p == nil {
		return
	}
	now := s.nowFn()
	row := planRow{
		ID:               p.ID,
		Code:             p.Code,
		TierLevel:        p.TierLevel,
		Name:             p.Name,
		NameI18n:         jsonBytesOr(p.NameI18n, "{}"),
		Description:      p.Description,
		DescriptionI18n:  jsonBytesOr(p.DescriptionI18n, "{}"),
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
		Entitlements:     jsonBytesOr(p.Entitlements, "{}"),
		SortOrder:        p.SortOrder,
		IsRecommended:    p.IsRecommended,
		IsActive:         p.IsActive,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	_ = conn.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"tier_level", "name", "name_i18n", "description", "description_i18n",
			"duration_unit", "duration_value", "is_purchasable", "price_yuan",
			"promo_price_yuan", "promo_limit", "promo_reserved", "promo_sold",
			"initial_grant_yuan", "cycle_grant_yuan", "grant_cycles_limit",
			"entitlements", "sort_order", "is_recommended", "is_active", "updated_at",
		}),
	}).Create(&row).Error
	// Keep ID aligned with existing DB UUID if already seeded by 00001_init.sql
	var dbPlan planRow
	if conn.Select("id").Where("code = ?", p.Code).First(&dbPlan).Error == nil && dbPlan.ID != "" {
		p.ID = dbPlan.ID
	}
}

func (s *Service) persistPackWithTxLocked(tx *gorm.DB, pk *CreditPack) {
	conn := s.txOrDB(tx)
	if conn == nil || pk == nil {
		return
	}
	now := s.nowFn()
	row := creditPackRow{
		ID:           pk.ID,
		Code:         pk.Code,
		Name:         pk.Name,
		NameI18n:     jsonBytesOr(pk.NameI18n, "{}"),
		PriceYuan:    pk.PriceYuan,
		AmountYuan:   pk.AmountYuan,
		BonusYuan:    pk.BonusYuan,
		MinTierLevel: pk.MinTierLevel,
		SortOrder:    pk.SortOrder,
		IsActive:     pk.IsActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	_ = conn.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"name", "name_i18n", "price_yuan", "amount_yuan", "bonus_yuan",
			"min_tier_level", "sort_order", "is_active", "updated_at",
		}),
	}).Create(&row).Error
	var dbPack creditPackRow
	if conn.Select("id").Where("code = ?", pk.Code).First(&dbPack).Error == nil && dbPack.ID != "" {
		pk.ID = dbPack.ID
	}
}

func (s *Service) persistWalletWithTxLocked(tx *gorm.DB, w *CreditWallet) error {
	conn := s.txOrDB(tx)
	if conn == nil || w == nil {
		return nil
	}
	row := walletRow{
		UserPhone:     w.UserID,
		AvailableYuan: w.AvailableYuan,
		FrozenYuan:    w.FrozenYuan,
		DebtYuan:      w.DebtYuan,
		UpdatedAt:     w.UpdatedAt,
	}
	return conn.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) persistSubscriptionWithTxLocked(tx *gorm.DB, sub *Subscription) {
	conn := s.txOrDB(tx)
	if conn == nil || sub == nil {
		return
	}
	now := s.nowFn()
	created := sub.StartedAt
	if created.IsZero() {
		created = now
	}
	planID := sub.PlanID
	if pl, ok := s.plans[sub.PlanCode]; ok && pl.ID != "" {
		planID = pl.ID
		sub.PlanID = planID
	}
	row := subscriptionRow{
		ID:                       sub.ID,
		UserPhone:                sub.UserID,
		PlanID:                   planID,
		PlanCode:                 sub.PlanCode,
		TierLevel:                sub.TierLevel,
		OrderID:                  optStr(sub.OrderID),
		PaidAmountYuan:           sub.PaidAmountYuan,
		Source:                   sub.Source,
		Status:                   sub.Status,
		UpgradedToID:             optStr(sub.UpgradedToID),
		StartedAt:                sub.StartedAt,
		ExpiresAt:                sub.ExpiresAt,
		NextGrantAt:              sub.NextGrantAt,
		MaxGrantCycles:           sub.MaxGrantCycles,
		GrantedCycles:            sub.GrantedCycles,
		TotalGrantedYuan:         sub.TotalGrantedYuan,
		CurrentCycleGrantYuan:    sub.currentCycleGrantYuan,
		CurrentCycleConsumedYuan: sub.currentCycleConsumedYuan,
		RebindUsedCount:          sub.RebindUsedCount,
		RebindResetAt:            sub.RebindResetAt,
		OverrideEntitlements:     jsonBytesOr(sub.OverrideEntitlements, "{}"),
		AutoRenew:                false,
		CreatedAt:                created,
		UpdatedAt:                now,
	}
	_ = conn.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) persistOrderWithTxLocked(tx *gorm.DB, ord *Order) {
	conn := s.txOrDB(tx)
	if conn == nil || ord == nil {
		return
	}
	now := s.nowFn()
	row := orderRow{
		ID:           ord.ID,
		OrderNo:      ord.OrderNo,
		UserPhone:    ord.UserID,
		OrderType:    ord.OrderType,
		TargetID:     ord.TargetID,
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
		PaidAt:       ord.PaidAt,
		RefundedAt:   ord.RefundedAt,
		RefundReason: ord.RefundReason,
		RefundTxID:   ord.RefundTxID,
		CreatedAt:    ord.CreatedAt,
		UpdatedAt:    now,
	}
	_ = conn.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) persistHoldWithTxLocked(tx *gorm.DB, hold *CreditHold) error {
	conn := s.txOrDB(tx)
	if conn == nil || hold == nil {
		return nil
	}
	var resolvedPtr *time.Time
	if hold.Status != "pending" {
		now := s.nowFn()
		resolvedPtr = &now
	}
	row := creditHoldRow{
		ID:                   hold.ID,
		UserPhone:            hold.UserID,
		TaskID:               hold.TaskID,
		SourceSubscriptionID: hold.SourceSubscriptionID,
		AmountYuan:           hold.AmountYuan,
		SubCyclePortionYuan:  hold.subCyclePortionYuan,
		Status:               hold.Status,
		CreatedAt:            hold.CreatedAt,
		ResolvedAt:           resolvedPtr,
	}
	return conn.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "task_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"amount_yuan", "sub_cycle_portion_yuan", "status", "resolved_at"}),
	}).Create(&row).Error
}

func (s *Service) persistLedgerEntryWithTxLocked(tx *gorm.DB, entry *LedgerEntry) error {
	conn := s.txOrDB(tx)
	if conn == nil || entry == nil {
		return nil
	}
	row := creditLedgerRow{
		UserPhone:         entry.UserID,
		IdempotencyKey:    entry.IdempotencyKey,
		TxType:            entry.TxType,
		BalanceBeforeYuan: entry.BalanceBeforeYuan,
		DeltaYuan:         entry.DeltaYuan,
		BalanceAfterYuan:  entry.BalanceAfterYuan,
		RefType:           entry.RefType,
		RefID:             entry.RefID,
		Remark:            entry.Remark,
		CreatedAt:         entry.CreatedAt,
	}
	if err := conn.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "idempotency_key"}},
		DoNothing: true,
	}).Create(&row).Error; err != nil {
		return err
	}
	if row.ID > 0 {
		entry.ID = row.ID
		if row.ID >= s.nextLedger {
			s.nextLedger = row.ID + 1
		}
	}
	return nil
}

func (s *Service) persistDeviceLocked(dev *DeviceRecord) {
	conn := s.txOrDB(nil)
	if conn == nil || dev == nil {
		return
	}
	var unboundPtr *time.Time
	if !dev.IsActive {
		now := s.nowFn()
		unboundPtr = &now
	}
	row := userDeviceRow{
		ID:                dev.ID,
		UserPhone:         dev.UserID,
		DeviceFingerprint: dev.DeviceFingerprint,
		DeviceName:        dev.DeviceName,
		Platform:          dev.Platform,
		IsActive:          dev.IsActive,
		BoundAt:           dev.BoundAt,
		LastSeenAt:        dev.LastSeenAt,
		UnboundAt:         unboundPtr,
	}
	_ = conn.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_phone"}, {Name: "device_fingerprint"}},
		DoUpdates: clause.AssignmentColumns([]string{"device_name", "platform", "is_active", "last_seen_at", "unbound_at"}),
	}).Create(&row).Error
}

func (s *Service) persistTrialClaimWithTxLocked(tx *gorm.DB, fp, userPhone, clientIP string, now time.Time) {
	conn := s.txOrDB(tx)
	if conn == nil {
		return
	}
	row := trialClaimRow{
		DeviceFingerprint: fp,
		UserPhone:         userPhone,
		ClaimIP:           clientIP,
		ClaimedAt:         now,
	}
	_ = conn.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func (s *Service) persistRedeemCodeWithTxLocked(tx *gorm.DB, rec *redeemRecord) {
	conn := s.txOrDB(tx)
	if conn == nil || rec == nil {
		return
	}
	var planIDPtr *string
	if rec.PlanCode != "" {
		if pl, ok := s.plans[rec.PlanCode]; ok && pl.ID != "" {
			pid := pl.ID
			planIDPtr = &pid
		}
	}
	row := redeemCodeRow{
		ID:         rec.ID,
		BatchNo:    rec.BatchNo,
		CodeHash:   rec.CodeHash,
		CodeType:   "single",
		RewardType: rec.RewardType,
		PlanID:     planIDPtr,
		PlanCode:   rec.PlanCode,
		GrantYuan:  rec.GrantYuan,
		MaxUses:    rec.MaxUses,
		UsedCount:  len(rec.UsedBy),
		IsActive:   rec.IsActive,
		CreatedAt:  rec.CreatedAt,
	}
	_ = conn.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"used_count", "is_active"}),
	}).Create(&row).Error
}

func (s *Service) persistRedeemLogWithTxLocked(tx *gorm.DB, redeemID, userPhone, clientIP string, now time.Time) {
	conn := s.txOrDB(tx)
	if conn == nil {
		return
	}
	row := redeemLogRow{
		RedeemCodeID: redeemID,
		UserPhone:    userPhone,
		RedeemedIP:   clientIP,
		CreatedAt:    now,
	}
	_ = conn.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func (s *Service) persistInvoiceLocked(inv *InvoiceRequest) {
	conn := s.txOrDB(nil)
	if conn == nil || inv == nil {
		return
	}
	var ordIDPtr *string
	if ord, ok := s.orders[inv.OrderNo]; ok && ord.ID != "" {
		oid := ord.ID
		ordIDPtr = &oid
	}
	row := invoiceRequestRow{
		ID:         inv.ID,
		UserPhone:  inv.UserPhone,
		OrderID:    ordIDPtr,
		OrderNo:    inv.OrderNo,
		TitleType:  inv.TitleType,
		TitleName:  inv.TitleName,
		TaxNo:      inv.TaxNo,
		AmountYuan: inv.AmountYuan,
		Email:      inv.Email,
		Status:     inv.Status,
		PDFFileID:  inv.PDFFileID,
		EmailSent:  inv.EmailSent,
		EmailError: inv.EmailError,
		IssuedAt:   inv.IssuedAt,
		CreatedAt:  inv.CreatedAt,
	}
	_ = conn.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}
