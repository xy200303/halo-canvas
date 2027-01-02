package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/infrastructure/mailer"
	"halo-canvas/internal/infrastructure/payment"
	billingcontract "halo-canvas/internal/module/billing/contract"
	filecontract "halo-canvas/internal/module/file/contract"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

var builtinPlanCodes = map[string]bool{
	"free":      true,
	"trial_26h": true,
	"monthly":   true,
	"quarterly": true,
	"yearly":    true,
	"lifetime":  true,
}

// ---------------- 1. Plans & Credit Packs ----------------

func (s *Service) ListPlans(ctx context.Context, activeOnly bool) ([]Plan, error) {
	plans, err := s.store.ListPlans(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Plan, 0, len(plans))
	for _, p := range plans {
		if activeOnly && !p.IsActive {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].TierLevel < out[j].TierLevel
	})
	return out, nil
}

func (s *Service) GetPlan(ctx context.Context, code string) (*Plan, error) {
	p, ok := s.store.GetPlan(ctx, strings.TrimSpace(code))
	if !ok {
		return nil, errs.NotFound()
	}
	return p, nil
}

func (s *Service) UpsertPlan(ctx context.Context, operatorID string, p Plan) (*Plan, error) {
	p.Code = strings.ToLower(strings.TrimSpace(p.Code))
	p.Name = strings.TrimSpace(p.Name)
	if p.Code == "" || p.Name == "" {
		return nil, errs.BadRequest()
	}
	if err := ValidatePlanFiniteGrant(p); err != nil {
		return nil, err
	}
	if existing, ok := s.store.GetPlan(ctx, p.Code); ok {
		p.ID = existing.ID
		p.PromoReserved = existing.PromoReserved
		p.PromoSold = existing.PromoSold
	} else if p.ID == "" {
		p.ID = uuidv7.New()
	}
	if strings.TrimSpace(p.Entitlements.ModelDiscountRate) == "" {
		p.Entitlements.ModelDiscountRate = "1.00"
	}
	if p.Entitlements.MaxDevices <= 0 {
		p.Entitlements.MaxDevices = 1
	}
	if p.Entitlements.MaxConcurrency <= 0 {
		p.Entitlements.MaxConcurrency = 1
	}
	if err := s.store.SavePlan(ctx, p); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, operatorID, "plan.upsert", "plan", p.Code, map[string]any{
		"price_yuan":         p.PriceYuan.StringFixed(2),
		"grant_cycles_limit": p.GrantCyclesLimit,
	})
	return &p, nil
}

func (s *Service) DeletePlan(ctx context.Context, operatorID, code string) error {
	cleanCode := strings.ToLower(strings.TrimSpace(code))
	if builtinPlanCodes[cleanCode] {
		return errs.Forbidden(errs.CodeBuiltinPlanProtected)
	}
	if err := s.store.DeletePlan(ctx, cleanCode); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "plan.delete", "plan", cleanCode, nil)
	return nil
}

func (s *Service) ListCreditPacks(ctx context.Context, activeOnly bool) ([]CreditPack, error) {
	packs, err := s.store.ListPacks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CreditPack, 0, len(packs))
	for _, pk := range packs {
		if activeOnly && !pk.IsActive {
			continue
		}
		out = append(out, pk)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].PriceYuan.LessThan(out[j].PriceYuan)
	})
	return out, nil
}

func (s *Service) UpsertCreditPack(ctx context.Context, operatorID string, pk CreditPack) (*CreditPack, error) {
	pk.Code = strings.ToLower(strings.TrimSpace(pk.Code))
	pk.Name = strings.TrimSpace(pk.Name)
	if pk.Code == "" || pk.Name == "" || !pk.AmountYuan.IsPositive() || !pk.PriceYuan.IsPositive() || pk.BonusYuan.IsNegative() || pk.MinTierLevel < 0 {
		return nil, errs.BadRequest()
	}
	if existing, ok := s.store.GetPack(ctx, pk.Code); ok {
		pk.ID = existing.ID
	} else if pk.ID == "" {
		pk.ID = uuidv7.New()
	}
	if err := s.store.SavePack(ctx, pk); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, operatorID, "credit_pack.upsert", "credit_pack", pk.Code, map[string]any{
		"price_yuan":  pk.PriceYuan.StringFixed(2),
		"amount_yuan": pk.AmountYuan.StringFixed(2),
	})
	return &pk, nil
}

func (s *Service) DeleteCreditPack(ctx context.Context, operatorID, code string) error {
	cleanCode := strings.ToLower(strings.TrimSpace(code))
	if cleanCode == "" {
		return errs.BadRequest()
	}
	if err := s.store.DeletePack(ctx, cleanCode); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "credit_pack.delete", "credit_pack", cleanCode, nil)
	return nil
}

// ---------------- 2. Subscriptions, Ed25519 Entitlements, Trial & Devices ----------------

func (s *Service) GetActiveEntitlement(ctx context.Context, userID string) (*billingcontract.ActiveEntitlement, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, errs.BadRequest()
	}
	now := s.now()
	sub, err := s.store.GetActiveSubscription(ctx, uid, now)
	if err != nil {
		return nil, err
	}
	planCode := "free"
	tier := 0
	var exp *time.Time
	if sub != nil {
		planCode = sub.PlanCode
		tier = sub.TierLevel
		exp = sub.ExpiresAt
	}
	ent := defaultFreeEntitlements()
	if p, ok := s.store.GetPlan(ctx, planCode); ok {
		ent = p.Entitlements
	}
	return &billingcontract.ActiveEntitlement{
		UserID:                uid,
		PlanCode:              planCode,
		TierLevel:             tier,
		SubscriptionExpiresAt: exp,
		Entitlements:          ent,
	}, nil
}

func defaultFreeEntitlements() crypto.EntitlementSet {
	return crypto.EntitlementSet{
		ByokEnabled:       false,
		McpEnabled:        true,
		CliEnabled:        true,
		WatermarkFree:     false,
		MaxDevices:        1,
		MaxDeviceRebinds:  0,
		MaxConcurrency:    1,
		CloudSyncMB:       128,
		ModelDiscountRate: "1.00",
	}
}

