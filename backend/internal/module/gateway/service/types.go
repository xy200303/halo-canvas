package service

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
)

type ProtocolSpec struct {
	Code          string `json:"code"`
	ScriptID      string `json:"script_id,omitempty"`
	Modality      string `json:"modality"`
	ExecutionMode string `json:"execution_mode"`
	IconBrand     string `json:"icon_brand,omitempty"`
	Name          string `json:"name"`
	EndpointHint  string `json:"endpoint_hint"`
	Description   string `json:"description"`
}

type ChannelPresetSpec struct {
	ID                 string   `json:"id"`
	Modality           string   `json:"modality"`
	IconBrand          string   `json:"icon_brand,omitempty"`
	VendorName         string   `json:"vendor_name"`
	DefaultChannelName string   `json:"default_channel_name"`
	DefaultProtocol    string   `json:"default_protocol"`
	DefaultBaseURL     string   `json:"default_base_url"`
	ConsoleLocation    string   `json:"console_location"`
	ConsoleURL         string   `json:"console_url"`
	DocsURL            string   `json:"docs_url"`
	SetupNotes         string   `json:"setup_notes"`
	RecommendedModels  []string `json:"recommended_models"`
}

type PresetsCatalog struct {
	Protocols []ProtocolSpec      `json:"protocols"`
	Presets   []ChannelPresetSpec `json:"presets"`
}

type RouteAttempt struct {
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Protocol    string `json:"protocol"`
	Priority    int    `json:"priority"`
	Weight      int    `json:"weight"`
	Status      string `json:"status"`
	LatencyMs   int    `json:"latency_ms"`
	Error       string `json:"error,omitempty"`
}

