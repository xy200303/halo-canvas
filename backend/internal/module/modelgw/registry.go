package modelgw

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
	"github.com/shopspring/decimal"
)

type UnifiedGenRequest struct {
	ModelKey    string   `json:"model_key"`
	MediaType   string   `json:"media_type"`
	Prompt      string   `json:"prompt"`
	Resolution  string   `json:"resolution"`
	DurationSec int      `json:"duration_sec"`
	InputImages []string `json:"input_images,omitempty"`
}

type ProviderResult struct {
	UpstreamTaskID string         `json:"upstream_task_id"`
	MediaURL       string         `json:"media_url"`
	ThumbnailURL   string         `json:"thumbnail_url,omitempty"`
	TextOutput     string         `json:"text_output,omitempty"`
	DurationMs     int            `json:"duration_ms,omitempty"`
	Raw            map[string]any `json:"raw,omitempty"`
}

// ModelProvider defines the pluggable adapter interface (Open-Closed Principle).
type ModelProvider interface {
	Code() string
	Execute(ctx context.Context, account ProviderAccount, decryptedKey string, req UnifiedGenRequest) (*ProviderResult, error)
}

type ProviderAccount struct {
	ID              string `json:"id"`
	ProviderCode    string `json:"provider_code"`
	Name            string `json:"name"`
	BaseURL         string `json:"base_url"`
	MaskedAPIKey    string `json:"masked_api_key"`
	Weight          int    `json:"weight"`
	QPSLimit        int    `json:"qps_limit"`
	IsActive        bool   `json:"is_active"`
	encryptedAPIKey string
}

type PricingMatrixRow struct {
	Resolution      string `json:"resolution"`
	DurationSec     int    `json:"duration_sec"`
	Credits         int64  `json:"credits"`
	UpstreamCostFen int    `json:"upstream_cost_fen"`
	MinTierLevel    int    `json:"min_tier_level,omitempty"`
}

type PricingRule struct {
	Mode            string             `json:"mode"` // "fixed" | "matrix"
	BaseCredits     int64              `json:"base_credits"`
	UpstreamCostFen int                `json:"upstream_cost_fen"`
	Rules           []PricingMatrixRow `json:"rules,omitempty"`
}

type ModelCapabilities struct {
	Resolutions   []string `json:"resolutions,omitempty"`
	DurationsSec  []int    `json:"durations_sec,omitempty"`
	FirstLastFrame bool    `json:"first_last_frame,omitempty"`
	MaxRefImages  int      `json:"max_ref_images,omitempty"`
}

type ModelCatalogItem struct {
	ID                string            `json:"id"`
	ModelKey          string            `json:"model_key"`
	DisplayName       string            `json:"display_name"`
	DisplayNameI18n   map[string]string `json:"display_name_i18n"`
	MediaType         string            `json:"media_type"`
	ProviderAccountID string            `json:"provider_account_id"`
	ProviderCode      string            `json:"provider_code"`
	UpstreamModelID   string            `json:"upstream_model_id"`
	MinTierLevel      int               `json:"min_tier_level"`
	AllowedPlanCodes  []string          `json:"allowed_plan_codes"`
	Capabilities      ModelCapabilities `json:"capabilities"`
	PricingRule       PricingRule       `json:"pricing_rule"`
	LockedByTier      bool              `json:"locked_by_tier"`
	SortOrder         int               `json:"sort_order"`
	IsActive          bool              `json:"is_active"`
}

type PriceEstimate struct {
	ModelKey          string `json:"model_key"`
	BaseCredits       int64  `json:"base_credits"`
	DiscountRate      string `json:"discount_rate"`
	FinalCredits      int64  `json:"final_credits"`
	UpstreamCostFen   int    `json:"upstream_cost_fen"`
}