func (s *Service) IssueEntitlementBundle(ctx context.Context, userID, deviceFP, deviceName, platform string) (*EntitlementBundle, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, errs.BadRequest()
	}
	now := s.now()
	wallet, err := s.store.EnsureWallet(ctx, uid, now)
	if err != nil {
		return nil, err
	}
	sub, err := s.store.GetActiveSubscription(ctx, uid, now)
	if err != nil {
		return nil, err
	}
	planCode := "free"
	tier := 0
	var subExpStr *string
	if sub != nil {
		planCode = sub.PlanCode
		tier = sub.TierLevel
		if sub.ExpiresAt != nil {
			str := sub.ExpiresAt.UTC().Format(time.RFC3339)
			subExpStr = &str
		}
	}
	ent := defaultFreeEntitlements()
	if p, ok := s.store.GetPlan(ctx, planCode); ok {
		ent = p.Entitlements
	}
	if ent.MaxDevices <= 0 {
		ent.MaxDevices = 1
	}

	fp := strings.TrimSpace(deviceFP)
	var devices []DeviceRecord
	if fp != "" {
		dev := DeviceRecord{
			ID:                uuidv7.New(),
			UserID:            uid,
			DeviceFingerprint: fp,
			DeviceName:        strings.TrimSpace(deviceName),
			Platform:          strings.TrimSpace(platform),
			IsActive:          true,
			BoundAt:           now,
			LastSeenAt:        now,
		}
		if dev.DeviceName == "" {
			dev.DeviceName = "HaloCanvas Desktop"
		}
		devices, err = s.store.BindDeviceWithLimit(ctx, dev, ent.MaxDevices, now)
		if err != nil {
			return nil, err
		}
	} else {
		devices, err = s.store.ListDevices(ctx, uid)
		if err != nil {
			return nil, err
		}
	}

	ttlHours := 72
	if s.settings != nil {
		if sys := s.settings.GetSystemSettings(ctx); sys.OfflineLicenseTTLHours > 0 {
			ttlHours = sys.OfflineLicenseTTLHours
		}
	}
	tokenExp := now.Add(time.Duration(ttlHours) * time.Hour)
	if sub != nil && sub.ExpiresAt != nil && sub.ExpiresAt.Before(tokenExp) {
		tokenExp = *sub.ExpiresAt
	}

	claims := crypto.EntitlementClaims{
		Sub:                   uid,
		PlanCode:              planCode,
		TierLevel:             tier,
		DeviceFingerprint:     fp,
		IssuedAt:              now.Unix(),
		TokenExpiresAt:        tokenExp.Unix(),
		SubscriptionExpiresAt: subExpStr,
		Entitlements:          ent,
	}
	jwtStr, err := s.signer.SignEntitlement(claims)
	if err != nil {
		return nil, err
	}

	return &EntitlementBundle{
		Token:        jwtStr,
		PublicKeyHex: s.signer.PublicKeyHex(),
		Claims:       claims,
		Subscription: sub,
		Wallet:       wallet.Summary(),
		Devices:      devices,
	}, nil
}

func (s *Service) ClaimTrial(ctx context.Context, userID, deviceFP, deviceName, platform, clientIP string) (*EntitlementBundle, error) {
	uid := strings.TrimSpace(userID)
	fp := strings.TrimSpace(deviceFP)
	if uid == "" || fp == "" {
		return nil, errs.BadRequest()
	}
	trialPlan, ok := s.store.GetPlan(ctx, "trial_26h")
	if !ok {
		return nil, errs.NotFound()
	}
	if s.settings != nil {
		sys := s.settings.GetSystemSettings(ctx)
		if sys.DefaultTrialYuan.IsPositive() {
			trialPlan.InitialGrantYuan = sys.DefaultTrialYuan
		}
	}
	if _, err := s.store.ActivateTrial(ctx, uid, fp, strings.TrimSpace(clientIP), *trialPlan, s.now()); err != nil {
		return nil, err
	}
	return s.IssueEntitlementBundle(ctx, uid, fp, deviceName, platform)
}

func (s *Service) ListDevices(ctx context.Context, userID string) ([]DeviceRecord, error) {
	return s.store.ListDevices(ctx, strings.TrimSpace(userID))
}

func (s *Service) RebindDevice(ctx context.Context, userID, oldFP, newFP, deviceName, platform string) ([]DeviceRecord, error) {
	uid := strings.TrimSpace(userID)
	oldClean := strings.TrimSpace(oldFP)
	newClean := strings.TrimSpace(newFP)
	if uid == "" || oldClean == "" || newClean == "" {
		return nil, errs.BadRequest()
	}
	activeEnt, err := s.GetActiveEntitlement(ctx, uid)
	if err != nil {
		return nil, err
	}
	now := s.now()
	newDev := DeviceRecord{
		ID:                uuidv7.New(),
		UserID:            uid,
		DeviceFingerprint: newClean,
		DeviceName:        strings.TrimSpace(deviceName),
		Platform:          strings.TrimSpace(platform),
		IsActive:          true,
		BoundAt:           now,
		LastSeenAt:        now,
	}
	if newDev.DeviceName == "" {
		newDev.DeviceName = "HaloCanvas Desktop"
	}
	if err := s.store.RebindDevice(ctx, uid, oldClean, newDev, activeEnt.Entitlements.MaxDeviceRebinds, now); err != nil {
		return nil, err
	}
	return s.store.ListDevices(ctx, uid)
}

func (s *Service) ListSubscriptionsAdmin(ctx context.Context) ([]Subscription, error) {
	subs, err := s.store.ListAllSubscriptions(ctx)
	if err != nil {
		return nil, err
	}
	if s.users != nil && len(subs) > 0 {
		ids := make([]string, 0, len(subs))
		for _, sub := range subs {
			if sub.UserID != "" {
				ids = append(ids, sub.UserID)
			}
		}
		if resolved, rErr := s.users.ResolveUsers(ctx, ids); rErr == nil {
			for i := range subs {
				if u, ok := resolved[subs[i].UserID]; ok {
					subs[i].UserPhone = u.Phone
					subs[i].Phone = u.Phone
				}
			}
		}
	}
	return subs, nil
}

