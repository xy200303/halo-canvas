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
	AuxLookupID      string                    `json:"aux_lookup_id,omitempty"`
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
	MediaURL         string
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
	CharCount        int
	EstimatedYuan    decimal.Decimal
	ChargedYuan      decimal.Decimal
	UpstreamCostYuan decimal.Decimal
	DiscountRate     string
	PricingMode      string
	RouteAttempts    []modelgw.RouteAttempt
}

type AsyncSubmitRecord struct {
	TaskID           string
	UpstreamTaskID   string
	UserID           string
	MediaType        string
	ModelKey         string
	Prompt           string
	Resolution       string
	DurationSec      int
	ChannelID        string
	ChannelName      string
	Protocol         string
	UpstreamModelID  string
	LatencyMs        int
	EstimatedYuan    decimal.Decimal
	UpstreamCostYuan decimal.Decimal
	CostFactor       decimal.Decimal
	DiscountRate     string
	PricingMode      string
	RouteAttempts    []modelgw.RouteAttempt
}

type Contract interface {
	RecordSyncCall(ctx context.Context, rec SyncCallRecord) *Task
	RecordAsyncSubmit(ctx context.Context, rec AsyncSubmitRecord) *Task
	FindTaskByUpstreamID(ctx context.Context, userID, upstreamID string) (*Task, bool)
	BindAuxLookupKey(ctx context.Context, taskID, auxID string)
	CompleteAsyncTask(ctx context.Context, taskID, mediaURL string) (*Task, error)
	FailAsyncTask(ctx context.Context, taskID, errorCode, errorMessage string)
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
	tasks      map[string]*Task  // used only when s.db == nil (in-memory unit tests)
	byIdem     map[string]string // used only when s.db == nil
	byUpstream map[string]string // used only when s.db == nil
}

func NewService(billingSvc billing.Contract, _ modelgw.Contract, _ content.Contract) *Service {
	return &Service{
		billingSvc: billingSvc,
		tasks:      make(map[string]*Task),
		byIdem:     make(map[string]string),
		byUpstream: make(map[string]string),
	}
}

func upstreamLookupKey(userID, upstreamID string) string {
	return strings.TrimSpace(userID) + "|" + strings.TrimSpace(upstreamID)
}

func (s *Service) indexUpstreamLocked(userID, upstreamID, taskID string) {
	u := strings.TrimSpace(upstreamID)
	if u == "" || taskID == "" {
		return
	}
	s.byUpstream[upstreamLookupKey(userID, u)] = taskID
	if idx := strings.LastIndexByte(u, '/'); idx >= 0 && idx+1 < len(u) {
		s.byUpstream[upstreamLookupKey(userID, u[idx+1:])] = taskID
	}
}

func buildTraceMeta(userID, taskID string, now time.Time) AIGCTraceMetadata {
	accHash := sha256.Sum256([]byte(userID))
	return AIGCTraceMetadata{
		Standard:      "GB-45438-2025",
		ServiceVendor: "HaloCanvas-Cloud",
		TaskID:        taskID,
		AccountSHA256: hex.EncodeToString(accHash[:16]),
		IssuedAt:      now.Format(time.RFC3339),
	}
}

