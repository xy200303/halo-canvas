package model

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm/clause"
	"halo-canvas/internal/infrastructure/database"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

const pricingConfigSysKey = "gateway.pricing_sync_config"

type Store struct {
	db    *database.Store
	vault *crypto.AESVault

	mu         sync.RWMutex
	providers  map[string]gatewayservice.ProviderAccount
	models     map[string]gatewayservice.ModelCatalogItem
	calls      map[string]gatewayservice.ModelCallRecord
	pricingCfg gatewayservice.PricingSyncConfig
}

func NewStore(db *database.Store, vault *crypto.AESVault) *Store {
	s := &Store{
		db:         db,
		vault:      vault,
		providers:  make(map[string]gatewayservice.ProviderAccount),
		models:     make(map[string]gatewayservice.ModelCatalogItem),
		calls:      make(map[string]gatewayservice.ModelCallRecord),
		pricingCfg: gatewayservice.DefaultPricingSyncConfig(),
	}
	s.seedDefaults()
	return s
}

func (s *Store) pgEnabled() bool {
	return s.db != nil && s.db.Enabled()
}

func dec(raw string) decimal.Decimal {
	d, _ := decimal.NewFromString(raw)
	return d
}

func decPtr(raw string) *decimal.Decimal {
	d := dec(raw)
	return &d
}

