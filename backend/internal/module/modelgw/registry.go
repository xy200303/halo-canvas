package modelgw

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type UnifiedGenRequest struct {
	ModelKey    string   `json:"model_key"`
	MediaType   string   `json:"media_type"`
	Prompt      string   `json:"prompt"`
	Resolution  string   `json:"resolution"`
	DurationSec int      `json:"duration_sec"`
	MaxTokens   int      `json:"max_tokens,omitempty"`
	Voice       string   `json:"voice,omitempty"`
	Speed       float64  `json:"speed,omitempty"`
	InputImages []string `json:"input_images,omitempty"`
	InputAudio  string   `json:"input_audio,omitempty"`
}

type RouteAttempt struct {
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Protocol    string `json:"protocol"`
	Priority    int    `json:"priority"`
	Weight      int    `json:"weight"`
	Status      string `json:"status"` // "succeeded" | "failed"
	LatencyMs   int    `json:"latency_ms"`
	Error       string `json:"error,omitempty"`
}

type ProviderResult struct {
	UpstreamTaskID   string          `json:"upstream_task_id"`
	MediaURL         string          `json:"media_url"`
	ThumbnailURL     string          `json:"thumbnail_url,omitempty"`
	TextOutput       string          `json:"text_output,omitempty"`
	DurationMs       int             `json:"duration_ms,omitempty"`
	LatencyMs        int             `json:"latency_ms,omitempty"`
	PromptTokens     int             `json:"prompt_tokens,omitempty"`
	CompletionTokens int             `json:"completion_tokens,omitempty"`
	ChannelID        string          `json:"channel_id,omitempty"`
	ChannelName      string          `json:"channel_name,omitempty"`
	Protocol         string          `json:"protocol,omitempty"`
	UpstreamModelID  string          `json:"upstream_model_id,omitempty"`
	CostFactor       decimal.Decimal `json:"cost_factor"`
	RouteAttempts    []RouteAttempt  `json:"route_attempts,omitempty"`
	Raw              map[string]any  `json:"raw,omitempty"`
}

// ModelProvider defines the pluggable protocol adapter interface (Open-Closed Principle).
type ModelProvider interface {
	Code() string
	Execute(ctx context.Context, account ProviderAccount, decryptedKey string, req UnifiedGenRequest) (*ProviderResult, error)
}

type ProviderAccount struct {
	ID              string            `json:"id"`
	Modality        string            `json:"modality"`      // "text" | "image" | "video" | "audio"
	ProviderCode    string            `json:"provider_code"` // underlying protocol code
	Protocol        string            `json:"protocol"`      // synced alias of ProviderCode
	VendorPreset    string            `json:"vendor_preset,omitempty"`
	Name            string            `json:"name"`
	BaseURL         string            `json:"base_url"`
	MaskedAPIKey    string            `json:"masked_api_key"`
	KeyCount        int               `json:"key_count"`
	Priority        int               `json:"priority"`
	Weight          int               `json:"weight"`
	QPSLimit        int               `json:"qps_limit"`
	CostFactor      decimal.Decimal   `json:"cost_factor"`
	SupportedModels []string          `json:"supported_models"`
	ModelMapping    map[string]string `json:"model_mapping"`
	IsActive        bool              `json:"is_active"`
	SuccessCount    int64             `json:"success_count"`
	FailureCount    int64             `json:"failure_count"`
	AvgLatencyMs    int               `json:"avg_latency_ms"`
	CooldownUntil   *time.Time        `json:"cooldown_until,omitempty"`
	HealthStatus    string            `json:"health_status"` // "healthy" | "cooldown" | "disabled"
	encryptedAPIKey string
	keyCursor       uint64
}

type BoundChannelBrief struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Protocol     string          `json:"protocol"`
	Priority     int             `json:"priority"`
	Weight       int             `json:"weight"`
	CostFactor   decimal.Decimal `json:"cost_factor"`
	HealthStatus string          `json:"health_status"`
}

type ProviderProbeResult struct {
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Protocol    string `json:"protocol"`
	Reachable   bool   `json:"reachable"`
	LatencyMs   int    `json:"latency_ms"`
	StatusText  string `json:"status_text"`
}

type PricingMatrixRow struct {
	Resolution       string          `json:"resolution"`
	DurationSec      int             `json:"duration_sec"`
	PriceYuan        decimal.Decimal `json:"price_yuan"`
	UpstreamCostYuan decimal.Decimal `json:"upstream_cost_yuan"`
	MinTierLevel     int             `json:"min_tier_level,omitempty"`
}

type PricingRule struct {
	Mode                       string             `json:"mode"` // "fixed" | "matrix" | "token" | "char"
	BasePriceYuan              decimal.Decimal    `json:"base_price_yuan"`
	UpstreamCostYuan           decimal.Decimal    `json:"upstream_cost_yuan"`
	Rules                      []PricingMatrixRow `json:"rules,omitempty"`
	InputPricePerMYuan         decimal.Decimal    `json:"input_price_per_m_yuan"`
	OutputPricePerMYuan        decimal.Decimal    `json:"output_price_per_m_yuan"`
	UpstreamInputCostPerMYuan  decimal.Decimal    `json:"upstream_input_cost_per_m_yuan"`
	UpstreamOutputCostPerMYuan decimal.Decimal    `json:"upstream_output_cost_per_m_yuan"`
	FallbackPriceYuan          decimal.Decimal    `json:"fallback_price_yuan"`
	PricePerKCharsYuan         decimal.Decimal    `json:"price_per_k_chars_yuan"`
	UpstreamCostPerKCharsYuan  decimal.Decimal    `json:"upstream_cost_per_k_chars_yuan"`
	MinChargeYuan              decimal.Decimal    `json:"min_charge_yuan"`
}

type ModelCapabilities struct {
	Resolutions    []string `json:"resolutions,omitempty"`
	DurationsSec   []int    `json:"durations_sec,omitempty"`
	FirstLastFrame bool     `json:"first_last_frame,omitempty"`
	MaxRefImages   int      `json:"max_ref_images,omitempty"`
}

type ModelCatalogItem struct {
	ID                      string              `json:"id"`
	ModelKey                string              `json:"model_key"`
	DisplayName             string              `json:"display_name"`
	DisplayNameI18n         map[string]string   `json:"display_name_i18n"`
	MediaType               string              `json:"media_type"`
	ProviderAccountID       string              `json:"provider_account_id"`
	ProviderCode            string              `json:"provider_code"`
	UpstreamModelID         string              `json:"upstream_model_id"`
	MinTierLevel            int                 `json:"min_tier_level"`
	AllowedPlanCodes        []string            `json:"allowed_plan_codes"`
	Capabilities            ModelCapabilities   `json:"capabilities"`
	PricingRule             PricingRule         `json:"pricing_rule"`
	FollowDefaultMultiplier bool                `json:"follow_default_multiplier"`
	CustomMultiplier        *decimal.Decimal    `json:"custom_multiplier,omitempty"`
	EffectiveMultiplier     string              `json:"effective_multiplier"`
	PriceSyncSource         string              `json:"price_sync_source"`
	PriceUpdatedAt          *time.Time          `json:"price_updated_at,omitempty"`
	ActiveChannelCount      int                 `json:"active_channel_count"`
	HasLiveChannel          bool                `json:"has_live_channel"`
	BoundChannels           []BoundChannelBrief `json:"bound_channels"`
	LockedByTier            bool                `json:"locked_by_tier"`
	SortOrder               int                 `json:"sort_order"`
	IsActive                bool                `json:"is_active"`
}

type PriceEstimate struct {
	ModelKey         string          `json:"model_key"`
	PricingMode      string          `json:"pricing_mode"`
	BaseYuan         decimal.Decimal `json:"base_yuan"`
	DiscountRate     string          `json:"discount_rate"`
	FinalYuan        decimal.Decimal `json:"final_yuan"`
	UpstreamCostYuan decimal.Decimal `json:"upstream_cost_yuan"`
}

type ChatRouteCandidate struct {
	ChannelID       string
	ChannelName     string
	Protocol        string
	Priority        int
	Weight          int
	BaseURL         string
	APIKey          string
	UpstreamModelID string
	CostFactor      decimal.Decimal
	IsLive          bool
}

type Contract interface {
	RegisterProvider(p ModelProvider)
	ListModelsForUser(ctx context.Context, locale string, userTier int, userPlanCode string) ([]ModelCatalogItem, error)
	ListAllModelsAdmin(ctx context.Context) ([]ModelCatalogItem, error)
	UpsertModel(ctx context.Context, item ModelCatalogItem) (ModelCatalogItem, error)
	DeleteModel(ctx context.Context, modelKey string) error
	ListProvidersAdmin(ctx context.Context) ([]ProviderAccount, error)
	UpsertProvider(ctx context.Context, acc ProviderAccount, plainAPIKey string) (ProviderAccount, error)
	DeleteProvider(ctx context.Context, id string) error
	ProbeProvider(ctx context.Context, id string) (*ProviderProbeResult, error)
	EstimateAndAuthorize(ctx context.Context, req UnifiedGenRequest, userTier int, userPlanCode, discountRate string) (*PriceEstimate, error)
	SettleTokenCharge(ctx context.Context, modelKey, discountRate string, promptTokens, completionTokens int) (*PriceEstimate, error)
	InvokeProvider(ctx context.Context, req UnifiedGenRequest) (*ProviderResult, error)
	ResolveChatUpstream(ctx context.Context, modelKey string) (baseURL, plainAPIKey, upstreamModelID string, isLive bool, err error)
	ResolveChatRoutes(ctx context.Context, modelKey string) ([]ChatRouteCandidate, error)
	RecordRouteOutcome(channelID string, succeeded bool, latencyMs int)
	GetPresets(modality string) PresetsCatalog
	ListPublicBenchmarks(modality string) []PublicModelBenchmark
	GetPricingSyncConfig() PricingSyncConfig
	UpdatePricingSyncConfig(ctx context.Context, in PricingSyncConfig, recalculateFollowing bool) (PricingSyncConfig, int, error)
	PreviewPublicPriceSync(ctx context.Context, refreshRemote bool) (*PricingSyncPreview, error)
	ApplyPublicPriceSync(ctx context.Context, selectedModelKeys []string) (*PricingSyncResult, error)
}

