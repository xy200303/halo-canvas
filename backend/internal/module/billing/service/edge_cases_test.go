package service_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	billingcontract "halo-canvas/internal/module/billing/contract"
	billingmodel "halo-canvas/internal/module/billing/model"
	billingservice "halo-canvas/internal/module/billing/service"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

func TestConcurrentWalletDrainNeverOverdrafts(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	svc, _ := newTestBillingService(t, now)
	userID := uuidv7.New()

	// Wallet balance = ¥1.00; each video call costs ¥0.30 -> at most 3 of 20 concurrent calls may reserve!
	_, err := svc.GrantWelcomeOnce(ctx, userID, decimal.RequireFromString("1.00"))
	if err != nil {
		t.Fatalf("GrantWelcomeOnce: %v", err)
	}

	snap := billingcontract.PriceSnapshot{
		ModelKey:     "kling-v2.5-pro",
		MediaType:    "video",
		Unit:         "per_call",
		CostUnit:     decimal.RequireFromString("0.15"),
		SaleUnit:     decimal.RequireFromString("0.30"),
		DiscountRate: decimal.NewFromInt(1),
	}

	var (
		wg       sync.WaitGroup
		holdsMu  sync.Mutex
		reserved []string
		rejected int32
	)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h, pErr := svc.PreCharge(ctx, billingcontract.PreChargeInput{
				UserID:    userID,
				RequestID: uuidv7.New(),
				ModelKey:  "kling-v2.5-pro",
				MediaType: "video",
				Units:     decimal.NewFromInt(1),
				Snapshot:  snap,
			})
			if pErr != nil {
				atomic.AddInt32(&rejected, 1)
				return
			}
			holdsMu.Lock()
			reserved = append(reserved, h.HoldID)
			holdsMu.Unlock()
		}()
	}
	wg.Wait()

	if len(reserved) != 3 || rejected != 17 {
		t.Fatalf("expected 3 reserved and 17 rejected, got reserved=%d rejected=%d", len(reserved), rejected)
	}

	wMid, _ := svc.GetWallet(ctx, userID)
	if !wMid.Frozen.Equal(decimal.RequireFromString("0.90")) || !wMid.Available.Equal(decimal.RequireFromString("0.10")) {
		t.Fatalf("expected frozen=0.90 available=0.10, got frozen=%s available=%s", wMid.Frozen, wMid.Available)
	}

	// Admin negative adjustment attempting to breach frozen (-0.20 > available 0.10) must be rejected!
	if _, err := svc.AdjustWalletAdmin(ctx, uuidv7.New(), userID, decimal.RequireFromString("-0.20"), "breach test"); err == nil {
		t.Fatalf("expected negative adjustment breaching frozen balance to fail")
	}

	// Settle 2 holds as succeeded and 1 hold as failed
	for idx, hid := range reserved {
		_ = svc.BeginDispatch(ctx, billingcontract.Dispatch{HoldID: hid, UserID: userID, ModelKey: "kling-v2.5-pro"})
		_, sErr := svc.Settle(ctx, billingcontract.SettleInput{
			HoldID:     hid,
			UsageUnits: decimal.NewFromInt(1),
			Failed:     idx == 2,
		})
		if sErr != nil {
			t.Fatalf("Settle %d: %v", idx, sErr)
		}
	}

	wEnd, _ := svc.GetWallet(ctx, userID)
	if !wEnd.Balance.Equal(decimal.RequireFromString("0.40")) || !wEnd.Frozen.IsZero() {
		t.Fatalf("expected final balance=0.40 frozen=0, got balance=%s frozen=%s", wEnd.Balance, wEnd.Frozen)
	}

	rep, err := svc.Reconcile(ctx)
	if err != nil || rep.IssueCount != 0 {
		t.Fatalf("expected 0 reconcile issues, got %+v err=%v", rep, err)
	}
}

