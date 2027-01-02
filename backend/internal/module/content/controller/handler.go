package controller

import (
	"strings"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/middleware"
	"halo-canvas/internal/module/content/dto"
	"halo-canvas/internal/module/content/service"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/response"
)

type Handler struct {
	svc    *service.Service
	access *middleware.Access
	audit  systemcontract.AuditRecorder
}

func NewHandler(svc *service.Service, access *middleware.Access, audit systemcontract.AuditRecorder) *Handler {
	return &Handler{
		svc:    svc,
		access: access,
		audit:  audit,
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

func (h *Handler) GetPromptFeed(c *gin.Context) {
	items, err := h.svc.GetPromptFeed(c.Request.Context(), response.Locale(c), c.Query("category"), c.Query("q"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	catSeen := make(map[string]bool)
	tagSeen := make(map[string]bool)
	categories := make([]string, 0, 8)
	tags := make([]string, 0, 16)
	for _, it := range items {
		if it.Category != "" && !catSeen[it.Category] {
			catSeen[it.Category] = true
			categories = append(categories, it.Category)
		}
		for _, tg := range it.Tags {
			if tg != "" && !tagSeen[tg] {
				tagSeen[tg] = true
				tags = append(tags, tg)
			}
		}
	}
	response.OK(c, dto.PromptFeedResponse{
		Items:      items,
		Categories: categories,
		Tags:       tags,
		Total:      len(items),
	})
}

func (h *Handler) ListCommunityCanvases(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	list, err := h.svc.ListCommunityCanvases(c.Request.Context(), service.CommunityListFilter{
		Sort:        c.Query("sort"),
		Category:    c.Query("category"),
		Keyword:     c.Query("q"),
		ViewerID:    actor.UserID,
		ViewerPhone: actor.Phone,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) GetCommunityCanvas(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	item, err := h.svc.GetCommunityCanvas(
		c.Request.Context(),
		c.Param("id"),
		actor.UserID,
		actor.Phone,
		actor.Allows("content:read"),
	)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) ListCommunityComments(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	comments, err := h.svc.ListCommunityComments(
		c.Request.Context(),
		c.Param("id"),
		actor.UserID,
		actor.Phone,
		actor.Allows("content:read"),
	)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, comments)
}

func (h *Handler) PublishCommunityCanvas(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	var req dto.PublishCommunityCanvasRequest
	if err := bind.JSONWithLimit(c, &req, 27<<20); err != nil {
		response.Fail(c, err)
		return
	}
	published, err := h.svc.PublishCommunityCanvas(
		c.Request.Context(),
		actor.UserID,
		actor.Phone,
		actor.Nickname,
		service.PublishCommunityCanvasInput{
			SourceProjectID: req.SourceProjectID,
			Title:           req.Title,
			Summary:         req.Summary,
			Category:        req.Category,
			AspectRatio:     req.AspectRatio,
			CoverURL:        req.CoverURL,
			Visibility:      req.Visibility,
			CanvasSnapshot:  req.CanvasSnapshot,
		},
	)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, published)
}

func (h *Handler) DeleteCommunityCanvas(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	id := c.Param("id")
	if err := h.svc.DeleteCommunityCanvas(c.Request.Context(), id, actor.UserID, actor.Phone, actor.Allows("content:write")); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.DeleteResponse{Deleted: true, ID: id})
}

func (h *Handler) ToggleCommunityLike(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	liked, count, err := h.svc.ToggleCommunityLike(c.Request.Context(), c.Param("id"), actor.UserID, actor.Phone)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.ToggleLikeResponse{Liked: liked, LikeCount: count})
}

func (h *Handler) RecordCommunityRemix(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	item, err := h.svc.RecordCommunityRemix(c.Request.Context(), c.Param("id"), actor.UserID, actor.Phone)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) AddCommunityComment(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	var req dto.AddCommunityCommentRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	created, err := h.svc.AddCommunityComment(
		c.Request.Context(),
		c.Param("id"),
		actor.UserID,
		actor.Phone,
		actor.Nickname,
		req.Content,
		req.ParentID,
	)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, created)
}

func (h *Handler) DeleteCommunityComment(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	commentID := c.Param("commentId")
	if err := h.svc.DeleteCommunityComment(c.Request.Context(), c.Param("id"), commentID, actor.UserID, actor.Phone, actor.Allows("content:write")); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.DeleteResponse{Deleted: true, CommentID: commentID})
}