func (s *Service) RecordSyncCall(_ context.Context, rec SyncCallRecord) *Task {
	taskID := strings.TrimSpace(rec.TaskID)
	if taskID == "" {
		taskID = "call_" + uuid.NewString()
	}
	now := time.Now().UTC()
	profit := rec.ChargedYuan.Sub(rec.UpstreamCostYuan).Round(6)
	if rec.Status != "succeeded" {
		profit = decimal.Zero
	}
	chars := rec.CharCount
	if chars <= 0 {
		chars = utf8.RuneCountInString(strings.TrimSpace(rec.Prompt))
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
			MediaURL:         rec.MediaURL,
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
		AIGCTraceMeta:    buildTraceMeta(rec.UserID, taskID, now),
		UpstreamTaskID:   taskID,
		ErrorCode:        rec.ErrorCode,
		ErrorMessage:     rec.ErrorMessage,
		LatencyMs:        rec.LatencyMs,
		PromptTokens:     rec.PromptTokens,
		CompletionTokens: rec.CompletionTokens,
		CharCount:        chars,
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

	if s.db != nil {
		s.persistTaskDB(task)
		cp := *task
		return &cp
	}

	s.mu.Lock()
	s.tasks[taskID] = task
	cp := *task
	s.mu.Unlock()
	return &cp
}

func (s *Service) RecordAsyncSubmit(_ context.Context, rec AsyncSubmitRecord) *Task {
	taskID := strings.TrimSpace(rec.TaskID)
	if taskID == "" {
		taskID = "vid_" + uuid.NewString()
	}
	now := time.Now().UTC()
	upCost := rec.UpstreamCostYuan
	if rec.CostFactor.IsPositive() {
		upCost = upCost.Mul(rec.CostFactor).Round(6)
	}
	task := &Task{
		ID:              taskID,
		IdempotencyKey:  taskID,
		CallMode:        "async",
		UserID:          rec.UserID,
		MediaType:       rec.MediaType,
		ModelKey:        rec.ModelKey,
		ChannelID:       rec.ChannelID,
		ChannelName:     rec.ChannelName,
		Protocol:        rec.Protocol,
		UpstreamModelID: rec.UpstreamModelID,
		Status:          "running",
		RequestPayload: modelgw.UnifiedGenRequest{
			ModelKey:    rec.ModelKey,
			MediaType:   rec.MediaType,
			Prompt:      rec.Prompt,
			Resolution:  rec.Resolution,
			DurationSec: rec.DurationSec,
		},
		ResultPayload: &modelgw.ProviderResult{
			UpstreamTaskID:  rec.UpstreamTaskID,
			ChannelID:       rec.ChannelID,
			ChannelName:     rec.ChannelName,
			Protocol:        rec.Protocol,
			UpstreamModelID: rec.UpstreamModelID,
			CostFactor:      rec.CostFactor,
			LatencyMs:       rec.LatencyMs,
			RouteAttempts:   rec.RouteAttempts,
		},
		AIGCTraceMeta:    buildTraceMeta(rec.UserID, taskID, now),
		UpstreamTaskID:   rec.UpstreamTaskID,
		LatencyMs:        rec.LatencyMs,
		EstimatedYuan:    rec.EstimatedYuan,
		ChargedYuan:      decimal.Zero,
		UpstreamCostYuan: upCost,
		GrossProfitYuan:  decimal.Zero,
		DiscountRate:     rec.DiscountRate,
		PricingMode:      rec.PricingMode,
		RouteAttempts:    rec.RouteAttempts,
		CreatedAt:        now,
	}

	if s.db != nil {
		s.persistTaskDB(task)
		cp := *task
		return &cp
	}

	s.mu.Lock()
	s.tasks[taskID] = task
	s.indexUpstreamLocked(rec.UserID, rec.UpstreamTaskID, taskID)
	cp := *task
	s.mu.Unlock()
	return &cp
}

func (s *Service) FindTaskByUpstreamID(_ context.Context, userID, upstreamID string) (*Task, bool) {
	u := strings.TrimSpace(upstreamID)
	if u == "" {
		return nil, false
	}
	if s.db != nil {
		candidates := []string{u}
		if idx := strings.LastIndexByte(u, '/'); idx >= 0 && idx+1 < len(u) {
			candidates = append(candidates, u[idx+1:])
		}
		var row generationTaskRow
		err := s.db.Where(
			"user_phone = ? AND (upstream_task_id IN ? OR aux_lookup_id IN ?)",
			strings.TrimSpace(userID), candidates, candidates,
		).Order("created_at DESC").First(&row).Error
		if err != nil {
			return nil, false
		}
		return fromGenerationTaskRow(row), true
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if taskID, ok := s.byUpstream[upstreamLookupKey(userID, u)]; ok {
		if t, exists := s.tasks[taskID]; exists {
			cp := *t
			return &cp, true
		}
	}
	if idx := strings.LastIndexByte(u, '/'); idx >= 0 && idx+1 < len(u) {
		if taskID, ok := s.byUpstream[upstreamLookupKey(userID, u[idx+1:])]; ok {
			if t, exists := s.tasks[taskID]; exists {
				cp := *t
				return &cp, true
			}
		}
	}
	return nil, false
}

func (s *Service) BindAuxLookupKey(_ context.Context, taskID, auxID string) {
	aux := strings.TrimSpace(auxID)
	tid := strings.TrimSpace(taskID)
	if aux == "" || tid == "" {
		return
	}
	if s.db != nil {
		_ = s.db.Model(&generationTaskRow{}).Where("id = ?", tid).Update("aux_lookup_id", aux).Error
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[tid]
	if !ok {
		return
	}
	t.AuxLookupID = aux
	s.indexUpstreamLocked(t.UserID, aux, t.ID)
}

func (s *Service) CompleteAsyncTask(ctx context.Context, taskID, mediaURL string) (*Task, error) {
	tid := strings.TrimSpace(taskID)
	if s.db != nil {
		var row generationTaskRow
		if err := s.db.Where("id = ?", tid).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		if row.Status == "succeeded" {
			if mediaURL != "" && row.MediaURL == "" {
				row.MediaURL = mediaURL
				_ = s.db.Model(&generationTaskRow{}).Where("id = ?", tid).Update("media_url", mediaURL).Error
			}
			return fromGenerationTaskRow(row), nil
		}
		if row.Status == "failed" {
			return fromGenerationTaskRow(row), nil
		}
		now := time.Now().UTC()
		row.Status = "succeeded"
		row.ChargedYuan = row.EstimatedYuan
		row.LatencyMs = max(1, int(now.Sub(row.CreatedAt).Milliseconds()))
		row.FinishedAt = &now
		if mediaURL != "" {
			row.MediaURL = mediaURL
		}
		_ = s.db.Model(&generationTaskRow{}).Where("id = ?", tid).Updates(map[string]any{
			"status":       row.Status,
			"charged_yuan": row.ChargedYuan,
			"latency_ms":   row.LatencyMs,
			"finished_at":  row.FinishedAt,
			"media_url":    row.MediaURL,
		}).Error
		_ = s.billingSvc.CaptureTaskHold(ctx, tid, row.ChargedYuan)
		return fromGenerationTaskRow(row), nil
	}

	s.mu.Lock()
	t, ok := s.tasks[tid]
	if !ok {
		s.mu.Unlock()
		return nil, errs.NotFound()
	}
	if t.Status == "succeeded" {
		if mediaURL != "" && t.ResultPayload != nil && t.ResultPayload.MediaURL == "" {
			t.ResultPayload.MediaURL = mediaURL
		}
		cp := *t
		s.mu.Unlock()
		return &cp, nil
	}
	if t.Status == "failed" {
		cp := *t
		s.mu.Unlock()
		return &cp, nil
	}

	now := time.Now().UTC()
	t.Status = "succeeded"
	t.ChargedYuan = t.EstimatedYuan
	t.GrossProfitYuan = t.ChargedYuan.Sub(t.UpstreamCostYuan).Round(6)
	t.LatencyMs = max(1, int(now.Sub(t.CreatedAt).Milliseconds()))
	t.FinishedAt = &now
	if t.ResultPayload == nil {
		t.ResultPayload = &modelgw.ProviderResult{UpstreamTaskID: t.UpstreamTaskID}
	}
	if mediaURL != "" {
		t.ResultPayload.MediaURL = mediaURL
	}
	t.ResultPayload.LatencyMs = t.LatencyMs
	charged := t.ChargedYuan
	cp := *t
	s.mu.Unlock()

	_ = s.billingSvc.CaptureTaskHold(ctx, tid, charged)
	return &cp, nil
}

func (s *Service) FailAsyncTask(ctx context.Context, taskID, errorCode, errorMessage string) {
	tid := strings.TrimSpace(taskID)
	if s.db != nil {
		var row generationTaskRow
		if err := s.db.Where("id = ?", tid).First(&row).Error; err != nil {
			return
		}
		if row.Status == "succeeded" || row.Status == "failed" {
			return
		}
		now := time.Now().UTC()
		latency := max(1, int(now.Sub(row.CreatedAt).Milliseconds()))
		_ = s.db.Model(&generationTaskRow{}).Where("id = ?", tid).Updates(map[string]any{
			"status":             "failed",
			"error_code":         errorCode,
			"error_message":      errorMessage,
			"charged_yuan":       decimal.Zero,
			"upstream_cost_yuan": decimal.Zero,
			"latency_ms":         latency,
			"finished_at":        &now,
		}).Error
		_ = s.billingSvc.ReleaseTaskHold(ctx, tid, "async upstream task failed")
		return
	}

	s.mu.Lock()
	t, ok := s.tasks[tid]
	if !ok || t.Status == "succeeded" || t.Status == "failed" {
		s.mu.Unlock()
		return
	}
	now := time.Now().UTC()
	t.Status = "failed"
	t.ErrorCode = errorCode
	t.ErrorMessage = errorMessage
	t.ChargedYuan = decimal.Zero
	t.UpstreamCostYuan = decimal.Zero
	t.GrossProfitYuan = decimal.Zero
	t.LatencyMs = max(1, int(now.Sub(t.CreatedAt).Milliseconds()))
	t.FinishedAt = &now
	s.mu.Unlock()

	_ = s.billingSvc.ReleaseTaskHold(ctx, tid, "async upstream task failed")
}

func (s *Service) ListUserTasks(_ context.Context, userID string) ([]Task, error) {
	if s.db != nil {
		var rows []generationTaskRow
		if err := s.db.Where("user_phone = ?", strings.TrimSpace(userID)).
			Order("created_at DESC").
			Limit(500).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]Task, 0, len(rows))
		for _, r := range rows {
			out = append(out, *fromGenerationTaskRow(r))
		}
		return out, nil
	}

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
	if s.db != nil {
		q := s.db.Model(&generationTaskRow{}).Order("created_at DESC").Limit(2000)
		if strings.TrimSpace(statusFilter) != "" {
			q = q.Where("status = ?", strings.TrimSpace(statusFilter))
		}
		var rows []generationTaskRow
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]Task, 0, len(rows))
		for _, r := range rows {
			out = append(out, *fromGenerationTaskRow(r))
		}
		return out, nil
	}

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
	tid := strings.TrimSpace(taskID)
	if s.db != nil {
		var row generationTaskRow
		if err := s.db.Where("id = ?", tid).First(&row).Error; err != nil {
			return nil, errs.NotFound()
		}
		return fromGenerationTaskRow(row), nil
	}
	s.mu.RLock()
	t, ok := s.tasks[tid]
	s.mu.RUnlock()
	if !ok {
		return nil, errs.NotFound()
	}
	cp := *t
	return &cp, nil
}

