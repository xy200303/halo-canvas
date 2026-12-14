package modelgw

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
	"github.com/shopspring/decimal"
)

func TestAsyncVideoMusicImageLiveAdaptersAnd30DayStorageCache(t *testing.T) {
	vault, _ := crypto.NewAESVaultFromHex("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	tmpDir := t.TempDir()
	storageReg := storage.NewRegistry("http://127.0.0.1:8080", config.UploadConfig{
		Mode:       "local",
		LocalDir:   tmpDir,
		LinkSecret: "test-link-secret-2026",
	}, config.COSConfig{}, config.OSSConfig{})

	var pollHits int32
	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/contents/generations/tasks":
			_, _ = w.Write([]byte(`{"id":"cgt_seedance_001","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/contents/generations/tasks/cgt_seedance_001":
			n := atomic.AddInt32(&pollHits, 1)
			if n < 2 {
				_, _ = w.Write([]byte(`{"id":"cgt_seedance_001","status":"running"}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"cgt_seedance_001","status":"succeeded","content":{"video_url":"` + upstream.URL + `/ephemeral/video.mp4"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/ephemeral/video.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("fake-mp4-binary-stream-2026"))
		case r.Method == http.MethodPost && r.URL.Path == "/suno/submit/music":
			_, _ = w.Write([]byte(`{"code":"success","data":"suno_task_99"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/suno/fetch/suno_task_99":
			_, _ = w.Write([]byte(`{"status":"SUCCESS","data":[{"audio_url":"` + upstream.URL + `/ephemeral/song.mp3"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/ephemeral/song.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("fake-mp3-binary-stream"))
		case r.Method == http.MethodPost && r.URL.Path == "/images/generations":
			b64 := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
			_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + b64 + `"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/t2a_v2":
			hexMP3 := hex.EncodeToString([]byte("fake-minimax-t2a-mp3"))
			_, _ = w.Write([]byte(`{"data":{"audio":"` + hexMP3 + `"},"base_resp":{"status_code":0}}`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/models/gemini-2.5-flash-image:generateContent"):
			b64 := base64.StdEncoding.EncodeToString([]byte("fake-gemini-img-bytes"))
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"` + b64 + `"}}]}}]` + `}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	svc := NewService(vault, "http://127.0.0.1:8080/api/v1/files")
	svc.SetStorageAndDemoMode(storageReg, false)
	ctx := context.Background()

	// 1. Without a live API key and AllowDemoFallback=false, InvokeProvider MUST fail (zero charge in generation service)
	if _, err := svc.InvokeProvider(ctx, UnifiedGenRequest{
		ModelKey: "seedance-1.5-lite", MediaType: "video", Prompt: "test unconfigured",
	}); err == nil {
		t.Fatalf("expected unconfigured channel error when AllowDemoFallback=false")
	}

	assertCached30d := func(mediaURL, expectedBody string) {
		t.Helper()
		u, parseErr := url.Parse(mediaURL)
		if parseErr != nil || u.Path != "/api/v1/files/object" {
			t.Fatalf("expected signed /api/v1/files/object URL, got %s (err=%v)", mediaURL, parseErr)
		}
		key := u.Query().Get("key")
		if !strings.HasPrefix(key, "temp30d/") {
			t.Fatalf("expected temp30d/ object key, got %q in %s", key, mediaURL)
		}
		drv := storageReg.Default()
		raw, readErr := drv.Read(key)
		if readErr != nil || string(raw) != expectedBody {
			t.Fatalf("stored object mismatch for %s: got %q err=%v", key, string(raw), readErr)
		}
	}

	// 2. Configure live Seedance video channel -> async submit + poll + 30-day storage transfer!
	_, err := svc.UpsertProvider(ctx, ProviderAccount{
		Modality:        "video",
		ProviderCode:    "volc_seedance",
		Name:            "Test Live Seedance",
		BaseURL:         upstream.URL,
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"seedance-1.5-lite"},
		IsActive:        true,
	}, "sk-live-volc-test-key")
	if err != nil {
		t.Fatalf("upsert live video provider: %v", err)
	}
	vidRes, err := svc.InvokeProvider(ctx, UnifiedGenRequest{
		ModelKey: "seedance-1.5-lite", MediaType: "video", Prompt: "rainy neon street", Resolution: "720p", DurationSec: 5,
	})
	if err != nil || vidRes == nil {
		t.Fatalf("invoke live seedance video failed: %v", err)
	}
	assertCached30d(vidRes.MediaURL, "fake-mp4-binary-stream-2026")

	// 3. Configure live Suno music channel -> async submit + poll + 30-day storage transfer!
	_, _ = svc.UpsertProvider(ctx, ProviderAccount{
		Modality:        "music",
		ProviderCode:    "suno_music",
		Name:            "Test Live Suno",
		BaseURL:         upstream.URL,
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"suno-v4"},
		IsActive:        true,
	}, "sk-live-suno-key")
	musRes, err := svc.InvokeProvider(ctx, UnifiedGenRequest{
		ModelKey: "suno-v4", MediaType: "music", Prompt: "warm lo-fi piano", DurationSec: 30,
	})
	if err != nil || musRes == nil {
		t.Fatalf("invoke live suno music failed: %v", err)
	}
	assertCached30d(musRes.MediaURL, "fake-mp3-binary-stream")

	// 4. Configure live OpenAI b64_json image channel -> decoded & persisted into 30-day storage!
	_, _ = svc.UpsertProvider(ctx, ProviderAccount{
		Modality:        "image",
		ProviderCode:    "openai_images",
		Name:            "Test Live Image",
		BaseURL:         upstream.URL,
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"flux-kontext-pro"},
		IsActive:        true,
	}, "sk-live-img-key")
	imgRes, err := svc.InvokeProvider(ctx, UnifiedGenRequest{
		ModelKey: "flux-kontext-pro", MediaType: "image", Prompt: "porcelain tea cup",
	})
	if err != nil || imgRes == nil {
		t.Fatalf("invoke live b64_json image failed: %v", err)
	}
	assertCached30d(imgRes.MediaURL, "fake-png-bytes")

	// 5. Configure live MiniMax Speech T2A v2 TTS channel -> hex decoded & persisted into 30-day storage!
	_, _ = svc.UpsertProvider(ctx, ProviderAccount{
		Modality:        "tts",
		ProviderCode:    "minimax_tts",
		Name:            "Test Live MiniMax TTS",
		BaseURL:         upstream.URL,
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"minimax-speech-2.8"},
		IsActive:        true,
	}, "sk-live-mm-tts-key")
	ttsRes, err := svc.InvokeProvider(ctx, UnifiedGenRequest{
		ModelKey: "minimax-speech-2.8", MediaType: "tts", Prompt: "哈喽画布官方配音测试",
	})
	if err != nil || ttsRes == nil {
		t.Fatalf("invoke live minimax_tts failed: %v", err)
	}
	assertCached30d(ttsRes.MediaURL, "fake-minimax-t2a-mp3")

	// 6. Configure live Gemini Image channel -> inlineData decoded & persisted into 30-day storage!
	_, _ = svc.UpsertProvider(ctx, ProviderAccount{
		Modality:        "image",
		ProviderCode:    "gemini_image",
		Name:            "Test Live Gemini Image",
		BaseURL:         upstream.URL + "/v1beta",
		Priority:        99,
		Weight:          100,
		CostFactor:      decimal.RequireFromString("1.00"),
		SupportedModels: []string{"gemini-2.5-flash-image"},
		IsActive:        true,
	}, "AIzaSy-test-gemini-key")
	gemImgRes, err := svc.InvokeProvider(ctx, UnifiedGenRequest{
		ModelKey: "gemini-2.5-flash-image", MediaType: "image", Prompt: "cinematic cyberpunk alley",
	})
	if err != nil || gemImgRes == nil {
		t.Fatalf("invoke live gemini_image failed: %v", err)
	}
	assertCached30d(gemImgRes.MediaURL, "fake-gemini-img-bytes")
}