// ---------------- Admin Operations ----------------

func (h *Handler) AdminListPrompts(c *gin.Context) {
	list, err := h.svc.ListPrompts(c.Request.Context(), response.Locale(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminUpsertPrompt(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpsertPromptRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	isPublished := true
	if req.IsPublished != nil {
		isPublished = *req.IsPublished
	} else if req.IsActive != nil {
		isPublished = *req.IsActive
	}
	promptBody := strings.TrimSpace(req.Prompt)
	if promptBody == "" {
		promptBody = strings.TrimSpace(req.PromptText)
	}
	saved, err := h.svc.UpsertPrompt(c.Request.Context(), service.PromptTemplate{
		ID:          req.ID,
		Category:    req.Category,
		Title:       req.Title,
		TitleI18n:   req.TitleI18n,
		Prompt:      promptBody,
		MediaType:   req.MediaType,
		Tags:        req.Tags,
		IsPublished: isPublished,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "upsert_prompt", "prompt_template", saved.ID, c.ClientIP(), map[string]any{"title": saved.Title})
	}
	response.OK(c, saved)
}

func (h *Handler) AdminDeletePrompt(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeletePrompt(c.Request.Context(), id); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_prompt", "prompt_template", id, c.ClientIP(), nil)
	}
	response.OK(c, dto.DeleteResponse{Deleted: true, ID: id})
}

func (h *Handler) AdminListPromptSources(c *gin.Context) {
	list, err := h.svc.ListPromptSources(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminUpsertPromptSource(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpsertPromptSourceRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	isEnabled := true
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	} else if req.IsActive != nil {
		isEnabled = *req.IsActive
	}
	srcURL := strings.TrimSpace(req.URL)
	if srcURL == "" {
		srcURL = strings.TrimSpace(req.SourceURL)
	}
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = strings.TrimSpace(req.DefaultCategory)
	}
	saved, err := h.svc.UpsertPromptSource(c.Request.Context(), service.PromptSource{
		ID:        req.ID,
		Name:      req.Name,
		URL:       srcURL,
		Homepage:  req.Homepage,
		Category:  cat,
		IsEnabled: isEnabled,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "upsert_prompt_source", "prompt_source", saved.ID, c.ClientIP(), map[string]any{"name": saved.Name})
	}
	response.OK(c, saved)
}

func (h *Handler) AdminDeletePromptSource(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeletePromptSource(c.Request.Context(), id); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_prompt_source", "prompt_source", id, c.ClientIP(), nil)
	}
	response.OK(c, dto.DeleteResponse{Deleted: true, ID: id})
}

func (h *Handler) AdminSyncPromptSource(c *gin.Context) {
	synced, err := h.svc.SyncPromptSource(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, synced)
}

func (h *Handler) AdminListModeration(c *gin.Context) {
	list, err := h.svc.ListModerationRecords(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	uidFilter := strings.ToLower(strings.TrimSpace(c.Query("user_id")))
	decFilter := strings.ToLower(strings.TrimSpace(c.Query("decision")))
	if uidFilter != "" || decFilter != "" {
		filtered := make([]service.ModerationRecord, 0, len(list))
		for _, r := range list {
			if uidFilter != "" && !strings.Contains(strings.ToLower(r.UserID), uidFilter) && !strings.Contains(strings.ToLower(r.UserPhone), uidFilter) {
				continue
			}
			if decFilter != "" {
				rd := strings.ToLower(r.Decision)
				if rd != decFilter && !(decFilter == "block" && rd == "blocked") && !(decFilter == "blocked" && rd == "block") {
					continue
				}
			}
			filtered = append(filtered, r)
		}
		list = filtered
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminReviewModeration(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.ReviewModerationRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	reviewerID := strings.TrimSpace(actor.UserID)
	if reviewerID == "" {
		reviewerID = strings.TrimSpace(actor.Phone)
	}
	reviewNote := strings.TrimSpace(req.ReviewNote)
	if reviewNote == "" {
		reviewNote = strings.TrimSpace(req.Note)
	}
	rec, err := h.svc.ReviewModerationRecord(c.Request.Context(), c.Param("id"), req.Decision, reviewerID, reviewNote)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "review_moderation_record", "moderation_record", rec.ID, c.ClientIP(), map[string]any{
			"decision":    rec.Decision,
			"review_note": rec.ReviewNote,
		})
	}
	response.OK(c, rec)
}

func (h *Handler) AdminDeleteModeration(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteModerationRecord(c.Request.Context(), id); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_moderation_record", "moderation_record", id, c.ClientIP(), nil)
	}
	response.OK(c, dto.DeleteResponse{Deleted: true, ID: id})
}

func (h *Handler) AdminListAnnouncements(c *gin.Context) {
	list, err := h.svc.ListAnnouncements(c.Request.Context(), response.Locale(c), false)
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminUpsertAnnouncement(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpsertAnnouncementRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	ann := service.Announcement{
		ID:           req.ID,
		Title:        req.Title,
		TitleI18n:    req.TitleI18n,
		Content:      req.Content,
		ContentI18n:  req.ContentI18n,
		Level:        req.Level,
		TargetClient: req.TargetClient,
		IsActive:     isActive,
		EndsAt:       req.EndsAt,
	}
	if req.StartsAt != nil {
		ann.StartsAt = *req.StartsAt
	}
	saved, err := h.svc.UpsertAnnouncement(c.Request.Context(), ann)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "upsert_announcement", "announcement", saved.ID, c.ClientIP(), map[string]any{"title": saved.Title})
	}
	response.OK(c, saved)
}

