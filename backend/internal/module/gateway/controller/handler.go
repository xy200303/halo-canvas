package controller

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/middleware"
	billingcontract "halo-canvas/internal/module/billing/contract"
	"halo-canvas/internal/module/gateway/dto"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/response"
)

type Handler struct {
	svc     *gatewayservice.Service
	billing billingcontract.Service
}

func NewHandler(svc *gatewayservice.Service, billing billingcontract.Service) *Handler {
	return &Handler{
		svc:     svc,
		billing: billing,
	}
}

func paginateSlice[T any](c *gin.Context, all []T) {
	page, pageSize, offset := response.ParsePage(c)
	total := int64(len(all))
	if offset >= len(all) {
		response.Page(c, []T{}, total, page, pageSize)
		return
	}
	end := offset + pageSize
	if end > len(all) {
		end = len(all)
	}
	response.Page(c, all[offset:end], total, page, pageSize)
}

// ---------------- Client Models Endpoint ----------------

func parseCallTimeParam(raw string) (*time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	if ts, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return &ts, true
	}
	if day, err := time.Parse("2006-01-02", trimmed); err == nil {
		return &day, true
	}
	return nil, false
}

func toUserUsageLogView(it gatewayservice.ModelCallRecord) dto.UserUsageLogView {
	return dto.UserUsageLogView{
		ID:               it.ID,
		UserID:           it.UserID,
		HoldID:           it.HoldID,
		IdempotencyKey:   it.IdempotencyKey,
		MediaType:        it.MediaType,
		ModelKey:         it.ModelKey,
		CallMode:         it.CallMode,
		Protocol:         it.Protocol,
		UpstreamTaskID:   it.UpstreamTaskID,
		PromptPreview:    it.PromptPreview,
		MediaURL:         it.MediaURL,
		PromptTokens:     it.PromptTokens,
		CompletionTokens: it.CompletionTokens,
		CachedTokens:     it.CachedTokens,
		CharCount:        it.CharCount,
		UsageUnits:       it.UsageUnits,
		LatencyMs:        it.LatencyMs,
		DiscountRate:     it.DiscountRate,
		PricingMode:      it.PricingMode,
		ReservedYuan:     it.ReservedYuan,
		SettledYuan:      it.SettledYuan,
		Status:           it.Status,
		BillingState:     it.BillingState,
		ErrorCode:        it.ErrorCode,
		ErrorMessage:     gatewayservice.RedactUpstreamSecrets(it.ErrorMessage),
		CreatedAt:        it.CreatedAt,
		FinishedAt:       it.FinishedAt,
	}
}

// ListMyUsageLogs 仅返回当前登录账号本人的脱敏模型调用记录（直接按 user_id 查询 model_calls，剥离采购成本、毛利与上游渠道信息）。
func (h *Handler) ListMyUsageLogs(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	fromTS, okFrom := parseCallTimeParam(c.Query("from"))
	untilTS, okUntil := parseCallTimeParam(c.Query("until"))
	if !okFrom || !okUntil {
		response.Fail(c, errs.BadRequest())
		return
	}
	list, err := h.svc.ListUserCalls(c.Request.Context(), actor.UserID, 2000)
	if err != nil {
		response.Fail(c, err)
		return
	}
	modelKW := strings.ToLower(strings.TrimSpace(c.Query("model")))
	statusFilter := strings.ToLower(strings.TrimSpace(c.Query("status")))
	chargeFilter := strings.ToLower(strings.TrimSpace(c.Query("charge")))

	filtered := make([]dto.UserUsageLogView, 0, len(list))
	for _, it := range list {
		if it.UserID != actor.UserID {
			continue
		}
		if fromTS != nil && it.CreatedAt.Before(*fromTS) {
			continue
		}
		if untilTS != nil && !it.CreatedAt.Before(*untilTS) {
			continue
		}
		if modelKW != "" && !strings.Contains(strings.ToLower(it.ModelKey), modelKW) {
			continue
		}
		if statusFilter != "" {
			curSt := strings.ToLower(it.Status)
			curBS := strings.ToLower(it.BillingState)
			switch statusFilter {
			case "usage_missing", "pending_verify":
				if curBS != "pending_usage" && curBS != "pending_verify" && curBS != "review" {
					continue
				}
			default:
				if curSt != statusFilter {
					continue
				}
			}
		}
		if chargeFilter == "paid" && !it.SettledYuan.IsPositive() {
			continue
		}
		if chargeFilter == "free" && it.SettledYuan.IsPositive() {
			continue
		}
		filtered = append(filtered, toUserUsageLogView(it))
	}
	paginateSlice(c, filtered)
}