func (s *Store) seedDefaults() {
	encKey := ""
	if s.vault != nil {
		encKey, _ = s.vault.Encrypt("sk-seed-placeholder-configure-in-admin")
	}
	now := time.Now().UTC()

	defaultProviders := []gatewayservice.ProviderAccount{
		{
			ID: "01940000-0000-7000-8000-000000000301", Modality: "text", ProviderCode: "openai_chat", Protocol: "openai_chat",
			VendorPreset: "text_deepseek", Name: "DeepSeek 官方开放平台", BaseURL: "https://api.deepseek.com/v1",
			MaskedAPIKey: "sk-s****dmin", EncryptedAPIKey: encKey, KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 30, CostFactor: dec("1.00"),
			SupportedModels: []string{"deepseek-v3-storyboard"}, ModelMapping: map[string]string{"deepseek-v3-storyboard": "deepseek-chat"},
			IsActive: true, AvgLatencyMs: 620, HealthStatus: "healthy",
		},
		{
			ID: "01940000-0000-7000-8000-000000000302", Modality: "text", ProviderCode: "openai_chat", Protocol: "openai_chat",
			VendorPreset: "text_volc_ark", Name: "火山方舟文本备份负载池", BaseURL: "https://ark.cn-beijing.volces.com/api/v3",
			MaskedAPIKey: "sk-s****dmin", EncryptedAPIKey: encKey, KeyCount: 1, Priority: 5, Weight: 100, QPSLimit: 40, CostFactor: dec("0.90"),
			SupportedModels: []string{"deepseek-v3-storyboard"}, ModelMapping: map[string]string{"deepseek-v3-storyboard": "deepseek-v3-250324"},
			IsActive: true, AvgLatencyMs: 540, HealthStatus: "healthy",
		},
		{
			ID: "01940000-0000-7000-8000-000000000303", Modality: "video", ProviderCode: "volc_seedance", Protocol: "volc_seedance",
			VendorPreset: "video_volc_seedance", Name: "火山方舟 Seedance 官方通道", BaseURL: "https://ark.cn-beijing.volces.com/api/v3",
			MaskedAPIKey: "sk-s****dmin", EncryptedAPIKey: encKey, KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 20, CostFactor: dec("1.00"),
			SupportedModels: []string{"seedance-1.5-lite", "seedance-2.0-pro"},
			ModelMapping:    map[string]string{"seedance-1.5-lite": "doubao-seedance-1-5-lite", "seedance-2.0-pro": "doubao-seedance-2-0-pro"},
			IsActive:        true, AvgLatencyMs: 14200, HealthStatus: "healthy",
		},
		{
			ID: "01940000-0000-7000-8000-000000000304", Modality: "video", ProviderCode: "kling_video", Protocol: "kling_video",
			VendorPreset: "video_kling", Name: "可灵官方商业通道", BaseURL: "https://api.klingai.com/v1",
			MaskedAPIKey: "sk-s****dmin", EncryptedAPIKey: encKey, KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 15, CostFactor: dec("1.00"),
			SupportedModels: []string{"kling-v2.5-pro"}, ModelMapping: map[string]string{"kling-v2.5-pro": "kling-v2-5-pro"},
			IsActive: true, AvgLatencyMs: 18500, HealthStatus: "healthy",
		},
		{
			ID: "01940000-0000-7000-8000-000000000305", Modality: "image", ProviderCode: "openai_images", Protocol: "openai_images",
			VendorPreset: "image_openai_gpt", Name: "Flux 图像生成通道", BaseURL: "https://api.siliconflow.cn/v1",
			MaskedAPIKey: "sk-s****dmin", EncryptedAPIKey: encKey, KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 30, CostFactor: dec("1.00"),
			SupportedModels: []string{"flux-kontext-pro"}, ModelMapping: map[string]string{},
			IsActive: true, AvgLatencyMs: 3100, HealthStatus: "healthy",
		},
		{
			ID: "01940000-0000-7000-8000-000000000306", Modality: "tts", ProviderCode: "openai_speech", Protocol: "openai_speech",
			VendorPreset: "tts_openai_speech", Name: "OpenAI Speech 通用配音通道", BaseURL: "https://api.openai.com/v1",
			MaskedAPIKey: "sk-s****dmin", EncryptedAPIKey: encKey, KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 30, CostFactor: dec("1.00"),
			SupportedModels: []string{"minimax-speech-2.8"}, ModelMapping: map[string]string{"minimax-speech-2.8": "gpt-4o-mini-tts"},
			IsActive: true, AvgLatencyMs: 920, HealthStatus: "healthy",
		},
		{
			ID: "01940000-0000-7000-8000-000000000307", Modality: "music", ProviderCode: "openai_chat_audio", Protocol: "openai_chat_audio",
			VendorPreset: "music_chat_audio", Name: "音频与配乐生成通道", BaseURL: "https://api.openai.com/v1",
			MaskedAPIKey: "sk-s****dmin", EncryptedAPIKey: encKey, KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 15, CostFactor: dec("1.00"),
			SupportedModels: []string{"suno-v4"}, ModelMapping: map[string]string{"suno-v4": "gpt-4o-audio-preview"},
			IsActive: true, AvgLatencyMs: 24500, HealthStatus: "healthy",
		},
		{
			ID: "01940000-0000-7000-8000-000000000308", Modality: "asr", ProviderCode: "openai_transcriptions", Protocol: "openai_transcriptions",
			VendorPreset: "asr_silicon_sensevoice", Name: "SenseVoice 极速语音识别通道", BaseURL: "https://api.siliconflow.cn/v1",
			MaskedAPIKey: "sk-s****dmin", EncryptedAPIKey: encKey, KeyCount: 1, Priority: 10, Weight: 100, QPSLimit: 40, CostFactor: dec("1.00"),
			SupportedModels: []string{"sensevoice-asr-cloud"}, ModelMapping: map[string]string{"sensevoice-asr-cloud": "FunAudioLLM/SenseVoiceSmall"},
			IsActive: true, AvgLatencyMs: 410, HealthStatus: "healthy",
		},
	}

	defaultModels := []gatewayservice.ModelCatalogItem{
		{
			ID: "01940000-0000-7000-8000-000000000401", ModelKey: "seedance-1.5-lite", DisplayName: "Seedance 1.5 Lite",
			DisplayNameI18n: map[string]string{"zh-CN": "Seedance 1.5 轻量视频", "en-US": "Seedance 1.5 Lite"},
			MediaType: "video", ProviderCode: "volc_seedance", ScriptID: "seedance-video", MinTierLevel: 0,
			Capabilities: gatewayservice.ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule: gatewaycontract.PricingRule{
				Mode: "matrix", BasePriceYuan: dec("0.20"), UpstreamCostYuan: dec("0.09"),
				Rules: []gatewaycontract.PricingMatrixRow{
					{Resolution: "720p", DurationSec: 5, PriceYuan: dec("0.20"), UpstreamCostYuan: dec("0.09"), MinTierLevel: 0},
					{Resolution: "720p", DurationSec: 10, PriceYuan: dec("0.40"), UpstreamCostYuan: dec("0.18"), MinTierLevel: 0},
					{Resolution: "1080p", DurationSec: 5, PriceYuan: dec("0.35"), UpstreamCostYuan: dec("0.16"), MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 10, PriceYuan: dec("0.70"), UpstreamCostYuan: dec("0.32"), MinTierLevel: 20},
				},
			},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now, SortOrder: 1, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000402", ModelKey: "seedance-2.0-pro", DisplayName: "Seedance 2.0 Pro (旗舰会员专属)",
			DisplayNameI18n: map[string]string{"zh-CN": "Seedance 2.0 Pro 影视旗舰", "en-US": "Seedance 2.0 Pro Cinema"},
			MediaType: "video", ProviderCode: "volc_seedance", ScriptID: "seedance-video", MinTierLevel: 20,
			Capabilities: gatewayservice.ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule: gatewaycontract.PricingRule{
				Mode: "matrix", BasePriceYuan: dec("0.45"), UpstreamCostYuan: dec("0.22"),
				Rules: []gatewaycontract.PricingMatrixRow{
					{Resolution: "720p", DurationSec: 5, PriceYuan: dec("0.45"), UpstreamCostYuan: dec("0.22"), MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 5, PriceYuan: dec("0.70"), UpstreamCostYuan: dec("0.34"), MinTierLevel: 20},
					{Resolution: "1080p", DurationSec: 10, PriceYuan: dec("1.40"), UpstreamCostYuan: dec("0.68"), MinTierLevel: 20},
				},
			},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now, SortOrder: 2, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000403", ModelKey: "kling-v2.5-pro", DisplayName: "可灵 Kling v2.5 Pro",
			DisplayNameI18n: map[string]string{"zh-CN": "可灵 Kling v2.5 Pro", "en-US": "Kling v2.5 Pro"},
			MediaType: "video", ProviderCode: "kling_video", ScriptID: "kling-video", MinTierLevel: 20,
			Capabilities:            gatewayservice.ModelCapabilities{Resolutions: []string{"720p", "1080p"}, DurationsSec: []int{5, 10}, FirstLastFrame: true, MaxRefImages: 4},
			PricingRule:             gatewaycontract.PricingRule{Mode: "fixed", BasePriceYuan: dec("0.60"), UpstreamCostYuan: dec("0.28")},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now, SortOrder: 3, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000404", ModelKey: "flux-kontext-pro", DisplayName: "Flux Kontext Pro 图像生成",
			DisplayNameI18n: map[string]string{"zh-CN": "Flux Kontext Pro 图像生成", "en-US": "Flux Kontext Pro"},
			MediaType: "image", ProviderCode: "openai_images", ScriptID: "openai-image", MinTierLevel: 0,
			Capabilities:            gatewayservice.ModelCapabilities{Resolutions: []string{"1024x1024", "1536x864", "864x1536"}, MaxRefImages: 4},
			PricingRule:             gatewaycontract.PricingRule{Mode: "fixed", BasePriceYuan: dec("0.08"), UpstreamCostYuan: dec("0.032")},
			FollowDefaultMultiplier: true, PriceSyncSource: "litellm", PriceUpdatedAt: &now, SortOrder: 4, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000405", ModelKey: "minimax-speech-2.8", DisplayName: "MiniMax Speech 2.8 口播配音与声音复刻",
			DisplayNameI18n: map[string]string{"zh-CN": "MiniMax Speech 2.8 口播配音与声音复刻", "en-US": "MiniMax Speech 2.8 Voice Clone & TTS"},
			MediaType: "tts", ProviderCode: "openai_speech", ScriptID: "openai-audio", MinTierLevel: 0,
			PricingRule: gatewaycontract.PricingRule{
				Mode: "char", BasePriceYuan: dec("0.03"), UpstreamCostYuan: dec("0.012"),
				PricePerKCharsYuan: dec("0.30"), UpstreamCostPerKCharsYuan: dec("0.12"), MinChargeYuan: dec("0.01"),
			},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now, SortOrder: 5, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000406", ModelKey: "suno-v4", DisplayName: "Suno v4 影视配乐与歌曲生成",
			DisplayNameI18n: map[string]string{"zh-CN": "Suno v4 影视配乐与歌曲生成", "en-US": "Suno v4 Music & BGM Generation"},
			MediaType: "music", ProviderCode: "openai_chat_audio", ScriptID: "openai-chat-audio", MinTierLevel: 0,
			Capabilities:            gatewayservice.ModelCapabilities{DurationsSec: []int{30, 60}},
			PricingRule:             gatewaycontract.PricingRule{Mode: "fixed", BasePriceYuan: dec("0.44"), UpstreamCostYuan: dec("0.20")},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now, SortOrder: 6, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000407", ModelKey: "sensevoice-asr-cloud", DisplayName: "SenseVoice 毫秒级语音转字幕",
			DisplayNameI18n: map[string]string{"zh-CN": "SenseVoice 毫秒级语音转字幕", "en-US": "SenseVoice Fast Speech-to-Text"},
			MediaType: "asr", ProviderCode: "openai_transcriptions", MinTierLevel: 0,
			PricingRule:             gatewaycontract.PricingRule{Mode: "fixed", BasePriceYuan: dec("0.01"), UpstreamCostYuan: dec("0.003")},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now, SortOrder: 7, IsActive: true,
		},
		{
			ID: "01940000-0000-7000-8000-000000000408", ModelKey: "deepseek-v3-storyboard", DisplayName: "DeepSeek V3 导演分镜与提示词编剧",
			DisplayNameI18n: map[string]string{"zh-CN": "DeepSeek V3 导演分镜与提示词编剧", "en-US": "DeepSeek V3 Storyboard & Prompt Director"},
			MediaType: "text", ProviderCode: "openai_chat", ScriptID: "openai-chat-text", MinTierLevel: 0,
			PricingRule: gatewaycontract.PricingRule{
				Mode: "token", BasePriceYuan: dec("0.02"), UpstreamCostYuan: dec("0.01"),
				InputPricePerMYuan: dec("2.00"), OutputPricePerMYuan: dec("8.00"), CachedPricePerMYuan: decPtr("0.50"),
				UpstreamInputCostPerMYuan: dec("1.00"), UpstreamOutputCostPerMYuan: dec("4.00"), UpstreamCachedCostPerMYuan: decPtr("0.25"),
				FallbackPriceYuan: dec("0.02"), MaxOutputCap: 8192,
			},
			FollowDefaultMultiplier: true, PriceSyncSource: "builtin_cn_catalog", PriceUpdatedAt: &now, SortOrder: 8, IsActive: true,
		},
	}

	for _, p := range defaultProviders {
		s.providers[p.ID] = p
	}
	for _, m := range defaultModels {
		s.models[m.ModelKey] = m
	}

	if s.pgEnabled() && database.ClaimSeedOnce(s.db.DB, "gateway_default_catalog") {
		ctx := context.Background()
		for _, p := range defaultProviders {
			_ = s.SaveProvider(ctx, p)
		}
		for _, m := range defaultModels {
			_ = s.SaveModel(ctx, m)
		}
	}
}