type ProviderAccount struct {
	ID              string            `json:"id"`
	Modality        string            `json:"modality"`
	ProviderCode    string            `json:"provider_code"`
	Protocol        string            `json:"protocol"`
	VendorPreset    string            `json:"vendor_preset,omitempty"`
	Name            string            `json:"name"`
	BaseURL         string            `json:"base_url"`
	MaskedAPIKey    string            `json:"masked_api_key"`
	EncryptedAPIKey string            `json:"-"`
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
	ConsecFailures  int               `json:"-"`
	AvgLatencyMs    int               `json:"avg_latency_ms"`
	CooldownUntil   *time.Time        `json:"cooldown_until,omitempty"`
	HealthStatus    string            `json:"health_status"`
	KeyCursor       uint64            `json:"-"`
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

type ProviderModelCheck struct {
	ModelKey string `json:"model_key"`
	Verified bool   `json:"verified"`
}

type ProviderProbeResult struct {
	ChannelID       string               `json:"channel_id,omitempty"`
	ChannelName     string               `json:"channel_name,omitempty"`
	Protocol        string               `json:"protocol"`
	Reachable       bool                 `json:"reachable"`
	StatusCode      int                  `json:"status_code,omitempty"`
	LatencyMs       int                  `json:"latency_ms"`
	StatusText      string               `json:"status_text"`
	DiscoveredCount int                  `json:"discovered_count,omitempty"`
	Checks          []ProviderModelCheck `json:"checks,omitempty"`
}

type DiscoveredModelItem struct {
	ID           string   `json:"id"`
	DisplayName  string   `json:"display_name"`
	Modality     string   `json:"modality"`
	Capabilities []string `json:"capabilities"`
}

type ProviderDiscoveryInput struct {
	ProviderID string   `json:"provider_id,omitempty"`
	Protocol   string   `json:"protocol"`
	BaseURL    string   `json:"base_url"`
	APIKey     string   `json:"api_key,omitempty"`
	ModelKeys  []string `json:"model_keys,omitempty"`
}

type ProviderDiscoveryResult struct {
	StatusCode int                   `json:"status_code"`
	LatencyMs  int                   `json:"latency_ms"`
	Models     []DiscoveredModelItem `json:"models"`
}

type ModelCapabilities struct {
	Resolutions      []string `json:"resolutions,omitempty"`
	DurationsSec     []int    `json:"durations_sec,omitempty"`
	FirstLastFrame   bool     `json:"first_last_frame,omitempty"`
	MaxRefImages     int      `json:"max_ref_images,omitempty"`
	TextCapabilities []string `json:"text_capabilities,omitempty"`
}

type ModelCatalogItem struct {
	ID                      string                      `json:"id"`
	ModelKey                string                      `json:"model_key"`
	DisplayName             string                      `json:"display_name"`
	DisplayNameI18n         map[string]string           `json:"display_name_i18n"`
	MediaType               string                      `json:"media_type"`
	ProviderCode            string                      `json:"provider_code"`
	Protocol                string                      `json:"protocol"`
	ScriptID                string                      `json:"script_id"`
	ContextWindow           string                      `json:"context_window,omitempty"`
	ContextWindowTokens     int                         `json:"context_window_tokens,omitempty"`
	MaxOutputTokensCap      int                         `json:"max_output_tokens_cap,omitempty"`
	ReasoningEffort         string                      `json:"reasoning_effort,omitempty"`
	RPMLimit                int                         `json:"rpm_limit,omitempty"`
	MinTierLevel            int                         `json:"min_tier_level"`
	AllowedPlanCodes        []string                    `json:"allowed_plan_codes"`
	Capabilities            ModelCapabilities           `json:"capabilities"`
	PricingRule             gatewaycontract.PricingRule `json:"pricing_rule"`
	IndependentPricing      bool                        `json:"independent_pricing"`
	FollowDefaultMultiplier bool                        `json:"follow_default_multiplier"`
	CustomMultiplier        *decimal.Decimal            `json:"custom_multiplier,omitempty"`
	EffectiveMultiplier     string                      `json:"effective_multiplier"`
	PriceSyncSource         string                      `json:"price_sync_source"`
	PriceUpdatedAt          *time.Time                  `json:"price_updated_at,omitempty"`
	ActiveChannelCount      int                         `json:"active_channel_count"`
	HasLiveChannel          bool                        `json:"has_live_channel"`
	BoundChannels           []BoundChannelBrief         `json:"bound_channels"`
	LockedByTier            bool                        `json:"locked_by_tier"`
	SortOrder               int                         `json:"sort_order"`
	IsActive                bool                        `json:"is_active"`
}

type RouteCandidate struct {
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

type PublicModelBenchmark struct {
	ModelKey                   string                             `json:"model_key"`
	Aliases                    []string                           `json:"aliases,omitempty"`
	DisplayName                string                             `json:"display_name"`
	Modality                   string                             `json:"modality"`
	Vendor                     string                             `json:"vendor"`
	DefaultProtocol            string                             `json:"default_protocol"`
	PricingMode                string                             `json:"pricing_mode"`
	ContextWindowTokens        int                                `json:"context_window_tokens,omitempty"`
	MaxOutputTokensCap         int                                `json:"max_output_tokens_cap,omitempty"`
	UpstreamCostYuan           decimal.Decimal                    `json:"upstream_cost_yuan"`
	UpstreamInputCostPerMYuan  decimal.Decimal                    `json:"upstream_input_cost_per_m_yuan"`
	UpstreamOutputCostPerMYuan decimal.Decimal                    `json:"upstream_output_cost_per_m_yuan"`
	UpstreamCachedCostPerMYuan *decimal.Decimal                   `json:"upstream_cached_cost_per_m_yuan,omitempty"`
	UpstreamCostPerKCharsYuan  decimal.Decimal                    `json:"upstream_cost_per_k_chars_yuan"`
	MatrixCosts                []gatewaycontract.PricingMatrixRow `json:"matrix_costs,omitempty"`
	Source                     string                             `json:"source"`
}

// PricingSyncConfig 实现「全局倍率 -> 分类倍率（未设/0 自动继承全局）-> 单模型独立锁价」三层定价治理。
type PricingSyncConfig struct {
	PriceSource      string          `json:"price_source"`
	CustomPricingURL string          `json:"custom_pricing_url"`
	UsdToCnyRate     decimal.Decimal `json:"usd_to_cny_rate"`
	GlobalMultiplier decimal.Decimal `json:"global_multiplier"`
	TextMultiplier   decimal.Decimal `json:"text_multiplier"`
	ImageMultiplier  decimal.Decimal `json:"image_multiplier"`
	VideoMultiplier  decimal.Decimal `json:"video_multiplier"`
	TTSMultiplier    decimal.Decimal `json:"tts_multiplier"`
	MusicMultiplier  decimal.Decimal `json:"music_multiplier"`
	ASRMultiplier    decimal.Decimal `json:"asr_multiplier"`
	AudioMultiplier  decimal.Decimal `json:"audio_multiplier,omitempty"`
	LastSyncedAt     *time.Time      `json:"last_synced_at,omitempty"`
	LastSyncedCount  int             `json:"last_synced_count"`
	LastSyncMessage  string          `json:"last_sync_message"`
}

type ModelPriceDiff struct {
	ModelKey           string                      `json:"model_key"`
	DisplayName        string                      `json:"display_name"`
	MediaType          string                      `json:"media_type"`
	PricingMode        string                      `json:"pricing_mode"`
	BenchmarkSource    string                      `json:"benchmark_source"`
	AppliedMultiplier  string                      `json:"applied_multiplier"`
	IndependentPricing bool                        `json:"independent_pricing"`
	HasConflict        bool                        `json:"has_conflict"`
	ConflictReason     string                      `json:"conflict_reason,omitempty"`
	OldCostSummary     string                      `json:"old_cost_summary"`
	OldPriceSummary    string                      `json:"old_price_summary"`
	NewCostSummary     string                      `json:"new_cost_summary"`
	NewPriceSummary    string                      `json:"new_price_summary"`
	OldRule            gatewaycontract.PricingRule `json:"old_rule"`
	NewRule            gatewaycontract.PricingRule `json:"new_rule"`
}

type PricingSyncPreview struct {
	Diffs            []ModelPriceDiff `json:"diffs"`
	SkippedKeys      []string         `json:"skipped_keys,omitempty"`
	ConflictCount    int              `json:"conflict_count"`
	UnchangedCount   int              `json:"unchanged_count"`
	UnmatchedCount   int              `json:"unmatched_count"`
	RemoteBenchmarks int              `json:"remote_benchmarks"`
	TotalBenchmarks  int              `json:"total_benchmarks"`
	SourceUsed       string           `json:"source_used"`
	UsdToCnyRate     string           `json:"usd_to_cny_rate,omitempty"`
	PreviewedAt      time.Time        `json:"previewed_at"`
}

type PriceSyncOverrideInput struct {
	PriceSource      string
	CustomPricingURL string
	UsdToCnyRate     decimal.Decimal
	Modality         string
	RefreshRemote    bool
}

type PricingSyncResult struct {
	UpdatedModels    int       `json:"updated_models"`
	RemoteBenchmarks int       `json:"remote_benchmarks"`
	TotalBenchmarks  int       `json:"total_benchmarks"`
	SourceUsed       string    `json:"source_used"`
	SyncedAt         time.Time `json:"synced_at"`
	Message          string    `json:"message"`
}

type ModelCallRecord struct {
	ID               string          `json:"id"`
	UserID           string          `json:"user_id"`
	UserPhone        string          `json:"user_phone,omitempty"`
	HoldID           string          `json:"hold_id,omitempty"`
	IdempotencyKey   string          `json:"idempotency_key"`
	MediaType        string          `json:"media_type"`
	ModelKey         string          `json:"model_key"`
	CallMode         string          `json:"call_mode"` // sync | async
	ChannelID        string          `json:"channel_id,omitempty"`
	ChannelName      string          `json:"channel_name"`
	Protocol         string          `json:"protocol"`
	UpstreamModelID  string          `json:"upstream_model_id"`
	UpstreamTaskID   string          `json:"upstream_task_id,omitempty"`
	AuxLookupID      string          `json:"aux_lookup_id,omitempty"`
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
	CostYuan         decimal.Decimal `json:"upstream_cost_yuan"`
	Status           string          `json:"status"` // queued | running | succeeded | failed | refunded
	BillingState     string          `json:"billing_state"`
	ErrorCode        string          `json:"error_code,omitempty"`
	ErrorMessage     string          `json:"error_message,omitempty"`
	RouteAttempts    []RouteAttempt  `json:"route_attempts,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	FinishedAt       *time.Time      `json:"finished_at,omitempty"`
}

type QuoteClient interface {
	FetchBenchmarks(ctx context.Context, source, customURL string, usdToCny decimal.Decimal) ([]PublicModelBenchmark, error)
}

type Store interface {
	ListProviders(ctx context.Context) ([]ProviderAccount, error)
	GetProvider(ctx context.Context, id string) (*ProviderAccount, bool)
	SaveProvider(ctx context.Context, acc ProviderAccount) error
	DeleteProvider(ctx context.Context, id string) error

	ListModels(ctx context.Context) ([]ModelCatalogItem, error)
	GetModel(ctx context.Context, modelKey string) (*ModelCatalogItem, bool)
	SaveModel(ctx context.Context, item ModelCatalogItem) error
	DeleteModel(ctx context.Context, modelKey string) error

	LoadPricingConfig(ctx context.Context) (PricingSyncConfig, bool)
	SavePricingConfig(ctx context.Context, cfg PricingSyncConfig) error

	SaveCall(ctx context.Context, rec ModelCallRecord) error
	GetCall(ctx context.Context, id string) (*ModelCallRecord, bool)
	FindCallByUpstreamID(ctx context.Context, userID, upstreamID string) (*ModelCallRecord, bool)
	UpdateCall(ctx context.Context, rec ModelCallRecord) error
	ListCalls(ctx context.Context, status, modality string, limit int) ([]ModelCallRecord, error)
	ListCallsByUser(ctx context.Context, userID string, limit int) ([]ModelCallRecord, error)
	DeleteCall(ctx context.Context, id string) error
}
