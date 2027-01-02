package controller

import (
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"halo-canvas/internal/middleware"
	billingcontract "halo-canvas/internal/module/billing/contract"
	"halo-canvas/internal/module/billing/dto"
	billingservice "halo-canvas/internal/module/billing/service"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/ratelimit"
	"halo-canvas/internal/shared/response"
)

type Handler struct {
	svc           *billingservice.Service
	settings      systemcontract.SettingsReader
	redeemLimiter *ratelimit.Limiter
}

func NewHandler(svc *billingservice.Service, settings systemcontract.SettingsReader, redeemLimiter *ratelimit.Limiter) *Handler {
	if redeemLimiter == nil {
		redeemLimiter = ratelimit.New(10, time.Minute)
	}
	return &Handler{
		svc:           svc,
		settings:      settings,
		redeemLimiter: redeemLimiter,
	}
}

func toWalletView(w billingcontract.WalletSummary) dto.WalletView {
	return dto.WalletView{
		WalletID:  w.WalletID,
		UserID:    w.UserID,
		Currency:  w.Currency,
		Balance:   w.Balance,
		Frozen:    w.Frozen,
		Available: w.Available,
		Debt:      decimal.Zero,
		LedgerSeq: w.LedgerSeq,
		HoldSeq:   w.HoldSeq,
		Status:    w.Status,
		UpdatedAt: w.UpdatedAt,
	}
}

func toLedgerViews(rows []billingservice.LedgerEntry) []dto.LedgerEntryView {
	out := make([]dto.LedgerEntryView, 0, len(rows))
	for _, r := range rows {
		out = append(out, dto.LedgerEntryView{
			ID:            r.ID,
			WalletID:      r.WalletID,
			UserID:        r.UserID,
			UserPhone:     r.UserPhone,
			Seq:           r.Seq,
			OperationKey:  r.OperationKey,
			Currency:      r.Currency,
			Kind:          r.Kind,
			TxType:        r.Kind,
			BalanceBefore: r.BalanceBefore,
			Amount:        r.Amount,
			BalanceAfter:  r.BalanceAfter,
			HoldID:        r.HoldID,
			OrderNo:       r.OrderNo,
			OriginalID:    r.OriginalID,
			OperatorID:    r.OperatorID,
			ReasonCode:    r.ReasonCode,
			Remark:        r.Remark,
			CreatedAt:     r.CreatedAt,
		})
	}
	return out
}

func toCheckoutView(res *billingservice.OrderCheckoutResult) dto.OrderCheckoutView {
	ord := res.Order
	channels := res.AvailableChannels
	if channels == nil {
		channels = []string{}
	}
	return dto.OrderCheckoutView{
		ID:                ord.ID,
		OrderNo:           ord.OrderNo,
		UserID:            ord.UserID,
		UserPhone:         ord.UserPhone,
		OrderType:         ord.OrderType,
		TargetID:          ord.TargetCode,
		OriginalYuan:      ord.OriginalYuan,
		DiscountYuan:      ord.DiscountYuan,
		PayableYuan:       ord.PayableYuan,
		IsPromo:           ord.IsPromo,
		TosVersion:        ord.TosVersion,
		PayChannel:        ord.PayChannel,
		ChannelTxID:       ord.ChannelTxID,
		CodeURL:           ord.CodeURL,
		QRSVGDataURL:      res.QRSVGDataURL,
		AvailableChannels: channels,
		Status:            ord.Status,
		ExpiresAt:         ord.ExpiresAt,
		PaidAt:            ord.PaidAt,
		RefundedAt:        ord.RefundedAt,
		RefundReason:      ord.RefundReason,
		RefundTxID:        ord.RefundTxID,
		CreatedAt:         ord.CreatedAt,
	}
}

func paginateSlice[T any](c *gin.Context, all []T) {
	page, pageSize, offset := response.ParsePage(c)
	total := int64(len(all))
	if offset >= len(all) {
		response.Page(c, []T{}, total, page, pageSize)
		return
	}
	end := offset + pageSize
	if end > len(all) {
		end = len(all)
	}
	response.Page(c, all[offset:end], total, page, pageSize)
}

// ---------------- Public Webhooks & Catalog ----------------

func (h *Handler) WeChatWebhook(c *gin.Context) {
	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, 512<<10))
	if err != nil || len(rawBody) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": "FAIL", "message": "empty body"})
		return
	}
	if err := h.svc.HandleWeChatWebhook(c.Request.Context(), c.Request.Header, rawBody); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"code": "FAIL", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": "SUCCESS", "message": "成功"})
}