// ---------------- PG Row Definitions ----------------

type providerRow struct {
	ID              string          `gorm:"column:id;primaryKey"`
	Modality        string          `gorm:"column:modality"`
	ProviderCode    string          `gorm:"column:provider_code"`
	VendorPreset    string          `gorm:"column:vendor_preset"`
	Name            string          `gorm:"column:name"`
	BaseURL         string          `gorm:"column:base_url"`
	EncryptedAPIKey string          `gorm:"column:encrypted_api_key"`
	ExtraConfigJSON string          `gorm:"column:extra_config;type:jsonb"`
	Priority        int             `gorm:"column:priority"`
	Weight          int             `gorm:"column:weight"`
	QPSLimit        int             `gorm:"column:qps_limit"`
	CostFactor      decimal.Decimal `gorm:"column:cost_factor"`
	SupportedJSON   string          `gorm:"column:supported_models;type:jsonb"`
	MappingJSON     string          `gorm:"column:model_mapping;type:jsonb"`
	IsActive        bool            `gorm:"column:is_active"`
	CreatedAt       time.Time       `gorm:"column:created_at"`
	UpdatedAt       time.Time       `gorm:"column:updated_at"`
}

func (providerRow) TableName() string { return "provider_accounts" }

func (r providerRow) toDomain() gatewayservice.ProviderAccount {
	var supported []string
	mapping := map[string]string{}
	_ = json.Unmarshal([]byte(r.SupportedJSON), &supported)
	_ = json.Unmarshal([]byte(r.MappingJSON), &mapping)
	if supported == nil {
		supported = []string{}
	}
	return gatewayservice.ProviderAccount{
		ID:              r.ID,
		Modality:        r.Modality,
		ProviderCode:    r.ProviderCode,
		Protocol:        r.ProviderCode,
		VendorPreset:    r.VendorPreset,
		Name:            r.Name,
		BaseURL:         r.BaseURL,
		EncryptedAPIKey: r.EncryptedAPIKey,
		Priority:        r.Priority,
		Weight:          r.Weight,
		QPSLimit:        r.QPSLimit,
		CostFactor:      r.CostFactor.Round(4),
		SupportedModels: supported,
		ModelMapping:    mapping,
		IsActive:        r.IsActive,
	}
}

