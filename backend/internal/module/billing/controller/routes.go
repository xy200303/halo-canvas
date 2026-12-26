package controller

import (
	"github.com/gin-gonic/gin"
	"halo-canvas/internal/middleware"
)

func (h *Handler) RegisterRoutes(r *gin.Engine, access *middleware.Access) {
	v1 := r.Group("/api/v1")
	v1.POST("/webhooks/payment/wechat", h.WeChatWebhook)
	v1.POST("/webhooks/payment/alipay", h.AlipayWebhook)
	v1.GET("/webhooks/payment/zpay", h.ZPayWebhook)
	v1.POST("/webhooks/payment/zpay", h.ZPayWebhook)
	v1.GET("/billing/catalog", h.GetCatalog)
	v1.GET("/billing/alipay/cashier/:orderNo", h.AlipayCashierPage)
	v1.GET("/billing/alipay/return", h.AlipayReturnPage)

	selfAuthed := v1.Group("", access.AuthSession())
	selfAuthed.GET("/me/wallet", h.GetMyWallet)
	selfAuthed.GET("/me/ledger", h.ListMyPersonalLedger)

	authed := v1.Group("", access.Require("client:workspace"))
	authed.POST("/me/entitlement", h.IssueEntitlement)
	authed.POST("/me/claim-trial", h.ClaimTrial)
	authed.GET("/me/devices", h.ListMyDevices)
	authed.POST("/me/devices/rebind", h.RebindDevice)
	authed.POST("/billing/upgrade-quote", h.QuoteUpgrade)
	authed.GET("/billing/orders", h.ListMyOrders)
	authed.POST("/billing/orders", h.CreateOrder)
	authed.POST("/billing/orders/:orderNo/pay", h.PayOrder)
	authed.GET("/billing/orders/:orderNo", h.GetOrder)
	authed.POST("/billing/orders/:orderNo/cancel", h.CancelOrder)
	authed.POST("/billing/redeem", h.RedeemCode)
	authed.GET("/billing/ledger", h.GetMyLedger)
	authed.GET("/billing/invoices", h.ListMyInvoices)
	authed.POST("/billing/invoices", h.CreateInvoice)

	adm := r.Group("/admin/api/v1")
	adm.GET("/plans", access.Require("billing:read"), h.AdminListPlans)
	adm.POST("/plans", access.Require("billing:write"), h.AdminUpsertPlan)
	adm.DELETE("/plans/:code", access.Require("billing:write"), h.AdminDeletePlan)

	adm.GET("/credit-packs", access.Require("billing:read"), h.AdminListPacks)
	adm.POST("/credit-packs", access.Require("billing:write"), h.AdminUpsertPack)
	adm.DELETE("/credit-packs/:code", access.Require("billing:write"), h.AdminDeletePack)

	adm.GET("/subscriptions", access.Require("billing:read"), h.AdminListSubscriptions)
	adm.DELETE("/subscriptions/:id", access.Require("billing:write"), h.AdminDeleteSubscription)

	adm.GET("/orders", access.Require("billing:read"), h.AdminListOrders)
	adm.POST("/orders/:orderNo/refund", access.Require("billing:write"), h.AdminRefundOrder)
	adm.DELETE("/orders/:orderNo", access.Require("billing:write"), h.AdminDeleteOrder)

	adm.GET("/redeem-codes", access.Require("billing:read"), h.AdminListRedeemCodes)
	adm.POST("/redeem-batches", access.Require("billing:write"), h.AdminCreateRedeemBatch)
	adm.DELETE("/redeem-codes/:id", access.Require("billing:write"), h.AdminDeleteRedeemCode)

	adm.GET("/wallets", access.Require("billing:read"), h.AdminListWallets)
	adm.POST("/wallets/:userId/adjust", access.Require("billing:write"), h.AdminAdjustWallet)
	adm.GET("/ledger", access.Require("billing:read"), h.AdminListLedger)
	adm.GET("/billing/reconcile", access.Require("billing:read"), h.AdminReconcile)

	adm.GET("/invoices", access.Require("billing:read"), h.AdminListInvoices)
	adm.POST("/invoices/:id/issue", access.Require("billing:write"), h.AdminIssueInvoice)
	adm.DELETE("/invoices/:id", access.Require("billing:write"), h.AdminDeleteInvoice)
}
