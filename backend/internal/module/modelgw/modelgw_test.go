package modelgw

import (
	"context"
	"strings"
	"testing"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/shopspring/decimal"
)

func TestMultiModalDecimalCNYPricingAndTierGating(t *testing.T) {
	vault, _ := crypto.NewAESVaultFromHex("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	svc := NewService(vault, "http://127.0.0.1:9000/halocanvas")
	ctx := context.Background()

	// 1. Video Matrix pricing: Free user (tier=0) gets Seedance 1.5 Lite 720p/5s at ¥0.20, blocked from 1080p/5s (min_tier=20)
	estFree, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "seedance-1.5-lite", MediaType: "video", Resolution: "720p", DurationSec: 5,
	}, 0, "free", "1.00")
	if err != nil || !estFree.FinalYuan.Equal(decimal.RequireFromString("0.20")) {
		t.Fatalf("expected ¥0.20 for free user 720p/5s, got %+v err=%v", estFree, err)
	}

	if _, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "seedance-1.5-lite", MediaType: "video", Resolution: "1080p", DurationSec: 5,
	}, 0, "free", "1.00"); err == nil {
		t.Fatalf("expected MODEL_TIER_REQUIRED on 1080p spec for free user")
	} else if appErr, ok := err.(*errs.AppError); !ok || appErr.Code != errs.CodeModelTierRequired {
		t.Fatalf("expected CodeModelTierRequired, got %v", err)
	}

	// 2. Lifetime/Studio user (tier=99, discount="0.85") unlocks Seedance 2.0 Pro 1080p/10s (¥1.40 * 0.85 = ¥1.19)
	estVIP, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "seedance-2.0-pro", MediaType: "video", Resolution: "1080p", DurationSec: 10,
	}, 99, "lifetime", "0.85")
	if err != nil || !estVIP.FinalYuan.Equal(decimal.RequireFromString("1.19")) {
		t.Fatalf("expected ¥1.19 discounted CNY for VIP user, got %+v err=%v", estVIP, err)
	}

	// 3. TTS Per-1K-Character pricing: 200 UTF-8 runes at ¥0.30/1k chars * 0.85 discount = ¥0.051
	prompt200 := strings.Repeat("哈喽画布语音合成测试", 20) // 200 Chinese characters
	estTTS, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "minimax-speech-2.8", MediaType: "tts", Prompt: prompt200,
	}, 99, "lifetime", "0.85")
	if err != nil || !estTTS.FinalYuan.Equal(decimal.RequireFromString("0.051")) {
		t.Fatalf("expected ¥0.051 for 200-char VIP TTS, got %+v err=%v", estTTS, err)
	}

	// 3.5 Music & ASR separated categories: Suno v4 (music, ¥0.44 * 1.00 = ¥0.44) & SenseVoice (asr, ¥0.01)
	estMusic, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "suno-v4", MediaType: "music", Prompt: "epic cinematic orchestral score",
	}, 0, "free", "1.00")
	if err != nil || !estMusic.FinalYuan.Equal(decimal.RequireFromString("0.44")) {
		t.Fatalf("expected ¥0.44 for suno-v4 music generation, got %+v err=%v", estMusic, err)
	}
	estASR, err := svc.EstimateAndAuthorize(ctx, UnifiedGenRequest{
		ModelKey: "sensevoice-asr-cloud", MediaType: "asr", Prompt: "transcribe-sample",
	}, 0, "free", "1.00")
	if err != nil || !estASR.FinalYuan.Equal(decimal.RequireFromString("0.01")) {
		t.Fatalf("expected ¥0.01 for sensevoice-asr-cloud transcription, got %+v err=%v", estASR, err)
	}

	// 4. Text Per-1M-Token settlement: 500 input tokens (¥2/M) + 800 output tokens (¥8/M) = ¥0.001 + ¥0.0064 = ¥0.0074
	settledText, err := svc.SettleTokenCharge(ctx, "deepseek-v3-storyboard", "1.00", 500, 800)
	if err != nil || !settledText.FinalYuan.Equal(decimal.RequireFromString("0.0074")) {
		t.Fatalf("expected ¥0.0074 for 500in/800out tokens, got %+v err=%v", settledText, err)
	}
}