type modelExtraMeta struct {
	DisplayNameI18n     map[string]string                `json:"display_name_i18n,omitempty"`
	AllowedPlanCodes    []string                         `json:"allowed_plan_codes,omitempty"`
	Capabilities        gatewayservice.ModelCapabilities `json:"capabilities,omitempty"`
	ContextWindowTokens int                              `json:"context_window_tokens,omitempty"`
	MaxOutputTokensCap  int                              `json:"max_output_tokens_cap,omitempty"`
	ReasoningEffort     string                           `json:"reasoning_effort,omitempty"`
	RPMLimit            int                              `json:"rpm_limit,omitempty"`
}

type modelRow struct {
	ID                      string                      `gorm:"column:id;primaryKey"`
	ModelKey                string                      `gorm:"column:model_key"`
	DisplayName             string                      `gorm:"column:display_name"`
	MediaType               string                      `gorm:"column:media_type"`
	ProviderCode            string                      `gorm:"column:provider_code"`
	ScriptID                string                      `gorm:"column:script_id"`
	MinTierLevel            int                         `gorm:"column:min_tier_level"`
	PricingRuleJSON         string                      `gorm:"column:pricing_rule;type:jsonb"`
	IndependentPricing      bool                        `gorm:"column:independent_pricing"`
	FollowDefaultMultiplier bool                        `gorm:"column:follow_default_multiplier"`
	CustomMultiplier        *decimal.Decimal            `gorm:"column:custom_multiplier"`
	PriceSyncSource         string                      `gorm:"column:price_sync_source"`
	PriceUpdatedAt          *time.Time                  `gorm:"column:price_updated_at"`
	SortOrder               int                         `gorm:"column:sort_order"`
	IsActive                bool                        `gorm:"column:is_active"`
	CreatedAt               time.Time                   `gorm:"column:created_at"`
	UpdatedAt               time.Time                   `gorm:"column:updated_at"`
}

func (modelRow) TableName() string { return "model_catalog" }

type storedPricingEnvelope struct {
	gatewaycontract.PricingRule
	Meta modelExtraMeta `json:"_meta,omitempty"`
}

