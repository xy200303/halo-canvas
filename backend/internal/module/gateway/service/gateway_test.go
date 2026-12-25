package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	billingmodel "halo-canvas/internal/module/billing/model"
	billingservice "halo-canvas/internal/module/billing/service"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
	gatewaymodel "halo-canvas/internal/module/gateway/model"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/uuidv7"
)

func newTestGateway(t *testing.T) (*gatewayservice.Service, *billingservice.Service) {
	t.Helper()
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	vault, err := crypto.NewAESVaultFromHex("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("NewAESVaultFromHex: %v", err)
	}
	bStore := billingmodel.NewStore(database.NewMemory())
	bSvc, err := billingservice.New(billingservice.Deps{
		Store: bStore,
		Cfg:   config.Config{EntitlementEd25519Hex: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"},
		Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("billingservice.New: %v", err)
	}

	gStore := gatewaymodel.NewStore(database.NewMemory(), vault)
	gSvc, err := gatewayservice.New(gatewayservice.Deps{
		Store:   gStore,
		Vault:   vault,
		Billing: bSvc,
		Clock:   func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("gatewayservice.New: %v", err)
	}
	return gSvc, bSvc
}

func TestHierarchicalMultipliersAndIndependentLockPrice(t *testing.T) {
	ctx := context.Background()
	gSvc, _ := newTestGateway(t)
	adminID := uuidv7.New()

	// 1. Set GlobalMultiplier = 3.00 and TextMultiplier = 0 (inherits GlobalMultiplier = 3.00!)
	pCfg, updated, err := gSvc.UpdatePricingSyncConfig(ctx, adminID, gatewayservice.PricingSyncConfig{
		PriceSource:      "hybrid",
		UsdToCnyRate:     decimal.RequireFromString("7.25"),
		GlobalMultiplier: decimal.RequireFromString("3.00"),
		TextMultiplier:   decimal.Zero, // inherit global 3.00
		ImageMultiplier:  decimal.RequireFromString("2.50"),
		VideoMultiplier:  decimal.RequireFromString("2.20"),
		TTSMultiplier:    decimal.RequireFromString("2.50"),
		MusicMultiplier:  decimal.RequireFromString("2.20"),
		ASRMultiplier:    decimal.Zero, // inherit global 3.00
	}, true)
	if err != nil {
		t.Fatalf("UpdatePricingSyncConfig: %v", err)
	}
	if !pCfg.MultiplierForModality("text").Equal(decimal.RequireFromString("3.00")) {
		t.Fatalf("expected text to inherit global 3.00, got %s", pCfg.MultiplierForModality("text"))
	}
	if updated == 0 {
		t.Fatalf("expected following models to be recalculated")
	}

	dsModel, ok := gSvc.GetModel(ctx, "deepseek-v3-storyboard")
	if !ok {
		t.Fatalf("expected deepseek-v3-storyboard in catalog")
	}
	// Upstream input cost 1.00 * 3.00 = 3.00; cached cost 0.25 * 3.00 = 0.75
	if !dsModel.PricingRule.InputPricePerMYuan.Equal(decimal.RequireFromString("3.00")) {
		t.Fatalf("expected InputPricePerMYuan=3.00, got %s", dsModel.PricingRule.InputPricePerMYuan)
	}
	if dsModel.PricingRule.CachedPricePerMYuan == nil || !dsModel.PricingRule.CachedPricePerMYuan.Equal(decimal.RequireFromString("0.75")) {
		t.Fatalf("expected CachedPricePerMYuan=0.75, got %v", dsModel.PricingRule.CachedPricePerMYuan)
	}

	// 2. Lock deepseek-v3-storyboard sale price (`IndependentPricing: true`) at Input=1.99, Output=6.99, Cached=0.00 (free cache!)
	zeroCache := decimal.Zero
	locked := *dsModel
	locked.IndependentPricing = true
	locked.PricingRule.InputPricePerMYuan = decimal.RequireFromString("1.99")
	locked.PricingRule.OutputPricePerMYuan = decimal.RequireFromString("6.99")
	locked.PricingRule.CachedPricePerMYuan = &zeroCache
	if _, err := gSvc.UpsertModel(ctx, adminID, locked); err != nil {
		t.Fatalf("UpsertModel locked: %v", err)
	}

	// 3. Changing GlobalMultiplier to 5.00 or applying price sync MUST NOT overwrite locked sale prices!
	_, _, err = gSvc.UpdatePricingSyncConfig(ctx, adminID, gatewayservice.PricingSyncConfig{
		GlobalMultiplier: decimal.RequireFromString("5.00"),
	}, true)
	if err != nil {
		t.Fatalf("UpdatePricingSyncConfig 5.00: %v", err)
	}
	if _, err := gSvc.ApplyPublicPriceSync(ctx, adminID, []string{"deepseek-v3-storyboard"}); err != nil {
		t.Fatalf("ApplyPublicPriceSync: %v", err)
	}

	afterSync, _ := gSvc.GetModel(ctx, "deepseek-v3-storyboard")
	if !afterSync.PricingRule.InputPricePerMYuan.Equal(decimal.RequireFromString("1.99")) {
		t.Fatalf("lock-price broken: expected InputPricePerMYuan=1.99, got %s", afterSync.PricingRule.InputPricePerMYuan)
	}
	if afterSync.PricingRule.CachedPricePerMYuan == nil || !afterSync.PricingRule.CachedPricePerMYuan.IsZero() {
		t.Fatalf("expected explicit 0 cached price to remain free (0), got %v", afterSync.PricingRule.CachedPricePerMYuan)
	}

	// Verify BuildPriceSnapshot honors explicit 0 cached sale rate while nil falls back to input rate
	snap, _, err := gatewayservice.BuildPriceSnapshot(*afterSync, "", 0, decimal.NewFromInt(1), 0, "free", decimal.NewFromInt(1), decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("BuildPriceSnapshot: %v", err)
	}
	if !snap.SaleCachedPerM.IsZero() {
		t.Fatalf("expected SaleCachedPerM=0 when explicitly 0, got %s", snap.SaleCachedPerM)
	}

	unsetCacheModel := gatewayservice.ModelCatalogItem{
		ModelKey:  "custom-llm",
		MediaType: "text",
		PricingRule: gatewaycontract.PricingRule{
			Mode:                       "token",
			InputPricePerMYuan:         decimal.RequireFromString("4.50"),
			OutputPricePerMYuan:        decimal.RequireFromString("9.00"),
			UpstreamInputCostPerMYuan:  decimal.RequireFromString("2.00"),
			UpstreamOutputCostPerMYuan: decimal.RequireFromString("4.00"),
		},
	}
	snapFallback, _, err := gatewayservice.BuildPriceSnapshot(unsetCacheModel, "", 0, decimal.NewFromInt(1), 0, "free", decimal.NewFromInt(1), decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("BuildPriceSnapshot fallback: %v", err)
	}
	if !snapFallback.SaleCachedPerM.Equal(decimal.RequireFromString("4.50")) {
		t.Fatalf("expected unset CachedPricePerMYuan to fall back to InputPricePerMYuan 4.50, got %s", snapFallback.SaleCachedPerM)
	}
}

func TestGatewayPrepareAndFinishSyncCallIntegration(t *testing.T) {
	ctx := context.Background()
	gSvc, bSvc := newTestGateway(t)
	userID := uuidv7.New()
	adminID := uuidv7.New()

	// Configure a live API key on the DeepSeek provider channel
	if _, err := gSvc.UpsertProvider(ctx, adminID, gatewayservice.ProviderAccount{
		ID:              "01940000-0000-7000-8000-000000000301",
		Modality:        "text",
		ProviderCode:    "openai_chat",
		Name:            "DeepSeek Live",
		BaseURL:         "https://api.deepseek.com/v1",
		SupportedModels: []string{"deepseek-v3-storyboard"},
		ModelMapping:    map[string]string{"deepseek-v3-storyboard": "deepseek-chat"},
		IsActive:        true,
	}, "sk-live-real-test-key-1234567890"); err != nil {
		t.Fatalf("UpsertProvider live: %v", err)
	}

	_, _ = bSvc.GrantWelcomeOnce(ctx, userID, decimal.NewFromInt(5))

	prep, err := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID:           userID,
		UserPhone:        "13800138000",
		ModelKey:         "deepseek-v3-storyboard",
		MediaType:        "text",
		AllowedProtocols: []string{"openai_chat"},
		FullPrompt:       "生成一个赛博朋克雨夜分镜脚本",
		MaxTokens:        2048,
	})
	if err != nil {
		t.Fatalf("PrepareCall: %v", err)
	}
	if len(prep.Routes) == 0 || prep.HoldID == "" {
		t.Fatalf("expected live route and hold_id, got %+v", prep)
	}

	// Finish call with 50,000 prompt tokens (40,000 cached @ ¥0.50/1M + 10,000 uncached @ ¥2.00/1M) + 10,000 completion tokens @ ¥8.00/1M
	// Sale = (20000 + 20000 + 80000)/1e6 = 0.120000; Cost = (10000*1 + 40000*0.25 + 10000*4)/1e6 = 0.060000
	rt := prep.Routes[0]
	if err := gSvc.FinishSyncCall(ctx, gatewayservice.SyncCallCompletion{
		Prepared:         prep,
		UsedRoute:        &rt,
		LatencyMs:        420,
		UpstreamID:       "chatcmpl-live-1",
		PromptPreview:    "生成一个赛博朋克雨夜分镜脚本",
		PromptTokens:     50_000,
		CompletionTokens: 10_000,
		CachedTokens:     40_000,
		UsageUnits:       decimal.NewFromInt(1),
	}); err != nil {
		t.Fatalf("FinishSyncCall: %v", err)
	}

	w, _ := bSvc.GetWallet(ctx, userID)
	if !w.Balance.Equal(decimal.RequireFromString("4.88")) || !w.Frozen.IsZero() {
		t.Fatalf("expected wallet balance=4.88 frozen=0, got balance=%s frozen=%s", w.Balance, w.Frozen)
	}
	rep, err := bSvc.Reconcile(ctx)
	if err != nil || rep.IssueCount != 0 {
		t.Fatalf("expected clean reconcile, got %+v err=%v", rep, err)
	}
}