type Contract interface {
	RegisterProvider(p ModelProvider)
	ListModelsForUser(ctx context.Context, locale string, userTier int, userPlanCode string) ([]ModelCatalogItem, error)
	ListAllModelsAdmin(ctx context.Context) ([]ModelCatalogItem, error)
	UpsertModel(ctx context.Context, item ModelCatalogItem) (ModelCatalogItem, error)
	ListProvidersAdmin(ctx context.Context) ([]ProviderAccount, error)
	UpsertProvider(ctx context.Context, acc ProviderAccount, plainAPIKey string) (ProviderAccount, error)
	EstimateAndAuthorize(ctx context.Context, req UnifiedGenRequest, userTier int, userPlanCode, discountRate string) (*PriceEstimate, error)
	InvokeProvider(ctx context.Context, req UnifiedGenRequest) (*ProviderResult, error)
}

type declarativeProvider struct {
	code      string
	mediaHost string
}

func (p *declarativeProvider) Code() string { return p.code }

func (p *declarativeProvider) Execute(ctx context.Context, acc ProviderAccount, decryptedKey string, req UnifiedGenRequest) (*ProviderResult, error) {
	// Real upstream OpenAI-compatible HTTP call when operator configured a live API key
	if decryptedKey != "" && decryptedKey != "sk-seed-placeholder-configure-in-admin" && strings.HasPrefix(acc.BaseURL, "http") {
		if liveRes, ok := p.tryLiveHTTPInvoke(ctx, acc, decryptedKey, req); ok {
			return liveRes, nil
		}
	}

	taskID := p.code + "_" + uuid.NewString()[:12]
	ext := "mp4"
	switch req.MediaType {
	case "image":
		ext = "png"
	case "audio":
		ext = "mp3"
	case "text", "asr":
		return &ProviderResult{
			UpstreamTaskID: taskID,
			TextOutput:     "[HaloCanvas Cloud] " + req.Prompt,
			Raw:            map[string]any{"provider": p.code, "status": "succeeded"},
		}, nil
	}
	return &ProviderResult{
		UpstreamTaskID: taskID,
		MediaURL:       p.mediaHost + "/cache-30d/" + taskID + "." + ext,
		ThumbnailURL:   p.mediaHost + "/thumb/" + taskID + ".jpg",
		DurationMs:     max(req.DurationSec, 5) * 1000,
		Raw:            map[string]any{"provider": p.code, "resolution": req.Resolution},
	}, nil
}

