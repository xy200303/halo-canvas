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
	// Load contracts/golden/upgrade-quote.golden.json to guard cross-platform contract parity.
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

	// 1. User buys ¥129 quarterly plan (3 cycles x 1,500 credits/30d).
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

	// 3. Within week 1 (2026-12-07T06:00:00Z), user spends all 1,500 credits of cycle 1.
	*clock = time.Date(2026, 12, 7, 6, 0, 0, 0, time.UTC)
	if _, err := svc.HoldCreditsForTask(ctx, userID, "task_spend_all_m1", 1500); err != nil {
		t.Fatalf("hold cycle 1 credits: %v", err)
	}
	_ = svc.CaptureTaskHold(ctx, "task_spend_all_m1")

	// 4. Quote upgrade to Studio Yearly (¥499):
	// Cycle 1 residual = 0, BUT unissued cycles 2 & 3 (2 * ¥43 = ¥86 = 8600 fen) MUST be preserved 100%!
	quote, err := svc.QuoteUpgrade(ctx, userID, "yearly")
	if err != nil {
		t.Fatalf("quote upgrade: %v", err)
	}
	if quote.OriginalFen != golden.OriginalFen ||
		quote.ProratedCreditFen != golden.ProratedCreditFen ||
		quote.PayableFen != golden.PayableFen ||
		quote.UnissuedFullCycles != golden.UnissuedFullCycles ||
		quote.ImmediateGrantCredits != golden.ImmediateGrantCredits {
		t.Fatalf("quote mismatch against golden fixture:\ngot:  %+v\nwant: %+v", quote, golden)
	}
}

func TestFrozenHoldUpgradeIsolationAndLifetimeFiniteCredits(t *testing.T) {
	baseTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	svc, clock := newTestBillingService(t, baseTime)
	ctx := context.Background()
	userID := "user_upgrade_exploit_test"

	// 1. User buys Pro Monthly (¥49, 1000 grant credits) AND a permanent 1000 topup pack.
	ordSub, _ := svc.CreateOrder(ctx, userID, "subscription", "monthly", "v1.0")
	_, _ = svc.ConfirmOrderPaid(ctx, ordSub.OrderNo, "alipay", "ali_1")
	ordPack, _ := svc.CreateOrder(ctx, userID, "credit_pack", "pack_1000", "v1.0")
	_, _ = svc.ConfirmOrderPaid(ctx, ordPack.OrderNo, "alipay", "ali_2")

	// 2. User freezes 1200 credits in an in-flight task: FIFO MUST take 1000 monthly grant first + 200 permanent topup!
	hold, err := svc.HoldCreditsForTask(ctx, userID, "task_inflight_1", 1200)
	if err != nil {
		t.Fatalf("hold 1200: %v", err)
	}
	if hold.GrantAmount != 1000 || hold.TopupAmount != 200 {
		t.Fatalf("FIFO violation: expected grant=1000 topup=200, got grant=%d topup=%d", hold.GrantAmount, hold.TopupAmount)
	}

	// 3. While all 1000 monthly grant credits are frozen, user upgrades to Lifetime License (early-bird ¥888):
	// Prorated credit MUST be 0 (frozen credits excluded from cash discount) AND lifetime expires_at MUST be nil,
	// while grant_cycles_limit = 0 ensures credits are NEVER granted perpetually!
	quote, err := svc.QuoteUpgrade(ctx, userID, "lifetime")
	if err != nil {
		t.Fatalf("quote lifetime: %v", err)
	}
	if quote.ProratedCreditFen != 0 || quote.OriginalFen != 88800 || quote.NewExpiresAt != nil || quote.ImmediateGrantCredits != 5000 {
		t.Fatalf("unexpected lifetime quote: %+v", quote)
	}
	ordLife, err := svc.CreateOrder(ctx, userID, "subscription_upgrade", "lifetime", "v1.0")
	if err != nil {
		t.Fatalf("create lifetime order: %v", err)
	}
	_, _ = svc.ConfirmOrderPaid(ctx, ordLife.OrderNo, "wechat", "wx_life")

	// 4. Now the pre-upgrade task fails and calls ReleaseTaskHold:
	// Old monthly 1000 grant MUST NOT leak into the new lifetime wallet (written off as expired_release),
	// whereas the 200 permanent topup credits MUST be refunded!
	if err := svc.ReleaseTaskHold(ctx, "task_inflight_1", "upstream_timeout"); err != nil {
		t.Fatalf("release hold: %v", err)
	}
	sub, wallet, _, _ := svc.GetUserSnapshot(ctx, userID)
	if sub == nil || sub.PlanCode != "lifetime" || sub.ExpiresAt != nil || sub.NextGrantAt != nil {
		t.Fatalf("expected lifetime sub with nil ExpiresAt and nil NextGrantAt (finite grant), got %+v", sub)
	}
	if wallet.GrantAvailable != 5000 {
		t.Fatalf("exploit leak! expected GrantAvailable=5000 (only lifetime welcome gift), got %d", wallet.GrantAvailable)
	}
	if wallet.TopupAvailable != 1000 {
		t.Fatalf("expected TopupAvailable restored to 1000, got %d", wallet.TopupAvailable)
	}

	// 5. Advance clock 400 days: lifetime entitlement stays active forever, NO extra credits are ever minted,
	// and device rebind quota refreshes annually!
	*clock = baseTime.Add(400 * 24 * time.Hour)
	bundle, err := svc.IssueEntitlement(ctx, userID, "fp_pc_1", "Workstation-1", "win32")
	if err != nil {
		t.Fatalf("issue entitlement after 400d: %v", err)
	}
	if bundle.Claims.PlanCode != "lifetime" || bundle.Wallet.GrantAvailable != 0 {
		// 5000 welcome credits had 180-day finite validity, so after 400d GrantAvailable is 0 while TopupAvailable stays 1000!
		t.Fatalf("expected lifetime active with expired 180d welcome gift (0) and 1000 permanent topup, got %+v", bundle.Wallet)
	}
	if bundle.Wallet.TopupAvailable != 1000 {
		t.Fatalf("permanent topup must never expire, got %d", bundle.Wallet.TopupAvailable)
	}
}