func (r modelRow) toDomain() gatewayservice.ModelCatalogItem {
	var env storedPricingEnvelope
	_ = json.Unmarshal([]byte(r.PricingRuleJSON), &env)
	if env.Meta.DisplayNameI18n == nil {
		env.Meta.DisplayNameI18n = map[string]string{"zh-CN": r.DisplayName}
	}
	if env.Meta.AllowedPlanCodes == nil {
		env.Meta.AllowedPlanCodes = []string{}
	}
	cw := env.Meta.ContextWindowTokens
	if cw <= 0 {
		cw = env.PricingRule.ContextWindowTokens
	}
	mo := env.Meta.MaxOutputTokensCap
	if mo <= 0 {
		mo = env.PricingRule.MaxOutputCap
	}
	return gatewayservice.ModelCatalogItem{
		ID:                      r.ID,
		ModelKey:                r.ModelKey,
		DisplayName:             r.DisplayName,
		DisplayNameI18n:         env.Meta.DisplayNameI18n,
		MediaType:               r.MediaType,
		ProviderCode:            r.ProviderCode,
		Protocol:                r.ProviderCode,
		ScriptID:                r.ScriptID,
		ContextWindowTokens:     cw,
		MaxOutputTokensCap:      mo,
		ReasoningEffort:         env.Meta.ReasoningEffort,
		RPMLimit:                env.Meta.RPMLimit,
		MinTierLevel:            r.MinTierLevel,
		AllowedPlanCodes:        env.Meta.AllowedPlanCodes,
		Capabilities:            env.Meta.Capabilities,
		PricingRule:             env.PricingRule,
		IndependentPricing:      r.IndependentPricing,
		FollowDefaultMultiplier: r.FollowDefaultMultiplier,
		CustomMultiplier:        r.CustomMultiplier,
		PriceSyncSource:         r.PriceSyncSource,
		PriceUpdatedAt:          r.PriceUpdatedAt,
		SortOrder:               r.SortOrder,
		IsActive:                r.IsActive,
	}
}

type callRow struct {
	ID               string          `gorm:"column:id;primaryKey"`
	UserID           string          `gorm:"column:user_id"`
	HoldID           *string         `gorm:"column:hold_id"`
	IdempotencyKey   string          `gorm:"column:idempotency_key"`
	MediaType        string          `gorm:"column:media_type"`
	ModelKey         string          `gorm:"column:model_key"`
	CallMode         string          `gorm:"column:call_mode"`
	ChannelID        *string         `gorm:"column:channel_id"`
	ChannelName      string          `gorm:"column:channel_name"`
	Protocol         string          `gorm:"column:protocol"`
	UpstreamModelID  string          `gorm:"column:upstream_model_id"`
	UpstreamTaskID   string          `gorm:"column:upstream_task_id"`
	AuxLookupID      string          `gorm:"column:aux_lookup_id"`
	PromptPreview    string          `gorm:"column:prompt_preview"`
	MediaURL         string          `gorm:"column:media_url"`
	PromptTokens     int             `gorm:"column:prompt_tokens"`
	CompletionTokens int             `gorm:"column:completion_tokens"`
	CachedTokens     int             `gorm:"column:cached_tokens"`
	CharCount        int             `gorm:"column:char_count"`
	UsageUnits       decimal.Decimal `gorm:"column:usage_units"`
	LatencyMs        int             `gorm:"column:latency_ms"`
	DiscountRate     string          `gorm:"column:discount_rate"`
	PricingMode      string          `gorm:"column:pricing_mode"`
	ReservedYuan     decimal.Decimal `gorm:"column:reserved_yuan"`
	SettledYuan      decimal.Decimal `gorm:"column:settled_yuan"`
	CostYuan         decimal.Decimal `gorm:"column:cost_yuan"`
	Status           string          `gorm:"column:status"`
	BillingState     string          `gorm:"column:billing_state"`
	ErrorCode        string          `gorm:"column:error_code"`
	ErrorMessage     string          `gorm:"column:error_message"`
	AttemptsJSON     string          `gorm:"column:route_attempts;type:jsonb"`
	CreatedAt        time.Time       `gorm:"column:created_at"`
	FinishedAt       *time.Time      `gorm:"column:finished_at"`
}

func (callRow) TableName() string { return "model_calls" }

