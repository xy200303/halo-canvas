package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	billingmodel "halo-canvas/internal/module/billing/model"
	billingservice "halo-canvas/internal/module/billing/service"
	gatewaymodel "halo-canvas/internal/module/gateway/model"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

func TestMatrixVideoPricingNoDowngradeAndProportionalDuration(t *testing.T) {
	ctx := context.Background()
	gSvc, _ := newTestGateway(t)

	seedance, ok := gSvc.GetModel(ctx, "seedance-1.5-lite")
	if !ok {
		t.Fatalf("expected seedance-1.5-lite in catalog")
	}

	// 1. Free user (tier=0) requesting 1080p @ non-exact 6s MUST NOT fall back to 720p/5s (tier=0)!
	if _, _, err := gatewayservice.BuildPriceSnapshot(*seedance, "1080p", 6, decimal.NewFromInt(1), 0, "free", decimal.NewFromInt(1), decimal.NewFromInt(1)); err == nil {
		t.Fatalf("expected MODEL_TIER_REQUIRED for tier=0 requesting 1080p 6s")
	} else {
		var appErr *errs.AppError
		if !errors.As(err, &appErr) || appErr.Code != errs.CodeModelTierRequired {
			t.Fatalf("expected MODEL_TIER_REQUIRED, got %v", err)
		}
	}

	// 2. Free user (tier=0) requesting 720p @ 6s (between 5s=¥0.20 and 10s=¥0.40) scales proportionally: 0.40 * 6 / 10 = ¥0.24
	snap6s, _, err := gatewayservice.BuildPriceSnapshot(*seedance, "720p", 6, decimal.NewFromInt(1), 0, "free", decimal.NewFromInt(1), decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("BuildPriceSnapshot 720p 6s: %v", err)
	}
	if !snap6s.SaleUnit.Equal(decimal.RequireFromString("0.24")) {
		t.Fatalf("expected 720p 6s proportional SaleUnit=0.24, got %s", snap6s.SaleUnit)
	}

	// 3. Free user (tier=0) requesting 720p @ 12s (> max 10s=¥0.40) scales up: 0.40 * 12 / 10 = ¥0.48 (never falls back to 5s ¥0.20!)
	snap12s, _, err := gatewayservice.BuildPriceSnapshot(*seedance, "720p", 12, decimal.NewFromInt(1), 0, "free", decimal.NewFromInt(1), decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("BuildPriceSnapshot 720p 12s: %v", err)
	}
	if !snap12s.SaleUnit.Equal(decimal.RequireFromString("0.48")) {
		t.Fatalf("expected 720p 12s proportional SaleUnit=0.48, got %s", snap12s.SaleUnit)
	}

	// 4. Pro user (tier=20) requesting 4K @ 10s (above max configured 1080p tier) uses ceiling 1080p/10s (¥0.70), never downgrades to 720p!
	snap4k, _, err := gatewayservice.BuildPriceSnapshot(*seedance, "3840x2160", 10, decimal.NewFromInt(1), 20, "monthly", decimal.NewFromInt(1), decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("BuildPriceSnapshot 4k 10s: %v", err)
	}
	if !snap4k.SaleUnit.Equal(decimal.RequireFromString("0.70")) {
		t.Fatalf("expected 4k 10s to map to highest 1080p/10s tier 0.70, got %s", snap4k.SaleUnit)
	}
}

