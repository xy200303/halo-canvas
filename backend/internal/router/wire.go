package router

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/middleware"
	"github.com/halocanvas/halo-canvas/backend/internal/module/admin"
	"github.com/halocanvas/halo-canvas/backend/internal/module/billing"
	"github.com/halocanvas/halo-canvas/backend/internal/module/content"
	"github.com/halocanvas/halo-canvas/backend/internal/module/file"
	"github.com/halocanvas/halo-canvas/backend/internal/module/generation"
	"github.com/halocanvas/halo-canvas/backend/internal/module/iam"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	gosync "github.com/halocanvas/halo-canvas/backend/internal/module/sync"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/async"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/ratelimit"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/sms"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
)

type Container struct {
	Cfg           config.Config
	Access        *middleware.Access
	RedeemLimiter *ratelimit.Limiter
	SMSLimiter    *ratelimit.Limiter
	Storage       *storage.Registry
	SMSSender     *sms.Sender
	IAM           iam.Contract
	Billing       billing.Contract
	ModelGW       modelgw.Contract
	Content       content.Contract
	File          file.Contract
	Sync          gosync.Contract
	Generation    generation.Contract
	Admin         admin.Contract
}

func BuildEngine(cfg config.Config) (*gin.Engine, *Container, error) {
	signer, err := crypto.NewEntitlementSignerFromHexSeed(cfg.EntitlementEd25519Hex)
	if err != nil {
		return nil, nil, err
	}
	vault, err := crypto.NewAESVaultFromHex(cfg.MasterAESKeyHex)
	if err != nil {
		return nil, nil, err
	}

	storageReg := storage.NewRegistry(cfg.AppBaseURL, cfg.Upload, cfg.COS, cfg.OSS)
	smsSender := sms.NewSender(cfg.SMS)
	iamSvc := iam.NewService(cfg, smsSender)
	billingSvc := billing.NewService(signer)
	mediaBaseURL := cfg.AppBaseURL + "/api/v1/files"
	modelSvc := modelgw.NewService(vault, mediaBaseURL)
	contentSvc := content.NewService()
	fileSvc := file.NewService(storageReg, cfg.Upload.LinkSecret)
	syncSvc := gosync.NewService(storageReg, cfg.Upload.SignedURLTTL)
	genSvc := generation.NewService(billingSvc, modelSvc, contentSvc)
	adminSvc := admin.NewService(billingSvc, genSvc)

	for _, seededPhone := range []string{strings.TrimSpace(cfg.InitUserPhone), strings.TrimSpace(cfg.AdminPhone)} {
		if iam.IsValidPhone(seededPhone) {
			_, _ = billingSvc.GrantWelcomeBalanceOnce(context.Background(), seededPhone, adminSvc.GetSystemSettings(context.Background()).NewUserWelcomeYuan)
		}
	}
	async.Go("content.initial_prompt_sources_sync", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sources, _ := contentSvc.ListPromptSources(ctx)
		for _, src := range sources {
			if src.IsEnabled {
				_, _ = contentSvc.SyncPromptSource(ctx, src.ID)
			}
		}
	})

	ct := &Container{
		Cfg:           cfg,
		Access:        middleware.NewAccess(cfg.JWTSecret, iamSvc),
		RedeemLimiter: ratelimit.New(10, time.Minute),
		SMSLimiter:    ratelimit.New(5, time.Minute),
		Storage:       storageReg,
		SMSSender:     smsSender,
		IAM:           iamSvc,
		Billing:       billingSvc,
		ModelGW:       modelSvc,
		Content:       contentSvc,
		File:          fileSvc,
		Sync:          syncSvc,
		Generation:    genSvc,
		Admin:         adminSvc,
	}

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), middleware.TraceAndLocale())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "halocanvas-backend"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":                "ready",
			"storage_driver":        storageReg.DefaultDriverName(),
			"cos_configured":        storageReg.HasDriver("cos"),
			"oss_configured":        storageReg.HasDriver("oss"),
			"sms_enabled":           smsSender.Enabled(),
			"wechat_web_configured": cfg.WeChatWeb.Configured(),
			"wechat_app_configured": cfg.WeChatApp.Configured(),
		})
	})

	registerClientRoutes(r, ct)
	registerAdminRoutes(r, ct)

	return r, ct, nil
}