func (s *Service) DeleteSubscriptionAdmin(ctx context.Context, operatorID, id string) error {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return errs.BadRequest()
	}
	if err := s.store.DeleteSubscription(ctx, cleanID); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "subscription.delete", "subscription", cleanID, nil)
	return nil
}

func (s *Service) GetUpgradeQuote(ctx context.Context, userID, targetPlanCode string) (*UpgradeQuote, error) {
	uid := strings.TrimSpace(userID)
	toPlan, ok := s.store.GetPlan(ctx, strings.TrimSpace(targetPlanCode))
	if !ok {
		return nil, errs.NotFound()
	}
	now := s.now()
	sub, err := s.store.GetActiveSubscription(ctx, uid, now)
	if err != nil {
		return nil, err
	}
	if err := ValidateSubscriptionPurchase(sub, *toPlan); err != nil {
		return nil, err
	}
	if sub == nil {
		price, _ := EffectivePlanPrice(*toPlan)
		var expStr *string
		if exp := CalculatePlanExpiry(*toPlan, now); exp != nil {
			str := exp.UTC().Format(time.RFC3339)
			expStr = &str
		}
		imm := toPlan.InitialGrantYuan
		if toPlan.GrantCyclesLimit > 0 {
			imm = imm.Add(toPlan.CycleGrantYuan)
		}
		return &UpgradeQuote{
			FromPlanCode:       "free",
			ToPlanCode:         toPlan.Code,
			OriginalYuan:       price.StringFixed(2),
			ProratedCreditYuan: "0.00",
			PayableYuan:        price.StringFixed(2),
			UnissuedFullCycles: 0,
			CurrentCycleRatio:  "0.0000",
			NewExpiresAt:       expStr,
			ImmediateGrantYuan: imm.StringFixed(2),
			MaxGrantCycles:     toPlan.GrantCyclesLimit,
		}, nil
	}

	wallet, err := s.store.EnsureWallet(ctx, uid, now)
	if err != nil {
		return nil, err
	}
	cycleStart, cycleEnd := currentSubCycleBounds(*sub, now)
	unfrozenGrant := sub.CurrentCycleGrantYuan.Sub(sub.CurrentCycleConsumedYuan)
	if unfrozenGrant.IsNegative() {
		unfrozenGrant = decimal.Zero
	}
	avail := wallet.Available()
	if avail.LessThan(unfrozenGrant) {
		unfrozenGrant = avail
	}
	return CalculateUpgradeQuote(*sub, *toPlan, cycleStart, cycleEnd, now, unfrozenGrant)
}

func currentSubCycleBounds(sub Subscription, now time.Time) (time.Time, time.Time) {
	if sub.NextGrantAt != nil {
		end := *sub.NextGrantAt
		start := end.Add(-CycleWindow)
		if start.Before(sub.StartedAt) {
			start = sub.StartedAt
		}
		return start, end
	}
	if sub.ExpiresAt != nil {
		start := sub.StartedAt
		if sub.GrantedCycles > 1 {
			start = sub.StartedAt.Add(time.Duration(sub.GrantedCycles-1) * CycleWindow)
		}
		return start, *sub.ExpiresAt
	}
	return sub.StartedAt, now
}

// ---------------- 3. Orders & Live Payment Checkout / Webhooks / Refunds ----------------

type CreateOrderInput struct {
	UserID     string
	OrderType  string // plan | credit_pack
	TargetCode string
	PayChannel string
	TosVersion string
	ClientIP   string
}

type OrderCheckoutResult struct {
	Order             Order    `json:"order"`
	QRSVGDataURL      string   `json:"qr_svg_data_url,omitempty"`
	AvailableChannels []string `json:"available_channels"`
}

func generateOrderNo(now time.Time) string {
	var rnd [3]byte
	_, _ = rand.Read(rnd[:])
	return "HC" + now.In(beijingZone).Format("20060102150405") + strings.ToUpper(hex.EncodeToString(rnd[:]))
}