func TestCanceledClientContextAdminRefundRaceAndAbandonedAsyncReconciler(t *testing.T) {
	curNow := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	vault, _ := crypto.NewAESVaultFromHex("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	bStore := billingmodel.NewStore(database.NewMemory())
	bSvc, _ := billingservice.New(billingservice.Deps{
		Store: bStore,
		Cfg:   config.Config{EntitlementEd25519Hex: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"},
		Clock: func() time.Time { return curNow },
	})
	gStore := gatewaymodel.NewStore(database.NewMemory(), vault)
	gSvc, _ := gatewayservice.New(gatewayservice.Deps{
		Store:   gStore,
		Vault:   vault,
		Billing: bSvc,
		Clock:   func() time.Time { return curNow },
	})

	// Stand up a local httptest upstream for abandoned async Seedance, failed Kling, and 2-hop Hailuo!
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v3/contents/generations/tasks/cgt-abandoned-ok":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":      "cgt-abandoned-ok",
				"status":  "succeeded",
				"content": map[string]any{"video_url": srv.URL + "/video.mp4"},
			})
		case r.URL.Path == "/v1/videos/text2video/kling-abandoned-fail":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{"task_id": "kling-abandoned-fail", "task_status": "failed"},
			})
		case r.URL.Path == "/v1/query/video_generation" && r.URL.Query().Get("task_id") == "hailuo-abandoned-2hop":
			_, _ = w.Write([]byte(`{"task_id":"hailuo-abandoned-2hop","status":"Success","file_id":205258526309999,"base_resp":{"status_code":0}}`))
		case r.URL.Path == "/v1/files/retrieve" && r.URL.Query().Get("file_id") == "205258526309999":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"file":      map[string]any{"download_url": srv.URL + "/hailuo.mp4"},
				"base_resp": map[string]any{"status_code": 0},
			})
		case strings.HasSuffix(r.URL.Path, ".mp4"):
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("fake-mp4-bytes"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	adminID := uuidv7.New()
	userID := uuidv7.New()
	_, _ = bSvc.GrantWelcomeOnce(ctx, userID, decimal.RequireFromString("10.00"))

	// Configure Seedance, Kling (min_tier_level=0), and Hailuo channels pointing to srv.URL
	_, _ = gSvc.UpsertProvider(ctx, adminID, gatewayservice.ProviderAccount{
		ID: "01940000-0000-7000-8000-000000000303", Modality: "video", ProviderCode: "volc_seedance", Protocol: "volc_seedance",
		Name: "Seedance Test", BaseURL: srv.URL + "/api/v3", SupportedModels: []string{"seedance-1.5-lite"}, IsActive: true,
	}, "sk-live-seedance")
	_, _ = gSvc.UpsertProvider(ctx, adminID, gatewayservice.ProviderAccount{
		ID: "01940000-0000-7000-8000-000000000304", Modality: "video", ProviderCode: "kling_video", Protocol: "kling_video",
		Name: "Kling Test", BaseURL: srv.URL + "/v1", SupportedModels: []string{"kling-v2.5-pro"}, IsActive: true,
	}, "sk-live-kling")
	if km, ok := gSvc.GetModel(ctx, "kling-v2.5-pro"); ok {
		cp := *km
		cp.MinTierLevel = 0
		cp.IndependentPricing = true
		_, _ = gSvc.UpsertModel(ctx, adminID, cp) // BasePriceYuan = 0.60
	}
	_, _ = gSvc.UpsertProvider(ctx, adminID, gatewayservice.ProviderAccount{
		Modality: "video", ProviderCode: "minimax_hailuo_video", Protocol: "minimax_hailuo_video",
		Name: "Hailuo Test", BaseURL: srv.URL + "/v1", SupportedModels: []string{"hailuo-02"}, IsActive: true,
	}, "sk-live-hailuo")

	// 1. Test already-canceled client HTTP context still settles cleanly!
	prepCanceled, err := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID: userID, UserPhone: "13800138000", ModelKey: "seedance-1.5-lite", MediaType: "video",
		AllowedProtocols: []string{"volc_seedance"}, Resolution: "720p", DurationSec: 5, Units: decimal.NewFromInt(1),
	})
	if err != nil {
		t.Fatalf("PrepareCall 1: %v", err)
	}
	canceledCtx, cancelNow := context.WithCancel(ctx)
	cancelNow() // Client abruptly closed TCP!
	if err := gSvc.SubmitAsyncVideoCall(canceledCtx, prepCanceled, prepCanceled.Routes[0], "cgt-client-closed", "test", 10, nil); err != nil {
		t.Fatalf("SubmitAsyncVideoCall with canceled ctx: %v", err)
	}
	if err := gSvc.CompleteAsyncVideoCall(canceledCtx, prepCanceled.CallID, srv.URL+"/video.mp4"); err != nil {
		t.Fatalf("CompleteAsyncVideoCall with canceled ctx: %v", err)
	}

	// 2. Test Admin Force-Refund vs Late Async Poll Race!
	prepRace, err := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID: userID, UserPhone: "13800138000", ModelKey: "seedance-1.5-lite", MediaType: "video",
		AllowedProtocols: []string{"volc_seedance"}, Resolution: "720p", DurationSec: 5, Units: decimal.NewFromInt(1),
	})
	if err != nil {
		t.Fatalf("PrepareCall race: %v", err)
	}
	_ = gSvc.SubmitAsyncVideoCall(ctx, prepRace, prepRace.Routes[0], "cgt-race-1", "race", 10, nil)
	// Admin force-refunds while task is still running!
	if err := gSvc.ForceRefundCallAdmin(ctx, adminID, prepRace.CallID); err != nil {
		t.Fatalf("ForceRefundCallAdmin: %v", err)
	}
	// Late upstream poll claims task succeeded — MUST NOT overwrite refunded status or charge user!
	_ = gSvc.CompleteAsyncVideoCall(ctx, prepRace.CallID, srv.URL+"/video.mp4")
	// Admin retry on refunded task MUST fail with conflict!
	if _, err := gSvc.RetryAsyncCallAdmin(ctx, adminID, prepRace.CallID); err == nil {
		t.Fatalf("expected RetryAsyncCallAdmin on refunded task to be rejected")
	}

	// 3. Test Abandoned Async Tasks (Seedance succeeds ¥0.20, Kling fails ¥0.00, Hailuo 2-hop succeeds ¥0.55) without ANY client polling!
	prepAb1, _ := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID: userID, ModelKey: "seedance-1.5-lite", MediaType: "video", AllowedProtocols: []string{"volc_seedance"}, Resolution: "720p", DurationSec: 5,
	})
	_ = gSvc.SubmitAsyncVideoCall(ctx, prepAb1, prepAb1.Routes[0], "cgt-abandoned-ok", "abandoned 1", 10, nil)

	prepAb2, _ := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID: userID, ModelKey: "kling-v2.5-pro", MediaType: "video", AllowedProtocols: []string{"kling_video"}, Resolution: "720p", DurationSec: 5,
	})
	_ = gSvc.SubmitAsyncVideoCall(ctx, prepAb2, prepAb2.Routes[0], "kling-abandoned-fail", "abandoned 2", 10, nil)

	prepAb3, _ := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID: userID, ModelKey: "hailuo-02", MediaType: "video", AllowedProtocols: []string{"minimax_hailuo_video"}, Resolution: "720p", DurationSec: 5,
	})
	_ = gSvc.SubmitAsyncVideoCall(ctx, prepAb3, prepAb3.Routes[0], "hailuo-abandoned-2hop", "abandoned 3", 10, nil)

	// Advance clock by 30 seconds and run background reconciler!
	curNow = curNow.Add(30 * time.Second)
	settledCnt, failedCnt, err := gSvc.ReconcileRunningAsyncCalls(ctx, 15*time.Second)
	if err != nil || settledCnt != 2 || failedCnt != 1 {
		t.Fatalf("expected ReconcileRunningAsyncCalls settled=2 failed=1, got settled=%d failed=%d err=%v", settledCnt, failedCnt, err)
	}

	// Wallet math check:
	// Initial = 10.00
	// Call 1 (prepCanceled, seedance 720p/5s) = -0.20
	// Call 2 (prepRace, refunded before settle) = -0.00
	// Call 3 (prepAb1, seedance 720p/5s) = -0.20
	// Call 4 (prepAb2, kling failed -> unfrozen!) = -0.00
	// Call 5 (prepAb3, hailuo-02 auto benchmark 0.25 * 2.20 = 0.55) = -0.55
	// Expected final balance = 10.00 - 0.20 - 0.20 - 0.55 = 9.05, frozen = 0!
	wFinal, _ := bSvc.GetWallet(ctx, userID)
	if !wFinal.Balance.Equal(decimal.RequireFromString("9.05")) || !wFinal.Frozen.IsZero() {
		t.Fatalf("expected balance=9.05 frozen=0, got balance=%s frozen=%s", wFinal.Balance, wFinal.Frozen)
	}

	rep, err := bSvc.Reconcile(ctx)
	if err != nil || rep.IssueCount != 0 {
		t.Fatalf("expected 0 reconcile issues, got %+v err=%v", rep, err)
	}
}
