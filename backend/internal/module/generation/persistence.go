package generation

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type generationTaskRow struct {
	ID               string          `gorm:"column:id;primaryKey"`
	IdempotencyKey   string          `gorm:"column:idempotency_key"`
	UserPhone        string          `gorm:"column:user_phone"`
	MediaType        string          `gorm:"column:media_type"`
	ModelKey         string          `gorm:"column:model_key"`
	Status           string          `gorm:"column:status"`
	RequestPayload   []byte          `gorm:"column:request_payload;type:jsonb"`
	ResultPayload    []byte          `gorm:"column:result_payload;type:jsonb"`
	AIGCTraceMeta    []byte          `gorm:"column:aigc_trace_meta;type:jsonb"`
	UpstreamTaskID   string          `gorm:"column:upstream_task_id"`
	ErrorCode        string          `gorm:"column:error_code"`
	ErrorMessage     string          `gorm:"column:error_message"`
	EstimatedYuan    decimal.Decimal `gorm:"column:estimated_yuan;type:numeric(20,6)"`
	ChargedYuan      decimal.Decimal `gorm:"column:charged_yuan;type:numeric(20,6)"`
	UpstreamCostYuan decimal.Decimal `gorm:"column:upstream_cost_yuan;type:numeric(20,6)"`
	GrossProfitYuan  decimal.Decimal `gorm:"column:gross_profit_yuan;type:numeric(20,6)"`
	ChannelID        *string         `gorm:"column:channel_id"`
	ChannelName      string          `gorm:"column:channel_name"`
	Protocol         string          `gorm:"column:protocol"`
	UpstreamModelID  string          `gorm:"column:upstream_model_id"`
	LatencyMs        int             `gorm:"column:latency_ms"`
	PromptTokens     int             `gorm:"column:prompt_tokens"`
	CompletionTokens int             `gorm:"column:completion_tokens"`
	CharCount        int             `gorm:"column:char_count"`
	DiscountRate     string          `gorm:"column:discount_rate"`
	PricingMode      string          `gorm:"column:pricing_mode"`
	RouteAttempts    []byte          `gorm:"column:route_attempts;type:jsonb"`
	CreatedAt        time.Time       `gorm:"column:created_at"`
	FinishedAt       *time.Time      `gorm:"column:finished_at"`
}

func (generationTaskRow) TableName() string { return "generation_tasks" }

func toGenerationTaskRow(t *Task) generationTaskRow {
	reqBytes, _ := json.Marshal(t.RequestPayload)
	if len(reqBytes) == 0 {
		reqBytes = []byte("{}")
	}
	var resBytes []byte
	if t.ResultPayload != nil {
		resBytes, _ = json.Marshal(t.ResultPayload)
	}
	traceBytes, _ := json.Marshal(t.AIGCTraceMeta)
	if len(traceBytes) == 0 {
		traceBytes = []byte("{}")
	}
	attemptsBytes, _ := json.Marshal(t.RouteAttempts)
	if len(attemptsBytes) == 0 || string(attemptsBytes) == "null" {
		attemptsBytes = []byte("[]")
	}
	var chPtr *string
	if strings.TrimSpace(t.ChannelID) != "" {
		cid := strings.TrimSpace(t.ChannelID)
		chPtr = &cid
	}
	disc := t.DiscountRate
	if disc == "" {
		disc = "1.00"
	}
	pm := t.PricingMode
	if pm == "" {
		pm = "fixed"
	}
	return generationTaskRow{
		ID:               t.ID,
		IdempotencyKey:   t.IdempotencyKey,
		UserPhone:        t.UserID,
		MediaType:        t.MediaType,
		ModelKey:         t.ModelKey,
		Status:           t.Status,
		RequestPayload:   reqBytes,
		ResultPayload:    resBytes,
		AIGCTraceMeta:    traceBytes,
		UpstreamTaskID:   t.UpstreamTaskID,
		ErrorCode:        t.ErrorCode,
		ErrorMessage:     t.ErrorMessage,
		EstimatedYuan:    t.EstimatedYuan,
		ChargedYuan:      t.ChargedYuan,
		UpstreamCostYuan: t.UpstreamCostYuan,
		GrossProfitYuan:  t.GrossProfitYuan,
		ChannelID:        chPtr,
		ChannelName:      t.ChannelName,
		Protocol:         t.Protocol,
		UpstreamModelID:  t.UpstreamModelID,
		LatencyMs:        t.LatencyMs,
		PromptTokens:     t.PromptTokens,
		CompletionTokens: t.CompletionTokens,
		CharCount:        t.CharCount,
		DiscountRate:     disc,
		PricingMode:      pm,
		RouteAttempts:    attemptsBytes,
		CreatedAt:        t.CreatedAt,
		FinishedAt:       t.FinishedAt,
	}
}