func TestHardwareTrialLockAndDeviceRebindLimit(t *testing.T) {
	svc, _ := newTestBillingService(t, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	ctx := context.Background()

	// Account A claims trial on physical PC fp_same_hardware -> succeeds
	if _, err := svc.ClaimDeviceTrial(ctx, "user_A", "fp_same_hardware", "1.2.3.4"); err != nil {
		t.Fatalf("first trial claim should succeed: %v", err)
	}
	// Account B on the SAME physical PC fp_same_hardware tries to claim trial -> blocked!
	if _, err := svc.ClaimDeviceTrial(ctx, "user_B", "fp_same_hardware", "1.2.3.4"); err == nil {
		t.Fatalf("expected TRIAL_ALREADY_CLAIMED on same device fingerprint")
	} else if appErr, ok := err.(*errs.AppError); !ok || appErr.Code != errs.CodeTrialAlreadyClaimed {
		t.Fatalf("expected CodeTrialAlreadyClaimed, got %v", err)
	}

	// Trial allows max_devices=1 and max_device_rebinds=0: binding PC1 works, PC2 fails, rebind fails!
	if _, err := svc.IssueEntitlement(ctx, "user_A", "fp_same_hardware", "PC1", "win32"); err != nil {
		t.Fatalf("bind PC1: %v", err)
	}
	if _, err := svc.IssueEntitlement(ctx, "user_A", "fp_second_pc", "PC2", "win32"); err == nil {
		t.Fatalf("expected DEVICE_LIMIT_REACHED on PC2")
	}
	if _, err := svc.RebindDevice(ctx, "user_A", "fp_same_hardware", "fp_second_pc", "PC2", "win32"); err == nil {
		t.Fatalf("expected DEVICE_REBIND_EXHAUSTED on trial plan")
	}
}