func (s *Service) CreateOrder(ctx context.Context, in CreateOrderInput) (*OrderCheckoutResult, error) {
	uid := strings.TrimSpace(in.UserID)
	oType := strings.ToLower(strings.TrimSpace(in.OrderType))
	target := strings.ToLower(strings.TrimSpace(in.TargetCode))
	if uid == "" || target == "" {
		return nil, errs.BadRequest()
	}
	now := s.now()
	if _, err := s.store.EnsureWallet(ctx, uid, now); err != nil {
		return nil, err
	}

	var (
		origYuan    decimal.Decimal
		discYuan    decimal.Decimal
		payYuan     decimal.Decimal
		isPromo     bool
		reservePlan string
		subject     string
	)

	switch oType {
	case "plan", "subscription", "upgrade", "subscription_upgrade":
		oType = "plan"
		plan, ok := s.store.GetPlan(ctx, target)
		if !ok {
			return nil, errs.NotFound()
		}
		sub, err := s.store.GetActiveSubscription(ctx, uid, now)
		if err != nil {
			return nil, err
		}
		if err := ValidateSubscriptionPurchase(sub, *plan); err != nil {
			return nil, err
		}
		effPrice, promo := EffectivePlanPrice(*plan)
		origYuan = effPrice
		isPromo = promo
		if promo {
			reservePlan = plan.Code
		}
		if sub != nil && sub.Status == "active" && sub.TierLevel > 0 {
			quote, err := s.GetUpgradeQuote(ctx, uid, plan.Code)
			if err != nil {
				return nil, err
			}
			discYuan, _ = decimal.NewFromString(quote.ProratedCreditYuan)
			payYuan, _ = decimal.NewFromString(quote.PayableYuan)
		} else {
			discYuan = decimal.Zero
			payYuan = effPrice
		}
		subject = "哈喽画布 · " + plan.Name

	case "credit_pack", "pack", "topup":
		oType = "credit_pack"
		pack, ok := s.store.GetPack(ctx, target)
		if !ok || !pack.IsActive {
			return nil, errs.NotFound()
		}
		activeEnt, err := s.GetActiveEntitlement(ctx, uid)
		if err != nil {
			return nil, err
		}
		if activeEnt.TierLevel < pack.MinTierLevel {
			return nil, errs.Forbidden(errs.CodePackTierRequired)
		}
		origYuan = pack.PriceYuan.Round(2)
		discYuan = decimal.Zero
		payYuan = origYuan
		subject = "哈喽画布 · " + pack.Name

	default:
		return nil, errs.BadRequest()
	}

	tosVer := strings.TrimSpace(in.TosVersion)
	if tosVer == "" {
		tosVer = "v1.0"
	}
	ch := payment.NormalizeChannel(in.PayChannel)
	expAt := now.Add(15 * time.Minute)
	ord := Order{
		ID:           uuidv7.New(),
		OrderNo:      generateOrderNo(now),
		UserID:       uid,
		OrderType:    oType,
		TargetCode:   target,
		OriginalYuan: origYuan.Round(2),
		DiscountYuan: discYuan.Round(2),
		PayableYuan:  payYuan.Round(2),
		IsPromo:      isPromo,
		TosVersion:   tosVer,
		PayChannel:   ch,
		Status:       "pending",
		ExpiresAt:    expAt,
		CreatedAt:    now,
	}

	if err := s.store.CreateOrder(ctx, ord, reservePlan); err != nil {
		return nil, err
	}

	// 若跨档抵扣后应付金额为 0 元，无需跳转三方支付，直接完成激活与发放
	if ord.PayableYuan.IsZero() {
		confirmed, err := s.store.ConfirmOrderPaid(ctx, ord.OrderNo, "proration_zero", "PRORATION-"+ord.OrderNo, now)
		if err != nil {
			return nil, err
		}
		return &OrderCheckoutResult{
			Order:             *confirmed,
			AvailableChannels: s.AvailablePayChannels(),
		}, nil
	}

	qrData := ""
	if s.payments != nil && len(s.payments.AvailableChannels()) > 0 {
		sess, err := s.payments.CreateQRSession(ctx, payment.CreateQRInput{
			OrderNo:    ord.OrderNo,
			Subject:    subject,
			AmountYuan: ord.PayableYuan,
			Channel:    ch,
			ClientIP:   in.ClientIP,
			ExpireAt:   expAt,
		})
		if err != nil {
			_ = s.store.CancelOrder(ctx, uid, ord.OrderNo)
			if errors.Is(err, payment.ErrChannelUnconfigured) {
				return nil, errs.New(errs.CodePaymentChannelUnconfig, http.StatusServiceUnavailable, nil)
			}
			return nil, errs.New(errs.CodePaymentGatewayError, http.StatusBadGateway, map[string]string{"reason": err.Error()})
		}
		updated, uErr := s.store.UpdateOrderSession(ctx, ord.OrderNo, sess.PayChannel, sess.CodeURL)
		if uErr == nil && updated != nil {
			ord = *updated
		}
		qrData = sess.QRSVGDataURL
	}

	return &OrderCheckoutResult{
		Order:             ord,
		QRSVGDataURL:      qrData,
		AvailableChannels: s.AvailablePayChannels(),
	}, nil
}

func (s *Service) SwitchOrderChannel(ctx context.Context, userID, orderNo, payChannel, clientIP string) (*OrderCheckoutResult, error) {
	ord, ok := s.store.GetOrder(ctx, strings.TrimSpace(orderNo))
	if !ok || ord.UserID != strings.TrimSpace(userID) {
		return nil, errs.NotFound()
	}
	if ord.Status != "pending" {
		return &OrderCheckoutResult{
			Order:             *ord,
			QRSVGDataURL:      payment.RenderQRImageDataURL(ord.CodeURL),
			AvailableChannels: s.AvailablePayChannels(),
		}, nil
	}
	if s.payments == nil || len(s.payments.AvailableChannels()) == 0 {
		return nil, errs.New(errs.CodePaymentChannelUnconfig, http.StatusServiceUnavailable, nil)
	}
	sess, err := s.payments.CreateQRSession(ctx, payment.CreateQRInput{
		OrderNo:       ord.OrderNo,
		Subject:       "哈喽画布 · " + ord.TargetCode,
		AmountYuan:    ord.PayableYuan,
		Channel:       payChannel,
		ClientIP:      clientIP,
		StrictChannel: true,
		ExpireAt:      ord.ExpiresAt,
	})
	if err != nil {
		if errors.Is(err, payment.ErrChannelUnconfigured) {
			return nil, errs.New(errs.CodePaymentChannelUnconfig, http.StatusServiceUnavailable, nil)
		}
		return nil, errs.New(errs.CodePaymentGatewayError, http.StatusBadGateway, map[string]string{"reason": err.Error()})
	}
	updated, err := s.store.UpdateOrderSession(ctx, ord.OrderNo, sess.PayChannel, sess.CodeURL)
	if err != nil {
		return nil, err
	}
	return &OrderCheckoutResult{
		Order:             *updated,
		QRSVGDataURL:      sess.QRSVGDataURL,
		AvailableChannels: sess.AvailableChannels,
	}, nil
}

func matchesExactOrderAmount(paidAmount, payableYuan decimal.Decimal) bool {
	return paidAmount.IsPositive() && paidAmount.Round(2).Equal(payableYuan.Round(2))
}

