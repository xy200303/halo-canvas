package generation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/module/billing"
	"github.com/halocanvas/halo-canvas/backend/internal/module/content"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/async"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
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
	ID               string                     `json:"id"`
	IdempotencyKey   string                     `json:"idempotency_key"`
	UserID           string                     `json:"user_id"`
	MediaType        string                     `json:"media_type"`
	ModelKey         string                     `json:"model_key"`
	Status           string                     `json:"status"`
	RequestPayload   modelgw.UnifiedGenRequest  `json:"request_payload"`
	ResultPayload    *modelgw.ProviderResult    `json:"result_payload,omitempty"`
	AIGCTraceMeta    AIGCTraceMetadata          `json:"aigc_trace_meta"`
	UpstreamTaskID   string                     `json:"upstream_task_id,omitempty"`
	ErrorCode        string                     `json:"error_code,omitempty"`
	ErrorMessage     string                     `json:"error_message,omitempty"`
	EstimatedCredits int64                      `json:"estimated_credits"`
	ChargedCredits   int64                      `json:"charged_credits"`
	UpstreamCostFen  int                        `json:"upstream_cost_fen"`
	CreatedAt        time.Time                  `json:"created_at"`
	FinishedAt       *time.Time                 `json:"finished_at,omitempty"`
}

type Contract interface {
	SubmitTask(ctx context.Context, userID, idempotencyKey string, req modelgw.UnifiedGenRequest) (*Task, error)
	GetTask(ctx context.Context, userID, taskID string) (*Task, error)
	ListUserTasks(ctx context.Context, userID string) ([]Task, error)
	ListAllTasksAdmin(ctx context.Context, statusFilter string) ([]Task, error)
	RetryTaskAdmin(ctx context.Context, taskID string) (*Task, error)
	ForceRefundTaskAdmin(ctx context.Context, taskID string) error
}

type Service struct {
	mu         sync.RWMutex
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

	// 1. Pre-charge safety moderation check (zero credit cost on block)
	if err := s.contentSvc.CheckModeration(ctx, userID, req.Prompt); err != nil {
		return nil, err
	}

	// 2. Tier authorization & dynamic credit estimation
	tier, planCode, discount := s.resolveUserTierAndDiscount(ctx, userID)
	est, err := s.modelSvc.EstimateAndAuthorize(ctx, req, tier, planCode, discount)
	if err != nil {
		return nil, err
	}

	// 3. Atomic credit hold + task creation
	taskID := uuid.NewString()
	if _, err := s.billingSvc.HoldCreditsForTask(ctx, userID, taskID, est.FinalCredits); err != nil {
		return nil, err
	}

	accHash := sha256.Sum256([]byte(userID))
	now := time.Now().UTC()
	task := &Task{
		ID:             taskID,
		IdempotencyKey: idempotencyKey,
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
		EstimatedCredits: est.FinalCredits,
		UpstreamCostFen:  est.UpstreamCostFen,
		CreatedAt:        now,
	}

	s.mu.Lock()
	s.tasks[taskID] = task
	s.byIdem[idemComposite] = taskID
	cp := *task
	s.mu.Unlock()

	// 4. Execute upstream via panic-safe named async worker (no bare `go func()`)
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
	req := task.RequestPayload
	s.mu.Unlock()

	res, err := s.modelSvc.InvokeProvider(ctx, req)
	fin := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		task.Status = "failed"
		task.ErrorCode = "UPSTREAM_FAILED"
		task.ErrorMessage = err.Error()
		task.FinishedAt = &fin
		_ = s.billingSvc.ReleaseTaskHold(ctx, taskID, "upstream failure")
		return
	}
	task.Status = "succeeded"
	task.ResultPayload = res
	task.UpstreamTaskID = res.UpstreamTaskID
	task.ChargedCredits = task.EstimatedCredits
	task.FinishedAt = &fin
	_ = s.billingSvc.CaptureTaskHold(ctx, taskID)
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
	s.mu.Unlock()
	return s.billingSvc.ReleaseTaskHold(ctx, taskID, "admin forced refund")
}