func fromGenerationTaskRow(r generationTaskRow) *Task {
	var req modelgw.UnifiedGenRequest
	_ = json.Unmarshal(r.RequestPayload, &req)
	var res *modelgw.ProviderResult
	if len(r.ResultPayload) > 0 && string(r.ResultPayload) != "null" {
		var parsed modelgw.ProviderResult
		if json.Unmarshal(r.ResultPayload, &parsed) == nil {
			res = &parsed
		}
	}
	var trace AIGCTraceMetadata
	_ = json.Unmarshal(r.AIGCTraceMeta, &trace)
	var attempts []modelgw.RouteAttempt
	_ = json.Unmarshal(r.RouteAttempts, &attempts)
	callMode := "async"
	if strings.HasPrefix(r.ID, "chat_") || strings.HasPrefix(r.ID, "call_") {
		callMode = "sync"
	}
	chID := ""
	if r.ChannelID != nil {
		chID = *r.ChannelID
	}
	return &Task{
		ID:               r.ID,
		IdempotencyKey:   r.IdempotencyKey,
		CallMode:         callMode,
		UserID:           r.UserPhone,
		MediaType:        r.MediaType,
		ModelKey:         r.ModelKey,
		ChannelID:        chID,
		ChannelName:      r.ChannelName,
		Protocol:         r.Protocol,
		UpstreamModelID:  r.UpstreamModelID,
		Status:           r.Status,
		RequestPayload:   req,
		ResultPayload:    res,
		AIGCTraceMeta:    trace,
		UpstreamTaskID:   r.UpstreamTaskID,
		ErrorCode:        r.ErrorCode,
		ErrorMessage:     r.ErrorMessage,
		LatencyMs:        r.LatencyMs,
		PromptTokens:     r.PromptTokens,
		CompletionTokens: r.CompletionTokens,
		CharCount:        r.CharCount,
		EstimatedYuan:    r.EstimatedYuan,
		ChargedYuan:      r.ChargedYuan,
		UpstreamCostYuan: r.UpstreamCostYuan,
		GrossProfitYuan:  r.GrossProfitYuan,
		DiscountRate:     r.DiscountRate,
		PricingMode:      r.PricingMode,
		RouteAttempts:    attempts,
		CreatedAt:        r.CreatedAt,
		FinishedAt:       r.FinishedAt,
	}
}

func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db

	var rows []generationTaskRow
	if err := db.Order("created_at DESC").Limit(5000).Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		t := fromGenerationTaskRow(r)
		s.tasks[t.ID] = t
		if t.IdempotencyKey != "" {
			s.byIdem[t.UserID+":"+t.IdempotencyKey] = t.ID
		}
		if t.UpstreamTaskID != "" {
			s.indexUpstreamLocked(t.UserID, t.UpstreamTaskID, t.ID)
		}
		if t.ResultPayload != nil && t.ResultPayload.Raw != nil {
			if aux, ok := t.ResultPayload.Raw["aux_lookup_id"].(string); ok && aux != "" {
				s.indexUpstreamLocked(t.UserID, aux, t.ID)
			}
		}
	}
	return nil
}

func (s *Service) persistTaskLocked(t *Task) {
	if s.db == nil || t == nil {
		return
	}
	row := toGenerationTaskRow(t)
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (s *Service) deletePersistedTaskLocked(taskID string) {
	if s.db == nil {
		return
	}
	_ = s.db.Where("id = ?", taskID).Delete(&generationTaskRow{}).Error
}
