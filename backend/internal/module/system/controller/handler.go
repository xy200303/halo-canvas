package controller

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/middleware"
	"halo-canvas/internal/module/system/dto"
	"halo-canvas/internal/module/system/service"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/response"
)

// AnnouncementLoader 允许 bootstrap 注入激活系统公告加载闭包以供 /app/check-update 一次性下发。
type AnnouncementLoader func(ctx context.Context, locale string) (any, error)

type Handler struct {
	svc           *service.Service
	access        *middleware.Access
	announcements AnnouncementLoader
}

func NewHandler(svc *service.Service, access *middleware.Access, announcements AnnouncementLoader) *Handler {
	return &Handler{
		svc:           svc,
		access:        access,
		announcements: announcements,
	}
}

func (h *Handler) SetAnnouncementLoader(fn AnnouncementLoader) {
	h.announcements = fn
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

func (h *Handler) CheckUpdate(c *gin.Context) {
	var anns any = []any{}
	if h.announcements != nil {
		if loaded, err := h.announcements(c.Request.Context(), response.Locale(c)); err == nil && loaded != nil {
			anns = loaded
		}
	}
	rels, _ := h.svc.ListReleasesForPlatform(c.Request.Context(), c.Query("platform"))
	if rels == nil {
		rels = []service.AppRelease{}
	}
	response.OK(c, dto.CheckUpdateResponse{
		Announcements: anns,
		Releases:      rels,
	})
}

func (h *Handler) PluginRegistryIndex(c *gin.Context) {
	raw := h.svc.GetPluginRegistryIndex(c.Request.Context())
	c.Data(http.StatusOK, "application/json; charset=utf-8", raw)
}

func (h *Handler) GetDashboardSummary(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "14"))
	sum, err := h.svc.GetDashboardSummary(c.Request.Context(), days)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, sum)
}

func (h *Handler) GetSystemSettings(c *gin.Context) {
	response.OK(c, h.svc.GetSystemSettings(c.Request.Context()))
}

func (h *Handler) UpdateSystemSettings(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpdateSystemSettingsRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	next := h.svc.GetSystemSettings(c.Request.Context())
	if req.UploadMode != "" {
		next.UploadMode = req.UploadMode
	}
	if req.OfficialChannelEnabled != nil {
		next.OfficialChannelEnabled = *req.OfficialChannelEnabled
	}
	if req.TopologyBackupDays > 0 {
		next.TopologyBackupDays = req.TopologyBackupDays
	}
	if req.MediaCacheTTLDays > 0 {
		next.MediaCacheTTLDays = req.MediaCacheTTLDays
	}
	if req.MaxCanvasSnapshotMB > 0 {
		next.MaxCanvasSnapshotMB = req.MaxCanvasSnapshotMB
	}
	if req.OfflineLicenseTTLHours > 0 {
		next.OfflineLicenseTTLHours = req.OfflineLicenseTTLHours
	}
	if req.NewUserWelcomeYuan != nil {
		next.NewUserWelcomeYuan = *req.NewUserWelcomeYuan
	}
	if req.DefaultTrialYuan != nil {
		next.DefaultTrialYuan = *req.DefaultTrialYuan
	}
	if req.BillingDisplayMode != "" {
		next.BillingDisplayMode = req.BillingDisplayMode
	}
	if req.CreditsPerYuan != nil {
		next.CreditsPerYuan = *req.CreditsPerYuan
	}
	if req.ModerationZeroCharge != nil {
		next.ModerationZeroCharge = *req.ModerationZeroCharge
	}
	if req.AIGCWatermarkTraceEnabled != nil {
		next.AIGCWatermarkTraceEnabled = *req.AIGCWatermarkTraceEnabled
	}
	if req.FreeTierBrandWatermark != nil {
		next.FreeTierBrandWatermark = *req.FreeTierBrandWatermark
	}
	if req.LocalGatewayDefaultPort > 0 {
		next.LocalGatewayDefaultPort = req.LocalGatewayDefaultPort
	}
	if req.SupportContact != nil {
		next.SupportContact = *req.SupportContact
	}
	if req.PluginRegistryURL != nil {
		next.PluginRegistryURL = *req.PluginRegistryURL
	}
	if req.DocsURL != nil {
		next.DocsURL = *req.DocsURL
	}
	saved, err := h.svc.UpdateSystemSettings(c.Request.Context(), next)
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.svc.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "update_system_settings", "sys_config", saved.UploadMode, c.ClientIP(), nil)
	response.OK(c, saved)
}

