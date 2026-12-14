package generation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/module/billing"
	"github.com/halocanvas/halo-canvas/backend/internal/module/content"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/async"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// AIGCTraceMetadata implements GB 45438-2025 mandatory implicit synthetic content provenance tagging.
type AIGCTraceMetadata struct {
	Standard      string `json:"standard"`
	ServiceVendor string `json:"service_vendor"`
	TaskID        string `json:"task_id"`
	AccountSHA256 string `json:"account_sha256"`
	IssuedAt      string `json:"issued_at"`
}

type Task struct {
	ID               string                    `json:"id"`
	IdempotencyKey   string                    `json:"idempotency_key"`
	CallMode         string                    `json:"call_mode"` // "async" | "sync"
	UserID           string                    `json:"user_id"`
	MediaType        string                    `json:"media_type"`
	ModelKey         string                    `json:"model_key"`
	ChannelID        string                    `json:"channel_id,omitempty"`
	ChannelName      string                    `json:"channel_name,omitempty"`
	Protocol         string                    `json:"protocol,omitempty"`
	UpstreamModelID  string                    `json:"upstream_model_id,omitempty"`
	Status           string                    `json:"status"`
	RequestPayload   modelgw.UnifiedGenRequest `json:"request_payload"`
	ResultPayload    *modelgw.ProviderResult   `json:"result_payload,omitempty"`
	AIGCTraceMeta    AIGCTraceMetadata         `json:"aigc_trace_meta"`
	UpstreamTaskID   string                    `json:"upstream_task_id,omitempty"`
	ErrorCode        string                    `json:"error_code,omitempty"`
	ErrorMessage     string                    `json:"error_message,omitempty"`
	LatencyMs        int                       `json:"latency_ms"`
	PromptTokens     int                       `json:"prompt_tokens,omitempty"`
	CompletionTokens int                       `json:"completion_tokens,omitempty"`
	CharCount        int                       `json:"char_count,omitempty"`
	EstimatedYuan    decimal.Decimal           `json:"estimated_yuan"`
	ChargedYuan      decimal.Decimal           `json:"charged_yuan"`
	UpstreamCostYuan decimal.Decimal           `json:"upstream_cost_yuan"`
	GrossProfitYuan  decimal.Decimal           `json:"gross_profit_yuan"`
	DiscountRate     string                    `json:"discount_rate,omitempty"`
	PricingMode      string                    `json:"pricing_mode,omitempty"`
	RouteAttempts    []modelgw.RouteAttempt    `json:"route_attempts,omitempty"`
	CreatedAt        time.Time                 `json:"created_at"`
	FinishedAt       *time.Time                `json:"finished_at,omitempty"`
}

type SyncCallRecord struct {
	TaskID           string
	UserID           string
	MediaType        string
	ModelKey         string
	Prompt           string
	OutputText       string
	Status           string
	ErrorCode        string
	ErrorMessage     string
	ChannelID        string
	ChannelName      string
	Protocol         string
	UpstreamModelID  string
	LatencyMs        int
	PromptTokens     int
	CompletionTokens int
	EstimatedYuan    decimal.Decimal
	ChargedYuan      decimal.Decimal
	UpstreamCostYuan decimal.Decimal
	DiscountRate     string
	PricingMode      string
	RouteAttempts    []modelgw.RouteAttempt
}

type Contract interface {
	SubmitTask(ctx context.Context, userID, idempotencyKey string, req modelgw.UnifiedGenRequest) (*Task, error)
	RecordSyncCall(ctx context.Context, rec SyncCallRecord) *Task
	GetTask(ctx context.Context, userID, taskID string) (*Task, error)
	ListUserTasks(ctx context.Context, userID string) ([]Task, error)
	ListAllTasksAdmin(ctx context.Context, statusFilter string) ([]Task, error)
	RetryTaskAdmin(ctx context.Context, taskID string) (*Task, error)
	ForceRefundTaskAdmin(ctx context.Context, taskID string) error
	DeleteTaskAdmin(ctx context.Context, taskID string) error
	MarkTasksTimedOut(ctx context.Context, taskIDs []string)
}