func TestSmartMultiChannelLoadBalancingAndAutoPricingSync(t *testing.T) {
	vault, _ := crypto.NewAESVaultFromHex("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	svc := NewService(vault, "http://127.0.0.1:9000/halocanvas")
	ctx := context.Background()

	// 1. Seeded deepseek-v3-storyboard has 2 active channels (DeepSeek P10 primary + Volcengine P5 backup)
	routes, err := svc.ResolveChatRoutes(ctx, "deepseek-v3-storyboard")
	if err != nil || len(routes) < 2 {
		t.Fatalf("expected >=2 load-balanced channels for deepseek-v3-storyboard, got %d err=%v", len(routes), err)
	}
	primaryID := routes[0].ChannelID
	if routes[0].Priority <= routes[1].Priority {
		t.Fatalf("expected primary channel priority > backup priority, got %d vs %d", routes[0].Priority, routes[1].Priority)
	}

	// Simulate primary channel failure -> automatic cooldown failover to backup channel
	svc.RecordRouteOutcome(primaryID, false, 850)
	afterFailRoutes, err := svc.ResolveChatRoutes(ctx, "deepseek-v3-storyboard")
	if err != nil || len(afterFailRoutes) == 0 || afterFailRoutes[0].ChannelID == primaryID {
		t.Fatalf("expected automatic failover away from cooling-down primary channel")
	}

	// 2. Adding a new channel with SupportedModels=["qwen-max"] automatically creates model pricing from public benchmark × text multiplier (2.00x)
	savedAcc, err := svc.UpsertProvider(ctx, ProviderAccount{
		Modality:        "text",
		ProviderCode:    "openai_chat",
		Name:            "阿里云百炼主通道",
		BaseURL:         "https://dashscope.aliyuncs.com/compatible-mode/v1",
		Priority:        10,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("0.80"),
		SupportedModels: []string{"qwen-max"},
		IsActive:        true,
	}, "sk-test-key-1\nsk-test-key-2")
	if err != nil || savedAcc.KeyCount != 2 {
		t.Fatalf("expected 2-key pool channel saved, got %+v err=%v", savedAcc, err)
	}

	models, _ := svc.ListAllModelsAdmin(ctx)
	var qwen *ModelCatalogItem
	for i := range models {
		if models[i].ModelKey == "qwen-max" {
			qwen = &models[i]
			break
		}
	}
	if qwen == nil {
		t.Fatalf("expected qwen-max auto-registered from public benchmark")
	}
	// Benchmark cost for qwen-max is 2.40 / 9.60 per M; at 2.00x text multiplier -> 4.80 / 19.20
	if !qwen.PricingRule.InputPricePerMYuan.Equal(decimal.RequireFromString("4.80")) {
		t.Fatalf("expected qwen-max auto input price ¥4.80 (2.40 * 2.00x), got %s", qwen.PricingRule.InputPricePerMYuan.String())
	}

	// 3. Updating text default multiplier from 2.00x to 3.00x automatically updates all following models
	cfg := svc.GetPricingSyncConfig()
	cfg.TextMultiplier = decimal.RequireFromString("3.00")
	_, updatedCnt, err := svc.UpdatePricingSyncConfig(ctx, cfg, true)
	if err != nil || updatedCnt == 0 {
		t.Fatalf("expected following text models recalculated, updated=%d err=%v", updatedCnt, err)
	}
	modelsAfter, _ := svc.ListAllModelsAdmin(ctx)
	for _, m := range modelsAfter {
		if m.ModelKey == "qwen-max" && !m.PricingRule.InputPricePerMYuan.Equal(decimal.RequireFromString("7.20")) {
			t.Fatalf("expected qwen-max input price ¥7.20 at 3.00x multiplier, got %s", m.PricingRule.InputPricePerMYuan.String())
		}
	}

	// 4. Manual Price Sync Preview & Conflict Protection (New API style side-by-side diff)
	// Manually customize flux-kontext-pro to ¥0.50 (benchmark is ¥0.032 * 2.50x = ¥0.08)
	_, err = svc.UpsertModel(ctx, ModelCatalogItem{
		ModelKey:                "flux-kontext-pro",
		DisplayName:             "Flux Kontext Pro 图像生成",
		MediaType:               "image",
		FollowDefaultMultiplier: false,
		PricingRule: PricingRule{
			Mode:             "fixed",
			UpstreamCostYuan: decimal.RequireFromString("0.20"),
			BasePriceYuan:    decimal.RequireFromString("0.50"),
		},
		IsActive: true,
	})
	if err != nil {
		t.Fatalf("manual upsert model failed: %v", err)
	}

	// Use builtin_cn_catalog-backed local preview without external network delay by switching PriceSource to custom_newapi with empty URL
	cfg = svc.GetPricingSyncConfig()
	cfg.PriceSource = "custom_newapi"
	cfg.CustomPricingURL = ""
	_, _, _ = svc.UpdatePricingSyncConfig(ctx, cfg, false)

	preview, err := svc.PreviewPublicPriceSync(ctx, false)
	if err != nil || len(preview.Diffs) == 0 || preview.ConflictCount == 0 {
		t.Fatalf("expected manual sync preview with conflict item, got %+v err=%v", preview, err)
	}
	var fluxDiff *ModelPriceDiff
	for i := range preview.Diffs {
		if preview.Diffs[i].ModelKey == "flux-kontext-pro" {
			fluxDiff = &preview.Diffs[i]
			break
		}
	}
	if fluxDiff == nil || !fluxDiff.HasConflict {
		t.Fatalf("expected flux-kontext-pro flagged HasConflict=true, got %+v", fluxDiff)
	}

	// Verify preview did NOT mutate flux-kontext-pro's manual price ¥0.50
	modelsCheck, _ := svc.ListAllModelsAdmin(ctx)
	for _, m := range modelsCheck {
		if m.ModelKey == "flux-kontext-pro" && !m.PricingRule.BasePriceYuan.Equal(decimal.RequireFromString("0.50")) {
			t.Fatalf("expected PreviewPublicPriceSync NOT to mutate manual price ¥0.50, got %s", m.PricingRule.BasePriceYuan.String())
		}
	}

	// Apply sync ONLY to kling-v2.5-pro (leaving flux-kontext-pro untouched)
	applyRes, err := svc.ApplyPublicPriceSync(ctx, []string{"kling-v2.5-pro"})
	if err != nil || applyRes.UpdatedModels != 1 {
		t.Fatalf("expected 1 model updated by selective ApplyPublicPriceSync, got %+v err=%v", applyRes, err)
	}
	modelsAfterSelective, _ := svc.ListAllModelsAdmin(ctx)
	for _, m := range modelsAfterSelective {
		if m.ModelKey == "flux-kontext-pro" && !m.PricingRule.BasePriceYuan.Equal(decimal.RequireFromString("0.50")) {
			t.Fatalf("expected unselected conflict model flux-kontext-pro to stay ¥0.50, got %s", m.PricingRule.BasePriceYuan.String())
		}
		if m.ModelKey == "kling-v2.5-pro" && !m.PricingRule.BasePriceYuan.Equal(decimal.RequireFromString("0.616")) {
			t.Fatalf("expected selected kling-v2.5-pro updated to ¥0.616 (0.28 * 2.20), got %s", m.PricingRule.BasePriceYuan.String())
		}
	}

	// Now explicitly select flux-kontext-pro to overwrite old erroneous manual price -> becomes ¥0.08
	_, err = svc.ApplyPublicPriceSync(ctx, []string{"flux-kontext-pro"})
	if err != nil {
		t.Fatalf("apply conflict overwrite failed: %v", err)
	}
	modelsAfterOverwrite, _ := svc.ListAllModelsAdmin(ctx)
	for _, m := range modelsAfterOverwrite {
		if m.ModelKey == "flux-kontext-pro" && !m.PricingRule.BasePriceYuan.Equal(decimal.RequireFromString("0.08")) {
			t.Fatalf("expected explicitly confirmed conflict model flux-kontext-pro overwritten to ¥0.08, got %s", m.PricingRule.BasePriceYuan.String())
		}
	}
}