func (s *Service) GetAndSyncOrder(ctx context.Context, userID string, isAdmin bool, orderNo string) (*OrderCheckoutResult, error) {
	ord, ok := s.store.GetOrder(ctx, strings.TrimSpace(orderNo))
	if !ok {
		return nil, errs.NotFound()
	}
	if !isAdmin && ord.UserID != strings.TrimSpace(userID) {
		return nil, errs.Forbidden(errs.CodeForbidden)
	}
	if ord.Status == "pending" && s.payments != nil && ord.PayChannel != "" {
		if qRes, err := s.payments.QueryOrder(ctx, ord.PayChannel, ord.OrderNo); err == nil && qRes != nil && qRes.Paid {
			if matchesExactOrderAmount(qRes.AmountYuan, ord.PayableYuan) {
				if confirmed, cErr := s.store.ConfirmOrderPaid(ctx, ord.OrderNo, ord.PayChannel, qRes.ChannelTxID, s.now()); cErr == nil && confirmed != nil {
					ord = confirmed
				}
			}
		}
	}
	return &OrderCheckoutResult{
		Order:             *ord,
		QRSVGDataURL:      payment.RenderQRImageDataURL(ord.CodeURL),
		AvailableChannels: s.AvailablePayChannels(),
	}, nil
}

func (s *Service) resolveOrderSubject(ctx context.Context, ord Order) string {
	switch ord.OrderType {
	case "plan":
		if p, ok := s.store.GetPlan(ctx, ord.TargetCode); ok && strings.TrimSpace(p.Name) != "" {
			return "哈喽画布 · " + strings.TrimSpace(p.Name)
		}
	case "credit_pack":
		if pk, ok := s.store.GetPack(ctx, ord.TargetCode); ok && strings.TrimSpace(pk.Name) != "" {
			return "哈喽画布 · " + strings.TrimSpace(pk.Name)
		}
	}
	return "哈喽画布 · " + ord.TargetCode
}

// RenderAlipayCashierHTML validates the HMAC cashier token, checks live order status,
// and produces a signed alipay.trade.page.pay auto-submitting HTML form when pending.
func (s *Service) RenderAlipayCashierHTML(ctx context.Context, orderNo, sig string) (string, string, *Order, error) {
	cleanNo := strings.TrimSpace(orderNo)
	if s.payments == nil || !s.payments.AlipayDirectConfigured() {
		return "", "", nil, errs.New(errs.CodePaymentChannelUnconfig, http.StatusServiceUnavailable, nil)
	}
	if !s.payments.VerifyAlipayCashierSig(cleanNo, sig) {
		return "", "", nil, errs.Forbidden(errs.CodeForbidden)
	}
	ord, ok := s.store.GetOrder(ctx, cleanNo)
	if !ok {
		return "", "", nil, errs.NotFound()
	}
	if ord.Status == "pending" {
		if qRes, err := s.payments.QueryOrder(ctx, payment.ChannelAlipayQR, ord.OrderNo); err == nil && qRes != nil && qRes.Paid {
			if matchesExactOrderAmount(qRes.AmountYuan, ord.PayableYuan) {
				if confirmed, cErr := s.store.ConfirmOrderPaid(ctx, ord.OrderNo, payment.ChannelAlipayQR, qRes.ChannelTxID, s.now()); cErr == nil && confirmed != nil {
					ord = confirmed
				}
			}
		}
	}
	if ord.Status == "paid" {
		return "paid", "", ord, nil
	}
	if ord.Status != "pending" || !ord.ExpiresAt.After(s.now()) {
		return "closed", "", ord, nil
	}
	formHTML, err := s.payments.BuildAlipayPagePayHTML(payment.CreateQRInput{
		OrderNo:    ord.OrderNo,
		Subject:    s.resolveOrderSubject(ctx, *ord),
		AmountYuan: ord.PayableYuan,
		Channel:    payment.ChannelAlipayQR,
		ExpireAt:   ord.ExpiresAt,
	})
	if err != nil {
		return "", "", ord, errs.New(errs.CodePaymentGatewayError, http.StatusBadGateway, map[string]string{"reason": err.Error()})
	}
	return "pending", formHTML, ord, nil
}

// SyncAlipayReturnOrder handles neutral synchronous return_url visits by verifying
// payment status server-to-server via alipay.trade.query (never trusting query strings).
func (s *Service) SyncAlipayReturnOrder(ctx context.Context, orderNo string) (*Order, error) {
	cleanNo := strings.TrimSpace(orderNo)
	if cleanNo == "" {
		return nil, errs.BadRequest()
	}
	ord, ok := s.store.GetOrder(ctx, cleanNo)
	if !ok {
		return nil, errs.NotFound()
	}
	if ord.Status == "pending" && s.payments != nil && s.payments.AlipayConfigured() {
		if qRes, err := s.payments.QueryOrder(ctx, payment.ChannelAlipayQR, ord.OrderNo); err == nil && qRes != nil && qRes.Paid {
			if matchesExactOrderAmount(qRes.AmountYuan, ord.PayableYuan) {
				if confirmed, cErr := s.store.ConfirmOrderPaid(ctx, ord.OrderNo, payment.ChannelAlipayQR, qRes.ChannelTxID, s.now()); cErr == nil && confirmed != nil {
					ord = confirmed
				}
			}
		}
	}
	return ord, nil
}

func (s *Service) CancelOrder(ctx context.Context, userID, orderNo string) error {
	cleanNo := strings.TrimSpace(orderNo)
	ord, ok := s.store.GetOrder(ctx, cleanNo)
	if err := s.store.CancelOrder(ctx, strings.TrimSpace(userID), cleanNo); err != nil {
		return err
	}
	if ok && ord != nil && ord.Status == "pending" && s.payments != nil && ord.PayChannel != "" {
		_ = s.payments.CloseOrder(ctx, ord.PayChannel, ord.OrderNo)
	}
	return nil
}

func (s *Service) ConfirmOrderPaid(ctx context.Context, orderNo, payChannel, channelTxID string) error {
	_, err := s.store.ConfirmOrderPaid(ctx, strings.TrimSpace(orderNo), strings.TrimSpace(payChannel), strings.TrimSpace(channelTxID), s.now())
	return err
}