func (s *Service) ForceRefundTaskAdmin(ctx context.Context, taskID string) error {
	tid := strings.TrimSpace(taskID)
	if s.db != nil {
		var row generationTaskRow
		if err := s.db.Where("id = ?", tid).First(&row).Error; err != nil {
			return errs.NotFound()
		}
		_ = s.db.Model(&generationTaskRow{}).Where("id = ?", tid).Updates(map[string]any{
			"status":       "failed",
			"error_code":   "ADMIN_FORCE_REFUND",
			"charged_yuan": decimal.Zero,
		}).Error
		return s.billingSvc.ReleaseTaskHold(ctx, tid, "admin forced refund")
	}

	s.mu.Lock()
	t, ok := s.tasks[tid]
	if !ok {
		s.mu.Unlock()
		return errs.NotFound()
	}
	t.Status = "failed"
	t.ErrorCode = "ADMIN_FORCE_REFUND"
	t.ChargedYuan = decimal.Zero
	t.GrossProfitYuan = decimal.Zero
	s.mu.Unlock()
	return s.billingSvc.ReleaseTaskHold(ctx, tid, "admin forced refund")
}

func (s *Service) DeleteTaskAdmin(_ context.Context, taskID string) error {
	tid := strings.TrimSpace(taskID)
	if s.db != nil {
		var row generationTaskRow
		if err := s.db.Where("id = ?", tid).First(&row).Error; err != nil {
			return errs.NotFound()
		}
		if row.Status == "running" || row.Status == "queued" {
			return errs.Conflict(errs.CodeTaskStillRunning)
		}
		_ = s.db.Where("id = ?", tid).Delete(&generationTaskRow{}).Error
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[tid]
	if !ok {
		return errs.NotFound()
	}
	if t.Status == "running" || t.Status == "queued" {
		return errs.Conflict(errs.CodeTaskStillRunning)
	}
	if t.IdempotencyKey != "" {
		delete(s.byIdem, t.UserID+":"+t.IdempotencyKey)
	}
	if t.UpstreamTaskID != "" {
		delete(s.byUpstream, upstreamLookupKey(t.UserID, t.UpstreamTaskID))
	}
	delete(s.tasks, tid)
	return nil
}

func (s *Service) MarkTasksTimedOut(_ context.Context, taskIDs []string) {
	if len(taskIDs) == 0 {
		return
	}
	now := time.Now().UTC()
	if s.db != nil {
		_ = s.db.Model(&generationTaskRow{}).
			Where("id IN ? AND status NOT IN ?", taskIDs, []string{"succeeded", "failed"}).
			Updates(map[string]any{
				"status":             "failed",
				"error_code":         "TASK_TIMEOUT",
				"error_message":      "generation task exceeded timeout window; frozen balance automatically released",
				"charged_yuan":       decimal.Zero,
				"upstream_cost_yuan": decimal.Zero,
				"finished_at":        &now,
			}).Error
		return
	}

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
	}
}
