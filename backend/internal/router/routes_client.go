package router

import (
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/middleware"
	"github.com/halocanvas/halo-canvas/backend/internal/module/content"
	"github.com/halocanvas/halo-canvas/backend/internal/module/file"
	"github.com/halocanvas/halo-canvas/backend/internal/module/iam"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	gosync "github.com/halocanvas/halo-canvas/backend/internal/module/sync"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
)

func resolveRequestBaseURL(c *gin.Context, fallback string) string {
	if c != nil && c.Request != nil && strings.TrimSpace(c.Request.Host) != "" {
		proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
		if idx := strings.IndexByte(proto, ','); idx > 0 {
			proto = strings.TrimSpace(proto[:idx])
		}
		if proto == "" {
			if c.Request.TLS != nil {
				proto = "https"
			} else {
				proto = "http"
			}
		}
		return proto + "://" + strings.TrimSpace(c.Request.Host)
	}
	return strings.TrimRight(fallback, "/")
}

func rewriteLocalStorageOrigin(rawURL, baseOrigin string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Path == "" {
		return rawURL
	}
	q := ""
	if parsed.RawQuery != "" {
		q = "?" + parsed.RawQuery
	}
	return strings.TrimRight(baseOrigin, "/") + parsed.Path + q
}

func registerClientRoutes(r *gin.Engine, ct *Container) {
	v1 := r.Group("/api/v1")

	// ---- Public Authentication & Bootstrap Endpoints (Phone Primary Key + SMS + WeChat) ----

	v1.GET("/auth/public-config", func(c *gin.Context) {
		pub := ct.IAM.GetPublicAuthConfig(c.Request.Context())
		sys := ct.Admin.GetSystemSettings(c.Request.Context())
		response.OK(c, gin.H{
			"register_enabled":      pub.RegisterEnabled,
			"sms_login_enabled":     pub.SMSLoginEnabled,
			"wechat_login_enabled":  pub.WeChatLoginEnabled,
			"wechat_web_configured": pub.WeChatWebConfigured,
			"wechat_app_configured": pub.WeChatAppConfigured,
			"wechat_app_id":         pub.WeChatAppID,
			"wechat_redirect_uri":   pub.WeChatRedirectURI,
			"admin_initialized":     pub.AdminInitialized,
			"storage_driver":        ct.Storage.DefaultDriverName(),
			"docs_url":              sys.DocsURL,
			"support_contact":       sys.SupportContact,
			"billing_display_mode":  sys.BillingDisplayMode,
			"credits_per_yuan":      sys.CreditsPerYuan.String(),
		})
	})

	v1.POST("/auth/bootstrap", func(c *gin.Context) {
		var in iam.BootstrapInput
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		res, err := ct.IAM.BootstrapAccounts(c.Request.Context(), in)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, res)
	})

	v1.POST("/auth/login", func(c *gin.Context) {
		var body struct {
			Phone    string `json:"phone"`
			Account  string `json:"account"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		phone := strings.TrimSpace(body.Phone)
		if phone == "" {
			phone = strings.TrimSpace(body.Account)
		}
		res, err := ct.IAM.LoginByPassword(c.Request.Context(), phone, body.Password, response.Locale(c))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, res)
	})

	v1.POST("/auth/register", func(c *gin.Context) {
		var in iam.RegisterInput
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		if in.Locale == "" {
			in.Locale = response.Locale(c)
		}
		res, err := ct.IAM.RegisterByPhone(c.Request.Context(), in)
		if err != nil {
			response.Fail(c, err)
			return
		}
		grantWelcomeIfNewUser(c.Request.Context(), ct, res)
		response.OK(c, res)
	})

	v1.POST("/auth/sms/send", func(c *gin.Context) {
		if !ct.SMSLimiter.Allow("sms_ip:"+c.ClientIP(), time.Now()) {
			response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
			return
		}
		var body struct {
			Phone string `json:"phone"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		cooldown, err := ct.IAM.SendSMSCode(c.Request.Context(), body.Phone)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, gin.H{"cooldown_seconds": cooldown})
	})

	v1.POST("/auth/login/sms", func(c *gin.Context) {
		var body struct {
			Phone string `json:"phone"`
			Code  string `json:"code"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		res, err := ct.IAM.LoginBySMS(c.Request.Context(), body.Phone, body.Code, response.Locale(c))
		if err != nil {
			response.Fail(c, err)
			return
		}
		grantWelcomeIfNewUser(c.Request.Context(), ct, res)
		response.OK(c, res)
	})

	v1.GET("/auth/wechat/qrcode", func(c *gin.Context) {
		qr, err := ct.IAM.BuildWeChatQRCode(c.Request.Context(), c.Query("redirect_uri"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, qr)
	})

	v1.GET("/auth/wechat/status", func(c *gin.Context) {
		st, err := ct.IAM.CheckWeChatScanStatus(c.Request.Context(), c.Query("state"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		if st != nil && st.Result != nil && st.Result.Login != nil {
			grantWelcomeIfNewUser(c.Request.Context(), ct, st.Result.Login)
		}
		response.OK(c, st)
	})

	v1.GET("/auth/wechat/callback", func(c *gin.Context) {
		_, err := ct.IAM.HandleWeChatCallback(
			c.Request.Context(),
			c.Query("code"),
			c.Query("state"),
			"web",
			response.Locale(c),
		)
		c.Header("Content-Type", "text/html; charset=utf-8")
		if err != nil {
			c.String(http.StatusBadRequest, `<!doctype html><html><body style="margin:0;display:grid;place-items:center;height:100vh;font:13px system-ui;color:#ef4444;background:#fff">授权已过期，请刷新二维码</body></html>`)
			return
		}
		c.String(http.StatusOK, `<!doctype html><html><body style="margin:0;display:grid;place-items:center;height:100vh;font:13px system-ui;color:#16a34a;background:#fff">微信扫码确认成功，正在进入哈喽画布…</body></html>`)
	})

	v1.POST("/auth/wechat/dev-simulate", func(c *gin.Context) {
		var body struct {
			State string `json:"state"`
			Mode  string `json:"mode"` // "bound" | "unbound"
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		res, err := ct.IAM.SimulateWeChatScanDev(c.Request.Context(), body.State, body.Mode, response.Locale(c))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, res)
	})

	v1.POST("/auth/wechat/callback", func(c *gin.Context) {
		var body struct {
			Code      string `json:"code"`
			State     string `json:"state"`
			LoginType string `json:"login_type"` // web | app
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		res, err := ct.IAM.HandleWeChatCallback(c.Request.Context(), body.Code, body.State, body.LoginType, response.Locale(c))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, res)
	})

	v1.POST("/auth/wechat/bind", func(c *gin.Context) {
		var in iam.WeChatBindInput
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		if in.Locale == "" {
			in.Locale = response.Locale(c)
		}
		res, err := ct.IAM.BindWeChatPhone(c.Request.Context(), in)
		if err != nil {
			response.Fail(c, err)
			return
		}
		grantWelcomeIfNewUser(c.Request.Context(), ct, res)
		response.OK(c, res)
	})

	// ---- Local HMAC-Signed Object Storage Entry (UPLOAD_MODE=local fallback) ----

	v1.PUT("/files/object", func(c *gin.Context) {
		key := c.Query("key")
		ctHeader := c.Query("ct")
		exp, _ := strconv.ParseInt(c.Query("exp"), 10, 64)
		sig := c.Query("sig")
		if !ct.Storage.VerifyLocalLink(http.MethodPut, key, ctHeader, exp, sig, time.Now()) {
			response.Fail(c, errs.Forbidden(errs.CodeForbidden))
			return
		}
		localDrv, err := ct.Storage.For("local")
		if err != nil {
			response.Fail(c, errs.New(errs.CodeInternal, http.StatusInternalServerError, nil))
			return
		}
		maxSize := ct.Cfg.Upload.MaxFileSize
		if maxSize <= 0 {
			maxSize = 100 << 20
		}
		if err := localDrv.Put(key, ctHeader, io.LimitReader(c.Request.Body, maxSize)); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		response.OK(c, gin.H{"object_key": key})
	})

	v1.GET("/files/object", func(c *gin.Context) {
		key := c.Query("key")
		exp, _ := strconv.ParseInt(c.Query("exp"), 10, 64)
		sig := c.Query("sig")
		if !ct.Storage.VerifyLocalLink(http.MethodGet, key, "", exp, sig, time.Now()) {
			response.Fail(c, errs.Forbidden(errs.CodeForbidden))
			return
		}
		localDrv, err := ct.Storage.For("local")
		if err != nil {
			response.Fail(c, errs.NotFound())
			return
		}
		data, err := localDrv.Read(key)
		if err != nil {
			response.Fail(c, errs.NotFound())
			return
		}
		contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(key)))
		if contentType == "" {
			contentType = http.DetectContentType(data)
		}
		c.Data(http.StatusOK, contentType, data)
	})

	v1.GET("/files/demo-asset/:name", serveOfficialDemoMedia)

	// Unified File Layer HMAC-Signed Preview/Download (DB stores only file_id; JWT never enters URL)
	v1.GET("/files/:fileId", func(c *gin.Context) {
		fileID := c.Param("fileId")
		if !ct.File.VerifySignedAccess(fileID, c.Query("exp"), c.Query("sig")) {
			response.Fail(c, errs.Forbidden(errs.CodeForbidden))
			return
		}
		meta, raw, redirectURL, err := ct.File.ReadFileContent(c.Request.Context(), fileID)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if redirectURL != "" {
			c.Redirect(http.StatusFound, redirectURL)
			return
		}
		c.Data(http.StatusOK, meta.ContentType, raw)
	})

	v1.GET("/app/check-update", func(c *gin.Context) {
		anns, _ := ct.Content.ListAnnouncements(c.Request.Context(), response.Locale(c), true)
		rels, _ := ct.Content.ListReleases(c.Request.Context())
		plat := strings.ToLower(strings.TrimSpace(c.Query("platform")))
		if plat != "" && len(rels) > 0 {
			matched := make([]content.AppRelease, 0, len(rels))
			for _, r := range rels {
				rp := strings.ToLower(strings.TrimSpace(r.Platform))
				if rp == plat || rp == "all" || rp == "" {
					matched = append(matched, r)
				}
			}
			if len(matched) > 0 {
				rels = matched
			}
		}
		response.OK(c, gin.H{"announcements": anns, "releases": rels})
	})

	v1.GET("/plugins/index.json", func(c *gin.Context) {
		handlePluginRegistryIndex(c, ct)
	})

	v1.GET("/billing/catalog", func(c *gin.Context) {
		plans, packs, err := ct.Billing.ListCatalog(c.Request.Context(), response.Locale(c), false)
		if err != nil {
			response.Fail(c, err)
			return
		}
		sys := ct.Admin.GetSystemSettings(c.Request.Context())
		response.OK(c, gin.H{
			"plans":                plans,
			"credit_packs":         packs,
			"billing_display_mode": sys.BillingDisplayMode,
			"credits_per_yuan":     sys.CreditsPerYuan.String(),
		})
	})

	v1.GET("/prompts", func(c *gin.Context) {
		list, err := ct.Content.SearchPrompts(c.Request.Context(), response.Locale(c), c.Query("category"), c.Query("q"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, list)
	})

	// ---- Authenticated User Routes (Keyed by Phone Primary Key & Casbin `client:workspace`) ----

	authed := v1.Group("", ct.Access.Require("client:workspace"))

	authed.POST("/me/entitlement", func(c *gin.Context) {
		var body struct {
			DeviceFingerprint string `json:"device_fingerprint"`
			DeviceName        string `json:"device_name"`
			Platform          string `json:"platform"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		bundle, err := ct.Billing.IssueEntitlement(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), body.DeviceFingerprint, body.DeviceName, body.Platform)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, bundle)
	})

	authed.POST("/me/claim-trial", func(c *gin.Context) {
		var body struct {
			DeviceFingerprint string `json:"device_fingerprint"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		sub, err := ct.Billing.ClaimDeviceTrial(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), body.DeviceFingerprint, c.ClientIP())
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, sub)
	})

	authed.GET("/me/devices", func(c *gin.Context) {
		devs, err := ct.Billing.ListDevices(c.Request.Context(), c.GetString(middleware.CtxKeyUserID))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, devs)
	})

	authed.POST("/me/devices/rebind", func(c *gin.Context) {
		var body struct {
			OldDeviceFingerprint string `json:"old_device_fingerprint"`
			NewDeviceFingerprint string `json:"new_device_fingerprint"`
			NewDeviceName        string `json:"new_device_name"`
			Platform             string `json:"platform"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		bundle, err := ct.Billing.RebindDevice(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), body.OldDeviceFingerprint, body.NewDeviceFingerprint, body.NewDeviceName, body.Platform)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, bundle)
	})

	authed.POST("/billing/upgrade-quote", func(c *gin.Context) {
		var body struct {
			TargetPlanCode string `json:"target_plan_code"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		quote, err := ct.Billing.QuoteUpgrade(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), body.TargetPlanCode)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, quote)
	})

	authed.POST("/billing/orders", func(c *gin.Context) {
		var body struct {
			OrderType  string `json:"order_type"`
			TargetCode string `json:"target_code"`
			TosVersion string `json:"tos_version"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		ord, err := ct.Billing.CreateOrder(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), body.OrderType, body.TargetCode, body.TosVersion)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, ord)
	})

	authed.POST("/billing/orders/:orderNo/cancel", func(c *gin.Context) {
		if err := ct.Billing.CancelPendingOrder(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), c.Param("orderNo")); err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, gin.H{"cancelled": true})
	})

	authed.POST("/billing/orders/:orderNo/mock-pay", func(c *gin.Context) {
		ord, err := ct.Billing.ConfirmOrderPaid(c.Request.Context(), c.Param("orderNo"), "wechat_native", "mock_tx")
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, ord)
	})

	authed.POST("/billing/redeem", func(c *gin.Context) {
		userPhone := c.GetString(middleware.CtxKeyUserID)
		if !ct.RedeemLimiter.Allow("redeem:"+userPhone+":"+c.ClientIP(), time.Now()) {
			response.Fail(c, errs.New(errs.CodeRateLimited, 429, nil))
			return
		}
		var body struct {
			Code string `json:"code"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		res, err := ct.Billing.RedeemCode(c.Request.Context(), userPhone, body.Code, c.ClientIP())
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, gin.H{"reward": res})
	})

	authed.GET("/billing/ledger", func(c *gin.Context) {
		sub, wallet, ledger, err := ct.Billing.GetUserSnapshot(c.Request.Context(), c.GetString(middleware.CtxKeyUserID))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, gin.H{"subscription": sub, "wallet": wallet, "ledger": ledger})
	})

	authed.GET("/models", func(c *gin.Context) {
		sys := ct.Admin.GetSystemSettings(c.Request.Context())
		if !sys.OfficialChannelEnabled {
			response.OK(c, []modelgw.ModelCatalogItem{})
			return
		}
		sub, _, _, _ := ct.Billing.GetUserSnapshot(c.Request.Context(), c.GetString(middleware.CtxKeyUserID))
		tier, code := 0, "free"
		if sub != nil {
			tier, code = sub.TierLevel, sub.PlanCode
		}
		models, err := ct.ModelGW.ListModelsForUser(c.Request.Context(), response.Locale(c), tier, code)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, models)
	})

	authed.GET("/prompts/feed", func(c *gin.Context) {
		handlePromptFeed(c, ct)
	})

	authed.POST("/chat/completions", func(c *gin.Context) {
		handleOfficialChatCompletion(c, ct)
	})

	authed.POST("/generations", func(c *gin.Context) {
		var req modelgw.UnifiedGenRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		task, err := ct.Generation.SubmitTask(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), c.GetHeader("Idempotency-Key"), req)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.Accepted(c, task)
	})

	authed.GET("/generations/:id", func(c *gin.Context) {
		task, err := ct.Generation.GetTask(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), c.Param("id"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		if task != nil && task.ResultPayload != nil {
			reqBase := resolveRequestBaseURL(c, ct.Cfg.AppBaseURL)
			if strings.Contains(task.ResultPayload.MediaURL, "/api/v1/files/demo-asset/") {
				cp := *task
				payloadCopy := *task.ResultPayload
				payloadCopy.MediaURL = rewriteLocalStorageOrigin(payloadCopy.MediaURL, reqBase)
				if strings.Contains(payloadCopy.ThumbnailURL, "/api/v1/files/demo-asset/") {
					payloadCopy.ThumbnailURL = rewriteLocalStorageOrigin(payloadCopy.ThumbnailURL, reqBase)
				}
				cp.ResultPayload = &payloadCopy
				task = &cp
			}
		}
		response.OK(c, task)
	})

	authed.POST("/storage/presign", func(c *gin.Context) {
		var body struct {
			ContentType string `json:"content_type"`
			SizeBytes   int64  `json:"size_bytes"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		res, err := ct.Sync.IssuePresignedUpload(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), body.ContentType, body.SizeBytes)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if res.StorageDriver == "local" {
			reqBase := resolveRequestBaseURL(c, ct.Cfg.AppBaseURL)
			res.UploadURL = rewriteLocalStorageOrigin(res.UploadURL, reqBase)
			res.PublicReadURL = rewriteLocalStorageOrigin(res.PublicReadURL, reqBase)
		}
		response.OK(c, res)
	})

	authed.PUT("/projects/sync", func(c *gin.Context) {
		var snap gosync.CloudProjectSnapshot
		if err := c.ShouldBindJSON(&snap); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		userPhone := c.GetString(middleware.CtxKeyUserID)
		sys := ct.Admin.GetSystemSettings(c.Request.Context())
		if sys.MaxCanvasSnapshotMB > 0 && snap.SizeBytes > int64(sys.MaxCanvasSnapshotMB)*1024*1024 {
			response.Fail(c, errs.New(errs.CodeSnapshotQuotaExceeded, http.StatusBadRequest, map[string]string{
				"max_mb": strconv.Itoa(sys.MaxCanvasSnapshotMB),
			}))
			return
		}
		cloudQuotaMB := 128
		sub, _, _, _ := ct.Billing.GetUserSnapshot(c.Request.Context(), userPhone)
		planCode := "free"
		if sub != nil && sub.PlanCode != "" {
			planCode = sub.PlanCode
		}
		if plans, _, pErr := ct.Billing.ListCatalog(c.Request.Context(), response.Locale(c), true); pErr == nil {
			for _, pl := range plans {
				if pl.Code == planCode {
					cloudQuotaMB = pl.Entitlements.CloudSyncMB
					break
				}
			}
		}
		saved, err := ct.Sync.SaveProjectSnapshot(c.Request.Context(), userPhone, snap, cloudQuotaMB)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, saved)
	})

	authed.GET("/projects", func(c *gin.Context) {
		list, err := ct.Sync.ListProjectSnapshots(c.Request.Context(), c.GetString(middleware.CtxKeyUserID))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, list)
	})

	authed.GET("/projects/:id", func(c *gin.Context) {
		snap, err := ct.Sync.GetProjectSnapshot(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), c.Param("id"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, snap)
	})

	authed.DELETE("/projects/:id", func(c *gin.Context) {
		if err := ct.Sync.DeleteProjectSnapshot(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), c.Param("id")); err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, gin.H{"deleted": true})
	})

	authed.GET("/billing/invoices", func(c *gin.Context) {
		list, err := ct.Billing.ListUserInvoices(c.Request.Context(), c.GetString(middleware.CtxKeyUserID))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, list)
	})

	authed.POST("/billing/invoices", func(c *gin.Context) {
		var body struct {
			OrderNo   string `json:"order_no"`
			TitleType string `json:"title_type"`
			TitleName string `json:"title_name"`
			TaxNo     string `json:"tax_no"`
			Email     string `json:"email"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		inv, err := ct.Billing.CreateInvoiceRequest(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), body.OrderNo, body.TitleType, body.TitleName, body.TaxNo, body.Email)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, inv)
	})

	// Unified File Tree (Personal Workspace Assets across local | cos | oss)
	authed.GET("/me/files/tree", func(c *gin.Context) {
		tree, err := ct.File.BuildFileTree(c.Request.Context(), c.GetString(middleware.CtxKeyUserID))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, tree)
	})

	authed.GET("/me/files", func(c *gin.Context) {
		list, err := ct.File.ListFiles(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), c.Query("scene"), c.Query("folder"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, list)
	})

	authed.POST("/me/files", func(c *gin.Context) {
		var in file.RegisterObjectInput
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		in.UserPhone = c.GetString(middleware.CtxKeyUserID)
		saved, err := ct.File.RegisterObject(c.Request.Context(), in)
		if err != nil {
			response.Fail(c, err)
			return
		}
		reqBase := resolveRequestBaseURL(c, ct.Cfg.AppBaseURL)
		publicURL := reqBase + saved.SignedURL
		if saved.Storage != "local" {
			if drv, dErr := ct.Storage.For(saved.Storage); dErr == nil {
				if directURL, ok := drv.SignedGetURL(saved.ObjectKey, 4*time.Hour); ok && directURL != "" {
					publicURL = directURL
				}
			}
		}
		response.OK(c, gin.H{
			"file_id":      saved.ID,
			"user_phone":   saved.UserPhone,
			"scene":        saved.Scene,
			"folder_path":  saved.FolderPath,
			"storage":      saved.Storage,
			"object_key":   saved.ObjectKey,
			"name":         saved.Name,
			"content_type": saved.ContentType,
			"size_bytes":   saved.SizeBytes,
			"signed_url":   saved.SignedURL,
			"public_url":   publicURL,
			"expires_at":   saved.ExpiresAt,
			"created_at":   saved.CreatedAt,
		})
	})

	authed.DELETE("/me/files/:fileId", func(c *gin.Context) {
		if err := ct.File.DeleteFile(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), false, c.Param("fileId")); err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, gin.H{"deleted": true})
	})
}
