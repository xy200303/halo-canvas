package bootstrap

import (
	"context"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/database"
	"halo-canvas/internal/infrastructure/mailer"
	"halo-canvas/internal/infrastructure/payment"
	"halo-canvas/internal/infrastructure/redisstore"
	"halo-canvas/internal/infrastructure/sms"
	"halo-canvas/internal/infrastructure/storage"
	"halo-canvas/internal/middleware"
	billingcontroller "halo-canvas/internal/module/billing/controller"
	billingmodel "halo-canvas/internal/module/billing/model"
	billingservice "halo-canvas/internal/module/billing/service"
	billingworker "halo-canvas/internal/module/billing/worker"
	contentclient "halo-canvas/internal/module/content/client"
	contentcontroller "halo-canvas/internal/module/content/controller"
	contentmodel "halo-canvas/internal/module/content/model"
	contentservice "halo-canvas/internal/module/content/service"
	filecontroller "halo-canvas/internal/module/file/controller"
	filemodel "halo-canvas/internal/module/file/model"
	fileservice "halo-canvas/internal/module/file/service"
	gatewayclient "halo-canvas/internal/module/gateway/client"
	gatewaycontroller "halo-canvas/internal/module/gateway/controller"
	gatewaymodel "halo-canvas/internal/module/gateway/model"
	gatewayservice "halo-canvas/internal/module/gateway/service"
	gatewayworker "halo-canvas/internal/module/gateway/worker"
	iamclient "halo-canvas/internal/module/iam/client"
	iamcontroller "halo-canvas/internal/module/iam/controller"
	iammodel "halo-canvas/internal/module/iam/model"
	iamservice "halo-canvas/internal/module/iam/service"
	synccontroller "halo-canvas/internal/module/sync/controller"
	syncmodel "halo-canvas/internal/module/sync/model"
	syncservice "halo-canvas/internal/module/sync/service"
	systemclient "halo-canvas/internal/module/system/client"
	systemcontroller "halo-canvas/internal/module/system/controller"
	systemmodel "halo-canvas/internal/module/system/model"
	systemservice "halo-canvas/internal/module/system/service"
	"halo-canvas/internal/router"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/opregistry"
	"halo-canvas/internal/shared/ratelimit"
)

type App struct {
	Cfg       config.Config
	DB        *database.Store
	Redis     *redisstore.Client
	Engine    *gin.Engine
	Access    *middleware.Access
	IAM       *iamservice.Service
	Billing   *billingservice.Service
	Gateway   *gatewayservice.Service
	Content   *contentservice.Service
	File      *fileservice.Service
	Sync      *syncservice.Service
	System    *systemservice.Service
	stopFunc  context.CancelFunc
	closeOnce sync.Once
}

func (a *App) Close() {
	if a == nil {
		return
	}
	a.closeOnce.Do(func() {
		if a.stopFunc != nil {
			a.stopFunc()
		}
		if a.Redis != nil {
			_ = a.Redis.Close()
		}
		if a.DB != nil {
			_ = a.DB.Close()
		}
	})
}

