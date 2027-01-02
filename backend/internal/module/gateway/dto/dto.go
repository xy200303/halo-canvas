package dto

import (
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

func ParseOptDecimal(raw string) decimal.Decimal {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil {
		return decimal.Zero
	}
	return d
}

type PricingConfigUpdatePayload struct {
	PriceSource      string `json:"price_source"`
	CustomPricingURL string `json:"custom_pricing_url"`
	UsdToCnyRate     string `json:"usd_to_cny_rate"`
	GlobalMultiplier string `json:"global_multiplier"`
	TextMultiplier   string `json:"text_multiplier"`
	ImageMultiplier  string `json:"image_multiplier"`
	VideoMultiplier  string `json:"video_multiplier"`
	TTSMultiplier    string `json:"tts_multiplier"`
	MusicMultiplier  string `json:"music_multiplier"`
	ASRMultiplier    string `json:"asr_multiplier"`
	AudioMultiplier  string `json:"audio_multiplier"`
}

// UpdatePricingConfigRequest 同时支持嵌套 {"config":{...},"recalculate_following":true} 与管理台扁平直传 PricingSyncConfigDTO。
type UpdatePricingConfigRequest struct {
	Config               *PricingConfigUpdatePayload `json:"config"`
	RecalculateFollowing *bool                       `json:"recalculate_following"`
	PricingConfigUpdatePayload
}

func (r UpdatePricingConfigRequest) Effective() (PricingConfigUpdatePayload, bool) {
	recalc := true
	if r.RecalculateFollowing != nil {
		recalc = *r.RecalculateFollowing
	}
	if r.Config != nil {
		return *r.Config, recalc
	}
	return r.PricingConfigUpdatePayload, recalc
}

type PreviewPriceSyncRequest struct {
	PriceSource      string `json:"price_source"`
	CustomPricingURL string `json:"custom_pricing_url"`
	UsdToCnyRate     string `json:"usd_to_cny_rate"`
	Modality         string `json:"modality"`
	RefreshRemote    *bool  `json:"refresh_remote"`
}

type ApplyPriceSyncRequest struct {
	ModelKeys              []string `json:"model_keys"`
	ForceOverrideConflicts bool     `json:"force_override_conflicts"`
	PriceSource            string   `json:"price_source"`
	CustomPricingURL       string   `json:"custom_pricing_url"`
	UsdToCnyRate           string   `json:"usd_to_cny_rate"`
	Modality               string   `json:"modality"`
}

type ProviderDiscoveryRequest struct {
	ProviderID string   `json:"provider_id"`
	Protocol   string   `json:"protocol"`
	BaseURL    string   `json:"base_url"`
	APIKey     string   `json:"api_key"`
	ModelKeys  []string `json:"model_keys"`
}

type ProviderAccountPayload struct {
	ID              string            `json:"id"`
	Modality        string            `json:"modality"`
	ProviderCode    string            `json:"provider_code"`
	Protocol        string            `json:"protocol"`
	VendorPreset    string            `json:"vendor_preset"`
	Name            string            `json:"name"`
	BaseURL         string            `json:"base_url"`
	Priority        int               `json:"priority"`
	Weight          int               `json:"weight"`
	QPSLimit        int               `json:"qps_limit"`
	CostFactor      string            `json:"cost_factor"`
	SupportedModels []string          `json:"supported_models"`
	ModelMapping    map[string]string `json:"model_mapping"`
	IsActive        *bool             `json:"is_active"`
}

// UpsertProviderRequest 同时支持嵌套 {"account":{...},"plain_api_key":"..."} 与管理台扁平直传渠道对象 + "api_key"。
type UpsertProviderRequest struct {
	Account     *ProviderAccountPayload `json:"account"`
	PlainAPIKey string                  `json:"plain_api_key"`
	APIKey      string                  `json:"api_key"`
	ProviderAccountPayload
}

func (r UpsertProviderRequest) Effective() (ProviderAccountPayload, string, bool) {
	acc := r.ProviderAccountPayload
	if r.Account != nil {
		acc = *r.Account
	}
	key := strings.TrimSpace(r.PlainAPIKey)
	if key == "" {
		key = strings.TrimSpace(r.APIKey)
	}
	isActive := true
	if acc.IsActive != nil {
		isActive = *acc.IsActive
	}
	return acc, key, isActive
}

// UserUsageLogView 是面向终端用户的模型用量明细只读视图，彻底剥离上游渠道、真实模型映射、路由重试与采购成本/毛利等内部商业敏感字段。
type UserUsageLogView struct {
	ID               string          `json:"id"`
	UserID           string          `json:"user_id"`
	HoldID           string          `json:"hold_id,omitempty"`
	IdempotencyKey   string          `json:"idempotency_key"`
	MediaType        string          `json:"media_type"`
	ModelKey         string          `json:"model_key"`
	CallMode         string          `json:"call_mode"`
	Protocol         string          `json:"protocol"`
	UpstreamTaskID   string          `json:"upstream_task_id,omitempty"`
	PromptPreview    string          `json:"prompt"`
	MediaURL         string          `json:"media_url,omitempty"`
	PromptTokens     int             `json:"prompt_tokens"`
	CompletionTokens int             `json:"completion_tokens"`
	CachedTokens     int             `json:"cached_tokens"`
	CharCount        int             `json:"char_count"`
	UsageUnits       decimal.Decimal `json:"usage_units"`
	LatencyMs        int             `json:"latency_ms"`
	DiscountRate     string          `json:"discount_rate"`
	PricingMode      string          `json:"pricing_mode"`
	ReservedYuan     decimal.Decimal `json:"estimated_yuan"`
	SettledYuan      decimal.Decimal `json:"charged_yuan"`
	Status           string          `json:"status"`
	BillingState     string          `json:"billing_state"`
	ErrorCode        string          `json:"error_code,omitempty"`
	ErrorMessage     string          `json:"error_message,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	FinishedAt       *time.Time      `json:"finished_at,omitempty"`
}
