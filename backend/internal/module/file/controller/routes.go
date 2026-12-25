package controller

import "github.com/gin-gonic/gin"

func (h *Handler) RegisterPublic(v1 *gin.RouterGroup) {
	v1.PUT("/files/object", h.PutLocalObject)
	v1.GET("/files/object", h.GetLocalObject)
	v1.GET("/files/:fileId", h.GetSignedFile)
}

func (h *Handler) RegisterAuthed(authed *gin.RouterGroup) {
	authed.GET("/me/files/tree", h.GetMyFileTree)
	authed.GET("/me/files", h.ListMyFiles)
	authed.POST("/files/upload", h.UploadFile)
	authed.DELETE("/me/files/:fileId", h.DeleteMyFile)
}

func (h *Handler) RegisterAdmin(adm *gin.RouterGroup) {
	adm.GET("/files/tree", h.access.Require("system:read"), h.AdminGetFileTree)
	adm.GET("/files", h.access.Require("system:read"), h.AdminListFiles)
	adm.DELETE("/files/:fileId", h.access.Require("system:write"), h.AdminDeleteFile)
}
