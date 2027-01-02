package service

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
	systemcontract "halo-canvas/internal/module/system/contract"
)

type DictType struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsBuiltin   bool      `json:"is_builtin"`
	IsActive    bool      `json:"is_active"`
	SortOrder   int       `json:"sort_order"`
	ItemCount   int       `json:"item_count"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type DictItem struct {
	ID        string    `json:"id"`
	DictCode  string    `json:"dict_code"`
	ItemValue string    `json:"item_value"`
	ItemLabel string    `json:"item_label"`
	TagColor  string    `json:"tag_color"`
	SortOrder int       `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
	Remark    string    `json:"remark"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AppRelease struct {
	ID           string    `json:"id"`
	Platform     string    `json:"platform"`
	Channel      string    `json:"channel"`
	Version      string    `json:"version"`
	MinVersion   string    `json:"min_version"`
	DownloadURL  string    `json:"download_url"`
	SHA256       string    `json:"sha256"`
	ReleaseNotes string    `json:"release_notes"`
	IsMandatory  bool      `json:"is_mandatory"`
	IsActive     bool      `json:"is_active"`
	PublishedAt  time.Time `json:"published_at"`
}

type AuditLog struct {
	ID            string         `json:"id"`
	OperatorID    string         `json:"operator_id,omitempty"`
	OperatorPhone string         `json:"operator_phone"`
	AdminID       string         `json:"admin_id"`
	Action        string         `json:"action"`
	TargetType    string         `json:"target_type"`
	TargetID      string         `json:"target_id"`
	Detail        map[string]any `json:"detail"`
	IP            string         `json:"ip"`
	CreatedAt     time.Time      `json:"created_at"`
}

type DailyTrendPoint struct {
	Date         string          `json:"date"`
	RevenueYuan  decimal.Decimal `json:"revenue_yuan"`
	ConsumedYuan decimal.Decimal `json:"consumed_yuan"`
	CostYuan     decimal.Decimal `json:"cost_yuan"`
	Calls        int             `json:"calls"`
}

type DashboardSummary struct {
	TotalRevenueYuan        decimal.Decimal                  `json:"total_revenue_yuan"`
	ActivePaidSubscribers   int                              `json:"active_paid_subscribers"`
	PaidOrdersCount         int                              `json:"paid_orders_count"`
	TotalUsers              int64                            `json:"total_users"`
	WalletBalanceTotalYuan  decimal.Decimal                  `json:"wallet_balance_total_yuan"`
	WalletFrozenTotalYuan   decimal.Decimal                  `json:"wallet_frozen_total_yuan"`
	CommunityCanvasesCount  int64                            `json:"community_canvases_count"`
	TotalConsumedYuan       decimal.Decimal                  `json:"total_consumed_yuan"`
	TotalUpstreamCostYuan   decimal.Decimal                  `json:"total_upstream_cost_yuan"`
	EstimatedGrossMarginPct string                           `json:"estimated_gross_margin_pct"`
	TotalGenerationTasks    int                              `json:"total_generation_tasks"`
	CallsToday              int                              `json:"calls_today"`
	TaskSuccessRatePct      string                           `json:"task_success_rate_pct"`
	DailyTrends             []DailyTrendPoint                `json:"daily_trends"`
	ModalityBreakdown       []gatewaycontract.ModalityStat   `json:"modality_breakdown"`
	ProviderHealth          []gatewaycontract.ProviderHealth `json:"provider_health"`
}

// Store 抽象系统域配置、数据字典、版本发布与审计日志存储，由 system/model 实现注入。
type Store interface {
	ClaimSeedOnce(ctx context.Context, seedKey string) bool
	LoadSettings(ctx context.Context) (*systemcontract.SystemSettings, bool, error)
	SaveSettings(ctx context.Context, settings systemcontract.SystemSettings) error

	ListDictTypes(ctx context.Context) ([]DictType, error)
	GetDictType(ctx context.Context, code string) (*DictType, error)
	SaveDictType(ctx context.Context, dt DictType) error
	DeleteDictType(ctx context.Context, code string) error

	ListDictItems(ctx context.Context, dictCode string, activeOnly bool) ([]DictItem, error)
	SaveDictItem(ctx context.Context, item DictItem) error
	DeleteDictItem(ctx context.Context, dictCode, itemID string) error

	ListReleases(ctx context.Context) ([]AppRelease, error)
	SaveRelease(ctx context.Context, rel AppRelease) error
	DeleteRelease(ctx context.Context, id string) error

	InsertAuditLog(ctx context.Context, entry AuditLog) error
	ListAuditLogs(ctx context.Context, action, targetType, keyword string, limit int) ([]AuditLog, error)
	ListAuditLogsPage(ctx context.Context, action, targetType, keyword string, page, pageSize int) ([]AuditLog, int64, error)
}

// PluginFetcher 抽象远程插件市场索引拉取与规范化，由 system/client 实现注入。
type PluginFetcher interface {
	FetchNormalizedIndex(ctx context.Context, registryURL string) ([]byte, error)
}