func dec(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Zero
	}
	return d
}

type declarativeProvider struct {
	code              string
	mediaHost         string
	storage           *storage.Registry
	allowDemoFallback bool
}

func (p *declarativeProvider) Code() string { return p.code }

func (p *declarativeProvider) Execute(ctx context.Context, acc ProviderAccount, decryptedKey string, req UnifiedGenRequest) (*ProviderResult, error) {
	isLiveKey := decryptedKey != "" && decryptedKey != "sk-seed-placeholder-configure-in-admin" && strings.HasPrefix(acc.BaseURL, "http")
	if isLiveKey {
		liveRes, liveOK, hardErr := p.tryLiveHTTPInvoke(ctx, acc, decryptedKey, req)
		if hardErr != nil {
			return nil, hardErr
		}
		if liveOK {
			return liveRes, nil
		}
		if !p.allowDemoFallback {
			return nil, errors.New("upstream channel returned no media result for protocol " + p.code)
		}
	} else if !p.allowDemoFallback {
		return nil, errors.New("MODEL_CHANNEL_UNCONFIGURED: 官方模型通道「" + acc.Name + "」尚未在运营后台填入真实上游 API Key，本次调用不扣费")
	}

	taskID := p.code + "_" + uuid.NewString()[:12]
	ext := "mp4"
	switch NormalizeModality(req.MediaType) {
	case "image":
		ext = "png"
	case "asr":
		outText := "已通过哈喽官方云端完成语音识别：" + req.Prompt
		return &ProviderResult{
			UpstreamTaskID:   taskID,
			TextOutput:       outText,
			PromptTokens:     max(1, utf8.RuneCountInString(strings.TrimSpace(req.Prompt))),
			CompletionTokens: max(1, utf8.RuneCountInString(outText)),
			Raw:              map[string]any{"provider": p.code, "status": "succeeded"},
		}, nil
	case "music":
		durSec := req.DurationSec
		if durSec <= 0 {
			durSec = 30
		}
		durMs := durSec * 1000
		return &ProviderResult{
			UpstreamTaskID: taskID,
			MediaURL:       p.mediaHost + "/demo-asset/sample.mp3?task=" + taskID + "&dur_ms=" + strconv.Itoa(durMs),
			DurationMs:     durMs,
			Raw:            map[string]any{"provider": p.code, "modality": "music"},
		}, nil
	case "tts":
		ext = "wav"
		charCount := max(1, utf8.RuneCountInString(strings.TrimSpace(req.Prompt)))
		spd := req.Speed
		if spd < 0.5 || spd > 2.0 {
			spd = 1.0
		}
		durMs := int(math.Max(1500, math.Min(25000, (float64(charCount)/(4.2*spd))*1000)))
		return &ProviderResult{
			UpstreamTaskID: taskID,
			MediaURL:       p.mediaHost + "/demo-asset/sample." + ext + "?task=" + taskID + "&dur_ms=" + strconv.Itoa(durMs),
			DurationMs:     durMs,
			Raw:            map[string]any{"provider": p.code, "voice": req.Voice},
		}, nil
	case "text":
		outText := "已通过哈喽官方云端完成处理：" + req.Prompt
		return &ProviderResult{
			UpstreamTaskID:   taskID,
			TextOutput:       outText,
			PromptTokens:     max(1, utf8.RuneCountInString(strings.TrimSpace(req.Prompt))),
			CompletionTokens: max(1, utf8.RuneCountInString(outText)),
			Raw:              map[string]any{"provider": p.code, "status": "succeeded"},
		}, nil
	}
	return &ProviderResult{
		UpstreamTaskID: taskID,
		MediaURL:       p.mediaHost + "/demo-asset/sample." + ext + "?task=" + taskID,
		ThumbnailURL:   p.mediaHost + "/demo-asset/sample.png?task=" + taskID,
		DurationMs:     max(req.DurationSec, 4) * 1000,
		Raw:            map[string]any{"provider": p.code, "resolution": req.Resolution},
	}, nil
}

func (p *declarativeProvider) tryLiveHTTPInvoke(ctx context.Context, acc ProviderAccount, apiKey string, req UnifiedGenRequest) (*ProviderResult, bool, error) {
	base := strings.TrimRight(acc.BaseURL, "/")
	httpc := &http.Client{Timeout: 45 * time.Second}

	switch NormalizeModality(req.MediaType) {
	case "text":
		if p.code == "gemini_generate" {
			gBase := base
			if !strings.Contains(gBase, "/v1") {
				gBase += "/v1beta"
			}
			cleanModel := strings.TrimPrefix(req.ModelKey, "models/")
			payload, _ := json.Marshal(map[string]any{
				"contents": []map[string]any{
					{"role": "user", "parts": []map[string]any{{"text": req.Prompt}}},
				},
			})
			httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, gBase+"/models/"+cleanModel+":generateContent?key="+apiKey, bytes.NewReader(payload))
			if err != nil {
				return nil, false, err
			}
			httpReq.Header.Set("Content-Type", "application/json")
			httpReq.Header.Set("x-goog-api-key", apiKey)
			resp, err := httpc.Do(httpReq)
			if err != nil {
				return nil, false, err
			}
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				return nil, false, errors.New("upstream gemini HTTP " + strconv.Itoa(resp.StatusCode))
			}
			if resp.StatusCode >= 300 {
				return nil, false, nil
			}
			rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			var parsed struct {
				Candidates []struct {
					Content struct {
						Parts []struct {
							Text string `json:"text"`
						} `json:"parts"`
					} `json:"content"`
				} `json:"candidates"`
				UsageMetadata struct {
					PromptTokenCount     int `json:"promptTokenCount"`
					CandidatesTokenCount int `json:"candidatesTokenCount"`
				} `json:"usageMetadata"`
			}
			if json.Unmarshal(rawBytes, &parsed) == nil && len(parsed.Candidates) > 0 && len(parsed.Candidates[0].Content.Parts) > 0 {
				var sb strings.Builder
				for _, pt := range parsed.Candidates[0].Content.Parts {
					sb.WriteString(pt.Text)
				}
				txt := sb.String()
				if txt != "" {
					return &ProviderResult{
						UpstreamTaskID:   "gemini_" + uuid.NewString()[:10],
						TextOutput:       txt,
						PromptTokens:     max(1, parsed.UsageMetadata.PromptTokenCount),
						CompletionTokens: max(1, parsed.UsageMetadata.CandidatesTokenCount),
						Raw:              map[string]any{"provider": p.code, "live": true},
					}, true, nil
				}
			}
			return nil, false, nil
		}

		if p.code == "anthropic_messages" {
			payload, _ := json.Marshal(map[string]any{
				"model":      req.ModelKey,
				"max_tokens": 2048,
				"messages": []map[string]string{
					{"role": "user", "content": req.Prompt},
				},
			})
			httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/messages", bytes.NewReader(payload))
			if err != nil {
				return nil, false, err
			}
			httpReq.Header.Set("Content-Type", "application/json")
			httpReq.Header.Set("x-api-key", apiKey)
			httpReq.Header.Set("anthropic-version", "2023-06-01")
			resp, err := httpc.Do(httpReq)
			if err != nil {
				return nil, false, err
			}
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				return nil, false, errors.New("upstream anthropic HTTP " + strconv.Itoa(resp.StatusCode))
			}
			if resp.StatusCode >= 300 {
				return nil, false, nil
			}
			rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			var parsed struct {
				ID      string `json:"id"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				Usage struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			}
			if json.Unmarshal(rawBytes, &parsed) == nil && len(parsed.Content) > 0 {
				txt := parsed.Content[0].Text
				return &ProviderResult{
					UpstreamTaskID:   parsed.ID,
					TextOutput:       txt,
					PromptTokens:     max(1, parsed.Usage.InputTokens),
					CompletionTokens: max(1, parsed.Usage.OutputTokens),
					Raw:              map[string]any{"provider": p.code, "live": true},
				}, true, nil
			}
			return nil, false, nil
		}

		endpoint := base + "/chat/completions"
		bodyObj := map[string]any{
			"model": req.ModelKey,
			"messages": []map[string]string{
				{"role": "user", "content": req.Prompt},
			},
		}
		if p.code == "openai_responses" {
			endpoint = base + "/responses"
			bodyObj = map[string]any{
				"model": req.ModelKey,
				"input": req.Prompt,
			}
		}
		payload, _ := json.Marshal(bodyObj)
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, false, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
		resp, err := httpc.Do(httpReq)
		if err != nil {
			return nil, false, err
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			return nil, false, errors.New("upstream HTTP " + strconv.Itoa(resp.StatusCode))
		}
		if resp.StatusCode >= 300 {
			return nil, false, nil
		}
		rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		var parsed struct {
			ID         string `json:"id"`
			OutputText string `json:"output_text"`
			Choices    []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				InputTokens      int `json:"input_tokens"`
				OutputTokens     int `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(rawBytes, &parsed) == nil {
			content := parsed.OutputText
			if content == "" && len(parsed.Choices) > 0 {
				content = parsed.Choices[0].Message.Content
			}
			if content != "" {
				pTok := max(parsed.Usage.PromptTokens, parsed.Usage.InputTokens)
				cTok := max(parsed.Usage.CompletionTokens, parsed.Usage.OutputTokens)
				if pTok <= 0 {
					pTok = max(1, utf8.RuneCountInString(strings.TrimSpace(req.Prompt)))
				}
				if cTok <= 0 {
					cTok = max(1, utf8.RuneCountInString(content))
				}
				return &ProviderResult{
					UpstreamTaskID:   parsed.ID,
					TextOutput:       content,
					PromptTokens:     pTok,
					CompletionTokens: cTok,
					Raw:              map[string]any{"provider": p.code, "live": true},
				}, true, nil
			}
		}

	case "image":
		return p.invokeLiveImage(ctx, base, apiKey, req)

	case "video":
		return p.invokeLiveVideo(ctx, base, apiKey, req)

	case "music":
		return p.invokeLiveMusic(ctx, base, apiKey, req)

	case "tts":
		return p.invokeLiveTTS(ctx, base, apiKey, req)

	case "asr":
		rawAudio, fileName, decodeOK := decodeAudioInputBytes(ctx, httpc, req.InputAudio)
		if !decodeOK || len(rawAudio) == 0 {
			return nil, false, nil
		}
		var formBuf bytes.Buffer
		mw := multipart.NewWriter(&formBuf)
		_ = mw.WriteField("model", req.ModelKey)
		fw, fErr := mw.CreateFormFile("file", fileName)
		if fErr != nil {
			return nil, false, fErr
		}
		_, _ = fw.Write(rawAudio)
		_ = mw.Close()

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/audio/transcriptions", &formBuf)
		if err != nil {
			return nil, false, err
		}
		httpReq.Header.Set("Content-Type", mw.FormDataContentType())
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
		resp, err := httpc.Do(httpReq)
		if err != nil {
			return nil, false, err
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			return nil, false, errors.New("upstream asr HTTP " + strconv.Itoa(resp.StatusCode))
		}
		if resp.StatusCode >= 300 {
			return nil, false, nil
		}
		respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		var parsed struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(respBytes, &parsed) == nil && strings.TrimSpace(parsed.Text) != "" {
			txt := strings.TrimSpace(parsed.Text)
			return &ProviderResult{
				UpstreamTaskID:   p.code + "_" + uuid.NewString()[:10],
				TextOutput:       txt,
				PromptTokens:     1,
				CompletionTokens: max(1, utf8.RuneCountInString(txt)),
				Raw:              map[string]any{"provider": p.code, "live": true, "text": txt},
			}, true, nil
		}
	}
	return nil, false, nil
}