// Wire 统一完成基础设施与七大业务域（system / iam / file / billing / content / gateway / sync）按域 MVC 装配。
func Wire(ctx context.Context, cfg config.Config, dbStore *database.Store) (*App, error) {
	if dbStore == nil {
		dbStore = database.NewMemory()
	}
	vault, err := crypto.NewAESVaultFromHex(cfg.MasterAESKeyHex)
	if err != nil {
		return nil, err
	}

	storageReg := storage.NewRegistry(cfg.AppBaseURL, cfg.Upload, cfg.COS, cfg.OSS)
	smsSender := sms.NewSender(cfg.SMS)
	paymentReg := payment.NewRegistry(cfg.WeChatPay, cfg.Alipay, cfg.ZPay)
	mailSender := mailer.NewSender(cfg.SMTP)

	var redisCli *redisstore.Client
	if candidate := redisstore.New(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB); candidate != nil && candidate.Ping() == nil {
		redisCli = candidate
	}

	redeemLim := ratelimit.New(10, time.Minute)
	smsLim := ratelimit.New(5, time.Minute)
	authLim := ratelimit.New(20, time.Minute)
	if redisCli != nil {
		redeemLim.AttachRedis(redisCli)
		smsLim.AttachRedis(redisCli)
		authLim.AttachRedis(redisCli)
	}

	// 1. system 域（提供全局配置读取与审计写入契约）
	systemRepo := systemmodel.New(dbStore)
	pluginClient := systemclient.NewPluginRegistryClient()
	systemSvc := systemservice.New(systemRepo, pluginClient, cfg.Upload.Mode, nil, nil, nil, nil)

	// 2. iam 域（UUIDv7 用户身份 + Casbin 单点 RBAC 目录）
	iamRepo := iammodel.New(dbStore)
	wxClient := iamclient.NewWeChatClient()
	iamSvc := iamservice.New(cfg, iamRepo, smsSender, redisCli, wxClient, nil, systemSvc)

	// 3. file 域（多驱动对象存储与 HMAC 签名预览链接）
	fileRepo := filemodel.New(dbStore)
	fileSvc := fileservice.New(fileRepo, storageReg, cfg.Upload.LinkSecret, iamSvc)

	// 4. billing 域（单钱包链式账本 + 三阶段计量与两步结算队列 + 会员权益与真实支付）
	billingStore := billingmodel.NewStore(dbStore)
	billingSvc, err := billingservice.New(billingservice.Deps{
		Store:    billingStore,
		Cfg:      cfg,
		Payments: paymentReg,
		Mailer:   mailSender,
		Files:    fileSvc,
		Users:    iamSvc,
		Settings: systemSvc,
		Audit:    systemSvc,
	})
	if err != nil {
		return nil, err
	}

	// 5. content 域（社区广场、提示词库、公告与内容安全审查）
	contentRepo := contentmodel.New(dbStore)
	modClient := contentclient.NewModerationClient(cfg.Moderation.APIURL, cfg.Moderation.APIKey)
	promptSourceClient := contentclient.NewPromptSourceClient()
	contentSvc := contentservice.New(contentRepo, modClient, promptSourceClient, iamSvc)

	// 6. gateway 域（多模态原生透传模型网关 + 分层倍率与锁价同步引擎）
	gatewayStore := gatewaymodel.NewStore(dbStore, vault)
	quotesClient := gatewayclient.NewQuotesClient()
	gatewaySvc, err := gatewayservice.New(gatewayservice.Deps{
		Store:    gatewayStore,
		Quotes:   quotesClient,
		Vault:    vault,
		Cfg:      cfg,
		Billing:  billingSvc,
		Safety:   contentSvc,
		Files:    fileSvc,
		Users:    iamSvc,
		Settings: systemSvc,
		Audit:    systemSvc,
	})
	if err != nil {
		return nil, err
	}

	// 7. sync 域（轻量画布拓扑云备份）
	syncRepo := syncmodel.New(dbStore)
	syncSvc := syncservice.New(syncRepo, storageReg, billingSvc, systemSvc)

	// 绑定跨领域只读聚合契约与种子账号初始钱包
	iamSvc.BindExternal(billingSvc, systemSvc)
	iamSvc.BindFiles(fileSvc)
	iamSvc.ProvisionSeedWallets(ctx)
	systemSvc.BindDashboardSources(iamSvc, billingSvc, gatewaySvc, contentSvc)

	// 启动后台异步 worker
	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	billingworker.Start(workerCtx, billingSvc, 30*time.Second)
	gatewayworker.Start(workerCtx, gatewaySvc, 15*time.Second)
	contentSvc.StartInitialSync()

	// 组装中间件与七大域 HTTP Controller
	access := middleware.NewAccess(cfg.JWTSecret, iamSvc, opregistry.Default)
	iamHandler := iamcontroller.NewHandler(iamSvc, access, systemSvc, systemSvc, smsLim, storageReg, paymentReg)
	iamHandler.AttachAuthLimiter(authLim)
	billingHandler := billingcontroller.NewHandler(billingSvc, systemSvc, redeemLim)
	gatewayHandler := gatewaycontroller.NewHandler(gatewaySvc, billingSvc)
	contentHandler := contentcontroller.NewHandler(contentSvc, access, systemSvc)
	fileHandler := filecontroller.NewHandler(fileSvc, access, systemSvc, cfg.AppBaseURL, cfg.Upload.MaxFileSize)
	syncHandler := synccontroller.NewHandler(syncSvc, access)
	systemHandler := systemcontroller.NewHandler(systemSvc, access, func(rCtx context.Context, locale string) (any, error) {
		return contentSvc.ListAnnouncements(rCtx, locale, true)
	})

	engine := router.NewEngine(router.Handlers{
		Access:  access,
		IAM:     iamHandler,
		Billing: billingHandler,
		Gateway: gatewayHandler,
		Content: contentHandler,
		File:    fileHandler,
		Sync:    syncHandler,
		System:  systemHandler,
		ReadyStatus: func() gin.H {
			return gin.H{
				"status":                "ready",
				"storage_driver":        storageReg.DefaultDriverName(),
				"cos_configured":        storageReg.HasDriver("cos"),
				"oss_configured":        storageReg.HasDriver("oss"),
				"sms_enabled":           smsSender.Enabled(),
				"wechat_web_configured": cfg.WeChatWeb.Configured(),
				"wechat_app_configured": cfg.WeChatApp.Configured(),
				"postgres_persistent":   dbStore.Enabled(),
				"redis_connected":       redisCli != nil,
				"wechat_pay_configured": paymentReg.WeChatConfigured(),
				"alipay_configured":     paymentReg.AlipayConfigured(),
				"zpay_configured":       paymentReg.ZPayConfigured(),
				"payment_channels":      paymentReg.AvailableChannels(),
				"smtp_configured":       mailSender.Enabled(),
				"moderation_api_active": cfg.Moderation.Configured(),
			}
		},
		TrustedProxies: cfg.TrustedProxies,
		SiteDistPath:   cfg.SiteDistPath,
		SPADistPath:    cfg.SPADistPath,
	})

	return &App{
		Cfg:      cfg,
		DB:       dbStore,
		Redis:    redisCli,
		Engine:   engine,
		Access:   access,
		IAM:      iamSvc,
		Billing:  billingSvc,
		Gateway:  gatewaySvc,
		Content:  contentSvc,
		File:     fileSvc,
		Sync:     syncSvc,
		System:   systemSvc,
		stopFunc: cancelWorkers,
	}, nil
}
