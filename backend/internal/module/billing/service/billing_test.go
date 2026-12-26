package service_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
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

func newTestBillingService(t *testing.T, now time.Time) (*billingservice.Service, *billingmodel.Store) {
	t.Helper()
	st := billingmodel.NewStore(database.NewMemory())
	svc, err := billingservice.New(billingservice.Deps{
		Store: st,
		Cfg: config.Config{
			EntitlementEd25519Hex: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
		},
		Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("billingservice.New: %v", err)
	}
	return svc, st
}

func TestUpgradeQuoteMatchesGoldenContract(t *testing.T) {
	now, _ := time.Parse(time.RFC3339, "2026-12-07T06:00:00Z")
	cycleStart := now.Add(-15 * 24 * time.Hour)
	cycleEnd := now.Add(15 * 24 * time.Hour)

	sub := billingservice.Subscription{
		ID:                    uuidv7.New(),
		UserID:                uuidv7.New(),
		PlanCode:              "quarterly",
		TierLevel:             30,
		PaidAmountYuan:        decimal.NewFromInt(129),
		Status:                "active",
		StartedAt:             cycleStart,
		MaxGrantCycles:        3,
		GrantedCycles:         1,
		TotalGrantedYuan:      decimal.NewFromInt(15),
		CurrentCycleGrantYuan: decimal.NewFromInt(15),
	}
	toPlan := billingservice.Plan{
		Code:             "yearly",
		TierLevel:        40,
		DurationUnit:     billingservice.DurationDay,
		DurationValue:    365,
		IsPurchasable:    true,
		IsActive:         true,
		PriceYuan:        decimal.NewFromInt(499),
		InitialGrantYuan: decimal.Zero,
		CycleGrantYuan:   decimal.NewFromInt(25),
		GrantCyclesLimit: 12,
	}

	// currentCycleUnfrozenGrantYuan = 0 -> current_cycle_ratio = min(0.5000, 0.0000) = 0.0000
	quote, err := billingservice.CalculateUpgradeQuote(sub, toPlan, cycleStart, cycleEnd, now, decimal.Zero)
	if err != nil {
		t.Fatalf("CalculateUpgradeQuote: %v", err)
	}

	goldenPath := filepath.Join("..", "..", "..", "..", "..", "contracts", "golden", "upgrade-quote.golden.json")
	rawGolden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden fixture: %v", err)
	}
	var expected billingservice.UpgradeQuote
	if err := json.Unmarshal(rawGolden, &expected); err != nil {
		t.Fatalf("parse golden fixture: %v", err)
	}

	gotBytes, _ := json.Marshal(quote)
	expBytes, _ := json.Marshal(&expected)
	if string(gotBytes) != string(expBytes) {
		t.Fatalf("golden mismatch:\ngot:  %s\nwant: %s", string(gotBytes), string(expBytes))
	}
}