func (s *Service) HandleWeChatWebhook(ctx context.Context, headers http.Header, rawBody []byte) error {
	if s.payments == nil {
		return errs.New(errs.CodePaymentChannelUnconfig, http.StatusServiceUnavailable, nil)
	}
	ev, err := s.payments.VerifyWeChatWebhook(headers, rawBody)
	if err != nil {
		return errs.BadRequest(map[string]string{"reason": err.Error()})
	}
	if ev.Paid {
		ord, ok := s.store.GetOrder(ctx, ev.OrderNo)
		if !ok {
			return errs.NotFound()
		}
		if !matchesExactOrderAmount(ev.AmountYuan, ord.PayableYuan) {
			return errs.BadRequest(map[string]string{"reason": "wechatpay amount mismatch"})
		}
		return s.ConfirmOrderPaid(ctx, ev.OrderNo, ev.PayChannel, ev.ChannelTxID)
	}
	return nil
}

func (s *Service) HandleAlipayWebhook(ctx context.Context, values url.Values) error {
	if s.payments == nil {
		return errs.New(errs.CodePaymentChannelUnconfig, http.StatusServiceUnavailable, nil)
	}
	ev, err := s.payments.VerifyAlipayWebhook(values)
	if err != nil {
		return errs.BadRequest(map[string]string{"reason": err.Error()})
	}
	if ev.Paid {
		ord, ok := s.store.GetOrder(ctx, ev.OrderNo)
		if !ok {
			return errs.NotFound()
		}
		if !matchesExactOrderAmount(ev.AmountYuan, ord.PayableYuan) {
			return errs.BadRequest(map[string]string{"reason": "alipay total_amount mismatch"})
		}
		return s.ConfirmOrderPaid(ctx, ev.OrderNo, ev.PayChannel, ev.ChannelTxID)
	}
	return nil
}

func (s *Service) HandleZPayWebhook(ctx context.Context, values url.Values) error {
	if s.payments == nil {
		return errs.New(errs.CodePaymentChannelUnconfig, http.StatusServiceUnavailable, nil)
	}
	ev, err := s.payments.VerifyZPayWebhook(values)
	if err != nil {
		return errs.BadRequest(map[string]string{"reason": err.Error()})
	}
	if ev.Paid {
		ord, ok := s.store.GetOrder(ctx, ev.OrderNo)
		if !ok {
			return errs.NotFound()
		}
		if !matchesExactOrderAmount(ev.AmountYuan, ord.PayableYuan) {
			return errs.BadRequest(map[string]string{"reason": "zpay money mismatch"})
		}
		return s.ConfirmOrderPaid(ctx, ev.OrderNo, ev.PayChannel, ev.ChannelTxID)
	}
	return nil
}

func (s *Service) RefundOrderAdmin(ctx context.Context, operatorID, orderNo, reason string) (*Order, error) {
	cleanNo := strings.TrimSpace(orderNo)
	ord, ok := s.store.GetOrder(ctx, cleanNo)
	if !ok {
		return nil, errs.NotFound()
	}
	if ord.Status != "paid" {
		return nil, errs.BadRequest()
	}
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "admin order refund"
	}

	refundTxID := "RF-INTERNAL-" + ord.OrderNo
	if ord.PayableYuan.IsPositive() && ord.PayChannel != "" && ord.PayChannel != "proration_zero" && ord.ChannelTxID != "" && s.payments != nil && len(s.payments.AvailableChannels()) > 0 {
		res, err := s.payments.RefundOrder(ctx, ord.PayChannel, ord.ChannelTxID, payment.RefundInput{
			OrderNo:    ord.OrderNo,
			RefundNo:   "RF" + ord.OrderNo,
			TotalYuan:  ord.PayableYuan,
			RefundYuan: ord.PayableYuan,
			Reason:     cleanReason,
		})
		if err != nil {
			return nil, errs.New(errs.CodePaymentGatewayError, http.StatusBadGateway, map[string]string{"reason": err.Error()})
		}
		if res != nil && res.RefundTxID != "" {
			refundTxID = res.RefundTxID
		}
	}

	if err := s.store.RefundOrder(ctx, strings.TrimSpace(operatorID), ord.OrderNo, cleanReason, refundTxID, s.now()); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, operatorID, "order.refund", "order", ord.OrderNo, map[string]any{
		"reason":       cleanReason,
		"refund_tx_id": refundTxID,
	})
	updated, _ := s.store.GetOrder(ctx, ord.OrderNo)
	return updated, nil
}

func (s *Service) ListOrders(ctx context.Context, userID string) ([]Order, error) {
	rows, err := s.store.ListOrders(ctx, strings.TrimSpace(userID))
	if err != nil {
		return nil, err
	}
	s.enrichOrderPhones(ctx, rows)
	return rows, nil
}

func (s *Service) DeleteOrderAdmin(ctx context.Context, operatorID, orderNo string) error {
	cleanNo := strings.TrimSpace(orderNo)
	if err := s.store.DeleteOrder(ctx, cleanNo); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "order.delete", "order", cleanNo, nil)
	return nil
}

func (s *Service) HasPaidHistory(ctx context.Context, userID string) (bool, error) {
	return s.store.HasPaidHistory(ctx, strings.TrimSpace(userID))
}

func (s *Service) enrichOrderPhones(ctx context.Context, rows []Order) {
	if s.users == nil || len(rows) == 0 {
		return
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.UserPhone == "" && r.UserID != "" {
			ids = append(ids, r.UserID)
		}
	}
	if len(ids) == 0 {
		return
	}
	resolved, err := s.users.ResolveUsers(ctx, ids)
	if err != nil {
		return
	}
	for i := range rows {
		if u, ok := resolved[rows[i].UserID]; ok {
			rows[i].UserPhone = u.Phone
		}
	}
}

// ---------------- 4. Redeem Codes & Electronic Invoices ----------------

type CreateRedeemBatchInput struct {
	BatchNo     string
	Prefix      string
	Count       int
	RewardType  string // credit | plan
	TargetType  string // plan | credit_pack
	PlanCode    string
	TargetCode  string
	GrantYuan   decimal.Decimal
	MaxUses     int
	ExpiresDays int
	ExpiresAt   *time.Time
}

