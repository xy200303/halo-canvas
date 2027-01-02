package controller

import "github.com/gin-gonic/gin"

func (h *Handler) RegisterPublic(v1 *gin.RouterGroup) {
	v1.GET("/app/check-update", h.CheckUpdate)
	v1.GET("/plugins/index.json", h.PluginRegistryIndex)
}

func (h *Handler) RegisterAdmin(adm *gin.RouterGroup) {
	adm.GET("/dashboard/summary", h.access.Require("dashboard:read"), h.GetDashboardSummary)

	adm.GET("/system/settings", h.access.Require("system:read"), h.GetSystemSettings)
	adm.PUT("/system/settings", h.access.Require("system:write"), h.UpdateSystemSettings)
	adm.GET("/settings", h.access.Require("system:read"), h.GetSystemSettings)
	adm.PUT("/settings", h.access.Require("system:write"), h.UpdateSystemSettings)

	adm.GET("/releases", h.access.Require("content:read"), h.ListReleases)
	adm.POST("/releases", h.access.Require("content:write"), h.UpsertRelease)
	adm.DELETE("/releases/:id", h.access.Require("content:write"), h.DeleteRelease)

	adm.GET("/dicts/options", h.access.RequireAdminConsole(), h.GetDictOptions)
	adm.GET("/dicts", h.access.Require("system:read"), h.ListDictTypes)
	adm.POST("/dicts", h.access.Require("system:write"), h.UpsertDictType)
	adm.DELETE("/dicts/:code", h.access.Require("system:write"), h.DeleteDictType)
	adm.GET("/dicts/:code/items", h.access.Require("system:read"), h.ListDictItems)
	adm.POST("/dicts/:code/items", h.access.Require("system:write"), h.UpsertDictItem)
	adm.DELETE("/dicts/:code/items/:itemId", h.access.Require("system:write"), h.DeleteDictItem)

	adm.GET("/audit-logs", h.access.Require("system:read"), h.ListAuditLogs)
}
