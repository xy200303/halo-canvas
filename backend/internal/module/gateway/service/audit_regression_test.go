package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/infrastructure/storage"
	billingmodel "halo-canvas/internal/module/billing/model"
	billingservice "halo-canvas/internal/module/billing/service"
	filemodel "halo-canvas/internal/module/file/model"
	fileservice "halo-canvas/internal/module/file/service"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
	gatewaymodel "halo-canvas/internal/module/gateway/model"
	"halo-canvas/internal/module/gateway/provider"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/uuidv7"
)

type stubQuoteClient struct {
	items []gatewayservice.PublicModelBenchmark
}

func (q stubQuoteClient) FetchBenchmarks(_ context.Context, _, _ string, _ decimal.Decimal) ([]gatewayservice.PublicModelBenchmark, error) {
	return q.items, nil
}

func TestDisabledModelDuplicateIdempotencyPreserveFieldsAndPreviewImmutability(t *testing.T) {
	curNow := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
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
		Quotes: stubQuoteClient{
			items: []gatewayservice.PublicModelBenchmark{
				{
					ModelKey:                   "deepseek-v3-storyboard",
					DisplayName:                "NewAPI Temp Override",
					Modality:                   "text",
					PricingMode:                "token",
					UpstreamInputCostPerMYuan:  decimal.RequireFromString("99.00"),
					UpstreamOutputCostPerMYuan: decimal.RequireFromString("199.00"),
					Source:                     "custom_newapi",
				},
			},
		},
		Clock: func() time.Time { return curNow },
	})

	ctx := context.Background()
	adminID := uuidv7.New()
	userID := uuidv7.New()
	_, _ = bSvc.GrantWelcomeOnce(ctx, userID, decimal.RequireFromString("10.00"))

	_, _ = gSvc.UpsertProvider(ctx, adminID, gatewayservice.ProviderAccount{
		ID:              "01940000-0000-7000-8000-000000000301",
		Modality:        "text",
		ProviderCode:    "openai_chat",
		Name:            "DeepSeek Live",
		BaseURL:         "https://api.deepseek.com/v1",
		SupportedModels: []string{"deepseek-v3-storyboard"},
		IsActive:        true,
	}, "sk-live-real-key-12345678")

	// 1. UpsertModel preservation: AllowedPlanCodes, CustomMultiplier, custom ScriptID, Capabilities, and DisplayNameI18n["zh-CN"]
	customMult := decimal.RequireFromString("1.60")
	created, err := gSvc.UpsertModel(ctx, adminID, gatewayservice.ModelCatalogItem{
		ModelKey:                "custom-cinema-llm",
		DisplayName:             "影视编剧大模型 V1",
		DisplayNameI18n:         map[string]string{"zh-CN": "影视编剧大模型 V1", "en-US": "Cinema Writer V1"},
		MediaType:               "text",
		ProviderCode:            "openai_chat",
		ScriptID:                "custom-director-script",
		AllowedPlanCodes:        []string{"quarterly", "yearly", "lifetime"},
		Capabilities:            gatewayservice.ModelCapabilities{TextCapabilities: []string{"reasoning", "tool_call"}},
		FollowDefaultMultiplier: false,
		CustomMultiplier:        &customMult,
		PricingRule: gatewaycontract.PricingRule{
			Mode:                       "token",
			UpstreamInputCostPerMYuan:  decimal.RequireFromString("2.00"),
			UpstreamOutputCostPerMYuan: decimal.RequireFromString("5.00"),
		},
		IsActive: true,
	})
	if err != nil {
		t.Fatalf("UpsertModel initial: %v", err)
	}
	if created.ScriptID != "custom-director-script" || !created.PricingRule.InputPricePerMYuan.Equal(decimal.RequireFromString("3.20")) {
		t.Fatalf("expected custom ScriptID and 1.60x price (3.20), got script=%s input=%s", created.ScriptID, created.PricingRule.InputPricePerMYuan)
	}

	// Partial update changing DisplayName without repeating AllowedPlanCodes, CustomMultiplier, ScriptID, or Capabilities
	updated, err := gSvc.UpsertModel(ctx, adminID, gatewayservice.ModelCatalogItem{
		ModelKey:                "custom-cinema-llm",
		DisplayName:             "影视编剧大模型 V2",
		MediaType:               "text",
		FollowDefaultMultiplier: false,
		PricingRule: gatewaycontract.PricingRule{
			Mode:                       "token",
			UpstreamInputCostPerMYuan:  decimal.RequireFromString("2.00"),
			UpstreamOutputCostPerMYuan: decimal.RequireFromString("5.00"),
		},
		IsActive: true,
	})
	if err != nil {
		t.Fatalf("UpsertModel partial update: %v", err)
	}
	if updated.DisplayNameI18n["zh-CN"] != "影视编剧大模型 V2" || updated.DisplayNameI18n["en-US"] != "Cinema Writer V1" {
		t.Fatalf("expected zh-CN updated and en-US preserved, got %+v", updated.DisplayNameI18n)
	}
	if len(updated.AllowedPlanCodes) != 3 || updated.ScriptID != "custom-director-script" {
		t.Fatalf("expected AllowedPlanCodes and custom ScriptID preserved, got plans=%v script=%s", updated.AllowedPlanCodes, updated.ScriptID)
	}
	if updated.CustomMultiplier == nil || !updated.CustomMultiplier.Equal(customMult) || !updated.PricingRule.InputPricePerMYuan.Equal(decimal.RequireFromString("3.20")) {
		t.Fatalf("expected CustomMultiplier=1.60 preserved and applied, got mult=%v input=%s", updated.CustomMultiplier, updated.PricingRule.InputPricePerMYuan)
	}

	// 2. Disabled model MUST be blocked in PrepareCall!
	disabledCopy := *updated
	disabledCopy.IsActive = false
	_, _ = gSvc.UpsertModel(ctx, adminID, disabledCopy)
	if _, err := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID:           userID,
		ModelKey:         "custom-cinema-llm",
		MediaType:        "text",
		AllowedProtocols: []string{"openai_chat"},
		FullPrompt:       "test",
	}); err == nil {
		t.Fatalf("CRITICAL: disabled model must be blocked in PrepareCall")
	}

	// 3. Duplicate Idempotency-Key in PrepareCall MUST NOT cancel the active in-flight hold!
	idemKey := uuidv7.New()
	prep1, err := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID:           userID,
		RequestID:        idemKey,
		ModelKey:         "deepseek-v3-storyboard",
		MediaType:        "text",
		AllowedProtocols: []string{"openai_chat"},
		FullPrompt:       "first in-flight call",
		MaxTokens:        2048,
	})
	if err != nil {
		t.Fatalf("PrepareCall 1: %v", err)
	}
	wBeforeDup, _ := bSvc.GetWallet(ctx, userID)
	if !wBeforeDup.Frozen.IsPositive() {
		t.Fatalf("expected positive frozen amount for in-flight call")
	}

	_, dupErr := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID:           userID,
		RequestID:        idemKey,
		ModelKey:         "deepseek-v3-storyboard",
		MediaType:        "text",
		AllowedProtocols: []string{"openai_chat"},
		FullPrompt:       "first in-flight call",
		MaxTokens:        2048,
	})
	if dupErr == nil {
		t.Fatalf("expected duplicate Idempotency-Key PrepareCall to be rejected")
	}
	wAfterDup, _ := bSvc.GetWallet(ctx, userID)
	if !wAfterDup.Frozen.Equal(wBeforeDup.Frozen) {
		t.Fatalf("CRITICAL: duplicate Idempotency-Key PrepareCall cancelled active hold! frozen before=%s after=%s", wBeforeDup.Frozen, wAfterDup.Frozen)
	}

	// Settle prep1 and test ForceRefundCallAdmin fallback on settled call
	rt := prep1.Routes[0]
	if err := gSvc.FinishSyncCall(ctx, gatewayservice.SyncCallCompletion{
		Prepared:         prep1,
		UsedRoute:        &rt,
		PromptTokens:     10_000,
		CompletionTokens: 5_000,
		UsageUnits:       decimal.NewFromInt(1),
	}); err != nil {
		t.Fatalf("FinishSyncCall prep1: %v", err)
	}
	if err := gSvc.ForceRefundCallAdmin(ctx, adminID, prep1.CallID); err != nil {
		t.Fatalf("ForceRefundCallAdmin on settled call: %v", err)
	}
	wAfterRefund, _ := bSvc.GetWallet(ctx, userID)
	if !wAfterRefund.Balance.Equal(decimal.RequireFromString("10.00")) || !wAfterRefund.Frozen.IsZero() {
		t.Fatalf("expected full balance restored to 10.00 after ForceRefundCallAdmin, got %+v", wAfterRefund)
	}

	// 4. PreviewPublicPriceSyncWithOverride MUST NOT mutate s.benchmarks in place, and MUST filter by PriceSource!
	bmBefore := gSvc.ListPublicBenchmarks("text")
	var origDSCost decimal.Decimal
	for _, b := range bmBefore {
		if b.ModelKey == "deepseek-v3-storyboard" {
			origDSCost = b.UpstreamInputCostPerMYuan
		}
	}
	prevNewAPI, err := gSvc.PreviewPublicPriceSyncWithOverride(ctx, gatewayservice.PriceSyncOverrideInput{
		PriceSource:   "custom_newapi",
		RefreshRemote: true,
	})
	if err != nil {
		t.Fatalf("PreviewPublicPriceSyncWithOverride custom_newapi: %v", err)
	}
	if prevNewAPI.TotalBenchmarks != 1 {
		t.Fatalf("expected custom_newapi source filter to scope benchmarks to 1 item, got %d", prevNewAPI.TotalBenchmarks)
	}
	bmAfter := gSvc.ListPublicBenchmarks("text")
	for _, b := range bmAfter {
		if b.ModelKey == "deepseek-v3-storyboard" && !b.UpstreamInputCostPerMYuan.Equal(origDSCost) {
			t.Fatalf("CRITICAL: PreviewPublicPriceSyncWithOverride mutated s.benchmarks in place! got %s want %s", b.UpstreamInputCostPerMYuan, origDSCost)
		}
	}
}