type RedeemBatchResult struct {
	BatchNo    string   `json:"batch_no"`
	PlainCodes []string `json:"plain_codes"`
}

func hashRedeemCode(plain string) string {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(plain), "-", ""))
	sum := sha256.Sum256([]byte("halocanvas-redeem:" + normalized))
	return hex.EncodeToString(sum[:])
}

func (s *Service) GenerateRedeemBatch(ctx context.Context, operatorID string, in CreateRedeemBatchInput) (*RedeemBatchResult, error) {
	if in.Count <= 0 || in.Count > 500 {
		return nil, errs.BadRequest()
	}
	rType := strings.ToLower(strings.TrimSpace(in.RewardType))
	planCode := strings.ToLower(strings.TrimSpace(in.PlanCode))
	grantYuan := in.GrantYuan
	tType := strings.ToLower(strings.TrimSpace(in.TargetType))
	tCode := strings.ToLower(strings.TrimSpace(in.TargetCode))
	if rType == "" && tType != "" {
		if tType == "plan" {
			rType = "plan"
			if planCode == "" {
				planCode = tCode
			}
		} else if tType == "credit_pack" || tType == "pack" {
			rType = "credit"
			if !grantYuan.IsPositive() && tCode != "" {
				if pk, ok := s.store.GetPack(ctx, tCode); ok {
					grantYuan = pk.AmountYuan.Add(pk.BonusYuan)
				}
			}
		}
	}
	if rType == "" {
		rType = "credit"
	}
	if rType == "credit" && !grantYuan.IsPositive() {
		return nil, errs.BadRequest()
	}
	if rType == "plan" {
		if _, ok := s.store.GetPlan(ctx, planCode); !ok {
			return nil, errs.BadRequest()
		}
	}
	if in.ExpiresDays < 0 {
		return nil, errs.BadRequest()
	}
	maxUses := in.MaxUses
	if maxUses <= 0 {
		maxUses = 1
	}
	now := s.now()
	var expAt *time.Time
	if in.ExpiresAt != nil {
		t := in.ExpiresAt.UTC()
		if !t.After(now) {
			return nil, errs.BadRequest()
		}
		expAt = &t
	} else if in.ExpiresDays > 0 {
		t := now.Add(time.Duration(in.ExpiresDays) * 24 * time.Hour)
		expAt = &t
	}
	batchNo := strings.TrimSpace(in.BatchNo)
	if batchNo == "" {
		batchNo = "RB-" + now.In(beijingZone).Format("20060102-150405")
	}
	prefix := strings.ToUpper(strings.TrimSpace(in.Prefix))
	if prefix == "" {
		prefix = "HC"
	}

	plainCodes := make([]string, 0, in.Count)
	items := make([]RedeemCode, 0, in.Count)
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	for i := 0; i < in.Count; i++ {
		var rnd [12]byte
		_, _ = rand.Read(rnd[:])
		var sb strings.Builder
		sb.WriteString(prefix)
		sb.WriteByte('-')
		for j, b := range rnd {
			if j > 0 && j%4 == 0 {
				sb.WriteByte('-')
			}
			sb.WriteByte(alphabet[int(b)%len(alphabet)])
		}
		plain := sb.String()
		plainCodes = append(plainCodes, plain)
		items = append(items, RedeemCode{
			ID:         uuidv7.New(),
			BatchNo:    batchNo,
			CodeHash:   hashRedeemCode(plain),
			RewardType: rType,
			PlanCode:   planCode,
			GrantYuan:  grantYuan.Round(6),
			MaxUses:    maxUses,
			UsedCount:  0,
			IsActive:   true,
			ExpiresAt:  expAt,
			CreatedAt:  now,
		})
	}
	if err := s.store.CreateRedeemCodes(ctx, items); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, operatorID, "redeem.generate", "redeem_batch", batchNo, map[string]any{
		"count":       in.Count,
		"reward_type": rType,
		"grant_yuan":  in.GrantYuan.StringFixed(2),
	})
	return &RedeemBatchResult{
		BatchNo:    batchNo,
		PlainCodes: plainCodes,
	}, nil
}

func (s *Service) Redeem(ctx context.Context, userID, plainCode, clientIP string) (string, *billingcontract.WalletSummary, error) {
	uid := strings.TrimSpace(userID)
	clean := strings.TrimSpace(plainCode)
	if uid == "" || clean == "" {
		return "", nil, errs.New(errs.CodeRedeemCodeInvalid, http.StatusBadRequest, nil)
	}
	now := s.now()
	if _, err := s.store.EnsureWallet(ctx, uid, now); err != nil {
		return "", nil, err
	}
	rewardSummary, err := s.store.RedeemCode(ctx, uid, hashRedeemCode(clean), strings.TrimSpace(clientIP), now)
	if err != nil {
		return "", nil, err
	}
	w, err := s.GetWallet(ctx, uid)
	if err != nil {
		return "", nil, err
	}
	return rewardSummary, w, nil
}

func (s *Service) ListRedeemCodesAdmin(ctx context.Context) ([]RedeemCode, error) {
	return s.store.ListRedeemCodes(ctx)
}

func (s *Service) DeleteRedeemCodeAdmin(ctx context.Context, operatorID, id string) error {
	cleanID := strings.TrimSpace(id)
	if err := s.store.DeleteRedeemCode(ctx, cleanID); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "redeem.delete", "redeem_code", cleanID, nil)
	return nil
}

type CreateInvoiceInput struct {
	UserID    string
	OrderNo   string
	TitleType string
	TitleName string
	TaxNo     string
	Email     string
}