func TestThreePhaseMeteringCachedTokensAndLedgerReconcile(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	svc, _ := newTestBillingService(t, now)
	userID := uuidv7.New()

	// 1. Welcome grant: ¥10.00
	created, err := svc.GrantWelcomeOnce(ctx, userID, decimal.NewFromInt(10))
	if err != nil || !created {
		t.Fatalf("GrantWelcomeOnce: created=%v err=%v", created, err)
	}
	// Duplicate call must be idempotent
	dup, err := svc.GrantWelcomeOnce(ctx, userID, decimal.NewFromInt(10))
	if err != nil || dup {
		t.Fatalf("expected duplicate GrantWelcomeOnce to be no-op, got dup=%v err=%v", dup, err)
	}

	// 2. PreCharge with token pricing + cached token pricing + 0.85 member discount
	snap := billingcontract.PriceSnapshot{
		ModelKey:       "deepseek-v3",
		MediaType:      "text",
		Unit:           "per_1m_tokens",
		CostInputPerM:  decimal.RequireFromString("2.00"),
		CostOutputPerM: decimal.RequireFromString("8.00"),
		CostCachedPerM: decimal.RequireFromString("0.50"),
		SaleInputPerM:  decimal.RequireFromString("4.00"),
		SaleOutputPerM: decimal.RequireFromString("16.00"),
		SaleCachedPerM: decimal.RequireFromString("1.00"),
		DiscountRate:   decimal.RequireFromString("0.85"),
		MaxOutputCap:   8192,
	}
	reqID := uuidv7.New()
	in := billingcontract.PreChargeInput{
		UserID:          userID,
		RequestID:       reqID,
		ModelKey:        "deepseek-v3",
		MediaType:       "text",
		EstimatedPrompt: 10_000,
		MaxTokens:       4096,
		Snapshot:        snap,
	}
	hold, err := svc.PreCharge(ctx, in)
	if err != nil {
		t.Fatalf("PreCharge: %v", err)
	}
	if !uuidv7.IsValid(hold.HoldID) {
		t.Fatalf("expected UUIDv7 hold_id, got %s", hold.HoldID)
	}
	if !hold.ReservedYuan.IsPositive() || hold.ClampedMaxTokens != 4096 {
		t.Fatalf("unexpected hold receipt: %+v", hold)
	}

	// Idempotent duplicate PreCharge returns identical HoldID
	dupHold, err := svc.PreCharge(ctx, in)
	if err != nil || dupHold.HoldID != hold.HoldID {
		t.Fatalf("expected idempotent PreCharge, got %+v err=%v", dupHold, err)
	}

	// Conflicting PreCharge with same RequestID but different MaxTokens returns HOLD_CONFLICT
	conflictIn := in
	conflictIn.MaxTokens = 2048
	if _, err := svc.PreCharge(ctx, conflictIn); err == nil {
		t.Fatalf("expected HOLD_CONFLICT on mutated request_key")
	} else {
		var appErr *errs.AppError
		if !errors.As(err, &appErr) || appErr.Code != errs.CodeHoldConflict {
			t.Fatalf("expected HOLD_CONFLICT, got %v", err)
		}
	}

	// 3. BeginDispatch rejects wrong user/model and succeeds once for true owner
	if err := svc.BeginDispatch(ctx, billingcontract.Dispatch{
		HoldID:   hold.HoldID,
		UserID:   uuidv7.New(),
		ModelKey: "deepseek-v3",
	}); err == nil {
		t.Fatalf("expected DISPATCH_FORBIDDEN for mismatched user")
	}
	if err := svc.BeginDispatch(ctx, billingcontract.Dispatch{
		HoldID:     hold.HoldID,
		UserID:     userID,
		ModelKey:   "deepseek-v3",
		ClientKind: "desktop",
	}); err != nil {
		t.Fatalf("BeginDispatch: %v", err)
	}
	// Second dispatch claim on same hold must be rejected
	if err := svc.BeginDispatch(ctx, billingcontract.Dispatch{
		HoldID:   hold.HoldID,
		UserID:   userID,
		ModelKey: "deepseek-v3",
	}); err == nil {
		t.Fatalf("expected second BeginDispatch to fail")
	}

	// 4. Settle with 100,000 prompt tokens (of which 80,000 hit cache!) + 20,000 output tokens
	// Cost = ((20000 * 2.0) + (80000 * 0.5) + (20000 * 8.0)) / 1,000,000 = (40000 + 40000 + 160000)/1e6 = 0.240000
	// Sale = (((20000 * 4.0) + (80000 * 1.0) + (20000 * 16.0)) / 1,000,000) * 0.85 = 0.48 * 0.85 = 0.408000
	receipt, err := svc.Settle(ctx, billingcontract.SettleInput{
		HoldID:           hold.HoldID,
		UpstreamID:       "chatcmpl-123",
		PromptTokens:     100_000,
		CompletionTokens: 20_000,
		CachedTokens:     80_000,
	})
	if err != nil {
		t.Fatalf("Settle: %v", err)
	}
	if receipt.BillingState != "settled" {
		t.Fatalf("expected settled state, got %s", receipt.BillingState)
	}
	if !receipt.CostYuan.Equal(decimal.RequireFromString("0.24")) {
		t.Fatalf("expected cost 0.240000, got %s", receipt.CostYuan.StringFixed(6))
	}
	if !receipt.SettledYuan.Equal(decimal.RequireFromString("0.408")) {
		t.Fatalf("expected settled 0.408000, got %s", receipt.SettledYuan.StringFixed(6))
	}

	w, err := svc.GetWallet(ctx, userID)
	if err != nil {
		t.Fatalf("GetWallet: %v", err)
	}
	if !w.Frozen.IsZero() {
		t.Fatalf("expected frozen=0 after settle, got %s", w.Frozen.StringFixed(6))
	}
	if !w.Balance.Equal(decimal.RequireFromString("9.592")) {
		t.Fatalf("expected balance=9.592000, got %s", w.Balance.StringFixed(6))
	}

	// 5. Missing usage must enter pending_usage (never guess charges!) and retain frozen amount
	hold2, err := svc.PreCharge(ctx, billingcontract.PreChargeInput{
		UserID:          userID,
		RequestID:       uuidv7.New(),
		ModelKey:        "deepseek-v3",
		MediaType:       "text",
		EstimatedPrompt: 5_000,
		MaxTokens:       1024,
		Snapshot:        snap,
	})
	if err != nil {
		t.Fatalf("PreCharge 2: %v", err)
	}
	_ = svc.BeginDispatch(ctx, billingcontract.Dispatch{HoldID: hold2.HoldID, UserID: userID, ModelKey: "deepseek-v3"})
	pendingRec, err := svc.Settle(ctx, billingcontract.SettleInput{
		HoldID:       hold2.HoldID,
		UsageMissing: true,
	})
	if err != nil || pendingRec.BillingState != "pending_usage" || !pendingRec.SettledYuan.IsZero() {
		t.Fatalf("expected pending_usage with zero charge, got %+v err=%v", pendingRec, err)
	}

	// 6. Refund first hold and run full Reconcile verification!
	if err := svc.RefundHold(ctx, uuidv7.New(), hold.HoldID, "admin task refund"); err != nil {
		t.Fatalf("RefundHold: %v", err)
	}

	report, err := svc.Reconcile(ctx)
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if report.IssueCount != 0 || report.CheckedWallets != 1 || report.OKWallets != 1 {
		t.Fatalf("expected 0 reconcile issues, got %+v", report)
	}
}