func TestPriceMutationConflictDuplicateSettleRefundAndOverrunCap(t *testing.T) {
	ctx := context.Background()
	curNow := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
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
	_, _ = svc.GrantWelcomeOnce(ctx, userID, decimal.RequireFromString("0.05"))

	// 1. Mutating video SaleUnit (e.g. 720p ¥0.02 -> 1080p ¥0.04) with identical RequestID must return HOLD_CONFLICT
	reqKey := uuidv7.New()
	snap720 := billingcontract.PriceSnapshot{
		ModelKey: "seedance-1.5-lite", MediaType: "video", Unit: "per_call",
		CostUnit: decimal.RequireFromString("0.01"), SaleUnit: decimal.RequireFromString("0.02"),
		DiscountRate: decimal.NewFromInt(1),
	}
	h1, err := svc.PreCharge(ctx, billingcontract.PreChargeInput{
		UserID: userID, RequestID: reqKey, ModelKey: "seedance-1.5-lite", MediaType: "video",
		Units: decimal.NewFromInt(1), Snapshot: snap720,
	})
	if err != nil {
		t.Fatalf("PreCharge 720p: %v", err)
	}
	snap1080 := snap720
	snap1080.SaleUnit = decimal.RequireFromString("0.04")
	if _, err := svc.PreCharge(ctx, billingcontract.PreChargeInput{
		UserID: userID, RequestID: reqKey, ModelKey: "seedance-1.5-lite", MediaType: "video",
		Units: decimal.NewFromInt(1), Snapshot: snap1080,
	}); err == nil {
		t.Fatalf("expected HOLD_CONFLICT when SaleUnit changed under same RequestID")
	} else {
		var appErr *errs.AppError
		if !errors.As(err, &appErr) || appErr.Code != errs.CodeHoldConflict {
			t.Fatalf("expected HOLD_CONFLICT, got %v", err)
		}
	}

	// 2. Concurrent second hold freezes ¥0.025 (leaving ¥0.005 unreserved out of ¥0.05 total)
	snapLLM := billingcontract.PriceSnapshot{
		ModelKey: "gpt-4o", MediaType: "text", Unit: "per_1m_tokens",
		CostInputPerM: decimal.RequireFromString("10.00"), CostOutputPerM: decimal.RequireFromString("20.00"),
		SaleInputPerM: decimal.RequireFromString("10.00"), SaleOutputPerM: decimal.RequireFromString("20.00"),
		DiscountRate: decimal.NewFromInt(1), MaxOutputCap: 4096,
	}
	h2, err := svc.PreCharge(ctx, billingcontract.PreChargeInput{
		UserID: userID, RequestID: uuidv7.New(), ModelKey: "gpt-4o", MediaType: "text",
		EstimatedPrompt: 500, MaxTokens: 1000, Snapshot: snapLLM, // 500*10 + 1000*20 = 25000 / 1e6 = ¥0.025
	})
	if err != nil {
		t.Fatalf("PreCharge h2: %v", err)
	}
	_ = svc.BeginDispatch(ctx, billingcontract.Dispatch{HoldID: h2.HoldID, UserID: userID, ModelKey: "gpt-4o"})

	// Suppose upstream LLM ignored max_tokens and returned usage worth ¥0.10 (> h2.Reserved 0.025 + unreserved 0.005 = 0.030 maxAffordable!)
	recOverrun, err := svc.Settle(ctx, billingcontract.SettleInput{
		HoldID:           h2.HoldID,
		PromptTokens:     2000,
		CompletionTokens: 4000, // raw sale = (20000 + 80000)/1e6 = ¥0.10
	})
	if err != nil {
		t.Fatalf("Settle overrun: %v", err)
	}
	// Must cap at maxAffordable = ¥0.030 so h1's frozen ¥0.020 is never breached!
	if !recOverrun.SettledYuan.Equal(decimal.RequireFromString("0.03")) {
		t.Fatalf("expected overrun settle capped at 0.030000, got %s", recOverrun.SettledYuan.StringFixed(6))
	}

	// 3. Concurrent duplicate Settle & duplicate RefundHold on h2 must be 100% idempotent
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = svc.Settle(ctx, billingcontract.SettleInput{
				HoldID:           h2.HoldID,
				PromptTokens:     2000,
				CompletionTokens: 4000,
			})
		}()
	}
	wg.Wait()

	opID := uuidv7.New()
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = svc.RefundHold(ctx, opID, h2.HoldID, "duplicate refund stress")
		}()
	}
	wg.Wait()

	// 4. Advance clock 25 hours so h1 (if dispatched and abandoned forever!) is swept cleanly by SweepMaintenance
	_ = svc.BeginDispatch(ctx, billingcontract.Dispatch{HoldID: h1.HoldID, UserID: userID, ModelKey: "seedance-1.5-lite"})
	curNow = curNow.Add(25 * time.Hour)
	released, _, err := svc.SweepMaintenance(ctx, 15*time.Minute)
	if err != nil || len(released) != 1 || released[0] != h1.HoldID {
		t.Fatalf("expected abandoned dispatched hold %s to be swept after review_deadline, got released=%v err=%v", h1.HoldID, released, err)
	}

	wFinal, _ := svc.GetWallet(ctx, userID)
	if !wFinal.Balance.Equal(decimal.RequireFromString("0.05")) || !wFinal.Frozen.IsZero() {
		t.Fatalf("expected full balance=0.05 frozen=0 after refund+sweep, got balance=%s frozen=%s", wFinal.Balance, wFinal.Frozen)
	}

	rep, err := svc.Reconcile(ctx)
	if err != nil || rep.IssueCount != 0 {
		t.Fatalf("expected 0 reconcile issues, got %+v err=%v", rep, err)
	}
}