func decodeAudioInputBytes(ctx context.Context, httpc *http.Client, raw string) ([]byte, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", false
	}
	if strings.HasPrefix(trimmed, "data:") {
		comma := strings.IndexByte(trimmed, ',')
		if comma < 0 {
			return nil, "", false
		}
		header := strings.ToLower(trimmed[:comma])
		ext := "wav"
		if strings.Contains(header, "mpeg") || strings.Contains(header, "mp3") {
			ext = "mp3"
		} else if strings.Contains(header, "mp4") || strings.Contains(header, "m4a") {
			ext = "m4a"
		}
		decoded, err := base64.StdEncoding.DecodeString(trimmed[comma+1:])
		if err != nil {
			return nil, "", false
		}
		return decoded, "audio." + ext, true
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed, nil)
		if err != nil {
			return nil, "", false
		}
		resp, err := httpc.Do(req)
		if err != nil {
			return nil, "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return nil, "", false
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
		if err != nil || len(data) == 0 {
			return nil, "", false
		}
		return data, "audio.wav", true
	}
	return nil, "", false
}

type Service struct {
	mu                sync.RWMutex
	db                *gorm.DB
	storage           *storage.Registry
	allowDemoFallback bool
	vault             *crypto.AESVault
	mediaHost         string
	providers         map[string]ModelProvider
	accounts          map[string]*ProviderAccount
	models            map[string]*ModelCatalogItem
	benchmarks        map[string]PublicModelBenchmark
	pricingCfg        PricingSyncConfig
	rrCounter         uint64
}

func (s *Service) SetStorageAndDemoMode(reg *storage.Registry, allowDemoFallback bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.storage = reg
	s.allowDemoFallback = allowDemoFallback
	for k, prov := range s.providers {
		if dp, ok := prov.(*declarativeProvider); ok {
			dp.storage = reg
			dp.allowDemoFallback = allowDemoFallback
			s.providers[k] = dp
		}
	}
}

func NewService(vault *crypto.AESVault, publicMediaBase string) *Service {
	cleanMedia := strings.TrimRight(publicMediaBase, "/")
	s := &Service{
		vault:      vault,
		mediaHost:  cleanMedia,
		providers:  make(map[string]ModelProvider),
		accounts:   make(map[string]*ProviderAccount),
		models:     make(map[string]*ModelCatalogItem),
		benchmarks: make(map[string]PublicModelBenchmark),
		pricingCfg: defaultPricingSyncConfig(),
	}
	for _, b := range initialPublicBenchmarks() {
		s.benchmarks[strings.ToLower(b.ModelKey)] = b
	}
	for _, p := range BuiltinProtocols {
		s.RegisterProvider(&declarativeProvider{code: p.Code, mediaHost: cleanMedia})
	}
	for _, legacy := range []string{"openai_compat", "flux_image", "volc_seedance", "kling_video", "minimax_tts", "sensevoice_asr"} {
		if _, exists := s.providers[legacy]; !exists {
			s.RegisterProvider(&declarativeProvider{code: legacy, mediaHost: cleanMedia})
		}
	}
	s.seedDefaultCatalog()
	return s
}

func (s *Service) RegisterProvider(p ModelProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers[p.Code()] = p
}

