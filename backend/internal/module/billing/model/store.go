package model

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"halo-canvas/internal/infrastructure/database"
	billingcontract "halo-canvas/internal/module/billing/contract"
	billingservice "halo-canvas/internal/module/billing/service"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

// Store 实现 billingservice.Store，独占 billing 域全部 SQL / GORM 读写，并在无外部 PG 时提供一致的内存事务实现用于快速单元测试。
type Store struct {
	db *database.Store

	mu          sync.Mutex
	wallets     map[string]*billingservice.WalletAccount // key: userID
	ledger      []billingservice.LedgerEntry
	opKeys      map[string]bool
	holds       map[string]*billingservice.BillingHold // key: holdID
	holdByReq   map[string]string                      // key: userID + "|" + requestKey -> holdID
	holdEvents  []billingservice.HoldEvent
	eventKeys   map[string]bool
	settleQueue map[string]*billingservice.SettlementQueueItem // key: holdID

	plans        map[string]billingservice.Plan
	packs        map[string]billingservice.CreditPack
	subs         map[string]*billingservice.Subscription // key: subID
	devices      map[string][]billingservice.DeviceRecord
	trialDevices map[string]string // deviceFP -> userID
	orders       map[string]*billingservice.Order
	redeemCodes  map[string]*billingservice.RedeemCode // key: id
	redeemLogs   map[string]bool                       // key: codeID + "|" + userID
	invoices     map[string]*billingservice.InvoiceRequest
}

func NewStore(db *database.Store) *Store {
	s := &Store{
		db:           db,
		wallets:      make(map[string]*billingservice.WalletAccount),
		opKeys:       make(map[string]bool),
		holds:        make(map[string]*billingservice.BillingHold),
		holdByReq:    make(map[string]string),
		eventKeys:    make(map[string]bool),
		settleQueue:  make(map[string]*billingservice.SettlementQueueItem),
		plans:        make(map[string]billingservice.Plan),
		packs:        make(map[string]billingservice.CreditPack),
		subs:         make(map[string]*billingservice.Subscription),
		devices:      make(map[string][]billingservice.DeviceRecord),
		trialDevices: make(map[string]string),
		orders:       make(map[string]*billingservice.Order),
		redeemCodes:  make(map[string]*billingservice.RedeemCode),
		redeemLogs:   make(map[string]bool),
		invoices:     make(map[string]*billingservice.InvoiceRequest),
	}
	s.seedMemoryDefaults()
	return s
}

func (s *Store) pgEnabled() bool {
	return s.db != nil && s.db.Enabled()
}

func (s *Store) seedMemoryDefaults() {
	promoLifetime := decimal.NewFromInt(888)
	defaultPlans := []billingservice.Plan{
		{
			ID: "01940000-0000-7000-8000-000000000101", Code: "free", TierLevel: 0, Name: "免费版",
			NameI18n: map[string]string{"zh-CN": "免费版", "en-US": "Free"},
			DurationUnit: billingservice.DurationLifetime, DurationValue: 0, IsPurchasable: false,
			PriceYuan: decimal.Zero, InitialGrantYuan: decimal.Zero, CycleGrantYuan: decimal.Zero, GrantCyclesLimit: 0,
			Entitlements: crypto.EntitlementSet{ByokEnabled: false, McpEnabled: true, CliEnabled: true, WatermarkFree: false, MaxDevices: 1, MaxDeviceRebinds: 0, MaxConcurrency: 1, CloudSyncMB: 128, ModelDiscountRate: "1.00"},
			SortOrder: 0, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000102", Code: "trial_26h", TierLevel: 10, Name: "新客 26 小时体验卡",
			NameI18n: map[string]string{"zh-CN": "新客 26 小时体验卡", "en-US": "26h New User Trial"},
			DurationUnit: billingservice.DurationHour, DurationValue: 26, IsPurchasable: false,
			PriceYuan: decimal.Zero, InitialGrantYuan: decimal.NewFromInt(2), CycleGrantYuan: decimal.Zero, GrantCyclesLimit: 0,
			Entitlements: crypto.EntitlementSet{ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: false, MaxDevices: 1, MaxDeviceRebinds: 0, MaxConcurrency: 2, CloudSyncMB: 256, ModelDiscountRate: "1.00"},
			SortOrder: 1, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000103", Code: "monthly", TierLevel: 20, Name: "Pro 月付版",
			NameI18n: map[string]string{"zh-CN": "Pro 月付版", "en-US": "Pro Monthly"},
			DurationUnit: billingservice.DurationDay, DurationValue: 30, IsPurchasable: true,
			PriceYuan: decimal.NewFromInt(49), InitialGrantYuan: decimal.Zero, CycleGrantYuan: decimal.NewFromInt(10), GrantCyclesLimit: 1,
			Entitlements: crypto.EntitlementSet{ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: true, MaxDevices: 1, MaxDeviceRebinds: 1, MaxConcurrency: 4, CloudSyncMB: 1024, ModelDiscountRate: "0.95"},
			SortOrder: 2, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000104", Code: "quarterly", TierLevel: 30, Name: "Pro 季付版",
			NameI18n: map[string]string{"zh-CN": "Pro 季付版", "en-US": "Pro Quarterly"},
			DurationUnit: billingservice.DurationDay, DurationValue: 90, IsPurchasable: true,
			PriceYuan: decimal.NewFromInt(129), InitialGrantYuan: decimal.Zero, CycleGrantYuan: decimal.NewFromInt(15), GrantCyclesLimit: 3,
			Entitlements: crypto.EntitlementSet{ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: true, MaxDevices: 2, MaxDeviceRebinds: 2, MaxConcurrency: 6, CloudSyncMB: 2048, ModelDiscountRate: "0.90"},
			SortOrder: 3, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000105", Code: "yearly", TierLevel: 40, Name: "Studio 年付版",
			NameI18n: map[string]string{"zh-CN": "Studio 年付版", "en-US": "Studio Yearly"},
			DurationUnit: billingservice.DurationDay, DurationValue: 365, IsPurchasable: true,
			PriceYuan: decimal.NewFromInt(499), InitialGrantYuan: decimal.Zero, CycleGrantYuan: decimal.NewFromInt(25), GrantCyclesLimit: 12,
			Entitlements: crypto.EntitlementSet{ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: true, MaxDevices: 2, MaxDeviceRebinds: 3, MaxConcurrency: 8, CloudSyncMB: 4096, ModelDiscountRate: "0.85"},
			SortOrder: 4, IsRecommended: true, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000106", Code: "lifetime", TierLevel: 99, Name: "永久权益授权版",
			NameI18n: map[string]string{"zh-CN": "永久权益授权版", "en-US": "Lifetime License"},
			DurationUnit: billingservice.DurationLifetime, DurationValue: 0, IsPurchasable: true,
			PriceYuan: decimal.NewFromInt(1288), PromoPriceYuan: &promoLifetime, PromoLimit: 10,
			InitialGrantYuan: decimal.NewFromInt(50), CycleGrantYuan: decimal.Zero, GrantCyclesLimit: 0,
			Entitlements: crypto.EntitlementSet{ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: true, MaxDevices: 3, MaxDeviceRebinds: 3, MaxConcurrency: 8, CloudSyncMB: 4096, ModelDiscountRate: "0.85"},
			SortOrder: 5, IsActive: true,
		},
	}
	for _, p := range defaultPlans {
		s.plans[p.Code] = p
	}
	defaultPacks := []billingservice.CreditPack{
		{ID: "01940000-0000-7000-8000-000000000201", Code: "pack_20", Name: "¥20 轻量算力包", NameI18n: map[string]string{"zh-CN": "¥20 轻量算力包", "en-US": "¥20 Starter Pack"}, AmountYuan: decimal.NewFromInt(20), BonusYuan: decimal.Zero, PriceYuan: decimal.NewFromInt(20), MinTierLevel: 0, SortOrder: 1, IsActive: true},
		{ID: "01940000-0000-7000-8000-000000000202", Code: "pack_100", Name: "¥100 创作算力包", NameI18n: map[string]string{"zh-CN": "¥100 创作算力包", "en-US": "¥100 Creator Pack"}, AmountYuan: decimal.NewFromInt(100), BonusYuan: decimal.NewFromInt(10), PriceYuan: decimal.NewFromInt(100), MinTierLevel: 0, SortOrder: 2, IsActive: true},
		{ID: "01940000-0000-7000-8000-000000000203", Code: "pack_500", Name: "¥500 工作室算力包", NameI18n: map[string]string{"zh-CN": "¥500 工作室算力包", "en-US": "¥500 Studio Pack"}, AmountYuan: decimal.NewFromInt(500), BonusYuan: decimal.NewFromInt(80), PriceYuan: decimal.NewFromInt(500), MinTierLevel: 20, SortOrder: 3, IsActive: true},
	}
	for _, pk := range defaultPacks {
		s.packs[pk.Code] = pk
	}
}

