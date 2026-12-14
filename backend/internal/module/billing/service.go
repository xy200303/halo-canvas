package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type redeemRecord struct {
	ID         string
	BatchNo    string
	CodeHash   string
	RewardType string // "plan" | "balance" | "credits"
	PlanCode   string
	GrantYuan  decimal.Decimal
	MaxUses    int
	UsedBy     map[string]bool
	IsActive   bool
	CreatedAt  time.Time
}

type Service struct {
	mu            sync.Mutex
	db            *gorm.DB
	activeTx      *gorm.DB
	signer        *crypto.EntitlementSigner
	nowFn         func() time.Time
	plans         map[string]*Plan
	packs         map[string]*CreditPack
	activeSubs    map[string]*Subscription
	allSubs       []*Subscription
	wallets       map[string]*CreditWallet
	welcomeIssued map[string]bool
	holds         map[string]*CreditHold // keyed by taskID
	orders        map[string]*Order      // keyed by orderNo
	devices       map[string][]*DeviceRecord
	trialClaims   map[string]string // deviceFingerprint -> userID
	redeems       map[string]*redeemRecord
	invoices      map[string]*InvoiceRequest
	ledger        []LedgerEntry
	nextLedger    int64
}

func NewService(signer *crypto.EntitlementSigner) *Service {
	s := &Service{
		signer:        signer,
		nowFn:         time.Now,
		plans:         make(map[string]*Plan),
		packs:         make(map[string]*CreditPack),
		activeSubs:    make(map[string]*Subscription),
		wallets:       make(map[string]*CreditWallet),
		welcomeIssued: make(map[string]bool),
		holds:         make(map[string]*CreditHold),
		orders:        make(map[string]*Order),
		devices:       make(map[string][]*DeviceRecord),
		trialClaims:   make(map[string]string),
		redeems:       make(map[string]*redeemRecord),
		invoices:      make(map[string]*InvoiceRequest),
		nextLedger:    1,
	}
	s.seedDefaults()
	return s
}

func (s *Service) SetClockForTest(fn func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nowFn = fn
}

