package router

import (
	"context"
	"net/http"
	"os"
	"path"
	"path/filepath"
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
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/mailer"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/payment"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/ratelimit"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/redisx"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/sms"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
	"gorm.io/gorm"
)

type Container struct {
	Cfg           config.Config
	DB            *gorm.DB
	Redis         *redisx.Client
	Access        *middleware.Access
	RedeemLimiter *ratelimit.Limiter
	SMSLimiter    *ratelimit.Limiter
	Storage       *storage.Registry
	SMSSender     *sms.Sender
	Payment       *payment.Registry
	Mailer        *mailer.Sender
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
	return BuildEngineWithDB(cfg, nil)
}

func BuildEngineWithDB(cfg config.Config, db *gorm.DB) (*gin.Engine, *Container, error) {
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
	paymentReg := payment.NewRegistry(cfg.WeChatPay, cfg.Alipay, cfg.ZPay)
	mailSender := mailer.NewSender(cfg.SMTP)
	var redisCli *redisx.Client
	if candidate := redisx.New(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB); candidate != nil && candidate.Ping() == nil {
		redisCli = candidate
	}
	iamSvc := iam.NewService(cfg, smsSender)
	if redisCli != nil {
		iamSvc.AttachRedis(redisCli)
	}
	billingSvc := billing.NewService(signer)
	modelSvc := modelgw.NewService(vault)
	contentSvc := content.NewService()
	if cfg.Moderation.Configured() {
		contentSvc.SetModerationAPI(cfg.Moderation.APIURL, cfg.Moderation.APIKey)
	}
	fileSvc := file.NewService(storageReg, cfg.Upload.LinkSecret)
	syncSvc := gosync.NewService(storageReg)
	genSvc := generation.NewService(billingSvc, modelSvc, contentSvc)
	adminSvc := admin.NewService(billingSvc, genSvc)

	if db != nil {
		for _, attach := range []func(*gorm.DB) error{
			iamSvc.AttachDB,
			billingSvc.AttachDB,
			modelSvc.AttachDB,
			contentSvc.AttachDB,
			fileSvc.AttachDB,
			syncSvc.AttachDB,
			genSvc.AttachDB,
			adminSvc.AttachDB,
		} {
			if err := attach(db); err != nil {
				return nil, nil, err
			}
		}
	}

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
	async.Go("billing.periodic_maintenance_sweeper", func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			releasedTaskIDs, _ := billingSvc.SweepMaintenance(context.Background(), 30*time.Minute)
			if len(releasedTaskIDs) > 0 {
				genSvc.MarkTasksTimedOut(context.Background(), releasedTaskIDs)
			}
		}
	})

	redeemLim := ratelimit.New(10, time.Minute)
	smsLim := ratelimit.New(5, time.Minute)
	if redisCli != nil {
		redeemLim.AttachRedis(redisCli)
		smsLim.AttachRedis(redisCli)
	}

	ct := &Container{
		Cfg:           cfg,
		DB:            db,
		Redis:         redisCli,
		Access:        middleware.NewAccess(cfg.JWTSecret, iamSvc),
		RedeemLimiter: redeemLim,
		SMSLimiter:    smsLim,
		Storage:       storageReg,
		SMSSender:     smsSender,
		Payment:       paymentReg,
		Mailer:        mailSender,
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
			"postgres_persistent":   db != nil,
			"redis_connected":       redisCli != nil,
			"wechat_pay_configured": paymentReg.WeChatConfigured(),
			"alipay_configured":     paymentReg.AlipayConfigured(),
			"zpay_configured":       paymentReg.ZPayConfigured(),
			"payment_channels":      paymentReg.AvailableChannels(),
			"smtp_configured":       mailSender.Enabled(),
			"moderation_api_active": cfg.Moderation.Configured(),
		})
	})

	registerClientRoutes(r, ct)
	registerGatewayRoutes(r, ct)
	registerAdminRoutes(r, ct)
	mountStaticSites(r, cfg.SiteDistPath, cfg.SPADistPath)

	return r, ct, nil
}

func resolveStaticDir(raw string) (absDir string, cleanPrefix string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", false
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", "", false
	}
	indexFile := filepath.Join(abs, "index.html")
	if info, statErr := os.Stat(indexFile); statErr != nil || info.IsDir() {
		return "", "", false
	}
	return abs, abs + string(filepath.Separator), true
}