// ---------------- PG Row Models ----------------

type walletRow struct {
	ID        string          `gorm:"column:id;primaryKey"`
	UserID    string          `gorm:"column:user_id"`
	Currency  string          `gorm:"column:currency"`
	Balance   decimal.Decimal `gorm:"column:balance"`
	Frozen    decimal.Decimal `gorm:"column:frozen"`
	LedgerSeq int64           `gorm:"column:ledger_seq"`
	HoldSeq   int64           `gorm:"column:hold_seq"`
	Status    string          `gorm:"column:status"`
	CreatedAt time.Time       `gorm:"column:created_at"`
	UpdatedAt time.Time       `gorm:"column:updated_at"`
}

func (walletRow) TableName() string { return "wallet_accounts" }

func (r walletRow) toDomain() billingservice.WalletAccount {
	return billingservice.WalletAccount{
		ID:        r.ID,
		UserID:    r.UserID,
		Currency:  r.Currency,
		Balance:   r.Balance.Round(6),
		Frozen:    r.Frozen.Round(6),
		LedgerSeq: r.LedgerSeq,
		HoldSeq:   r.HoldSeq,
		Status:    r.Status,
		UpdatedAt: r.UpdatedAt,
	}
}

type ledgerRow struct {
	ID            string          `gorm:"column:id;primaryKey"`
	WalletID      string          `gorm:"column:wallet_id"`
	UserID        string          `gorm:"column:user_id"`
	Seq           int64           `gorm:"column:seq"`
	OperationKey  string          `gorm:"column:operation_key"`
	Currency      string          `gorm:"column:currency"`
	Kind          string          `gorm:"column:kind"`
	BalanceBefore decimal.Decimal `gorm:"column:balance_before"`
	Amount        decimal.Decimal `gorm:"column:amount"`
	BalanceAfter  decimal.Decimal `gorm:"column:balance_after"`
	HoldID        *string         `gorm:"column:hold_id"`
	OrderNo       string          `gorm:"column:order_no"`
	OriginalID    *string         `gorm:"column:original_id"`
	OperatorID    *string         `gorm:"column:operator_id"`
	ReasonCode    string          `gorm:"column:reason_code"`
	Remark        string          `gorm:"column:remark"`
	CreatedAt     time.Time       `gorm:"column:created_at"`
}

func (ledgerRow) TableName() string { return "wallet_ledger" }

func (r ledgerRow) toDomain() billingservice.LedgerEntry {
	out := billingservice.LedgerEntry{
		ID:            r.ID,
		WalletID:      r.WalletID,
		UserID:        r.UserID,
		Seq:           r.Seq,
		OperationKey:  r.OperationKey,
		Currency:      r.Currency,
		Kind:          r.Kind,
		BalanceBefore: r.BalanceBefore.Round(6),
		Amount:        r.Amount.Round(6),
		BalanceAfter:  r.BalanceAfter.Round(6),
		OrderNo:       r.OrderNo,
		ReasonCode:    r.ReasonCode,
		Remark:        r.Remark,
		CreatedAt:     r.CreatedAt,
	}
	if r.HoldID != nil {
		out.HoldID = *r.HoldID
	}
	if r.OriginalID != nil {
		out.OriginalID = *r.OriginalID
	}
	if r.OperatorID != nil {
		out.OperatorID = *r.OperatorID
	}
	return out
}

type holdEventRow struct {
	ID           string          `gorm:"column:id;primaryKey"`
	WalletID     string          `gorm:"column:wallet_id"`
	HoldID       string          `gorm:"column:hold_id"`
	Seq          int64           `gorm:"column:seq"`
	EventKey     string          `gorm:"column:event_key"`
	Kind         string          `gorm:"column:kind"`
	Delta        decimal.Decimal `gorm:"column:delta"`
	FrozenBefore decimal.Decimal `gorm:"column:frozen_before"`
	FrozenAfter  decimal.Decimal `gorm:"column:frozen_after"`
	ReasonCode   string          `gorm:"column:reason_code"`
	CreatedAt    time.Time       `gorm:"column:created_at"`
}

func (holdEventRow) TableName() string { return "hold_events" }

type holdRow struct {
	ID                  string           `gorm:"column:id;primaryKey"`
	WalletID            string           `gorm:"column:wallet_id"`
	UserID              string           `gorm:"column:user_id"`
	RequestKey          string           `gorm:"column:request_key"`
	RequestDigest       string           `gorm:"column:request_digest"`
	ModelKey            string           `gorm:"column:model_key"`
	MediaType           string           `gorm:"column:media_type"`
	Unit                string           `gorm:"column:unit"`
	Funding             string           `gorm:"column:funding"`
	PriceSnapshotJSON   string           `gorm:"column:price_snapshot;type:jsonb"`
	ReservedYuan        decimal.Decimal  `gorm:"column:reserved_yuan"`
	OutstandingHold     decimal.Decimal  `gorm:"column:outstanding_hold"`
	SettledYuan         *decimal.Decimal `gorm:"column:settled_yuan"`
	CostYuan            *decimal.Decimal `gorm:"column:cost_yuan"`
	ClampedMaxTokens    int              `gorm:"column:clamped_max_tokens"`
	SubscriptionID      *string          `gorm:"column:subscription_id"`
	SubCyclePortionYuan decimal.Decimal  `gorm:"column:sub_cycle_portion_yuan"`
	ClientKind          string           `gorm:"column:client_kind"`
	DispatchedAt        *time.Time       `gorm:"column:dispatched_at"`
	State               string           `gorm:"column:state"`
	PromptTokens        int              `gorm:"column:prompt_tokens"`
	CompletionTokens    int              `gorm:"column:completion_tokens"`
	CachedTokens        int              `gorm:"column:cached_tokens"`
	UsageUnits          decimal.Decimal  `gorm:"column:usage_units"`
	UpstreamID          string           `gorm:"column:upstream_id"`
	ReasonCode          string           `gorm:"column:reason_code"`
	ExpiresAt           time.Time        `gorm:"column:expires_at"`
	ReviewDeadline      time.Time        `gorm:"column:review_deadline"`
	SettledAt           *time.Time       `gorm:"column:settled_at"`
	CreatedAt           time.Time        `gorm:"column:created_at"`
	UpdatedAt           time.Time        `gorm:"column:updated_at"`
}

func (holdRow) TableName() string { return "billing_holds" }

