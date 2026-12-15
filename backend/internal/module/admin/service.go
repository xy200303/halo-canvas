package admin

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/module/billing"
	"github.com/halocanvas/halo-canvas/backend/internal/module/generation"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type ProviderHealth struct {
	ProviderCode string `json:"provider_code"`
	AvgLatencyMs int    `json:"avg_latency_ms"`
	ErrorRatePct string `json:"error_rate_pct"`
	Status       string `json:"status"` // "healthy" | "degraded"
}

type DashboardSummary struct {
	TotalRevenueYuan        decimal.Decimal  `json:"total_revenue_yuan"`
	ActivePaidSubscribers   int              `json:"active_paid_subscribers"`
	TotalConsumedYuan       decimal.Decimal  `json:"total_consumed_yuan"`
	TotalUpstreamCostYuan   decimal.Decimal  `json:"total_upstream_cost_yuan"`
	EstimatedGrossMarginPct string           `json:"estimated_gross_margin_pct"`
	TotalGenerationTasks    int              `json:"total_generation_tasks"`
	TaskSuccessRatePct      string           `json:"task_success_rate_pct"`
	ProviderHealth          []ProviderHealth `json:"provider_health"`
}

type AuditLog struct {
	ID         int64          `json:"id"`
	AdminID    string         `json:"admin_id"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type"`
	TargetID   string         `json:"target_id"`
	Detail     map[string]any `json:"detail"`
	IP         string         `json:"ip"`
	CreatedAt  time.Time      `json:"created_at"`
}

type SystemSettings struct {
	UploadMode                string          `json:"upload_mode"`
	OfficialChannelEnabled    bool            `json:"official_channel_enabled"`
	TopologyBackupDays        int             `json:"topology_backup_days"`
	MediaCacheTTLDays         int             `json:"media_cache_ttl_days"`
	MaxCanvasSnapshotMB       int             `json:"max_canvas_snapshot_mb"`
	OfflineLicenseTTLHours    int             `json:"offline_license_ttl_hours"`
	NewUserWelcomeYuan        decimal.Decimal `json:"new_user_welcome_yuan"`
	DefaultTrialYuan          decimal.Decimal `json:"default_trial_yuan"`
	BillingDisplayMode        string          `json:"billing_display_mode"` // "credits" | "cny"
	CreditsPerYuan            decimal.Decimal `json:"credits_per_yuan"`
	ModerationZeroCharge      bool            `json:"moderation_zero_charge"`
	AIGCWatermarkTraceEnabled bool            `json:"aigc_watermark_trace_enabled"`
	FreeTierBrandWatermark    bool            `json:"free_tier_brand_watermark"`
	LocalGatewayDefaultPort   int             `json:"local_gateway_default_port"`
	SupportContact            string          `json:"support_contact"`
	PluginRegistryURL         string          `json:"plugin_registry_url"`
	DocsURL                   string          `json:"docs_url"`
}

type Contract interface {
	GetDashboardSummary(ctx context.Context) (*DashboardSummary, error)
	RecordAudit(adminID, action, targetType, targetID, ip string, detail map[string]any)
	ListAuditLogs(ctx context.Context) ([]AuditLog, error)
	GetSystemSettings(ctx context.Context) SystemSettings
	UpdateSystemSettings(ctx context.Context, in SystemSettings) SystemSettings
	ListDictTypes(ctx context.Context) ([]DictType, error)
	UpsertDictType(ctx context.Context, in DictType) (DictType, error)
	DeleteDictType(ctx context.Context, code string) error
	ListDictItems(ctx context.Context, dictCode string, activeOnly bool) ([]DictItem, error)
	GetActiveDictOptionsMap(ctx context.Context) map[string][]DictItem
	UpsertDictItem(ctx context.Context, in DictItem) (DictItem, error)
	DeleteDictItem(ctx context.Context, dictCode, itemID string) error
}

type Service struct {
	mu         sync.RWMutex
	db         *gorm.DB
	billingSvc billing.Contract
	genSvc     generation.Contract
	audits     []AuditLog
	nextID     int64
	settings   SystemSettings
	dictTypes  map[string]*DictType
	dictItems  map[string][]*DictItem
}

