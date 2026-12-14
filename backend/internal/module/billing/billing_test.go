package billing

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/shopspring/decimal"
)

func newTestBillingService(t *testing.T, initialNow time.Time) (*Service, *time.Time) {
	t.Helper()
	signer, err := crypto.NewEntitlementSignerFromHexSeed("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210")
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	clock := initialNow
	svc := NewService(signer)
	svc.SetClockForTest(func() time.Time { return clock })
	return svc, &clock
}

func TestQuarterlyToYearlySegmentedUpgradeMatchesGolden(t *testing.T) {
	goldenPath := filepath.Clean("../../../../contracts/golden/upgrade-quote.golden.json")
	raw, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden upgrade quote: %v", err)
	}
	var golden UpgradeQuote
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("parse golden upgrade quote: %v", err)
	}

	baseTime := time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	svc, clock := newTestBillingService(t, baseTime)
	ctx := context.Background()
	userID := "user_quarterly_01"

	// 1. User buys ¥129.00 quarterly plan (3 cycles x ¥15.00/30d).
	ord, err := svc.CreateOrder(ctx, userID, "subscription", "quarterly", "v1.0")
	if err != nil {
		t.Fatalf("create quarterly order: %v", err)
	}
	if _, err := svc.ConfirmOrderPaid(ctx, ord.OrderNo, "wechat", "wx_001"); err != nil {
		t.Fatalf("pay quarterly order: %v", err)
	}

	// 2. Same-tier renewal while active MUST be blocked (no scheduled stacking!).
	if _, err := svc.CreateOrder(ctx, userID, "subscription", "quarterly", "v1.0"); err == nil {
		t.Fatalf("expected SUBSCRIPTION_ALREADY_ACTIVE error on same-tier purchase")
	}

	// 3. Within week 1 (2026-12-07T06:00:00Z), user spends all ¥15.00 of cycle 1.
	*clock = time.Date(2026, 12, 7, 6, 0, 0, 0, time.UTC)
	if _, err := svc.HoldBalanceForTask(ctx, userID, "task_spend_all_m1", decimal.RequireFromString("15.00")); err != nil {
		t.Fatalf("hold cycle 1 balance: %v", err)
	}
	_ = svc.CaptureTaskHold(ctx, "task_spend_all_m1")

	// 4. Quote upgrade to Studio Yearly (¥499.00):
	// Cycle 1 residual = 0, BUT unissued cycles 2 & 3 (2 * ¥43.00 = ¥86.00) MUST be preserved 100%!
	quote, err := svc.QuoteUpgrade(ctx, userID, "yearly")
	if err != nil {
		t.Fatalf("quote upgrade: %v", err)
	}
	if quote.OriginalYuan != golden.OriginalYuan ||
		quote.ProratedCreditYuan != golden.ProratedCreditYuan ||
		quote.PayableYuan != golden.PayableYuan ||
		quote.UnissuedFullCycles != golden.UnissuedFullCycles ||
		quote.ImmediateGrantYuan != golden.ImmediateGrantYuan {
		t.Fatalf("quote mismatch against golden fixture:\ngot:  %+v\nwant: %+v", quote, golden)
	}
}

