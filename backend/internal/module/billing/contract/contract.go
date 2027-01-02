package contract

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/shared/crypto"
)

// PriceSnapshot 在冻结时锁定模型成本、销售单价、缓存单价与会员折扣，迟到结算与重试始终使用原快照。
type PriceSnapshot struct {
	ModelKey       string          `json:"model_key"`
	MediaType      string          `json:"media_type"`
	Unit           string          `json:"unit"` // per_1m_tokens | per_call | per_image | per_second | per_1k_chars
	CostInputPerM  decimal.Decimal `json:"cost_input_per_m"`
	CostOutputPerM decimal.Decimal `json:"cost_output_per_m"`
	CostCachedPerM decimal.Decimal `json:"cost_cached_per_m"`
	SaleInputPerM  decimal.Decimal `json:"sale_input_per_m"`
	SaleOutputPerM decimal.Decimal `json:"sale_output_per_m"`
	SaleCachedPerM decimal.Decimal `json:"sale_cached_per_m"`
	CostUnit       decimal.Decimal `json:"cost_unit"`
	SaleUnit       decimal.Decimal `json:"sale_unit"`
	MinChargeYuan  decimal.Decimal `json:"min_charge_yuan"`
	DiscountRate   decimal.Decimal `json:"discount_rate"`
	MaxOutputCap   int             `json:"max_output_cap"`
	IsFree         bool            `json:"is_free"`
}

type PreChargeInput struct {
	UserID          string
	RequestID       string
	ModelKey        string
	MediaType       string
	EstimatedPrompt int
	MaxTokens       int
	Units           decimal.Decimal
	Snapshot        PriceSnapshot
}

type HoldReceipt struct {
	HoldID            string          `json:"hold_id"`
	UserID            string          `json:"user_id"`
	ReservedYuan      decimal.Decimal `json:"reserved_yuan"`
	ClampedMaxTokens  int             `json:"clamped_max_tokens"`
	IsFree            bool            `json:"is_free"`
	State             string          `json:"state,omitempty"`
	AlreadyDispatched bool            `json:"already_dispatched,omitempty"`
}

// Dispatch 标识一次实际模型上游请求，同一预冻结单仅允许原用户与模型领取一次发送权。
type Dispatch struct {
	HoldID     string
	UserID     string
	ModelKey   string
	ClientKind string
}

type SettleInput struct {
	HoldID           string          `json:"hold_id"`
	UpstreamID       string          `json:"upstream_id"`
	LatencyMs        int             `json:"latency_ms"`
	PromptTokens     int             `json:"prompt_tokens"`
	CompletionTokens int             `json:"completion_tokens"`
	CachedTokens     int             `json:"cached_tokens"`
	UsageUnits       decimal.Decimal `json:"usage_units"`
	UsageMissing     bool            `json:"usage_missing"`
	Failed           bool            `json:"failed"`
	NotStarted       bool            `json:"not_started"`
}

type SettleReceipt struct {
	HoldID       string          `json:"hold_id"`
	SettledYuan  decimal.Decimal `json:"settled_yuan"`
	CostYuan     decimal.Decimal `json:"cost_yuan"`
	BillingState string          `json:"billing_state"`
}

type WalletSummary struct {
	WalletID  string          `json:"wallet_id"`
	UserID    string          `json:"user_id"`
	Currency  string          `json:"currency"`
	Balance   decimal.Decimal `json:"balance_yuan"`
	Frozen    decimal.Decimal `json:"frozen_yuan"`
	Available decimal.Decimal `json:"available_yuan"`
	LedgerSeq int64           `json:"ledger_seq"`
	HoldSeq   int64           `json:"hold_seq"`
	Status    string          `json:"status"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type ActiveEntitlement struct {
	UserID                string                `json:"user_id"`
	PlanCode              string                `json:"plan_code"`
	TierLevel             int                   `json:"tier_level"`
	SubscriptionExpiresAt *time.Time            `json:"subscription_expires_at,omitempty"`
	Entitlements          crypto.EntitlementSet `json:"entitlements"`
}

type BillingStats struct {
	ActivePaidSubscribers int                        `json:"active_paid_subscribers"`
	PaidOrdersCount       int                        `json:"paid_orders_count"`
	GrossRevenueYuan      decimal.Decimal            `json:"gross_revenue_yuan"`
	TotalBalanceYuan      decimal.Decimal            `json:"total_balance_yuan"`
	TotalFrozenYuan       decimal.Decimal            `json:"total_frozen_yuan"`
	DailyRevenue          map[string]decimal.Decimal `json:"daily_revenue"`
}

type Meter interface {
	PreCharge(ctx context.Context, input PreChargeInput) (*HoldReceipt, error)
	BeginDispatch(ctx context.Context, dispatch Dispatch) error
	Settle(ctx context.Context, input SettleInput) (*SettleReceipt, error)
	CancelHold(ctx context.Context, holdID string) error
	RefundHold(ctx context.Context, operatorID, holdID, reason string) error
}

type Service interface {
	Meter
	EnsureWallet(ctx context.Context, userID string) (*WalletSummary, error)
	GrantWelcomeOnce(ctx context.Context, userID string, amountYuan decimal.Decimal) (bool, error)
	GetWallet(ctx context.Context, userID string) (*WalletSummary, error)
	GetActiveEntitlement(ctx context.Context, userID string) (*ActiveEntitlement, error)
	AdjustWalletAdmin(ctx context.Context, operatorID, targetUserID string, deltaYuan decimal.Decimal, remark string) (*WalletSummary, error)
	HasPaidHistory(ctx context.Context, userID string) (bool, error)
	ConfirmOrderPaid(ctx context.Context, orderNo, payChannel, channelTxID string) error
	DashboardStats(ctx context.Context, days int) (*BillingStats, error)
}