func NewService(billingSvc billing.Contract, genSvc generation.Contract) *Service {
	svc := &Service{
		billingSvc: billingSvc,
		genSvc:     genSvc,
		nextID:     1,
		dictTypes:  make(map[string]*DictType),
		dictItems:  make(map[string][]*DictItem),
		settings: SystemSettings{
			UploadMode:                "local",
			OfficialChannelEnabled:    true,
			TopologyBackupDays:        14,
			MediaCacheTTLDays:         30,
			MaxCanvasSnapshotMB:       25,
			OfflineLicenseTTLHours:    72,
			NewUserWelcomeYuan:        decimal.RequireFromString("1.00"),
			DefaultTrialYuan:          decimal.RequireFromString("2.00"),
			BillingDisplayMode:        "credits",
			CreditsPerYuan:            decimal.RequireFromString("100"),
			ModerationZeroCharge:      true,
			AIGCWatermarkTraceEnabled: true,
			FreeTierBrandWatermark:    true,
			LocalGatewayDefaultPort:   19527,
			SupportContact:            "support@halocanvas.com",
			PluginRegistryURL:         "https://raw.githubusercontent.com/basketikun/infinite-canvas/plugins-dist-v1/index.json",
			DocsURL:                   "",
		},
	}
	svc.seedDefaultDictionaries()
	return svc
}

func (s *Service) GetDashboardSummary(ctx context.Context) (*DashboardSummary, error) {
	orders, _ := s.billingSvc.ListAllOrders(ctx)
	subs, _ := s.billingSvc.ListAllSubscriptions(ctx)
	tasks, _ := s.genSvc.ListAllTasksAdmin(ctx, "")

	revenueYuan := decimal.Zero
	for _, o := range orders {
		if o.Status == "paid" {
			revenueYuan = revenueYuan.Add(o.PayableYuan)
		}
	}
	activePaid := 0
	for _, sub := range subs {
		if sub.Status == "active" && sub.TierLevel >= 20 {
			activePaid++
		}
	}

	consumedYuan := decimal.Zero
	upstreamCostYuan := decimal.Zero
	succeededCount := 0
	type provAgg struct {
		total   int
		failed  int
		latSum  int64
	}
	byProv := make(map[string]*provAgg)
	for _, t := range tasks {
		if t.Status == "succeeded" {
			succeededCount++
			consumedYuan = consumedYuan.Add(t.ChargedYuan)
			upstreamCostYuan = upstreamCostYuan.Add(t.UpstreamCostYuan)
		}
		provKey := strings.TrimSpace(t.Protocol)
		if provKey == "" {
			provKey = strings.TrimSpace(t.ModelKey)
		}
		if provKey != "" {
			ag := byProv[provKey]
			if ag == nil {
				ag = &provAgg{}
				byProv[provKey] = ag
			}
			ag.total++
			if t.Status == "failed" {
				ag.failed++
			}
			ag.latSum += int64(t.LatencyMs)
		}
	}

	marginStr := "0.00"
	if consumedYuan.GreaterThan(decimal.Zero) {
		margin := consumedYuan.Sub(upstreamCostYuan).Div(consumedYuan).Mul(decimal.NewFromInt(100))
		marginStr = margin.StringFixed(2)
	} else if revenueYuan.GreaterThan(decimal.Zero) {
		margin := revenueYuan.Sub(upstreamCostYuan).Div(revenueYuan).Mul(decimal.NewFromInt(100))
		marginStr = margin.StringFixed(2)
	}
	successRateStr := "100.00"
	if len(tasks) > 0 {
		sr := decimal.NewFromInt(int64(succeededCount)).Div(decimal.NewFromInt(int64(len(tasks)))).Mul(decimal.NewFromInt(100))
		successRateStr = sr.StringFixed(2)
	}

	healthList := make([]ProviderHealth, 0, len(byProv))
	for code, ag := range byProv {
		avgLat := 0
		errPct := decimal.Zero
		if ag.total > 0 {
			avgLat = int(ag.latSum / int64(ag.total))
			errPct = decimal.NewFromInt(int64(ag.failed)).Div(decimal.NewFromInt(int64(ag.total))).Mul(decimal.NewFromInt(100))
		}
		st := "healthy"
		if errPct.GreaterThan(decimal.NewFromInt(20)) {
			st = "degraded"
		}
		healthList = append(healthList, ProviderHealth{
			ProviderCode: code,
			AvgLatencyMs: avgLat,
			ErrorRatePct: errPct.StringFixed(2),
			Status:       st,
		})
	}

	return &DashboardSummary{
		TotalRevenueYuan:        revenueYuan.Round(2),
		ActivePaidSubscribers:   activePaid,
		TotalConsumedYuan:       consumedYuan.Round(6),
		TotalUpstreamCostYuan:   upstreamCostYuan.Round(6),
		EstimatedGrossMarginPct: marginStr,
		TotalGenerationTasks:    len(tasks),
		TaskSuccessRatePct:      successRateStr,
		ProviderHealth:          healthList,
	}, nil
}