func splitPlainKeys(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ','
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func maskKeyPool(keys []string) string {
	if len(keys) == 0 {
		return "****"
	}
	first := keys[0]
	masked := "****"
	if len(first) > 8 {
		masked = first[:4] + "****" + first[len(first)-4:]
	}
	if len(keys) > 1 {
		return masked + " (共" + strconv.Itoa(len(keys)) + "把轮询)"
	}
	return masked
}

func computeAccountHealth(acc *ProviderAccount, now time.Time) string {
	if !acc.IsActive {
		return "disabled"
	}
	if acc.CooldownUntil != nil && now.Before(*acc.CooldownUntil) {
		return "cooldown"
	}
	return "healthy"
}

func inferModalityFromProtocol(proto string) string {
	for _, p := range BuiltinProtocols {
		if p.Code == proto {
			return p.Modality
		}
	}
	switch {
	case strings.Contains(proto, "video") || strings.Contains(proto, "seedance"):
		return "video"
	case strings.Contains(proto, "image") || strings.Contains(proto, "flux") || strings.Contains(proto, "wanx"):
		return "image"
	case strings.Contains(proto, "asr") || strings.Contains(proto, "transcri") || strings.Contains(proto, "paraformer") || strings.Contains(proto, "auc"):
		return "asr"
	case strings.Contains(proto, "suno") || strings.Contains(proto, "music") || strings.Contains(proto, "sfx") || strings.Contains(proto, "audio_gen"):
		return "music"
	case strings.Contains(proto, "tts") || strings.Contains(proto, "speech") || strings.Contains(proto, "voice"):
		return "tts"
	default:
		return "text"
	}
}

func (s *Service) seedDefaultCatalog() {
	encKey, _ := s.vault.Encrypt("sk-seed-placeholder-configure-in-admin")
	now := time.Now().UTC()

	deepseekTextAcc := &ProviderAccount{
		ID: uuid.NewString(), Modality: "text", ProviderCode: "openai_chat", Protocol: "openai_chat",
		VendorPreset: "text_deepseek", Name: "DeepSeek 官方开放平台", BaseURL: "https://api.deepseek.com/v1",
		MaskedAPIKey: "sk-s****dmin", KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 30, CostFactor: dec("1.00"),
		SupportedModels: []string{"deepseek-v3-storyboard"},
		ModelMapping:    map[string]string{"deepseek-v3-storyboard": "deepseek-chat"},
		IsActive:        true, AvgLatencyMs: 620, HealthStatus: "healthy", encryptedAPIKey: encKey,
	}
	volcTextBackupAcc := &ProviderAccount{
		ID: uuid.NewString(), Modality: "text", ProviderCode: "openai_chat", Protocol: "openai_chat",
		VendorPreset: "text_volc_ark", Name: "火山方舟文本备份负载池", BaseURL: "https://ark.cn-beijing.volces.com/api/v3",
		MaskedAPIKey: "sk-s****dmin", KeyCount: 1, Priority: 5, Weight: 100, QPSLimit: 40, CostFactor: dec("0.90"),
		SupportedModels: []string{"deepseek-v3-storyboard"},
		ModelMapping:    map[string]string{"deepseek-v3-storyboard": "deepseek-v3-250324"},
		IsActive:        true, AvgLatencyMs: 540, HealthStatus: "healthy", encryptedAPIKey: encKey,
	}
	volcVideoAcc := &ProviderAccount{
		ID: uuid.NewString(), Modality: "video", ProviderCode: "volc_seedance", Protocol: "volc_seedance",
		VendorPreset: "video_volc_seedance", Name: "火山方舟 Seedance 官方通道", BaseURL: "https://ark.cn-beijing.volces.com/api/v3",
		MaskedAPIKey: "sk-s****dmin", KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 20, CostFactor: dec("1.00"),
		SupportedModels: []string{"seedance-1.5-lite", "seedance-2.0-pro"},
		ModelMapping:    map[string]string{"seedance-1.5-lite": "doubao-seedance-1-5-lite", "seedance-2.0-pro": "doubao-seedance-2-0-pro"},
		IsActive:        true, AvgLatencyMs: 14200, HealthStatus: "healthy", encryptedAPIKey: encKey,
	}
	klingAcc := &ProviderAccount{
		ID: uuid.NewString(), Modality: "video", ProviderCode: "kling_video", Protocol: "kling_video",
		VendorPreset: "video_kling", Name: "可灵官方商业通道", BaseURL: "https://api.klingai.com/v1",
		MaskedAPIKey: "sk-s****dmin", KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 15, CostFactor: dec("1.00"),
		SupportedModels: []string{"kling-v2.5-pro"},
		ModelMapping:    map[string]string{},
		IsActive:        true, AvgLatencyMs: 18500, HealthStatus: "healthy", encryptedAPIKey: encKey,
	}
	fluxAcc := &ProviderAccount{
		ID: uuid.NewString(), Modality: "image", ProviderCode: "flux_image", Protocol: "flux_image",
		VendorPreset: "image_flux_bfl", Name: "Flux 图像生成通道", BaseURL: "https://api.bfl.ai/v1",
		MaskedAPIKey: "sk-s****dmin", KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 30, CostFactor: dec("1.00"),
		SupportedModels: []string{"flux-kontext-pro"},
		ModelMapping:    map[string]string{},
		IsActive:        true, AvgLatencyMs: 3100, HealthStatus: "healthy", encryptedAPIKey: encKey,
	}
	ttsAcc := &ProviderAccount{
		ID: uuid.NewString(), Modality: "tts", ProviderCode: "minimax_tts", Protocol: "minimax_tts",
		VendorPreset: "tts_minimax_speech", Name: "MiniMax Speech 2.8 配音通道", BaseURL: "https://api.minimax.chat/v1",
		MaskedAPIKey: "sk-s****dmin", KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 30, CostFactor: dec("1.00"),
		SupportedModels: []string{"minimax-speech-2.8"},
		ModelMapping:    map[string]string{"minimax-speech-2.8": "speech-02-hd"},
		IsActive:        true, AvgLatencyMs: 920, HealthStatus: "healthy", encryptedAPIKey: encKey,
	}
	musicAcc := &ProviderAccount{
		ID: uuid.NewString(), Modality: "music", ProviderCode: "suno_music", Protocol: "suno_music",
		VendorPreset: "music_suno", Name: "Suno v4 配乐与音效通道", BaseURL: "https://api.suno.example.com",
		MaskedAPIKey: "sk-s****dmin", KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 15, CostFactor: dec("1.00"),
		SupportedModels: []string{"suno-v4"},
		ModelMapping:    map[string]string{"suno-v4": "chirp-v4"},
		IsActive:        true, AvgLatencyMs: 24500, HealthStatus: "healthy", encryptedAPIKey: encKey,
	}
	asrAcc := &ProviderAccount{
		ID: uuid.NewString(), Modality: "asr", ProviderCode: "openai_transcriptions", Protocol: "openai_transcriptions",
		VendorPreset: "asr_silicon_sensevoice", Name: "SenseVoice 极速语音识别通道", BaseURL: "https://api.siliconflow.cn/v1",
		MaskedAPIKey: "sk-s****dmin", KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 40, CostFactor: dec("1.00"),
		SupportedModels: []string{"sensevoice-asr-cloud"},
		ModelMapping:    map[string]string{"sensevoice-asr-cloud": "FunAudioLLM/SenseVoiceSmall"},
		IsActive:        true, AvgLatencyMs: 410, HealthStatus: "healthy", encryptedAPIKey: encKey,
	}

	for _, a := range []*ProviderAccount{deepseekTextAcc, volcTextBackupAcc, volcVideoAcc, klingAcc, fluxAcc, ttsAcc, musicAcc, asrAcc} {
		s.accounts[a.ID] = a
	}

	items := []ModelCatalogItem{
		{
			ID: uuid.NewString(), ModelKey: "seedance-1.5-lite", DisplayName: "Seedance 1.5 Lite",
			DisplayNameI18n: map[string]string{"zh-CN": "Seedance 1.5 轻量视频", "en-US": "Seedance 1.5 Lite"},
			MediaType: "video", ProviderAccountID: volcVideoAcc.ID, ProviderCode: volcVideoAcc.ProviderCode, UpstreamModelID: "doubao-seedance-1-5-lite",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule: PricingRule{
				Mode: "matrix", BasePriceYuan: dec("0.20"), UpstreamCostYuan: dec("0.09"),
				Rules: []PricingMatrixRow{
					{Resolution: "720p", DurationSec: 5, PriceYuan: dec("0.20"), UpstreamCostYuan: dec("0.09"), MinTierLevel: 0},
					{Resolution: "720p", DurationSec: 10, PriceYuan: dec("0.40"), UpstreamCostYuan: dec("0.18"), MinTierLevel: 0},
					{Resolution: "1080p", DurationSec: 5, PriceYuan: dec("0.35"), UpstreamCostYuan: dec("0.16"), MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 10, PriceYuan: dec("0.70"), UpstreamCostYuan: dec("0.32"), MinTierLevel: 20},
				},
			},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now,
			SortOrder: 1, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "seedance-2.0-pro", DisplayName: "Seedance 2.0 Pro (旗舰会员专属)",
			DisplayNameI18n: map[string]string{"zh-CN": "Seedance 2.0 Pro 影视旗舰", "en-US": "Seedance 2.0 Pro Cinema"},
			MediaType: "video", ProviderAccountID: volcVideoAcc.ID, ProviderCode: volcVideoAcc.ProviderCode, UpstreamModelID: "doubao-seedance-2-0-pro",
			MinTierLevel: 20, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule: PricingRule{
				Mode: "matrix", BasePriceYuan: dec("0.45"), UpstreamCostYuan: dec("0.22"),
				Rules: []PricingMatrixRow{
					{Resolution: "720p", DurationSec: 5, PriceYuan: dec("0.45"), UpstreamCostYuan: dec("0.22"), MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 5, PriceYuan: dec("0.70"), UpstreamCostYuan: dec("0.34"), MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 10, PriceYuan: dec("1.40"), UpstreamCostYuan: dec("0.68"), MinTierLevel: 20},
				},
			},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now,
			SortOrder: 2, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "kling-v2.5-pro", DisplayName: "可灵 Kling v2.5 Pro",
			DisplayNameI18n: map[string]string{"zh-CN": "可灵 Kling v2.5 Pro", "en-US": "Kling v2.5 Pro"},
			MediaType: "video", ProviderAccountID: klingAcc.ID, ProviderCode: klingAcc.ProviderCode, UpstreamModelID: "kling-v2-5-pro",
			MinTierLevel: 20, AllowedPlanCodes: []string{},
			Capabilities:            ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule:             PricingRule{Mode: "fixed", BasePriceYuan: dec("0.60"), UpstreamCostYuan: dec("0.28")},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now,
			SortOrder: 3, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "flux-kontext-pro", DisplayName: "Flux Kontext Pro 图像生成",
			DisplayNameI18n: map[string]string{"zh-CN": "Flux Kontext Pro 图像生成", "en-US": "Flux Kontext Pro"},
			MediaType: "image", ProviderAccountID: fluxAcc.ID, ProviderCode: fluxAcc.ProviderCode, UpstreamModelID: "flux-kontext-pro",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities:            ModelCapabilities{Resolutions: []string{"1024x1024", "1536x864", "864x1536"}, MaxRefImages: 4},
			PricingRule:             PricingRule{Mode: "fixed", BasePriceYuan: dec("0.08"), UpstreamCostYuan: dec("0.032")},
			FollowDefaultMultiplier: true, PriceSyncSource: "litellm", PriceUpdatedAt: &now,
			SortOrder: 4, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "minimax-speech-2.8", DisplayName: "MiniMax Speech 2.8 口播配音与声音复刻",
			DisplayNameI18n: map[string]string{"zh-CN": "MiniMax Speech 2.8 口播配音与声音复刻", "en-US": "MiniMax Speech 2.8 Voice Clone & TTS"},
			MediaType: "tts", ProviderAccountID: ttsAcc.ID, ProviderCode: ttsAcc.ProviderCode, UpstreamModelID: "speech-02-hd",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{},
			PricingRule: PricingRule{
				Mode:                      "char",
				BasePriceYuan:             dec("0.03"),
				UpstreamCostYuan:          dec("0.012"),
				PricePerKCharsYuan:        dec("0.30"),
				UpstreamCostPerKCharsYuan: dec("0.12"),
				MinChargeYuan:             dec("0.01"),
			},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now,
			SortOrder: 5, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "suno-v4", DisplayName: "Suno v4 影视配乐与歌曲生成",
			DisplayNameI18n: map[string]string{"zh-CN": "Suno v4 影视配乐与歌曲生成", "en-US": "Suno v4 Music & BGM Generation"},
			MediaType: "music", ProviderAccountID: musicAcc.ID, ProviderCode: musicAcc.ProviderCode, UpstreamModelID: "chirp-v4",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities:            ModelCapabilities{DurationsSec: []int{30, 60}},
			PricingRule:             PricingRule{Mode: "fixed", BasePriceYuan: dec("0.44"), UpstreamCostYuan: dec("0.20")},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now,
			SortOrder: 6, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "sensevoice-asr-cloud", DisplayName: "SenseVoice 毫秒级语音转字幕",
			DisplayNameI18n: map[string]string{"zh-CN": "SenseVoice 毫秒级语音转字幕", "en-US": "SenseVoice Fast Speech-to-Text"},
			MediaType: "asr", ProviderAccountID: asrAcc.ID, ProviderCode: asrAcc.ProviderCode, UpstreamModelID: "FunAudioLLM/SenseVoiceSmall",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities:            ModelCapabilities{},
			PricingRule:             PricingRule{Mode: "fixed", BasePriceYuan: dec("0.01"), UpstreamCostYuan: dec("0.003")},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now,
			SortOrder: 7, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "deepseek-v3-storyboard", DisplayName: "DeepSeek V3 导演分镜与提示词编剧",
			DisplayNameI18n: map[string]string{"zh-CN": "DeepSeek V3 导演分镜与提示词编剧", "en-US": "DeepSeek V3 Storyboard & Prompt Director"},
			MediaType: "text", ProviderAccountID: deepseekTextAcc.ID, ProviderCode: "openai_chat", UpstreamModelID: "deepseek-chat",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{},
			PricingRule: PricingRule{
				Mode:                       "token",
				BasePriceYuan:              dec("0.02"),
				UpstreamCostYuan:           dec("0.01"),
				InputPricePerMYuan:         dec("2.00"),
				OutputPricePerMYuan:        dec("8.00"),
				UpstreamInputCostPerMYuan:  dec("1.00"),
				UpstreamOutputCostPerMYuan: dec("4.00"),
				FallbackPriceYuan:          dec("0.02"),
			},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now,
			SortOrder: 8, IsActive: true,
		},
	}
	for _, it := range items {
		cp := it
		s.models[cp.ModelKey] = &cp
	}
}

func accountSupportsModel(acc *ProviderAccount, item *ModelCatalogItem) bool {
	if slices.Contains(acc.SupportedModels, item.ModelKey) {
		return true
	}
	if acc.ID != "" && acc.ID == item.ProviderAccountID {
		return true
	}
	return false
}

func (s *Service) decorateModelLocked(m *ModelCatalogItem, now time.Time) ModelCatalogItem {
	cp := *m
	eff := s.pricingCfg.MultiplierForModality(cp.MediaType)
	if !cp.FollowDefaultMultiplier && cp.CustomMultiplier != nil && cp.CustomMultiplier.IsPositive() {
		eff = *cp.CustomMultiplier
	}
	cp.EffectiveMultiplier = eff.StringFixed(2)

	bound := make([]BoundChannelBrief, 0, 4)
	activeCnt := 0
	liveCnt := 0
	for _, acc := range s.accounts {
		if !accountSupportsModel(acc, m) {
			continue
		}
		hs := computeAccountHealth(acc, now)
		if acc.IsActive {
			activeCnt++
			if plain, err := s.vault.Decrypt(acc.encryptedAPIKey); err == nil {
				keys := splitPlainKeys(plain)
				if len(keys) > 0 && keys[0] != "sk-seed-placeholder-configure-in-admin" && strings.HasPrefix(acc.BaseURL, "http") {
					liveCnt++
				}
			}
		}
		cf := acc.CostFactor
		if !cf.IsPositive() {
			cf = dec("1.00")
		}
		bound = append(bound, BoundChannelBrief{
			ID:           acc.ID,
			Name:         acc.Name,
			Protocol:     acc.ProviderCode,
			Priority:     acc.Priority,
			Weight:       acc.Weight,
			CostFactor:   cf,
			HealthStatus: hs,
		})
	}
	slices.SortFunc(bound, func(a, b BoundChannelBrief) int {
		if a.Priority != b.Priority {
			return b.Priority - a.Priority
		}
		return b.Weight - a.Weight
	})
	cp.BoundChannels = bound
	cp.ActiveChannelCount = activeCnt
	cp.HasLiveChannel = liveCnt > 0
	if len(bound) > 0 && cp.ProviderCode == "" {
		cp.ProviderCode = bound[0].Protocol
	}
	return cp
}

func isTierAllowed(item ModelCatalogItem, userTier int, userPlanCode string) bool {
	if userTier < item.MinTierLevel {
		return false
	}
	if len(item.AllowedPlanCodes) > 0 && !slices.Contains(item.AllowedPlanCodes, userPlanCode) {
		return false
	}
	return true
}

func (s *Service) ListModelsForUser(_ context.Context, locale string, userTier int, userPlanCode string) ([]ModelCatalogItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	now := time.Now().UTC()
	out := make([]ModelCatalogItem, 0, len(s.models))
	for _, m := range s.models {
		if !m.IsActive {
			continue
		}
		cp := s.decorateModelLocked(m, now)
		if cp.ActiveChannelCount == 0 {
			continue
		}
		cp.DisplayName = i18n.ResolveLocalizedField(cp.DisplayNameI18n, locale, cp.DisplayName)
		cp.LockedByTier = !isTierAllowed(cp, userTier, userPlanCode)
		out = append(out, cp)
	}
	slices.SortFunc(out, func(a, b ModelCatalogItem) int { return a.SortOrder - b.SortOrder })
	return out, nil
}

func (s *Service) ListAllModelsAdmin(_ context.Context) ([]ModelCatalogItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	out := make([]ModelCatalogItem, 0, len(s.models))
	for _, m := range s.models {
		out = append(out, s.decorateModelLocked(m, now))
	}
	slices.SortFunc(out, func(a, b ModelCatalogItem) int { return a.SortOrder - b.SortOrder })
	return out, nil
}

func normalizePricingRule(rule PricingRule) (PricingRule, error) {
	switch rule.Mode {
	case "", "fixed":
		rule.Mode = "fixed"
		if rule.BasePriceYuan.IsNegative() || rule.UpstreamCostYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
	case "matrix":
		if rule.BasePriceYuan.IsNegative() || rule.UpstreamCostYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
		for _, r := range rule.Rules {
			if r.PriceYuan.IsNegative() || r.UpstreamCostYuan.IsNegative() {
				return rule, errs.BadRequest()
			}
		}
	case "token":
		if rule.InputPricePerMYuan.IsNegative() ||
			rule.OutputPricePerMYuan.IsNegative() ||
			rule.UpstreamInputCostPerMYuan.IsNegative() ||
			rule.UpstreamOutputCostPerMYuan.IsNegative() ||
			rule.FallbackPriceYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
		if rule.FallbackPriceYuan.LessThanOrEqual(decimal.Zero) {
			rule.FallbackPriceYuan = dec("0.02")
		}
		if rule.BasePriceYuan.LessThanOrEqual(decimal.Zero) {
			rule.BasePriceYuan = rule.FallbackPriceYuan
		}
	case "char":
		if rule.PricePerKCharsYuan.IsNegative() ||
			rule.UpstreamCostPerKCharsYuan.IsNegative() ||
			rule.MinChargeYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
		if rule.MinChargeYuan.LessThanOrEqual(decimal.Zero) {
			rule.MinChargeYuan = dec("0.001")
		}
		if rule.BasePriceYuan.LessThanOrEqual(decimal.Zero) {
			rule.BasePriceYuan = rule.PricePerKCharsYuan.Div(decimal.NewFromInt(10)).Round(6)
		}
	default:
		return rule, errs.BadRequest()
	}
	return rule, nil
}

func (s *Service) UpsertModel(_ context.Context, item ModelCatalogItem) (ModelCatalogItem, error) {
	item.ModelKey = strings.TrimSpace(item.ModelKey)
	if item.ModelKey == "" {
		return ModelCatalogItem{}, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if item.FollowDefaultMultiplier {
		mult := s.pricingCfg.MultiplierForModality(item.MediaType)
		item.PricingRule = ApplyMultiplierToRule(item.PricingRule, mult)
	} else if item.CustomMultiplier != nil && item.CustomMultiplier.IsPositive() {
		item.PricingRule = ApplyMultiplierToRule(item.PricingRule, *item.CustomMultiplier)
	}

	normRule, err := normalizePricingRule(item.PricingRule)
	if err != nil {
		return ModelCatalogItem{}, err
	}
	item.PricingRule = normRule
	now := time.Now().UTC()
	item.PriceUpdatedAt = &now

	if existing, ok := s.models[item.ModelKey]; ok {
		if !item.FollowDefaultMultiplier || !pricingRulesEqual(existing.PricingRule, item.PricingRule) {
			item.PriceSyncSource = "manual"
		} else if item.PriceSyncSource == "" {
			item.PriceSyncSource = existing.PriceSyncSource
		}
		item.ID = existing.ID
		if item.SortOrder == 0 && existing.SortOrder != 0 {
			item.SortOrder = existing.SortOrder
		}
		if item.ProviderAccountID == "" {
			item.ProviderAccountID = existing.ProviderAccountID
		}
		if item.ProviderCode == "" {
			item.ProviderCode = existing.ProviderCode
		}
		if len(item.Capabilities.Resolutions) == 0 && len(existing.Capabilities.Resolutions) > 0 {
			item.Capabilities = existing.Capabilities
		}
		cpName := map[string]string{"zh-CN": item.DisplayName}
		if en, hasEn := existing.DisplayNameI18n["en-US"]; hasEn && item.DisplayName == existing.DisplayName {
			cpName["en-US"] = en
		}
		item.DisplayNameI18n = cpName
	} else {
		if item.PriceSyncSource == "" {
			item.PriceSyncSource = "manual"
		}
		if item.ID == "" {
			item.ID = uuid.NewString()
		}
		if item.SortOrder == 0 {
			item.SortOrder = len(s.models) + 1
		}
		if len(item.DisplayNameI18n) == 0 && item.DisplayName != "" {
			item.DisplayNameI18n = map[string]string{"zh-CN": item.DisplayName}
		}
	}
	cp := item
	s.models[cp.ModelKey] = &cp
	s.persistModelLocked(&cp)
	return s.decorateModelLocked(&cp, now), nil
}

func (s *Service) DeleteModel(_ context.Context, modelKey string) error {
	modelKey = strings.TrimSpace(modelKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.models[modelKey]; !ok {
		return errs.NotFound()
	}
	delete(s.models, modelKey)
	s.deletePersistedModelLocked(modelKey)
	for _, acc := range s.accounts {
		acc.SupportedModels = slices.DeleteFunc(acc.SupportedModels, func(m string) bool { return m == modelKey })
		delete(acc.ModelMapping, modelKey)
		s.persistProviderAccountLocked(acc)
	}
	return nil
}

func (s *Service) ListProvidersAdmin(_ context.Context) ([]ProviderAccount, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	out := make([]ProviderAccount, 0, len(s.accounts))
	for _, a := range s.accounts {
		cp := *a
		if cp.Protocol == "" {
			cp.Protocol = cp.ProviderCode
		}
		if cp.Modality == "" {
			cp.Modality = inferModalityFromProtocol(cp.Protocol)
		}
		if cp.Priority == 0 {
			cp.Priority = 10
		}
		if cp.Weight <= 0 {
			cp.Weight = 100
		}
		if !cp.CostFactor.IsPositive() {
			cp.CostFactor = dec("1.00")
		}
		if cp.KeyCount <= 0 {
			cp.KeyCount = 1
		}
		cp.HealthStatus = computeAccountHealth(&cp, now)
		out = append(out, cp)
	}
	slices.SortFunc(out, func(a, b ProviderAccount) int {
		if a.Modality != b.Modality {
			return strings.Compare(a.Modality, b.Modality)
		}
		if a.Priority != b.Priority {
			return b.Priority - a.Priority
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

func (s *Service) autoEnsureModelLocked(modelKey string, acc *ProviderAccount, now time.Time) {
	mk := strings.TrimSpace(modelKey)
	if mk == "" {
		return
	}
	if _, exists := s.models[mk]; exists {
		return
	}
	mod := NormalizeModality(acc.Modality)
	mult := s.pricingCfg.MultiplierForModality(mod)

	if b, found := s.findBenchmarkLocked(mk); found {
		upID := mk
		if mapped, ok := acc.ModelMapping[mk]; ok && strings.TrimSpace(mapped) != "" {
			upID = strings.TrimSpace(mapped)
		}
		item := &ModelCatalogItem{
			ID:                      uuid.NewString(),
			ModelKey:                mk,
			DisplayName:             b.DisplayName,
			DisplayNameI18n:         map[string]string{"zh-CN": b.DisplayName},
			MediaType:               b.Modality,
			ProviderAccountID:       acc.ID,
			ProviderCode:            acc.ProviderCode,
			UpstreamModelID:         upID,
			MinTierLevel:            0,
			AllowedPlanCodes:        []string{},
			PricingRule:             BuildPricingRuleFromBenchmark(b, mult),
			FollowDefaultMultiplier: true,
			PriceSyncSource:         b.Source,
			PriceUpdatedAt:          &now,
			SortOrder:               len(s.models) + 1,
			IsActive:                true,
		}
		s.models[mk] = item
		return
	}

	// Unlisted custom model: create sensible modality default cost × multiplier
	var rule PricingRule
	switch mod {
	case "text":
		rule = ApplyMultiplierToRule(PricingRule{
			Mode:                       "token",
			UpstreamInputCostPerMYuan:  dec("1.50"),
			UpstreamOutputCostPerMYuan: dec("6.00"),
			FallbackPriceYuan:          dec("0.02"),
		}, mult)
	case "audio":
		rule = ApplyMultiplierToRule(PricingRule{
			Mode:                      "char",
			UpstreamCostPerKCharsYuan: dec("0.15"),
			MinChargeYuan:             dec("0.01"),
		}, mult)
	case "video":
		rule = ApplyMultiplierToRule(PricingRule{
			Mode:             "fixed",
			UpstreamCostYuan: dec("0.25"),
		}, mult)
	default:
		rule = ApplyMultiplierToRule(PricingRule{
			Mode:             "fixed",
			UpstreamCostYuan: dec("0.10"),
		}, mult)
	}
	upID := mk
	if mapped, ok := acc.ModelMapping[mk]; ok && strings.TrimSpace(mapped) != "" {
		upID = strings.TrimSpace(mapped)
	}
	s.models[mk] = &ModelCatalogItem{
		ID:                      uuid.NewString(),
		ModelKey:                mk,
		DisplayName:             mk,
		DisplayNameI18n:         map[string]string{"zh-CN": mk},
		MediaType:               mod,
		ProviderAccountID:       acc.ID,
		ProviderCode:            acc.ProviderCode,
		UpstreamModelID:         upID,
		MinTierLevel:            0,
		AllowedPlanCodes:        []string{},
		PricingRule:             rule,
		FollowDefaultMultiplier: true,
		PriceSyncSource:         "auto_estimated",
		PriceUpdatedAt:          &now,
		SortOrder:               len(s.models) + 1,
		IsActive:                true,
	}
}

func (s *Service) UpsertProvider(_ context.Context, acc ProviderAccount, plainAPIKey string) (ProviderAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if acc.ID == "" {
		acc.ID = uuid.NewString()
	}
	if acc.Protocol != "" && acc.ProviderCode == "" {
		acc.ProviderCode = acc.Protocol
	}
	if acc.ProviderCode != "" {
		acc.Protocol = acc.ProviderCode
	}
	if acc.Modality == "" {
		acc.Modality = inferModalityFromProtocol(acc.ProviderCode)
	} else {
		acc.Modality = NormalizeModality(acc.Modality)
	}
	if acc.Priority == 0 {
		acc.Priority = 10
	}
	if acc.Weight <= 0 {
		acc.Weight = 100
	}
	if acc.QPSLimit <= 0 {
		acc.QPSLimit = 20
	}
	if !acc.CostFactor.IsPositive() {
		acc.CostFactor = dec("1.00")
	}
	if acc.ModelMapping == nil {
		acc.ModelMapping = make(map[string]string)
	}

	if _, ok := s.providers[acc.ProviderCode]; !ok && acc.ProviderCode != "" {
		s.providers[acc.ProviderCode] = &declarativeProvider{
			code:              acc.ProviderCode,
			mediaHost:         s.mediaHost,
			storage:           s.storage,
			allowDemoFallback: s.allowDemoFallback,
		}
	}

	cleanModels := make([]string, 0, len(acc.SupportedModels))
	seen := make(map[string]bool)
	for _, m := range acc.SupportedModels {
		t := strings.TrimSpace(m)
		if t != "" && !seen[t] {
			seen[t] = true
			cleanModels = append(cleanModels, t)
		}
	}
	acc.SupportedModels = cleanModels

	keys := splitPlainKeys(plainAPIKey)
	if len(keys) > 0 {
		joined := strings.Join(keys, "\n")
		enc, err := s.vault.Encrypt(joined)
		if err != nil {
			return ProviderAccount{}, err
		}
		acc.encryptedAPIKey = enc
		acc.KeyCount = len(keys)
		acc.MaskedAPIKey = maskKeyPool(keys)
	} else if prev, ok := s.accounts[acc.ID]; ok {
		acc.encryptedAPIKey = prev.encryptedAPIKey
		acc.MaskedAPIKey = prev.MaskedAPIKey
		acc.KeyCount = max(1, prev.KeyCount)
		acc.SuccessCount = prev.SuccessCount
		acc.FailureCount = prev.FailureCount
		acc.AvgLatencyMs = prev.AvgLatencyMs
		if len(acc.SupportedModels) == 0 && len(prev.SupportedModels) > 0 {
			acc.SupportedModels = prev.SupportedModels
		}
	} else {
		enc, _ := s.vault.Encrypt("sk-seed-placeholder-configure-in-admin")
		acc.encryptedAPIKey = enc
		acc.KeyCount = 1
		acc.MaskedAPIKey = "****"
	}

	now := time.Now().UTC()
	acc.CooldownUntil = nil
	acc.HealthStatus = computeAccountHealth(&acc, now)
	cp := acc
	s.accounts[cp.ID] = &cp
	s.persistProviderAccountLocked(&cp)

	// Auto-create catalog entries with benchmark cost × modality default multiplier for newly bound models
	for _, mk := range cp.SupportedModels {
		s.autoEnsureModelLocked(mk, &cp, now)
		if createdModel, ok := s.models[strings.TrimSpace(mk)]; ok {
			s.persistModelLocked(createdModel)
		}
	}
	return cp, nil
}

func (s *Service) DeleteProvider(_ context.Context, id string) error {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[id]; !ok {
		return errs.NotFound()
	}
	for _, m := range s.models {
		if m.ProviderAccountID == id {
			m.ProviderAccountID = ""
		}
	}
	delete(s.accounts, id)
	s.deletePersistedProviderLocked(id)
	return nil
}

func (s *Service) ProbeProvider(ctx context.Context, id string) (*ProviderProbeResult, error) {
	s.mu.RLock()
	acc, ok := s.accounts[strings.TrimSpace(id)]
	if !ok {
		s.mu.RUnlock()
		return nil, errs.NotFound()
	}
	cp := *acc
	s.mu.RUnlock()

	start := time.Now()
	plainRaw, _ := s.vault.Decrypt(cp.encryptedAPIKey)
	keys := splitPlainKeys(plainRaw)
	firstKey := ""
	if len(keys) > 0 {
		firstKey = keys[0]
	}

	if firstKey == "" || firstKey == "sk-seed-placeholder-configure-in-admin" {
		return &ProviderProbeResult{
			ChannelID:   cp.ID,
			ChannelName: cp.Name,
			Protocol:    cp.ProviderCode,
			Reachable:   false,
			LatencyMs:   0,
			StatusText:  "尚未配置真实 API Key，请点击「编辑」填入上游密钥后再测速",
		}, nil
	}

	probeURL := strings.TrimRight(cp.BaseURL, "/") + "/models"
	if cp.ProviderCode == "gemini_generate" || cp.ProviderCode == "gemini_image" || cp.ProviderCode == "gemini_veo_video" {
		gBase := strings.TrimRight(cp.BaseURL, "/")
		if !strings.Contains(gBase, "/v1") {
			gBase += "/v1beta"
		}
		probeURL = gBase + "/models?key=" + firstKey
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probeURL, nil)
	if err != nil {
		return &ProviderProbeResult{
			ChannelID: cp.ID, ChannelName: cp.Name, Protocol: cp.ProviderCode,
			Reachable: false, LatencyMs: 0, StatusText: err.Error(),
		}, nil
	}
	if cp.ProviderCode == "anthropic_messages" {
		req.Header.Set("x-api-key", firstKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if cp.ProviderCode == "elevenlabs_tts" || cp.ProviderCode == "elevenlabs_sfx" {
		req.Header.Set("xi-api-key", firstKey)
	} else if cp.ProviderCode == "vidu_video" && strings.Contains(cp.BaseURL, "api.vidu.") {
		req.Header.Set("Authorization", "Token "+firstKey)
	} else {
		req.Header.Set("Authorization", "Bearer "+firstKey)
	}
	httpc := &http.Client{Timeout: 6 * time.Second}
	resp, err := httpc.Do(req)
	lat := max(1, int(time.Since(start).Milliseconds()))
	if err != nil {
		s.RecordRouteOutcome(cp.ID, false, lat)
		return &ProviderProbeResult{
			ChannelID: cp.ID, ChannelName: cp.Name, Protocol: cp.ProviderCode,
			Reachable: false, LatencyMs: lat, StatusText: "网络不可达：" + err.Error(),
		}, nil
	}
	defer resp.Body.Close()

	reachable := resp.StatusCode < 500 && resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden
	s.RecordRouteOutcome(cp.ID, reachable, lat)
	statusTxt := "HTTP " + strconv.Itoa(resp.StatusCode)
	if reachable && resp.StatusCode == http.StatusNotFound {
		statusTxt = "网关连通正常（该原生协议无 /models 列表端点）"
	}
	return &ProviderProbeResult{
		ChannelID:   cp.ID,
		ChannelName: cp.Name,
		Protocol:    cp.ProviderCode,
		Reachable:   reachable,
		LatencyMs:   lat,
		StatusText:  statusTxt,
	}, nil
}

func parseDiscountRate(discountRate string) (decimal.Decimal, string) {
	rateDec, err := decimal.NewFromString(strings.TrimSpace(discountRate))
	if err != nil || rateDec.LessThanOrEqual(decimal.Zero) || rateDec.GreaterThan(decimal.NewFromInt(1)) {
		return decimal.NewFromInt(1), "1.00"
	}
	return rateDec, discountRate
}

func (s *Service) EstimateAndAuthorize(_ context.Context, req UnifiedGenRequest, userTier int, userPlanCode, discountRate string) (*PriceEstimate, error) {
	s.mu.RLock()
	item, ok := s.models[req.ModelKey]
	s.mu.RUnlock()
	if !ok || !item.IsActive {
		return nil, errs.NotFound()
	}
	if !isTierAllowed(*item, userTier, userPlanCode) {
		return nil, errs.Forbidden(errs.CodeModelTierRequired, map[string]string{
			"model":    item.DisplayName,
			"min_tier": strconv.Itoa(item.MinTierLevel),
		})
	}

	rule := item.PricingRule
	mode := rule.Mode
	if mode == "" {
		mode = "fixed"
	}
	baseYuan := rule.BasePriceYuan
	upstreamCostYuan := rule.UpstreamCostYuan

	switch mode {
	case "matrix":
		for _, row := range rule.Rules {
			if row.Resolution == req.Resolution && row.DurationSec == req.DurationSec {
				if userTier < row.MinTierLevel {
					return nil, errs.Forbidden(errs.CodeModelTierRequired, map[string]string{
						"model":    item.DisplayName + " (" + row.Resolution + ")",
						"min_tier": strconv.Itoa(row.MinTierLevel),
					})
				}
				baseYuan = row.PriceYuan
				upstreamCostYuan = row.UpstreamCostYuan
				break
			}
		}

	case "token":
		million := decimal.NewFromInt(1_000_000)
		estPromptTok := decimal.NewFromInt(int64(max(64, utf8.RuneCountInString(req.Prompt))))
		outTokCount := 2048
		if req.MaxTokens > 0 {
			outTokCount = min(max(req.MaxTokens, 256), 32768)
		}
		estOutputTok := decimal.NewFromInt(int64(outTokCount))
		estBase := estPromptTok.Div(million).Mul(rule.InputPricePerMYuan).Add(estOutputTok.Div(million).Mul(rule.OutputPricePerMYuan))
		estCost := estPromptTok.Div(million).Mul(rule.UpstreamInputCostPerMYuan).Add(estOutputTok.Div(million).Mul(rule.UpstreamOutputCostPerMYuan))
		if rule.FallbackPriceYuan.GreaterThan(estBase) {
			estBase = rule.FallbackPriceYuan
		}
		baseYuan = estBase
		upstreamCostYuan = estCost

	case "char":
		kDiv := decimal.NewFromInt(1000)
		chars := decimal.NewFromInt(int64(max(1, utf8.RuneCountInString(strings.TrimSpace(req.Prompt)))))
		baseYuan = chars.Div(kDiv).Mul(rule.PricePerKCharsYuan)
		upstreamCostYuan = chars.Div(kDiv).Mul(rule.UpstreamCostPerKCharsYuan)
		if rule.MinChargeYuan.GreaterThan(baseYuan) {
			baseYuan = rule.MinChargeYuan
		}
	}

	minUnit := dec("0.000001")
	if baseYuan.LessThan(minUnit) {
		baseYuan = minUnit
	}
	rateDec, normalizedRate := parseDiscountRate(discountRate)
	finalYuan := baseYuan.Mul(rateDec).RoundCeil(6)
	if finalYuan.LessThan(minUnit) {
		finalYuan = minUnit
	}

	return &PriceEstimate{
		ModelKey:         item.ModelKey,
		PricingMode:      mode,
		BaseYuan:         baseYuan.RoundCeil(6),
		DiscountRate:     normalizedRate,
		FinalYuan:        finalYuan,
		UpstreamCostYuan: upstreamCostYuan.RoundCeil(6),
	}, nil
}

// SettleTokenCharge calculates the exact post-execution CNY charge and upstream cost for token-priced LLM models.
func (s *Service) SettleTokenCharge(_ context.Context, modelKey, discountRate string, promptTokens, completionTokens int) (*PriceEstimate, error) {
	s.mu.RLock()
	item, ok := s.models[modelKey]
	if !ok {
		item = s.models["deepseek-v3-storyboard"]
	}
	s.mu.RUnlock()
	if item == nil {
		return nil, errs.NotFound()
	}

	rule := item.PricingRule
	rateDec, normalizedRate := parseDiscountRate(discountRate)
	minUnit := dec("0.000001")

	if rule.Mode != "token" {
		base := rule.BasePriceYuan
		if base.LessThan(minUnit) {
			base = minUnit
		}
		final := base.Mul(rateDec).RoundCeil(6)
		return &PriceEstimate{
			ModelKey:         item.ModelKey,
			PricingMode:      rule.Mode,
			BaseYuan:         base.RoundCeil(6),
			DiscountRate:     normalizedRate,
			FinalYuan:        final,
			UpstreamCostYuan: rule.UpstreamCostYuan.RoundCeil(6),
		}, nil
	}

	if promptTokens <= 0 && completionTokens <= 0 {
		fallback := rule.FallbackPriceYuan
		if fallback.LessThan(minUnit) {
			fallback = dec("0.01")
		}
		final := fallback.Mul(rateDec).RoundCeil(6)
		return &PriceEstimate{
			ModelKey:         item.ModelKey,
			PricingMode:      "token",
			BaseYuan:         fallback.RoundCeil(6),
			DiscountRate:     normalizedRate,
			FinalYuan:        final,
			UpstreamCostYuan: rule.UpstreamCostYuan.RoundCeil(6),
		}, nil
	}

	million := decimal.NewFromInt(1_000_000)
	pDec := decimal.NewFromInt(int64(max(0, promptTokens)))
	cDec := decimal.NewFromInt(int64(max(0, completionTokens)))

	baseYuan := pDec.Div(million).Mul(rule.InputPricePerMYuan).Add(cDec.Div(million).Mul(rule.OutputPricePerMYuan))
	upstreamCostYuan := pDec.Div(million).Mul(rule.UpstreamInputCostPerMYuan).Add(cDec.Div(million).Mul(rule.UpstreamOutputCostPerMYuan))
	if baseYuan.LessThan(minUnit) {
		baseYuan = minUnit
	}
	finalYuan := baseYuan.Mul(rateDec).RoundCeil(6)
	if finalYuan.LessThan(minUnit) {
		finalYuan = minUnit
	}

	return &PriceEstimate{
		ModelKey:         item.ModelKey,
		PricingMode:      "token",
		BaseYuan:         baseYuan.RoundCeil(6),
		DiscountRate:     normalizedRate,
		FinalYuan:        finalYuan,
		UpstreamCostYuan: upstreamCostYuan.RoundCeil(6),
	}, nil
}

// selectLoadBalancedAccountsLocked orders candidate channels by Priority DESC, then Health + Weighted Round-Robin.
func (s *Service) selectLoadBalancedAccountsLocked(item *ModelCatalogItem, now time.Time) []*ProviderAccount {
	healthy := make([]*ProviderAccount, 0, 4)
	cooling := make([]*ProviderAccount, 0, 2)
	for _, acc := range s.accounts {
		if !acc.IsActive || !accountSupportsModel(acc, item) {
			continue
		}
		if acc.CooldownUntil != nil && now.Before(*acc.CooldownUntil) {
			cooling = append(cooling, acc)
		} else {
			healthy = append(healthy, acc)
		}
	}
	candidates := healthy
	if len(candidates) == 0 {
		candidates = cooling
	}
	if len(candidates) <= 1 {
		return candidates
	}

	seq := atomic.AddUint64(&s.rrCounter, 1)
	slices.SortFunc(candidates, func(a, b *ProviderAccount) int {
		if a.Priority != b.Priority {
			return b.Priority - a.Priority
		}
		return strings.Compare(a.ID, b.ID)
	})

	// Within the top priority group, apply weighted rotation adjusted by health/latency
	topPri := candidates[0].Priority
	topEnd := 0
	totalWeight := 0
	for topEnd < len(candidates) && candidates[topEnd].Priority == topPri {
		w := max(1, candidates[topEnd].Weight)
		// Penalize high failure ratio smoothly while keeping traffic flowing
		if candidates[topEnd].FailureCount > candidates[topEnd].SuccessCount+2 {
			w = max(1, w/2)
		}
		totalWeight += w
		topEnd++
	}
	if topEnd > 1 && totalWeight > 0 {
		target := int(seq % uint64(totalWeight))
		running := 0
		chosenIdx := 0
		for i := 0; i < topEnd; i++ {
			w := max(1, candidates[i].Weight)
			if candidates[i].FailureCount > candidates[i].SuccessCount+2 {
				w = max(1, w/2)
			}
			running += w
			if target < running {
				chosenIdx = i
				break
			}
		}
		if chosenIdx > 0 {
			picked := candidates[chosenIdx]
			copy(candidates[1:chosenIdx+1], candidates[0:chosenIdx])
			candidates[0] = picked
		}
	}
	return candidates
}

func (s *Service) nextDecryptedKey(acc *ProviderAccount) (string, error) {
	raw, err := s.vault.Decrypt(acc.encryptedAPIKey)
	if err != nil {
		return "", err
	}
	keys := splitPlainKeys(raw)
	if len(keys) == 0 {
		return "", nil
	}
	if len(keys) == 1 {
		return keys[0], nil
	}
	idx := atomic.AddUint64(&acc.keyCursor, 1) % uint64(len(keys))
	return keys[idx], nil
}

func resolveUpstreamModelID(item *ModelCatalogItem, acc *ProviderAccount) string {
	if mapped, ok := acc.ModelMapping[item.ModelKey]; ok && strings.TrimSpace(mapped) != "" {
		return strings.TrimSpace(mapped)
	}
	if strings.TrimSpace(item.UpstreamModelID) != "" {
		return strings.TrimSpace(item.UpstreamModelID)
	}
	return item.ModelKey
}

func (s *Service) RecordRouteOutcome(channelID string, succeeded bool, latencyMs int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.accounts[channelID]
	if !ok {
		return
	}
	if latencyMs > 0 {
		if acc.AvgLatencyMs <= 0 {
			acc.AvgLatencyMs = latencyMs
		} else {
			acc.AvgLatencyMs = (acc.AvgLatencyMs*3 + latencyMs) / 4
		}
	}
	if succeeded {
		acc.SuccessCount++
		acc.CooldownUntil = nil
		acc.HealthStatus = "healthy"
	} else {
		acc.FailureCount++
		until := time.Now().UTC().Add(60 * time.Second)
		acc.CooldownUntil = &until
		acc.HealthStatus = "cooldown"
	}
}

func (s *Service) InvokeProvider(ctx context.Context, req UnifiedGenRequest) (*ProviderResult, error) {
	now := time.Now().UTC()
	s.mu.RLock()
	item, ok := s.models[req.ModelKey]
	if !ok {
		s.mu.RUnlock()
		return nil, errs.NotFound()
	}
	itemCopy := *item
	candidates := s.selectLoadBalancedAccountsLocked(item, now)
	accCopies := make([]*ProviderAccount, 0, len(candidates))
	for _, c := range candidates {
		accCopies = append(accCopies, c)
	}
	s.mu.RUnlock()

	if len(accCopies) == 0 {
		return nil, errs.NotFound()
	}

	attempts := make([]RouteAttempt, 0, len(accCopies))
	var lastErr error

	for _, accPtr := range accCopies {
		s.mu.RLock()
		accSnap := *accPtr
		prov, provOK := s.providers[accSnap.ProviderCode]
		if !provOK {
			prov = &declarativeProvider{
				code:              accSnap.ProviderCode,
				mediaHost:         s.mediaHost,
				storage:           s.storage,
				allowDemoFallback: s.allowDemoFallback,
			}
		}
		s.mu.RUnlock()

		plainKey, kErr := s.nextDecryptedKey(accPtr)
		if kErr != nil {
			lastErr = kErr
			continue
		}

		upModel := resolveUpstreamModelID(&itemCopy, &accSnap)
		upstreamReq := req
		upstreamReq.ModelKey = upModel

		start := time.Now()
		res, execErr := prov.Execute(ctx, accSnap, plainKey, upstreamReq)
		lat := max(1, int(time.Since(start).Milliseconds()))

		if execErr == nil && res != nil {
			s.RecordRouteOutcome(accSnap.ID, true, lat)
			attempts = append(attempts, RouteAttempt{
				ChannelID:   accSnap.ID,
				ChannelName: accSnap.Name,
				Protocol:    accSnap.ProviderCode,
				Priority:    accSnap.Priority,
				Weight:      accSnap.Weight,
				Status:      "succeeded",
				LatencyMs:   lat,
			})
			cf := accSnap.CostFactor
			if !cf.IsPositive() {
				cf = dec("1.00")
			}
			res.ChannelID = accSnap.ID
			res.ChannelName = accSnap.Name
			res.Protocol = accSnap.ProviderCode
			res.UpstreamModelID = upModel
			res.CostFactor = cf
			res.LatencyMs = lat
			res.RouteAttempts = attempts
			return res, nil
		}

		errMsg := "upstream invoke failed"
		if execErr != nil {
			errMsg = execErr.Error()
			lastErr = execErr
		}
		s.RecordRouteOutcome(accSnap.ID, false, lat)
		attempts = append(attempts, RouteAttempt{
			ChannelID:   accSnap.ID,
			ChannelName: accSnap.Name,
			Protocol:    accSnap.ProviderCode,
			Priority:    accSnap.Priority,
			Weight:      accSnap.Weight,
			Status:      "failed",
			LatencyMs:   lat,
			Error:       errMsg,
		})
	}

	if lastErr == nil {
		lastErr = errs.NotFound()
	}
	return nil, lastErr
}

func (s *Service) ResolveChatRoutes(_ context.Context, modelKey string) ([]ChatRouteCandidate, error) {
	now := time.Now().UTC()
	s.mu.RLock()
	item, ok := s.models[modelKey]
	if !ok {
		item = s.models["deepseek-v3-storyboard"]
	}
	if item == nil || !item.IsActive {
		s.mu.RUnlock()
		return nil, errs.NotFound()
	}
	itemCopy := *item
	candidates := s.selectLoadBalancedAccountsLocked(item, now)
	out := make([]ChatRouteCandidate, 0, len(candidates))
	for _, acc := range candidates {
		plainKey, err := s.nextDecryptedKey(acc)
		if err != nil {
			continue
		}
		isLive := plainKey != "" && plainKey != "sk-seed-placeholder-configure-in-admin" && strings.HasPrefix(acc.BaseURL, "http")
		cf := acc.CostFactor
		if !cf.IsPositive() {
			cf = dec("1.00")
		}
		out = append(out, ChatRouteCandidate{
			ChannelID:       acc.ID,
			ChannelName:     acc.Name,
			Protocol:        acc.ProviderCode,
			Priority:        acc.Priority,
			Weight:          acc.Weight,
			BaseURL:         strings.TrimRight(acc.BaseURL, "/"),
			APIKey:          plainKey,
			UpstreamModelID: resolveUpstreamModelID(&itemCopy, acc),
			CostFactor:      cf,
			IsLive:          isLive,
		})
	}
	s.mu.RUnlock()
	if len(out) == 0 {
		return nil, errs.NotFound()
	}
	return out, nil
}

func (s *Service) ResolveChatUpstream(ctx context.Context, modelKey string) (string, string, string, bool, error) {
	routes, err := s.ResolveChatRoutes(ctx, modelKey)
	if err != nil || len(routes) == 0 {
		return "", "", "", false, errs.NotFound()
	}
	top := routes[0]
	return top.BaseURL, top.APIKey, top.UpstreamModelID, top.IsLive, nil
}

func (s *Service) GetPresets(modality string) PresetsCatalog {
	return GetPresetsCatalog(modality)
}