func (h *Handler) AlipayWebhook(c *gin.Context) {
	if err := c.Request.ParseForm(); err != nil {
		c.String(http.StatusBadRequest, "fail")
		return
	}
	if err := h.svc.HandleAlipayWebhook(c.Request.Context(), c.Request.PostForm); err != nil {
		c.String(http.StatusUnauthorized, "fail")
		return
	}
	c.String(http.StatusOK, "success")
}

func renderHaloPayStatusPage(title, subtitle, orderNo, badgeColor string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(` · 哈喽画布</title><style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0c0c0e;color:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;padding:20px;box-sizing:border-box}.card{width:100%;max-width:420px;padding:34px 30px;border-radius:20px;background:#16161a;border:1px solid rgba(255,255,255,.08);text-align:center;box-shadow:0 24px 64px rgba(0,0,0,.6)}.dot{display:inline-block;width:10px;height:10px;border-radius:999px;margin-right:8px;background:`)
	b.WriteString(badgeColor)
	b.WriteString(`}h1{margin:0 0 12px;font-size:18px;font-weight:600;display:flex;align-items:center;justify-content:center}p{margin:0;font-size:13px;color:#a1a1aa;line-height:1.65}.order{margin-top:18px;padding:10px 14px;border-radius:10px;background:rgba(255,255,255,.035);font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px;color:#d4d4d8}</style></head><body><div class="card"><h1><span class="dot"></span>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</h1><p>`)
	b.WriteString(html.EscapeString(subtitle))
	b.WriteString(`</p>`)
	if strings.TrimSpace(orderNo) != "" {
		b.WriteString(`<div class="order">订单号：`)
		b.WriteString(html.EscapeString(strings.TrimSpace(orderNo)))
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div></body></html>`)
	return b.String()
}

func (h *Handler) AlipayCashierPage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	orderNo := strings.TrimSpace(c.Param("orderNo"))
	sig := strings.TrimSpace(c.Query("sig"))
	state, formHTML, ord, err := h.svc.RenderAlipayCashierHTML(c.Request.Context(), orderNo, sig)
	if err != nil {
		c.Data(http.StatusBadRequest, "text/html; charset=utf-8", []byte(renderHaloPayStatusPage(
			"收银台链接无效或暂未开放",
			"请返回哈喽画布桌面客户端重新发起支付。",
			orderNo,
			"#ef4444",
		)))
		return
	}
	switch state {
	case "paid":
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(renderHaloPayStatusPage(
			"该笔订单已完成支付",
			"会员权益与算力额度已实时到账，您现在可以关闭此页面返回哈喽画布。",
			ord.OrderNo,
			"#10b981",
		)))
	case "closed":
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(renderHaloPayStatusPage(
			"订单已关闭或超时释放",
			"请返回哈喽画布桌面客户端重新选择套餐或算力包下单。",
			ord.OrderNo,
			"#f59e0b",
		)))
	default:
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(formHTML))
	}
}

func (h *Handler) AlipayReturnPage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	orderNo := strings.TrimSpace(c.Query("out_trade_no"))
	if orderNo == "" {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(renderHaloPayStatusPage(
			"已返回哈喽画布收银确认页",
			"最终支付结果以服务端账单核验为准，请返回哈喽画布桌面客户端查看权益与算力状态。",
			"",
			"#3b82f6",
		)))
		return
	}
	ord, err := h.svc.SyncAlipayReturnOrder(c.Request.Context(), orderNo)
	if err != nil || ord == nil {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(renderHaloPayStatusPage(
			"正在核验支付状态",
			"请返回哈喽画布桌面客户端，订单到账后会自动激活会员权益与算力。",
			orderNo,
			"#3b82f6",
		)))
		return
	}
	if ord.Status == "paid" {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(renderHaloPayStatusPage(
			"支付宝支付成功",
			"您的哈喽画布会员权益与算力额度已实时发放，现在可以关闭此浏览器标签页返回软件继续创作。",
			ord.OrderNo,
			"#10b981",
		)))
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(renderHaloPayStatusPage(
		"等待支付结果确认",
		"暂未查询到支付完成通知；如您已完成付款，请稍候数秒或直接返回哈喽画布桌面客户端查看。",
		ord.OrderNo,
		"#f59e0b",
	)))
}

func (h *Handler) ZPayWebhook(c *gin.Context) {
	_ = c.Request.ParseForm()
	merged := url.Values{}
	for k, arr := range c.Request.URL.Query() {
		for _, v := range arr {
			merged.Add(k, v)
		}
	}
	for k, arr := range c.Request.PostForm {
		if _, exists := merged[k]; !exists {
			for _, v := range arr {
				merged.Add(k, v)
			}
		}
	}
	if err := h.svc.HandleZPayWebhook(c.Request.Context(), merged); err != nil {
		c.String(http.StatusUnauthorized, "fail")
		return
	}
	c.String(http.StatusOK, "success")
}

func (h *Handler) GetCatalog(c *gin.Context) {
	plans, err := h.svc.ListPlans(c.Request.Context(), true)
	if err != nil {
		response.Fail(c, err)
		return
	}
	packs, err := h.svc.ListCreditPacks(c.Request.Context(), true)
	if err != nil {
		response.Fail(c, err)
		return
	}
	displayMode := "credits"
	creditsPerYuan := "100"
	if h.settings != nil {
		sys := h.settings.GetSystemSettings(c.Request.Context())
		if sys.BillingDisplayMode != "" {
			displayMode = sys.BillingDisplayMode
		}
		if sys.CreditsPerYuan.IsPositive() {
			creditsPerYuan = sys.CreditsPerYuan.String()
		}
	}
	channels := h.svc.AvailablePayChannels()
	if channels == nil {
		channels = []string{}
	}
	response.OK(c, gin.H{
		"plans":                plans,
		"credit_packs":         packs,
		"billing_display_mode": displayMode,
		"credits_per_yuan":     creditsPerYuan,
		"payment_channels":     channels,
	})
}

// ---------------- Client Authenticated Billing & Entitlements ----------------

func (h *Handler) IssueEntitlement(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.EntitlementRequest
	_ = bind.JSON(c, &req)
	bundle, err := h.svc.IssueEntitlementBundle(c.Request.Context(), actor.UserID, req.DeviceFingerprint, req.DeviceName, req.Platform)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"entitlement_jwt": bundle.Token,
		"public_key_hex":  bundle.PublicKeyHex,
		"claims":          bundle.Claims,
		"subscription":    bundle.Subscription,
		"wallet":          toWalletView(bundle.Wallet),
		"devices":         bundle.Devices,
	})
}

func (h *Handler) ClaimTrial(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.EntitlementRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	bundle, err := h.svc.ClaimTrial(c.Request.Context(), actor.UserID, req.DeviceFingerprint, req.DeviceName, req.Platform, c.ClientIP())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"entitlement_jwt": bundle.Token,
		"public_key_hex":  bundle.PublicKeyHex,
		"claims":          bundle.Claims,
		"subscription":    bundle.Subscription,
		"wallet":          toWalletView(bundle.Wallet),
		"devices":         bundle.Devices,
	})
}

func (h *Handler) ListMyDevices(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	devs, err := h.svc.ListDevices(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, devs)
}

func (h *Handler) RebindDevice(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.RebindDeviceRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	if _, err := h.svc.RebindDevice(c.Request.Context(), actor.UserID, req.OldDeviceFingerprint, req.NewDeviceFingerprint, req.NewDeviceName, req.Platform); err != nil {
		response.Fail(c, err)
		return
	}
	bundle, err := h.svc.IssueEntitlementBundle(c.Request.Context(), actor.UserID, req.NewDeviceFingerprint, req.NewDeviceName, req.Platform)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"entitlement_jwt": bundle.Token,
		"public_key_hex":  bundle.PublicKeyHex,
		"claims":          bundle.Claims,
		"subscription":    bundle.Subscription,
		"wallet":          toWalletView(bundle.Wallet),
		"devices":         bundle.Devices,
	})
}

func (h *Handler) QuoteUpgrade(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpgradeQuoteRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	quote, err := h.svc.GetUpgradeQuote(c.Request.Context(), actor.UserID, req.TargetPlanCode)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, quote)
}

func (h *Handler) ListMyOrders(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	orders, err := h.svc.ListOrders(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, orders)
}

func (h *Handler) CreateOrder(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.CreateOrderRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	target := strings.TrimSpace(req.TargetCode)
	if target == "" {
		target = strings.TrimSpace(req.TargetID)
	}
	res, err := h.svc.CreateOrder(c.Request.Context(), billingservice.CreateOrderInput{
		UserID:     actor.UserID,
		OrderType:  req.OrderType,
		TargetCode: target,
		PayChannel: req.PayChannel,
		TosVersion: req.TosVersion,
		ClientIP:   c.ClientIP(),
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toCheckoutView(res))
}

func (h *Handler) PayOrder(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.SwitchPayChannelRequest
	_ = bind.JSON(c, &req)
	res, err := h.svc.SwitchOrderChannel(c.Request.Context(), actor.UserID, c.Param("orderNo"), req.PayChannel, c.ClientIP())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toCheckoutView(res))
}

func (h *Handler) GetOrder(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	res, err := h.svc.GetAndSyncOrder(c.Request.Context(), actor.UserID, false, c.Param("orderNo"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toCheckoutView(res))
}

func (h *Handler) CancelOrder(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	if err := h.svc.CancelOrder(c.Request.Context(), actor.UserID, c.Param("orderNo")); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"cancelled": true})
}

func (h *Handler) RedeemCode(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	if !h.redeemLimiter.Allow("redeem:uid:"+actor.UserID, time.Now()) {
		response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
		return
	}
	var req dto.RedeemRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	reward, wallet, err := h.svc.Redeem(c.Request.Context(), actor.UserID, req.Code, c.ClientIP())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"reward": reward,
		"wallet": toWalletView(*wallet),
	})
}

func (h *Handler) GetMyLedger(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	wallet, err := h.svc.EnsureWallet(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	bundle, _ := h.svc.IssueEntitlementBundle(c.Request.Context(), actor.UserID, "", "", "")
	var sub any
	if bundle != nil {
		sub = bundle.Subscription
	}
	ledger, err := h.svc.ListLedger(c.Request.Context(), actor.UserID, 200)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"subscription": sub,
		"wallet":       toWalletView(*wallet),
		"ledger":       toLedgerViews(ledger),
	})
}

func parseOptionalTimeParam(raw string) (*time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	if ts, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return &ts, true
	}
	if day, err := time.Parse("2006-01-02", trimmed); err == nil {
		return &day, true
	}
	return nil, false
}

func (h *Handler) GetMyWallet(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	wallet, err := h.svc.EnsureWallet(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	ent, _ := h.svc.GetActiveEntitlement(c.Request.Context(), actor.UserID)
	response.OK(c, gin.H{
		"wallet":      toWalletView(*wallet),
		"entitlement": ent,
	})
}

func (h *Handler) ListMyPersonalLedger(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	fromTS, okFrom := parseOptionalTimeParam(c.Query("from"))
	untilTS, okUntil := parseOptionalTimeParam(c.Query("until"))
	if !okFrom || !okUntil {
		response.Fail(c, errs.BadRequest())
		return
	}
	kindFilter := strings.ToLower(strings.TrimSpace(c.Query("kind")))
	rows, err := h.svc.ListLedger(c.Request.Context(), actor.UserID, 1000)
	if err != nil {
		response.Fail(c, err)
		return
	}

	filtered := make([]billingservice.LedgerEntry, 0, len(rows))
	spent := decimal.Zero
	for _, r := range rows {
		if fromTS != nil && r.CreatedAt.Before(*fromTS) {
			continue
		}
		if untilTS != nil && !r.CreatedAt.Before(*untilTS) {
			continue
		}
		if kindFilter != "" && kindFilter != "all" && strings.ToLower(r.Kind) != kindFilter {
			continue
		}
		if r.Amount.IsNegative() {
			spent = spent.Add(r.Amount.Abs())
		}
		filtered = append(filtered, r)
	}

	page, pageSize, offset := response.ParsePage(c)
	var pageSlice []billingservice.LedgerEntry
	if offset < len(filtered) {
		end := offset + pageSize
		if end > len(filtered) {
			end = len(filtered)
		}
		pageSlice = filtered[offset:end]
	} else {
		pageSlice = []billingservice.LedgerEntry{}
	}
	views := toLedgerViews(pageSlice)
	response.OK(c, gin.H{
		"items":      views,
		"list":       views,
		"total":      len(filtered),
		"page":       page,
		"page_size":  pageSize,
		"spent_yuan": spent.StringFixed(4),
	})
}

func (h *Handler) ListMyInvoices(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	list, err := h.svc.ListInvoices(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

func (h *Handler) CreateInvoice(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.CreateInvoiceRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	inv, err := h.svc.RequestInvoice(c.Request.Context(), billingservice.CreateInvoiceInput{
		UserID:    actor.UserID,
		OrderNo:   req.OrderNo,
		TitleType: req.TitleType,
		TitleName: req.TitleName,
		TaxNo:     req.TaxNo,
		Email:     req.Email,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, inv)
}

// ---------------- Admin Console Billing Endpoints ----------------

func (h *Handler) AdminListPlans(c *gin.Context) {
	plans, err := h.svc.ListPlans(c.Request.Context(), false)
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, plans)
}

func (h *Handler) AdminUpsertPlan(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.PlanUpsertRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	saved, err := h.svc.UpsertPlan(c.Request.Context(), actor.UserID, billingservice.Plan{
		Code:             req.Code,
		TierLevel:        req.TierLevel,
		Name:             req.Name,
		NameI18n:         req.NameI18n,
		Description:      req.Description,
		DescriptionI18n:  req.DescriptionI18n,
		DurationUnit:     req.DurationUnit,
		DurationValue:    req.DurationValue,
		IsPurchasable:    req.IsPurchasable,
		PriceYuan:        req.PriceYuan,
		PromoPriceYuan:   req.PromoPriceYuan,
		PromoLimit:       req.PromoLimit,
		InitialGrantYuan: req.InitialGrantYuan,
		CycleGrantYuan:   req.CycleGrantYuan,
		GrantCyclesLimit: req.GrantCyclesLimit,
		Entitlements:     req.Entitlements,
		SortOrder:        req.SortOrder,
		IsRecommended:    req.IsRecommended,
		IsActive:         req.IsActive,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, saved)
}

func (h *Handler) AdminDeletePlan(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	code := c.Param("code")
	if err := h.svc.DeletePlan(c.Request.Context(), actor.UserID, code); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "code": code})
}

func (h *Handler) AdminListPacks(c *gin.Context) {
	packs, err := h.svc.ListCreditPacks(c.Request.Context(), false)
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, packs)
}

func (h *Handler) AdminUpsertPack(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.CreditPackUpsertRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	saved, err := h.svc.UpsertCreditPack(c.Request.Context(), actor.UserID, billingservice.CreditPack{
		Code:         req.Code,
		Name:         req.Name,
		NameI18n:     req.NameI18n,
		AmountYuan:   req.AmountYuan,
		BonusYuan:    req.BonusYuan,
		PriceYuan:    req.PriceYuan,
		MinTierLevel: req.MinTierLevel,
		SortOrder:    req.SortOrder,
		IsActive:     req.IsActive,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, saved)
}

func (h *Handler) AdminDeletePack(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	code := c.Param("code")
	if err := h.svc.DeleteCreditPack(c.Request.Context(), actor.UserID, code); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "code": code})
}

func (h *Handler) AdminListSubscriptions(c *gin.Context) {
	subs, err := h.svc.ListSubscriptionsAdmin(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	status := strings.TrimSpace(c.Query("status"))
	uidFilter := strings.ToLower(strings.TrimSpace(c.Query("user_id")))
	if status != "" || uidFilter != "" {
		filtered := make([]billingservice.Subscription, 0, len(subs))
		for _, sub := range subs {
			if status != "" && sub.Status != status {
				continue
			}
			if uidFilter != "" && !strings.Contains(strings.ToLower(sub.UserID), uidFilter) && !strings.Contains(strings.ToLower(sub.UserPhone), uidFilter) {
				continue
			}
			filtered = append(filtered, sub)
		}
		subs = filtered
	}
	paginateSlice(c, subs)
}

func (h *Handler) AdminDeleteSubscription(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteSubscriptionAdmin(c.Request.Context(), actor.UserID, id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "id": id})
}

func (h *Handler) AdminListOrders(c *gin.Context) {
	orders, err := h.svc.ListOrders(c.Request.Context(), "")
	if err != nil {
		response.Fail(c, err)
		return
	}
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	uidFilter := strings.ToLower(strings.TrimSpace(c.Query("user_id")))
	orderNoFilter := strings.ToLower(strings.TrimSpace(c.Query("order_no")))
	status := strings.TrimSpace(c.Query("status"))
	orderType := strings.TrimSpace(c.Query("order_type"))
	payChannel := strings.TrimSpace(c.Query("pay_channel"))
	if q != "" || uidFilter != "" || orderNoFilter != "" || status != "" || orderType != "" || payChannel != "" {
		filtered := make([]billingservice.Order, 0, len(orders))
		for _, ord := range orders {
			if status != "" && ord.Status != status {
				continue
			}
			if orderType != "" && ord.OrderType != orderType {
				continue
			}
			if payChannel != "" && ord.PayChannel != payChannel {
				continue
			}
			if orderNoFilter != "" && !strings.Contains(strings.ToLower(ord.OrderNo), orderNoFilter) {
				continue
			}
			if uidFilter != "" && !strings.Contains(strings.ToLower(ord.UserID), uidFilter) && !strings.Contains(strings.ToLower(ord.UserPhone), uidFilter) {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(ord.OrderNo), q) &&
				!strings.Contains(strings.ToLower(ord.UserPhone), q) &&
				!strings.Contains(strings.ToLower(ord.TargetCode), q) {
				continue
			}
			filtered = append(filtered, ord)
		}
		orders = filtered
	}
	paginateSlice(c, orders)
}

func (h *Handler) AdminRefundOrder(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.RefundOrderRequest
	_ = bind.JSON(c, &req)
	updated, err := h.svc.RefundOrderAdmin(c.Request.Context(), actor.UserID, c.Param("orderNo"), req.Reason)
	if err != nil {
		response.Fail(c, err)
		return
	}
	txID := ""
	if updated != nil {
		txID = updated.RefundTxID
	}
	response.OK(c, gin.H{"refunded": true, "refund_tx_id": txID, "order": updated})
}

func (h *Handler) AdminDeleteOrder(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	orderNo := c.Param("orderNo")
	if err := h.svc.DeleteOrderAdmin(c.Request.Context(), actor.UserID, orderNo); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "order_no": orderNo})
}

func (h *Handler) AdminListRedeemCodes(c *gin.Context) {
	list, err := h.svc.ListRedeemCodesAdmin(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	batchFilter := strings.ToLower(strings.TrimSpace(c.Query("batch_no")))
	typeFilter := strings.ToLower(strings.TrimSpace(c.Query("reward_type")))
	if typeFilter == "" {
		typeFilter = strings.ToLower(strings.TrimSpace(c.Query("target_type")))
	}
	if typeFilter == "credit_pack" {
		typeFilter = "credit"
	}
	statusFilter := strings.ToLower(strings.TrimSpace(c.Query("status")))
	if batchFilter != "" || typeFilter != "" || statusFilter != "" {
		now := time.Now()
		filtered := make([]billingservice.RedeemCode, 0, len(list))
		for _, rc := range list {
			if batchFilter != "" && !strings.Contains(strings.ToLower(rc.BatchNo), batchFilter) {
				continue
			}
			if typeFilter != "" && strings.ToLower(rc.RewardType) != typeFilter {
				continue
			}
			if statusFilter != "" {
				isRedeemed := rc.MaxUses > 0 && rc.UsedCount >= rc.MaxUses
				isExpired := rc.ExpiresAt != nil && !rc.ExpiresAt.After(now)
				switch statusFilter {
				case "redeemed":
					if !isRedeemed {
						continue
					}
				case "expired":
					if !isExpired || isRedeemed {
						continue
					}
				case "unused":
					if isRedeemed || isExpired || !rc.IsActive {
						continue
					}
				}
			}
			filtered = append(filtered, rc)
		}
		list = filtered
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminCreateRedeemBatch(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.CreateRedeemBatchRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	res, err := h.svc.GenerateRedeemBatch(c.Request.Context(), actor.UserID, billingservice.CreateRedeemBatchInput{
		BatchNo:     req.BatchNo,
		Prefix:      req.Prefix,
		Count:       req.Count,
		RewardType:  req.RewardType,
		TargetType:  req.TargetType,
		PlanCode:    req.PlanCode,
		TargetCode:  req.TargetCode,
		GrantYuan:   req.GrantYuan,
		MaxUses:     req.MaxUses,
		ExpiresDays: req.ExpiresDays,
		ExpiresAt:   req.ExpiresAt,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{
		"batch_no":    res.BatchNo,
		"codes":       res.PlainCodes,
		"plain_codes": res.PlainCodes,
	})
}

func (h *Handler) AdminDeleteRedeemCode(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteRedeemCodeAdmin(c.Request.Context(), actor.UserID, id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "id": id})
}

func (h *Handler) AdminListWallets(c *gin.Context) {
	wallets, err := h.svc.ListWalletsAdmin(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	kw := strings.ToLower(strings.TrimSpace(c.Query("keyword")))
	if kw == "" {
		kw = strings.ToLower(strings.TrimSpace(c.Query("user_id")))
	}
	views := make([]dto.WalletView, 0, len(wallets))
	for _, w := range wallets {
		if kw != "" && !strings.Contains(strings.ToLower(w.UserID), kw) && !strings.Contains(strings.ToLower(w.UserPhone), kw) {
			continue
		}
		vw := toWalletView(w.Summary())
		vw.UserPhone = w.UserPhone
		vw.Phone = w.UserPhone
		views = append(views, vw)
	}
	paginateSlice(c, views)
}

func (h *Handler) AdminAdjustWallet(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.WalletAdjustRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	sum, err := h.svc.AdjustWalletAdmin(c.Request.Context(), actor.UserID, c.Param("userId"), req.DeltaYuan, req.Remark)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toWalletView(*sum))
}

func (h *Handler) AdminListLedger(c *gin.Context) {
	rows, err := h.svc.ListLedger(c.Request.Context(), strings.TrimSpace(c.Query("user_id")), 2000)
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := toLedgerViews(rows)
	kindFilter := strings.TrimSpace(c.Query("kind"))
	if kindFilter == "" {
		kindFilter = strings.TrimSpace(c.Query("tx_type"))
	}
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	refFilter := strings.ToLower(strings.TrimSpace(c.Query("order_no")))
	if refFilter == "" {
		refFilter = strings.ToLower(strings.TrimSpace(c.Query("ref_id")))
	}
	if kindFilter != "" || q != "" || refFilter != "" {
		filtered := make([]dto.LedgerEntryView, 0, len(views))
		for _, v := range views {
			if kindFilter != "" && v.Kind != kindFilter {
				continue
			}
			if refFilter != "" && !strings.Contains(strings.ToLower(v.OrderNo), refFilter) && !strings.Contains(strings.ToLower(v.HoldID), refFilter) {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(v.UserPhone), q) &&
				!strings.Contains(strings.ToLower(v.OrderNo), q) &&
				!strings.Contains(strings.ToLower(v.Remark), q) &&
				!strings.Contains(strings.ToLower(v.HoldID), q) {
				continue
			}
			filtered = append(filtered, v)
		}
		views = filtered
	}
	paginateSlice(c, views)
}

func (h *Handler) AdminReconcile(c *gin.Context) {
	report, err := h.svc.Reconcile(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, report)
}

func (h *Handler) AdminListInvoices(c *gin.Context) {
	list, err := h.svc.ListInvoices(c.Request.Context(), "")
	if err != nil {
		response.Fail(c, err)
		return
	}
	status := strings.TrimSpace(c.Query("status"))
	orderFilter := strings.ToLower(strings.TrimSpace(c.Query("order_no")))
	uidFilter := strings.ToLower(strings.TrimSpace(c.Query("user_id")))
	if status != "" || orderFilter != "" || uidFilter != "" {
		filtered := make([]billingservice.InvoiceRequest, 0, len(list))
		for _, it := range list {
			if status != "" && it.Status != status {
				continue
			}
			if orderFilter != "" && !strings.Contains(strings.ToLower(it.OrderNo), orderFilter) {
				continue
			}
			if uidFilter != "" && !strings.Contains(strings.ToLower(it.UserID), uidFilter) && !strings.Contains(strings.ToLower(it.UserPhone), uidFilter) {
				continue
			}
			filtered = append(filtered, it)
		}
		list = filtered
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminIssueInvoice(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.IssueInvoiceRequest
	if c.Request != nil && c.Request.Body != nil && c.Request.Body != http.NoBody && c.Request.ContentLength != 0 {
		if err := bind.JSONWithLimit(c, &req, 12<<20); err != nil {
			response.Fail(c, err)
			return
		}
	}
	inv, err := h.svc.IssueInvoiceAdminWithDetails(c.Request.Context(), actor.UserID, c.Param("id"), req.InvoiceNo, req.Remark, req.PDFBase64)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, inv)
}

func (h *Handler) AdminDeleteInvoice(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	id := c.Param("id")
	if err := h.svc.DeleteInvoiceAdmin(c.Request.Context(), actor.UserID, id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true, "id": id})
}
