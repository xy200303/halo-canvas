package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
)

type redeemRecord struct {
	ID               string
	BatchNo          string
	CodeHash         string
	RewardType       string // "plan" | "credits"
	PlanCode         string
	GrantCredits     int64
	CreditsValidDays int
	MaxUses          int
	UsedBy           map[string]bool
	IsActive         bool
	CreatedAt        time.Time
}

type Service struct {
	mu          sync.Mutex
	signer      *crypto.EntitlementSigner
	nowFn       func() time.Time
	plans       map[string]*Plan
	packs       map[string]*CreditPack
	activeSubs  map[string]*Subscription
	allSubs     []*Subscription
	wallets     map[string]*CreditWallet
	batches     map[string][]*CreditGrant
	holds       map[string]*CreditHold // keyed by taskID
	orders      map[string]*Order      // keyed by orderNo
	devices     map[string][]*DeviceRecord
	trialClaims map[string]string // deviceFingerprint -> userID
	redeems     map[string]*redeemRecord
	invoices    map[string]*InvoiceRequest
	ledger      []LedgerEntry
	nextLedger  int64
}

func NewService(signer *crypto.EntitlementSigner) *Service {
	s := &Service{
		signer:      signer,
		nowFn:       time.Now,
		plans:       make(map[string]*Plan),
		packs:       make(map[string]*CreditPack),
		activeSubs:  make(map[string]*Subscription),
		wallets:     make(map[string]*CreditWallet),
		batches:     make(map[string][]*CreditGrant),
		holds:       make(map[string]*CreditHold),
		orders:      make(map[string]*Order),
		devices:     make(map[string][]*DeviceRecord),
		trialClaims: make(map[string]string),
		redeems:     make(map[string]*redeemRecord),
		invoices:    make(map[string]*InvoiceRequest),
		nextLedger:  1,
	}
	s.seedDefaults()
	return s
}

func (s *Service) SetClockForTest(fn func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nowFn = fn
}

