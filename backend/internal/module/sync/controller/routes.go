package controller

import "github.com/gin-gonic/gin"

func (h *Handler) RegisterAuthed(authed *gin.RouterGroup) {
	authed.PUT("/projects/sync", h.SyncProject)
	authed.GET("/projects", h.ListProjects)
	authed.GET("/projects/:id", h.GetProject)
	authed.DELETE("/projects/:id", h.DeleteProject)
}
