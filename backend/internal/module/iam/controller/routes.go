package controller

import "github.com/gin-gonic/gin"

func (h *Handler) RegisterPublic(v1 *gin.RouterGroup) {
	v1.GET("/auth/public-config", h.GetPublicConfig)
	v1.POST("/auth/bootstrap", h.Bootstrap)
	v1.POST("/auth/login", h.LoginByPassword)
	v1.POST("/auth/register", h.Register)
	v1.POST("/auth/sms/send", h.SendSMS)
	v1.POST("/auth/login/sms", h.LoginBySMS)
	v1.GET("/auth/wechat/qrcode", h.WeChatQRCode)
	v1.GET("/auth/wechat/status", h.WeChatStatus)
	v1.GET("/auth/wechat/callback", h.WeChatCallbackHTML)
	v1.POST("/auth/wechat/callback", h.WeChatCallbackJSON)
	v1.POST("/auth/wechat/bind", h.WeChatBind)
}

func (h *Handler) RegisterSelf(me *gin.RouterGroup) {
	me.POST("/auth/logout", h.Logout)
	me.GET("/me/profile", h.GetMyProfile)
	me.PUT("/me/profile", h.UpdateMyProfile)
	me.PUT("/me/locale", h.UpdateMyLocale)
	me.PUT("/me/password", h.ChangeMyPassword)
	me.POST("/me/phone/code", h.SendMyPhoneChangeCode)
	me.PUT("/me/phone", h.ChangeMyPhone)
}

func (h *Handler) RegisterAuthed(_ *gin.RouterGroup) {
}

func (h *Handler) RegisterAdmin(adm *gin.RouterGroup) {
	adm.POST("/auth/login", h.AdminLogin)
	adm.POST("/auth/logout", h.access.AuthSession(), h.AdminLogout)
	adm.GET("/auth/me", h.access.AuthSession(), h.AdminMe)

	adm.GET("/auth/settings", h.access.Require("system:read"), h.AdminGetAuthSettings)
	adm.PUT("/auth/settings", h.access.Require("system:write"), h.AdminUpdateAuthSettings)

	adm.GET("/users", h.access.Require("system:read"), h.AdminListUsers)
	adm.POST("/users", h.access.Require("system:write"), h.AdminCreateUser)
	adm.DELETE("/users/:id", h.access.Require("system:write"), h.AdminDeleteUser)
	adm.POST("/users/:id/reset-password", h.access.Require("system:write"), h.AdminResetUserPassword)
	adm.POST("/users/:id/adjust-credits", h.access.Require("system:write"), h.AdminAdjustUserCredits)
	adm.PUT("/users/:id/role", h.access.Require("system:write"), h.AdminSetUserRole)
	adm.PATCH("/users/:id/status", h.access.Require("system:write"), h.AdminUpdateUserStatus)

	adm.GET("/admins", h.access.Require("system:read"), h.AdminListAdmins)
	adm.POST("/admins", h.access.Require("system:write"), h.AdminCreateAdmin)

	adm.GET("/permissions", h.access.Require("system:read"), h.AdminListPermissions)
	adm.GET("/roles", h.access.Require("system:read"), h.AdminListRoles)
	adm.POST("/roles", h.access.Require("system:write"), h.AdminUpsertRole)
	adm.PUT("/roles/:code/permissions", h.access.Require("system:write"), h.AdminUpdateRolePermissions)
	adm.DELETE("/roles/:code", h.access.Require("system:write"), h.AdminDeleteRole)
}