func (s *Service) RecordAudit(adminID, action, targetType, targetID, ip string, detail map[string]any) {
	entry := AuditLog{
		AdminID:    adminID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
		IP:         ip,
		CreatedAt:  time.Now(),
	}
	if s.insertAuditDB(&entry) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry.ID = s.nextID
	s.nextID++
	s.audits = append(s.audits, entry)
}

func (s *Service) ListAuditLogs(_ context.Context) ([]AuditLog, error) {
	if s.db != nil {
		return s.queryAuditLogsDB(1000)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AuditLog, len(s.audits))
	copy(out, s.audits)
	return out, nil
}

func (s *Service) GetSystemSettings(_ context.Context) SystemSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Service) UpdateSystemSettings(_ context.Context, in SystemSettings) SystemSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.UploadMode == "local" || in.UploadMode == "cos" || in.UploadMode == "oss" {
		s.settings.UploadMode = in.UploadMode
	}
	s.settings.OfficialChannelEnabled = in.OfficialChannelEnabled
	if in.TopologyBackupDays > 0 {
		s.settings.TopologyBackupDays = in.TopologyBackupDays
	}
	if in.MediaCacheTTLDays > 0 {
		s.settings.MediaCacheTTLDays = in.MediaCacheTTLDays
	}
	if in.MaxCanvasSnapshotMB > 0 {
		s.settings.MaxCanvasSnapshotMB = in.MaxCanvasSnapshotMB
	}
	if in.OfflineLicenseTTLHours > 0 {
		s.settings.OfflineLicenseTTLHours = in.OfflineLicenseTTLHours
	}
	if !in.NewUserWelcomeYuan.IsNegative() {
		s.settings.NewUserWelcomeYuan = in.NewUserWelcomeYuan.Round(2)
	}
	if !in.DefaultTrialYuan.IsNegative() {
		s.settings.DefaultTrialYuan = in.DefaultTrialYuan.Round(2)
	}
	if in.BillingDisplayMode == "credits" || in.BillingDisplayMode == "cny" {
		s.settings.BillingDisplayMode = in.BillingDisplayMode
	}
	if in.CreditsPerYuan.GreaterThan(decimal.Zero) {
		s.settings.CreditsPerYuan = in.CreditsPerYuan.Round(4)
	}
	s.settings.ModerationZeroCharge = in.ModerationZeroCharge
	s.settings.AIGCWatermarkTraceEnabled = in.AIGCWatermarkTraceEnabled
	s.settings.FreeTierBrandWatermark = in.FreeTierBrandWatermark
	if in.LocalGatewayDefaultPort >= 1024 && in.LocalGatewayDefaultPort <= 65535 {
		s.settings.LocalGatewayDefaultPort = in.LocalGatewayDefaultPort
	}
	if in.SupportContact != "" {
		s.settings.SupportContact = in.SupportContact
	}
	s.settings.PluginRegistryURL = strings.TrimSpace(in.PluginRegistryURL)
	s.settings.DocsURL = strings.TrimSpace(in.DocsURL)
	s.persistSettingsLocked()
	return s.settings
}
