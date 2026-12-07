package router

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/middleware"
	"github.com/halocanvas/halo-canvas/backend/internal/module/billing"
	"github.com/halocanvas/halo-canvas/backend/internal/module/content"
	"github.com/halocanvas/halo-canvas/backend/internal/module/iam"
	"github.com/halocanvas/halo-canvas/backend/internal/module/modelgw"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/response"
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

	adm.GET("/subscriptions", ct.Access.Require("billing:read"), func(c *gin.Context) {
		subs, _ := ct.Billing.ListAllSubscriptions(c.Request.Context())
		paginateSlice(c, subs)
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
		if err := ct.Billing.RefundOrderClawback(c.Request.Context(), c.Param("orderNo"), body.Reason); err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "refund_order_clawback", "order", c.Param("orderNo"), c.ClientIP(), map[string]any{"reason": body.Reason})
		response.OK(c, gin.H{"refunded": true})
	})

	adm.GET("/redeem-codes", ct.Access.Require("billing:read"), func(c *gin.Context) {
		list, _ := ct.Billing.ListAllRedeemCodesAdmin(c.Request.Context())
		paginateSlice(c, list)
	})

	adm.POST("/redeem-batches", ct.Access.Require("billing:write"), func(c *gin.Context) {
		var body struct {
			BatchNo      string `json:"batch_no"`
			RewardType   string `json:"reward_type"`
			PlanCode     string `json:"plan_code"`
			GrantCredits int64  `json:"grant_credits"`
			ValidDays    int    `json:"valid_days"`
			Count        int    `json:"count"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		codes, err := ct.Billing.CreateRedeemBatch(c.Request.Context(), body.BatchNo, body.RewardType, body.PlanCode, body.GrantCredits, body.ValidDays, body.Count)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "create_redeem_batch", "redeem_batch", body.BatchNo, c.ClientIP(), map[string]any{"count": len(codes)})
		response.OK(c, gin.H{"codes": codes})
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
		}
		_ = c.ShouldBindJSON(&body)
		inv, err := ct.Billing.IssueInvoiceAdmin(c.Request.Context(), c.Param("id"), body.PDFFileID)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "issue_invoice", "invoice", inv.ID, c.ClientIP(), nil)
		response.OK(c, inv)
	})

	// 3. 模型管理
	adm.GET("/models", ct.Access.Require("models:read"), func(c *gin.Context) {
		list, _ := ct.ModelGW.ListAllModelsAdmin(c.Request.Context())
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

	adm.GET("/providers", ct.Access.Require("models:read"), func(c *gin.Context) {
		list, _ := ct.ModelGW.ListProvidersAdmin(c.Request.Context())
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
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "upsert_provider", "provider", saved.ID, c.ClientIP(), nil)
		response.OK(c, saved)
	})

	adm.GET("/tasks", ct.Access.Require("models:read"), func(c *gin.Context) {
		list, _ := ct.Generation.ListAllTasksAdmin(c.Request.Context(), c.Query("status"))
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
		response.OK(c, saved)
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
		response.OK(c, saved)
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
			Bucket string `json:"bucket"`
			Delta  int64  `json:"delta"`
			Remark string `json:"remark"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, errs.BadRequest())
			return
		}
		targetPhone := c.Param("phone")
		wallet, err := ct.Billing.AdminAdjustCredits(c.Request.Context(), targetPhone, body.Bucket, body.Delta, body.Remark)
		if err != nil {
			response.Fail(c, err)
			return
		}
		ct.Admin.RecordAudit(c.GetString(middleware.CtxKeyUserID), "adjust_user_credits", "user", targetPhone, c.ClientIP(), map[string]any{"bucket": body.Bucket, "delta": body.Delta, "remark": body.Remark})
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

	adm.GET("/audit-logs", ct.Access.Require("system:read"), func(c *gin.Context) {
		list, _ := ct.Admin.ListAuditLogs(c.Request.Context())
		paginateSlice(c, list)
	})
}
