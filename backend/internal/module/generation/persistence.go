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
	CallMode         string          `gorm:"column:call_mode"`
	UserPhone        string          `gorm:"column:user_phone"`
	MediaType        string          `gorm:"column:media_type"`
	ModelKey         string          `gorm:"column:model_key"`
	Status           string          `gorm:"column:status"`
	PromptPreview    string          `gorm:"column:prompt_preview"`
	MediaURL         string          `gorm:"column:media_url"`
	AuxLookupID      string          `gorm:"column:aux_lookup_id"`
	UpstreamTaskID   string          `gorm:"column:upstream_task_id"`
	ErrorCode        string          `gorm:"column:error_code"`
	ErrorMessage     string          `gorm:"column:error_message"`
	EstimatedYuan    decimal.Decimal `gorm:"column:estimated_yuan;type:numeric(20,6)"`
	ChargedYuan      decimal.Decimal `gorm:"column:charged_yuan;type:numeric(20,6)"`
	UpstreamCostYuan decimal.Decimal `gorm:"column:upstream_cost_yuan;type:numeric(20,6)"`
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

func truncatePromptPreview(raw string) string {
	s := strings.TrimSpace(raw)
	runes := []rune(s)
	if len(runes) > 2000 {
		return string(runes[:2000])
	}
	return s
}

func toGenerationTaskRow(t *Task) generationTaskRow {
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
	callMode := t.CallMode
	if callMode == "" {
		if strings.HasPrefix(t.ID, "chat_") || strings.HasPrefix(t.ID, "call_") {
			callMode = "sync"
		} else {
			callMode = "async"
		}
	}
	mediaURL := ""
	if t.ResultPayload != nil {
		mediaURL = t.ResultPayload.MediaURL
	}
	return generationTaskRow{
		ID:               t.ID,
		IdempotencyKey:   t.IdempotencyKey,
		CallMode:         callMode,
		UserPhone:        t.UserID,
		MediaType:        t.MediaType,
		ModelKey:         t.ModelKey,
		Status:           t.Status,
		PromptPreview:    truncatePromptPreview(t.RequestPayload.Prompt),
		MediaURL:         mediaURL,
		AuxLookupID:      t.AuxLookupID,
		UpstreamTaskID:   t.UpstreamTaskID,
		ErrorCode:        t.ErrorCode,
		ErrorMessage:     t.ErrorMessage,
		EstimatedYuan:    t.EstimatedYuan,
		ChargedYuan:      t.ChargedYuan,
		UpstreamCostYuan: t.UpstreamCostYuan,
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
	var attempts []modelgw.RouteAttempt
	_ = json.Unmarshal(r.RouteAttempts, &attempts)
	callMode := r.CallMode
	if callMode == "" {
		if strings.HasPrefix(r.ID, "chat_") || strings.HasPrefix(r.ID, "call_") {
			callMode = "sync"
		} else {
			callMode = "async"
		}
	}
	chID := ""
	if r.ChannelID != nil {
		chID = *r.ChannelID
	}
	req := modelgw.UnifiedGenRequest{
		ModelKey:  r.ModelKey,
		MediaType: r.MediaType,
		Prompt:    r.PromptPreview,
	}
	var res *modelgw.ProviderResult
	if r.MediaURL != "" || r.UpstreamTaskID != "" || r.PromptTokens > 0 || r.CompletionTokens > 0 {
		res = &modelgw.ProviderResult{
			UpstreamTaskID:   r.UpstreamTaskID,
			MediaURL:         r.MediaURL,
			PromptTokens:     r.PromptTokens,
			CompletionTokens: r.CompletionTokens,
			LatencyMs:        r.LatencyMs,
			ChannelID:        chID,
			ChannelName:      r.ChannelName,
			Protocol:         r.Protocol,
			UpstreamModelID:  r.UpstreamModelID,
			RouteAttempts:    attempts,
		}
	}
	profit := decimal.Zero
	if r.Status == "succeeded" {
		profit = r.ChargedYuan.Sub(r.UpstreamCostYuan).Round(6)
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
		AIGCTraceMeta:    buildTraceMeta(r.UserPhone, r.ID, r.CreatedAt),
		AuxLookupID:      r.AuxLookupID,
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
		GrossProfitYuan:  profit,
		DiscountRate:     r.DiscountRate,
		PricingMode:      r.PricingMode,
		RouteAttempts:    attempts,
		CreatedAt:        r.CreatedAt,
		FinishedAt:       r.FinishedAt,
	}
}

// AttachDB binds direct GORM PostgreSQL persistence with zero full-table startup preload.
func (s *Service) AttachDB(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db
	s.tasks = make(map[string]*Task)
	s.byIdem = make(map[string]string)
	s.byUpstream = make(map[string]string)
	return nil
}

func (s *Service) persistTaskDB(t *Task) {
	if s.db == nil || t == nil {
		return
	}
	row := toGenerationTaskRow(t)
	_ = s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}