func mountStaticSites(r *gin.Engine, siteDistDir, spaDistDir string) {
	absSite, sitePrefix, hasSite := resolveStaticDir(siteDistDir)
	absSPA, spaPrefix, hasSPA := resolveStaticDir(spaDistDir)
	if !hasSite && !hasSPA {
		return
	}

	var site404Bytes []byte
	if hasSite {
		if b, err := os.ReadFile(filepath.Join(absSite, "404.html")); err == nil {
			site404Bytes = b
		}
	}

	r.NoRoute(func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			response.Fail(c, errs.NotFound())
			return
		}
		reqPath := c.Request.URL.Path
		if strings.HasPrefix(reqPath, "/api/") ||
			strings.HasPrefix(reqPath, "/admin/api/") ||
			strings.HasPrefix(reqPath, "/gw/") ||
			strings.HasPrefix(reqPath, "/webhooks/") {
			response.Fail(c, errs.NotFound())
			return
		}

		// 1. Operations Admin Console SPA mounted under /console/ (plus legacy /admin & /login convenience redirects)
		if hasSPA {
			if reqPath == "/console" || reqPath == "/admin" || reqPath == "/admin/" {
				c.Redirect(http.StatusFound, "/console/")
				return
			}
			if reqPath == "/login" {
				target := "/console/login"
				if rawQ := c.Request.URL.RawQuery; rawQ != "" {
					target += "?" + rawQ
				}
				c.Redirect(http.StatusFound, target)
				return
			}
			if strings.HasPrefix(reqPath, "/console/") {
				sub := strings.TrimPrefix(reqPath, "/console/")
				cleanSub := strings.TrimPrefix(path.Clean("/"+sub), "/")
				if cleanSub != "" && cleanSub != "." {
					candidate := filepath.Join(absSPA, filepath.FromSlash(cleanSub))
					if strings.HasPrefix(candidate, spaPrefix) {
						if st, sErr := os.Stat(candidate); sErr == nil && !st.IsDir() {
							if strings.HasPrefix(cleanSub, "assets/") {
								c.Header("Cache-Control", "public, max-age=31536000, immutable")
							}
							c.File(candidate)
							return
						}
					}
				}
				c.Header("Cache-Control", "no-cache")
				c.File(filepath.Join(absSPA, "index.html"))
				return
			}
			if !hasSite && reqPath == "/" {
				c.Redirect(http.StatusFound, "/console/")
				return
			}
		}

		// 2. Astro Official Website static build mounted at /
		if hasSite {
			if reqPath == "/" {
				c.Header("Cache-Control", "no-cache")
				c.File(filepath.Join(absSite, "index.html"))
				return
			}
			cleanRel := strings.TrimPrefix(path.Clean("/"+reqPath), "/")
			if cleanRel != "" && cleanRel != "." {
				fsRel := filepath.FromSlash(cleanRel)
				exactCandidate := filepath.Join(absSite, fsRel)
				if strings.HasPrefix(exactCandidate, sitePrefix) {
					if st, sErr := os.Stat(exactCandidate); sErr == nil && !st.IsDir() {
						if strings.HasPrefix(cleanRel, "_astro/") {
							c.Header("Cache-Control", "public, max-age=31536000, immutable")
						}
						c.File(exactCandidate)
						return
					}
					dirIndex := filepath.Join(exactCandidate, "index.html")
					if strings.HasPrefix(dirIndex, sitePrefix) {
						if st, sErr := os.Stat(dirIndex); sErr == nil && !st.IsDir() {
							c.Header("Cache-Control", "no-cache")
							c.File(dirIndex)
							return
						}
					}
					htmlCandidate := exactCandidate + ".html"
					if strings.HasPrefix(htmlCandidate, sitePrefix) {
						if st, sErr := os.Stat(htmlCandidate); sErr == nil && !st.IsDir() {
							c.Header("Cache-Control", "no-cache")
							c.File(htmlCandidate)
							return
						}
					}
				}
			}
			if len(site404Bytes) > 0 {
				c.Header("Cache-Control", "no-cache")
				c.Data(http.StatusNotFound, "text/html; charset=utf-8", site404Bytes)
				return
			}
		}

		response.Fail(c, errs.NotFound())
	})
}
