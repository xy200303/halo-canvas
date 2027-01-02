package service_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/infrastructure/payment"
	billingcontract "halo-canvas/internal/module/billing/contract"
	billingmodel "halo-canvas/internal/module/billing/model"
	billingservice "halo-canvas/internal/module/billing/service"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

func signZPayCallback(params map[string]string, key string) url.Values {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || k == "sign_type" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k + "=" + params[k])
	}
	b.WriteString(key)
	sum := md5.Sum([]byte(b.String()))
	vals := url.Values{}
	for k, v := range params {
		vals.Set(k, v)
	}
	vals.Set("sign_type", "MD5")
	vals.Set("sign", hex.EncodeToString(sum[:]))
	return vals
}

func TestDispatchedHoldCannotBeCancelledAsNotStarted(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	svc, _ := newTestBillingService(t, now)
	userID := uuidv7.New()
	_, _ = svc.GrantWelcomeOnce(ctx, userID, decimal.RequireFromString("5.00"))

	snap := billingcontract.PriceSnapshot{
		ModelKey:     "seedance-1.5-lite",
		MediaType:    "video",
		Unit:         "per_call",
		CostUnit:     decimal.RequireFromString("0.10"),
		SaleUnit:     decimal.RequireFromString("0.20"),
		DiscountRate: decimal.NewFromInt(1),
	}
	reqID := uuidv7.New()
	in := billingcontract.PreChargeInput{
		UserID:    userID,
		RequestID: reqID,
		ModelKey:  "seedance-1.5-lite",
		MediaType: "video",
		Units:     decimal.NewFromInt(1),
		Snapshot:  snap,
	}

	hold1, err := svc.PreCharge(ctx, in)
	if err != nil || hold1.AlreadyDispatched {
		t.Fatalf("PreCharge 1: %+v err=%v", hold1, err)
	}
	if err := svc.BeginDispatch(ctx, billingcontract.Dispatch{
		HoldID:     hold1.HoldID,
		UserID:     userID,
		ModelKey:   "seedance-1.5-lite",
		ClientKind: "gateway",
	}); err != nil {
		t.Fatalf("BeginDispatch: %v", err)
	}

	// Duplicate PreCharge with same RequestID MUST report AlreadyDispatched=true
	hold2, err := svc.PreCharge(ctx, in)
	if err != nil {
		t.Fatalf("PreCharge duplicate: %v", err)
	}
	if !hold2.AlreadyDispatched || hold2.State != "dispatched" {
		t.Fatalf("expected AlreadyDispatched=true and State=dispatched, got %+v", hold2)
	}

	// CancelHold (NotStarted=true) MUST fail on a dispatched hold and leave Frozen untouched!
	if err := svc.CancelHold(ctx, hold1.HoldID); err == nil {
		t.Fatalf("CRITICAL: CancelHold must NEVER cancel an already-dispatched in-flight hold")
	}
	wMid, _ := svc.GetWallet(ctx, userID)
	if !wMid.Frozen.Equal(decimal.RequireFromString("0.20")) {
		t.Fatalf("expected frozen=0.20 preserved while in-flight, got %s", wMid.Frozen)
	}

	// Original request finishes and settles normally!
	rec, err := svc.Settle(ctx, billingcontract.SettleInput{
		HoldID:     hold1.HoldID,
		UpstreamID: "vid-ok-1",
		UsageUnits: decimal.NewFromInt(1),
	})
	if err != nil || rec.BillingState != "settled" || !rec.SettledYuan.Equal(decimal.RequireFromString("0.20")) {
		t.Fatalf("expected in-flight hold to settle for 0.20, got %+v err=%v", rec, err)
	}

	// CancelHold on an already-settled hold must return HOLD_CONFLICT (so ForceRefundCallAdmin falls back to RefundHold!)
	if err := svc.CancelHold(ctx, hold1.HoldID); err == nil {
		t.Fatalf("expected CancelHold on settled hold to return conflict")
	} else {
		var appErr *errs.AppError
		if !errors.As(err, &appErr) || appErr.Code != errs.CodeHoldConflict {
			t.Fatalf("expected CodeHoldConflict, got %v", err)
		}
	}

	rep, err := svc.Reconcile(ctx)
	if err != nil || rep.IssueCount != 0 {
		t.Fatalf("expected 0 reconcile issues, got %+v err=%v", rep, err)
	}
}