func (h *Handler) AdminDeleteAnnouncement(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteAnnouncement(c.Request.Context(), id); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_announcement", "announcement", id, c.ClientIP(), nil)
	}
	response.OK(c, dto.DeleteResponse{Deleted: true, ID: id})
}

func (h *Handler) AdminListCommunityCanvases(c *gin.Context) {
	kw := c.Query("q")
	if kw == "" {
		kw = c.Query("keyword")
	}
	list, err := h.svc.ListCommunityCanvases(c.Request.Context(), service.CommunityListFilter{
		Sort:       c.DefaultQuery("sort", "latest"),
		Category:   c.Query("category"),
		Keyword:    kw,
		AdminView:  true,
		StatusOnly: c.Query("status"),
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	if feat := strings.TrimSpace(c.Query("is_featured")); feat == "true" || feat == "false" {
		want := feat == "true"
		filtered := make([]service.CommunityCanvas, 0, len(list))
		for _, it := range list {
			if it.IsFeatured == want {
				filtered = append(filtered, it)
			}
		}
		list = filtered
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminModerateCommunityCanvas(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.AdminModerateCanvasRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	updated, err := h.svc.AdminModerateCommunityCanvas(c.Request.Context(), c.Param("id"), req.IsFeatured, req.Status)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "moderate_community_canvas", "community_canvas", updated.ID, c.ClientIP(), map[string]any{
			"is_featured": updated.IsFeatured,
			"status":      updated.Status,
		})
	}
	response.OK(c, updated)
}

func (h *Handler) AdminDeleteCommunityCanvas(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteCommunityCanvas(c.Request.Context(), id, actor.UserID, actor.Phone, true); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_community_canvas", "community_canvas", id, c.ClientIP(), nil)
	}
	response.OK(c, dto.DeleteResponse{Deleted: true, ID: id})
}

func (h *Handler) AdminListCommunityComments(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	comments, err := h.svc.ListCommunityComments(c.Request.Context(), c.Param("id"), actor.UserID, actor.Phone, true)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, comments)
}

func (h *Handler) AdminDeleteCommunityComment(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	canvasID := c.Param("id")
	commentID := c.Param("commentId")
	if err := h.svc.DeleteCommunityComment(c.Request.Context(), canvasID, commentID, actor.UserID, actor.Phone, true); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_community_comment", "community_comment", commentID, c.ClientIP(), map[string]any{"canvas_id": canvasID})
	}
	response.OK(c, dto.DeleteResponse{Deleted: true, CommentID: commentID})
}