func (r holdRow) toDomain() billingservice.BillingHold {
	var snap billingcontract.PriceSnapshot
	_ = json.Unmarshal([]byte(r.PriceSnapshotJSON), &snap)
	out := billingservice.BillingHold{
		ID:                  r.ID,
		WalletID:            r.WalletID,
		UserID:              r.UserID,
		RequestKey:          r.RequestKey,
		RequestDigest:       r.RequestDigest,
		ModelKey:            r.ModelKey,
		MediaType:           r.MediaType,
		Unit:                r.Unit,
		Funding:             r.Funding,
		PriceSnapshot:       snap,
		ReservedYuan:        r.ReservedYuan.Round(6),
		OutstandingHold:     r.OutstandingHold.Round(6),
		SettledYuan:         r.SettledYuan,
		CostYuan:            r.CostYuan,
		ClampedMaxTokens:    r.ClampedMaxTokens,
		SubCyclePortionYuan: r.SubCyclePortionYuan.Round(6),
		ClientKind:          r.ClientKind,
		DispatchedAt:        r.DispatchedAt,
		State:               r.State,
		PromptTokens:        r.PromptTokens,
		CompletionTokens:    r.CompletionTokens,
		CachedTokens:        r.CachedTokens,
		UsageUnits:          r.UsageUnits.Round(6),
		UpstreamID:          r.UpstreamID,
		ReasonCode:          r.ReasonCode,
		ExpiresAt:           r.ExpiresAt,
		ReviewDeadline:      r.ReviewDeadline,
		SettledAt:           r.SettledAt,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
	}
	if r.SubscriptionID != nil {
		out.SubscriptionID = *r.SubscriptionID
	}
	return out
}

