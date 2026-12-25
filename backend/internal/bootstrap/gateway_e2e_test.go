package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/bootstrap"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	gatewayservice "halo-canvas/internal/module/gateway/service"
)

func TestUnifiedGatewayAllModalitiesCachedTokensAndReconcile(t *testing.T) {
	var (
		seenChatIncludeUsage bool
		seenAnthropicHeader  string
		seenGeminiHeader     string
		seenViduHeader       string
	)
	var upstreamURL string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/mock-cdn/gen.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nmock-png"))
			return
		case r.Method == http.MethodGet && r.URL.Path == "/mock-cdn/gen.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("\x00\x00\x00\x18ftypmp42mock-video"))
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v1/images/edits" {
			_ = r.ParseMultipartForm(8 << 20)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"` + upstreamURL + `/mock-cdn/gen.png"}]}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
			if strings.Contains(string(body), `"include_usage":true`) {
				seenChatIncludeUsage = true
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{"content":"原生 OpenAI Chat 直通"}}]}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"id":"chatcmpl_1","choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":500,"prompt_tokens_details":{"cached_tokens":600}}}` + "\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))

		case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
			seenAnthropicHeader = r.Header.Get("x-api-key")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"type":"message_start","message":{"id":"msg_1","usage":{"input_tokens":200,"cache_read_input_tokens":800,"output_tokens":1}}}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"原生 Anthropic 直通"}}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":400}}` + "\n\n"))

		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1beta/models/gemini-2.5-pro:streamGenerateContent"):
			seenGeminiHeader = r.Header.Get("x-goog-api-key")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"原生 Gemini 直通"}]}}],"usageMetadata":{"promptTokenCount":1000,"cachedContentTokenCount":500,"candidatesTokenCount":300}}` + "\n\n"))

		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/ent/v2/text2video"):
			seenViduHeader = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"task_id":"vidu_task_888"}`))

		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/ent/v2/tasks/vidu_task_888/creations"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"state":"success","creations":[{"url":"` + upstreamURL + `/mock-cdn/gen.mp4"}]}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	upstreamURL = upstream.URL

	cfg := config.Load()
	cfg.Upload.LocalDir = t.TempDir()
	app, err := bootstrap.Wire(context.Background(), cfg, database.NewMemory())
	if err != nil {
		t.Fatalf("bootstrap.Wire: %v", err)
	}
	defer app.Close()

	// Login as seeded creator user
	loginBody := `{"phone":"` + cfg.InitUserPhone + `","password":"` + cfg.InitUserPassword + `"}`
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed (%d): %s", loginRec.Code, loginRec.Body.String())
	}
	var loginEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
			User        struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &loginEnv); err != nil {
		t.Fatalf("parse login: %v", err)
	}
	token := loginEnv.Data.AccessToken
	userID := loginEnv.Data.User.ID

	// Top up user wallet with ¥20 for multimodal invocations
	ctx := context.Background()
	if _, err := app.Billing.AdjustWalletAdmin(ctx, "", userID, decimal.NewFromInt(20), "e2e test topup"); err != nil {
		t.Fatalf("AdjustWalletAdmin: %v", err)
	}

	// Register live upstream channels pointing to httptest server
	for _, ch := range []struct {
		mod, proto, modelKey, upModel string
	}{
		{"text", "openai_chat", "deepseek-v3-storyboard", "deepseek-chat"},
		{"text", "anthropic_messages", "claude-sonnet-4", "claude-sonnet-4-20250514"},
		{"text", "gemini_generate", "gemini-2.5-pro", "gemini-2.5-pro"},
		{"image", "openai_images", "flux-kontext-pro", "flux-kontext-pro"},
		{"video", "vidu_video", "vidu-q2-turbo", "vidu-q2-turbo"},
	} {
		baseURL := upstream.URL
		if ch.proto == "vidu_video" {
			baseURL = upstream.URL + "/vidu"
		}
		_, err := app.Gateway.UpsertProvider(ctx, "", gatewayservice.ProviderAccount{
			Modality:        ch.mod,
			ProviderCode:    ch.proto,
			Name:            "Live " + ch.proto,
			BaseURL:         baseURL,
			Priority:        100,
			Weight:          100,
			SupportedModels: []string{ch.modelKey},
			ModelMapping:    map[string]string{ch.modelKey: ch.upModel},
			IsActive:        true,
		}, "sk-live-e2e-key-999999")
		if err != nil {
			t.Fatalf("UpsertProvider %s: %v", ch.proto, err)
		}
	}

	// 1. OpenAI Chat SSE with cached tokens
	chatReq := httptest.NewRequest(http.MethodPost, "/gw/v1/chat/completions", strings.NewReader(`{"model":"deepseek-v3-storyboard","stream":true,"messages":[{"role":"user","content":"你好"}]}`))
	chatReq.Header.Set("Authorization", "Bearer "+token)
	chatReq.Header.Set("Content-Type", "application/json")
	chatRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(chatRec, chatReq)
	if chatRec.Code != http.StatusOK || !seenChatIncludeUsage || !strings.Contains(chatRec.Body.String(), "原生 OpenAI Chat 直通") {
		t.Fatalf("OpenAI Chat SSE failed (%d): %s", chatRec.Code, chatRec.Body.String())
	}

	// 2. Anthropic Messages SSE
	antReq := httptest.NewRequest(http.MethodPost, "/gw/v1/messages", strings.NewReader(`{"model":"claude-sonnet-4","stream":true,"max_tokens":512,"messages":[{"role":"user","content":"你好"}]}`))
	antReq.Header.Set("x-api-key", token)
	antReq.Header.Set("Content-Type", "application/json")
	antRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(antRec, antReq)
	if antRec.Code != http.StatusOK || seenAnthropicHeader == "" || !strings.Contains(antRec.Body.String(), "原生 Anthropic 直通") {
		t.Fatalf("Anthropic SSE failed (%d): %s", antRec.Code, antRec.Body.String())
	}

	// 3. Gemini SSE
	gemReq := httptest.NewRequest(http.MethodPost, "/gw/v1beta/models/gemini-2.5-pro:streamGenerateContent?alt=sse", strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"你好"}]}]}`))
	gemReq.Header.Set("x-goog-api-key", token)
	gemReq.Header.Set("Content-Type", "application/json")
	gemRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(gemRec, gemReq)
	if gemRec.Code != http.StatusOK || seenGeminiHeader == "" || !strings.Contains(gemRec.Body.String(), "原生 Gemini 直通") {
		t.Fatalf("Gemini SSE failed (%d): %s", gemRec.Code, gemRec.Body.String())
	}

	// 4. Multipart Image Edit with automatic 30d asset caching
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("model", "flux-kontext-pro")
	_ = mw.WriteField("prompt", "赛博朋克雨夜")
	fw, _ := mw.CreateFormFile("image", "ref.png")
	_, _ = fw.Write([]byte("fake-image-bytes"))
	_ = mw.Close()

	imgReq := httptest.NewRequest(http.MethodPost, "/gw/v1/images/edits", &mpBuf)
	imgReq.Header.Set("Authorization", "Bearer "+token)
	imgReq.Header.Set("Content-Type", mw.FormDataContentType())
	imgRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(imgRec, imgReq)
	if imgRec.Code != http.StatusOK || !strings.Contains(imgRec.Body.String(), "/api/v1/files/") {
		t.Fatalf("Image edits failed or URL not cached (%d): %s", imgRec.Code, imgRec.Body.String())
	}

	// 5. Async Vidu Video Create + Poll Settlement
	vidReq := httptest.NewRequest(http.MethodPost, "/gw/ent/v2/text2video", strings.NewReader(`{"model":"vidu-q2-turbo","prompt":"海浪拍岸"}`))
	vidReq.Header.Set("Authorization", "Bearer "+token)
	vidReq.Header.Set("Content-Type", "application/json")
	vidRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(vidRec, vidReq)
	if vidRec.Code != http.StatusOK || !strings.HasPrefix(seenViduHeader, "Token ") {
		t.Fatalf("Vidu video create failed (%d, hdr=%q): %s", vidRec.Code, seenViduHeader, vidRec.Body.String())
	}

	pollReq := httptest.NewRequest(http.MethodGet, "/gw/ent/v2/tasks/vidu_task_888/creations", nil)
	pollReq.Header.Set("Authorization", "Bearer "+token)
	pollRec := httptest.NewRecorder()
	app.Engine.ServeHTTP(pollRec, pollReq)
	if pollRec.Code != http.StatusOK || !strings.Contains(pollRec.Body.String(), "/api/v1/files/") {
		t.Fatalf("Vidu video poll failed (%d): %s", pollRec.Code, pollRec.Body.String())
	}

	// 6. Full Wallet Ledger & Hold Event Chain Reconciliation MUST have 0 issues!
	report, err := app.Billing.Reconcile(ctx)
	if err != nil {
		t.Fatalf("Reconcile error: %v", err)
	}
	if report.IssueCount != 0 {
		t.Fatalf("expected 0 reconcile issues across all modalities, got %+v", report)
	}
}