func (r callRow) toDomain() gatewayservice.ModelCallRecord {
	var attempts []gatewayservice.RouteAttempt
	_ = json.Unmarshal([]byte(r.AttemptsJSON), &attempts)
	out := gatewayservice.ModelCallRecord{
		ID:               r.ID,
		UserID:           r.UserID,
		IdempotencyKey:   r.IdempotencyKey,
		MediaType:        r.MediaType,
		ModelKey:         r.ModelKey,
		CallMode:         r.CallMode,
		ChannelName:      r.ChannelName,
		Protocol:         r.Protocol,
		UpstreamModelID:  r.UpstreamModelID,
		UpstreamTaskID:   r.UpstreamTaskID,
		AuxLookupID:      r.AuxLookupID,
		PromptPreview:    r.PromptPreview,
		MediaURL:         r.MediaURL,
		PromptTokens:     r.PromptTokens,
		CompletionTokens: r.CompletionTokens,
		CachedTokens:     r.CachedTokens,
		CharCount:        r.CharCount,
		UsageUnits:       r.UsageUnits.Round(6),
		LatencyMs:        r.LatencyMs,
		DiscountRate:     r.DiscountRate,
		PricingMode:      r.PricingMode,
		ReservedYuan:     r.ReservedYuan.Round(6),
		SettledYuan:      r.SettledYuan.Round(6),
		CostYuan:         r.CostYuan.Round(6),
		Status:           r.Status,
		BillingState:     r.BillingState,
		ErrorCode:        r.ErrorCode,
		ErrorMessage:     r.ErrorMessage,
		RouteAttempts:    attempts,
		CreatedAt:        r.CreatedAt,
		FinishedAt:       r.FinishedAt,
	}
	if r.HoldID != nil {
		out.HoldID = *r.HoldID
	}
	if r.ChannelID != nil {
		out.ChannelID = *r.ChannelID
	}
	return out
}

func uuidPtr(v string) *string {
	clean := strings.TrimSpace(v)
	if clean == "" || !uuidv7.IsValid(clean) {
		return nil
	}
	return &clean
}

// ---------------- Providers ----------------