func dec(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func (s *Service) seedDefaults() {
	promo888 := dec("888.00")
	defaultPlans := []Plan{
		{
			ID: uuid.NewString(), Code: "free", TierLevel: 0,
			Name: "免费版", NameI18n: map[string]string{"zh-CN": "免费版", "en-US": "Free"},
			Description: "基础本地画布体验", DescriptionI18n: map[string]string{"zh-CN": "基础本地画布体验", "en-US": "Basic local canvas experience"},
			DurationUnit: DurationLifetime, DurationValue: 0, IsPurchasable: false, PriceYuan: dec("0.00"),
			InitialGrantYuan: dec("0.00"), CycleGrantYuan: dec("0.00"), GrantCyclesLimit: 0,
			Entitlements: crypto.EntitlementSet{
				ByokEnabled: false, McpEnabled: false, CliEnabled: false, WatermarkFree: false,
				MaxByokMuseSlots: 0, MaxByokDoubaoSlots: 0, MaxPublishPerPlatform: 1,
				MaxDevices: 1, MaxDeviceRebinds: 0, MaxConcurrency: 1, CloudSyncMB: 128, ModelDiscountRate: "1.00",
			},
			SortOrder: 0, IsActive: true,
		},
		{
			ID: uuid.NewString(), Code: "trial_26h", TierLevel: 10,
			Name: "新客 26 小时体验卡", NameI18n: map[string]string{"zh-CN": "新客 26 小时体验卡", "en-US": "26h New User Trial"},
			Description: "新设备首次激活专享（不对外售卖）", DescriptionI18n: map[string]string{"zh-CN": "新设备首次激活专享", "en-US": "First-time device trial"},
			DurationUnit: DurationHour, DurationValue: 26, IsPurchasable: false, PriceYuan: dec("0.00"),
			InitialGrantYuan: dec("2.00"), CycleGrantYuan: dec("0.00"), GrantCyclesLimit: 0,
			Entitlements: crypto.EntitlementSet{
				ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: false,
				MaxByokMuseSlots: 2, MaxByokDoubaoSlots: 1, MaxPublishPerPlatform: 1,
				MaxDevices: 1, MaxDeviceRebinds: 0, MaxConcurrency: 2, CloudSyncMB: 256, ModelDiscountRate: "1.00",
			},
			SortOrder: 1, IsActive: true,
		},
		{
			ID: uuid.NewString(), Code: "monthly", TierLevel: 20,
			Name: "Pro 月付版", NameI18n: map[string]string{"zh-CN": "Pro 月付版", "en-US": "Pro Monthly"},
			Description: "30 天会员权益 + ¥10.00 算力额度", DescriptionI18n: map[string]string{"zh-CN": "30 天会员权益 + ¥10.00 算力额度", "en-US": "30-day Pro + ¥10.00 compute balance"},
			DurationUnit: DurationDay, DurationValue: 30, IsPurchasable: true, PriceYuan: dec("49.00"),
			InitialGrantYuan: dec("0.00"), CycleGrantYuan: dec("10.00"), GrantCyclesLimit: 1,
			Entitlements: crypto.EntitlementSet{
				ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: true,
				MaxByokMuseSlots: 5, MaxByokDoubaoSlots: 5, MaxPublishPerPlatform: 3,
				MaxDevices: 1, MaxDeviceRebinds: 1, MaxConcurrency: 4, CloudSyncMB: 1024, ModelDiscountRate: "0.95",
			},
			SortOrder: 2, IsActive: true,
		},
		{
			ID: uuid.NewString(), Code: "quarterly", TierLevel: 30,
			Name: "Pro 季付版", NameI18n: map[string]string{"zh-CN": "Pro 季付版", "en-US": "Pro Quarterly"},
			Description: "90 天会员权益 + 每 30 天发放 ¥15.00 算力额度（共 3 期）", DescriptionI18n: map[string]string{"zh-CN": "90 天会员权益 + 每 30 天发放 ¥15.00 算力额度（共 3 期）", "en-US": "90-day Pro + ¥15.00 balance/30d (3 cycles)"},
			DurationUnit: DurationDay, DurationValue: 90, IsPurchasable: true, PriceYuan: dec("129.00"),
			InitialGrantYuan: dec("0.00"), CycleGrantYuan: dec("15.00"), GrantCyclesLimit: 3,
			Entitlements: crypto.EntitlementSet{
				ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: true,
				MaxByokMuseSlots: 10, MaxByokDoubaoSlots: 10, MaxPublishPerPlatform: 5,
				MaxDevices: 2, MaxDeviceRebinds: 2, MaxConcurrency: 6, CloudSyncMB: 2048, ModelDiscountRate: "0.90",
			},
			SortOrder: 3, IsActive: true,
		},
		{
			ID: uuid.NewString(), Code: "yearly", TierLevel: 40,
			Name: "Studio 年付版", NameI18n: map[string]string{"zh-CN": "Studio 年付版", "en-US": "Studio Yearly"},
			Description: "365 天旗舰权益 + 每 30 天发放 ¥25.00 算力额度（共 12 期）", DescriptionI18n: map[string]string{"zh-CN": "365 天旗舰权益 + 每 30 天发放 ¥25.00 算力额度（共 12 期）", "en-US": "365-day Studio + ¥25.00 balance/30d (12 cycles)"},
			DurationUnit: DurationDay, DurationValue: 365, IsPurchasable: true, PriceYuan: dec("499.00"),
			InitialGrantYuan: dec("0.00"), CycleGrantYuan: dec("25.00"), GrantCyclesLimit: 12,
			Entitlements: crypto.EntitlementSet{
				ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: true,
				MaxByokMuseSlots: 20, MaxByokDoubaoSlots: 20, MaxPublishPerPlatform: 10,
				MaxDevices: 2, MaxDeviceRebinds: 3, MaxConcurrency: 8, CloudSyncMB: 4096, ModelDiscountRate: "0.85",
			},
			SortOrder: 4, IsRecommended: true, IsActive: true,
		},
		{
			ID: uuid.NewString(), Code: "lifetime", TierLevel: 99,
			Name: "永久权益授权版", NameI18n: map[string]string{"zh-CN": "永久权益授权版", "en-US": "Lifetime License"},
			Description: "软件会员权益终身有效；开卡一次性赠送 ¥50.00 算力额度（到账不过期，不永续送额度）", DescriptionI18n: map[string]string{"zh-CN": "软件会员权益终身有效；开卡一次性赠送 ¥50.00 算力额度（到账不过期，不永续送额度）", "en-US": "Lifetime software entitlements + one-time ¥50.00 compute balance (finite grant)"},
			DurationUnit: DurationLifetime, DurationValue: 0, IsPurchasable: true, PriceYuan: dec("1288.00"),
			PromoPriceYuan: &promo888, PromoLimit: 10,
			InitialGrantYuan: dec("50.00"), CycleGrantYuan: dec("0.00"), GrantCyclesLimit: 0,
			Entitlements: crypto.EntitlementSet{
				ByokEnabled: true, McpEnabled: true, CliEnabled: true, WatermarkFree: true,
				MaxByokMuseSlots: 50, MaxByokDoubaoSlots: 50, MaxPublishPerPlatform: 20,
				MaxDevices: 3, MaxDeviceRebinds: 3, MaxConcurrency: 8, CloudSyncMB: 4096, ModelDiscountRate: "0.85",
			},
			SortOrder: 5, IsActive: true,
		},
	}
	for _, p := range defaultPlans {
		cp := p
		s.plans[cp.Code] = &cp
	}

	defaultPacks := []CreditPack{
		{ID: uuid.NewString(), Code: "pack_1000", Name: "标准算力充值包", NameI18n: map[string]string{"zh-CN": "标准算力充值包", "en-US": "Standard Compute Pack"}, AmountYuan: dec("10.00"), BonusYuan: dec("0.00"), PriceYuan: dec("29.00"), MinTierLevel: 0, SortOrder: 1, IsActive: true},
		{ID: uuid.NewString(), Code: "pack_5000", Name: "进阶算力充值包", NameI18n: map[string]string{"zh-CN": "进阶算力充值包", "en-US": "Plus Compute Pack"}, AmountYuan: dec("50.00"), BonusYuan: dec("5.00"), PriceYuan: dec("129.00"), MinTierLevel: 0, SortOrder: 2, IsActive: true},
		{ID: uuid.NewString(), Code: "pack_20000_vip", Name: "会员专享巨量充值包", NameI18n: map[string]string{"zh-CN": "会员专享巨量充值包", "en-US": "VIP Mega Compute Pack"}, AmountYuan: dec("200.00"), BonusYuan: dec("30.00"), PriceYuan: dec("459.00"), MinTierLevel: 20, SortOrder: 3, IsActive: true},
	}
	for _, pk := range defaultPacks {
		cp := pk
		s.packs[cp.Code] = &cp
	}
}

func (s *Service) getOrCreateWalletLocked(userID string) *CreditWallet {
	w, ok := s.wallets[userID]
	if !ok {
		w = &CreditWallet{
			UserID:        userID,
			AvailableYuan: decimal.Zero,
			FrozenYuan:    decimal.Zero,
			DebtYuan:      decimal.Zero,
			UpdatedAt:     s.nowFn(),
		}
		s.wallets[userID] = w
	}
	return w
}

func (s *Service) appendLedgerLocked(userID, idemKey, txType string, deltaYuan, balAfterYuan decimal.Decimal, refType, refID, remark string) {
	d := deltaYuan.Round(6)
	after := balAfterYuan.Round(6)
	entry := LedgerEntry{
		ID:                s.nextLedger,
		UserID:            userID,
		IdempotencyKey:    idemKey,
		TxType:            txType,
		BalanceBeforeYuan: after.Sub(d).Round(6),
		DeltaYuan:         d,
		BalanceAfterYuan:  after,
		RefType:           refType,
		RefID:             refID,
		Remark:            remark,
		CreatedAt:         s.nowFn(),
	}
	s.nextLedger++
	s.ledger = append(s.ledger, entry)
}

func (s *Service) settleUserLocked(userID string, now time.Time) (*Subscription, Plan) {
	w := s.getOrCreateWalletLocked(userID)
	sub := s.activeSubs[userID]
	if sub != nil {
		if p, ok := s.plans[sub.PlanCode]; ok {
			grantedYuan, cyclesIssued := AdvanceRollingGrants(sub, *p, w, now)
			if grantedYuan.GreaterThan(decimal.Zero) && cyclesIssued > 0 {
				s.appendLedgerLocked(
					userID,
					"cycle:"+sub.ID+":"+strconv.Itoa(sub.GrantedCycles),
					"GRANT",
					grantedYuan,
					w.AvailableYuan,
					"subscription",
					sub.ID,
					"30-day rolling balance grant",
				)
				if s.activeTx == nil && s.db != nil {
					_ = s.persistWalletWithTxLocked(nil, w)
					_ = s.persistLedgerEntryWithTxLocked(nil, &s.ledger[len(s.ledger)-1])
				}
			}
			if sub.Status != "active" {
				s.persistSubscriptionWithTxLocked(nil, sub)
				delete(s.activeSubs, userID)
				sub = nil
			} else {
				if cyclesIssued > 0 {
					s.persistSubscriptionWithTxLocked(nil, sub)
				}
				return sub, *p
			}
		}
	}
	return nil, *s.plans["free"]
}

func (s *Service) ListCatalog(_ context.Context, locale string, includeUnpurchasable bool) ([]Plan, []CreditPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	plansOut := make([]Plan, 0, len(s.plans))
	for _, p := range s.plans {
		if !includeUnpurchasable && (!p.IsPurchasable || !p.IsActive) {
			continue
		}
		cp := *p
		cp.Name = i18n.ResolveLocalizedField(cp.NameI18n, locale, cp.Name)
		cp.Description = i18n.ResolveLocalizedField(cp.DescriptionI18n, locale, cp.Description)
		plansOut = append(plansOut, cp)
	}
	slices.SortFunc(plansOut, func(a, b Plan) int { return a.SortOrder - b.SortOrder })

	packsOut := make([]CreditPack, 0, len(s.packs))
	for _, pk := range s.packs {
		if !includeUnpurchasable && !pk.IsActive {
			continue
		}
		cp := *pk
		cp.Name = i18n.ResolveLocalizedField(cp.NameI18n, locale, cp.Name)
		packsOut = append(packsOut, cp)
	}
	slices.SortFunc(packsOut, func(a, b CreditPack) int { return a.SortOrder - b.SortOrder })
	return plansOut, packsOut, nil
}

func (s *Service) UpsertPlan(_ context.Context, plan Plan) (Plan, error) {
	if strings.TrimSpace(plan.Code) == "" || strings.TrimSpace(plan.Name) == "" {
		return Plan{}, errs.BadRequest()
	}
	if err := ValidatePlanFiniteGrant(plan); err != nil {
		return Plan{}, err
	}
	plan.PriceYuan = plan.PriceYuan.Round(2)
	plan.InitialGrantYuan = plan.InitialGrantYuan.Round(2)
	plan.CycleGrantYuan = plan.CycleGrantYuan.Round(2)
	if plan.PromoPriceYuan != nil {
		pp := plan.PromoPriceYuan.Round(2)
		plan.PromoPriceYuan = &pp
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.plans[plan.Code]; ok {
		plan.ID = existing.ID
		plan.PromoSold = existing.PromoSold
		plan.PromoReserved = existing.PromoReserved
		if plan.SortOrder == 0 && existing.SortOrder != 0 {
			plan.SortOrder = existing.SortOrder
		}
		if plan.Description == "" {
			plan.Description = existing.Description
		}
		if plan.Entitlements.ModelDiscountRate == "" {
			plan.Entitlements.ModelDiscountRate = existing.Entitlements.ModelDiscountRate
		}
		if len(plan.NameI18n) == 0 {
			plan.NameI18n = map[string]string{"zh-CN": plan.Name}
			if en, hasEn := existing.NameI18n["en-US"]; hasEn && plan.Name == existing.Name {
				plan.NameI18n["en-US"] = en
			}
		} else {
			cpMap := make(map[string]string, len(plan.NameI18n)+1)
			for k, v := range plan.NameI18n {
				cpMap[k] = v
			}
			cpMap["zh-CN"] = plan.Name
			plan.NameI18n = cpMap
		}
		if len(plan.DescriptionI18n) == 0 && plan.Description != "" {
			plan.DescriptionI18n = map[string]string{"zh-CN": plan.Description}
			if en, hasEn := existing.DescriptionI18n["en-US"]; hasEn && plan.Description == existing.Description {
				plan.DescriptionI18n["en-US"] = en
			}
		} else if len(plan.DescriptionI18n) > 0 && plan.Description != "" {
			cpDesc := make(map[string]string, len(plan.DescriptionI18n)+1)
			for k, v := range plan.DescriptionI18n {
				cpDesc[k] = v
			}
			cpDesc["zh-CN"] = plan.Description
			plan.DescriptionI18n = cpDesc
		}
	} else {
		if plan.ID == "" {
			plan.ID = uuid.NewString()
		}
		if plan.SortOrder == 0 {
			plan.SortOrder = len(s.plans) + 1
		}
		if len(plan.NameI18n) == 0 {
			plan.NameI18n = map[string]string{"zh-CN": plan.Name}
		}
		if len(plan.DescriptionI18n) == 0 && plan.Description != "" {
			plan.DescriptionI18n = map[string]string{"zh-CN": plan.Description}
		}
	}
	if plan.Entitlements.ModelDiscountRate == "" {
		plan.Entitlements.ModelDiscountRate = "1.00"
	}
	if plan.Entitlements.MaxDevices <= 0 {
		plan.Entitlements.MaxDevices = 1
	}
	if plan.Entitlements.MaxConcurrency <= 0 {
		plan.Entitlements.MaxConcurrency = 1
	}
	cp := plan
	s.plans[cp.Code] = &cp
	s.persistPlanWithTxLocked(nil, &cp)
	return cp, nil
}

func (s *Service) UpsertCreditPack(_ context.Context, pack CreditPack) (CreditPack, error) {
	if strings.TrimSpace(pack.Code) == "" ||
		strings.TrimSpace(pack.Name) == "" ||
		pack.AmountYuan.LessThanOrEqual(decimal.Zero) ||
		pack.BonusYuan.IsNegative() ||
		pack.PriceYuan.LessThanOrEqual(decimal.Zero) ||
		pack.MinTierLevel < 0 {
		return CreditPack{}, errs.BadRequest()
	}
	pack.AmountYuan = pack.AmountYuan.Round(2)
	pack.BonusYuan = pack.BonusYuan.Round(2)
	pack.PriceYuan = pack.PriceYuan.Round(2)

	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.packs[pack.Code]; ok {
		pack.ID = existing.ID
		if pack.SortOrder == 0 && existing.SortOrder != 0 {
			pack.SortOrder = existing.SortOrder
		}
		cpName := map[string]string{"zh-CN": pack.Name}
		if en, hasEn := existing.NameI18n["en-US"]; hasEn && pack.Name == existing.Name {
			cpName["en-US"] = en
		}
		pack.NameI18n = cpName
	} else {
		if pack.ID == "" {
			pack.ID = uuid.NewString()
		}
		if pack.SortOrder == 0 {
			pack.SortOrder = len(s.packs) + 1
		}
		if len(pack.NameI18n) == 0 {
			pack.NameI18n = map[string]string{"zh-CN": pack.Name}
		}
	}
	cp := pack
	s.packs[cp.Code] = &cp
	s.persistPackWithTxLocked(nil, &cp)
	return cp, nil
}

func (s *Service) IssueEntitlement(_ context.Context, userID, deviceFP, deviceName, platform string) (*EntitlementBundle, error) {
	if strings.TrimSpace(deviceFP) == "" {
		return nil, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	sub, effPlan := s.settleUserLocked(userID, now)
	RefreshLifetimeRebindWindow(sub, now)

	devList := s.devices[userID]
	var matched *DeviceRecord
	activeCount := 0
	for _, d := range devList {
		if d.IsActive {
			activeCount++
			if d.DeviceFingerprint == deviceFP {
				matched = d
			}
		}
	}
	if matched == nil {
		if activeCount >= effPlan.Entitlements.MaxDevices {
			remRebinds := effPlan.Entitlements.MaxDeviceRebinds
			if sub != nil {
				remRebinds -= sub.RebindUsedCount
				if remRebinds < 0 {
					remRebinds = 0
				}
			}
			return nil, errs.Forbidden(errs.CodeDeviceLimitReached, map[string]string{
				"max_devices":       strconv.Itoa(effPlan.Entitlements.MaxDevices),
				"remaining_rebinds": strconv.Itoa(remRebinds),
			})
		}
		rec := &DeviceRecord{
			ID:                uuid.NewString(),
			UserID:            userID,
			DeviceFingerprint: deviceFP,
			DeviceName:        deviceName,
			Platform:          platform,
			IsActive:          true,
			BoundAt:           now,
			LastSeenAt:        now,
		}
		s.devices[userID] = append(s.devices[userID], rec)
		s.persistDeviceLocked(rec)
	} else {
		matched.LastSeenAt = now
		if deviceName != "" {
			matched.DeviceName = deviceName
		}
		s.persistDeviceLocked(matched)
	}

	return s.buildEntitlementBundleLocked(userID, deviceFP, sub, effPlan, now)
}

func (s *Service) buildEntitlementBundleLocked(userID, deviceFP string, sub *Subscription, effPlan Plan, now time.Time) (*EntitlementBundle, error) {
	var subExpStr *string
	if sub != nil && sub.ExpiresAt != nil {
		str := sub.ExpiresAt.UTC().Format(time.RFC3339)
		subExpStr = &str
	}
	claims := crypto.EntitlementClaims{
		Sub:                   userID,
		PlanCode:              effPlan.Code,
		TierLevel:             effPlan.TierLevel,
		DeviceFingerprint:     deviceFP,
		IssuedAt:              now.Unix(),
		TokenExpiresAt:        now.Add(48 * time.Hour).Unix(),
		SubscriptionExpiresAt: subExpStr,
		Entitlements:          effPlan.Entitlements,
	}
	tok, err := s.signer.SignEntitlement(claims)
	if err != nil {
		return nil, err
	}
	w := *s.getOrCreateWalletLocked(userID)
	devsOut := make([]DeviceRecord, 0)
	for _, d := range s.devices[userID] {
		if d.IsActive {
			devsOut = append(devsOut, *d)
		}
	}
	var subCopy *Subscription
	if sub != nil {
		cp := *sub
		subCopy = &cp
	}
	return &EntitlementBundle{
		Token:        tok,
		PublicKeyHex: s.signer.PublicKeyHex(),
		Claims:       claims,
		Subscription: subCopy,
		Wallet:       w,
		Devices:      devsOut,
	}, nil
}

func (s *Service) ListDevices(_ context.Context, userID string) ([]DeviceRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]DeviceRecord, 0)
	for _, d := range s.devices[userID] {
		if d.IsActive {
			out = append(out, *d)
		}
	}
	return out, nil
}

func (s *Service) RebindDevice(_ context.Context, userID, oldDeviceFP, newDeviceFP, newDeviceName, platform string) (*EntitlementBundle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	sub, effPlan := s.settleUserLocked(userID, now)
	RefreshLifetimeRebindWindow(sub, now)

	usedRebinds := 0
	if sub != nil {
		usedRebinds = sub.RebindUsedCount
	}
	if usedRebinds >= effPlan.Entitlements.MaxDeviceRebinds {
		return nil, errs.Forbidden(errs.CodeDeviceRebindExhausted)
	}

	var targetOld *DeviceRecord
	for _, d := range s.devices[userID] {
		if d.IsActive && d.DeviceFingerprint == oldDeviceFP {
			targetOld = d
			break
		}
	}
	if targetOld == nil {
		return nil, errs.NotFound()
	}
	targetOld.IsActive = false
	s.persistDeviceLocked(targetOld)
	if sub != nil {
		sub.RebindUsedCount++
		s.persistSubscriptionWithTxLocked(nil, sub)
	}
	newDev := &DeviceRecord{
		ID:                uuid.NewString(),
		UserID:            userID,
		DeviceFingerprint: newDeviceFP,
		DeviceName:        newDeviceName,
		Platform:          platform,
		IsActive:          true,
		BoundAt:           now,
		LastSeenAt:        now,
	}
	s.devices[userID] = append(s.devices[userID], newDev)
	s.persistDeviceLocked(newDev)
	return s.buildEntitlementBundleLocked(userID, newDeviceFP, sub, effPlan, now)
}

func (s *Service) ClaimDeviceTrial(_ context.Context, userID, deviceFP, clientIP string) (*Subscription, error) {
	if strings.TrimSpace(deviceFP) == "" {
		return nil, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, claimed := s.trialClaims[deviceFP]; claimed {
		return nil, errs.Conflict(errs.CodeTrialAlreadyClaimed)
	}
	var created *Subscription
	err := s.withUserWalletTx(userID, func(tx *gorm.DB) error {
		now := s.nowFn()
		currSub, _ := s.settleUserLocked(userID, now)
		if currSub != nil {
			return errs.Conflict(errs.CodeSubscriptionHigherTier, map[string]string{"current_plan": currSub.PlanCode})
		}
		trialPlan := *s.plans["trial_26h"]
		s.trialClaims[deviceFP] = userID
		s.persistTrialClaimWithTxLocked(tx, deviceFP, userID, clientIP, now)
		created = s.activateSubscriptionLocked(userID, trialPlan, "", decimal.Zero, "trial", now)
		return nil
	})
	if err != nil {
		return nil, err
	}
	cp := *created
	return &cp, nil
}

func (s *Service) currentCycleBoundsLocked(sub *Subscription, now time.Time) (start time.Time, end time.Time, unfrozenGrantYuan decimal.Decimal) {
	if sub.NextGrantAt != nil {
		end = *sub.NextGrantAt
		start = end.Add(-cycleWindow)
	} else if sub.ExpiresAt != nil {
		end = *sub.ExpiresAt
		start = sub.StartedAt
	} else {
		start = sub.StartedAt
		end = now
	}
	w := s.getOrCreateWalletLocked(sub.UserID)
	remCycle := sub.currentCycleGrantYuan.Sub(sub.currentCycleConsumedYuan)
	if remCycle.LessThan(decimal.Zero) {
		remCycle = decimal.Zero
	}
	unfrozenGrantYuan = decimal.Min(w.AvailableYuan, remCycle)
	if unfrozenGrantYuan.LessThan(decimal.Zero) {
		unfrozenGrantYuan = decimal.Zero
	}
	return start, end, unfrozenGrantYuan
}

func (s *Service) QuoteUpgrade(_ context.Context, userID, targetPlanCode string) (*UpgradeQuote, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	sub, _ := s.settleUserLocked(userID, now)
	target, ok := s.plans[targetPlanCode]
	if !ok {
		return nil, errs.NotFound()
	}
	if sub == nil {
		priceYuan, _ := EffectivePlanPrice(*target)
		var expStr *string
		if exp := CalculatePlanExpiry(*target, now); exp != nil {
			formatted := exp.UTC().Format(time.RFC3339)
			expStr = &formatted
		}
		imm := target.InitialGrantYuan
		if target.GrantCyclesLimit > 0 {
			imm = imm.Add(target.CycleGrantYuan)
		}
		return &UpgradeQuote{
			FromPlanCode:       "free",
			ToPlanCode:         target.Code,
			OriginalYuan:       priceYuan.StringFixed(2),
			ProratedCreditYuan: "0.00",
			PayableYuan:        priceYuan.StringFixed(2),
			UnissuedFullCycles: 0,
			CurrentCycleRatio:  "0.0000",
			NewExpiresAt:       expStr,
			ImmediateGrantYuan: imm.StringFixed(2),
			MaxGrantCycles:     target.GrantCyclesLimit,
		}, nil
	}
	cStart, cEnd, unfrozenGrant := s.currentCycleBoundsLocked(sub, now)
	return CalculateUpgradeQuote(*sub, *target, cStart, cEnd, now, unfrozenGrant)
}

func (s *Service) expireTimedOutPendingOrdersLocked(now time.Time) {
	for _, ord := range s.orders {
		if ord.Status == "pending" && !now.Before(ord.ExpiresAt) {
			ord.Status = "expired"
			s.persistOrderWithTxLocked(nil, ord)
			if ord.IsPromo {
				if p, ok := s.plans[ord.TargetID]; ok && p.PromoReserved > 0 {
					p.PromoReserved--
					s.persistPlanWithTxLocked(nil, p)
				}
			}
		}
	}
}

func (s *Service) CreateOrder(_ context.Context, userID, orderType, targetCode, tosVersion string) (*Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	s.expireTimedOutPendingOrdersLocked(now)

	for _, ord := range s.orders {
		if ord.UserID == userID && ord.Status == "pending" {
			return nil, errs.Conflict(errs.CodeOrderAlreadyPending, map[string]string{"order_no": ord.OrderNo})
		}
	}

	sub, effPlan := s.settleUserLocked(userID, now)
	if tosVersion == "" {
		tosVersion = "v1.0"
	}

	switch orderType {
	case "credit_pack":
		pk, ok := s.packs[targetCode]
		if !ok || !pk.IsActive {
			return nil, errs.NotFound()
		}
		if effPlan.TierLevel < pk.MinTierLevel {
			return nil, errs.Forbidden(errs.CodePackTierRequired, map[string]string{
				"min_tier": strconv.Itoa(pk.MinTierLevel),
			})
		}
		ord := &Order{
			ID:           uuid.NewString(),
			OrderNo:      "HC" + strconv.FormatInt(now.UnixNano(), 10),
			UserID:       userID,
			OrderType:    "credit_pack",
			TargetID:     pk.Code,
			OriginalYuan: pk.PriceYuan,
			DiscountYuan: decimal.Zero,
			PayableYuan:  pk.PriceYuan,
			TosVersion:   tosVersion,
			Status:       "pending",
			ExpiresAt:    now.Add(15 * time.Minute),
			CreatedAt:    now,
		}
		s.orders[ord.OrderNo] = ord
		s.persistOrderWithTxLocked(nil, ord)
		cp := *ord
		return &cp, nil

	case "subscription", "subscription_upgrade":
		plan, ok := s.plans[targetCode]
		if !ok {
			return nil, errs.NotFound()
		}
		if err := ValidateSubscriptionPurchase(sub, *plan); err != nil {
			return nil, err
		}
		origYuan, isPromo := EffectivePlanPrice(*plan)
		discountYuan := decimal.Zero
		resolvedType := "subscription"
		if sub != nil {
			resolvedType = "subscription_upgrade"
			cStart, cEnd, unfrozenGrant := s.currentCycleBoundsLocked(sub, now)
			quote, err := CalculateUpgradeQuote(*sub, *plan, cStart, cEnd, now, unfrozenGrant)
			if err != nil {
				return nil, err
			}
			discountYuan = dec(quote.ProratedCreditYuan)
		}
		if isPromo {
			plan.PromoReserved++
			s.persistPlanWithTxLocked(nil, plan)
		}
		ord := &Order{
			ID:           uuid.NewString(),
			OrderNo:      "HC" + strconv.FormatInt(now.UnixNano(), 10),
			UserID:       userID,
			OrderType:    resolvedType,
			TargetID:     plan.Code,
			OriginalYuan: origYuan,
			DiscountYuan: discountYuan,
			PayableYuan:  origYuan.Sub(discountYuan).Round(2),
			IsPromo:      isPromo,
			TosVersion:   tosVersion,
			Status:       "pending",
			ExpiresAt:    now.Add(15 * time.Minute),
			CreatedAt:    now,
		}
		s.orders[ord.OrderNo] = ord
		s.persistOrderWithTxLocked(nil, ord)
		cp := *ord
		return &cp, nil

	default:
		return nil, errs.BadRequest()
	}
}

func (s *Service) CancelPendingOrder(_ context.Context, userID, orderNo string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[orderNo]
	if !ok || ord.UserID != userID {
		return errs.NotFound()
	}
	if ord.Status != "pending" {
		return nil
	}
	ord.Status = "cancelled"
	s.persistOrderWithTxLocked(nil, ord)
	if ord.IsPromo {
		if p, ok := s.plans[ord.TargetID]; ok && p.PromoReserved > 0 {
			p.PromoReserved--
			s.persistPlanWithTxLocked(nil, p)
		}
	}
	return nil
}

func (s *Service) GetOrder(_ context.Context, userID, orderNo string, isAdmin bool) (*Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireTimedOutPendingOrdersLocked(s.nowFn())
	ord, ok := s.orders[strings.TrimSpace(orderNo)]
	if !ok || (!isAdmin && ord.UserID != strings.TrimSpace(userID)) {
		return nil, errs.NotFound()
	}
	cp := *ord
	return &cp, nil
}

func (s *Service) ListUserOrders(_ context.Context, userID string) ([]Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireTimedOutPendingOrdersLocked(s.nowFn())
	uid := strings.TrimSpace(userID)
	out := make([]Order, 0)
	for _, ord := range s.orders {
		if ord.UserID == uid {
			out = append(out, *ord)
		}
	}
	slices.SortFunc(out, func(a, b Order) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (s *Service) SetOrderPaymentSession(_ context.Context, orderNo, payChannel, codeURL string) (*Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[strings.TrimSpace(orderNo)]
	if !ok {
		return nil, errs.NotFound()
	}
	if ord.Status != "pending" {
		cp := *ord
		return &cp, nil
	}
	ord.PayChannel = strings.TrimSpace(payChannel)
	ord.CodeURL = strings.TrimSpace(codeURL)
	s.persistOrderWithTxLocked(nil, ord)
	cp := *ord
	return &cp, nil
}

func (s *Service) SetOrderRefundTx(_ context.Context, orderNo, refundTxID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ord, ok := s.orders[strings.TrimSpace(orderNo)]; ok {
		ord.RefundTxID = strings.TrimSpace(refundTxID)
		s.persistOrderWithTxLocked(nil, ord)
	}
}

func (s *Service) ConfirmOrderPaid(_ context.Context, orderNo, payChannel, channelTxID string) (*Order, error) {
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
	if ord.Status != "pending" {
		return nil, errs.BadRequest()
	}

	err := s.withUserWalletTx(ord.UserID, func(tx *gorm.DB) error {
		now := s.nowFn()
		ord.Status = "paid"
		ord.PaidAt = &now
		if strings.TrimSpace(payChannel) != "" {
			ord.PayChannel = strings.TrimSpace(payChannel)
		}
		if strings.TrimSpace(channelTxID) != "" {
			ord.ChannelTxID = strings.TrimSpace(channelTxID)
		}
		w := s.getOrCreateWalletLocked(ord.UserID)

		if ord.OrderType == "credit_pack" {
			pk := s.packs[ord.TargetID]
			total := pk.AmountYuan.Add(pk.BonusYuan).Round(6)
			if w.DebtYuan.GreaterThan(decimal.Zero) {
				repay := decimal.Min(w.DebtYuan, total)
				w.DebtYuan = w.DebtYuan.Sub(repay).Round(6)
				w.AvailableYuan = w.AvailableYuan.Add(total.Sub(repay)).Round(6)
			} else {
				w.AvailableYuan = w.AvailableYuan.Add(total).Round(6)
			}
			w.UpdatedAt = now
			s.appendLedgerLocked(ord.UserID, "order:"+ord.OrderNo, "TOPUP", total, w.AvailableYuan, "order", ord.OrderNo, pk.Name)
		} else {
			plan := s.plans[ord.TargetID]
			if ord.IsPromo {
				if plan.PromoReserved > 0 {
					plan.PromoReserved--
				}
				plan.PromoSold++
				s.persistPlanWithTxLocked(tx, plan)
			}
			s.activateSubscriptionLocked(ord.UserID, *plan, ord.ID, ord.PayableYuan, "order", now)
		}
		s.persistOrderWithTxLocked(tx, ord)
		return nil
	})
	if err != nil {
		return nil, err
	}

	cp := *ord
	return &cp, nil
}

func (s *Service) activateSubscriptionLocked(userID string, plan Plan, orderID string, paidYuan decimal.Decimal, source string, now time.Time) *Subscription {
	w := s.getOrCreateWalletLocked(userID)
	newSubID := uuid.NewString()

	// Archive previous active subscription & clear only the unconsumed portion of its current cycle grant (which was converted into proration discount).
	prev := s.activeSubs[userID]
	if prev != nil && prev.Status == "active" {
		_, _, unfrozenPrevCycle := s.currentCycleBoundsLocked(prev, now)
		prev.Status = "upgraded"
		prev.UpgradedToID = ""
		prev.NextGrantAt = nil
		prev.currentCycleGrantYuan = decimal.Zero
		prev.currentCycleConsumedYuan = decimal.Zero
		if unfrozenPrevCycle.GreaterThan(decimal.Zero) {
			w.AvailableYuan = w.AvailableYuan.Sub(unfrozenPrevCycle).Round(6)
			if w.AvailableYuan.IsNegative() {
				w.AvailableYuan = decimal.Zero
			}
			w.UpdatedAt = now
			s.appendLedgerLocked(userID, "upgrade_reset:"+prev.ID, "UPGRADE_RESET", unfrozenPrevCycle.Neg(), w.AvailableYuan, "subscription", prev.ID, "prior tier current cycle grant converted on upgrade")
		}
		// Persist status='upgraded' with NULL upgraded_to_id first so idx_subscriptions_single_active is freed before inserting newSubID
		s.persistSubscriptionWithTxLocked(nil, prev)
	}

	exp := CalculatePlanExpiry(plan, now)
	var rebindReset *time.Time
	if exp == nil {
		rr := now.Add(365 * 24 * time.Hour)
		rebindReset = &rr
	}

	sub := &Subscription{
		ID:               newSubID,
		UserID:           userID,
		PlanID:           plan.ID,
		PlanCode:         plan.Code,
		TierLevel:        plan.TierLevel,
		OrderID:          orderID,
		PaidAmountYuan:   paidYuan.Round(2),
		Source:           source,
		Status:           "active",
		StartedAt:        now,
		ExpiresAt:        exp,
		MaxGrantCycles:   plan.GrantCyclesLimit,
		GrantedCycles:    0,
		TotalGrantedYuan: decimal.Zero,
		RebindResetAt:    rebindReset,
	}

	// 1. One-time initial welcome balance (trial_26h / lifetime; credited to single non-expiring wallet, never minted again)
	if plan.InitialGrantYuan.GreaterThan(decimal.Zero) {
		w.AvailableYuan = w.AvailableYuan.Add(plan.InitialGrantYuan).Round(6)
		w.UpdatedAt = now
		sub.TotalGrantedYuan = sub.TotalGrantedYuan.Add(plan.InitialGrantYuan).Round(6)
		sub.currentCycleGrantYuan = sub.currentCycleGrantYuan.Add(plan.InitialGrantYuan).Round(6)
		s.appendLedgerLocked(userID, "init_grant:"+sub.ID, "GRANT", plan.InitialGrantYuan, w.AvailableYuan, "subscription", sub.ID, "initial welcome balance")
	}

	// 2. Cycle #1 grant (if plan has finite cycle grants > 0)
	if plan.GrantCyclesLimit > 0 && plan.CycleGrantYuan.GreaterThan(decimal.Zero) {
		sub.GrantedCycles = 1
		sub.TotalGrantedYuan = sub.TotalGrantedYuan.Add(plan.CycleGrantYuan).Round(6)
		sub.currentCycleGrantYuan = sub.currentCycleGrantYuan.Add(plan.CycleGrantYuan).Round(6)
		w.AvailableYuan = w.AvailableYuan.Add(plan.CycleGrantYuan).Round(6)
		w.UpdatedAt = now
		s.appendLedgerLocked(userID, "cycle_1:"+sub.ID, "GRANT", plan.CycleGrantYuan, w.AvailableYuan, "subscription", sub.ID, "cycle 1 balance grant")

		if sub.GrantedCycles < sub.MaxGrantCycles {
			next := now.Add(cycleWindow)
			sub.NextGrantAt = &next
		}
	}

	s.activeSubs[userID] = sub
	s.allSubs = append(s.allSubs, sub)
	s.persistSubscriptionWithTxLocked(nil, sub)
	if prev != nil && prev.Status == "upgraded" && prev.ID != sub.ID {
		prev.UpgradedToID = newSubID
		s.persistSubscriptionWithTxLocked(nil, prev)
	}
	return sub
}

func (s *Service) RefundOrderClawback(_ context.Context, orderNo, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ord, ok := s.orders[orderNo]
	if !ok || ord.Status != "paid" {
		return errs.NotFound()
	}
	return s.withUserWalletTx(ord.UserID, func(tx *gorm.DB) error {
		now := s.nowFn()
		ord.Status = "refunded"
		ord.RefundedAt = &now
		ord.RefundReason = strings.TrimSpace(reason)
		w := s.getOrCreateWalletLocked(ord.UserID)

		if ord.OrderType == "credit_pack" {
			pk := s.packs[ord.TargetID]
			revoke := pk.AmountYuan.Add(pk.BonusYuan).Round(6)
			deducted, debt := ApplyClawback(w, revoke, now)
			s.appendLedgerLocked(ord.UserID, "clawback:"+ord.OrderNo, "CLAWBACK", deducted.Add(debt).Neg(), w.AvailableYuan, "order", ord.OrderNo, reason)
		} else {
			if sub := s.activeSubs[ord.UserID]; sub != nil && sub.OrderID == ord.ID {
				sub.Status = "cancelled"
				sub.NextGrantAt = nil
				delete(s.activeSubs, ord.UserID)
				s.persistSubscriptionWithTxLocked(tx, sub)
				deducted, debt := ApplyClawback(w, sub.TotalGrantedYuan, now)
				s.appendLedgerLocked(ord.UserID, "clawback:"+ord.OrderNo, "CLAWBACK", deducted.Add(debt).Neg(), w.AvailableYuan, "order", ord.OrderNo, reason)
			}
		}
		s.persistOrderWithTxLocked(tx, ord)
		return nil
	})
}

func hashRedeemCode(raw string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(raw))))
	return hex.EncodeToString(sum[:])
}

func (s *Service) CreateRedeemBatch(_ context.Context, batchNo, rewardType, planCode string, grantYuan decimal.Decimal, count int) ([]string, error) {
	if count <= 0 || count > 500 || grantYuan.IsNegative() {
		return nil, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	codes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		raw := fmt.Sprintf("HALO-%s-%s", strings.ToUpper(batchNo), strings.ToUpper(uuid.NewString()[:8]))
		h := hashRedeemCode(raw)
		rec := &redeemRecord{
			ID:         uuid.NewString(),
			BatchNo:    batchNo,
			CodeHash:   h,
			RewardType: rewardType,
			PlanCode:   planCode,
			GrantYuan:  grantYuan.Round(2),
			MaxUses:    1,
			UsedBy:     make(map[string]bool),
			IsActive:   true,
			CreatedAt:  s.nowFn(),
		}
		s.redeems[h] = rec
		s.persistRedeemCodeWithTxLocked(nil, rec)
		codes = append(codes, raw)
	}
	return codes, nil
}

func (s *Service) RedeemCode(_ context.Context, userID, rawCode, clientIP string) (string, error) {
	if strings.TrimSpace(rawCode) == "" {
		return "", errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.redeems[hashRedeemCode(rawCode)]
	if !ok || !rec.IsActive || len(rec.UsedBy) >= rec.MaxUses || rec.UsedBy[userID] {
		return "", errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
	}

	var rewardOut string
	err := s.withUserWalletTx(userID, func(tx *gorm.DB) error {
		now := s.nowFn()
		sub, _ := s.settleUserLocked(userID, now)
		if rec.RewardType == "plan" {
			plan, exists := s.plans[rec.PlanCode]
			if !exists {
				return errs.NotFound()
			}
			if sub != nil && sub.TierLevel >= plan.TierLevel {
				return errs.Conflict(errs.CodeSubscriptionHigherTier, map[string]string{"current_plan": sub.PlanCode})
			}
			rec.UsedBy[userID] = true
			s.persistRedeemCodeWithTxLocked(tx, rec)
			s.persistRedeemLogWithTxLocked(tx, rec.ID, userID, clientIP, now)
			s.activateSubscriptionLocked(userID, *plan, "", decimal.Zero, "redeem", now)
			rewardOut = "plan:" + plan.Code
			return nil
		}

		rec.UsedBy[userID] = true
		s.persistRedeemCodeWithTxLocked(tx, rec)
		s.persistRedeemLogWithTxLocked(tx, rec.ID, userID, clientIP, now)
		w := s.getOrCreateWalletLocked(userID)
		if w.DebtYuan.GreaterThan(decimal.Zero) {
			repay := decimal.Min(w.DebtYuan, rec.GrantYuan)
			w.DebtYuan = w.DebtYuan.Sub(repay).Round(6)
			w.AvailableYuan = w.AvailableYuan.Add(rec.GrantYuan.Sub(repay)).Round(6)
		} else {
			w.AvailableYuan = w.AvailableYuan.Add(rec.GrantYuan).Round(6)
		}
		w.UpdatedAt = now
		s.appendLedgerLocked(userID, "redeem:"+rec.ID+":"+userID, "REDEEM", rec.GrantYuan, w.AvailableYuan, "redeem", rec.ID, rec.BatchNo)
		rewardOut = "balance:" + rec.GrantYuan.StringFixed(2)
		return nil
	})
	if err != nil {
		return "", err
	}
	return rewardOut, nil
}

func (s *Service) HoldBalanceForTask(_ context.Context, userID, taskID string, amountYuan decimal.Decimal) (*CreditHold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.holds[taskID]; ok {
		cp := *existing
		return &cp, nil
	}
	var created *CreditHold
	err := s.withUserWalletTx(userID, func(tx *gorm.DB) error {
		now := s.nowFn()
		sub, _ := s.settleUserLocked(userID, now)
		w := s.getOrCreateWalletLocked(userID)
		hold, hErr := AllocateWalletHold(w, sub, taskID, amountYuan, now)
		if hErr != nil {
			return hErr
		}
		s.holds[taskID] = hold
		if sub != nil {
			s.persistSubscriptionWithTxLocked(tx, sub)
		}
		if pErr := s.persistHoldWithTxLocked(tx, hold); pErr != nil {
			delete(s.holds, taskID)
			return pErr
		}
		s.appendLedgerLocked(userID, "hold:"+taskID, "HOLD", hold.AmountYuan.Neg(), w.AvailableYuan, "task", taskID, "pre-freeze balance")
		created = hold
		return nil
	})
	if err != nil {
		return nil, err
	}
	cp := *created
	return &cp, nil
}

func (s *Service) CaptureTaskHold(_ context.Context, taskID string, actualYuan ...decimal.Decimal) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	hold, ok := s.holds[taskID]
	if !ok || hold.Status != "pending" {
		return nil
	}
	return s.withUserWalletTx(hold.UserID, func(tx *gorm.DB) error {
		now := s.nowFn()
		w := s.getOrCreateWalletLocked(hold.UserID)
		w.FrozenYuan = w.FrozenYuan.Sub(hold.AmountYuan).Round(6)
		if w.FrozenYuan.IsNegative() {
			w.FrozenYuan = decimal.Zero
		}

		charged := hold.AmountYuan
		deltaAvail := decimal.Zero
		if len(actualYuan) > 0 && !actualYuan[0].IsNegative() {
			charged = actualYuan[0].RoundCeil(6)
			if charged.LessThan(hold.AmountYuan) {
				refundDiff := hold.AmountYuan.Sub(charged).Round(6)
				w.AvailableYuan = w.AvailableYuan.Add(refundDiff).Round(6)
				deltaAvail = refundDiff
				if sub := s.activeSubs[hold.UserID]; sub != nil && hold.SourceSubscriptionID != nil && *hold.SourceSubscriptionID == sub.ID && hold.subCyclePortionYuan.GreaterThan(charged) {
					restoreSub := hold.subCyclePortionYuan.Sub(charged)
					sub.currentCycleConsumedYuan = sub.currentCycleConsumedYuan.Sub(restoreSub).Round(6)
					if sub.currentCycleConsumedYuan.IsNegative() {
						sub.currentCycleConsumedYuan = decimal.Zero
					}
					s.persistSubscriptionWithTxLocked(tx, sub)
				}
			} else if charged.GreaterThan(hold.AmountYuan) {
				extra := charged.Sub(hold.AmountYuan).Round(6)
				if w.AvailableYuan.GreaterThanOrEqual(extra) {
					w.AvailableYuan = w.AvailableYuan.Sub(extra).Round(6)
					deltaAvail = extra.Neg()
				} else {
					taken := w.AvailableYuan
					remDebt := extra.Sub(taken).Round(6)
					w.AvailableYuan = decimal.Zero
					w.DebtYuan = w.DebtYuan.Add(remDebt).Round(6)
					deltaAvail = taken.Neg()
				}
			}
		}

		w.UpdatedAt = now
		hold.AmountYuan = charged
		hold.Status = "captured"
		if pErr := s.persistHoldWithTxLocked(tx, hold); pErr != nil {
			return pErr
		}
		s.appendLedgerLocked(hold.UserID, "capture:"+taskID, "CAPTURE", deltaAvail, w.AvailableYuan, "task", taskID, "settled task charge ¥"+charged.StringFixed(6))
		return nil
	})
}

func (s *Service) ReleaseTaskHold(_ context.Context, taskID, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	hold, ok := s.holds[taskID]
	if !ok || hold.Status != "pending" {
		return nil
	}
	return s.withUserWalletTx(hold.UserID, func(tx *gorm.DB) error {
		now := s.nowFn()
		sub, _ := s.settleUserLocked(hold.UserID, now)
		w := s.getOrCreateWalletLocked(hold.UserID)

		refunded, writtenOff := ReleaseHold(w, hold, sub, now)
		if sub != nil {
			s.persistSubscriptionWithTxLocked(tx, sub)
		}
		if pErr := s.persistHoldWithTxLocked(tx, hold); pErr != nil {
			return pErr
		}
		if refunded.GreaterThan(decimal.Zero) {
			s.appendLedgerLocked(hold.UserID, "release:"+taskID, "RELEASE", refunded, w.AvailableYuan, "task", taskID, reason)
		}
		if writtenOff.GreaterThan(decimal.Zero) {
			s.appendLedgerLocked(hold.UserID, "expired_release:"+taskID, "EXPIRED_RELEASE", decimal.Zero, w.AvailableYuan, "task", taskID, "old subscription frozen grant written off")
		}
		return nil
	})
}

// SweepMaintenance proactively expires timed-out pending orders, advances all due 30-day rolling
// subscription grants, and releases orphaned pending holds older than holdTimeout.
func (s *Service) SweepMaintenance(_ context.Context, holdTimeout time.Duration) ([]string, int) {
	if holdTimeout <= 0 {
		holdTimeout = 30 * time.Minute
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	s.expireTimedOutPendingOrdersLocked(now)

	// 1. Proactively advance due 30-day rolling grants across all active subscribers
	activeUsers := make([]string, 0, len(s.activeSubs))
	for uid, sub := range s.activeSubs {
		if sub != nil && ((sub.NextGrantAt != nil && !now.Before(*sub.NextGrantAt)) || (sub.ExpiresAt != nil && !now.Before(*sub.ExpiresAt))) {
			activeUsers = append(activeUsers, uid)
		}
	}
	advanced := 0
	for _, uid := range activeUsers {
		_ = s.withUserWalletTx(uid, func(_ *gorm.DB) error {
			s.settleUserLocked(uid, now)
			advanced++
			return nil
		})
	}

	// 2. Release orphaned pending wallet holds exceeding holdTimeout
	staleTasks := make([]string, 0)
	for taskID, h := range s.holds {
		if h != nil && h.Status == "pending" && now.Sub(h.CreatedAt) >= holdTimeout {
			staleTasks = append(staleTasks, taskID)
		}
	}
	released := make([]string, 0, len(staleTasks))
	for _, taskID := range staleTasks {
		hold := s.holds[taskID]
		if hold == nil || hold.Status != "pending" {
			continue
		}
		err := s.withUserWalletTx(hold.UserID, func(tx *gorm.DB) error {
			sub, _ := s.settleUserLocked(hold.UserID, now)
			w := s.getOrCreateWalletLocked(hold.UserID)
			refunded, writtenOff := ReleaseHold(w, hold, sub, now)
			if sub != nil {
				s.persistSubscriptionWithTxLocked(tx, sub)
			}
			if pErr := s.persistHoldWithTxLocked(tx, hold); pErr != nil {
				return pErr
			}
			if refunded.GreaterThan(decimal.Zero) {
				s.appendLedgerLocked(hold.UserID, "release:"+taskID, "RELEASE", refunded, w.AvailableYuan, "task", taskID, "orphan hold timeout auto-release")
			}
			if writtenOff.GreaterThan(decimal.Zero) {
				s.appendLedgerLocked(hold.UserID, "expired_release:"+taskID, "EXPIRED_RELEASE", decimal.Zero, w.AvailableYuan, "task", taskID, "orphan hold expired grant written off")
			}
			return nil
		})
		if err == nil {
			released = append(released, taskID)
		}
	}
	return released, advanced
}

func (s *Service) GetUserSnapshot(_ context.Context, userID string) (*Subscription, CreditWallet, []LedgerEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	sub, _ := s.settleUserLocked(userID, now)
	w := *s.getOrCreateWalletLocked(userID)
	var subCopy *Subscription
	if sub != nil {
		cp := *sub
		subCopy = &cp
	}
	entries := make([]LedgerEntry, 0)
	for i := len(s.ledger) - 1; i >= 0 && len(entries) < 50; i-- {
		if s.ledger[i].UserID == userID {
			entries = append(entries, s.ledger[i])
		}
	}
	return subCopy, w, entries, nil
}

func (s *Service) GrantWelcomeBalanceOnce(_ context.Context, userID string, amountYuan decimal.Decimal) (bool, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" || amountYuan.LessThanOrEqual(decimal.Zero) {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.welcomeIssued[userID] {
		return false, nil
	}
	err := s.withUserWalletTx(userID, func(_ *gorm.DB) error {
		s.welcomeIssued[userID] = true
		now := s.nowFn()
		w := s.getOrCreateWalletLocked(userID)
		amt := amountYuan.Round(6)
		w.AvailableYuan = w.AvailableYuan.Add(amt).Round(6)
		w.UpdatedAt = now
		s.appendLedgerLocked(userID, "welcome:"+userID, "SIGNUP_WELCOME", amt, w.AvailableYuan, "signup", userID, "new user welcome balance")
		return nil
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) AdminAdjustBalance(_ context.Context, userID string, deltaYuan decimal.Decimal, remark string) (CreditWallet, error) {
	if strings.TrimSpace(remark) == "" || deltaYuan.IsZero() {
		return CreditWallet{}, errs.New(errs.CodeCreditsAdjustInvalid, http.StatusBadRequest, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var updated CreditWallet
	err := s.withUserWalletTx(userID, func(_ *gorm.DB) error {
		now := s.nowFn()
		w := s.getOrCreateWalletLocked(userID)
		delta := deltaYuan.Round(6)
		if delta.GreaterThan(decimal.Zero) {
			if w.DebtYuan.GreaterThan(decimal.Zero) {
				repay := decimal.Min(w.DebtYuan, delta)
				w.DebtYuan = w.DebtYuan.Sub(repay).Round(6)
				rem := delta.Sub(repay).Round(6)
				w.AvailableYuan = w.AvailableYuan.Add(rem).Round(6)
			} else {
				w.AvailableYuan = w.AvailableYuan.Add(delta).Round(6)
			}
			w.UpdatedAt = now
		} else {
			_, _ = ApplyClawback(w, delta.Abs(), now)
		}
		s.appendLedgerLocked(userID, "admin:"+uuid.NewString(), "ADMIN_ADJUST", delta, w.AvailableYuan, "admin", userID, remark)
		updated = *w
		return nil
	})
	if err != nil {
		return CreditWallet{}, err
	}
	return updated, nil
}

func (s *Service) ListAllSubscriptions(_ context.Context) ([]Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Subscription, 0, len(s.allSubs))
	for _, sub := range s.allSubs {
		out = append(out, *sub)
	}
	return out, nil
}

func (s *Service) ListAllOrders(_ context.Context) ([]Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Order, 0, len(s.orders))
	for _, ord := range s.orders {
		out = append(out, *ord)
	}
	return out, nil
}

func (s *Service) ListAllLedger(_ context.Context) ([]LedgerEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]LedgerEntry, len(s.ledger))
	copy(out, s.ledger)
	slices.Reverse(out)
	return out, nil
}

func (s *Service) ListAllRedeemCodesAdmin(_ context.Context) ([]RedeemCodeSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RedeemCodeSummary, 0, len(s.redeems))
	for _, r := range s.redeems {
		out = append(out, RedeemCodeSummary{
			ID:         r.ID,
			BatchNo:    r.BatchNo,
			RewardType: r.RewardType,
			PlanCode:   r.PlanCode,
			GrantYuan:  r.GrantYuan,
			MaxUses:    r.MaxUses,
			UsedCount:  len(r.UsedBy),
			IsActive:   r.IsActive,
			CreatedAt:  r.CreatedAt,
		})
	}
	slices.SortFunc(out, func(a, b RedeemCodeSummary) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (s *Service) CreateInvoiceRequest(_ context.Context, userPhone, orderNo, titleType, titleName, taxNo, email string) (*InvoiceRequest, error) {
	if strings.TrimSpace(titleName) == "" || strings.TrimSpace(email) == "" {
		return nil, errs.New(errs.CodeInvoiceFieldsRequired, http.StatusBadRequest, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[strings.TrimSpace(orderNo)]
	if !ok || ord.UserID != userPhone || ord.Status != "paid" || ord.PayableYuan.LessThanOrEqual(decimal.Zero) {
		return nil, errs.NotFound()
	}
	for _, inv := range s.invoices {
		if inv.OrderNo == ord.OrderNo {
			cp := *inv
			return &cp, nil
		}
	}
	if titleType != "company" {
		titleType = "personal"
	}
	inv := &InvoiceRequest{
		ID:         uuid.NewString(),
		UserPhone:  userPhone,
		OrderNo:    ord.OrderNo,
		TitleType:  titleType,
		TitleName:  strings.TrimSpace(titleName),
		TaxNo:      strings.TrimSpace(taxNo),
		AmountYuan: ord.PayableYuan,
		Email:      strings.TrimSpace(email),
		Status:     "pending",
		CreatedAt:  s.nowFn(),
	}
	s.invoices[inv.ID] = inv
	s.persistInvoiceLocked(inv)
	cp := *inv
	return &cp, nil
}

func (s *Service) ListUserInvoices(_ context.Context, userPhone string) ([]InvoiceRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]InvoiceRequest, 0)
	for _, inv := range s.invoices {
		if inv.UserPhone == userPhone {
			out = append(out, *inv)
		}
	}
	slices.SortFunc(out, func(a, b InvoiceRequest) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (s *Service) ListAllInvoicesAdmin(_ context.Context) ([]InvoiceRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]InvoiceRequest, 0, len(s.invoices))
	for _, inv := range s.invoices {
		out = append(out, *inv)
	}
	slices.SortFunc(out, func(a, b InvoiceRequest) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (s *Service) IssueInvoiceAdmin(_ context.Context, invoiceID, pdfFileID string) (*InvoiceRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, ok := s.invoices[strings.TrimSpace(invoiceID)]
	if !ok {
		return nil, errs.NotFound()
	}
	now := s.nowFn()
	inv.Status = "issued"
	inv.PDFFileID = strings.TrimSpace(pdfFileID)
	inv.IssuedAt = &now
	s.persistInvoiceLocked(inv)
	cp := *inv
	return &cp, nil
}

func (s *Service) SetInvoiceEmailDelivery(_ context.Context, invoiceID string, sent bool, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inv, ok := s.invoices[strings.TrimSpace(invoiceID)]; ok {
		inv.EmailSent = sent
		inv.EmailError = strings.TrimSpace(errMsg)
		s.persistInvoiceLocked(inv)
	}
}
