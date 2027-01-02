package contract

import (
	"context"

	"github.com/shopspring/decimal"
)

type PricingMatrixRow struct {
	Resolution       string          `json:"resolution"`
	DurationSec      int             `json:"duration_sec"`
	PriceYuan        decimal.Decimal `json:"price_yuan"`
	UpstreamCostYuan decimal.Decimal `json:"upstream_cost_yuan"`
	MinTierLevel     int             `json:"min_tier_level,omitempty"`
}

type PricingRule struct {
	Mode                       string             `json:"mode"` // token | fixed | matrix | char
	BasePriceYuan              decimal.Decimal    `json:"base_price_yuan"`
	UpstreamCostYuan           decimal.Decimal    `json:"upstream_cost_yuan"`
	Rules                      []PricingMatrixRow `json:"rules,omitempty"`
	InputPricePerMYuan         decimal.Decimal    `json:"input_price_per_m_yuan"`
	OutputPricePerMYuan        decimal.Decimal    `json:"output_price_per_m_yuan"`
	CachedPricePerMYuan        *decimal.Decimal   `json:"cached_price_per_m_yuan,omitempty"`
	UpstreamInputCostPerMYuan  decimal.Decimal    `json:"upstream_input_cost_per_m_yuan"`
	UpstreamOutputCostPerMYuan decimal.Decimal    `json:"upstream_output_cost_per_m_yuan"`
	UpstreamCachedCostPerMYuan *decimal.Decimal   `json:"upstream_cached_cost_per_m_yuan,omitempty"`
	FallbackPriceYuan          decimal.Decimal    `json:"fallback_price_yuan"`
	PricePerKCharsYuan         decimal.Decimal    `json:"price_per_k_chars_yuan"`
	UpstreamCostPerKCharsYuan  decimal.Decimal    `json:"upstream_cost_per_k_chars_yuan"`
	MinChargeYuan              decimal.Decimal    `json:"min_charge_yuan"`
	ContextWindowTokens        int                `json:"context_window_tokens,omitempty"`
	MaxOutputCap               int                `json:"max_output_cap,omitempty"`
}

type ModelSummary struct {
	ID                  string      `json:"id"`
	ModelKey            string      `json:"model_key"`
	DisplayName         string      `json:"display_name"`
	MediaType           string      `json:"media_type"`
	ProviderCode        string      `json:"provider_code"`
	Protocol            string      `json:"protocol"`
	ScriptID            string      `json:"script_id"`
	ContextWindow       string      `json:"context_window,omitempty"`
	ContextWindowTokens int         `json:"context_window_tokens,omitempty"`
	MaxOutputTokensCap  int         `json:"max_output_tokens_cap,omitempty"`
	MinTierLevel        int         `json:"min_tier_level"`
	LockedByTier        bool        `json:"locked_by_tier"`
	HasLiveChannel      bool        `json:"has_live_channel"`
	IndependentPricing  bool        `json:"independent_pricing"`
	PricingRule         PricingRule `json:"pricing_rule"`
}

type ProviderHealth struct {
	ProviderCode string `json:"provider_code"`
	AvgLatencyMs int    `json:"avg_latency_ms"`
	ErrorRatePct string `json:"error_rate_pct"`
	Status       string `json:"status"`
}

type DailyCallStat struct {
	Calls    int             `json:"calls"`
	SaleYuan decimal.Decimal `json:"sale_yuan"`
	CostYuan decimal.Decimal `json:"cost_yuan"`
}

type ModalityStat struct {
	MediaType string          `json:"media_type"`
	Calls     int             `json:"calls"`
	SaleYuan  decimal.Decimal `json:"sale_yuan"`
	CostYuan  decimal.Decimal `json:"cost_yuan"`
}

type GatewayStats struct {
	CallsTotal     int                      `json:"calls_total"`
	CallsToday     int                      `json:"calls_today"`
	SucceededTotal int                      `json:"succeeded_total"`
	TotalSaleYuan  decimal.Decimal          `json:"total_sale_yuan"`
	TotalCostYuan  decimal.Decimal          `json:"total_cost_yuan"`
	DailyCalls     map[string]DailyCallStat `json:"daily_calls"`
	ByModality     []ModalityStat           `json:"by_modality"`
	ProviderHealth []ProviderHealth         `json:"provider_health"`
}

type Service interface {
	ListModelsForUser(ctx context.Context, locale string, userTier int, userPlanCode string) ([]ModelSummary, error)
	DashboardStats(ctx context.Context, days int) (*GatewayStats, error)
}
