package controller

import (
	"github.com/gin-gonic/gin"
	"halo-canvas/internal/middleware"
	synccontract "halo-canvas/internal/module/sync/contract"
	"halo-canvas/internal/module/sync/dto"
	"halo-canvas/internal/module/sync/service"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/response"
)

type Handler struct {
	svc    *service.Service
	access *middleware.Access
}

func NewHandler(svc *service.Service, access *middleware.Access) *Handler {
	return &Handler{
		svc:    svc,
		access: access,
	}
}

func (h *Handler) SyncProject(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	var req dto.SyncProjectRequest
	if err := bind.JSONWithLimit(c, &req, 27<<20); err != nil {
		response.Fail(c, err)
		return
	}
	saved, err := h.svc.SyncForUser(c.Request.Context(), actor.UserID, synccontract.CloudProjectSnapshot{
		ID:        req.ID,
		Title:     req.Title,
		NodeCount: req.NodeCount,
		Version:   req.Version,
		SizeBytes: req.SizeBytes,
		GraphJSON: req.GraphJSON,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, saved)
}

func (h *Handler) ListProjects(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	list, err := h.svc.ListProjectSnapshots(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

func (h *Handler) GetProject(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	snap, err := h.svc.GetProjectSnapshot(c.Request.Context(), actor.UserID, c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, snap)
}

func (h *Handler) DeleteProject(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	if err := h.svc.DeleteProjectSnapshot(c.Request.Context(), actor.UserID, c.Param("id")); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.DeleteProjectResponse{Deleted: true})
}