func TestDynamicMaxTokensClampingWhenBalanceLow(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	svc, _ := newTestBillingService(t, now)
	userID := uuidv7.New()

	// Wallet has only ¥0.05
	_, _ = svc.GrantWelcomeOnce(ctx, userID, decimal.RequireFromString("0.05"))

	snap := billingcontract.PriceSnapshot{
		ModelKey:       "gpt-4o",
		MediaType:      "text",
		Unit:           "per_1m_tokens",
		CostInputPerM:  decimal.RequireFromString("10.00"),
		CostOutputPerM: decimal.RequireFromString("40.00"),
		SaleInputPerM:  decimal.RequireFromString("10.00"),
		SaleOutputPerM: decimal.RequireFromString("40.00"),
		DiscountRate:   decimal.NewFromInt(1),
		MaxOutputCap:   8192,
	}
	// Prompt = 1000 tokens -> costs ¥0.01; remaining ¥0.04 at ¥40/1M allows at most 1000 output tokens (clamped down from 4096!)
	hold, err := svc.PreCharge(ctx, billingcontract.PreChargeInput{
		UserID:          userID,
		RequestID:       uuidv7.New(),
		ModelKey:        "gpt-4o",
		MediaType:       "text",
		EstimatedPrompt: 1000,
		MaxTokens:       4096,
		Snapshot:        snap,
	})
	if err != nil {
		t.Fatalf("PreCharge clamping: %v", err)
	}
	if hold.ClampedMaxTokens != 1000 {
		t.Fatalf("expected ClampedMaxTokens=1000, got %d", hold.ClampedMaxTokens)
	}
}