func TestSingleWalletNonExpiringUpgradeIsolationAndTokenPartialCapture(t *testing.T) {
	baseTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	svc, clock := newTestBillingService(t, baseTime)
	ctx := context.Background()
	userID := "user_single_wallet_test"

	// 1. User buys Pro Monthly (¥49.00, ¥10.00 grant) AND a ¥10.00 topup pack -> single wallet has ¥20.00.
	ordSub, _ := svc.CreateOrder(ctx, userID, "subscription", "monthly", "v1.0")
	_, _ = svc.ConfirmOrderPaid(ctx, ordSub.OrderNo, "alipay", "ali_1")
	ordPack, _ := svc.CreateOrder(ctx, userID, "credit_pack", "pack_1000", "v1.0")
	_, _ = svc.ConfirmOrderPaid(ctx, ordPack.OrderNo, "alipay", "ali_2")

	// 2. User freezes ¥12.00 in an in-flight task (consumes ¥10.00 current sub cycle portion + ¥2.00 topup portion).
	hold, err := svc.HoldBalanceForTask(ctx, userID, "task_inflight_1", decimal.RequireFromString("12.00"))
	if err != nil || !hold.AmountYuan.Equal(decimal.RequireFromString("12")) {
		t.Fatalf("hold 12.00: %v hold=%+v", err, hold)
	}

	// 3. While all ¥10.00 monthly grant is frozen, user upgrades to Lifetime License (early-bird ¥888.00):
	// Prorated credit MUST be 0.00, lifetime expires_at MUST be nil, and immediate grant is ¥50.00.
	quote, err := svc.QuoteUpgrade(ctx, userID, "lifetime")
	if err != nil {
		t.Fatalf("quote lifetime: %v", err)
	}
	if quote.ProratedCreditYuan != "0.00" || quote.OriginalYuan != "888.00" || quote.NewExpiresAt != nil || quote.ImmediateGrantYuan != "50.00" {
		t.Fatalf("unexpected lifetime quote: %+v", quote)
	}
	ordLife, err := svc.CreateOrder(ctx, userID, "subscription_upgrade", "lifetime", "v1.0")
	if err != nil {
		t.Fatalf("create lifetime order: %v", err)
	}
	_, _ = svc.ConfirmOrderPaid(ctx, ordLife.OrderNo, "wechat", "wx_life")

	// 4. Pre-upgrade task fails and calls ReleaseTaskHold:
	// Old monthly ¥10.00 grant portion is written off (no exploit leak), while user's ¥2.00 topup portion returns!
	// Total wallet = remaining ¥8.00 topup + ¥50.00 lifetime welcome + ¥2.00 refunded topup = ¥60.00!
	if err := svc.ReleaseTaskHold(ctx, "task_inflight_1", "upstream_timeout"); err != nil {
		t.Fatalf("release hold: %v", err)
	}
	sub, wallet, _, _ := svc.GetUserSnapshot(ctx, userID)
	if sub == nil || sub.PlanCode != "lifetime" || sub.ExpiresAt != nil || sub.NextGrantAt != nil {
		t.Fatalf("expected lifetime sub with nil ExpiresAt and nil NextGrantAt (finite grant), got %+v", sub)
	}
	if !wallet.AvailableYuan.Equal(decimal.RequireFromString("60.00")) {
		t.Fatalf("expected AvailableYuan=60.00, got %s", wallet.AvailableYuan.String())
	}

	// 5. Token partial capture test: pre-hold ¥0.020000 for LLM chat, settle actual token usage ¥0.007400 -> ¥0.012600 refunded!
	if _, err := svc.HoldBalanceForTask(ctx, userID, "chat_token_1", decimal.RequireFromString("0.02")); err != nil {
		t.Fatalf("hold token reserve: %v", err)
	}
	if err := svc.CaptureTaskHold(ctx, "chat_token_1", decimal.RequireFromString("0.0074")); err != nil {
		t.Fatalf("capture actual token usage: %v", err)
	}
	_, walletAfterChat, _, _ := svc.GetUserSnapshot(ctx, userID)
	if !walletAfterChat.AvailableYuan.Equal(decimal.RequireFromString("59.9926")) || !walletAfterChat.FrozenYuan.IsZero() {
		t.Fatalf("expected AvailableYuan=59.9926 FrozenYuan=0 after partial token capture, got %+v", walletAfterChat)
	}

	// 6. Advance clock 400 days: single-bucket granted balance NEVER expires, AND lifetime never mints extra balance perpetually!
	*clock = baseTime.Add(400 * 24 * time.Hour)
	bundle, err := svc.IssueEntitlement(ctx, userID, "fp_pc_1", "Workstation-1", "win32")
	if err != nil {
		t.Fatalf("issue entitlement after 400d: %v", err)
	}
	if bundle.Claims.PlanCode != "lifetime" || !bundle.Wallet.AvailableYuan.Equal(decimal.RequireFromString("59.9926")) {
		t.Fatalf("expected lifetime active with non-expiring single wallet balance 59.9926, got %+v", bundle.Wallet)
	}
}