func TestSubscriptionUpgradeOrderTypeAndAntiCreditFarmingProration(t *testing.T) {
	ctx := context.Background()
	curNow := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	st := billingmodel.NewStore(database.NewMemory())
	svc, err := billingservice.New(billingservice.Deps{
		Store: st,
		Cfg:   config.Config{EntitlementEd25519Hex: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"},
		Clock: func() time.Time { return curNow },
	})
	if err != nil {
		t.Fatalf("billingservice.New: %v", err)
	}

	userID := uuidv7.New()
	totalCashPaid := decimal.Zero

	// Step 1: Buy monthly (¥49.00, grants ¥10.00)
	ord1, err := svc.CreateOrder(ctx, billingservice.CreateOrderInput{
		UserID:     userID,
		OrderType:  "subscription",
		TargetCode: "monthly",
	})
	if err != nil {
		t.Fatalf("CreateOrder monthly: %v", err)
	}
	totalCashPaid = totalCashPaid.Add(ord1.Order.PayableYuan)
	if err := svc.ConfirmOrderPaid(ctx, ord1.Order.OrderNo, "alipay_qr", "TX-M1"); err != nil {
		t.Fatalf("ConfirmOrderPaid monthly: %v", err)
	}

	// Step 2: Immediately upgrade via desktop order_type="subscription_upgrade" to quarterly (¥129.00, grants ¥15.00)
	ord2, err := svc.CreateOrder(ctx, billingservice.CreateOrderInput{
		UserID:     userID,
		OrderType:  "subscription_upgrade",
		TargetCode: "quarterly",
	})
	if err != nil {
		t.Fatalf("CreateOrder subscription_upgrade quarterly: %v", err)
	}
	// Monthly paid 49, already granted 10 into wallet -> refundable membership credit is 39.00, payable = 90.00!
	if !ord2.Order.DiscountYuan.Equal(decimal.RequireFromString("39.00")) || !ord2.Order.PayableYuan.Equal(decimal.RequireFromString("90.00")) {
		t.Fatalf("expected monthly->quarterly discount=39.00 payable=90.00, got discount=%s payable=%s", ord2.Order.DiscountYuan, ord2.Order.PayableYuan)
	}
	totalCashPaid = totalCashPaid.Add(ord2.Order.PayableYuan)
	if err := svc.ConfirmOrderPaid(ctx, ord2.Order.OrderNo, "alipay_qr", "TX-Q1"); err != nil {
		t.Fatalf("ConfirmOrderPaid quarterly: %v", err)
	}

	// Step 3: Immediately hop quarterly -> yearly (¥499.00, grants ¥25.00)
	ord3, err := svc.CreateOrder(ctx, billingservice.CreateOrderInput{
		UserID:     userID,
		OrderType:  "subscription_upgrade",
		TargetCode: "yearly",
	})
	if err != nil {
		t.Fatalf("CreateOrder yearly: %v", err)
	}
	// Quarterly effective paid 129, granted 15 -> refundable credit = 114.00, payable = 385.00!
	if !ord3.Order.DiscountYuan.Equal(decimal.RequireFromString("114.00")) || !ord3.Order.PayableYuan.Equal(decimal.RequireFromString("385.00")) {
		t.Fatalf("expected quarterly->yearly discount=114.00 payable=385.00, got discount=%s payable=%s", ord3.Order.DiscountYuan, ord3.Order.PayableYuan)
	}
	totalCashPaid = totalCashPaid.Add(ord3.Order.PayableYuan)
	if err := svc.ConfirmOrderPaid(ctx, ord3.Order.OrderNo, "alipay_qr", "TX-Y1"); err != nil {
		t.Fatalf("ConfirmOrderPaid yearly: %v", err)
	}

	// Step 4: Immediately hop yearly -> lifetime (promo ¥888.00, grants ¥50.00)
	ord4, err := svc.CreateOrder(ctx, billingservice.CreateOrderInput{
		UserID:     userID,
		OrderType:  "subscription_upgrade",
		TargetCode: "lifetime",
	})
	if err != nil {
		t.Fatalf("CreateOrder lifetime: %v", err)
	}
	// Yearly effective paid 499, granted 25 -> refundable credit = 474.00, payable = 888 - 474 = 414.00!
	if !ord4.Order.DiscountYuan.Equal(decimal.RequireFromString("474.00")) || !ord4.Order.PayableYuan.Equal(decimal.RequireFromString("414.00")) {
		t.Fatalf("expected yearly->lifetime discount=474.00 payable=414.00, got discount=%s payable=%s", ord4.Order.DiscountYuan, ord4.Order.PayableYuan)
	}
	totalCashPaid = totalCashPaid.Add(ord4.Order.PayableYuan)
	if err := svc.ConfirmOrderPaid(ctx, ord4.Order.OrderNo, "alipay_qr", "TX-L1"); err != nil {
		t.Fatalf("ConfirmOrderPaid lifetime: %v", err)
	}

	// Total wallet credits = 10 + 15 + 25 + 50 = 100.00; Lifetime promo standalone = 888 (includes 50 grant) + 50 extra kept grants = 938.00 total cash paid!
	w, _ := svc.GetWallet(ctx, userID)
	if !w.Balance.Equal(decimal.RequireFromString("100.00")) {
		t.Fatalf("expected wallet balance=100.00, got %s", w.Balance)
	}
	if !totalCashPaid.Equal(decimal.RequireFromString("938.00")) {
		t.Fatalf("expected total cash paid across all hops to equal 938.00 (zero free credit farming), got %s", totalCashPaid)
	}
}

func TestZPayAmountGuardRedeemExpiryHigherTierPromoReleaseDevicesAndDigest(t *testing.T) {
	ctx := context.Background()
	curNow := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	const zpayPID = "20268888"
	const zpayKey = "zpay_test_secret_888"

	st := billingmodel.NewStore(database.NewMemory())
	payReg := payment.NewRegistry(config.WeChatPayConfig{}, config.AlipayConfig{}, config.ZPayConfig{
		PID:      zpayPID,
		Key:      zpayKey,
		Channels: []string{"alipay", "wxpay"},
	})
	svc, err := billingservice.New(billingservice.Deps{
		Store:    st,
		Payments: payReg,
		Cfg:      config.Config{EntitlementEd25519Hex: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"},
		Clock:    func() time.Time { return curNow },
	})
	if err != nil {
		t.Fatalf("billingservice.New: %v", err)
	}

	// 1. ZPay underpaid webhook (money=0.01 vs payable=888.00) MUST fail closed!
	// Temporarily clear payments when creating order offline or test directly against stored order
	svcOffline, _ := newTestBillingService(t, curNow)
	_ = svcOffline
	userA := uuidv7.New()
	ordRow := billingservice.Order{
		ID:           uuidv7.New(),
		OrderNo:      "HC20261228ZPAY01",
		UserID:       userA,
		OrderType:    "plan",
		TargetCode:   "monthly",
		OriginalYuan: decimal.NewFromInt(49),
		DiscountYuan: decimal.Zero,
		PayableYuan:  decimal.NewFromInt(49),
		Status:       "pending",
		ExpiresAt:    curNow.Add(15 * time.Minute),
		CreatedAt:    curNow,
	}
	if err := st.CreateOrder(ctx, ordRow, ""); err != nil {
		t.Fatalf("st.CreateOrder: %v", err)
	}
	underpaidZPay := signZPayCallback(map[string]string{
		"pid":          zpayPID,
		"trade_no":     "ZP-UNDERPAID-1",
		"out_trade_no": ordRow.OrderNo,
		"type":         "alipay",
		"money":        "0.01",
		"trade_status": "TRADE_SUCCESS",
	}, zpayKey)
	if err := svc.HandleZPayWebhook(ctx, underpaidZPay); err == nil {
		t.Fatalf("CRITICAL: expected ZPay webhook with 0.01 money for 49.00 order to fail closed")
	}
	exactZPay := signZPayCallback(map[string]string{
		"pid":          zpayPID,
		"trade_no":     "ZP-EXACT-1",
		"out_trade_no": ordRow.OrderNo,
		"type":         "alipay",
		"money":        "49.00",
		"trade_status": "TRADE_SUCCESS",
	}, zpayKey)
	if err := svc.HandleZPayWebhook(ctx, exactZPay); err != nil {
		t.Fatalf("expected ZPay webhook with exact 49.00 money to succeed: %v", err)
	}

	// 2. RedeemCode expiry + higher-tier overwrite protection
	adminID := uuidv7.New()
	expBatch, err := svc.GenerateRedeemBatch(ctx, adminID, billingservice.CreateRedeemBatchInput{
		Count:       1,
		RewardType:  "credit",
		GrantYuan:   decimal.NewFromInt(10),
		ExpiresDays: 1,
	})
	if err != nil {
		t.Fatalf("GenerateRedeemBatch expiring: %v", err)
	}
	monthlyBatch, err := svc.GenerateRedeemBatch(ctx, adminID, billingservice.CreateRedeemBatchInput{
		Count:      1,
		RewardType: "plan",
		PlanCode:   "monthly",
	})
	if err != nil {
		t.Fatalf("GenerateRedeemBatch monthly: %v", err)
	}

	// Upgrade userA to yearly, then try redeeming a lower-tier monthly redeem code -> MUST fail with SUBSCRIPTION_HIGHER_TIER and NOT consume the code!
	ordYearly := billingservice.Order{
		ID:           uuidv7.New(),
		OrderNo:      "HC20261228YEARLY",
		UserID:       userA,
		OrderType:    "plan",
		TargetCode:   "yearly",
		OriginalYuan: decimal.NewFromInt(499),
		DiscountYuan: decimal.NewFromInt(39),
		PayableYuan:  decimal.NewFromInt(460),
		Status:       "pending",
		ExpiresAt:    curNow.Add(15 * time.Minute),
		CreatedAt:    curNow,
	}
	_ = st.CreateOrder(ctx, ordYearly, "")
	_, _ = st.ConfirmOrderPaid(ctx, ordYearly.OrderNo, "alipay_qr", "TX-YEARLY", curNow)

	if _, _, err := svc.Redeem(ctx, userA, monthlyBatch.PlainCodes[0], "127.0.0.1"); err == nil {
		t.Fatalf("CRITICAL: redeeming lower-tier monthly code must NOT overwrite active yearly subscription")
	} else {
		var appErr *errs.AppError
		if !errors.As(err, &appErr) || appErr.Code != errs.CodeSubscriptionHigherTier {
			t.Fatalf("expected CodeSubscriptionHigherTier, got %v", err)
		}
	}
	// Verify monthlyBatch code was NOT consumed and another free user CAN still redeem it!
	freeUser := uuidv7.New()
	if _, _, err := svc.Redeem(ctx, freeUser, monthlyBatch.PlainCodes[0], "127.0.0.1"); err != nil {
		t.Fatalf("expected unconsumed monthly code to remain redeemable by free user: %v", err)
	}

	// Advance clock 2 days -> expBatch code is now expired!
	curNow = curNow.Add(48 * time.Hour)
	if _, _, err := svc.Redeem(ctx, freeUser, expBatch.PlainCodes[0], "127.0.0.1"); err == nil {
		t.Fatalf("expected expired redeem code to be rejected")
	}

	// 3. promo_reserved release on CreateOrder auto-expire & DeleteOrderAdmin
	pBefore, _ := svc.GetPlan(ctx, "lifetime")
	promoOrder1 := billingservice.Order{
		ID:           uuidv7.New(),
		OrderNo:      "HC20261230PROMO1",
		UserID:       freeUser,
		OrderType:    "plan",
		TargetCode:   "lifetime",
		OriginalYuan: decimal.NewFromInt(888),
		PayableYuan:  decimal.NewFromInt(849),
		IsPromo:      true,
		Status:       "pending",
		ExpiresAt:    curNow.Add(15 * time.Minute),
		CreatedAt:    curNow,
	}
	if err := st.CreateOrder(ctx, promoOrder1, "lifetime"); err != nil {
		t.Fatalf("create promoOrder1: %v", err)
	}
	pMid, _ := svc.GetPlan(ctx, "lifetime")
	if pMid.PromoReserved != pBefore.PromoReserved+1 {
		t.Fatalf("expected PromoReserved=%d, got %d", pBefore.PromoReserved+1, pMid.PromoReserved)
	}
	// Advance 20m so promoOrder1 is past ExpiresAt, then create promoOrder2 -> promoOrder1 auto-expires and releases its slot!
	curNow = curNow.Add(20 * time.Minute)
	promoOrder2 := promoOrder1
	promoOrder2.ID = uuidv7.New()
	promoOrder2.OrderNo = "HC20261230PROMO2"
	promoOrder2.CreatedAt = curNow
	promoOrder2.ExpiresAt = curNow.Add(15 * time.Minute)
	if err := st.CreateOrder(ctx, promoOrder2, "lifetime"); err != nil {
		t.Fatalf("create promoOrder2 after stale expire: %v", err)
	}
	pAfterReplace, _ := svc.GetPlan(ctx, "lifetime")
	if pAfterReplace.PromoReserved != pBefore.PromoReserved+1 {
		t.Fatalf("expected stale auto-expire to release previous promo_reserved (want %d, got %d)", pBefore.PromoReserved+1, pAfterReplace.PromoReserved)
	}
	// Deleting pending promoOrder2 releases the remaining promo_reserved slot!
	if err := svc.DeleteOrderAdmin(ctx, adminID, promoOrder2.OrderNo); err != nil {
		t.Fatalf("DeleteOrderAdmin promoOrder2: %v", err)
	}
	pAfterDelete, _ := svc.GetPlan(ctx, "lifetime")
	if pAfterDelete.PromoReserved != pBefore.PromoReserved {
		t.Fatalf("expected DeleteOrderAdmin on pending promo order to release promo_reserved (want %d, got %d)", pBefore.PromoReserved, pAfterDelete.PromoReserved)
	}

	// 4. MaxDevices concurrent TOCTOU guard: free user (MaxDevices=1) racing 16 distinct device fingerprints
	devUser := uuidv7.New()
	var wg sync.WaitGroup
	var boundOK int32
	for i := 0; i < 16; i++ {
		fp := "fp-device-" + uuidv7.New()
		wg.Add(1)
		go func(deviceFP string) {
			defer wg.Done()
			if _, bErr := svc.IssueEntitlementBundle(ctx, devUser, deviceFP, "PC", "win32"); bErr == nil {
				atomic.AddInt32(&boundOK, 1)
			}
		}(fp)
	}
	wg.Wait()
	if boundOK != 1 {
		t.Fatalf("expected MaxDevices=1 to allow exactly 1 concurrent device bind, got %d", boundOK)
	}

	// 5. RequestDigest includes SaleCachedPerM, MinChargeYuan, and DiscountRate
	baseIn := billingcontract.PreChargeInput{
		UserID:          devUser,
		RequestID:       uuidv7.New(),
		ModelKey:        "deepseek-v3",
		MediaType:       "text",
		EstimatedPrompt: 1000,
		MaxTokens:       1000,
		Snapshot: billingcontract.PriceSnapshot{
			ModelKey:       "deepseek-v3",
			MediaType:      "text",
			Unit:           "per_1m_tokens",
			SaleInputPerM:  decimal.RequireFromString("2.00"),
			SaleOutputPerM: decimal.RequireFromString("8.00"),
			SaleCachedPerM: decimal.RequireFromString("0.50"),
			MinChargeYuan:  decimal.RequireFromString("0.01"),
			DiscountRate:   decimal.RequireFromString("1.00"),
		},
	}
	dBase := billingservice.RequestDigest(baseIn)
	mutCached := baseIn
	mutCached.Snapshot.SaleCachedPerM = decimal.RequireFromString("0.10")
	mutMin := baseIn
	mutMin.Snapshot.MinChargeYuan = decimal.RequireFromString("0.05")
	mutDisc := baseIn
	mutDisc.Snapshot.DiscountRate = decimal.RequireFromString("0.85")
	if dBase == billingservice.RequestDigest(mutCached) || dBase == billingservice.RequestDigest(mutMin) || dBase == billingservice.RequestDigest(mutDisc) {
		t.Fatalf("expected RequestDigest to change when SaleCachedPerM, MinChargeYuan, or DiscountRate changes")
	}

	// 6. InvoiceNo & Remark persistence + non-UUID ListLedger safety
	invReq, err := svc.RequestInvoice(ctx, billingservice.CreateInvoiceInput{
		UserID:    userA,
		OrderNo:   ordRow.OrderNo,
		TitleType: "company",
		TitleName: "哈喽智能科技",
		TaxNo:     "91310000MA1FL8888X",
		Email:     "finance@halocanvas.com",
	})
	if err != nil {
		t.Fatalf("RequestInvoice: %v", err)
	}
	issuedInv, err := svc.IssueInvoiceAdminWithDetails(ctx, adminID, invReq.ID, "INV-20261228-0001", "数电专票已开具", "")
	if err != nil || issuedInv.InvoiceNo != "INV-20261228-0001" || issuedInv.Remark != "数电专票已开具" {
		t.Fatalf("expected InvoiceNo and Remark persisted, got %+v err=%v", issuedInv, err)
	}
	if rows, err := svc.ListLedger(ctx, "13899990000-not-a-uuid", 50); err != nil || len(rows) != 0 {
		t.Fatalf("expected non-UUID ListLedger lookup without matching user to return 0 rows cleanly, got len=%d err=%v", len(rows), err)
	}
}
