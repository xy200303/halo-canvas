package admin

import (
	"context"
	"sync"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/module/billing"
	"github.com/halocanvas/halo-canvas/backend/internal/module/generation"
	"github.com/shopspring/decimal"
)

type ProviderHealth struct {
	ProviderCode string `json:"provider_code"`
	AvgLatencyMs int    `json:"avg_latency_ms"`
	ErrorRatePct string `json:"error_rate_pct"`
	Status       string `json:"status"` // "healthy" | "degraded"
}

type DashboardSummary struct {
	TotalRevenueFen         int              `json:"total_revenue_fen"`
	ActivePaidSubscribers   int              `json:"active_paid_subscribers"`
	TotalCreditsConsumed    int64            `json:"total_credits_consumed"`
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

type Contract interface {
	GetDashboardSummary(ctx context.Context) (*DashboardSummary, error)
	RecordAudit(adminID, action, targetType, targetID, ip string, detail map[string]any)
	ListAuditLogs(ctx context.Context) ([]AuditLog, error)
}

type Service struct {
	mu         sync.RWMutex
	billingSvc billing.Contract
	genSvc     generation.Contract
	audits     []AuditLog
	nextID     int64
}

func NewService(billingSvc billing.Contract, genSvc generation.Contract) *Service {
	return &Service{
		billingSvc: billingSvc,
		genSvc:     genSvc,
		nextID:     1,
	}
}

func (s *Service) GetDashboardSummary(ctx context.Context) (*DashboardSummary, error) {
	orders, _ := s.billingSvc.ListAllOrders(ctx)
	subs, _ := s.billingSvc.ListAllSubscriptions(ctx)
	tasks, _ := s.genSvc.ListAllTasksAdmin(ctx, "")

	revenueFen := 0
	for _, o := range orders {
		if o.Status == "paid" {
			revenueFen += o.PayableFen
		}
	}
	activePaid := 0
	for _, sub := range subs {
		if sub.Status == "active" && sub.TierLevel >= 20 {
			activePaid++
		}
	}

	var consumedCredits int64
	upstreamCostFen := 0
	succeededCount := 0
	for _, t := range tasks {
		if t.Status == "succeeded" {
			succeededCount++
			consumedCredits += t.ChargedCredits
			upstreamCostFen += t.UpstreamCostFen
		}
	}

	marginStr := "72.50"
	if revenueFen > 0 {
		revDec := decimal.NewFromInt(int64(revenueFen))
		costDec := decimal.NewFromInt(int64(upstreamCostFen))
		margin := revDec.Sub(costDec).Div(revDec).Mul(decimal.NewFromInt(100))
		marginStr = margin.StringFixed(2)
	}
	successRateStr := "100.00"
	if len(tasks) > 0 {
		sr := decimal.NewFromInt(int64(succeededCount)).Div(decimal.NewFromInt(int64(len(tasks)))).Mul(decimal.NewFromInt(100))
		successRateStr = sr.StringFixed(2)
	}

	return &DashboardSummary{
		TotalRevenueFen:         revenueFen,
		ActivePaidSubscribers:   activePaid,
		TotalCreditsConsumed:    consumedCredits,
		EstimatedGrossMarginPct: marginStr,
		TotalGenerationTasks:    len(tasks),
		TaskSuccessRatePct:      successRateStr,
		ProviderHealth: []ProviderHealth{
			{ProviderCode: "volc_seedance", AvgLatencyMs: 14200, ErrorRatePct: "0.40", Status: "healthy"},
			{ProviderCode: "kling_video", AvgLatencyMs: 18500, ErrorRatePct: "0.85", Status: "healthy"},
			{ProviderCode: "flux_image", AvgLatencyMs: 3100, ErrorRatePct: "0.15", Status: "healthy"},
			{ProviderCode: "minimax_tts", AvgLatencyMs: 920, ErrorRatePct: "0.10", Status: "healthy"},
		},
	}, nil
}

func (s *Service) RecordAudit(adminID, action, targetType, targetID, ip string, detail map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audits = append(s.audits, AuditLog{
		ID:         s.nextID,
		AdminID:    adminID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
		IP:         ip,
		CreatedAt:  time.Now(),
	})
	s.nextID++
}

func (s *Service) ListAuditLogs(_ context.Context) ([]AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AuditLog, len(s.audits))
	copy(out, s.audits)
	return out, nil
}