func (s *Store) ListProviders(ctx context.Context) ([]gatewayservice.ProviderAccount, error) {
	if s.pgEnabled() {
		var rows []providerRow
		if err := s.db.DB.WithContext(ctx).Order("priority DESC, created_at ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]gatewayservice.ProviderAccount, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]gatewayservice.ProviderAccount, 0, len(s.providers))
	for _, p := range s.providers {
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) GetProvider(ctx context.Context, id string) (*gatewayservice.ProviderAccount, bool) {
	if s.pgEnabled() {
		var r providerRow
		if err := s.db.DB.WithContext(ctx).Where("id = ?", id).First(&r).Error; err != nil {
			return nil, false
		}
		dom := r.toDomain()
		return &dom, true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.providers[id]
	if !ok {
		return nil, false
	}
	return &p, true
}

func (s *Store) SaveProvider(ctx context.Context, acc gatewayservice.ProviderAccount) error {
	if acc.ID == "" {
		acc.ID = uuidv7.New()
	}
	if s.pgEnabled() {
		supJSON, _ := json.Marshal(acc.SupportedModels)
		if acc.SupportedModels == nil {
			supJSON = []byte("[]")
		}
		mapJSON, _ := json.Marshal(acc.ModelMapping)
		if acc.ModelMapping == nil {
			mapJSON = []byte("{}")
		}
		now := time.Now().UTC()
		row := providerRow{
			ID:              acc.ID,
			Modality:        acc.Modality,
			ProviderCode:    acc.ProviderCode,
			VendorPreset:    acc.VendorPreset,
			Name:            acc.Name,
			BaseURL:         acc.BaseURL,
			EncryptedAPIKey: acc.EncryptedAPIKey,
			ExtraConfigJSON: "{}",
			Priority:        acc.Priority,
			Weight:          acc.Weight,
			QPSLimit:        acc.QPSLimit,
			CostFactor:      acc.CostFactor,
			SupportedJSON:   string(supJSON),
			MappingJSON:     string(mapJSON),
			IsActive:        acc.IsActive,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		return s.db.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"modality", "provider_code", "vendor_preset", "name", "base_url",
				"encrypted_api_key", "priority", "weight", "qps_limit", "cost_factor",
				"supported_models", "model_mapping", "is_active", "updated_at",
			}),
		}).Create(&row).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers[acc.ID] = acc
	return nil
}

func (s *Store) DeleteProvider(ctx context.Context, id string) error {
	if s.pgEnabled() {
		res := s.db.DB.WithContext(ctx).Where("id = ?", id).Delete(&providerRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.providers[id]; !ok {
		return errs.NotFound()
	}
	delete(s.providers, id)
	return nil
}

// ---------------- Models & Pricing Config ----------------

func (s *Store) ListModels(ctx context.Context) ([]gatewayservice.ModelCatalogItem, error) {
	if s.pgEnabled() {
		var rows []modelRow
		if err := s.db.DB.WithContext(ctx).Order("sort_order ASC, created_at ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]gatewayservice.ModelCatalogItem, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]gatewayservice.ModelCatalogItem, 0, len(s.models))
	for _, m := range s.models {
		out = append(out, m)
	}
	return out, nil
}

func (s *Store) GetModel(ctx context.Context, modelKey string) (*gatewayservice.ModelCatalogItem, bool) {
	if s.pgEnabled() {
		var r modelRow
		if err := s.db.DB.WithContext(ctx).Where("model_key = ?", modelKey).First(&r).Error; err != nil {
			return nil, false
		}
		dom := r.toDomain()
		return &dom, true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.models[modelKey]
	if !ok {
		return nil, false
	}
	return &m, true
}

func (s *Store) SaveModel(ctx context.Context, item gatewayservice.ModelCatalogItem) error {
	if item.ID == "" {
		item.ID = uuidv7.New()
	}
	if s.pgEnabled() {
		env := storedPricingEnvelope{
			PricingRule: item.PricingRule,
			Meta: modelExtraMeta{
				DisplayNameI18n:     item.DisplayNameI18n,
				AllowedPlanCodes:    item.AllowedPlanCodes,
				Capabilities:        item.Capabilities,
				ContextWindowTokens: item.ContextWindowTokens,
				MaxOutputTokensCap:  item.MaxOutputTokensCap,
				ReasoningEffort:     item.ReasoningEffort,
				RPMLimit:            item.RPMLimit,
			},
		}
		ruleJSON, _ := json.Marshal(env)
		now := time.Now().UTC()
		row := modelRow{
			ID:                      item.ID,
			ModelKey:                item.ModelKey,
			DisplayName:             item.DisplayName,
			MediaType:               item.MediaType,
			ProviderCode:            item.ProviderCode,
			ScriptID:                item.ScriptID,
			MinTierLevel:            item.MinTierLevel,
			PricingRuleJSON:         string(ruleJSON),
			IndependentPricing:      item.IndependentPricing,
			FollowDefaultMultiplier: item.FollowDefaultMultiplier,
			CustomMultiplier:        item.CustomMultiplier,
			PriceSyncSource:         item.PriceSyncSource,
			PriceUpdatedAt:          item.PriceUpdatedAt,
			SortOrder:               item.SortOrder,
			IsActive:                item.IsActive,
			CreatedAt:               now,
			UpdatedAt:               now,
		}
		return s.db.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "model_key"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"display_name", "media_type", "provider_code", "script_id", "min_tier_level",
				"pricing_rule", "independent_pricing", "follow_default_multiplier", "custom_multiplier",
				"price_sync_source", "price_updated_at", "sort_order", "is_active", "updated_at",
			}),
		}).Create(&row).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.models[item.ModelKey] = item
	return nil
}

func (s *Store) DeleteModel(ctx context.Context, modelKey string) error {
	if s.pgEnabled() {
		res := s.db.DB.WithContext(ctx).Where("model_key = ?", modelKey).Delete(&modelRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.models[modelKey]; !ok {
		return errs.NotFound()
	}
	delete(s.models, modelKey)
	return nil
}

func (s *Store) LoadPricingConfig(ctx context.Context) (gatewayservice.PricingSyncConfig, bool) {
	if s.pgEnabled() {
		var raw string
		err := s.db.DB.WithContext(ctx).Raw(`SELECT value_text FROM sys_configs WHERE key = $1`, pricingConfigSysKey).Scan(&raw).Error
		if err == nil && strings.TrimSpace(raw) != "" {
			var cfg gatewayservice.PricingSyncConfig
			if json.Unmarshal([]byte(raw), &cfg) == nil {
				return cfg, true
			}
		}
		return gatewayservice.DefaultPricingSyncConfig(), false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pricingCfg, true
}

func (s *Store) SavePricingConfig(ctx context.Context, cfg gatewayservice.PricingSyncConfig) error {
	if s.pgEnabled() {
		raw, err := json.Marshal(cfg)
		if err != nil {
			return err
		}
		return s.db.DB.WithContext(ctx).Exec(`
			INSERT INTO sys_configs (key, value_text, description, updated_at)
			VALUES ($1, $2, '模型网关分层倍率与外部报价同步配置', NOW())
			ON CONFLICT (key) DO UPDATE SET value_text = EXCLUDED.value_text, updated_at = NOW()
		`, pricingConfigSysKey, string(raw)).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pricingCfg = cfg
	return nil
}

// ---------------- Model Calls (`model_calls`) ----------------

func (s *Store) SaveCall(ctx context.Context, rec gatewayservice.ModelCallRecord) error {
	if rec.ID == "" {
		rec.ID = uuidv7.New()
	}
	if rec.IdempotencyKey == "" {
		rec.IdempotencyKey = rec.ID
	}
	if s.pgEnabled() {
		attJSON, _ := json.Marshal(rec.RouteAttempts)
		if rec.RouteAttempts == nil {
			attJSON = []byte("[]")
		}
		row := callRow{
			ID:               rec.ID,
			UserID:           rec.UserID,
			HoldID:           uuidPtr(rec.HoldID),
			IdempotencyKey:   rec.IdempotencyKey,
			MediaType:        rec.MediaType,
			ModelKey:         rec.ModelKey,
			CallMode:         rec.CallMode,
			ChannelID:        uuidPtr(rec.ChannelID),
			ChannelName:      rec.ChannelName,
			Protocol:         rec.Protocol,
			UpstreamModelID:  rec.UpstreamModelID,
			UpstreamTaskID:   rec.UpstreamTaskID,
			AuxLookupID:      rec.AuxLookupID,
			PromptPreview:    rec.PromptPreview,
			MediaURL:         rec.MediaURL,
			PromptTokens:     rec.PromptTokens,
			CompletionTokens: rec.CompletionTokens,
			CachedTokens:     rec.CachedTokens,
			CharCount:        rec.CharCount,
			UsageUnits:       rec.UsageUnits,
			LatencyMs:        rec.LatencyMs,
			DiscountRate:     rec.DiscountRate,
			PricingMode:      rec.PricingMode,
			ReservedYuan:     rec.ReservedYuan,
			SettledYuan:      rec.SettledYuan,
			CostYuan:         rec.CostYuan,
			Status:           rec.Status,
			BillingState:     rec.BillingState,
			ErrorCode:        rec.ErrorCode,
			ErrorMessage:     rec.ErrorMessage,
			AttemptsJSON:     string(attJSON),
			CreatedAt:        rec.CreatedAt,
			FinishedAt:       rec.FinishedAt,
		}
		return s.db.DB.WithContext(ctx).Create(&row).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[rec.ID] = rec
	return nil
}

func (s *Store) GetCall(ctx context.Context, id string) (*gatewayservice.ModelCallRecord, bool) {
	if s.pgEnabled() {
		var r callRow
		if err := s.db.DB.WithContext(ctx).Where("id = ?", id).First(&r).Error; err != nil {
			return nil, false
		}
		dom := r.toDomain()
		return &dom, true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.calls[id]
	if !ok {
		return nil, false
	}
	return &c, true
}

func (s *Store) FindCallByUpstreamID(ctx context.Context, userID, upstreamID string) (*gatewayservice.ModelCallRecord, bool) {
	if upstreamID == "" {
		return nil, false
	}
	if s.pgEnabled() {
		q := s.db.DB.WithContext(ctx).Where("(upstream_task_id = ? OR aux_lookup_id = ?)", upstreamID, upstreamID)
		if userID != "" {
			q = q.Where("user_id = ?", userID)
		}
		var r callRow
		if err := q.Order("created_at DESC").First(&r).Error; err != nil {
			return nil, false
		}
		dom := r.toDomain()
		return &dom, true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var best *gatewayservice.ModelCallRecord
	for _, c := range s.calls {
		if userID != "" && c.UserID != userID {
			continue
		}
		if c.UpstreamTaskID == upstreamID || c.AuxLookupID == upstreamID {
			cp := c
			if best == nil || cp.CreatedAt.After(best.CreatedAt) {
				best = &cp
			}
		}
	}
	if best == nil {
		return nil, false
	}
	return best, true
}

func (s *Store) UpdateCall(ctx context.Context, rec gatewayservice.ModelCallRecord) error {
	if s.pgEnabled() {
		return s.db.DB.WithContext(ctx).Model(&callRow{}).Where("id = ?", rec.ID).Updates(map[string]any{
			"aux_lookup_id": rec.AuxLookupID,
			"media_url":     rec.MediaURL,
			"settled_yuan":  rec.SettledYuan,
			"cost_yuan":     rec.CostYuan,
			"status":        rec.Status,
			"billing_state": rec.BillingState,
			"error_code":    rec.ErrorCode,
			"error_message": rec.ErrorMessage,
			"finished_at":   rec.FinishedAt,
		}).Error
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[rec.ID] = rec
	return nil
}

func (s *Store) ListCalls(ctx context.Context, status, modality string, limit int) ([]gatewayservice.ModelCallRecord, error) {
	if limit <= 0 {
		limit = 500
	}
	if s.pgEnabled() {
		q := s.db.DB.WithContext(ctx).Model(&callRow{})
		if status != "" {
			q = q.Where("status = ?", status)
		}
		if modality != "" {
			q = q.Where("media_type = ?", modality)
		}
		var rows []callRow
		if err := q.Order("created_at DESC").Limit(limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]gatewayservice.ModelCallRecord, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]gatewayservice.ModelCallRecord, 0, len(s.calls))
	for _, c := range s.calls {
		if status != "" && c.Status != status {
			continue
		}
		if modality != "" && gatewayservice.NormalizeModality(c.MediaType) != modality {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) ListCallsByUser(ctx context.Context, userID string, limit int) ([]gatewayservice.ModelCallRecord, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return []gatewayservice.ModelCallRecord{}, nil
	}
	if limit <= 0 {
		limit = 500
	}
	if s.pgEnabled() {
		if !uuidv7.IsValid(uid) {
			return []gatewayservice.ModelCallRecord{}, nil
		}
		var rows []callRow
		if err := s.db.DB.WithContext(ctx).Where("user_id = ?", uid).Order("created_at DESC").Limit(limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]gatewayservice.ModelCallRecord, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.toDomain())
		}
		return out, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]gatewayservice.ModelCallRecord, 0, 32)
	for _, c := range s.calls {
		if c.UserID == uid {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) DeleteCall(ctx context.Context, id string) error {
	if s.pgEnabled() {
		res := s.db.DB.WithContext(ctx).Where("id = ?", id).Delete(&callRow{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errs.NotFound()
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.calls[id]; !ok {
		return errs.NotFound()
	}
	delete(s.calls, id)
	return nil
}