func (h *Handler) ListClientModels(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	tier := 0
	planCode := "free"
	if h.billing != nil && actor.UserID != "" {
		if ent, err := h.billing.GetActiveEntitlement(c.Request.Context(), actor.UserID); err == nil && ent != nil {
			tier = ent.TierLevel
			planCode = ent.PlanCode
		}
	}
	models, err := h.svc.ListClientModels(c.Request.Context(), response.Locale(c), tier, planCode)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, models)
}

// ---------------- Admin Models, Pricing, Providers & Tasks ----------------

func (h *Handler) AdminGetPresets(c *gin.Context) {
	response.OK(c, h.svc.GetPresets(c.Query("modality")))
}

func (h *Handler) AdminListBenchmarks(c *gin.Context) {
	response.OK(c, h.svc.ListPublicBenchmarks(c.Query("modality")))
}

func (h *Handler) AdminGetPricingConfig(c *gin.Context) {
	response.OK(c, h.svc.GetPricingSyncConfig(c.Request.Context()))
}

func (h *Handler) AdminUpdatePricingConfig(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpdatePricingConfigRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	cfgIn, recalc := req.Effective()
	saved, updatedModels, err := h.svc.UpdatePricingSyncConfig(c.Request.Context(), actor.UserID, gatewayservice.PricingSyncConfig{
		PriceSource:      cfgIn.PriceSource,
		CustomPricingURL: cfgIn.CustomPricingURL,
		UsdToCnyRate:     dto.ParseOptDecimal(cfgIn.UsdToCnyRate),
		GlobalMultiplier: dto.ParseOptDecimal(cfgIn.GlobalMultiplier),
		TextMultiplier:   dto.ParseOptDecimal(cfgIn.TextMultiplier),
		ImageMultiplier:  dto.ParseOptDecimal(cfgIn.ImageMultiplier),
		VideoMultiplier:  dto.ParseOptDecimal(cfgIn.VideoMultiplier),
		TTSMultiplier:    dto.ParseOptDecimal(cfgIn.TTSMultiplier),
		MusicMultiplier:  dto.ParseOptDecimal(cfgIn.MusicMultiplier),
		ASRMultiplier:    dto.ParseOptDecimal(cfgIn.ASRMultiplier),
		AudioMultiplier:  dto.ParseOptDecimal(cfgIn.AudioMultiplier),
	}, recalc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"config": saved, "updated_models": updatedModels})
}

