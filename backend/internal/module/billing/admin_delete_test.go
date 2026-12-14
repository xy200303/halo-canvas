package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/shopspring/decimal"
)

func assertAppErrorCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %s, got nil", wantCode)
	}
	var appErr *errs.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *errs.AppError (%s), got %T: %v", wantCode, err, err)
	}
	if appErr.Code != wantCode {
		t.Fatalf("expected error code %s, got %s", wantCode, appErr.Code)
	}
}

func TestAdminDeleteGuardsAndCleanup(t *testing.T) {
	baseTime := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	svc, clock := newTestBillingService(t, baseTime)
	ctx := context.Background()

	// 1. Built-in `free` plan cannot be deleted; unused custom/seeded plan can be deleted.
	assertAppErrorCode(t, svc.DeletePlan(ctx, "free"), errs.CodeBuiltinPlanProtected)

	if err := svc.DeletePlan(ctx, "trial_26h"); err != nil {
		t.Fatalf("delete unused plan trial_26h: %v", err)
	}
	assertAppErrorCode(t, svc.DeletePlan(ctx, "trial_26h"), errs.CodeNotFound)

	// 2. Pending promo order deletion releases promo_reserved; paid order & in-use plan/pack are protected.
	promoOrd, err := svc.CreateOrder(ctx, "13900001111", "subscription", "lifetime", "v1.0")
	if err != nil {
		t.Fatalf("create promo order: %v", err)
	}
	if svc.plans["lifetime"].PromoReserved != 1 {
		t.Fatalf("expected PromoReserved=1, got %d", svc.plans["lifetime"].PromoReserved)
	}
	if err := svc.DeleteOrderAdmin(ctx, promoOrd.OrderNo); err != nil {
		t.Fatalf("delete pending promo order: %v", err)
	}
	if svc.plans["lifetime"].PromoReserved != 0 {
		t.Fatalf("expected PromoReserved restored to 0, got %d", svc.plans["lifetime"].PromoReserved)
	}

	*clock = clock.Add(time.Minute)
	paidOrd, err := svc.CreateOrder(ctx, "13900002222", "subscription", "monthly", "v1.0")
	if err != nil {
		t.Fatalf("create monthly order: %v", err)
	}
	if _, err := svc.ConfirmOrderPaid(ctx, paidOrd.OrderNo, "alipay", "tx_admin_del_01"); err != nil {
		t.Fatalf("confirm paid: %v", err)
	}
	if !svc.HasPaidOrders(ctx, "13900002222") {
		t.Fatalf("expected HasPaidOrders=true for paid user")
	}
	assertAppErrorCode(t, svc.DeleteOrderAdmin(ctx, paidOrd.OrderNo), errs.CodePaidOrderProtected)
	assertAppErrorCode(t, svc.DeletePlan(ctx, "monthly"), errs.CodeResourceInUse)

	subs, _ := svc.ListAllSubscriptions(ctx)
	if len(subs) != 1 {
		t.Fatalf("expected 1 subscription, got %d", len(subs))
	}
	assertAppErrorCode(t, svc.DeleteSubscriptionAdmin(ctx, subs[0].ID), errs.CodePaidOrderProtected)

	// Expire subscription and verify historical expired subscription can be cleaned up.
	*clock = clock.Add(35 * 24 * time.Hour)
	_, _, _, _ = svc.GetUserSnapshot(ctx, "13900002222")
	if err := svc.DeleteSubscriptionAdmin(ctx, subs[0].ID); err != nil {
		t.Fatalf("delete expired subscription: %v", err)
	}

	// 3. Credit pack delete + redeem code delete + invoice delete.
	if err := svc.DeleteCreditPack(ctx, "pack_20000_vip"); err != nil {
		t.Fatalf("delete unused credit pack: %v", err)
	}

	codes, err := svc.CreateRedeemBatch(ctx, "BATCH_DEL", "balance", "", decimal.RequireFromString("5.00"), 2)
	if err != nil || len(codes) != 2 {
		t.Fatalf("create redeem batch: %v", err)
	}
	redeemList, _ := svc.ListAllRedeemCodesAdmin(ctx)
	if len(redeemList) != 2 {
		t.Fatalf("expected 2 redeem codes, got %d", len(redeemList))
	}
	if err := svc.DeleteRedeemCodeAdmin(ctx, redeemList[0].ID); err != nil {
		t.Fatalf("delete redeem code: %v", err)
	}
	redeemListAfter, _ := svc.ListAllRedeemCodesAdmin(ctx)
	if len(redeemListAfter) != 1 {
		t.Fatalf("expected 1 redeem code remaining, got %d", len(redeemListAfter))
	}

	inv, err := svc.CreateInvoiceRequest(ctx, "13900002222", paidOrd.OrderNo, "personal", "张三", "", "zhang@example.com")
	if err != nil {
		t.Fatalf("create invoice: %v", err)
	}
	if err := svc.DeleteInvoiceAdmin(ctx, inv.ID); err != nil {
		t.Fatalf("delete invoice: %v", err)
	}
	invList, _ := svc.ListAllInvoicesAdmin(ctx)
	if len(invList) != 0 {
		t.Fatalf("expected 0 invoices remaining, got %d", len(invList))
	}

	// 4. PurgeUnpaidUserBilling removes unpaid user's pending orders and wallet cleanly.
	*clock = clock.Add(time.Minute)
	_, err = svc.CreateOrder(ctx, "13900003333", "credit_pack", "pack_1000", "v1.0")
	if err != nil {
		t.Fatalf("create unpaid user order: %v", err)
	}
	if svc.HasPaidOrders(ctx, "13900003333") {
		t.Fatalf("expected HasPaidOrders=false for unpaid user")
	}
	svc.PurgeUnpaidUserBilling(ctx, "13900003333")
	uOrders, _ := svc.ListUserOrders(ctx, "13900003333")
	if len(uOrders) != 0 {
		t.Fatalf("expected 0 orders after PurgeUnpaidUserBilling, got %d", len(uOrders))
	}
}
