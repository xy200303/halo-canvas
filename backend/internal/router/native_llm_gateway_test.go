package router

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/shopspring/decimal"
)

func TestNativePassThroughLLMGatewayAllFourProtocols(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var seenChatIncludeUsage bool
	var seenAnthropicHeader string
	var seenGeminiHeader string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/fail502/v1/messages":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"overloaded_error","message":"upstream busy"}}`))

		// 1. OpenAI Chat Completions (/v1/chat/completions)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
			if strings.Contains(string(body), `"include_usage":true`) {
				seenChatIncludeUsage = true
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{"content":"原生 OpenAI Chat 直通"}}]}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"id":"chatcmpl_1","choices":[],"usage":{"prompt_tokens":50,"completion_tokens":25}}` + "\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))

		// 2. OpenAI Responses (/v1/responses)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/responses":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"type":"response.reasoning_text.delta","delta":"Responses 原生思考"}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"response.output_text.delta","delta":"原生 Responses 直通"}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"response.completed","response":{"id":"resp_1","usage":{"input_tokens":60,"output_tokens":30}}}` + "\n\n"))

		// 3. Anthropic Messages (/v1/messages)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
			seenAnthropicHeader = r.Header.Get("x-api-key")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: message_start\n"))
			_, _ = w.Write([]byte(`data: {"type":"message_start","message":{"id":"msg_1","usage":{"input_tokens":40,"output_tokens":1}}}` + "\n\n"))
			_, _ = w.Write([]byte("event: content_block_delta\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"原生 Anthropic 直通"}}` + "\n\n"))
			_, _ = w.Write([]byte("event: message_delta\n"))
			_, _ = w.Write([]byte(`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":20}}` + "\n\n"))
			_, _ = w.Write([]byte("event: message_stop\n"))
			_, _ = w.Write([]byte(`data: {"type":"message_stop"}` + "\n\n"))

		// 4. Google Gemini (/v1beta/models/gemini-2.5-pro:streamGenerateContent)
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1beta/models/gemini-2.5-pro:streamGenerateContent"):
			seenGeminiHeader = r.Header.Get("x-goog-api-key")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"candidates":[{"content":{"role":"model","parts":[{"thought":true,"text":"Gemini 原生思考"},{"text":"原生 Gemini 直通"}]}}],"usageMetadata":{"promptTokenCount":30,"candidatesTokenCount":15,"thoughtsTokenCount":5}}` + "\n\n"))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	cfg := config.Load()
	cfg.Upload.LocalDir = t.TempDir()
	cfg.AllowDemoFallback = false
	engine, ct, err := BuildEngine(cfg)
	if err != nil {
		t.Fatalf("build engine failed: %v", err)
	}

	ctx := context.Background()
	userPhone := "13800138999"
	if _, err := ct.Billing.GrantWelcomeBalanceOnce(ctx, userPhone, decimal.RequireFromString("50.00")); err != nil {
		t.Fatalf("grant test balance failed: %v", err)
	}
	userJWT, err := crypto.SignHS256(cfg.JWTSecret, crypto.SessionClaims{
		UserID: userPhone,
		Role:   "user",
		Exp:    time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("sign jwt failed: %v", err)
	}

	// Register 4 native live channels (plus a failing primary Anthropic channel to verify zero-loss failover!)
	mustUpsert := func(acc modelgw.ProviderAccount, key string) {
		if _, uErr := ct.ModelGW.UpsertProvider(ctx, acc, key); uErr != nil {
			t.Fatalf("upsert provider %s failed: %v", acc.Name, uErr)
		}
	}
	mustUpsert(modelgw.ProviderAccount{
		Modality:        "text",
		ProviderCode:    "openai_chat",
		Name:            "Native OpenAI Chat",
		BaseURL:         upstream.URL + "/v1",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"deepseek-v3-storyboard"},
		IsActive:        true,
	}, "sk-upstream-chat")

	mustUpsert(modelgw.ProviderAccount{
		Modality:        "text",
		ProviderCode:    "openai_responses",
		Name:            "Native OpenAI Responses",
		BaseURL:         upstream.URL + "/v1",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"gpt-5"},
		IsActive:        true,
	}, "sk-upstream-responses")

	mustUpsert(modelgw.ProviderAccount{
		Modality:        "text",
		ProviderCode:    "anthropic_messages",
		Name:            "Failing Primary Anthropic",
		BaseURL:         upstream.URL + "/fail502/v1",
		Priority:        100,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"claude-sonnet-4"},
		IsActive:        true,
	}, "sk-upstream-ant-fail")

	mustUpsert(modelgw.ProviderAccount{
		Modality:        "text",
		ProviderCode:    "anthropic_messages",
		Name:            "Backup Live Anthropic",
		BaseURL:         upstream.URL,
		Priority:        95,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"claude-sonnet-4"},
		IsActive:        true,
	}, "sk-upstream-ant-ok")

	mustUpsert(modelgw.ProviderAccount{
		Modality:        "text",
		ProviderCode:    "gemini_generate",
		Name:            "Native Google Gemini",
		BaseURL:         upstream.URL + "/v1beta",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"gemini-2.5-pro"},
		IsActive:        true,
	}, "AIza-upstream-gemini")

	// Verify GET /api/v1/models exposes each model's true native protocol
	catReq := httptest.NewRequest(http.MethodGet, "/api/v1/models", nil)
	catReq.Header.Set("Authorization", "Bearer "+userJWT)
	catRec := httptest.NewRecorder()
	engine.ServeHTTP(catRec, catReq)
	if catRec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/models status=%d body=%s", catRec.Code, catRec.Body.String())
	}
	var catResp struct {
		Data []modelgw.ModelCatalogItem `json:"data"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &catResp)
	protoByModel := make(map[string]string)
	for _, m := range catResp.Data {
		protoByModel[m.ModelKey] = m.Protocol
	}
	if protoByModel["gpt-5"] != "openai_responses" || protoByModel["claude-sonnet-4"] != "anthropic_messages" || protoByModel["gemini-2.5-pro"] != "gemini_generate" {
		t.Fatalf("unexpected catalog protocols: %+v", protoByModel)
	}

	// 1. OpenAI Chat native pass-through
	r1 := httptest.NewRequest(http.MethodPost, "/api/v1/chat/completions", bytes.NewBufferString(`{"model":"deepseek-v3-storyboard","stream":true,"messages":[{"role":"user","content":"你好"}]}`))
	r1.Header.Set("Authorization", "Bearer "+userJWT)
	w1 := httptest.NewRecorder()
	engine.ServeHTTP(w1, r1)
	if w1.Code != http.StatusOK || !seenChatIncludeUsage || !strings.Contains(w1.Body.String(), "原生 OpenAI Chat 直通") {
		t.Fatalf("openai_chat pass-through failed: code=%d incUsage=%v body=%s", w1.Code, seenChatIncludeUsage, w1.Body.String())
	}

	// 2. OpenAI Responses native pass-through
	r2 := httptest.NewRequest(http.MethodPost, "/api/v1/responses", bytes.NewBufferString(`{"model":"gpt-5","stream":true,"input":"生成分镜","reasoning":{"effort":"medium"}}`))
	r2.Header.Set("Authorization", "Bearer "+userJWT)
	w2 := httptest.NewRecorder()
	engine.ServeHTTP(w2, r2)
	if w2.Code != http.StatusOK || !strings.Contains(w2.Body.String(), `"type":"response.reasoning_text.delta"`) || !strings.Contains(w2.Body.String(), "原生 Responses 直通") {
		t.Fatalf("openai_responses pass-through failed: code=%d body=%s", w2.Code, w2.Body.String())
	}

	// 3. Anthropic Messages native pass-through (authenticated with x-api-key + automatic failover from 502 primary to backup!)
	r3 := httptest.NewRequest(http.MethodPost, "/api/v1/messages", bytes.NewBufferString(`{"model":"claude-sonnet-4","stream":true,"max_tokens":1024,"messages":[{"role":"user","content":"写一段脚本"}]}`))
	r3.Header.Set("x-api-key", userJWT)
	r3.Header.Set("anthropic-version", "2023-06-01")
	w3 := httptest.NewRecorder()
	engine.ServeHTTP(w3, r3)
	if w3.Code != http.StatusOK || seenAnthropicHeader != "sk-upstream-ant-ok" || !strings.Contains(w3.Body.String(), "event: message_start") || !strings.Contains(w3.Body.String(), "原生 Anthropic 直通") {
		t.Fatalf("anthropic_messages pass-through failed: code=%d upstreamKey=%q body=%s", w3.Code, seenAnthropicHeader, w3.Body.String())
	}

	// 4. Google Gemini native pass-through (both /api/v1/models/* and /api/v1beta/models/* authenticated with x-goog-api-key!)
	for _, path := range []string{
		"/api/v1/models/gemini-2.5-pro:streamGenerateContent?alt=sse",
		"/api/v1beta/models/gemini-2.5-pro:streamGenerateContent?alt=sse",
	} {
		r4 := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"contents":[{"role":"user","parts":[{"text":"测试 Gemini 直通"}]}]}`))
		r4.Header.Set("x-goog-api-key", userJWT)
		w4 := httptest.NewRecorder()
		engine.ServeHTTP(w4, r4)
		if w4.Code != http.StatusOK || seenGeminiHeader != "AIza-upstream-gemini" || !strings.Contains(w4.Body.String(), "原生 Gemini 直通") {
			t.Fatalf("gemini_generate pass-through on %s failed: code=%d upstreamKey=%q body=%s", path, w4.Code, seenGeminiHeader, w4.Body.String())
		}
	}

	// Confirm CNY wallet charged cleanly with zero frozen leakage
	_, wallet, _, _ := ct.Billing.GetUserSnapshot(ctx, userPhone)
	if !wallet.FrozenYuan.IsZero() || !wallet.AvailableYuan.LessThan(decimal.RequireFromString("50.00")) {
		t.Fatalf("expected wallet captured cleanly with 0 frozen balance, got %+v", wallet)
	}
}
