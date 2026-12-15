package router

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
	"time"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/shopspring/decimal"
)

func TestUnifiedGatewayAllModalitiesAndNativeProtocols(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var (
		seenChatIncludeUsage bool
		seenAnthropicHeader  string
		seenGeminiHeader     string
		seenViduHeader       string
		seenMultipartModel   string
	)

	var upstreamURL string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/mock-cdn/gen.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nmock-png-payload"))
			return
		case r.Method == http.MethodGet && r.URL.Path == "/mock-cdn/gen.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("\x00\x00\x00\x18ftypmp42mock-video-payload"))
			return
		}

		// Multipart endpoints: /v1/images/edits & /v1/audio/transcriptions
		if r.Method == http.MethodPost && r.URL.Path == "/v1/images/edits" {
			_ = r.ParseMultipartForm(8 << 20)
			seenMultipartModel = r.FormValue("model")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"url":"` + upstreamURL + `/mock-cdn/gen.png"}]}`))
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v1/audio/transcriptions" {
			_ = r.ParseMultipartForm(8 << 20)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"text":"这是一段视频复刻自动提取的台词"}`))
			return
		}

		body, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/fail502/v1/messages":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"overloaded_error","message":"upstream busy"}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
			if strings.Contains(string(body), `"include_usage":true`) {
				seenChatIncludeUsage = true
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"id":"chatcmpl_1","choices":[{"index":0,"delta":{"content":"原生 OpenAI Chat 直通"}}]}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"id":"chatcmpl_1","choices":[],"usage":{"prompt_tokens":50,"completion_tokens":25}}` + "\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))

		case r.Method == http.MethodPost && r.URL.Path == "/v1/responses":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"type":"response.output_text.delta","delta":"原生 Responses 直通"}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"response.completed","response":{"id":"resp_1","usage":{"input_tokens":60,"output_tokens":30}}}` + "\n\n"))

		case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
			seenAnthropicHeader = r.Header.Get("x-api-key")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"type":"message_start","message":{"id":"msg_1","usage":{"input_tokens":40,"output_tokens":1}}}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"原生 Anthropic 直通"}}` + "\n\n"))
			_, _ = w.Write([]byte(`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":20}}` + "\n\n"))

		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1beta/models/gemini-2.5-pro:streamGenerateContent"):
			seenGeminiHeader = r.Header.Get("x-goog-api-key")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(`data: {"candidates":[{"content":{"role":"model","parts":[{"thought":true,"text":"思考"},{"text":"原生 Gemini 直通"}]}}],"usageMetadata":{"promptTokenCount":30,"candidatesTokenCount":15,"thoughtsTokenCount":5}}` + "\n\n"))

		case r.Method == http.MethodPost && r.URL.Path == "/v1/audio/speech":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3-mock-mp3-audio-stream"))

		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/contents/generations/tasks":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"cgt_seedance_001"}`))

		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/contents/generations/tasks/cgt_seedance_001":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"cgt_seedance_001","status":"succeeded","content":{"video_url":"` + upstreamURL + `/mock-cdn/gen.mp4"}}`))

		case r.Method == http.MethodPost && r.URL.Path == "/ent/v2/text2video":
			seenViduHeader = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"task_id":"vidu_task_888"}`))

		case r.Method == http.MethodGet && r.URL.Path == "/ent/v2/tasks/vidu_task_888/creations":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"state":"success","creations":[{"url":"` + upstreamURL + `/mock-cdn/gen.mp4"}]}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	upstreamURL = upstream.URL

	cfg := config.Load()
	cfg.AppBaseURL = "http://halo.local"
	cfg.Upload.Mode = "local"
	cfg.Upload.LocalDir = t.TempDir()
	engine, ct, err := BuildEngine(cfg)
	if err != nil {
		t.Fatalf("build engine failed: %v", err)
	}

	ctx := context.Background()
	userPhone := "13800138999"
	if _, err := ct.Billing.GrantWelcomeBalanceOnce(ctx, userPhone, decimal.RequireFromString("100.00")); err != nil {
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

	mustUpsertProvider := func(acc modelgw.ProviderAccount, key string) {
		if _, uErr := ct.ModelGW.UpsertProvider(ctx, acc, key); uErr != nil {
			t.Fatalf("upsert provider %s failed: %v", acc.Name, uErr)
		}
	}
	mustUpsertModel := func(item modelgw.ModelCatalogItem) {
		if _, uErr := ct.ModelGW.UpsertModel(ctx, item); uErr != nil {
			t.Fatalf("upsert model %s failed: %v", item.ModelKey, uErr)
		}
	}

	// Text channels
	mustUpsertProvider(modelgw.ProviderAccount{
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

	mustUpsertProvider(modelgw.ProviderAccount{
		Modality:        "text",
		ProviderCode:    "openai_responses",
		Name:            "Native OpenAI Responses",
		BaseURL:         upstream.URL + "/v1",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"gpt-4.1"},
		IsActive:        true,
	}, "sk-upstream-responses")
	mustUpsertModel(modelgw.ModelCatalogItem{
		ModelKey:    "gpt-4.1",
		DisplayName: "GPT-4.1",
		MediaType:   "text",
		Protocol:    "openai_responses",
		PricingRule: modelgw.PricingRule{
			Mode:                "token",
			InputPricePerMYuan:  decimal.RequireFromString("14.00"),
			OutputPricePerMYuan: decimal.RequireFromString("56.00"),
			MinChargeYuan:       decimal.RequireFromString("0.01"),
		},
		IsActive: true,
	})

	// Anthropic failover pair (primary 502 -> secondary 200)
	mustUpsertProvider(modelgw.ProviderAccount{
		Modality:        "text",
		ProviderCode:    "anthropic_messages",
		Name:            "Failing Primary Anthropic",
		BaseURL:         upstream.URL + "/fail502/v1",
		Priority:        100,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"claude-sonnet-4"},
		IsActive:        true,
	}, "sk-ant-broken")
	mustUpsertProvider(modelgw.ProviderAccount{
		Modality:        "text",
		ProviderCode:    "anthropic_messages",
		Name:            "Healthy Backup Anthropic",
		BaseURL:         upstream.URL + "/v1",
		Priority:        90,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"claude-sonnet-4"},
		IsActive:        true,
	}, "sk-ant-healthy")
	mustUpsertModel(modelgw.ModelCatalogItem{
		ModelKey:    "claude-sonnet-4",
		DisplayName: "Claude Sonnet 4",
		MediaType:   "text",
		Protocol:    "anthropic_messages",
		PricingRule: modelgw.PricingRule{
			Mode:                "token",
			InputPricePerMYuan:  decimal.RequireFromString("21.00"),
			OutputPricePerMYuan: decimal.RequireFromString("105.00"),
			MinChargeYuan:       decimal.RequireFromString("0.01"),
		},
		IsActive: true,
	})

	// Gemini text
	mustUpsertProvider(modelgw.ProviderAccount{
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
	mustUpsertModel(modelgw.ModelCatalogItem{
		ModelKey:    "gemini-2.5-pro",
		DisplayName: "Gemini 2.5 Pro",
		MediaType:   "text",
		Protocol:    "gemini_generate",
		PricingRule: modelgw.PricingRule{
			Mode:                "token",
			InputPricePerMYuan:  decimal.RequireFromString("10.00"),
			OutputPricePerMYuan: decimal.RequireFromString("40.00"),
			MinChargeYuan:       decimal.RequireFromString("0.01"),
		},
		IsActive: true,
	})

	// Image (openai-image with upstream model mapping)
	mustUpsertProvider(modelgw.ProviderAccount{
		Modality:        "image",
		ProviderCode:    "openai_images",
		Name:            "OpenAI Images Channel",
		BaseURL:         upstream.URL + "/v1",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"flux-kontext-pro"},
		ModelMapping:    map[string]string{"flux-kontext-pro": "gpt-image-1"},
		IsActive:        true,
	}, "sk-upstream-image")

	// Video: Seedance & Vidu
	mustUpsertProvider(modelgw.ProviderAccount{
		Modality:        "video",
		ProviderCode:    "volc_seedance",
		Name:            "Volc Seedance Channel",
		BaseURL:         upstream.URL + "/api/v3",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"seedance-1.5-lite"},
		IsActive:        true,
	}, "ark-live-key")
	mustUpsertProvider(modelgw.ProviderAccount{
		Modality:        "video",
		ProviderCode:    "vidu_video",
		Name:            "Vidu Channel",
		BaseURL:         upstream.URL + "/ent/v2",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"vidu-q2"},
		IsActive:        true,
	}, "vidu-live-key")
	mustUpsertModel(modelgw.ModelCatalogItem{
		ModelKey:    "vidu-q2",
		DisplayName: "Vidu Q2",
		MediaType:   "video",
		Protocol:    "vidu_video",
		PricingRule: modelgw.PricingRule{
			Mode:          "fixed",
			BasePriceYuan: decimal.RequireFromString("1.50"),
		},
		IsActive: true,
	})

	// Audio TTS & ASR
	mustUpsertProvider(modelgw.ProviderAccount{
		Modality:        "tts",
		ProviderCode:    "openai_speech",
		Name:            "OpenAI Speech Channel",
		BaseURL:         upstream.URL + "/v1",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"minimax-speech-2.8"},
		IsActive:        true,
	}, "sk-upstream-tts")
	mustUpsertProvider(modelgw.ProviderAccount{
		Modality:        "asr",
		ProviderCode:    "openai_transcriptions",
		Name:            "SenseVoice ASR Channel",
		BaseURL:         upstream.URL + "/v1",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"sensevoice-asr-cloud"},
		IsActive:        true,
	}, "sk-upstream-asr")

	// 0. Verify GET /api/v1/models emits native Infinite Canvas script_id values
	modelsReq := httptest.NewRequest(http.MethodGet, "/api/v1/models", nil)
	modelsReq.Header.Set("Authorization", "Bearer "+userJWT)
	modelsRec := httptest.NewRecorder()
	engine.ServeHTTP(modelsRec, modelsReq)
	if modelsRec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/models status = %d, body = %s", modelsRec.Code, modelsRec.Body.String())
	}
	var modelsEnv struct {
		Data []modelgw.ModelCatalogItem `json:"data"`
	}
	if err := json.Unmarshal(modelsRec.Body.Bytes(), &modelsEnv); err != nil {
		t.Fatalf("unmarshal models failed: %v", err)
	}
	scriptByModel := make(map[string]string, len(modelsEnv.Data))
	for _, m := range modelsEnv.Data {
		scriptByModel[m.ModelKey] = m.ScriptID
	}
	wantScripts := map[string]string{
		"deepseek-v3-storyboard": "openai-chat-text",
		"gpt-4.1":                "openai-text",
		"claude-sonnet-4":        "anthropic-text",
		"gemini-2.5-pro":         "gemini-text",
		"flux-kontext-pro":       "openai-image",
		"seedance-1.5-lite":      "seedance-video",
		"vidu-q2":                "vidu-video",
		"minimax-speech-2.8":     "openai-audio",
	}
	for mk, wantScript := range wantScripts {
		if got := scriptByModel[mk]; got != wantScript {
			t.Fatalf("model %s script_id = %q, want %q", mk, got, wantScript)
		}
	}

	// 1. Text protocols under /gw/*
	doJSON := func(method, path string, headers map[string]string, payload string) *httptest.ResponseRecorder {
		var rdr io.Reader
		if payload != "" {
			rdr = bytes.NewBufferString(payload)
		}
		req := httptest.NewRequest(method, path, rdr)
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	chatRec := doJSON(http.MethodPost, "/gw/v1/chat/completions", map[string]string{
		"Authorization": "Bearer " + userJWT,
	}, `{"model":"deepseek-v3-storyboard","stream":true,"messages":[{"role":"user","content":"测试分镜"}]}`)
	if chatRec.Code != http.StatusOK || !strings.Contains(chatRec.Body.String(), "原生 OpenAI Chat 直通") || !seenChatIncludeUsage {
		t.Fatalf("openai chat gw failed: status=%d includeUsage=%v body=%s", chatRec.Code, seenChatIncludeUsage, chatRec.Body.String())
	}

	respRec := doJSON(http.MethodPost, "/gw/v1/responses", map[string]string{
		"Authorization": "Bearer " + userJWT,
	}, `{"model":"gpt-4.1","stream":true,"input":"测试 Responses"}`)
	if respRec.Code != http.StatusOK || !strings.Contains(respRec.Body.String(), "原生 Responses 直通") {
		t.Fatalf("openai responses gw failed: status=%d body=%s", respRec.Code, respRec.Body.String())
	}

	antRec := doJSON(http.MethodPost, "/gw/v1/messages", map[string]string{
		"x-api-key":         userJWT,
		"anthropic-version": "2023-06-01",
	}, `{"model":"claude-sonnet-4","stream":true,"max_tokens":1024,"messages":[{"role":"user","content":"测试 Anthropic"}]}`)
	if antRec.Code != http.StatusOK || !strings.Contains(antRec.Body.String(), "原生 Anthropic 直通") || seenAnthropicHeader != "sk-ant-healthy" {
		t.Fatalf("anthropic gw failover failed: status=%d key=%q body=%s", antRec.Code, seenAnthropicHeader, antRec.Body.String())
	}

	gemRec := doJSON(http.MethodPost, "/gw/v1beta/models/gemini-2.5-pro:streamGenerateContent?alt=sse", map[string]string{
		"x-goog-api-key": userJWT,
	}, `{"contents":[{"role":"user","parts":[{"text":"测试 Gemini"}]}]}`)
	if gemRec.Code != http.StatusOK || !strings.Contains(gemRec.Body.String(), "原生 Gemini 直通") || seenGeminiHeader != "AIza-upstream-gemini" {
		t.Fatalf("gemini gw failed: status=%d key=%q body=%s", gemRec.Code, seenGeminiHeader, gemRec.Body.String())
	}

	// 2. Multipart Image Edits + 30-day remote image URL caching
	var imgBuf bytes.Buffer
	imgMW := multipart.NewWriter(&imgBuf)
	_ = imgMW.WriteField("model", "flux-kontext-pro")
	_ = imgMW.WriteField("prompt", "赛博朋克霓虹雨夜")
	_ = imgMW.WriteField("n", "1")
	fw, _ := imgMW.CreateFormFile("image", "ref.png")
	_, _ = fw.Write([]byte("fake-image-bytes"))
	_ = imgMW.Close()

	imgReq := httptest.NewRequest(http.MethodPost, "/gw/v1/images/edits", &imgBuf)
	imgReq.Header.Set("Content-Type", imgMW.FormDataContentType())
	imgReq.Header.Set("Authorization", "Bearer "+userJWT)
	imgRec := httptest.NewRecorder()
	engine.ServeHTTP(imgRec, imgReq)
	if imgRec.Code != http.StatusOK {
		t.Fatalf("image edits gw failed: status=%d body=%s", imgRec.Code, imgRec.Body.String())
	}
	if seenMultipartModel != "gpt-image-1" {
		t.Fatalf("expected multipart model rewritten to gpt-image-1, got %q", seenMultipartModel)
	}
	if !strings.Contains(imgRec.Body.String(), "http://halo.local/api/v1/files/object?") || !strings.Contains(imgRec.Body.String(), "key=temp30d") {
		t.Fatalf("expected 30d cached image URL in response, got %s", imgRec.Body.String())
	}

	// 3. Audio TTS (/gw/v1/audio/speech) & Whisper ASR (/gw/v1/audio/transcriptions)
	ttsRec := doJSON(http.MethodPost, "/gw/v1/audio/speech", map[string]string{
		"Authorization": "Bearer " + userJWT,
	}, `{"model":"minimax-speech-2.8","input":"你好，欢迎来到哈喽画布","voice":"alloy"}`)
	if ttsRec.Code != http.StatusOK || !strings.HasPrefix(ttsRec.Body.String(), "ID3-mock-mp3") {
		t.Fatalf("audio speech gw failed: status=%d body=%s", ttsRec.Code, ttsRec.Body.String())
	}

	var asrBuf bytes.Buffer
	asrMW := multipart.NewWriter(&asrBuf)
	_ = asrMW.WriteField("model", "sensevoice-asr-cloud")
	afw, _ := asrMW.CreateFormFile("file", "clip.wav")
	_, _ = afw.Write([]byte("RIFF-mock-wav"))
	_ = asrMW.Close()

	asrReq := httptest.NewRequest(http.MethodPost, "/gw/v1/audio/transcriptions", &asrBuf)
	asrReq.Header.Set("Content-Type", asrMW.FormDataContentType())
	asrReq.Header.Set("Authorization", "Bearer "+userJWT)
	asrRec := httptest.NewRecorder()
	engine.ServeHTTP(asrRec, asrReq)
	if asrRec.Code != http.StatusOK || !strings.Contains(asrRec.Body.String(), "自动提取的台词") {
		t.Fatalf("audio transcriptions gw failed: status=%d body=%s", asrRec.Code, asrRec.Body.String())
	}

	// 4. Two-Phase Async Video (Seedance & Vidu with Authorization: Token <jwt>)
	vidCreateRec := doJSON(http.MethodPost, "/gw/api/v3/contents/generations/tasks", map[string]string{
		"Authorization": "Bearer " + userJWT,
	}, `{"model":"seedance-1.5-lite","content":[{"type":"text","text":"航拍雪山日出"}],"resolution":"720p","duration":5}`)
	if vidCreateRec.Code != http.StatusOK || !strings.Contains(vidCreateRec.Body.String(), "cgt_seedance_001") {
		t.Fatalf("seedance create gw failed: status=%d body=%s", vidCreateRec.Code, vidCreateRec.Body.String())
	}

	// While video is in flight, frozen_yuan must be positive!
	_, walletMid, _, _ := ct.Billing.GetUserSnapshot(ctx, userPhone)
	if !walletMid.FrozenYuan.IsPositive() {
		t.Fatalf("expected positive frozen_yuan while async video is running, got %s", walletMid.FrozenYuan.String())
	}

	vidPollRec := doJSON(http.MethodGet, "/gw/api/v3/contents/generations/tasks/cgt_seedance_001", map[string]string{
		"Authorization": "Bearer " + userJWT,
	}, "")
	if vidPollRec.Code != http.StatusOK || !strings.Contains(vidPollRec.Body.String(), "http://halo.local/api/v1/files/object?") || !strings.Contains(vidPollRec.Body.String(), "key=temp30d") {
		t.Fatalf("seedance poll gw failed: status=%d body=%s", vidPollRec.Code, vidPollRec.Body.String())
	}

	// Vidu uses native `Authorization: Token <apiKey>`!
	viduCreateRec := doJSON(http.MethodPost, "/gw/ent/v2/text2video", map[string]string{
		"Authorization": "Token " + userJWT,
	}, `{"model":"vidu-q2","prompt":"水墨青龙破云","duration":5,"resolution":"720p"}`)
	if viduCreateRec.Code != http.StatusOK || !strings.Contains(viduCreateRec.Body.String(), "vidu_task_888") {
		t.Fatalf("vidu create gw failed: status=%d body=%s", viduCreateRec.Code, viduCreateRec.Body.String())
	}
	if seenViduHeader == "" {
		t.Fatalf("expected upstream Vidu auth header to be set")
	}
	viduPollRec := doJSON(http.MethodGet, "/gw/ent/v2/tasks/vidu_task_888/creations", map[string]string{
		"Authorization": "Token " + userJWT,
	}, "")
	if viduPollRec.Code != http.StatusOK || !strings.Contains(viduPollRec.Body.String(), "temp30d") {
		t.Fatalf("vidu poll gw failed: status=%d body=%s", viduPollRec.Code, viduPollRec.Body.String())
	}

	// Verify all holds captured (frozen_yuan == 0) and 9 succeeded call records in Admin Ledger
	_, walletEnd, _, _ := ct.Billing.GetUserSnapshot(ctx, userPhone)
	if !walletEnd.FrozenYuan.IsZero() {
		t.Fatalf("expected frozen_yuan == 0 after async video completion, got %s", walletEnd.FrozenYuan.String())
	}
	if !walletEnd.AvailableYuan.LessThan(decimal.RequireFromString("100.00")) {
		t.Fatalf("expected available_yuan deducted, got %s", walletEnd.AvailableYuan.String())
	}
	tasks, err := ct.Generation.ListUserTasks(ctx, userPhone)
	if err != nil {
		t.Fatalf("list user tasks failed: %v", err)
	}
	if len(tasks) != 9 {
		t.Fatalf("expected 9 recorded gateway calls across all modalities, got %d", len(tasks))
	}
	for _, tk := range tasks {
		if tk.Status != "succeeded" {
			t.Fatalf("expected task %s (%s) succeeded, got %s (%s)", tk.ID, tk.ModelKey, tk.Status, tk.ErrorMessage)
		}
	}

	// 5. Verify 1-hop binary upload POST /api/v1/files/upload and public GET /api/v1/prompts/feed
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/files/upload", bytes.NewBufferString("PNG-RAW-BINARY"))
	upReq.Header.Set("Authorization", "Bearer "+userJWT)
	upReq.Header.Set("Content-Type", "image/png")
	upReq.Header.Set("X-File-Scene", "temp30d")
	upRec := httptest.NewRecorder()
	engine.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK || !strings.Contains(upRec.Body.String(), "public_url") {
		t.Fatalf("1-hop binary upload failed: status=%d body=%s", upRec.Code, upRec.Body.String())
	}

	feedReq := httptest.NewRequest(http.MethodGet, "/api/v1/prompts/feed", nil)
	feedRec := httptest.NewRecorder()
	engine.ServeHTTP(feedRec, feedReq)
	if feedRec.Code != http.StatusOK {
		t.Fatalf("public prompts feed failed: status=%d body=%s", feedRec.Code, feedRec.Body.String())
	}
}