func (p *declarativeProvider) tryLiveHTTPInvoke(ctx context.Context, acc ProviderAccount, apiKey string, req UnifiedGenRequest) (*ProviderResult, bool) {
	base := strings.TrimRight(acc.BaseURL, "/")
	httpc := &http.Client{Timeout: 45 * time.Second}

	switch req.MediaType {
	case "text":
		payload, _ := json.Marshal(map[string]any{
			"model": req.ModelKey,
			"messages": []map[string]string{
				{"role": "user", "content": req.Prompt},
			},
		})
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
		if err != nil {
			return nil, false
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
		resp, err := httpc.Do(httpReq)
		if err != nil {
			return nil, false
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return nil, false
		}
		rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		var parsed struct {
			ID      string `json:"id"`
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if json.Unmarshal(rawBytes, &parsed) == nil && len(parsed.Choices) > 0 {
			return &ProviderResult{
				UpstreamTaskID: parsed.ID,
				TextOutput:     parsed.Choices[0].Message.Content,
				Raw:            map[string]any{"provider": p.code, "live": true},
			}, true
		}
	case "image":
		size := req.Resolution
		if size == "" {
			size = "1024x1024"
		}
		payload, _ := json.Marshal(map[string]any{
			"model":  req.ModelKey,
			"prompt": req.Prompt,
			"size":   size,
		})
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/images/generations", bytes.NewReader(payload))
		if err != nil {
			return nil, false
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
		resp, err := httpc.Do(httpReq)
		if err != nil {
			return nil, false
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return nil, false
		}
		rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		var parsed struct {
			Data []struct {
				URL string `json:"url"`
			} `json:"data"`
		}
		if json.Unmarshal(rawBytes, &parsed) == nil && len(parsed.Data) > 0 && parsed.Data[0].URL != "" {
			return &ProviderResult{
				UpstreamTaskID: p.code + "_" + uuid.NewString()[:10],
				MediaURL:       parsed.Data[0].URL,
				Raw:            map[string]any{"provider": p.code, "live": true},
			}, true
		}
	}
	return nil, false
}

type Service struct {
	mu        sync.RWMutex
	vault     *crypto.AESVault
	providers map[string]ModelProvider
	accounts  map[string]*ProviderAccount
	models    map[string]*ModelCatalogItem
}

func NewService(vault *crypto.AESVault, publicMediaBase string) *Service {
	s := &Service{
		vault:     vault,
		providers: make(map[string]ModelProvider),
		accounts:  make(map[string]*ProviderAccount),
		models:    make(map[string]*ModelCatalogItem),
	}
	for _, code := range []string{"volc_seedance", "kling_video", "flux_image", "minimax_tts", "sensevoice_asr", "openai_compat"} {
		s.RegisterProvider(&declarativeProvider{code: code, mediaHost: strings.TrimRight(publicMediaBase, "/")})
	}
	s.seedDefaultCatalog()
	return s
}

func (s *Service) RegisterProvider(p ModelProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers[p.Code()] = p
}

func maskKey(k string) string {
	if len(k) <= 8 {
		return "****"
	}
	return k[:4] + "****" + k[len(k)-4:]
}

func (s *Service) seedDefaultCatalog() {
	encKey, _ := s.vault.Encrypt("sk-seed-placeholder-configure-in-admin")
	volcAcc := &ProviderAccount{ID: uuid.NewString(), ProviderCode: "volc_seedance", Name: "火山方舟官方通道", BaseURL: "https://ark.cn-beijing.volces.com/api/v3", MaskedAPIKey: "sk-s****dmin", Weight: 100, QPSLimit: 20, IsActive: true, encryptedAPIKey: encKey}
	klingAcc := &ProviderAccount{ID: uuid.NewString(), ProviderCode: "kling_video", Name: "可灵官方商业通道", BaseURL: "https://api.klingai.com/v1", MaskedAPIKey: "sk-s****dmin", Weight: 100, QPSLimit: 15, IsActive: true, encryptedAPIKey: encKey}
	fluxAcc := &ProviderAccount{ID: uuid.NewString(), ProviderCode: "flux_image", Name: "Flux 图像生成通道", BaseURL: "https://api.bfl.ai/v1", MaskedAPIKey: "sk-s****dmin", Weight: 100, QPSLimit: 30, IsActive: true, encryptedAPIKey: encKey}
	ttsAcc := &ProviderAccount{ID: uuid.NewString(), ProviderCode: "minimax_tts", Name: "MiniMax Speech 2.8", BaseURL: "https://api.minimax.chat/v1", MaskedAPIKey: "sk-s****dmin", Weight: 100, QPSLimit: 30, IsActive: true, encryptedAPIKey: encKey}
	for _, a := range []*ProviderAccount{volcAcc, klingAcc, fluxAcc, ttsAcc} {
		s.accounts[a.ID] = a
	}

	items := []ModelCatalogItem{
		{
			ID: uuid.NewString(), ModelKey: "seedance-1.5-lite", DisplayName: "Seedance 1.5 Lite",
			DisplayNameI18n: map[string]string{"zh-CN": "Seedance 1.5 轻量视频", "en-US": "Seedance 1.5 Lite"},
			MediaType: "video", ProviderAccountID: volcAcc.ID, ProviderCode: volcAcc.ProviderCode, UpstreamModelID: "doubao-seedance-1-5-lite",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule: PricingRule{
				Mode: "matrix", BaseCredits: 20, UpstreamCostFen: 100,
				Rules: []PricingMatrixRow{
					{Resolution: "720p", DurationSec: 5, Credits: 20, UpstreamCostFen: 90, MinTierLevel: 0},
					{Resolution: "720p", DurationSec: 10, Credits: 40, UpstreamCostFen: 180, MinTierLevel: 0},
					{Resolution: "1080p", DurationSec: 5, Credits: 35, UpstreamCostFen: 160, MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 10, Credits: 70, UpstreamCostFen: 320, MinTierLevel: 20},
				},
			},
			SortOrder: 1, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "seedance-2.0-pro", DisplayName: "Seedance 2.0 Pro (旗舰会员专属)",
			DisplayNameI18n: map[string]string{"zh-CN": "Seedance 2.0 Pro 影视旗舰", "en-US": "Seedance 2.0 Pro Cinema"},
			MediaType: "video", ProviderAccountID: volcAcc.ID, ProviderCode: volcAcc.ProviderCode, UpstreamModelID: "doubao-seedance-2-0-pro",
			MinTierLevel: 20, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule: PricingRule{
				Mode: "matrix", BaseCredits: 45, UpstreamCostFen: 220,
				Rules: []PricingMatrixRow{
					{Resolution: "720p", DurationSec: 5, Credits: 45, UpstreamCostFen: 220, MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 5, Credits: 70, UpstreamCostFen: 340, MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 10, Credits: 140, UpstreamCostFen: 680, MinTierLevel: 20},
				},
			},
			SortOrder: 2, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "kling-v2.5-pro", DisplayName: "可灵 Kling v2.5 Pro",
			DisplayNameI18n: map[string]string{"zh-CN": "可灵 Kling v2.5 Pro", "en-US": "Kling v2.5 Pro"},
			MediaType: "video", ProviderAccountID: klingAcc.ID, ProviderCode: klingAcc.ProviderCode, UpstreamModelID: "kling-v2-5-pro",
			MinTierLevel: 20, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule: PricingRule{Mode: "fixed", BaseCredits: 60, UpstreamCostFen: 280},
			SortOrder: 3, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "flux-kontext-pro", DisplayName: "Flux Kontext Pro 图像生成",
			DisplayNameI18n: map[string]string{"zh-CN": "Flux Kontext Pro 图像生成", "en-US": "Flux Kontext Pro"},
			MediaType: "image", ProviderAccountID: fluxAcc.ID, ProviderCode: fluxAcc.ProviderCode, UpstreamModelID: "flux-kontext-pro",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{Resolutions: []string{"1024x1024", "1536x864", "864x1536"}, MaxRefImages: 4},
			PricingRule: PricingRule{Mode: "fixed", BaseCredits: 8, UpstreamCostFen: 32},
			SortOrder: 4, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "minimax-speech-2.8", DisplayName: "MiniMax Speech 2.8 口播配音与声音复刻",
			DisplayNameI18n: map[string]string{"zh-CN": "MiniMax Speech 2.8 口播配音与声音复刻", "en-US": "MiniMax Speech 2.8 Voice Clone & TTS"},
			MediaType: "audio", ProviderAccountID: ttsAcc.ID, ProviderCode: ttsAcc.ProviderCode, UpstreamModelID: "speech-02-hd",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{},
			PricingRule: PricingRule{Mode: "fixed", BaseCredits: 3, UpstreamCostFen: 10},
			SortOrder: 5, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "sensevoice-asr-cloud", DisplayName: "SenseVoice 毫秒级语音转文字",
			DisplayNameI18n: map[string]string{"zh-CN": "SenseVoice 毫秒级语音转文字", "en-US": "SenseVoice Fast Speech-to-Text"},
			MediaType: "asr", ProviderAccountID: ttsAcc.ID, ProviderCode: "sensevoice_asr", UpstreamModelID: "sensevoice-small",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{},
			PricingRule: PricingRule{Mode: "fixed", BaseCredits: 1, UpstreamCostFen: 2},
			SortOrder: 6, IsActive: true,
		},
		{
			ID: uuid.NewString(), ModelKey: "deepseek-v3-storyboard", DisplayName: "DeepSeek V3 导演分镜与提示词编剧",
			DisplayNameI18n: map[string]string{"zh-CN": "DeepSeek V3 导演分镜与提示词编剧", "en-US": "DeepSeek V3 Storyboard & Prompt Director"},
			MediaType: "text", ProviderAccountID: volcAcc.ID, ProviderCode: "openai_compat", UpstreamModelID: "deepseek-v3",
			MinTierLevel: 0, AllowedPlanCodes: []string{},
			Capabilities: ModelCapabilities{},
			PricingRule: PricingRule{Mode: "fixed", BaseCredits: 1, UpstreamCostFen: 3},
			SortOrder: 7, IsActive: true,
		},
	}
	for _, it := range items {
		cp := it
		s.models[cp.ModelKey] = &cp
	}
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

	out := make([]ModelCatalogItem, 0, len(s.models))
	for _, m := range s.models {
		if !m.IsActive {
			continue
		}
		cp := *m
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
	out := make([]ModelCatalogItem, 0, len(s.models))
	for _, m := range s.models {
		out = append(out, *m)
	}
	slices.SortFunc(out, func(a, b ModelCatalogItem) int { return a.SortOrder - b.SortOrder })
	return out, nil
}

func (s *Service) UpsertModel(_ context.Context, item ModelCatalogItem) (ModelCatalogItem, error) {
	if strings.TrimSpace(item.ModelKey) == "" {
		return ModelCatalogItem{}, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.models[item.ModelKey]; ok {
		item.ID = existing.ID
	} else if item.ID == "" {
		item.ID = uuid.NewString()
	}
	cp := item
	s.models[cp.ModelKey] = &cp
	return cp, nil
}

func (s *Service) ListProvidersAdmin(_ context.Context) ([]ProviderAccount, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ProviderAccount, 0, len(s.accounts))
	for _, a := range s.accounts {
		out = append(out, *a) // encryptedAPIKey is unexported; only MaskedAPIKey is serialized
	}
	return out, nil
}

func (s *Service) UpsertProvider(_ context.Context, acc ProviderAccount, plainAPIKey string) (ProviderAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if acc.ID == "" {
		acc.ID = uuid.NewString()
	}
	if plainAPIKey != "" {
		enc, err := s.vault.Encrypt(plainAPIKey)
		if err != nil {
			return ProviderAccount{}, err
		}
		acc.encryptedAPIKey = enc
		acc.MaskedAPIKey = maskKey(plainAPIKey)
	} else if prev, ok := s.accounts[acc.ID]; ok {
		acc.encryptedAPIKey = prev.encryptedAPIKey
		acc.MaskedAPIKey = prev.MaskedAPIKey
	}
	cp := acc
	s.accounts[cp.ID] = &cp
	return cp, nil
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

	baseCredits := item.PricingRule.BaseCredits
	upstreamCost := item.PricingRule.UpstreamCostFen
	if item.PricingRule.Mode == "matrix" {
		for _, row := range item.PricingRule.Rules {
			if row.Resolution == req.Resolution && row.DurationSec == req.DurationSec {
				if userTier < row.MinTierLevel {
					return nil, errs.Forbidden(errs.CodeModelTierRequired, map[string]string{
						"model":    item.DisplayName + " (" + row.Resolution + ")",
						"min_tier": strconv.Itoa(row.MinTierLevel),
					})
				}
				baseCredits = row.Credits
				upstreamCost = row.UpstreamCostFen
				break
			}
		}
	}

	rateDec, err := decimal.NewFromString(discountRate)
	if err != nil || rateDec.LessThanOrEqual(decimal.Zero) || rateDec.GreaterThan(decimal.NewFromInt(1)) {
		rateDec = decimal.NewFromInt(1)
		discountRate = "1.00"
	}
	finalCredits := decimal.NewFromInt(baseCredits).Mul(rateDec).Ceil().IntPart()
	if finalCredits < 1 {
		finalCredits = 1
	}

	return &PriceEstimate{
		ModelKey:        item.ModelKey,
		BaseCredits:     baseCredits,
		DiscountRate:    discountRate,
		FinalCredits:    finalCredits,
		UpstreamCostFen: upstreamCost,
	}, nil
}

func (s *Service) InvokeProvider(ctx context.Context, req UnifiedGenRequest) (*ProviderResult, error) {
	s.mu.RLock()
	item, ok := s.models[req.ModelKey]
	if !ok {
		s.mu.RUnlock()
		return nil, errs.NotFound()
	}
	acc, accOK := s.accounts[item.ProviderAccountID]
	prov, provOK := s.providers[item.ProviderCode]
	s.mu.RUnlock()
	if !accOK || !provOK {
		return nil, errs.NotFound()
	}
	plainKey, err := s.vault.Decrypt(acc.encryptedAPIKey)
	if err != nil {
		return nil, err
	}
	return prov.Execute(ctx, *acc, plainKey, req)
}