type Service struct {
	mu         sync.RWMutex
	db         *gorm.DB
	billingSvc billing.Contract
	modelSvc   modelgw.Contract
	contentSvc content.Contract
	tasks      map[string]*Task
	byIdem     map[string]string
}

func NewService(billingSvc billing.Contract, modelSvc modelgw.Contract, contentSvc content.Contract) *Service {
	return &Service{
		billingSvc: billingSvc,
		modelSvc:   modelSvc,
		contentSvc: contentSvc,
		tasks:      make(map[string]*Task),
		byIdem:     make(map[string]string),
	}
}

func (s *Service) resolveUserTierAndDiscount(ctx context.Context, userID string) (tier int, planCode string, discount string) {
	sub, _, _, _ := s.billingSvc.GetUserSnapshot(ctx, userID)
	if sub == nil {
		return 0, "free", "1.00"
	}
	plans, _, _ := s.billingSvc.ListCatalog(ctx, "zh-CN", true)
	for _, p := range plans {
		if p.Code == sub.PlanCode {
			return p.TierLevel, p.Code, p.Entitlements.ModelDiscountRate
		}
	}
	return sub.TierLevel, sub.PlanCode, "1.00"
}

func (s *Service) RecordSyncCall(_ context.Context, rec SyncCallRecord) *Task {
	taskID := strings.TrimSpace(rec.TaskID)
	if taskID == "" {
		taskID = "call_" + uuid.NewString()
	}
	now := time.Now().UTC()
	accHash := sha256.Sum256([]byte(rec.UserID))
	profit := rec.ChargedYuan.Sub(rec.UpstreamCostYuan).Round(6)
	if rec.Status != "succeeded" {
		profit = decimal.Zero
	}
	task := &Task{
		ID:              taskID,
		IdempotencyKey:  taskID,
		CallMode:        "sync",
		UserID:          rec.UserID,
		MediaType:       rec.MediaType,
		ModelKey:        rec.ModelKey,
		ChannelID:       rec.ChannelID,
		ChannelName:     rec.ChannelName,
		Protocol:        rec.Protocol,
		UpstreamModelID: rec.UpstreamModelID,
		Status:          rec.Status,
		RequestPayload: modelgw.UnifiedGenRequest{
			ModelKey:  rec.ModelKey,
			MediaType: rec.MediaType,
			Prompt:    rec.Prompt,
		},
		ResultPayload: &modelgw.ProviderResult{
			UpstreamTaskID:   taskID,
			TextOutput:       rec.OutputText,
			PromptTokens:     rec.PromptTokens,
			CompletionTokens: rec.CompletionTokens,
			LatencyMs:        rec.LatencyMs,
			ChannelID:        rec.ChannelID,
			ChannelName:      rec.ChannelName,
			Protocol:         rec.Protocol,
			UpstreamModelID:  rec.UpstreamModelID,
			RouteAttempts:    rec.RouteAttempts,
		},
		AIGCTraceMeta: AIGCTraceMetadata{
			Standard:      "GB-45438-2025",
			ServiceVendor: "HaloCanvas-Cloud",
			TaskID:        taskID,
			AccountSHA256: hex.EncodeToString(accHash[:16]),
			IssuedAt:      now.Format(time.RFC3339),
		},
		UpstreamTaskID:   taskID,
		ErrorCode:        rec.ErrorCode,
		ErrorMessage:     rec.ErrorMessage,
		LatencyMs:        rec.LatencyMs,
		PromptTokens:     rec.PromptTokens,
		CompletionTokens: rec.CompletionTokens,
		CharCount:        utf8.RuneCountInString(strings.TrimSpace(rec.Prompt)),
		EstimatedYuan:    rec.EstimatedYuan,
		ChargedYuan:      rec.ChargedYuan,
		UpstreamCostYuan: rec.UpstreamCostYuan,
		GrossProfitYuan:  profit,
		DiscountRate:     rec.DiscountRate,
		PricingMode:      rec.PricingMode,
		RouteAttempts:    rec.RouteAttempts,
		CreatedAt:        now,
		FinishedAt:       &now,
	}

	s.mu.Lock()
	s.tasks[taskID] = task
	s.persistTaskLocked(task)
	cp := *task
	s.mu.Unlock()
	return &cp
}