func TestHardwareTrialLockAndDeviceRebindLimit(t *testing.T) {
	svc, _ := newTestBillingService(t, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	ctx := context.Background()

	if _, err := svc.ClaimDeviceTrial(ctx, "user_A", "fp_same_hardware", "1.2.3.4"); err != nil {
		t.Fatalf("first trial claim should succeed: %v", err)
	}
	if _, err := svc.ClaimDeviceTrial(ctx, "user_B", "fp_same_hardware", "1.2.3.4"); err == nil {
		t.Fatalf("expected TRIAL_ALREADY_CLAIMED on same device fingerprint")
	} else if appErr, ok := err.(*errs.AppError); !ok || appErr.Code != errs.CodeTrialAlreadyClaimed {
		t.Fatalf("expected CodeTrialAlreadyClaimed, got %v", err)
	}

	if _, err := svc.IssueEntitlement(ctx, "user_A", "fp_same_hardware", "PC1", "win32"); err != nil {
		t.Fatalf("bind PC1: %v", err)
	}
	if _, err := svc.IssueEntitlement(ctx, "user_A", "fp_second_pc", "PC2", "win32"); err == nil {
		t.Fatalf("expected DEVICE_LIMIT_REACHED on PC2")
	}
	if _, err := svc.RebindDevice(ctx, "user_A", "fp_same_hardware", "fp_second_pc", "PC2", "win32"); err == nil {
		t.Fatalf("expected DEVICE_REBIND_EXHAUSTED on trial plan")
	}
	if _, err := svc.RedeemCode(ctx, "user_A", "HALO-INVALID-KEY", "1.2.3.4"); err == nil {
		t.Fatalf("expected invalid redeem code to fail")
	} else if appErr, ok := err.(*errs.AppError); !ok || appErr.Code != errs.CodeRedeemCodeInvalid {
		t.Fatalf("expected CodeRedeemCodeInvalid (not BAD_REQUEST), got %v", err)
	}
}

func TestSweepMaintenanceOrphanHoldReleaseAndRollingGrants(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	svc, clock := newTestBillingService(t, base)
	ctx := context.Background()
	userID := "13900001111"

	ord, err := svc.CreateOrder(ctx, userID, "subscription", "quarterly", "v1.0")
	if err != nil {
		t.Fatalf("create quarterly order: %v", err)
	}
	if _, err := svc.ConfirmOrderPaid(ctx, ord.OrderNo, "wechat_native", "wx_tx_01"); err != nil {
		t.Fatalf("confirm paid: %v", err)
	}

	// Freeze ¥3.50 for a video task that subsequently hangs
	if _, err := svc.HoldBalanceForTask(ctx, userID, "hung_video_task_1", decimal.RequireFromString("3.50")); err != nil {
		t.Fatalf("hold balance: %v", err)
	}

	// Advance 35 minutes -> orphan hold (>30m) must auto-release back to AvailableYuan=15.00, FrozenYuan=0
	*clock = base.Add(35 * time.Minute)
	released, _ := svc.SweepMaintenance(ctx, 30*time.Minute)
	if len(released) != 1 || released[0] != "hung_video_task_1" {
		t.Fatalf("expected hung_video_task_1 released, got %v", released)
	}
	_, wAfterRelease, _, _ := svc.GetUserSnapshot(ctx, userID)
	if !wAfterRelease.AvailableYuan.Equal(decimal.RequireFromString("15.00")) || !wAfterRelease.FrozenYuan.IsZero() {
		t.Fatalf("expected Available=15.00 Frozen=0 after orphan sweep, got %+v", wAfterRelease)
	}

	// Advance 31 days -> background SweepMaintenance proactively grants cycle #2 (+¥15.00 -> ¥30.00) even without IssueEntitlement
	*clock = base.Add(31 * 24 * time.Hour)
	_, advanced := svc.SweepMaintenance(ctx, 30*time.Minute)
	if advanced != 1 {
		t.Fatalf("expected 1 subscriber advanced, got %d", advanced)
	}
	sub, wCycle2, _, _ := svc.GetUserSnapshot(ctx, userID)
	if sub == nil || sub.GrantedCycles != 2 || !wCycle2.AvailableYuan.Equal(decimal.RequireFromString("30.00")) {
		t.Fatalf("expected cycle 2 granted (Available=30.00), sub=%+v wallet=%+v", sub, wCycle2)
	}
}