func (h *Handler) AdminPreviewPriceSync(c *gin.Context) {
	refresh := c.Query("refresh_remote") == "1" || strings.EqualFold(c.Query("refresh_remote"), "true")
	var req dto.PreviewPriceSyncRequest
	if c.Request.ContentLength > 0 {
		_ = c.ShouldBindJSON(&req)
	}
	if req.RefreshRemote != nil {
		refresh = *req.RefreshRemote
	}
	preview, err := h.svc.PreviewPublicPriceSyncWithOverride(c.Request.Context(), gatewayservice.PriceSyncOverrideInput{
		PriceSource:      req.PriceSource,
		CustomPricingURL: req.CustomPricingURL,
		UsdToCnyRate:     dto.ParseOptDecimal(req.UsdToCnyRate),
		Modality:         req.Modality,
		RefreshRemote:    refresh,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, preview)
}

func (h *Handler) AdminApplyPriceSync(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.ApplyPriceSyncRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	res, err := h.svc.ApplyPublicPriceSyncWithOverride(c.Request.Context(), actor.UserID, req.ModelKeys, req.ForceOverrideConflicts, gatewayservice.PriceSyncOverrideInput{
		PriceSource:      req.PriceSource,
		CustomPricingURL: req.CustomPricingURL,
		UsdToCnyRate:     dto.ParseOptDecimal(req.UsdToCnyRate),
		Modality:         req.Modality,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) AdminListModels(c *gin.Context) {
	list, err := h.svc.ListModelsAdmin(c.Request.Context(), c.Query("modality"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	if q != "" {
		filtered := make([]gatewayservice.ModelCatalogItem, 0, len(list))
		for _, it := range list {
			if strings.Contains(strings.ToLower(it.ModelKey), q) || strings.Contains(strings.ToLower(it.DisplayName), q) {
				filtered = append(filtered, it)
			}
		}
		list = filtered
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminUpsertModel(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var item gatewayservice.ModelCatalogItem
	if err := bind.JSON(c, &item); err != nil {
		response.Fail(c, err)
		return
	}
	saved, err := h.svc.UpsertModel(c.Request.Context(), actor.UserID, item)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, saved)
}

func (h *Handler) AdminDeleteModel(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	mk := strings.TrimSpace(strings.TrimPrefix(c.Param("modelKey"), "/"))
	if mk == "" {
		mk = strings.TrimSpace(c.Query("model_key"))
	}
	if err := h.svc.DeleteModel(c.Request.Context(), actor.UserID, mk); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "model_key": mk})
}

func (h *Handler) AdminListProviders(c *gin.Context) {
	list, err := h.svc.ListProvidersAdmin(c.Request.Context(), c.Query("modality"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminUpsertProvider(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpsertProviderRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	acc, plainKey, isActive := req.Effective()
	saved, err := h.svc.UpsertProvider(c.Request.Context(), actor.UserID, gatewayservice.ProviderAccount{
		ID:              acc.ID,
		Modality:        acc.Modality,
		ProviderCode:    acc.ProviderCode,
		Protocol:        acc.Protocol,
		VendorPreset:    acc.VendorPreset,
		Name:            acc.Name,
		BaseURL:         acc.BaseURL,
		Priority:        acc.Priority,
		Weight:          acc.Weight,
		QPSLimit:        acc.QPSLimit,
		CostFactor:      dto.ParseOptDecimal(acc.CostFactor),
		SupportedModels: acc.SupportedModels,
		ModelMapping:    acc.ModelMapping,
		IsActive:        isActive,
	}, plainKey)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, saved)
}

func (h *Handler) AdminDeleteProvider(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteProvider(c.Request.Context(), actor.UserID, id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "id": id})
}

func (h *Handler) AdminProbeProvider(c *gin.Context) {
	probe, err := h.svc.ProbeProvider(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, probe)
}

func (h *Handler) AdminDiscoverProviderModels(c *gin.Context) {
	var req dto.ProviderDiscoveryRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	res, err := h.svc.DiscoverProviderModels(c.Request.Context(), gatewayservice.ProviderDiscoveryInput{
		ProviderID: req.ProviderID,
		Protocol:   req.Protocol,
		BaseURL:    req.BaseURL,
		APIKey:     req.APIKey,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) AdminProbeProviderConnection(c *gin.Context) {
	var req dto.ProviderDiscoveryRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	res, err := h.svc.ProbeProviderConnection(c.Request.Context(), gatewayservice.ProviderDiscoveryInput{
		ProviderID: req.ProviderID,
		Protocol:   req.Protocol,
		BaseURL:    req.BaseURL,
		APIKey:     req.APIKey,
		ModelKeys:  req.ModelKeys,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) AdminListTasks(c *gin.Context) {
	modality := strings.TrimSpace(c.Query("modality"))
	if modality == "" {
		modality = strings.TrimSpace(c.Query("media_type"))
	}
	list, err := h.svc.ListCallsAdmin(c.Request.Context(), c.Query("status"), modality)
	if err != nil {
		response.Fail(c, err)
		return
	}
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	if q == "" {
		q = strings.ToLower(strings.TrimSpace(c.Query("keyword")))
	}
	userFilter := strings.ToLower(strings.TrimSpace(c.Query("user_id")))
	modelFilter := strings.ToLower(strings.TrimSpace(c.Query("model_key")))
	bsFilter := strings.ToLower(strings.TrimSpace(c.Query("billing_state")))
	if q != "" || userFilter != "" || modelFilter != "" || bsFilter != "" {
		filtered := make([]gatewayservice.ModelCallRecord, 0, len(list))
		for _, it := range list {
			if userFilter != "" && !strings.Contains(strings.ToLower(it.UserID), userFilter) && !strings.Contains(strings.ToLower(it.UserPhone), userFilter) {
				continue
			}
			if modelFilter != "" && !strings.Contains(strings.ToLower(it.ModelKey), modelFilter) {
				continue
			}
			if bsFilter != "" {
				curBS := strings.ToLower(it.BillingState)
				if curBS != bsFilter && !(bsFilter == "pending_verify" && curBS == "pending_usage") {
					continue
				}
			}
			if q != "" && !strings.Contains(strings.ToLower(it.ModelKey), q) &&
				!strings.Contains(strings.ToLower(it.UserPhone), q) &&
				!strings.Contains(strings.ToLower(it.PromptPreview), q) {
				continue
			}
			filtered = append(filtered, it)
		}
		list = filtered
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminRetryTask(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	rec, err := h.svc.RetryAsyncCallAdmin(c.Request.Context(), actor.UserID, c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, rec)
}

func (h *Handler) AdminRefundTask(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	if err := h.svc.ForceRefundCallAdmin(c.Request.Context(), actor.UserID, c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"refunded": true})
}

func (h *Handler) AdminDeleteTask(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteCallAdmin(c.Request.Context(), actor.UserID, id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "id": id})
}