func (s *Service) SubmitTask(ctx context.Context, userID, idempotencyKey string, req modelgw.UnifiedGenRequest) (*Task, error) {
	if idempotencyKey == "" {
		idempotencyKey = uuid.NewString()
	}
	idemComposite := userID + ":" + idempotencyKey
	s.mu.RLock()
	if existingID, ok := s.byIdem[idemComposite]; ok {
		cp := *s.tasks[existingID]
		s.mu.RUnlock()
		return &cp, nil
	}
	s.mu.RUnlock()

	if err := s.contentSvc.CheckModeration(ctx, userID, req.Prompt); err != nil {
		return nil, err
	}

	tier, planCode, discount := s.resolveUserTierAndDiscount(ctx, userID)
	est, err := s.modelSvc.EstimateAndAuthorize(ctx, req, tier, planCode, discount)
	if err != nil {
		return nil, err
	}

	taskID := uuid.NewString()
	if _, err := s.billingSvc.HoldBalanceForTask(ctx, userID, taskID, est.FinalYuan); err != nil {
		return nil, err
	}

	accHash := sha256.Sum256([]byte(userID))
	now := time.Now().UTC()
	charCnt := 0
	normMod := modelgw.NormalizeModality(req.MediaType)
	if normMod == "tts" || normMod == "audio" {
		charCnt = utf8.RuneCountInString(strings.TrimSpace(req.Prompt))
	}
	task := &Task{
		ID:             taskID,
		IdempotencyKey: idempotencyKey,
		CallMode:       "async",
		UserID:         userID,
		MediaType:      req.MediaType,
		ModelKey:       req.ModelKey,
		Status:         "queued",
		RequestPayload: req,
		AIGCTraceMeta: AIGCTraceMetadata{
			Standard:      "GB-45438-2025",
			ServiceVendor: "HaloCanvas-Cloud",
			TaskID:        taskID,
			AccountSHA256: hex.EncodeToString(accHash[:16]),
			IssuedAt:      now.Format(time.RFC3339),
		},
		CharCount:        charCnt,
		EstimatedYuan:    est.FinalYuan,
		ChargedYuan:      decimal.Zero,
		UpstreamCostYuan: est.UpstreamCostYuan,
		GrossProfitYuan:  decimal.Zero,
		DiscountRate:     est.DiscountRate,
		PricingMode:      est.PricingMode,
		CreatedAt:        now,
	}

	s.mu.Lock()
	s.tasks[taskID] = task
	s.byIdem[idemComposite] = taskID
	s.persistTaskLocked(task)
	cp := *task
	s.mu.Unlock()

	async.Go("generation.execute."+taskID, func() {
		s.runWorker(taskID)
	})

	return &cp, nil
}

func (s *Service) runWorker(taskID string) {
	ctx := context.Background()
	s.mu.Lock()
	task, ok := s.tasks[taskID]
	if !ok {
		s.mu.Unlock()
		return
	}
	task.Status = "running"
	s.persistTaskLocked(task)
	req := task.RequestPayload
	pricingMode := task.PricingMode
	discountRate := task.DiscountRate
	modelKey := task.ModelKey
	started := time.Now()
	s.mu.Unlock()

	res, err := s.modelSvc.InvokeProvider(ctx, req)
	elapsedMs := max(1, int(time.Since(started).Milliseconds()))
	fin := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		task.Status = "failed"
		task.ErrorCode = "UPSTREAM_FAILED"
		task.ErrorMessage = err.Error()
		task.LatencyMs = elapsedMs
		task.UpstreamCostYuan = decimal.Zero
		task.GrossProfitYuan = decimal.Zero
		task.FinishedAt = &fin
		s.persistTaskLocked(task)
		_ = s.billingSvc.ReleaseTaskHold(ctx, taskID, "upstream failure")
		return
	}

	actualCharged := task.EstimatedYuan
	actualUpstreamCost := task.UpstreamCostYuan
	if pricingMode == "token" {
		if settled, sErr := s.modelSvc.SettleTokenCharge(ctx, modelKey, discountRate, res.PromptTokens, res.CompletionTokens); sErr == nil && settled != nil {
			actualCharged = settled.FinalYuan
			actualUpstreamCost = settled.UpstreamCostYuan
		}
	}
	if res.CostFactor.IsPositive() {
		actualUpstreamCost = actualUpstreamCost.Mul(res.CostFactor).Round(6)
	}

	task.Status = "succeeded"
	task.ResultPayload = res
	task.UpstreamTaskID = res.UpstreamTaskID
	task.ChannelID = res.ChannelID
	task.ChannelName = res.ChannelName
	task.Protocol = res.Protocol
	task.UpstreamModelID = res.UpstreamModelID
	if res.LatencyMs > 0 {
		task.LatencyMs = res.LatencyMs
	} else {
		task.LatencyMs = elapsedMs
	}
	task.PromptTokens = res.PromptTokens
	task.CompletionTokens = res.CompletionTokens
	task.RouteAttempts = res.RouteAttempts
	task.ChargedYuan = actualCharged
	task.UpstreamCostYuan = actualUpstreamCost
	task.GrossProfitYuan = actualCharged.Sub(actualUpstreamCost).Round(6)
	task.FinishedAt = &fin
	s.persistTaskLocked(task)
	_ = s.billingSvc.CaptureTaskHold(ctx, taskID, actualCharged)
}

