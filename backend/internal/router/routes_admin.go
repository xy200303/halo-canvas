package router

import (
	"encoding/base64"
	"net/http"
	"net/url"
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
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/mailer"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/opregistry"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/payment"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
	"github.com/shopspring/decimal"
)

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

func registerAdminRoutes(r *gin.Engine, ct *Container) {
	adm := r.Group("/admin/api/v1")

	adm.POST("/auth/login", func(c *gin.Context) {
		var body struct {
			Phone    string `json:"phone"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		phone := strings.TrimSpace(body.Phone)
		if phone == "" {
			phone = strings.TrimSpace(body.Username)
		}
		res, err := ct.IAM.AdminLogin(c.Request.Context(), phone, body.Password)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, res)
	})

	adm.GET("/auth/me", ct.Access.RequireUser(), func(c *gin.Context) {
		profile, err := ct.IAM.GetAdminProfile(c.Request.Context(), c.GetString(middleware.CtxKeyUserID))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, profile)
	})

	// 1. 数据看板
	adm.GET("/dashboard/summary", ct.Access.Require("dashboard:read"), func(c *gin.Context) {
		sum, err := ct.Admin.GetDashboardSummary(c.Request.Context())
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, sum)
	})

	// 2. 商业计费
	adm.GET("/plans", ct.Access.Require("billing:read"), func(c *gin.Context) {
		plans, _, err := ct.Billing.ListCatalog(c.Request.Context(), response.Locale(c), true)
		if err != nil {
			response.Fail(c, err)
			return
		}
		paginateSlice(c, plans)
	})

	adm.POST("/plans", ct.Access.Require("billing:write"), func(c *gin.Context) {
		var p billing.Plan
		if err := c.ShouldBindJSON(&p); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, err := ct.Billing.UpsertPlan(c.Request.Context(), p)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_plan", "plan", saved.Code, c.ClientIP(), map[string]any{"grant_cycles_limit": saved.GrantCyclesLimit})
		response.OK(c, saved)
	})

	adm.DELETE("/plans/:code", ct.Access.Require("billing:write"), func(c *gin.Context) {
		code := c.Param("code")
		if err := ct.Billing.DeletePlan(c.Request.Context(), code); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_plan", "plan", code, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "code": code})
	})

	adm.GET("/credit-packs", ct.Access.Require("billing:read"), func(c *gin.Context) {
		_, packs, err := ct.Billing.ListCatalog(c.Request.Context(), response.Locale(c), true)
		if err != nil {
			response.Fail(c, err)
			return
		}
		paginateSlice(c, packs)
	})

	adm.POST("/credit-packs", ct.Access.Require("billing:write"), func(c *gin.Context) {
		var pk billing.CreditPack
		if err := c.ShouldBindJSON(&pk); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, err := ct.Billing.UpsertCreditPack(c.Request.Context(), pk)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_credit_pack", "credit_pack", saved.Code, c.ClientIP(), nil)
		response.OK(c, saved)
	})

	adm.DELETE("/credit-packs/:code", ct.Access.Require("billing:write"), func(c *gin.Context) {
		code := c.Param("code")
		if err := ct.Billing.DeleteCreditPack(c.Request.Context(), code); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_credit_pack", "credit_pack", code, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "code": code})
	})

	adm.GET("/subscriptions", ct.Access.Require("billing:read"), func(c *gin.Context) {
		subs, _ := ct.Billing.ListAllSubscriptions(c.Request.Context())
		paginateSlice(c, subs)
	})

	adm.DELETE("/subscriptions/:id", ct.Access.Require("billing:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Billing.DeleteSubscriptionAdmin(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_subscription", "subscription", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.GET("/orders", ct.Access.Require("billing:read"), func(c *gin.Context) {
		orders, _ := ct.Billing.ListAllOrders(c.Request.Context())
		paginateSlice(c, orders)
	})

	adm.POST("/orders/:orderNo/refund", ct.Access.Require("billing:write"), func(c *gin.Context) {
		var body struct {
			Reason string `json:"reason"`
		}
		_ = c.ShouldBindJSON(&body)
		orderNo := c.Param("orderNo")
		ord, err := ct.Billing.GetOrder(c.Request.Context(), "", orderNo, true)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if ord.Status != "paid" {
			response.Fail(c, errs.BadRequest())
			return
		}
		rfRes, rfErr := ct.Payment.RefundOrder(c.Request.Context(), ord.PayChannel, ord.ChannelTxID, payment.RefundInput{
			OrderNo:    ord.OrderNo,
			RefundNo:   "RF" + ord.OrderNo,
			TotalYuan:  ord.PayableYuan,
			RefundYuan: ord.PayableYuan,
			Reason:     body.Reason,
		})
		if rfErr != nil {
			response.Fail(c, errs.New(errs.CodePaymentGatewayError, http.StatusBadGateway, nil))
			return
		}
		if rfRes != nil && rfRes.RefundTxID != "" {
			ct.Billing.SetOrderRefundTx(c.Request.Context(), orderNo, rfRes.RefundTxID)
		}
		if err := ct.Billing.RefundOrderClawback(c.Request.Context(), orderNo, body.Reason); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "refund_order_clawback", "order", orderNo, c.ClientIP(), map[string]any{
			"reason":       body.Reason,
			"pay_channel":  ord.PayChannel,
			"refund_tx_id": rfRes.RefundTxID,
		})
		response.OK(c, gin.H{"refunded": true, "refund_tx_id": rfRes.RefundTxID})
	})

	adm.DELETE("/orders/:orderNo", ct.Access.Require("billing:write"), func(c *gin.Context) {
		orderNo := c.Param("orderNo")
		if err := ct.Billing.DeleteOrderAdmin(c.Request.Context(), orderNo); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_order", "order", orderNo, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "order_no": orderNo})
	})

	adm.GET("/redeem-codes", ct.Access.Require("billing:read"), func(c *gin.Context) {
		list, _ := ct.Billing.ListAllRedeemCodesAdmin(c.Request.Context())
		paginateSlice(c, list)
	})

	adm.POST("/redeem-batches", ct.Access.Require("billing:write"), func(c *gin.Context) {
		var body struct {
			BatchNo    string          `json:"batch_no"`
			RewardType string          `json:"reward_type"`
			PlanCode   string          `json:"plan_code"`
			GrantYuan  decimal.Decimal `json:"grant_yuan"`
			Count      int             `json:"count"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		codes, err := ct.Billing.CreateRedeemBatch(c.Request.Context(), body.BatchNo, body.RewardType, body.PlanCode, body.GrantYuan, body.Count)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "create_redeem_batch", "redeem_batch", body.BatchNo, c.ClientIP(), map[string]any{"count": len(codes), "grant_yuan": body.GrantYuan.String()})
		response.OK(c, gin.H{"codes": codes})
	})

	adm.DELETE("/redeem-codes/:id", ct.Access.Require("billing:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Billing.DeleteRedeemCodeAdmin(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_redeem_code", "redeem_code", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.GET("/ledger", ct.Access.Require("billing:read"), func(c *gin.Context) {
		ledger, _ := ct.Billing.ListAllLedger(c.Request.Context())
		paginateSlice(c, ledger)
	})

	adm.GET("/invoices", ct.Access.Require("billing:read"), func(c *gin.Context) {
		list, _ := ct.Billing.ListAllInvoicesAdmin(c.Request.Context())
		paginateSlice(c, list)
	})

	adm.POST("/invoices/:id/issue", ct.Access.Require("billing:write"), func(c *gin.Context) {
		var body struct {
			PDFFileID string `json:"pdf_file_id"`
			PDFBase64 string `json:"pdf_base64"`
			FileName  string `json:"file_name"`
		}
		_ = c.ShouldBindJSON(&body)
		invID := strings.TrimSpace(c.Param("id"))
		allInv, _ := ct.Billing.ListAllInvoicesAdmin(c.Request.Context())
		var target *billing.InvoiceRequest
		for i := range allInv {
			if allInv[i].ID == invID {
				target = &allInv[i]
				break
			}
		}
		if target == nil {
			response.Fail(c, errs.NotFound())
			return
		}

		var pdfBytes []byte
		pdfRef := strings.TrimSpace(body.PDFFileID)
		if b64 := strings.TrimSpace(body.PDFBase64); b64 != "" {
			if comma := strings.IndexByte(b64, ','); comma >= 0 && strings.HasPrefix(b64, "data:") {
				b64 = b64[comma+1:]
			}
			if decoded, dErr := base64.StdEncoding.DecodeString(b64); dErr == nil && len(decoded) > 0 {
				pdfBytes = decoded
			}
		}
		if len(pdfBytes) == 0 && pdfRef == "" {
			pdfBytes = mailer.BuildElectronicInvoicePDF(mailer.InvoicePDFInput{
				InvoiceID:  target.ID,
				OrderNo:    target.OrderNo,
				TitleType:  target.TitleType,
				TitleName:  target.TitleName,
				TaxNo:      target.TaxNo,
				AmountYuan: target.AmountYuan.StringFixed(2),
				Email:      target.Email,
				IssuedAt:   time.Now(),
			})
		}
		if len(pdfBytes) > 0 {
			fName := strings.TrimSpace(body.FileName)
			if fName == "" {
				fName = "HaloCanvas_Invoice_" + target.OrderNo + ".pdf"
			}
			if savedFile, sErr := ct.File.SaveFile(c.Request.Context(), file.SaveFileInput{
				UserPhone:   target.UserPhone,
				Scene:       file.SceneInvoice,
				FolderPath:  "/invoices",
				FileName:    fName,
				ContentType: "application/pdf",
				Data:        pdfBytes,
			}); sErr == nil && savedFile != nil {
				pdfRef = savedFile.SignedURL
			}
		}

		inv, err := ct.Billing.IssueInvoiceAdmin(c.Request.Context(), invID, pdfRef)
		if err != nil {
			response.Fail(c, err)
			return
		}

		reqBase := resolveRequestBaseURL(c, ct.Cfg.AppBaseURL)
		downloadURL := pdfRef
		if strings.HasPrefix(pdfRef, "/") {
			downloadURL = reqBase + pdfRef
		}
		if ct.Mailer != nil && ct.Mailer.Enabled() && strings.TrimSpace(inv.Email) != "" {
			if mErr := ct.Mailer.SendInvoiceEmail(inv.Email, inv.OrderNo, inv.AmountYuan.StringFixed(2), downloadURL, pdfBytes); mErr != nil {
				ct.Billing.SetInvoiceEmailDelivery(c.Request.Context(), inv.ID, false, mErr.Error())
				inv.EmailSent = false
				inv.EmailError = mErr.Error()
			} else {
				ct.Billing.SetInvoiceEmailDelivery(c.Request.Context(), inv.ID, true, "")
				inv.EmailSent = true
				inv.EmailError = ""
			}
		}

		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "issue_invoice", "invoice", inv.ID, c.ClientIP(), map[string]any{
			"order_no":   inv.OrderNo,
			"email_sent": inv.EmailSent,
		})
		response.OK(c, inv)
	})

	adm.DELETE("/invoices/:id", ct.Access.Require("billing:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Billing.DeleteInvoiceAdmin(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_invoice", "invoice", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	// 3. 模型管理（多渠道智能负载均衡 + 公开成本库自动同步 + 全模态调用明细）
	adm.GET("/models/presets", ct.Access.Require("models:read"), func(c *gin.Context) {
		response.OK(c, ct.ModelGW.GetPresets(c.Query("modality")))
	})

	adm.GET("/models/public-benchmarks", ct.Access.Require("models:read"), func(c *gin.Context) {
		response.OK(c, ct.ModelGW.ListPublicBenchmarks(c.Query("modality")))
	})

	adm.GET("/models/pricing-config", ct.Access.Require("models:read"), func(c *gin.Context) {
		response.OK(c, ct.ModelGW.GetPricingSyncConfig())
	})

	adm.PUT("/models/pricing-config", ct.Access.Require("models:write"), func(c *gin.Context) {
		var body struct {
			Config               modelgw.PricingSyncConfig `json:"config"`
			RecalculateFollowing bool                      `json:"recalculate_following"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, updatedModels, err := ct.ModelGW.UpdatePricingSyncConfig(c.Request.Context(), body.Config, body.RecalculateFollowing)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(
			c.GetString(middleware.CtxKeyUserID),
			"update_pricing_sync_config",
			"pricing_config",
			saved.PriceSource,
			c.ClientIP(),
			map[string]any{"updated_models": updatedModels},
		)
		response.OK(c, gin.H{"config": saved, "updated_models": updatedModels})
	})

	adm.POST("/models/sync-preview", ct.Access.Require("models:write"), func(c *gin.Context) {
		refreshRemote := c.Query("refresh_remote") == "1" || strings.EqualFold(c.Query("refresh_remote"), "true")
		preview, err := ct.ModelGW.PreviewPublicPriceSync(c.Request.Context(), refreshRemote)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, preview)
	})

	adm.POST("/models/sync-apply", ct.Access.Require("models:write"), func(c *gin.Context) {
		var body struct {
			ModelKeys []string `json:"model_keys"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		res, err := ct.ModelGW.ApplyPublicPriceSync(c.Request.Context(), body.ModelKeys)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(
			c.GetString(middleware.CtxKeyUserID),
			"apply_public_model_prices",
			"pricing_config",
			res.SourceUsed,
			c.ClientIP(),
			map[string]any{"updated_models": res.UpdatedModels, "model_keys": body.ModelKeys},
		)
		response.OK(c, res)
	})

	adm.GET("/models", ct.Access.Require("models:read"), func(c *gin.Context) {
		list, _ := ct.ModelGW.ListAllModelsAdmin(c.Request.Context())
		if mod := strings.TrimSpace(c.Query("modality")); mod != "" {
			norm := modelgw.NormalizeModality(mod)
			filtered := make([]modelgw.ModelCatalogItem, 0, len(list))
			for _, it := range list {
				if modelgw.NormalizeModality(it.MediaType) == norm {
					filtered = append(filtered, it)
				}
			}
			list = filtered
		}
		paginateSlice(c, list)
	})

	adm.POST("/models", ct.Access.Require("models:write"), func(c *gin.Context) {
		var item modelgw.ModelCatalogItem
		if err := c.ShouldBindJSON(&item); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, err := ct.ModelGW.UpsertModel(c.Request.Context(), item)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_model", "model", saved.ModelKey, c.ClientIP(), nil)
		response.OK(c, saved)
	})

	adm.DELETE("/models/:modelKey", ct.Access.Require("models:write"), func(c *gin.Context) {
		mk := c.Param("modelKey")
		if err := ct.ModelGW.DeleteModel(c.Request.Context(), mk); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_model", "model", mk, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "model_key": mk})
	})

	adm.GET("/providers", ct.Access.Require("models:read"), func(c *gin.Context) {
		list, _ := ct.ModelGW.ListProvidersAdmin(c.Request.Context())
		if mod := strings.TrimSpace(c.Query("modality")); mod != "" {
			norm := modelgw.NormalizeModality(mod)
			filtered := make([]modelgw.ProviderAccount, 0, len(list))
			for _, it := range list {
				if modelgw.NormalizeModality(it.Modality) == norm {
					filtered = append(filtered, it)
				}
			}
			list = filtered
		}
		paginateSlice(c, list)
	})

	adm.POST("/providers", ct.Access.Require("models:write"), func(c *gin.Context) {
		var body struct {
			Account     modelgw.ProviderAccount `json:"account"`
			PlainAPIKey string                  `json:"plain_api_key"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, err := ct.ModelGW.UpsertProvider(c.Request.Context(), body.Account, body.PlainAPIKey)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_provider", "provider", saved.ID, c.ClientIP(), map[string]any{"name": saved.Name, "protocol": saved.ProviderCode})
		response.OK(c, saved)
	})

	adm.DELETE("/providers/:id", ct.Access.Require("models:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.ModelGW.DeleteProvider(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_provider", "provider", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.POST("/providers/:id/test", ct.Access.Require("models:write"), func(c *gin.Context) {
		probe, err := ct.ModelGW.ProbeProvider(c.Request.Context(), c.Param("id"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, probe)
	})

	adm.GET("/tasks", ct.Access.Require("models:read"), func(c *gin.Context) {
		list, _ := ct.Generation.ListAllTasksAdmin(c.Request.Context(), c.Query("status"))
		if mod := strings.TrimSpace(c.Query("modality")); mod != "" {
			norm := modelgw.NormalizeModality(mod)
			filtered := make([]generation.Task, 0, len(list))
			for _, it := range list {
				if modelgw.NormalizeModality(it.MediaType) == norm {
					filtered = append(filtered, it)
				}
			}
			list = filtered
		}
		paginateSlice(c, list)
	})

	adm.POST("/tasks/:id/retry", ct.Access.Require("models:write"), func(c *gin.Context) {
		task, err := ct.Generation.RetryTaskAdmin(c.Request.Context(), c.Param("id"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, task)
	})

	adm.POST("/tasks/:id/refund", ct.Access.Require("models:write"), func(c *gin.Context) {
		if err := ct.Generation.ForceRefundTaskAdmin(c.Request.Context(), c.Param("id")); err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, gin.H{"refunded": true})
	})

	adm.DELETE("/tasks/:id", ct.Access.Require("models:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Generation.DeleteTaskAdmin(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_generation_task", "generation_task", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	// 4. 内容运营
	adm.GET("/prompts", ct.Access.Require("content:read"), func(c *gin.Context) {
		list, _ := ct.Content.ListPrompts(c.Request.Context(), response.Locale(c))
		paginateSlice(c, list)
	})

	adm.POST("/prompts", ct.Access.Require("content:write"), func(c *gin.Context) {
		var tpl content.PromptTemplate
		if err := c.ShouldBindJSON(&tpl); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, _ := ct.Content.UpsertPrompt(c.Request.Context(), tpl)
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_prompt", "prompt_template", saved.ID, c.ClientIP(), map[string]any{"title": saved.Title})
		response.OK(c, saved)
	})

	adm.DELETE("/prompts/:id", ct.Access.Require("content:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Content.DeletePrompt(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_prompt", "prompt_template", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.GET("/prompt-sources", ct.Access.Require("content:read"), func(c *gin.Context) {
		list, _ := ct.Content.ListPromptSources(c.Request.Context())
		paginateSlice(c, list)
	})

	adm.POST("/prompt-sources", ct.Access.Require("content:write"), func(c *gin.Context) {
		var src content.PromptSource
		if err := c.ShouldBindJSON(&src); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, err := ct.Content.UpsertPromptSource(c.Request.Context(), src)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_prompt_source", "prompt_source", saved.ID, c.ClientIP(), map[string]any{"name": saved.Name})
		response.OK(c, saved)
	})

	adm.DELETE("/prompt-sources/:id", ct.Access.Require("content:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Content.DeletePromptSource(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_prompt_source", "prompt_source", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.POST("/prompt-sources/:id/sync", ct.Access.Require("content:write"), func(c *gin.Context) {
		synced, err := ct.Content.SyncPromptSource(c.Request.Context(), c.Param("id"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, synced)
	})

	adm.GET("/moderation", ct.Access.Require("content:read"), func(c *gin.Context) {
		list, _ := ct.Content.ListModerationRecords(c.Request.Context())
		paginateSlice(c, list)
	})

	adm.POST("/moderation/:id/review", ct.Access.Require("content:write"), func(c *gin.Context) {
		var body struct {
			Decision string `json:"decision"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		rec, err := ct.Content.ReviewModerationRecord(c.Request.Context(), c.Param("id"), body.Decision)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, rec)
	})

	adm.DELETE("/moderation/:id", ct.Access.Require("content:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Content.DeleteModerationRecord(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_moderation_record", "moderation_record", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.GET("/announcements", ct.Access.Require("content:read"), func(c *gin.Context) {
		list, _ := ct.Content.ListAnnouncements(c.Request.Context(), response.Locale(c), false)
		paginateSlice(c, list)
	})

	adm.POST("/announcements", ct.Access.Require("content:write"), func(c *gin.Context) {
		var ann content.Announcement
		if err := c.ShouldBindJSON(&ann); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, _ := ct.Content.UpsertAnnouncement(c.Request.Context(), ann)
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_announcement", "announcement", saved.ID, c.ClientIP(), map[string]any{"title": saved.Title})
		response.OK(c, saved)
	})

	adm.DELETE("/announcements/:id", ct.Access.Require("content:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Content.DeleteAnnouncement(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_announcement", "announcement", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.GET("/releases", ct.Access.Require("content:read"), func(c *gin.Context) {
		list, _ := ct.Content.ListReleases(c.Request.Context())
		paginateSlice(c, list)
	})

	adm.POST("/releases", ct.Access.Require("content:write"), func(c *gin.Context) {
		var rel content.AppRelease
		if err := c.ShouldBindJSON(&rel); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, _ := ct.Content.UpsertRelease(c.Request.Context(), rel)
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_release", "release", saved.Version, c.ClientIP(), nil)
		response.OK(c, saved)
	})

	adm.DELETE("/releases/:id", ct.Access.Require("content:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Content.DeleteRelease(c.Request.Context(), id); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_release", "release", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.GET("/community/canvases", ct.Access.Require("content:read"), func(c *gin.Context) {
		list, err := ct.Content.ListCommunityCanvases(c.Request.Context(), content.CommunityListFilter{
			Sort:       c.DefaultQuery("sort", "latest"),
			Category:   c.Query("category"),
			Keyword:    c.Query("q"),
			AdminView:  true,
			StatusOnly: c.Query("status"),
		})
		if err != nil {
			response.Fail(c, err)
			return
		}
		paginateSlice(c, list)
	})

	adm.PATCH("/community/canvases/:id", ct.Access.Require("content:write"), func(c *gin.Context) {
		var body struct {
			IsFeatured *bool   `json:"is_featured"`
			Status     *string `json:"status"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		updated, err := ct.Content.AdminModerateCommunityCanvas(c.Request.Context(), c.Param("id"), body.IsFeatured, body.Status)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "moderate_community_canvas", "community_canvas", updated.ID, c.ClientIP(), map[string]any{
			"is_featured": updated.IsFeatured,
			"status":      updated.Status,
		})
		response.OK(c, updated)
	})

	adm.DELETE("/community/canvases/:id", ct.Access.Require("content:write"), func(c *gin.Context) {
		id := c.Param("id")
		if err := ct.Content.DeleteCommunityCanvas(c.Request.Context(), id, c.GetString(middleware.CtxKeyUserID), true); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_community_canvas", "community_canvas", id, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": id})
	})

	adm.GET("/community/canvases/:id/comments", ct.Access.Require("content:read"), func(c *gin.Context) {
		comments, err := ct.Content.ListCommunityComments(c.Request.Context(), c.Param("id"), c.GetString(middleware.CtxKeyUserID), true)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, comments)
	})

	adm.DELETE("/community/canvases/:id/comments/:commentId", ct.Access.Require("content:write"), func(c *gin.Context) {
		canvasID := c.Param("id")
		commentID := c.Param("commentId")
		if err := ct.Content.DeleteCommunityComment(c.Request.Context(), canvasID, commentID, c.GetString(middleware.CtxKeyUserID), true); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_community_comment", "community_comment", commentID, c.ClientIP(), map[string]any{"canvas_id": canvasID})
		response.OK(c, gin.H{"deleted": true, "comment_id": commentID})
	})

	// 5. 系统管理（手机号主键用户/管理员初始化、密码重置、登录与微信/短信配置、积分调账）
	adm.GET("/auth/settings", ct.Access.Require("system:read"), func(c *gin.Context) {
		response.OK(c, ct.IAM.GetAdminAuthSettings(c.Request.Context()))
	})

	adm.PUT("/auth/settings", ct.Access.Require("system:write"), func(c *gin.Context) {
		var in iam.UpdateAuthSettingsInput
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		updated := ct.IAM.UpdateAdminAuthSettings(c.Request.Context(), in)
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "update_auth_settings", "sys_config", "auth", c.ClientIP(), nil)
		response.OK(c, updated)
	})

	adm.GET("/system/settings", ct.Access.Require("system:read"), func(c *gin.Context) {
		response.OK(c, ct.Admin.GetSystemSettings(c.Request.Context()))
	})

	adm.PUT("/system/settings", ct.Access.Require("system:write"), func(c *gin.Context) {
		var in admin.SystemSettings
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		if reg := strings.TrimSpace(in.PluginRegistryURL); reg != "" {
			parsed, pErr := url.Parse(reg)
			if pErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.HasSuffix(strings.ToLower(parsed.Path), ".json") {
				response.Fail(c, errs.New(errs.CodePluginRegistryInvalid, http.StatusBadRequest, nil))
				return
			}
		}
		if docURL := strings.TrimSpace(in.DocsURL); docURL != "" {
			parsed, pErr := url.Parse(docURL)
			if pErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
				response.Fail(c, errs.New(errs.CodeDocsURLInvalid, http.StatusBadRequest, nil))
				return
			}
		}
		saved := ct.Admin.UpdateSystemSettings(c.Request.Context(), in)
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "update_system_settings", "sys_config", saved.UploadMode, c.ClientIP(), nil)
		response.OK(c, saved)
	})

	adm.GET("/users", ct.Access.Require("system:read"), func(c *gin.Context) {
		list, _ := ct.IAM.ListUsers(c.Request.Context(), c.Query("q"))
		paginateSlice(c, list)
	})

	adm.POST("/users", ct.Access.Require("system:write"), func(c *gin.Context) {
		var body struct {
			Phone    string `json:"phone"`
			Password string `json:"password"`
			Nickname string `json:"nickname"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		created, err := ct.IAM.CreateUserAdmin(c.Request.Context(), body.Phone, body.Password, body.Nickname)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "create_user", "user", created.Phone, c.ClientIP(), nil)
		response.OK(c, created)
	})

	adm.DELETE("/users/:phone", ct.Access.Require("system:write"), func(c *gin.Context) {
		operatorPhone := c.GetString(middleware.CtxKeyUserID)
		targetPhone := strings.TrimSpace(c.Param("phone"))
		if err := ct.IAM.ValidateRoleGrant(
			operatorPhone,
			c.GetString(middleware.CtxKeyRole),
			"user",
			nil,
			targetPhone,
		); err != nil {
			response.Fail(c, err)
			return
		}
		if ct.Billing.HasPaidOrders(c.Request.Context(), targetPhone) {
			response.Fail(c, errs.Conflict(errs.CodePaidOrderProtected, nil))
			return
		}
		if err := ct.IAM.DeleteUserAdmin(c.Request.Context(), operatorPhone, targetPhone); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Billing.PurgeUnpaidUserBilling(c.Request.Context(), targetPhone)
		ct.Admin.RecordAudit(operatorPhone, "delete_user", "user", targetPhone, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "phone": targetPhone})
	})

	adm.POST("/users/:phone/reset-password", ct.Access.Require("system:write"), func(c *gin.Context) {
		var body struct {
			NewPassword string `json:"new_password"`
		}
		_ = c.ShouldBindJSON(&body)
		targetPhone := c.Param("phone")
		if err := ct.IAM.ResetUserPasswordAdmin(c.Request.Context(), targetPhone, body.NewPassword); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "reset_user_password", "user", targetPhone, c.ClientIP(), nil)
		response.OK(c, gin.H{"reset": true, "phone": targetPhone})
	})

	adm.POST("/users/:phone/adjust-credits", ct.Access.Require("system:write"), func(c *gin.Context) {
		var body struct {
			DeltaYuan decimal.Decimal `json:"delta_yuan"`
			Remark    string          `json:"remark"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		targetPhone := c.Param("phone")
		wallet, err := ct.Billing.AdminAdjustBalance(c.Request.Context(), targetPhone, body.DeltaYuan, body.Remark)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "adjust_user_balance", "user", targetPhone, c.ClientIP(), map[string]any{"delta_yuan": body.DeltaYuan.String(), "remark": body.Remark})
		response.OK(c, wallet)
	})

	adm.GET("/admins", ct.Access.Require("system:read"), func(c *gin.Context) {
		list, _ := ct.IAM.ListAdmins(c.Request.Context())
		paginateSlice(c, list)
	})

	adm.POST("/admins", ct.Access.Require("system:write"), func(c *gin.Context) {
		var body struct {
			Phone    string `json:"phone"`
			Password string `json:"password"`
			Name     string `json:"name"`
			Role     string `json:"role"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		admUser, err := ct.IAM.CreateAdminAccount(c.Request.Context(), body.Phone, body.Password, body.Name, body.Role)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "create_admin", "admin_user", admUser.Phone, c.ClientIP(), map[string]any{"role": admUser.Role})
		response.OK(c, admUser)
	})

	// Casbin RBAC 角色与权限树管理（仅管控 admin / user 等系统角色，与会员商业订阅彻底解耦）
	adm.GET("/permissions", ct.Access.Require("system:read"), func(c *gin.Context) {
		response.OK(c, opregistry.Default.All())
	})

	adm.GET("/roles", ct.Access.Require("system:read"), func(c *gin.Context) {
		roles, err := ct.IAM.ListRoles(c.Request.Context())
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, roles)
	})

	adm.POST("/roles", ct.Access.Require("system:write"), func(c *gin.Context) {
		var in iam.UpsertRoleInput
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		if err := ct.IAM.ValidateRoleGrant(
			c.GetString(middleware.CtxKeyUserID),
			c.GetString(middleware.CtxKeyRole),
			in.Code,
			in.Permissions,
			"",
		); err != nil {
			response.Fail(c, err)
			return
		}
		saved, err := ct.IAM.UpsertRole(c.Request.Context(), in)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_role", "sys_role", saved.Code, c.ClientIP(), map[string]any{"name": saved.Name})
		response.OK(c, saved)
	})

	adm.PUT("/roles/:code/permissions", ct.Access.Require("system:write"), func(c *gin.Context) {
		var body struct {
			Permissions []string `json:"permissions"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		if err := ct.IAM.ValidateRoleGrant(
			c.GetString(middleware.CtxKeyUserID),
			c.GetString(middleware.CtxKeyRole),
			c.Param("code"),
			body.Permissions,
			"",
		); err != nil {
			response.Fail(c, err)
			return
		}
		updated, err := ct.IAM.UpdateRolePermissions(c.Request.Context(), c.Param("code"), body.Permissions)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "update_role_permissions", "sys_role", updated.Code, c.ClientIP(), map[string]any{"perm_count": len(updated.Permissions)})
		response.OK(c, updated)
	})

	adm.DELETE("/roles/:code", ct.Access.Require("system:write"), func(c *gin.Context) {
		roleCode := c.Param("code")
		if err := ct.IAM.ValidateRoleGrant(
			c.GetString(middleware.CtxKeyUserID),
			c.GetString(middleware.CtxKeyRole),
			roleCode,
			nil,
			"",
		); err != nil {
			response.Fail(c, err)
			return
		}
		if err := ct.IAM.DeleteRole(c.Request.Context(), roleCode); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_role", "sys_role", roleCode, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "code": roleCode})
	})

	adm.PUT("/users/:phone/role", ct.Access.Require("system:write"), func(c *gin.Context) {
		var body struct {
			Role string `json:"role"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		if err := ct.IAM.ValidateRoleGrant(
			c.GetString(middleware.CtxKeyUserID),
			c.GetString(middleware.CtxKeyRole),
			body.Role,
			nil,
			c.Param("phone"),
		); err != nil {
			response.Fail(c, err)
			return
		}
		updated, err := ct.IAM.SetUserRole(c.Request.Context(), c.Param("phone"), body.Role)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "set_user_role", "user", updated.Phone, c.ClientIP(), map[string]any{"role": updated.Role})
		response.OK(c, updated)
	})

	// 统一文件树巡检与治理（只落库 file_id 与纯 ASCII object_key，下发整点对齐 HMAC 签名链接）
	adm.GET("/files/tree", ct.Access.Require("system:read"), func(c *gin.Context) {
		tree, err := ct.File.BuildFileTree(c.Request.Context(), c.Query("phone"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, tree)
	})

	adm.GET("/files", ct.Access.Require("system:read"), func(c *gin.Context) {
		list, err := ct.File.ListFiles(c.Request.Context(), c.Query("phone"), c.Query("scene"), c.Query("folder"))
		if err != nil {
			response.Fail(c, err)
			return
		}
		paginateSlice(c, list)
	})

	adm.DELETE("/files/:fileId", ct.Access.Require("system:write"), func(c *gin.Context) {
		fileID := c.Param("fileId")
		if err := ct.File.DeleteFile(c.Request.Context(), c.GetString(middleware.CtxKeyUserID), true, fileID); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_unified_file", "upload_file", fileID, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "file_id": fileID})
	})

	// 数据字典管理（任何已登录后台成员均可拉取激活字典项供下拉选择器使用；增删改受 system:read / system:write 管控）
	adm.GET("/dicts/options", ct.Access.RequireUser(), func(c *gin.Context) {
		response.OK(c, ct.Admin.GetActiveDictOptionsMap(c.Request.Context()))
	})

	adm.GET("/dicts", ct.Access.Require("system:read"), func(c *gin.Context) {
		list, _ := ct.Admin.ListDictTypes(c.Request.Context())
		paginateSlice(c, list)
	})

	adm.POST("/dicts", ct.Access.Require("system:write"), func(c *gin.Context) {
		var in admin.DictType
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		saved, err := ct.Admin.UpsertDictType(c.Request.Context(), in)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_dict_type", "sys_dict_type", saved.Code, c.ClientIP(), map[string]any{"name": saved.Name})
		response.OK(c, saved)
	})

	adm.DELETE("/dicts/:code", ct.Access.Require("system:write"), func(c *gin.Context) {
		code := c.Param("code")
		if err := ct.Admin.DeleteDictType(c.Request.Context(), code); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_dict_type", "sys_dict_type", code, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "code": code})
	})

	adm.GET("/dicts/:code/items", ct.Access.Require("system:read"), func(c *gin.Context) {
		list, _ := ct.Admin.ListDictItems(c.Request.Context(), c.Param("code"), false)
		paginateSlice(c, list)
	})

	adm.POST("/dicts/:code/items", ct.Access.Require("system:write"), func(c *gin.Context) {
		var in admin.DictItem
		if err := c.ShouldBindJSON(&in); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		in.DictCode = c.Param("code")
		saved, err := ct.Admin.UpsertDictItem(c.Request.Context(), in)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_dict_item", "sys_dict_item", saved.DictCode+":"+saved.ItemValue, c.ClientIP(), map[string]any{"label": saved.ItemLabel})
		response.OK(c, saved)
	})

	adm.DELETE("/dicts/:code/items/:itemId", ct.Access.Require("system:write"), func(c *gin.Context) {
		code := c.Param("code")
		itemID := c.Param("itemId")
		if err := ct.Admin.DeleteDictItem(c.Request.Context(), code, itemID); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "delete_dict_item", "sys_dict_item", code+":"+itemID, c.ClientIP(), nil)
		response.OK(c, gin.H{"deleted": true, "id": itemID})
	})

	adm.GET("/audit-logs", ct.Access.Require("system:read"), func(c *gin.Context) {
		list, _ := ct.Admin.ListAuditLogs(c.Request.Context())
		paginateSlice(c, list)
	})
}