func (s *Service) RequestInvoice(ctx context.Context, in CreateInvoiceInput) (*InvoiceRequest, error) {
	uid := strings.TrimSpace(in.UserID)
	orderNo := strings.TrimSpace(in.OrderNo)
	titleName := strings.TrimSpace(in.TitleName)
	email := strings.TrimSpace(in.Email)
	titleType := strings.ToLower(strings.TrimSpace(in.TitleType))
	if titleType == "" {
		titleType = "personal"
	}
	if uid == "" || orderNo == "" || titleName == "" || !strings.Contains(email, "@") {
		return nil, errs.New(errs.CodeInvoiceFieldsRequired, http.StatusBadRequest, nil)
	}
	if titleType == "company" && strings.TrimSpace(in.TaxNo) == "" {
		return nil, errs.New(errs.CodeInvoiceFieldsRequired, http.StatusBadRequest, nil)
	}
	ord, ok := s.store.GetOrder(ctx, orderNo)
	if !ok || ord.UserID != uid || ord.Status != "paid" || !ord.PayableYuan.IsPositive() {
		return nil, errs.BadRequest()
	}
	inv := InvoiceRequest{
		ID:         uuidv7.New(),
		UserID:     uid,
		OrderNo:    ord.OrderNo,
		TitleType:  titleType,
		TitleName:  titleName,
		TaxNo:      strings.TrimSpace(in.TaxNo),
		AmountYuan: ord.PayableYuan.Round(2),
		Email:      email,
		Status:     "pending",
		CreatedAt:  s.now(),
	}
	return s.store.CreateInvoice(ctx, inv)
}

func (s *Service) ListInvoices(ctx context.Context, userID string) ([]InvoiceRequest, error) {
	rows, err := s.store.ListInvoices(ctx, strings.TrimSpace(userID))
	if err != nil {
		return nil, err
	}
	if s.users != nil && len(rows) > 0 {
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.UserPhone == "" && r.UserID != "" {
				ids = append(ids, r.UserID)
			}
		}
		if resolved, rErr := s.users.ResolveUsers(ctx, ids); rErr == nil {
			for i := range rows {
				if u, ok := resolved[rows[i].UserID]; ok {
					rows[i].UserPhone = u.Phone
				}
			}
		}
	}
	for i := range rows {
		if rows[i].PDFFileID != "" && s.files != nil {
			rows[i].DownloadURL = s.files.SignedURL(rows[i].PDFFileID)
		}
	}
	return rows, nil
}

func (s *Service) IssueInvoiceAdmin(ctx context.Context, operatorID, invoiceID string) (*InvoiceRequest, error) {
	return s.IssueInvoiceAdminWithDetails(ctx, operatorID, invoiceID, "", "", "")
}

func (s *Service) IssueInvoiceAdminWithPDF(ctx context.Context, operatorID, invoiceID, customPDFBase64 string) (*InvoiceRequest, error) {
	return s.IssueInvoiceAdminWithDetails(ctx, operatorID, invoiceID, "", "", customPDFBase64)
}

func (s *Service) IssueInvoiceAdminWithDetails(ctx context.Context, operatorID, invoiceID, invoiceNo, remark, customPDFBase64 string) (*InvoiceRequest, error) {
	inv, ok := s.store.GetInvoice(ctx, strings.TrimSpace(invoiceID))
	if !ok {
		return nil, errs.NotFound()
	}
	if cleanNo := strings.TrimSpace(invoiceNo); cleanNo != "" {
		inv.InvoiceNo = cleanNo
	}
	if cleanRemark := strings.TrimSpace(remark); cleanRemark != "" {
		inv.Remark = cleanRemark
	}
	now := s.now()
	var pdfBytes []byte
	if cleanB64 := strings.TrimSpace(customPDFBase64); cleanB64 != "" {
		cleanB64 = strings.TrimPrefix(cleanB64, "data:application/pdf;base64,")
		decoded, err := base64.StdEncoding.DecodeString(cleanB64)
		if err != nil || len(decoded) == 0 {
			return nil, errs.BadRequest()
		}
		pdfBytes = decoded
	} else {
		pdfBytes = mailer.BuildElectronicInvoicePDF(mailer.InvoicePDFInput{
			InvoiceID:  inv.ID,
			OrderNo:    inv.OrderNo,
			TitleType:  inv.TitleType,
			TitleName:  inv.TitleName,
			TaxNo:      inv.TaxNo,
			AmountYuan: inv.AmountYuan.StringFixed(2),
			Email:      inv.Email,
			IssuedAt:   now,
		})
	}
	downloadURL := ""
	if s.files != nil {
		rec, fErr := s.files.SaveFile(ctx, filecontract.SaveFileInput{
			UserID:      inv.UserID,
			Scene:       filecontract.SceneInvoice,
			FolderPath:  "/invoices",
			FileName:    "HaloCanvas_Invoice_" + inv.OrderNo + ".pdf",
			ContentType: "application/pdf",
			Data:        pdfBytes,
		})
		if fErr == nil && rec != nil {
			inv.PDFFileID = rec.ID
			inv.DownloadURL = rec.SignedURL
			downloadURL = strings.TrimRight(s.cfg.AppBaseURL, "/") + rec.SignedURL
		}
	}
	inv.Status = "issued"
	inv.IssuedAt = &now
	if s.mailer != nil && s.mailer.Enabled() {
		if mErr := s.mailer.SendInvoiceEmail(inv.Email, inv.OrderNo, inv.AmountYuan.StringFixed(2), downloadURL, pdfBytes); mErr != nil {
			inv.EmailSent = false
			inv.EmailError = mErr.Error()
		} else {
			inv.EmailSent = true
			inv.EmailError = ""
		}
	}
	if err := s.store.UpdateInvoice(ctx, *inv); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, operatorID, "invoice.issue", "invoice", inv.ID, map[string]any{
		"order_no":   inv.OrderNo,
		"invoice_no": inv.InvoiceNo,
		"email_sent": inv.EmailSent,
	})
	return inv, nil
}

func (s *Service) DeleteInvoiceAdmin(ctx context.Context, operatorID, id string) error {
	cleanID := strings.TrimSpace(id)
	if err := s.store.DeleteInvoice(ctx, cleanID); err != nil {
		return err
	}
	s.recordAudit(ctx, operatorID, "invoice.delete", "invoice", cleanID, nil)
	return nil
}