func (s *Service) GetTask(_ context.Context, userID, taskID string) (*Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tasks[taskID]
	if !ok || t.UserID != userID {
		return nil, errs.NotFound()
	}
	cp := *t
	return &cp, nil
}

func (s *Service) ListUserTasks(_ context.Context, userID string) ([]Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Task, 0)
	for _, t := range s.tasks {
		if t.UserID == userID {
			out = append(out, *t)
		}
	}
	slices.SortFunc(out, func(a, b Task) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (s *Service) ListAllTasksAdmin(_ context.Context, statusFilter string) ([]Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		if statusFilter != "" && t.Status != statusFilter {
			continue
		}
		out = append(out, *t)
	}
	slices.SortFunc(out, func(a, b Task) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (s *Service) RetryTaskAdmin(_ context.Context, taskID string) (*Task, error) {
	s.mu.RLock()
	t, ok := s.tasks[taskID]
	s.mu.RUnlock()
	if !ok {
		return nil, errs.NotFound()
	}
	async.Go("generation.retry."+taskID, func() {
		s.runWorker(taskID)
	})
	cp := *t
	return &cp, nil
}

func (s *Service) ForceRefundTaskAdmin(ctx context.Context, taskID string) error {
	s.mu.Lock()
	t, ok := s.tasks[taskID]
	if !ok {
		s.mu.Unlock()
		return errs.NotFound()
	}
	t.Status = "failed"
	t.ErrorCode = "ADMIN_FORCE_REFUND"
	t.ChargedYuan = decimal.Zero
	t.GrossProfitYuan = decimal.Zero
	s.persistTaskLocked(t)
	s.mu.Unlock()
	return s.billingSvc.ReleaseTaskHold(ctx, taskID, "admin forced refund")
}

func (s *Service) DeleteTaskAdmin(_ context.Context, taskID string) error {
	taskID = strings.TrimSpace(taskID)
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[taskID]
	if !ok {
		return errs.NotFound()
	}
	if t.Status == "running" || t.Status == "queued" {
		return errs.Conflict(errs.CodeTaskStillRunning)
	}
	if t.IdempotencyKey != "" {
		delete(s.byIdem, t.UserID+":"+t.IdempotencyKey)
	}
	delete(s.tasks, taskID)
	s.deletePersistedTaskLocked(taskID)
	return nil
}

func (s *Service) MarkTasksTimedOut(_ context.Context, taskIDs []string) {
	if len(taskIDs) == 0 {
		return
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range taskIDs {
		t, ok := s.tasks[strings.TrimSpace(id)]
		if !ok || t.Status == "succeeded" || t.Status == "failed" {
			continue
		}
		t.Status = "failed"
		t.ErrorCode = "TASK_TIMEOUT"
		t.ErrorMessage = "generation task exceeded timeout window; frozen balance automatically released"
		t.ChargedYuan = decimal.Zero
		t.UpstreamCostYuan = decimal.Zero
		t.GrossProfitYuan = decimal.Zero
		t.FinishedAt = &now
		s.persistTaskLocked(t)
	}
}
