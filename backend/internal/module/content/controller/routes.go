package controller

import "github.com/gin-gonic/gin"

func (h *Handler) RegisterPublic(v1 *gin.RouterGroup) {
	v1.GET("/prompts/feed", h.GetPromptFeed)
	v1.GET("/community/canvases", h.access.OptionalSession(), h.ListCommunityCanvases)
	v1.GET("/community/canvases/:id", h.access.OptionalSession(), h.GetCommunityCanvas)
	v1.GET("/community/canvases/:id/comments", h.access.OptionalSession(), h.ListCommunityComments)
}

func (h *Handler) RegisterAuthed(authed *gin.RouterGroup) {
	authed.POST("/community/canvases", h.PublishCommunityCanvas)
	authed.DELETE("/community/canvases/:id", h.DeleteCommunityCanvas)
	authed.POST("/community/canvases/:id/like", h.ToggleCommunityLike)
	authed.POST("/community/canvases/:id/remix", h.RecordCommunityRemix)
	authed.POST("/community/canvases/:id/comments", h.AddCommunityComment)
	authed.DELETE("/community/canvases/:id/comments/:commentId", h.DeleteCommunityComment)
}

func (h *Handler) RegisterAdmin(adm *gin.RouterGroup) {
	adm.GET("/prompts", h.access.Require("content:read"), h.AdminListPrompts)
	adm.POST("/prompts", h.access.Require("content:write"), h.AdminUpsertPrompt)
	adm.DELETE("/prompts/:id", h.access.Require("content:write"), h.AdminDeletePrompt)

	adm.GET("/prompt-sources", h.access.Require("content:read"), h.AdminListPromptSources)
	adm.POST("/prompt-sources", h.access.Require("content:write"), h.AdminUpsertPromptSource)
	adm.DELETE("/prompt-sources/:id", h.access.Require("content:write"), h.AdminDeletePromptSource)
	adm.POST("/prompt-sources/:id/sync", h.access.Require("content:write"), h.AdminSyncPromptSource)

	adm.GET("/moderation", h.access.Require("content:read"), h.AdminListModeration)
	adm.POST("/moderation/:id/review", h.access.Require("content:write"), h.AdminReviewModeration)
	adm.DELETE("/moderation/:id", h.access.Require("content:write"), h.AdminDeleteModeration)

	adm.GET("/announcements", h.access.Require("content:read"), h.AdminListAnnouncements)
	adm.POST("/announcements", h.access.Require("content:write"), h.AdminUpsertAnnouncement)
	adm.DELETE("/announcements/:id", h.access.Require("content:write"), h.AdminDeleteAnnouncement)

	adm.GET("/community/canvases", h.access.Require("content:read"), h.AdminListCommunityCanvases)
	adm.PATCH("/community/canvases/:id", h.access.Require("content:write"), h.AdminModerateCommunityCanvas)
	adm.DELETE("/community/canvases/:id", h.access.Require("content:write"), h.AdminDeleteCommunityCanvas)
	adm.GET("/community/canvases/:id/comments", h.access.Require("content:read"), h.AdminListCommunityComments)
	adm.DELETE("/community/canvases/:id/comments/:commentId", h.access.Require("content:write"), h.AdminDeleteCommunityComment)
}