func (h *Handler) ListReleases(c *gin.Context) {
	list, err := h.svc.ListReleases(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) UpsertRelease(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpsertReleaseRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	saved, err := h.svc.UpsertRelease(c.Request.Context(), service.AppRelease{
		ID:           req.ID,
		Platform:     req.Platform,
		Channel:      req.Channel,
		Version:      req.Version,
		MinVersion:   req.MinVersion,
		DownloadURL:  req.DownloadURL,
		SHA256:       req.SHA256,
		ReleaseNotes: req.ReleaseNotes,
		IsMandatory:  req.IsMandatory,
		IsActive:     isActive,
		PublishedAt:  req.PublishedAt,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.svc.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "upsert_release", "release", saved.Version, c.ClientIP(), map[string]any{
		"platform": saved.Platform,
	})
	response.OK(c, saved)
}

func (h *Handler) DeleteRelease(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteRelease(c.Request.Context(), id); err != nil {
		response.Fail(c, err)
		return
	}
	h.svc.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_release", "release", id, c.ClientIP(), nil)
	response.OK(c, dto.DeleteResponse{Deleted: true, ID: id})
}

func (h *Handler) GetDictOptions(c *gin.Context) {
	response.OK(c, h.svc.GetActiveDictOptionsMap(c.Request.Context()))
}

func (h *Handler) ListDictTypes(c *gin.Context) {
	list, err := h.svc.ListDictTypes(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) UpsertDictType(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpsertDictTypeRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	saved, err := h.svc.UpsertDictType(c.Request.Context(), service.DictType{
		ID:          req.ID,
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
		IsActive:    isActive,
		SortOrder:   req.SortOrder,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.svc.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "upsert_dict_type", "sys_dict_type", saved.Code, c.ClientIP(), map[string]any{"name": saved.Name})
	response.OK(c, saved)
}

func (h *Handler) DeleteDictType(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	code := c.Param("code")
	if err := h.svc.DeleteDictType(c.Request.Context(), code); err != nil {
		response.Fail(c, err)
		return
	}
	h.svc.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_dict_type", "sys_dict_type", code, c.ClientIP(), nil)
	response.OK(c, dto.DeleteResponse{Deleted: true, Code: code})
}

func (h *Handler) ListDictItems(c *gin.Context) {
	list, err := h.svc.ListDictItems(c.Request.Context(), c.Param("code"), false)
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) UpsertDictItem(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpsertDictItemRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	saved, err := h.svc.UpsertDictItem(c.Request.Context(), service.DictItem{
		ID:        req.ID,
		DictCode:  c.Param("code"),
		ItemValue: req.ItemValue,
		ItemLabel: req.ItemLabel,
		TagColor:  req.TagColor,
		SortOrder: req.SortOrder,
		IsActive:  isActive,
		Remark:    req.Remark,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.svc.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "upsert_dict_item", "sys_dict_item", saved.DictCode+":"+saved.ItemValue, c.ClientIP(), map[string]any{"label": saved.ItemLabel})
	response.OK(c, saved)
}

func (h *Handler) DeleteDictItem(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	code := c.Param("code")
	itemID := c.Param("itemId")
	if err := h.svc.DeleteDictItem(c.Request.Context(), code, itemID); err != nil {
		response.Fail(c, err)
		return
	}
	h.svc.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_dict_item", "sys_dict_item", code+":"+itemID, c.ClientIP(), nil)
	response.OK(c, dto.DeleteResponse{Deleted: true, ID: itemID})
}

func (h *Handler) ListAuditLogs(c *gin.Context) {
	kw := c.Query("q")
	if kw == "" {
		kw = c.Query("actor")
	}
	if kw == "" {
		kw = c.Query("keyword")
	}
	page, pageSize, _ := response.ParsePage(c)
	list, total, err := h.svc.ListAuditLogsPage(
		c.Request.Context(),
		c.Query("action"),
		c.Query("target_type"),
		kw,
		page,
		pageSize,
	)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, pageSize)
}