func TestNativeScriptIDClampingCrossHostAuthGuardSecretRedactionAndZombieVideo(t *testing.T) {
	// 1. NativeScriptID music vs tts
	if got := gatewayservice.NativeScriptID("unknown_music_proto", "music"); got != "openai-chat-audio" {
		t.Fatalf("expected music fallback script_id='openai-chat-audio', got %q", got)
	}
	if got := gatewayservice.NativeScriptID("unknown_tts_proto", "tts"); got != "openai-audio" {
		t.Fatalf("expected tts fallback script_id='openai-audio', got %q", got)
	}

	// 2. RewriteLLMRequestBody clamps max_completion_tokens: null / 0 / >cap
	for _, rawJSON := range []string{
		`{"model":"gpt-4o","max_completion_tokens":null}`,
		`{"model":"gpt-4o","max_completion_tokens":0}`,
		`{"model":"gpt-4o","max_completion_tokens":99999,"max_tokens":99999}`,
	} {
		var bm map[string]any
		_ = json.Unmarshal([]byte(rawJSON), &bm)
		rewritten := provider.RewriteLLMRequestBody("openai_chat", []byte(rawJSON), bm, "gpt-4o", false, 512)
		var out map[string]any
		_ = json.Unmarshal(rewritten, &out)
		if got, _ := out["max_completion_tokens"].(float64); int(got) != 512 {
			t.Fatalf("expected max_completion_tokens clamped to 512 for %s, got %s", rawJSON, string(rewritten))
		}
		if _, hasMax := out["max_tokens"]; hasMax {
			if gotMax, _ := out["max_tokens"].(float64); int(gotMax) != 512 {
				t.Fatalf("expected co-present max_tokens clamped to 512, got %s", string(rewritten))
			}
		}
	}

	// 3. RedactUpstreamSecrets scrubs sk-*, Bearer, AIza, and api_key=
	dirty := `upstream failed: Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.secret and key sk-proj-1234567890abcdef and AIzaSyD1234567890abcdef`
	clean := gatewayservice.RedactUpstreamSecrets(dirty)
	if strings.Contains(clean, "eyJhbGci") || strings.Contains(clean, "sk-proj-") || strings.Contains(clean, "AIzaSyD") {
		t.Fatalf("expected secrets redacted, got %q", clean)
	}

	// 4. CacheRemoteMedia30DWithUpstream cross-host credential leak prevention + 3h/404 zombie async video cleanup
	var (
		sameHostSawKey  atomic.Bool
		otherHostSawKey atomic.Bool
	)
	otherHostSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "" || r.Header.Get("Authorization") != "" {
			otherHostSawKey.Store(true)
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("mp4-from-cdn"))
	}))
	defer otherHostSrv.Close()

	var upstreamSrv *httptest.Server
	upstreamSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same-host/video.mp4":
			if r.Header.Get("x-goog-api-key") == "AIzaTopSecretUpstreamKey12345" {
				sameHostSawKey.Store(true)
			}
			http.Redirect(w, r, otherHostSrv.URL+"/redirected.mp4", http.StatusFound)
		case "/api/v3/contents/generations/tasks/cgt-missing-404":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"task not found"}`))
		case "/api/v3/contents/generations/tasks/cgt-stuck-forever":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"cgt-stuck-forever","status":"running"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstreamSrv.Close()

	curNow := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	vault, _ := crypto.NewAESVaultFromHex("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	reg := storage.NewRegistry(
		"http://127.0.0.1:8080",
		config.UploadConfig{Mode: "local", LocalDir: t.TempDir(), LinkSecret: "media-link-secret"},
		config.COSConfig{},
		config.OSSConfig{},
	)
	fileSvc := fileservice.New(filemodel.New(database.NewMemory()), reg, "media-link-secret", nil)
	bSvc, _ := billingservice.New(billingservice.Deps{
		Store: billingmodel.NewStore(database.NewMemory()),
		Cfg:   config.Config{EntitlementEd25519Hex: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"},
		Clock: func() time.Time { return curNow },
	})
	gSvc, _ := gatewayservice.New(gatewayservice.Deps{
		Store:   gatewaymodel.NewStore(database.NewMemory(), vault),
		Vault:   vault,
		Billing: bSvc,
		Files:   fileSvc,
		Cfg:     config.Config{AppBaseURL: "http://127.0.0.1:8080"},
		Clock:   func() time.Time { return curNow },
	})

	ctx := context.Background()
	userID := uuidv7.New()
	// Cross-host direct URL MUST NOT receive x-goog-api-key
	cached1 := gSvc.CacheRemoteMedia30DWithUpstream(ctx, userID, "", upstreamSrv.URL+"/v1beta", otherHostSrv.URL+"/direct.mp4", "x-goog-api-key", "AIzaTopSecretUpstreamKey12345", "video/mp4", "mp4")
	if !strings.Contains(cached1, "/api/v1/files/") || otherHostSawKey.Load() {
		t.Fatalf("expected cross-host media cached WITHOUT sending x-goog-api-key, cached=%s sawKey=%v", cached1, otherHostSawKey.Load())
	}
	// Same-host URL receives x-goog-api-key, then redirects cross-host to otherHostSrv which MUST have x-goog-api-key stripped!
	cached2 := gSvc.CacheRemoteMedia30DWithUpstream(ctx, userID, "", upstreamSrv.URL+"/v1beta", upstreamSrv.URL+"/same-host/video.mp4", "x-goog-api-key", "AIzaTopSecretUpstreamKey12345", "video/mp4", "mp4")
	if !strings.Contains(cached2, "/api/v1/files/") || !sameHostSawKey.Load() || otherHostSawKey.Load() {
		t.Fatalf("expected same-host key attached (%v) and cross-host redirect key stripped (%v), cached=%s", sameHostSawKey.Load(), otherHostSawKey.Load(), cached2)
	}

	// 5. Zombie async video tasks: HTTP 404 upstream AND >3h timeout MUST both fail and release frozen funds!
	_, _ = bSvc.GrantWelcomeOnce(ctx, userID, decimal.RequireFromString("5.00"))
	_, _ = gSvc.UpsertProvider(ctx, "admin", gatewayservice.ProviderAccount{
		ID: "01940000-0000-7000-8000-000000000303", Modality: "video", ProviderCode: "volc_seedance", Protocol: "volc_seedance",
		Name: "Seedance", BaseURL: upstreamSrv.URL + "/api/v3", SupportedModels: []string{"seedance-1.5-lite"}, IsActive: true,
	}, "sk-live-seedance")

	prep404, _ := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID: userID, ModelKey: "seedance-1.5-lite", MediaType: "video", AllowedProtocols: []string{"volc_seedance"}, Resolution: "720p", DurationSec: 5,
	})
	_ = gSvc.SubmitAsyncVideoCall(ctx, prep404, prep404.Routes[0], "cgt-missing-404", "404 test", 10, nil)

	prep3h, _ := gSvc.PrepareCall(ctx, gatewayservice.ReserveCallInput{
		UserID: userID, ModelKey: "seedance-1.5-lite", MediaType: "video", AllowedProtocols: []string{"volc_seedance"}, Resolution: "720p", DurationSec: 5,
	})
	_ = gSvc.SubmitAsyncVideoCall(ctx, prep3h, prep3h.Routes[0], "cgt-stuck-forever", "3h test", 10, nil)

	// After 30s, cgt-missing-404 returns 404 -> fails immediately
	curNow = curNow.Add(30 * time.Second)
	_, failed1, err := gSvc.ReconcileRunningAsyncCalls(ctx, 15*time.Second)
	if err != nil || failed1 != 1 {
		t.Fatalf("expected 404 async task to fail, got failed=%d err=%v", failed1, err)
	}

	// Disable channel and advance >3h -> cgt-stuck-forever still fails via 3h timeout and releases frozen funds!
	_, _ = gSvc.UpsertProvider(ctx, "admin", gatewayservice.ProviderAccount{
		ID: "01940000-0000-7000-8000-000000000303", Modality: "video", ProviderCode: "volc_seedance", Protocol: "volc_seedance",
		Name: "Seedance", BaseURL: upstreamSrv.URL + "/api/v3", SupportedModels: []string{"seedance-1.5-lite"}, IsActive: false,
	}, "sk-live-seedance")
	curNow = curNow.Add(3*time.Hour + 5*time.Minute)
	_, failed2, err := gSvc.ReconcileRunningAsyncCalls(ctx, 15*time.Second)
	if err != nil || failed2 != 1 {
		t.Fatalf("expected >3h zombie async task to fail, got failed=%d err=%v", failed2, err)
	}

	wEnd, _ := bSvc.GetWallet(ctx, userID)
	if !wEnd.Balance.Equal(decimal.RequireFromString("5.00")) || !wEnd.Frozen.IsZero() {
		t.Fatalf("expected full balance=5.00 and frozen=0 after 404+3h zombie cleanup, got %+v", wEnd)
	}
	if rep, err := bSvc.Reconcile(ctx); err != nil || rep.IssueCount != 0 {
		t.Fatalf("expected 0 reconcile issues, got %+v err=%v", rep, err)
	}
	_ = errors.New
}
