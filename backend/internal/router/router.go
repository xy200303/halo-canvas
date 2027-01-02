package router

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/middleware"
	billingcontroller "halo-canvas/internal/module/billing/controller"
	contentcontroller "halo-canvas/internal/module/content/controller"
	filecontroller "halo-canvas/internal/module/file/controller"
	gatewaycontroller "halo-canvas/internal/module/gateway/controller"
	iamcontroller "halo-canvas/internal/module/iam/controller"
	synccontroller "halo-canvas/internal/module/sync/controller"
	systemcontroller "halo-canvas/internal/module/system/controller"
)

type Handlers struct {
	Access         *middleware.Access
	IAM            *iamcontroller.Handler
	Billing        *billingcontroller.Handler
	Gateway        *gatewaycontroller.Handler
	Content        *contentcontroller.Handler
	File           *filecontroller.Handler
	Sync           *synccontroller.Handler
	System         *systemcontroller.Handler
	ReadyStatus    func() gin.H
	TrustedProxies []string
	SiteDistPath   string
	SPADistPath    string
}

// NewEngine 统一挂载健康探针、七大业务域 HTTP 控制器与双站点静态产物（官网 / + 运营后台 /console/）。
func NewEngine(h Handlers) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	trusted := h.TrustedProxies
	if len(trusted) == 0 {
		trusted = []string{"127.0.0.1", "::1"}
	}
	_ = r.SetTrustedProxies(trusted)
	r.Use(gin.Recovery(), middleware.TraceAndLocale())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "halocanvas-backend"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		if h.ReadyStatus != nil {
			c.JSON(http.StatusOK, h.ReadyStatus())
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	v1 := r.Group("/api/v1")
	selfAuthed := v1.Group("", h.Access.AuthSession())
	authed := v1.Group("", h.Access.Require("client:workspace"))
	adm := r.Group("/admin/api/v1")

	if h.IAM != nil {
		h.IAM.RegisterPublic(v1)
		h.IAM.RegisterSelf(selfAuthed)
		h.IAM.RegisterAuthed(authed)
		h.IAM.RegisterAdmin(adm)
	}
	if h.Billing != nil {
		h.Billing.RegisterRoutes(r, h.Access)
	}
	if h.Gateway != nil {
		h.Gateway.RegisterRoutes(r, h.Access)
	}
	if h.Content != nil {
		h.Content.RegisterPublic(v1)
		h.Content.RegisterAuthed(authed)
		h.Content.RegisterAdmin(adm)
	}
	if h.File != nil {
		h.File.RegisterPublic(v1)
		h.File.RegisterAuthed(authed)
		h.File.RegisterAdmin(adm)
	}
	if h.Sync != nil {
		h.Sync.RegisterAuthed(authed)
	}
	if h.System != nil {
		h.System.RegisterPublic(v1)
		h.System.RegisterAdmin(adm)
	}

	MountStaticSites(r, h.SiteDistPath, h.SPADistPath)
	return r
}