type settlementQueueRow struct {
	ID          string    `gorm:"column:id;primaryKey"`
	HoldID      string    `gorm:"column:hold_id"`
	Payload     string    `gorm:"column:payload;type:jsonb"`
	Attempts    int       `gorm:"column:attempts"`
	State       string    `gorm:"column:state"`
	LastError   string    `gorm:"column:last_error"`
	NextRetryAt time.Time `gorm:"column:next_retry_at"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (settlementQueueRow) TableName() string { return "settlement_queue" }

func nullableUUIDPtr(v string) *string {
	clean := strings.TrimSpace(v)
	if clean == "" || !uuidv7.IsValid(clean) {
		return nil
	}
	return &clean
}

// ---------------- 1. Wallet & Chained Ledger Operations ----------------

func (s *Store) EnsureWallet(ctx context.Context, userID string, now time.Time) (*billingservice.WalletAccount, error) {
	if s.pgEnabled() {
		tx := s.db.DB.WithContext(ctx)
		newID := uuidv7.New()
		if err := tx.Exec(`
			INSERT INTO wallet_accounts (id, user_id, currency, balance, frozen, ledger_seq, hold_seq, status, created_at, updated_at)
			VALUES ($1, $2, 'CNY', 0, 0, 0, 0, 'active', $3, $3)
			ON CONFLICT (user_id) DO NOTHING
		`, newID, userID, now).Error; err != nil {
			return nil, err
		}
		var row walletRow
		if err := tx.Where("user_id = ?", userID).First(&row).Error; err != nil {
			return nil, err
		}
		dom := row.toDomain()
		return &dom, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.ensureWalletLocked(userID, now)
	cp := *w
	return &cp, nil
}

func (s *Store) ensureWalletLocked(userID string, now time.Time) *billingservice.WalletAccount {
	if w, ok := s.wallets[userID]; ok {
		return w
	}
	w := &billingservice.WalletAccount{
		ID:        uuidv7.New(),
		UserID:    userID,
		Currency:  "CNY",
		Balance:   decimal.Zero,
		Frozen:    decimal.Zero,
		LedgerSeq: 0,
		HoldSeq:   0,
		Status:    "active",
		UpdatedAt: now,
	}
	s.wallets[userID] = w
	return w
}

func (s *Store) GetWallet(ctx context.Context, userID string) (*billingservice.WalletAccount, error) {
	return s.EnsureWallet(ctx, userID, time.Now().UTC())
}

func (s *Store) ListWallets(ctx context.Context) ([]billingservice.WalletAccount, error) {
	if s.pgEnabled() {
		var rows []walletRow
		if err := s.db.DB.WithContext(ctx).Order("updated_at DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.WalletAccount, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.WalletAccount, 0, len(s.wallets))
	for _, w := range s.wallets {
		out = append(out, *w)
	}
	return out, nil
}

func (s *Store) PostCredit(
	ctx context.Context,
	userID, opKey, kind string,
	amount decimal.Decimal,
	orderNo, operatorID, reasonCode, remark string,
	now time.Time,
) (*billingservice.WalletAccount, bool, error) {
	amt := amount.Round(6)
	if amt.IsZero() {
		acc, err := s.EnsureWallet(ctx, userID, now)
		return acc, false, err
	}

	if s.pgEnabled() {
		var (
			resultAcc billingservice.WalletAccount
			created   bool
		)
		err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if _, err := s.ensureWalletPG(tx, userID, now); err != nil {
				return err
			}
			var w walletRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&w).Error; err != nil {
				return err
			}
			var existCount int64
			if err := tx.Model(&ledgerRow{}).Where("operation_key = ?", opKey).Count(&existCount).Error; err != nil {
				return err
			}
			if existCount > 0 {
				resultAcc = w.toDomain()
				created = false
				return nil
			}
			balBefore := w.Balance.Round(6)
			balAfter := balBefore.Add(amt).Round(6)
			if balAfter.LessThan(w.Frozen.Round(6)) {
				return errs.PaymentRequired(errs.CodeCreditsInsufficient, map[string]string{
					"required":  amt.Abs().StringFixed(2),
					"available": balBefore.Sub(w.Frozen).StringFixed(2),
				})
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
				Amount:        amt,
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
			w.Balance = balAfter
			w.LedgerSeq = nextSeq
			w.UpdatedAt = now
			if err := tx.Model(&walletRow{}).Where("id = ?", w.ID).Updates(map[string]any{
				"balance":    balAfter,
				"ledger_seq": nextSeq,
				"updated_at": now,
			}).Error; err != nil {
				return err
			}
			resultAcc = w.toDomain()
			created = true
			return nil
		})
		if err != nil {
			return nil, false, err
		}
		return &resultAcc, created, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.ensureWalletLocked(userID, now)
	if s.opKeys[opKey] {
		cp := *w
		return &cp, false, nil
	}
	balBefore := w.Balance.Round(6)
	balAfter := balBefore.Add(amt).Round(6)
	if balAfter.LessThan(w.Frozen.Round(6)) {
		return nil, false, errs.PaymentRequired(errs.CodeCreditsInsufficient, map[string]string{
			"required":  amt.Abs().StringFixed(2),
			"available": w.Available().StringFixed(2),
		})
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
		Amount:        amt,
		BalanceAfter:  balAfter,
		OrderNo:       orderNo,
		OperatorID:    operatorID,
		ReasonCode:    reasonCode,
		Remark:        remark,
		CreatedAt:     now,
	})
	cp := *w
	return &cp, true, nil
}

func (s *Store) ensureWalletPG(tx *gorm.DB, userID string, now time.Time) (string, error) {
	id := uuidv7.New()
	err := tx.Exec(`
		INSERT INTO wallet_accounts (id, user_id, currency, balance, frozen, ledger_seq, hold_seq, status, created_at, updated_at)
		VALUES ($1, $2, 'CNY', 0, 0, 0, 0, 'active', $3, $3)
		ON CONFLICT (user_id) DO NOTHING
	`, id, userID, now).Error
	return id, err
}

// ---------------- 2. Three-Phase Metering: Reserve -> ClaimDispatch -> Enqueue & ApplySettlement ----------------

func (s *Store) ReserveHold(
	ctx context.Context,
	userID, reqKey, reqDigest string,
	in billingcontract.PreChargeInput,
	_ decimal.Decimal,
	_ int,
	now time.Time,
) (*billingservice.BillingHold, error) {
	snapBytes, err := json.Marshal(in.Snapshot)
	if err != nil {
		return nil, err
	}
	funding := "wallet"
	if billingservice.IsSnapshotFree(in.Snapshot) {
		funding = "free"
	}

	if s.pgEnabled() {
		var out billingservice.BillingHold
		err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if _, err := s.ensureWalletPG(tx, userID, now); err != nil {
				return err
			}
			var w walletRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&w).Error; err != nil {
				return err
			}
			if w.Status == "blocked" {
				return errs.Forbidden(errs.CodeAccountDebtFrozen)
			}
			var existing holdRow
			if findErr := tx.Where("user_id = ? AND request_key = ?", userID, reqKey).First(&existing).Error; findErr == nil {
				if existing.RequestDigest != reqDigest {
					return errs.Conflict(errs.CodeHoldConflict)
				}
				out = existing.toDomain()
				return nil
			}

			avail := w.Balance.Sub(w.Frozen).Round(6)
			reserved, clampedMax, estErr := billingservice.EstimateReservation(in, avail)
			if estErr != nil {
				return estErr
			}

			var (
				subIDPtr   *string
				subPortion = decimal.Zero
			)
			var activeSub subRow
			if subErr := tx.Where("user_id = ? AND status = 'active'", userID).First(&activeSub).Error; subErr == nil {
				remSub := activeSub.CurrentCycleGrantYuan.Sub(activeSub.CurrentCycleConsumedYuan)
				if remSub.IsPositive() && reserved.IsPositive() {
					idCopy := activeSub.ID
					subIDPtr = &idCopy
					subPortion = decimal.Min(reserved, remSub).Round(6)
				}
			}

			holdID := uuidv7.New()
			hRow := holdRow{
				ID:                  holdID,
				WalletID:            w.ID,
				UserID:              userID,
				RequestKey:          reqKey,
				RequestDigest:       reqDigest,
				ModelKey:            in.ModelKey,
				MediaType:           in.MediaType,
				Unit:                in.Snapshot.Unit,
				Funding:             funding,
				PriceSnapshotJSON:   string(snapBytes),
				ReservedYuan:        reserved,
				OutstandingHold:     reserved,
				ClampedMaxTokens:    clampedMax,
				SubscriptionID:      subIDPtr,
				SubCyclePortionYuan: subPortion,
				State:               "reserved",
				ExpiresAt:           now.Add(30 * time.Minute),
				ReviewDeadline:      now.Add(24 * time.Hour),
				CreatedAt:           now,
				UpdatedAt:           now,
			}
			if err := tx.Create(&hRow).Error; err != nil {
				return err
			}

			if reserved.IsPositive() {
				nextHoldSeq := w.HoldSeq + 1
				frzBefore := w.Frozen.Round(6)
				frzAfter := frzBefore.Add(reserved).Round(6)
				ev := holdEventRow{
					ID:           uuidv7.New(),
					WalletID:     w.ID,
					HoldID:       holdID,
					Seq:          nextHoldSeq,
					EventKey:     "reserve:" + holdID,
					Kind:         "reserve",
					Delta:        reserved,
					FrozenBefore: frzBefore,
					FrozenAfter:  frzAfter,
					ReasonCode:   "pre_charge",
					CreatedAt:    now,
				}
				if err := tx.Create(&ev).Error; err != nil {
					return err
				}
				if err := tx.Model(&walletRow{}).Where("id = ?", w.ID).Updates(map[string]any{
					"frozen":     frzAfter,
					"hold_seq":   nextHoldSeq,
					"updated_at": now,
				}).Error; err != nil {
					return err
				}
			}
			out = hRow.toDomain()
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &out, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.ensureWalletLocked(userID, now)
	if w.Status == "blocked" {
		return nil, errs.Forbidden(errs.CodeAccountDebtFrozen)
	}
	compositeKey := userID + "|" + reqKey
	if existID, ok := s.holdByReq[compositeKey]; ok {
		existing := s.holds[existID]
		if existing.RequestDigest != reqDigest {
			return nil, errs.Conflict(errs.CodeHoldConflict)
		}
		cp := *existing
		return &cp, nil
	}

	reserved, clampedMax, err := billingservice.EstimateReservation(in, w.Available())
	if err != nil {
		return nil, err
	}

	subID := ""
	subPortion := decimal.Zero
	if activeSub := s.activeSubLocked(userID, now); activeSub != nil {
		remSub := activeSub.CurrentCycleGrantYuan.Sub(activeSub.CurrentCycleConsumedYuan)
		if remSub.IsPositive() && reserved.IsPositive() {
			subID = activeSub.ID
			subPortion = decimal.Min(reserved, remSub).Round(6)
		}
	}

	holdID := uuidv7.New()
	hold := &billingservice.BillingHold{
		ID:                  holdID,
		WalletID:            w.ID,
		UserID:              userID,
		RequestKey:          reqKey,
		RequestDigest:       reqDigest,
		ModelKey:            in.ModelKey,
		MediaType:           in.MediaType,
		Unit:                in.Snapshot.Unit,
		Funding:             funding,
		PriceSnapshot:       in.Snapshot,
		ReservedYuan:        reserved,
		OutstandingHold:     reserved,
		ClampedMaxTokens:    clampedMax,
		SubscriptionID:      subID,
		SubCyclePortionYuan: subPortion,
		State:               "reserved",
		ExpiresAt:           now.Add(30 * time.Minute),
		ReviewDeadline:      now.Add(24 * time.Hour),
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	s.holds[holdID] = hold
	s.holdByReq[compositeKey] = holdID

	if reserved.IsPositive() {
		w.HoldSeq++
		frzBefore := w.Frozen.Round(6)
		frzAfter := frzBefore.Add(reserved).Round(6)
		w.Frozen = frzAfter
		w.UpdatedAt = now
		evKey := "reserve:" + holdID
		s.eventKeys[evKey] = true
		s.holdEvents = append(s.holdEvents, billingservice.HoldEvent{
			ID:           uuidv7.New(),
			WalletID:     w.ID,
			HoldID:       holdID,
			Seq:          w.HoldSeq,
			EventKey:     evKey,
			Kind:         "reserve",
			Delta:        reserved,
			FrozenBefore: frzBefore,
			FrozenAfter:  frzAfter,
			ReasonCode:   "pre_charge",
			CreatedAt:    now,
		})
	}
	cp := *hold
	return &cp, nil
}

func (s *Store) ClaimDispatch(ctx context.Context, disp billingcontract.Dispatch, now time.Time) error {
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var h holdRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", disp.HoldID).First(&h).Error; err != nil {
				return errs.Forbidden(errs.CodeDispatchForbidden)
			}
			if h.UserID != disp.UserID || h.ModelKey != disp.ModelKey || h.State != "reserved" || h.DispatchedAt != nil {
				return errs.Forbidden(errs.CodeDispatchForbidden)
			}
			return tx.Model(&holdRow{}).Where("id = ?", h.ID).Updates(map[string]any{
				"state":         "dispatched",
				"dispatched_at": now,
				"client_kind":   disp.ClientKind,
				"updated_at":    now,
			}).Error
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.holds[disp.HoldID]
	if !ok || h.UserID != disp.UserID || h.ModelKey != disp.ModelKey || h.State != "reserved" || h.DispatchedAt != nil {
		return errs.Forbidden(errs.CodeDispatchForbidden)
	}
	h.State = "dispatched"
	h.DispatchedAt = &now
	h.ClientKind = disp.ClientKind
	h.UpdatedAt = now
	return nil
}

func (s *Store) EnqueueSettlement(ctx context.Context, holdID, payload string, now time.Time) (*billingservice.SettlementQueueItem, error) {
	if s.pgEnabled() {
		newID := uuidv7.New()
		err := s.db.DB.WithContext(ctx).Exec(`
			INSERT INTO settlement_queue (id, hold_id, payload, attempts, state, last_error, next_retry_at, created_at, updated_at)
			VALUES ($1, $2, $3::jsonb, 0, 'pending', '', $4, $4, $4)
			ON CONFLICT (hold_id) DO UPDATE
			SET payload = EXCLUDED.payload,
			    updated_at = EXCLUDED.updated_at
			WHERE settlement_queue.state <> 'completed'
		`, newID, holdID, payload, now).Error
		if err != nil {
			return nil, err
		}
		var q settlementQueueRow
		if err := s.db.DB.WithContext(ctx).Where("hold_id = ?", holdID).First(&q).Error; err != nil {
			return nil, err
		}
		return &billingservice.SettlementQueueItem{
			ID:          q.ID,
			HoldID:      q.HoldID,
			Payload:     q.Payload,
			Attempts:    q.Attempts,
			State:       q.State,
			LastError:   q.LastError,
			NextRetryAt: q.NextRetryAt,
			CreatedAt:   q.CreatedAt,
		}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.settleQueue[holdID]; ok {
		if existing.State != "completed" {
			existing.Payload = payload
		}
		cp := *existing
		return &cp, nil
	}
	item := &billingservice.SettlementQueueItem{
		ID:          uuidv7.New(),
		HoldID:      holdID,
		Payload:     payload,
		Attempts:    0,
		State:       "pending",
		NextRetryAt: now,
		CreatedAt:   now,
	}
	s.settleQueue[holdID] = item
	cp := *item
	return &cp, nil
}

func (s *Store) ApplySettlement(ctx context.Context, in billingcontract.SettleInput, queueID string, now time.Time) (*billingcontract.SettleReceipt, error) {
	if s.pgEnabled() {
		var receipt billingcontract.SettleReceipt
		err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var h holdRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", in.HoldID).First(&h).Error; err != nil {
				return errs.NotFound()
			}
			domHold := h.toDomain()
			if in.NotStarted {
				if domHold.State == "settled" {
					return errs.Conflict(errs.CodeHoldConflict, map[string]string{"state": "settled"})
				}
				if domHold.State != "reserved" && domHold.State != "cancelled" && domHold.State != "released_review" {
					return errs.Conflict(errs.CodeDispatchForbidden, map[string]string{"state": domHold.State})
				}
				if domHold.State == "reserved" && domHold.DispatchedAt != nil {
					return errs.Conflict(errs.CodeDispatchForbidden, map[string]string{"state": "dispatched"})
				}
			}
			if domHold.State == "settled" || domHold.State == "cancelled" || domHold.State == "released_review" {
				settled := decimal.Zero
				cost := decimal.Zero
				if domHold.SettledYuan != nil {
					settled = *domHold.SettledYuan
				}
				if domHold.CostYuan != nil {
					cost = *domHold.CostYuan
				}
				_ = markQueueCompletedPG(tx, domHold.ID, queueID, now)
				receipt = billingcontract.SettleReceipt{
					HoldID:       domHold.ID,
					SettledYuan:  settled,
					CostYuan:     cost,
					BillingState: domHold.State,
				}
				return nil
			}

			var w walletRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", domHold.WalletID).First(&w).Error; err != nil {
				return err
			}

			// Case 1: 未发请求或上游明确失败 -> 全额释放冻结，零金钱流水
			if in.NotStarted || in.Failed {
				if err := releaseOutstandingPG(tx, &w, &domHold, "cancelled_or_failed", now); err != nil {
					return err
				}
				zero := decimal.Zero
				reason := "upstream_failed"
				if in.NotStarted {
					reason = "not_started"
				}
				if err := tx.Model(&holdRow{}).Where("id = ?", domHold.ID).Updates(map[string]any{
					"outstanding_hold": decimal.Zero,
					"settled_yuan":     zero,
					"cost_yuan":        zero,
					"state":            "cancelled",
					"reason_code":      reason,
					"settled_at":       now,
					"updated_at":       now,
				}).Error; err != nil {
					return err
				}
				_ = markQueueCompletedPG(tx, domHold.ID, queueID, now)
				receipt = billingcontract.SettleReceipt{
					HoldID:       domHold.ID,
					SettledYuan:  zero,
					CostYuan:     zero,
					BillingState: "cancelled",
				}
				return nil
			}

			// Case 2: 缺失有效上游用量 -> 严禁按预估瞎扣，保持冻结转入 pending_usage 等待迟到凭据或复核释放
			if !billingservice.HasValidUsage(domHold.PriceSnapshot, in) {
				if err := tx.Model(&holdRow{}).Where("id = ?", domHold.ID).Updates(map[string]any{
					"state":       "pending_usage",
					"upstream_id": in.UpstreamID,
					"reason_code": "missing_usage",
					"updated_at":  now,
				}).Error; err != nil {
					return err
				}
				_ = markQueueCompletedPG(tx, domHold.ID, queueID, now)
				receipt = billingcontract.SettleReceipt{
					HoldID:       domHold.ID,
					SettledYuan:  decimal.Zero,
					CostYuan:     decimal.Zero,
					BillingState: "pending_usage",
				}
				return nil
			}

			// Case 3: 合法真实用量 -> 释放预冻结 + 按冻结快照实扣入链式流水
			saleYuan, costYuan := billingservice.ComputeSettlementAmounts(domHold.PriceSnapshot, in)
			maxAffordable := w.Balance.Sub(w.Frozen).Add(domHold.OutstandingHold).Round(6)
			if saleYuan.GreaterThan(maxAffordable) {
				saleYuan = maxAffordable
			}
			if saleYuan.IsNegative() {
				saleYuan = decimal.Zero
			}

			if err := releaseOutstandingPG(tx, &w, &domHold, "settled", now); err != nil {
				return err
			}

			if saleYuan.IsPositive() {
				nextSeq := w.LedgerSeq + 1
				balBefore := w.Balance.Round(6)
				balAfter := balBefore.Sub(saleYuan).Round(6)
				holdIDCopy := domHold.ID
				lRow := ledgerRow{
					ID:            uuidv7.New(),
					WalletID:      w.ID,
					UserID:        w.UserID,
					Seq:           nextSeq,
					OperationKey:  "settle:" + domHold.ID,
					Currency:      w.Currency,
					Kind:          "consume",
					BalanceBefore: balBefore,
					Amount:        saleYuan.Neg(),
					BalanceAfter:  balAfter,
					HoldID:        &holdIDCopy,
					ReasonCode:    "model_consume",
					Remark:        domHold.ModelKey,
					CreatedAt:     now,
				}
				if err := tx.Create(&lRow).Error; err != nil {
					return err
				}
				w.Balance = balAfter
				w.LedgerSeq = nextSeq
				if err := tx.Model(&walletRow{}).Where("id = ?", w.ID).Updates(map[string]any{
					"balance":    balAfter,
					"ledger_seq": nextSeq,
					"updated_at": now,
				}).Error; err != nil {
					return err
				}

				if domHold.SubscriptionID != "" && domHold.SubCyclePortionYuan.IsPositive() {
					subConsume := decimal.Min(saleYuan, domHold.SubCyclePortionYuan).Round(6)
					_ = tx.Exec(`
						UPDATE subscriptions
						SET current_cycle_consumed_yuan = current_cycle_consumed_yuan + $1,
						    updated_at = $2
						WHERE id = $3
					`, subConsume, now, domHold.SubscriptionID).Error
				}
			}

			if err := tx.Model(&holdRow{}).Where("id = ?", domHold.ID).Updates(map[string]any{
				"outstanding_hold":  decimal.Zero,
				"settled_yuan":      saleYuan,
				"cost_yuan":         costYuan,
				"state":             "settled",
				"prompt_tokens":     in.PromptTokens,
				"completion_tokens": in.CompletionTokens,
				"cached_tokens":     in.CachedTokens,
				"usage_units":       in.UsageUnits.Round(6),
				"upstream_id":       in.UpstreamID,
				"reason_code":       "settled",
				"settled_at":        now,
				"updated_at":        now,
			}).Error; err != nil {
				return err
			}
			_ = markQueueCompletedPG(tx, domHold.ID, queueID, now)
			receipt = billingcontract.SettleReceipt{
				HoldID:       domHold.ID,
				SettledYuan:  saleYuan,
				CostYuan:     costYuan,
				BillingState: "settled",
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &receipt, nil
	}

	// In-memory transaction
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.holds[in.HoldID]
	if !ok {
		return nil, errs.NotFound()
	}
	if in.NotStarted {
		if h.State == "settled" {
			return nil, errs.Conflict(errs.CodeHoldConflict, map[string]string{"state": "settled"})
		}
		if h.State != "reserved" && h.State != "cancelled" && h.State != "released_review" {
			return nil, errs.Conflict(errs.CodeDispatchForbidden, map[string]string{"state": h.State})
		}
		if h.State == "reserved" && h.DispatchedAt != nil {
			return nil, errs.Conflict(errs.CodeDispatchForbidden, map[string]string{"state": "dispatched"})
		}
	}
	if h.State == "settled" || h.State == "cancelled" || h.State == "released_review" {
		settled := decimal.Zero
		cost := decimal.Zero
		if h.SettledYuan != nil {
			settled = *h.SettledYuan
		}
		if h.CostYuan != nil {
			cost = *h.CostYuan
		}
		if q, exists := s.settleQueue[h.ID]; exists {
			q.State = "completed"
		}
		return &billingcontract.SettleReceipt{
			HoldID:       h.ID,
			SettledYuan:  settled,
			CostYuan:     cost,
			BillingState: h.State,
		}, nil
	}

	w := s.ensureWalletLocked(h.UserID, now)

	if in.NotStarted || in.Failed {
		s.releaseOutstandingLocked(w, h, "cancelled_or_failed", now)
		zero := decimal.Zero
		h.SettledYuan = &zero
		h.CostYuan = &zero
		h.State = "cancelled"
		if in.NotStarted {
			h.ReasonCode = "not_started"
		} else {
			h.ReasonCode = "upstream_failed"
		}
		h.SettledAt = &now
		h.UpdatedAt = now
		if q, exists := s.settleQueue[h.ID]; exists {
			q.State = "completed"
		}
		return &billingcontract.SettleReceipt{
			HoldID:       h.ID,
			SettledYuan:  zero,
			CostYuan:     zero,
			BillingState: "cancelled",
		}, nil
	}

	if !billingservice.HasValidUsage(h.PriceSnapshot, in) {
		h.State = "pending_usage"
		h.UpstreamID = in.UpstreamID
		h.ReasonCode = "missing_usage"
		h.UpdatedAt = now
		if q, exists := s.settleQueue[h.ID]; exists {
			q.State = "completed"
		}
		return &billingcontract.SettleReceipt{
			HoldID:       h.ID,
			SettledYuan:  decimal.Zero,
			CostYuan:     decimal.Zero,
			BillingState: "pending_usage",
		}, nil
	}

	saleYuan, costYuan := billingservice.ComputeSettlementAmounts(h.PriceSnapshot, in)
	maxAffordable := w.Balance.Sub(w.Frozen).Add(h.OutstandingHold).Round(6)
	if saleYuan.GreaterThan(maxAffordable) {
		saleYuan = maxAffordable
	}
	if saleYuan.IsNegative() {
		saleYuan = decimal.Zero
	}

	s.releaseOutstandingLocked(w, h, "settled", now)

	if saleYuan.IsPositive() {
		opKey := "settle:" + h.ID
		if !s.opKeys[opKey] {
			w.LedgerSeq++
			balBefore := w.Balance.Round(6)
			balAfter := balBefore.Sub(saleYuan).Round(6)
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
				Kind:          "consume",
				BalanceBefore: balBefore,
				Amount:        saleYuan.Neg(),
				BalanceAfter:  balAfter,
				HoldID:        h.ID,
				ReasonCode:    "model_consume",
				Remark:        h.ModelKey,
				CreatedAt:     now,
			})
			if h.SubscriptionID != "" && h.SubCyclePortionYuan.IsPositive() {
				if sub, exists := s.subs[h.SubscriptionID]; exists {
					sub.CurrentCycleConsumedYuan = sub.CurrentCycleConsumedYuan.Add(decimal.Min(saleYuan, h.SubCyclePortionYuan)).Round(6)
				}
			}
		}
	}

	h.SettledYuan = &saleYuan
	h.CostYuan = &costYuan
	h.State = "settled"
	h.PromptTokens = in.PromptTokens
	h.CompletionTokens = in.CompletionTokens
	h.CachedTokens = in.CachedTokens
	h.UsageUnits = in.UsageUnits.Round(6)
	h.UpstreamID = in.UpstreamID
	h.ReasonCode = "settled"
	h.SettledAt = &now
	h.UpdatedAt = now
	if q, exists := s.settleQueue[h.ID]; exists {
		q.State = "completed"
	}

	return &billingcontract.SettleReceipt{
		HoldID:       h.ID,
		SettledYuan:  saleYuan,
		CostYuan:     costYuan,
		BillingState: "settled",
	}, nil
}

func releaseOutstandingPG(tx *gorm.DB, w *walletRow, h *billingservice.BillingHold, reason string, now time.Time) error {
	rem := h.OutstandingHold.Round(6)
	if !rem.IsPositive() {
		return nil
	}
	evKey := "release:" + h.ID
	var existing int64
	if err := tx.Model(&holdEventRow{}).Where("event_key = ?", evKey).Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		h.OutstandingHold = decimal.Zero
		return nil
	}
	nextHoldSeq := w.HoldSeq + 1
	frzBefore := w.Frozen.Round(6)
	frzAfter := frzBefore.Sub(rem).Round(6)
	if frzAfter.IsNegative() {
		frzAfter = decimal.Zero
	}
	ev := holdEventRow{
		ID:           uuidv7.New(),
		WalletID:     w.ID,
		HoldID:       h.ID,
		Seq:          nextHoldSeq,
		EventKey:     evKey,
		Kind:         "release",
		Delta:        rem.Neg(),
		FrozenBefore: frzBefore,
		FrozenAfter:  frzAfter,
		ReasonCode:   reason,
		CreatedAt:    now,
	}
	if err := tx.Create(&ev).Error; err != nil {
		return err
	}
	w.Frozen = frzAfter
	w.HoldSeq = nextHoldSeq
	h.OutstandingHold = decimal.Zero
	return tx.Model(&walletRow{}).Where("id = ?", w.ID).Updates(map[string]any{
		"frozen":     frzAfter,
		"hold_seq":   nextHoldSeq,
		"updated_at": now,
	}).Error
}

func (s *Store) releaseOutstandingLocked(w *billingservice.WalletAccount, h *billingservice.BillingHold, reason string, now time.Time) {
	rem := h.OutstandingHold.Round(6)
	if !rem.IsPositive() {
		return
	}
	evKey := "release:" + h.ID
	if s.eventKeys[evKey] {
		h.OutstandingHold = decimal.Zero
		return
	}
	w.HoldSeq++
	frzBefore := w.Frozen.Round(6)
	frzAfter := frzBefore.Sub(rem).Round(6)
	if frzAfter.IsNegative() {
		frzAfter = decimal.Zero
	}
	w.Frozen = frzAfter
	w.UpdatedAt = now
	h.OutstandingHold = decimal.Zero
	s.eventKeys[evKey] = true
	s.holdEvents = append(s.holdEvents, billingservice.HoldEvent{
		ID:           uuidv7.New(),
		WalletID:     w.ID,
		HoldID:       h.ID,
		Seq:          w.HoldSeq,
		EventKey:     evKey,
		Kind:         "release",
		Delta:        rem.Neg(),
		FrozenBefore: frzBefore,
		FrozenAfter:  frzAfter,
		ReasonCode:   reason,
		CreatedAt:    now,
	})
}

func markQueueCompletedPG(tx *gorm.DB, holdID, queueID string, now time.Time) error {
	q := tx.Model(&settlementQueueRow{}).Where("hold_id = ?", holdID)
	if queueID != "" {
		q = tx.Model(&settlementQueueRow{}).Where("id = ?", queueID)
	}
	return q.Updates(map[string]any{
		"state":      "completed",
		"updated_at": now,
	}).Error
}

const maxSettlementAttempts = 20

func (s *Store) ClaimPendingSettlements(ctx context.Context, now time.Time, limit int) ([]billingservice.SettlementQueueItem, error) {
	if limit <= 0 {
		limit = 50
	}
	if s.pgEnabled() {
		var out []billingservice.SettlementQueueItem
		err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&settlementQueueRow{}).
				Where("state = 'pending' AND attempts >= ?", maxSettlementAttempts).
				Updates(map[string]any{
					"state":      "failed",
					"last_error": "max settlement attempts exceeded",
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
			var rows []settlementQueueRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
				Where("state = 'pending' AND attempts < ? AND next_retry_at <= ?", maxSettlementAttempts, now).
				Order("next_retry_at ASC").
				Limit(limit).
				Find(&rows).Error; err != nil {
				return err
			}
			out = make([]billingservice.SettlementQueueItem, 0, len(rows))
			nextRetry := now.Add(30 * time.Second)
			for _, r := range rows {
				nextAttempts := r.Attempts + 1
				if err := tx.Model(&settlementQueueRow{}).Where("id = ?", r.ID).Updates(map[string]any{
					"attempts":      nextAttempts,
					"next_retry_at": nextRetry,
					"updated_at":    now,
				}).Error; err != nil {
					return err
				}
				out = append(out, billingservice.SettlementQueueItem{
					ID:          r.ID,
					HoldID:      r.HoldID,
					Payload:     r.Payload,
					Attempts:    nextAttempts,
					State:       r.State,
					LastError:   r.LastError,
					NextRetryAt: nextRetry,
					CreatedAt:   r.CreatedAt,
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
	out := make([]billingservice.SettlementQueueItem, 0)
	for _, item := range s.settleQueue {
		if item.State != "pending" {
			continue
		}
		if item.Attempts >= maxSettlementAttempts {
			item.State = "failed"
			if item.LastError == "" {
				item.LastError = "max settlement attempts exceeded"
			}
			continue
		}
		if !item.NextRetryAt.After(now) {
			item.Attempts++
			item.NextRetryAt = now.Add(30 * time.Second)
			out = append(out, *item)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (s *Store) RefundSettledHold(ctx context.Context, operatorID, holdID, reason string, now time.Time) error {
	opKey := "refund_hold:" + holdID
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "hold consumption refund"
	}

	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var h holdRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", holdID).First(&h).Error; err != nil {
				return errs.NotFound()
			}
			if h.State == "reserved" || h.State == "dispatched" || h.State == "pending_usage" || h.State == "review" {
				var w walletRow
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", h.WalletID).First(&w).Error; err != nil {
					return err
				}
				domHold := h.toDomain()
				if err := releaseOutstandingPG(tx, &w, &domHold, "admin_force_refund", now); err != nil {
					return err
				}
				zero := decimal.Zero
				_ = markQueueCompletedPG(tx, domHold.ID, "", now)
				return tx.Model(&holdRow{}).Where("id = ?", domHold.ID).Updates(map[string]any{
					"outstanding_hold": decimal.Zero,
					"settled_yuan":     zero,
					"cost_yuan":        zero,
					"state":            "cancelled",
					"reason_code":      "admin_force_refund",
					"settled_at":       now,
					"updated_at":       now,
				}).Error
			}
			if h.State != "settled" || h.SettledYuan == nil || !h.SettledYuan.IsPositive() {
				return nil
			}
			var exist int64
			if err := tx.Model(&ledgerRow{}).Where("operation_key = ?", opKey).Count(&exist).Error; err != nil {
				return err
			}
			if exist > 0 {
				return nil
			}
			var w walletRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", h.WalletID).First(&w).Error; err != nil {
				return err
			}
			var origConsume ledgerRow
			var origIDPtr *string
			if err := tx.Where("hold_id = ? AND kind = 'consume'", holdID).First(&origConsume).Error; err == nil {
				idCopy := origConsume.ID
				origIDPtr = &idCopy
			}
			refundAmt := h.SettledYuan.Round(6)
			nextSeq := w.LedgerSeq + 1
			balBefore := w.Balance.Round(6)
			balAfter := balBefore.Add(refundAmt).Round(6)
			holdIDCopy := h.ID
			lRow := ledgerRow{
				ID:            uuidv7.New(),
				WalletID:      w.ID,
				UserID:        w.UserID,
				Seq:           nextSeq,
				OperationKey:  opKey,
				Currency:      w.Currency,
				Kind:          "refund",
				BalanceBefore: balBefore,
				Amount:        refundAmt,
				BalanceAfter:  balAfter,
				HoldID:        &holdIDCopy,
				OriginalID:    origIDPtr,
				OperatorID:    nullableUUIDPtr(operatorID),
				ReasonCode:    "hold_refund",
				Remark:        cleanReason,
				CreatedAt:     now,
			}
			if err := tx.Create(&lRow).Error; err != nil {
				return err
			}
			if err := tx.Model(&walletRow{}).Where("id = ?", w.ID).Updates(map[string]any{
				"balance":    balAfter,
				"ledger_seq": nextSeq,
				"updated_at": now,
			}).Error; err != nil {
				return err
			}
			return tx.Model(&holdRow{}).Where("id = ?", h.ID).Updates(map[string]any{
				"reason_code": "refunded",
				"updated_at":  now,
			}).Error
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.holds[holdID]
	if !ok {
		return errs.NotFound()
	}
	if h.State == "reserved" || h.State == "dispatched" || h.State == "pending_usage" || h.State == "review" {
		w := s.ensureWalletLocked(h.UserID, now)
		s.releaseOutstandingLocked(w, h, "admin_force_refund", now)
		zero := decimal.Zero
		h.SettledYuan = &zero
		h.CostYuan = &zero
		h.State = "cancelled"
		h.ReasonCode = "admin_force_refund"
		h.SettledAt = &now
		h.UpdatedAt = now
		if q, exists := s.settleQueue[h.ID]; exists {
			q.State = "completed"
		}
		return nil
	}
	if h.State != "settled" || h.SettledYuan == nil || !h.SettledYuan.IsPositive() || s.opKeys[opKey] {
		return nil
	}
	w := s.ensureWalletLocked(h.UserID, now)
	origID := ""
	for _, entry := range s.ledger {
		if entry.HoldID == holdID && entry.Kind == "consume" {
			origID = entry.ID
			break
		}
	}
	refundAmt := h.SettledYuan.Round(6)
	w.LedgerSeq++
	balBefore := w.Balance.Round(6)
	balAfter := balBefore.Add(refundAmt).Round(6)
	w.Balance = balAfter
	w.UpdatedAt = now
	h.ReasonCode = "refunded"
	h.UpdatedAt = now
	s.opKeys[opKey] = true
	s.ledger = append(s.ledger, billingservice.LedgerEntry{
		ID:            uuidv7.New(),
		WalletID:      w.ID,
		UserID:        w.UserID,
		Seq:           w.LedgerSeq,
		OperationKey:  opKey,
		Currency:      w.Currency,
		Kind:          "refund",
		BalanceBefore: balBefore,
		Amount:        refundAmt,
		BalanceAfter:  balAfter,
		HoldID:        h.ID,
		OriginalID:    origID,
		OperatorID:    operatorID,
		ReasonCode:    "hold_refund",
		Remark:        cleanReason,
		CreatedAt:     now,
	})
	return nil
}

// ---------------- 3. Live Ledger & Hold Event Chain Reconciliation ----------------

func (s *Store) ReconcileAll(ctx context.Context, now time.Time) (*billingservice.ReconcileReport, error) {
	var (
		wallets    []billingservice.WalletAccount
		ledgerByW  = make(map[string][]billingservice.LedgerEntry)
		eventsByW  = make(map[string][]billingservice.HoldEvent)
		outHoldByW = make(map[string]decimal.Decimal)
	)

	if s.pgEnabled() {
		tx := s.db.DB.WithContext(ctx)
		var wRows []walletRow
		if err := tx.Order("created_at ASC").Find(&wRows).Error; err != nil {
			return nil, err
		}
		for _, r := range wRows {
			wallets = append(wallets, r.toDomain())
		}
		var lRows []ledgerRow
		if err := tx.Order("wallet_id ASC, seq ASC").Find(&lRows).Error; err != nil {
			return nil, err
		}
		for _, r := range lRows {
			ledgerByW[r.WalletID] = append(ledgerByW[r.WalletID], r.toDomain())
		}
		var eRows []holdEventRow
		if err := tx.Order("wallet_id ASC, seq ASC").Find(&eRows).Error; err != nil {
			return nil, err
		}
		for _, e := range eRows {
			eventsByW[e.WalletID] = append(eventsByW[e.WalletID], billingservice.HoldEvent{
				ID:           e.ID,
				WalletID:     e.WalletID,
				HoldID:       e.HoldID,
				Seq:          e.Seq,
				EventKey:     e.EventKey,
				Kind:         e.Kind,
				Delta:        e.Delta.Round(6),
				FrozenBefore: e.FrozenBefore.Round(6),
				FrozenAfter:  e.FrozenAfter.Round(6),
				ReasonCode:   e.ReasonCode,
				CreatedAt:    e.CreatedAt,
			})
		}
		var hRows []holdRow
		if err := tx.Where("outstanding_hold > 0").Find(&hRows).Error; err != nil {
			return nil, err
		}
		for _, h := range hRows {
			outHoldByW[h.WalletID] = outHoldByW[h.WalletID].Add(h.OutstandingHold.Round(6))
		}
	} else {
		s.mu.Lock()
		for _, w := range s.wallets {
			wallets = append(wallets, *w)
		}
		for _, l := range s.ledger {
			ledgerByW[l.WalletID] = append(ledgerByW[l.WalletID], l)
		}
		for _, e := range s.holdEvents {
			eventsByW[e.WalletID] = append(eventsByW[e.WalletID], e)
		}
		for _, h := range s.holds {
			if h.OutstandingHold.IsPositive() {
				outHoldByW[h.WalletID] = outHoldByW[h.WalletID].Add(h.OutstandingHold.Round(6))
			}
		}
		s.mu.Unlock()
		for wid := range ledgerByW {
			rows := ledgerByW[wid]
			sort.Slice(rows, func(i, j int) bool { return rows[i].Seq < rows[j].Seq })
			ledgerByW[wid] = rows
		}
		for wid := range eventsByW {
			evs := eventsByW[wid]
			sort.Slice(evs, func(i, j int) bool { return evs[i].Seq < evs[j].Seq })
			eventsByW[wid] = evs
		}
	}

	issues := make([]billingservice.ReconcileIssue, 0)
	okCount := 0
	for _, w := range wallets {
		walletOK := true
		addIssue := func(kind, exp, obs, detail string) {
			walletOK = false
			issues = append(issues, billingservice.ReconcileIssue{
				WalletID: w.ID,
				UserID:   w.UserID,
				Kind:     kind,
				Expected: exp,
				Observed: obs,
				Detail:   detail,
			})
		}

		if w.Frozen.IsNegative() || w.Balance.LessThan(w.Frozen) {
			addIssue("wallet_invariant", "balance >= frozen >= 0", fmt.Sprintf("balance=%s frozen=%s", w.Balance.StringFixed(6), w.Frozen.StringFixed(6)), "wallet balance/frozen invariant broken")
		}

		// Verify chained money ledger
		lRows := ledgerByW[w.ID]
		if int64(len(lRows)) != w.LedgerSeq {
			addIssue("ledger_seq_count", fmt.Sprintf("%d", w.LedgerSeq), fmt.Sprintf("%d", len(lRows)), "ledger row count mismatch with wallet.ledger_seq")
		}
		expectedBal := decimal.Zero
		for idx, l := range lRows {
			expSeq := int64(idx + 1)
			if l.Seq != expSeq {
				addIssue("ledger_seq_gap", fmt.Sprintf("%d", expSeq), fmt.Sprintf("%d", l.Seq), "non-contiguous wallet_ledger seq")
			}
			if !l.BalanceBefore.Equal(expectedBal) {
				addIssue("ledger_chain_before", expectedBal.StringFixed(6), l.BalanceBefore.StringFixed(6), fmt.Sprintf("seq=%d balance_before discontinuity", l.Seq))
			}
			calcAfter := l.BalanceBefore.Add(l.Amount).Round(6)
			if !l.BalanceAfter.Equal(calcAfter) {
				addIssue("ledger_chain_math", calcAfter.StringFixed(6), l.BalanceAfter.StringFixed(6), fmt.Sprintf("seq=%d balance_before + amount != balance_after", l.Seq))
			}
			expectedBal = l.BalanceAfter
		}
		if !w.Balance.Equal(expectedBal) {
			addIssue("ledger_final_balance", expectedBal.StringFixed(6), w.Balance.StringFixed(6), "wallet.balance does not match chained ledger tail")
		}

		// Verify chained hold_events & outstanding_hold
		eRows := eventsByW[w.ID]
		if int64(len(eRows)) != w.HoldSeq {
			addIssue("hold_seq_count", fmt.Sprintf("%d", w.HoldSeq), fmt.Sprintf("%d", len(eRows)), "hold_events row count mismatch with wallet.hold_seq")
		}
		expectedFrz := decimal.Zero
		for idx, ev := range eRows {
			expSeq := int64(idx + 1)
			if ev.Seq != expSeq {
				addIssue("hold_seq_gap", fmt.Sprintf("%d", expSeq), fmt.Sprintf("%d", ev.Seq), "non-contiguous hold_events seq")
			}
			if !ev.FrozenBefore.Equal(expectedFrz) {
				addIssue("hold_chain_before", expectedFrz.StringFixed(6), ev.FrozenBefore.StringFixed(6), fmt.Sprintf("seq=%d frozen_before discontinuity", ev.Seq))
			}
			calcAfter := ev.FrozenBefore.Add(ev.Delta).Round(6)
			if !ev.FrozenAfter.Equal(calcAfter) {
				addIssue("hold_chain_math", calcAfter.StringFixed(6), ev.FrozenAfter.StringFixed(6), fmt.Sprintf("seq=%d frozen_before + delta != frozen_after", ev.Seq))
			}
			expectedFrz = ev.FrozenAfter
		}
		if !w.Frozen.Equal(expectedFrz) {
			addIssue("hold_final_frozen", expectedFrz.StringFixed(6), w.Frozen.StringFixed(6), "wallet.frozen does not match hold_events tail")
		}

		sumOut := outHoldByW[w.ID].Round(6)
		if !w.Frozen.Equal(sumOut) {
			addIssue("outstanding_hold_sum", sumOut.StringFixed(6), w.Frozen.StringFixed(6), "SUM(billing_holds.outstanding_hold) != wallet.frozen")
		}

		if walletOK {
			okCount++
		}
	}

	return &billingservice.ReconcileReport{
		CheckedWallets: len(wallets),
		OKWallets:      okCount,
		IssueCount:     len(issues),
		Issues:         issues,
		CheckedAt:      now,
	}, nil
}

func (s *Store) ListLedger(ctx context.Context, userID string, limit int) ([]billingservice.LedgerEntry, error) {
	if s.pgEnabled() {
		q := s.db.DB.WithContext(ctx).Model(&ledgerRow{})
		if userID != "" {
			if !uuidv7.IsValid(userID) {
				return []billingservice.LedgerEntry{}, nil
			}
			q = q.Where("user_id = ?", userID)
		}
		var rows []ledgerRow
		if err := q.Order("created_at DESC, seq DESC").Limit(limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]billingservice.LedgerEntry, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]billingservice.LedgerEntry, 0, len(s.ledger))
	for i := len(s.ledger) - 1; i >= 0; i-- {
		row := s.ledger[i]
		if userID != "" && row.UserID != userID {
			continue
		}
		out = append(out, row)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}