func TestAlipayWebPayEndToEndCashierReturnAndAmountGuard(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 30, 0, 0, time.UTC)

	appPriv, _ := rsa.GenerateKey(rand.Reader, 2048)
	aliPlatPriv, _ := rsa.GenerateKey(rand.Reader, 2048)
	appPrivRawB64 := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(appPriv))
	aliPubDER, _ := x509.MarshalPKIXPublicKey(&aliPlatPriv.PublicKey)
	aliPubRawB64 := base64.StdEncoding.EncodeToString(aliPubDER)

	var upstreamPaid atomic.Bool
	aliSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch r.Form.Get("method") {
		case "alipay.trade.query":
			if upstreamPaid.Load() {
				_, _ = w.Write([]byte(`{"alipay_trade_query_response":{"code":"10000","trade_status":"TRADE_SUCCESS","trade_no":"202612262200148899","total_amount":"49.00"}}`))
			} else {
				_, _ = w.Write([]byte(`{"alipay_trade_query_response":{"code":"10000","trade_status":"WAIT_BUYER_PAY","trade_no":"202612262200148899","total_amount":"49.00"}}`))
			}
		case "alipay.trade.close":
			_, _ = w.Write([]byte(`{"alipay_trade_close_response":{"code":"40004","sub_code":"ACQ.TRADE_NOT_EXIST","msg":"Business Failed"}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer aliSrv.Close()

	cfg := config.Config{
		AppBaseURL:            "https://halo.etvec.cn",
		EntitlementEd25519Hex: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
		Alipay: config.AlipayConfig{
			AppID:              "2021007134606376",
			PrivateKeyPEM:      appPrivRawB64,
			AlipayPublicKeyPEM: aliPubRawB64,
			NotifyURL:          "https://halo.etvec.cn/api/v1/webhooks/payment/alipay",
			ReturnURL:          "https://halo.etvec.cn/api/v1/billing/alipay/return",
			GatewayURL:         aliSrv.URL,
			ProductMode:        payment.AlipayProductModePage,
			AppBaseURL:         "https://halo.etvec.cn",
			CashierSignSecret:  "e2e-cashier-secret",
		},
	}

	st := billingmodel.NewStore(database.NewMemory())
	svc, err := billingservice.New(billingservice.Deps{
		Store: st,
		Cfg:   cfg,
		Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("billingservice.New: %v", err)
	}

	userID := uuidv7.New()
	checkout, err := svc.CreateOrder(ctx, billingservice.CreateOrderInput{
		UserID:     userID,
		OrderType:  "subscription",
		TargetCode: "monthly",
		PayChannel: payment.ChannelAlipayQR,
		TosVersion: "v1.0",
	})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if !strings.HasPrefix(checkout.Order.CodeURL, "https://halo.etvec.cn/api/v1/billing/alipay/cashier/"+checkout.Order.OrderNo+"?sig=") {
		t.Fatalf("expected signed page cashier URL, got %s", checkout.Order.CodeURL)
	}
	u, _ := url.Parse(checkout.Order.CodeURL)
	sig := u.Query().Get("sig")

	// 1. Tampered sig must fail closed
	if _, _, _, err := svc.RenderAlipayCashierHTML(ctx, checkout.Order.OrderNo, sig+"bad"); err == nil {
		t.Fatalf("expected tampered cashier sig to fail")
	}

	// 2. Valid sig renders FAST_INSTANT_TRADE_PAY HTML form
	state, formHTML, _, err := svc.RenderAlipayCashierHTML(ctx, checkout.Order.OrderNo, sig)
	if err != nil || state != "pending" || !strings.Contains(formHTML, "FAST_INSTANT_TRADE_PAY") {
		t.Fatalf("expected pending FAST_INSTANT_TRADE_PAY form, got state=%s err=%v", state, err)
	}

	// 3. Neutral return_url before upstream payment must NOT mark order paid
	unpaidOrd, err := svc.SyncAlipayReturnOrder(ctx, checkout.Order.OrderNo)
	if err != nil || unpaidOrd.Status != "pending" {
		t.Fatalf("expected return_url before payment to remain pending, got %+v err=%v", unpaidOrd, err)
	}

	// 4. Forged amount (0.01 vs 49.00) in signed Alipay webhook must be rejected
	signWebhook := func(fields map[string]string) url.Values {
		keys := make([]string, 0, len(fields))
		for k, v := range fields {
			if v != "" {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		var b strings.Builder
		for i, k := range keys {
			if i > 0 {
				b.WriteByte('&')
			}
			b.WriteString(k + "=" + fields[k])
		}
		digest := sha256.Sum256([]byte(b.String()))
		sigBytes, _ := rsa.SignPKCS1v15(rand.Reader, aliPlatPriv, crypto.SHA256, digest[:])
		out := url.Values{}
		for k, v := range fields {
			out.Set(k, v)
		}
		out.Set("sign_type", "RSA2")
		out.Set("sign", base64.StdEncoding.EncodeToString(sigBytes))
		return out
	}

	underpaidVals := signWebhook(map[string]string{
		"app_id":       "2021007134606376",
		"out_trade_no": checkout.Order.OrderNo,
		"trade_no":     "202612262200148899",
		"total_amount": "0.01",
		"trade_status": "TRADE_SUCCESS",
	})
	if err := svc.HandleAlipayWebhook(ctx, underpaidVals); err == nil {
		t.Fatalf("expected underpaid webhook total_amount mismatch to be rejected")
	}

	// 5. Upstream payment succeeds -> SyncAlipayReturnOrder confirms paid & grants monthly membership + credits
	upstreamPaid.Store(true)
	paidOrd, err := svc.SyncAlipayReturnOrder(ctx, checkout.Order.OrderNo)
	if err != nil || paidOrd.Status != "paid" {
		t.Fatalf("expected SyncAlipayReturnOrder to confirm paid after upstream TRADE_SUCCESS, got %+v err=%v", paidOrd, err)
	}
	ent, err := svc.GetActiveEntitlement(ctx, userID)
	if err != nil || ent.PlanCode != "monthly" || ent.TierLevel != 20 {
		t.Fatalf("expected active monthly subscription after payment, got %+v err=%v", ent, err)
	}
	rep, err := svc.Reconcile(ctx)
	if err != nil || rep.IssueCount != 0 {
		t.Fatalf("expected 0 wallet reconcile issues, got %+v err=%v", rep, err)
	}
}