func (s *Service) seedDefaults() {
	promo888 := 88800
	defaultPlans := []Plan{
		{
			ID: uuid.NewString(), Code: "free", TierLevel: 0,
			Name: "免费版", NameI18n: map[string]string{"zh-CN": "免费版", "en-US": "Free"},
			Description: "基础本地画布体验", DescriptionI18n: map[string]string{"zh-CN": "基础本地画布体验", "en-US": "Basic local canvas experience"},
			DurationUnit: DurationLifetime, DurationValue: 0, IsPurchasable: false, PriceFen: 0,
			InitialGrantCredits: 0, InitialGrantValidDays: 30, CycleGrantCredits: 0, GrantCyclesLimit: 0,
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
			DurationUnit: DurationHour, DurationValue: 26, IsPurchasable: false, PriceFen: 0,
			InitialGrantCredits: 200, InitialGrantValidDays: 2, CycleGrantCredits: 0, GrantCyclesLimit: 0,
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
			Description: "30 天会员权益 + 1,000 积分", DescriptionI18n: map[string]string{"zh-CN": "30 天会员权益 + 1,000 积分", "en-US": "30-day Pro + 1,000 credits"},
			DurationUnit: DurationDay, DurationValue: 30, IsPurchasable: true, PriceFen: 4900,
			InitialGrantCredits: 0, InitialGrantValidDays: 30, CycleGrantCredits: 1000, GrantCyclesLimit: 1,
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
			Description: "90 天会员权益 + 每 30 天发 1,500 积分（共 3 期）", DescriptionI18n: map[string]string{"zh-CN": "90 天会员权益 + 每 30 天发 1,500 积分（共 3 期）", "en-US": "90-day Pro + 1,500 credits/30d (3 cycles)"},
			DurationUnit: DurationDay, DurationValue: 90, IsPurchasable: true, PriceFen: 12900,
			InitialGrantCredits: 0, InitialGrantValidDays: 30, CycleGrantCredits: 1500, GrantCyclesLimit: 3,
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
			Description: "365 天旗舰权益 + 每 30 天发 2,500 积分（共 12 期）", DescriptionI18n: map[string]string{"zh-CN": "365 天旗舰权益 + 每 30 天发 2,500 积分（共 12 期）", "en-US": "365-day Studio + 2,500 credits/30d (12 cycles)"},
			DurationUnit: DurationDay, DurationValue: 365, IsPurchasable: true, PriceFen: 49900,
			InitialGrantCredits: 0, InitialGrantValidDays: 30, CycleGrantCredits: 2500, GrantCyclesLimit: 12,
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
			Description: "软件会员权益终身有效；开卡一次性赠送 5,000 积分（不永续送分）", DescriptionI18n: map[string]string{"zh-CN": "软件会员权益终身有效；开卡一次性赠送 5,000 积分（不永续送分）", "en-US": "Lifetime software entitlements + one-time 5,000 welcome credits (finite grant)"},
			DurationUnit: DurationLifetime, DurationValue: 0, IsPurchasable: true, PriceFen: 128800,
			PromoPriceFen: &promo888, PromoLimit: 10,
			InitialGrantCredits: 5000, InitialGrantValidDays: 180, CycleGrantCredits: 0, GrantCyclesLimit: 0,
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
		{ID: uuid.NewString(), Code: "pack_1000", Name: "1,000 算力积分包", NameI18n: map[string]string{"zh-CN": "1,000 算力积分包", "en-US": "1,000 Credits Pack"}, Credits: 1000, BonusCredits: 0, PriceFen: 2900, MinTierLevel: 0, SortOrder: 1, IsActive: true},
		{ID: uuid.NewString(), Code: "pack_5000", Name: "5,000 算力积分包", NameI18n: map[string]string{"zh-CN": "5,000 算力积分包", "en-US": "5,000 Credits Pack"}, Credits: 5000, BonusCredits: 500, PriceFen: 12900, MinTierLevel: 0, SortOrder: 2, IsActive: true},
		{ID: uuid.NewString(), Code: "pack_20000_vip", Name: "20,000 会员专享巨量包", NameI18n: map[string]string{"zh-CN": "20,000 会员专享巨量包", "en-US": "20,000 VIP Credits Pack"}, Credits: 20000, BonusCredits: 3000, PriceFen: 45900, MinTierLevel: 20, SortOrder: 3, IsActive: true},
	}
	for _, pk := range defaultPacks {
		cp := pk
		s.packs[cp.Code] = &cp
	}
}

func (s *Service) getOrCreateWalletLocked(userID string) *CreditWallet {
	w, ok := s.wallets[userID]
	if !ok {
		w = &CreditWallet{UserID: userID, UpdatedAt: s.nowFn()}
		s.wallets[userID] = w
	}
	return w
}

func (s *Service) appendLedgerLocked(userID, idemKey, txType, bucket string, delta, balAfter int64, refType, refID, remark string) {
	entry := LedgerEntry{
		ID:             s.nextLedger,
		UserID:         userID,
		IdempotencyKey: idemKey,
		TxType:         txType,
		Bucket:         bucket,
		Delta:          delta,
		BalanceAfter:   balAfter,
		RefType:        refType,
		RefID:          refID,
		Remark:         remark,
		CreatedAt:      s.nowFn(),
	}
	s.nextLedger++
	s.ledger = append(s.ledger, entry)
}

func (s *Service) settleUserLocked(userID string, now time.Time) (*Subscription, Plan) {
	w := s.getOrCreateWalletLocked(userID)
	sub := s.activeSubs[userID]
	if sub != nil {
		if p, ok := s.plans[sub.PlanCode]; ok {
			newBatch, expTotal := AdvanceRollingGrants(sub, *p, w, s.batches[userID], now)
			if expTotal > 0 {
				s.appendLedgerLocked(userID, "expire:"+sub.ID+":"+strconv.FormatInt(now.UnixNano(), 10), "EXPIRE", BucketGrant, -expTotal, w.GrantAvailable, "subscription", sub.ID, "prior cycle grant expired")
			}
			if newBatch != nil {
				s.batches[userID] = append(s.batches[userID], newBatch)
				s.appendLedgerLocked(userID, "cycle:"+newBatch.ID, "GRANT", BucketGrant, newBatch.InitialAmount, w.GrantAvailable, "subscription", sub.ID, "30-day rolling credit grant")
			}
			if sub.Status != "active" {
				delete(s.activeSubs, userID)
				sub = nil
			} else {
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
	if err := ValidatePlanFiniteGrant(plan); err != nil {
		return Plan{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.plans[plan.Code]; ok {
		plan.ID = existing.ID
		plan.PromoSold = existing.PromoSold
		plan.PromoReserved = existing.PromoReserved
	} else if plan.ID == "" {
		plan.ID = uuid.NewString()
	}
	cp := plan
	s.plans[cp.Code] = &cp
	return cp, nil
}

func (s *Service) UpsertCreditPack(_ context.Context, pack CreditPack) (CreditPack, error) {
	if pack.Credits <= 0 || pack.PriceFen <= 0 || pack.MinTierLevel < 0 {
		return CreditPack{}, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.packs[pack.Code]; ok {
		pack.ID = existing.ID
	} else if pack.ID == "" {
		pack.ID = uuid.NewString()
	}
	cp := pack
	s.packs[cp.Code] = &cp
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

	// Device binding enforcement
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
	} else {
		matched.LastSeenAt = now
		if deviceName != "" {
			matched.DeviceName = deviceName
		}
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
	batchesOut := make([]CreditGrant, 0)
	for _, b := range s.batches[userID] {
		if b.Status == "active" && b.RemainingAmount > 0 {
			batchesOut = append(batchesOut, *b)
		}
	}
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
		Token:         tok,
		PublicKeyHex:  s.signer.PublicKeyHex(),
		Claims:        claims,
		Subscription:  subCopy,
		Wallet:        w,
		ActiveBatches: batchesOut,
		Devices:       devsOut,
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
	if sub != nil {
		sub.RebindUsedCount++
	}
	s.devices[userID] = append(s.devices[userID], &DeviceRecord{
		ID:                uuid.NewString(),
		UserID:            userID,
		DeviceFingerprint: newDeviceFP,
		DeviceName:        newDeviceName,
		Platform:          platform,
		IsActive:          true,
		BoundAt:           now,
		LastSeenAt:        now,
	})
	return s.buildEntitlementBundleLocked(userID, newDeviceFP, sub, effPlan, now)
}

func (s *Service) ClaimDeviceTrial(_ context.Context, userID, deviceFP, _ string) (*Subscription, error) {
	if strings.TrimSpace(deviceFP) == "" {
		return nil, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, claimed := s.trialClaims[deviceFP]; claimed {
		return nil, errs.Conflict(errs.CodeTrialAlreadyClaimed)
	}
	now := s.nowFn()
	currSub, _ := s.settleUserLocked(userID, now)
	if currSub != nil {
		return nil, errs.Conflict(errs.CodeSubscriptionHigherTier, map[string]string{"current_plan": currSub.PlanCode})
	}
	trialPlan := *s.plans["trial_26h"]
	s.trialClaims[deviceFP] = userID
	sub := s.activateSubscriptionLocked(userID, trialPlan, "", 0, "trial", now)
	cp := *sub
	return &cp, nil
}

func (s *Service) currentCycleBoundsLocked(sub *Subscription, now time.Time) (start time.Time, end time.Time, unfrozenGrant int64) {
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
	for _, b := range s.batches[sub.UserID] {
		if b.Status == "active" && b.Bucket == BucketGrant && b.SubscriptionID != nil && *b.SubscriptionID == sub.ID {
			if b.ExpiresAt == nil || now.Before(*b.ExpiresAt) {
				unfrozenGrant += b.RemainingAmount
			}
		}
	}
	return start, end, unfrozenGrant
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
		priceFen, _ := EffectivePlanPrice(*target)
		var expStr *string
		if exp := CalculatePlanExpiry(*target, now); exp != nil {
			formatted := exp.UTC().Format(time.RFC3339)
			expStr = &formatted
		}
		imm := target.InitialGrantCredits
		if target.GrantCyclesLimit > 0 {
			imm += target.CycleGrantCredits
		}
		return &UpgradeQuote{
			FromPlanCode:          "free",
			ToPlanCode:            target.Code,
			OriginalFen:           priceFen,
			ProratedCreditFen:     0,
			PayableFen:            priceFen,
			UnissuedFullCycles:    0,
			CurrentCycleRatio:     "0.0000",
			NewExpiresAt:          expStr,
			ImmediateGrantCredits: imm,
			MaxGrantCycles:        target.GrantCyclesLimit,
		}, nil
	}
	cStart, cEnd, unfrozenGrant := s.currentCycleBoundsLocked(sub, now)
	return CalculateUpgradeQuote(*sub, *target, cStart, cEnd, now, unfrozenGrant)
}

func (s *Service) expireTimedOutPendingOrdersLocked(now time.Time) {
	for _, ord := range s.orders {
		if ord.Status == "pending" && !now.Before(ord.ExpiresAt) {
			ord.Status = "expired"
			if ord.IsPromo {
				if p, ok := s.plans[ord.TargetID]; ok && p.PromoReserved > 0 {
					p.PromoReserved--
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
			ID:          uuid.NewString(),
			OrderNo:     "HC" + strconv.FormatInt(now.UnixNano(), 10),
			UserID:      userID,
			OrderType:   "credit_pack",
			TargetID:    pk.Code,
			OriginalFen: pk.PriceFen,
			DiscountFen: 0,
			PayableFen:  pk.PriceFen,
			TosVersion:  tosVersion,
			Status:      "pending",
			ExpiresAt:   now.Add(15 * time.Minute),
			CreatedAt:   now,
		}
		s.orders[ord.OrderNo] = ord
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
		origFen, isPromo := EffectivePlanPrice(*plan)
		discountFen := 0
		resolvedType := "subscription"
		if sub != nil {
			resolvedType = "subscription_upgrade"
			cStart, cEnd, unfrozenGrant := s.currentCycleBoundsLocked(sub, now)
			quote, err := CalculateUpgradeQuote(*sub, *plan, cStart, cEnd, now, unfrozenGrant)
			if err != nil {
				return nil, err
			}
			discountFen = quote.ProratedCreditFen
		}
		if isPromo {
			plan.PromoReserved++
		}
		ord := &Order{
			ID:          uuid.NewString(),
			OrderNo:     "HC" + strconv.FormatInt(now.UnixNano(), 10),
			UserID:      userID,
			OrderType:   resolvedType,
			TargetID:    plan.Code,
			OriginalFen: origFen,
			DiscountFen: discountFen,
			PayableFen:  origFen - discountFen,
			IsPromo:     isPromo,
			TosVersion:  tosVersion,
			Status:      "pending",
			ExpiresAt:   now.Add(15 * time.Minute),
			CreatedAt:   now,
		}
		s.orders[ord.OrderNo] = ord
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
	if ord.IsPromo {
		if p, ok := s.plans[ord.TargetID]; ok && p.PromoReserved > 0 {
			p.PromoReserved--
		}
	}
	return nil
}

func (s *Service) ConfirmOrderPaid(_ context.Context, orderNo, _, _ string) (*Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ord, ok := s.orders[orderNo]
	if !ok {
		return nil, errs.NotFound()
	}
	if ord.Status == "paid" {
		cp := *ord
		return &cp, nil // idempotent webhook handling
	}
	if ord.Status != "pending" {
		return nil, errs.BadRequest()
	}

	now := s.nowFn()
	ord.Status = "paid"
	ord.PaidAt = &now
	w := s.getOrCreateWalletLocked(ord.UserID)

	if ord.OrderType == "credit_pack" {
		pk := s.packs[ord.TargetID]
		total := pk.Credits + pk.BonusCredits
		batch := &CreditGrant{
			ID:              uuid.NewString(),
			UserID:          ord.UserID,
			Bucket:          BucketTopup,
			SourceType:      "credit_pack",
			SourceID:        ord.OrderNo,
			InitialAmount:   total,
			RemainingAmount: total,
			ExpiresAt:       nil, // permanent credit pack
			Status:          "active",
			CreatedAt:       now,
		}
		s.batches[ord.UserID] = append(s.batches[ord.UserID], batch)
		w.TopupAvailable += total
		s.appendLedgerLocked(ord.UserID, "order:"+ord.OrderNo, "TOPUP", BucketTopup, total, w.TopupAvailable, "order", ord.OrderNo, pk.Name)
	} else {
		plan := s.plans[ord.TargetID]
		if ord.IsPromo {
			if plan.PromoReserved > 0 {
				plan.PromoReserved--
			}
			plan.PromoSold++
		}
		s.activateSubscriptionLocked(ord.UserID, *plan, ord.ID, ord.PayableFen, "order", now)
	}

	cp := *ord
	return &cp, nil
}

func (s *Service) activateSubscriptionLocked(userID string, plan Plan, orderID string, paidFen int, source string, now time.Time) *Subscription {
	w := s.getOrCreateWalletLocked(userID)
	newSubID := uuid.NewString()

	// Archive previous active subscription & reset its remaining unspent grant batches.
	if prev := s.activeSubs[userID]; prev != nil && prev.Status == "active" {
		prev.Status = "upgraded"
		prev.UpgradedToID = newSubID
		prev.NextGrantAt = nil
		var cleared int64
		for _, b := range s.batches[userID] {
			if b.Status == "active" && b.Bucket == BucketGrant && b.SubscriptionID != nil && *b.SubscriptionID == prev.ID && b.RemainingAmount > 0 {
				cleared += b.RemainingAmount
				w.GrantAvailable -= b.RemainingAmount
				b.RemainingAmount = 0
				b.Status = "upgrade_reset"
			}
		}
		if w.GrantAvailable < 0 {
			w.GrantAvailable = 0
		}
		if cleared > 0 {
			s.appendLedgerLocked(userID, "upgrade_reset:"+prev.ID, "UPGRADE_RESET", BucketGrant, -cleared, w.GrantAvailable, "subscription", prev.ID, "prior tier remaining grant cleared on upgrade")
		}
	}

	exp := CalculatePlanExpiry(plan, now)
	var rebindReset *time.Time
	if exp == nil {
		rr := now.Add(365 * 24 * time.Hour)
		rebindReset = &rr
	}

	sub := &Subscription{
		ID:             newSubID,
		UserID:         userID,
		PlanID:         plan.ID,
		PlanCode:       plan.Code,
		TierLevel:      plan.TierLevel,
		OrderID:        orderID,
		PaidAmountFen:  paidFen,
		Source:         source,
		Status:         "active",
		StartedAt:      now,
		ExpiresAt:      exp,
		MaxGrantCycles: plan.GrantCyclesLimit,
		GrantedCycles:  0,
		RebindResetAt:  rebindReset,
	}

	// 1. One-time initial welcome credits (used by trial_26h and lifetime plans, strictly finite validity)
	if plan.InitialGrantCredits > 0 {
		initExp := now.Add(time.Duration(plan.InitialGrantValidDays) * 24 * time.Hour)
		if exp != nil && initExp.After(*exp) {
			initExp = *exp
		}
		batch := &CreditGrant{
			ID:              uuid.NewString(),
			UserID:          userID,
			Bucket:          BucketGrant,
			SourceType:      "subscription_initial",
			SourceID:        sub.ID,
			SubscriptionID:  &sub.ID,
			InitialAmount:   plan.InitialGrantCredits,
			RemainingAmount: plan.InitialGrantCredits,
			ExpiresAt:       &initExp,
			Status:          "active",
			CreatedAt:       now,
		}
		s.batches[userID] = append(s.batches[userID], batch)
		w.GrantAvailable += plan.InitialGrantCredits
		sub.TotalGrantedCredits += plan.InitialGrantCredits
		s.appendLedgerLocked(userID, "init_grant:"+sub.ID, "GRANT", BucketGrant, plan.InitialGrantCredits, w.GrantAvailable, "subscription", sub.ID, "initial welcome credits")
	}

	// 2. Cycle #1 grant (if plan has finite cycle grants > 0)
	if plan.GrantCyclesLimit > 0 && plan.CycleGrantCredits > 0 {
		sub.GrantedCycles = 1
		sub.TotalGrantedCredits += plan.CycleGrantCredits
		cycleExp := now.Add(cycleWindow)
		if exp != nil && cycleExp.After(*exp) {
			cycleExp = *exp
		}
		batch := &CreditGrant{
			ID:              uuid.NewString(),
			UserID:          userID,
			Bucket:          BucketGrant,
			SourceType:      "subscription_cycle",
			SourceID:        sub.ID,
			SubscriptionID:  &sub.ID,
			InitialAmount:   plan.CycleGrantCredits,
			RemainingAmount: plan.CycleGrantCredits,
			ExpiresAt:       &cycleExp,
			Status:          "active",
			CreatedAt:       now,
		}
		s.batches[userID] = append(s.batches[userID], batch)
		w.GrantAvailable += plan.CycleGrantCredits
		s.appendLedgerLocked(userID, "cycle_1:"+sub.ID, "GRANT", BucketGrant, plan.CycleGrantCredits, w.GrantAvailable, "subscription", sub.ID, "cycle 1 credit grant")

		if sub.GrantedCycles < sub.MaxGrantCycles {
			next := now.Add(cycleWindow)
			sub.NextGrantAt = &next
		}
	}

	s.activeSubs[userID] = sub
	s.allSubs = append(s.allSubs, sub)
	return sub
}

func (s *Service) RefundOrderClawback(_ context.Context, orderNo, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ord, ok := s.orders[orderNo]
	if !ok || ord.Status != "paid" {
		return errs.NotFound()
	}
	ord.Status = "refunded"
	w := s.getOrCreateWalletLocked(ord.UserID)

	if ord.OrderType == "credit_pack" {
		pk := s.packs[ord.TargetID]
		revoke := pk.Credits + pk.BonusCredits
		deducted, debt := ApplyClawback(w, s.batches[ord.UserID], revoke)
		s.appendLedgerLocked(ord.UserID, "clawback:"+ord.OrderNo, "CLAWBACK", BucketTopup, -(deducted + debt), w.TopupAvailable, "order", ord.OrderNo, reason)
	} else {
		if sub := s.activeSubs[ord.UserID]; sub != nil && sub.OrderID == ord.ID {
			sub.Status = "cancelled"
			sub.NextGrantAt = nil
			delete(s.activeSubs, ord.UserID)
			_, _ = ApplyClawback(w, s.batches[ord.UserID], sub.TotalGrantedCredits)
		}
	}
	return nil
}

func hashRedeemCode(raw string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(raw))))
	return hex.EncodeToString(sum[:])
}

func (s *Service) CreateRedeemBatch(_ context.Context, batchNo, rewardType, planCode string, grantCredits int64, validDays, count int) ([]string, error) {
	if count <= 0 || count > 500 {
		return nil, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	codes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		raw := fmt.Sprintf("HALO-%s-%s", strings.ToUpper(batchNo), strings.ToUpper(uuid.NewString()[:8]))
		h := hashRedeemCode(raw)
		s.redeems[h] = &redeemRecord{
			ID:               uuid.NewString(),
			BatchNo:          batchNo,
			CodeHash:         h,
			RewardType:       rewardType,
			PlanCode:         planCode,
			GrantCredits:     grantCredits,
			CreditsValidDays: validDays,
			MaxUses:          1,
			UsedBy:           make(map[string]bool),
			IsActive:         true,
			CreatedAt:        s.nowFn(),
		}
		codes = append(codes, raw)
	}
	return codes, nil
}

func (s *Service) RedeemCode(_ context.Context, userID, rawCode, _ string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.redeems[hashRedeemCode(rawCode)]
	if !ok || !rec.IsActive || len(rec.UsedBy) >= rec.MaxUses || rec.UsedBy[userID] {
		return "", errs.BadRequest(map[string]string{"code": errs.CodeRedeemCodeInvalid})
	}

	now := s.nowFn()
	sub, _ := s.settleUserLocked(userID, now)
	if rec.RewardType == "plan" {
		plan, exists := s.plans[rec.PlanCode]
		if !exists {
			return "", errs.NotFound()
		}
		if sub != nil && sub.TierLevel >= plan.TierLevel {
			return "", errs.Conflict(errs.CodeSubscriptionHigherTier, map[string]string{"current_plan": sub.PlanCode})
		}
		rec.UsedBy[userID] = true
		s.activateSubscriptionLocked(userID, *plan, "", 0, "redeem", now)
		return "plan:" + plan.Code, nil
	}

	rec.UsedBy[userID] = true
	w := s.getOrCreateWalletLocked(userID)
	var exp *time.Time
	if rec.CreditsValidDays > 0 {
		t := now.Add(time.Duration(rec.CreditsValidDays) * 24 * time.Hour)
		exp = &t
	}
	batch := &CreditGrant{
		ID:              uuid.NewString(),
		UserID:          userID,
		Bucket:          BucketGrant,
		SourceType:      "redeem_code",
		SourceID:        rec.ID,
		InitialAmount:   rec.GrantCredits,
		RemainingAmount: rec.GrantCredits,
		ExpiresAt:       exp,
		Status:          "active",
		CreatedAt:       now,
	}
	s.batches[userID] = append(s.batches[userID], batch)
	w.GrantAvailable += rec.GrantCredits
	s.appendLedgerLocked(userID, "redeem:"+rec.ID+":"+userID, "REDEEM", BucketGrant, rec.GrantCredits, w.GrantAvailable, "redeem", rec.ID, rec.BatchNo)
	return "credits:" + strconv.FormatInt(rec.GrantCredits, 10), nil
}

func (s *Service) HoldCreditsForTask(_ context.Context, userID, taskID string, credits int64) (*CreditHold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.holds[taskID]; ok {
		cp := *existing
		return &cp, nil
	}
	now := s.nowFn()
	sub, _ := s.settleUserLocked(userID, now)
	w := s.getOrCreateWalletLocked(userID)
	var activeSubID *string
	if sub != nil {
		activeSubID = &sub.ID
	}
	hold, err := AllocateFIFOHold(w, s.batches[userID], taskID, activeSubID, credits, now)
	if err != nil {
		return nil, err
	}
	s.holds[taskID] = hold
	s.appendLedgerLocked(userID, "hold:"+taskID, "HOLD", "mixed", -credits, w.GrantAvailable+w.TopupAvailable, "task", taskID, "pre-freeze credits")
	cp := *hold
	return &cp, nil
}

func (s *Service) CaptureTaskHold(_ context.Context, taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	hold, ok := s.holds[taskID]
	if !ok || hold.Status != "pending" {
		return nil
	}
	w := s.getOrCreateWalletLocked(hold.UserID)
	w.GrantFrozen -= hold.GrantAmount
	if w.GrantFrozen < 0 {
		w.GrantFrozen = 0
	}
	w.TopupFrozen -= hold.TopupAmount
	if w.TopupFrozen < 0 {
		w.TopupFrozen = 0
	}
	hold.Status = "captured"
	s.appendLedgerLocked(hold.UserID, "capture:"+taskID, "CAPTURE", "mixed", 0, w.GrantAvailable+w.TopupAvailable, "task", taskID, "captured frozen credits")
	return nil
}

func (s *Service) ReleaseTaskHold(_ context.Context, taskID, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	hold, ok := s.holds[taskID]
	if !ok || hold.Status != "pending" {
		return nil
	}
	now := s.nowFn()
	sub, _ := s.settleUserLocked(hold.UserID, now)
	w := s.getOrCreateWalletLocked(hold.UserID)

	batchMap := make(map[string]*CreditGrant, len(s.batches[hold.UserID]))
	for _, b := range s.batches[hold.UserID] {
		batchMap[b.ID] = b
	}
	var currSubID *string
	if sub != nil {
		currSubID = &sub.ID
	}
	refGrant, refTopup, expRel := ReleaseHold(w, batchMap, hold, currSubID, now)
	if refGrant+refTopup > 0 {
		s.appendLedgerLocked(hold.UserID, "release:"+taskID, "RELEASE", "mixed", refGrant+refTopup, w.GrantAvailable+w.TopupAvailable, "task", taskID, reason)
	}
	if expRel > 0 {
		s.appendLedgerLocked(hold.UserID, "expired_release:"+taskID, "EXPIRED_RELEASE", BucketGrant, 0, w.GrantAvailable, "task", taskID, "old subscription frozen grant written off")
	}
	return nil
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

func (s *Service) AdminAdjustCredits(_ context.Context, userID, bucket string, delta int64, remark string) (CreditWallet, error) {
	if strings.TrimSpace(remark) == "" || delta == 0 {
		return CreditWallet{}, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	w := s.getOrCreateWalletLocked(userID)
	if delta > 0 {
		var exp *time.Time
		if bucket == BucketGrant {
			t := now.Add(cycleWindow)
			exp = &t
			w.GrantAvailable += delta
		} else {
			bucket = BucketTopup
			w.TopupAvailable += delta
		}
		s.batches[userID] = append(s.batches[userID], &CreditGrant{
			ID:              uuid.NewString(),
			UserID:          userID,
			Bucket:          bucket,
			SourceType:      "admin_adjust",
			SourceID:        "admin",
			InitialAmount:   delta,
			RemainingAmount: delta,
			ExpiresAt:       exp,
			Status:          "active",
			CreatedAt:       now,
		})
	} else {
		_, _ = ApplyClawback(w, s.batches[userID], -delta)
	}
	s.appendLedgerLocked(userID, "admin:"+uuid.NewString(), "ADMIN_ADJUST", bucket, delta, w.GrantAvailable+w.TopupAvailable, "admin", userID, remark)
	return *w, nil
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
	return out, nil
}

func (s *Service) ListAllRedeemCodesAdmin(_ context.Context) ([]RedeemCodeSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RedeemCodeSummary, 0, len(s.redeems))
	for _, r := range s.redeems {
		out = append(out, RedeemCodeSummary{
			ID:               r.ID,
			BatchNo:          r.BatchNo,
			RewardType:       r.RewardType,
			PlanCode:         r.PlanCode,
			GrantCredits:     r.GrantCredits,
			CreditsValidDays: r.CreditsValidDays,
			MaxUses:          r.MaxUses,
			UsedCount:        len(r.UsedBy),
			IsActive:         r.IsActive,
			CreatedAt:        r.CreatedAt,
		})
	}
	slices.SortFunc(out, func(a, b RedeemCodeSummary) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (s *Service) CreateInvoiceRequest(_ context.Context, userPhone, orderNo, titleType, titleName, taxNo, email string) (*InvoiceRequest, error) {
	if strings.TrimSpace(titleName) == "" || strings.TrimSpace(email) == "" {
		return nil, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ord, ok := s.orders[strings.TrimSpace(orderNo)]
	if !ok || ord.UserID != userPhone || ord.Status != "paid" || ord.PayableFen <= 0 {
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
		ID:        uuid.NewString(),
		UserPhone: userPhone,
		OrderNo:   ord.OrderNo,
		TitleType: titleType,
		TitleName: strings.TrimSpace(titleName),
		TaxNo:     strings.TrimSpace(taxNo),
		AmountFen: ord.PayableFen,
		Email:     strings.TrimSpace(email),
		Status:    "pending",
		CreatedAt: s.nowFn(),
	}
	s.invoices[inv.ID] = inv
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
	cp := *inv
	return &cp, nil
}
