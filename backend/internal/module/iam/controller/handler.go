package controller

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/infrastructure/payment"
	"halo-canvas/internal/infrastructure/storage"
	"halo-canvas/internal/middleware"
	"halo-canvas/internal/module/iam/dto"
	"halo-canvas/internal/module/iam/service"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/bind"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/opregistry"
	"halo-canvas/internal/shared/ratelimit"
	"halo-canvas/internal/shared/response"
)

type Handler struct {
	svc         *service.Service
	access      *middleware.Access
	settings    systemcontract.SettingsReader
	audit       systemcontract.AuditRecorder
	smsLimiter  *ratelimit.Limiter
	authLimiter *ratelimit.Limiter
	storageReg  *storage.Registry
	paymentReg  *payment.Registry
}

func NewHandler(
	svc *service.Service,
	access *middleware.Access,
	settings systemcontract.SettingsReader,
	audit systemcontract.AuditRecorder,
	smsLimiter *ratelimit.Limiter,
	storageReg *storage.Registry,
	paymentReg *payment.Registry,
) *Handler {
	return &Handler{
		svc:         svc,
		access:      access,
		settings:    settings,
		audit:       audit,
		smsLimiter:  smsLimiter,
		authLimiter: ratelimit.New(20, time.Minute),
		storageReg:  storageReg,
		paymentReg:  paymentReg,
	}
}

func (h *Handler) AttachAuthLimiter(lim *ratelimit.Limiter) {
	if h != nil && lim != nil {
		h.authLimiter = lim
	}
}

func (h *Handler) allowAuthAttempt(c *gin.Context, scope, account string) bool {
	if h == nil || h.authLimiter == nil {
		return true
	}
	now := time.Now()
	if !h.authLimiter.Allow("auth_ip:"+scope+":"+c.ClientIP(), now) {
		return false
	}
	cleanAcct := strings.ToLower(strings.TrimSpace(account))
	if cleanAcct != "" && !h.authLimiter.Allow("auth_acct:"+scope+":"+cleanAcct, now) {
		return false
	}
	return true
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

// ---------------- Public Client Authentication Endpoints ----------------

func (h *Handler) GetPublicConfig(c *gin.Context) {
	pub := h.svc.GetPublicAuthConfig(c.Request.Context())
	storageDriver := "local"
	if h.storageReg != nil {
		storageDriver = h.storageReg.DefaultDriverName()
	}
	channels := []string{}
	if h.paymentReg != nil {
		if got := h.paymentReg.AvailableChannels(); got != nil {
			channels = got
		}
	}
	var docsURL, supportContact string
	displayMode := "credits"
	creditsPerYuan := "100"
	if h.settings != nil {
		sys := h.settings.GetSystemSettings(c.Request.Context())
		docsURL = sys.DocsURL
		supportContact = sys.SupportContact
		if sys.BillingDisplayMode != "" {
			displayMode = sys.BillingDisplayMode
		}
		if sys.CreditsPerYuan.IsPositive() {
			creditsPerYuan = sys.CreditsPerYuan.String()
		}
	}
	response.OK(c, dto.PublicConfigResponse{
		RegisterEnabled:     pub.RegisterEnabled,
		SMSLoginEnabled:     pub.SMSLoginEnabled,
		WeChatLoginEnabled:  pub.WeChatLoginEnabled,
		WeChatWebConfigured: pub.WeChatWebConfigured,
		WeChatAppConfigured: pub.WeChatAppConfigured,
		WeChatAppID:         pub.WeChatAppID,
		WeChatRedirectURI:   pub.WeChatRedirectURI,
		AdminInitialized:    pub.AdminInitialized,
		StorageDriver:       storageDriver,
		DocsURL:             docsURL,
		SupportContact:      supportContact,
		BillingDisplayMode:  displayMode,
		CreditsPerYuan:      creditsPerYuan,
		PaymentChannels:     channels,
	})
}

func (h *Handler) Bootstrap(c *gin.Context) {
	var req dto.BootstrapRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	res, err := h.svc.BootstrapAccounts(c.Request.Context(), service.BootstrapInput{
		AdminPhone:       req.AdminPhone,
		AdminPassword:    req.AdminPassword,
		AdminName:        req.AdminName,
		InitUserPhone:    req.InitUserPhone,
		InitUserPassword: req.InitUserPassword,
		InitUserName:     req.InitUserName,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) LoginByPassword(c *gin.Context) {
	var req dto.PasswordLoginRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	phone := strings.TrimSpace(req.Phone)
	if phone == "" {
		phone = strings.TrimSpace(req.Account)
	}
	if phone == "" {
		phone = strings.TrimSpace(req.Username)
	}
	if !h.allowAuthAttempt(c, "login", phone) {
		response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
		return
	}
	res, err := h.svc.LoginByPassword(c.Request.Context(), phone, req.Password, response.Locale(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	if !h.allowAuthAttempt(c, "register", req.Phone) {
		response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
		return
	}
	loc := req.Locale
	if loc == "" {
		loc = response.Locale(c)
	}
	res, err := h.svc.RegisterByPhone(c.Request.Context(), service.RegisterInput{
		Phone:            req.Phone,
		Password:         req.Password,
		Nickname:         req.Nickname,
		SMSCode:          req.SMSCode,
		WeChatBindTicket: req.WeChatBindTicket,
		Locale:           loc,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) SendSMS(c *gin.Context) {
	if h.smsLimiter != nil && !h.smsLimiter.Allow("sms_ip:"+c.ClientIP(), time.Now()) {
		response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
		return
	}
	var req dto.SMSSendRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	cooldown, err := h.svc.SendSMSCode(c.Request.Context(), req.Phone)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.SMSSendResponse{CooldownSeconds: cooldown})
}

func (h *Handler) LoginBySMS(c *gin.Context) {
	var req dto.SMSLoginRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	if !h.allowAuthAttempt(c, "login_sms", req.Phone) {
		response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
		return
	}
	res, err := h.svc.LoginBySMS(c.Request.Context(), req.Phone, req.Code, response.Locale(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) WeChatQRCode(c *gin.Context) {
	qr, err := h.svc.BuildWeChatQRCode(c.Request.Context(), c.Query("redirect_uri"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, qr)
}

func (h *Handler) WeChatStatus(c *gin.Context) {
	st, err := h.svc.CheckWeChatScanStatus(c.Request.Context(), c.Query("state"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, st)
}

func (h *Handler) WeChatCallbackHTML(c *gin.Context) {
	_, err := h.svc.HandleWeChatCallback(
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
}

func (h *Handler) WeChatCallbackJSON(c *gin.Context) {
	var req dto.WeChatCallbackRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	res, err := h.svc.HandleWeChatCallback(c.Request.Context(), req.Code, req.State, req.LoginType, response.Locale(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) WeChatBind(c *gin.Context) {
	var req dto.WeChatBindRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	if !h.allowAuthAttempt(c, "wechat_bind", req.Phone) {
		response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
		return
	}
	loc := req.Locale
	if loc == "" {
		loc = response.Locale(c)
	}
	res, err := h.svc.BindWeChatPhone(c.Request.Context(), service.WeChatBindInput{
		BindTicket: req.BindTicket,
		Phone:      req.Phone,
		Password:   req.Password,
		SMSCode:    req.SMSCode,
		Nickname:   req.Nickname,
		Locale:     loc,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

// ---------------- Authenticated Client Self Profile ----------------

func (h *Handler) Logout(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	if err := h.svc.LogoutSession(c.Request.Context(), actor.UserID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"logged_out": true})
}

func (h *Handler) GetMyProfile(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	u, err := h.svc.GetUser(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, u)
}

func (h *Handler) UpdateMyLocale(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	var req dto.UpdateLocaleRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	u, err := h.svc.UpdateLocale(c.Request.Context(), actor.UserID, req.Locale)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, u)
}

func (h *Handler) UpdateMyProfile(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	var req dto.UpdateProfileRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSpace(req.Nickname)
	}
	saved, err := h.svc.UpdateMyProfile(c.Request.Context(), actor.UserID, service.UpdateProfileInput{
		Name:      name,
		Signature: req.Signature,
		Avatar:    req.Avatar,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, saved)
}

func (h *Handler) ChangeMyPassword(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	var req dto.ChangePasswordRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	if err := h.svc.ChangeMyPassword(c.Request.Context(), actor.UserID, req.CurrentPassword, req.NewPassword); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "change_self_password", "user", actor.UserID, c.ClientIP(), nil)
	}
	response.OK(c, gin.H{"changed": true})
}

func (h *Handler) SendMyPhoneChangeCode(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	if h.smsLimiter != nil && !h.smsLimiter.Allow("sms_change:"+actor.UserID, time.Now()) {
		response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
		return
	}
	var req dto.SendPhoneChangeCodeRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	cooldown, err := h.svc.SendMyPhoneChangeCode(c.Request.Context(), actor.UserID, req.Phone, req.Password)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.SMSSendResponse{CooldownSeconds: cooldown})
}

func (h *Handler) ChangeMyPhone(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	var req dto.ChangePhoneRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	if err := h.svc.ChangeMyPhone(c.Request.Context(), actor.UserID, req.Phone, req.Code); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "change_self_phone", "user", actor.UserID, c.ClientIP(), gin.H{"new_phone": strings.TrimSpace(req.Phone)})
	}
	response.OK(c, gin.H{"changed": true})
}

// ---------------- Admin Auth, Users & Casbin RBAC Endpoints ----------------

func (h *Handler) AdminLogin(c *gin.Context) {
	var req dto.PasswordLoginRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	phone := strings.TrimSpace(req.Phone)
	if phone == "" {
		phone = strings.TrimSpace(req.Username)
	}
	if phone == "" {
		phone = strings.TrimSpace(req.Account)
	}
	if !h.allowAuthAttempt(c, "admin_login", phone) {
		response.Fail(c, errs.New(errs.CodeRateLimited, http.StatusTooManyRequests, nil))
		return
	}
	res, err := h.svc.AdminLogin(c.Request.Context(), phone, req.Password)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) AdminLogout(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok || actor.UserID == "" {
		response.Fail(c, errs.Unauthorized())
		return
	}
	if err := h.svc.LogoutSession(c.Request.Context(), actor.UserID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"logged_out": true})
}

func (h *Handler) AdminMe(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	prof, err := h.svc.GetAdminProfile(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, prof)
}

func (h *Handler) AdminGetAuthSettings(c *gin.Context) {
	response.OK(c, h.svc.GetAdminAuthSettings(c.Request.Context()))
}

func (h *Handler) AdminUpdateAuthSettings(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpdateAuthSettingsRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	updated := h.svc.UpdateAdminAuthSettings(c.Request.Context(), service.UpdateAuthSettingsInput{
		RegisterEnabled: req.RegisterEnabled,
	})
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "update_auth_settings", "sys_config", "auth", c.ClientIP(), nil)
	}
	response.OK(c, updated)
}

func (h *Handler) AdminListUsers(c *gin.Context) {
	kw := strings.TrimSpace(c.Query("q"))
	if kw == "" {
		kw = strings.TrimSpace(c.Query("keyword"))
	}
	if kw == "" {
		kw = strings.TrimSpace(c.Query("phone"))
	}
	list, err := h.svc.ListUsers(c.Request.Context(), kw)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if roleFilter := strings.TrimSpace(c.Query("role")); roleFilter != "" {
		filtered := make([]service.User, 0, len(list))
		for _, u := range list {
			if u.Role == roleFilter {
				filtered = append(filtered, u)
			}
		}
		list = filtered
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminCreateUser(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.CreateUserAdminRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	nick := strings.TrimSpace(req.Nickname)
	if nick == "" {
		nick = strings.TrimSpace(req.Name)
	}
	role := strings.TrimSpace(req.Role)
	if role != "" && role != "user" {
		adminCreated, aErr := h.svc.CreateAdminAccount(c.Request.Context(), actor.UserID, req.Phone, req.Password, nick, role)
		if aErr != nil {
			response.Fail(c, aErr)
			return
		}
		if h.audit != nil {
			h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "create_user", "user", adminCreated.ID, c.ClientIP(), map[string]any{"phone": adminCreated.Phone, "role": adminCreated.Role})
		}
		response.OK(c, adminCreated)
		return
	}
	created, err := h.svc.CreateUserAdmin(c.Request.Context(), req.Phone, req.Password, nick)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "create_user", "user", created.ID, c.ClientIP(), map[string]any{"phone": created.Phone, "role": created.Role})
	}
	response.OK(c, created)
}

func (h *Handler) AdminDeleteUser(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	deleted, err := h.svc.DeleteUserAdmin(c.Request.Context(), actor.UserID, c.Param("id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_user", "user", deleted.ID, c.ClientIP(), map[string]any{"phone": deleted.Phone})
	}
	response.OK(c, dto.ActionResultResponse{
		Deleted: true,
		ID:      deleted.ID,
		Phone:   deleted.Phone,
	})
}

func (h *Handler) AdminResetUserPassword(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.ResetPasswordRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	newPwd := req.NewPassword
	if strings.TrimSpace(newPwd) == "" {
		newPwd = req.Password
	}
	updated, err := h.svc.ResetUserPasswordAdmin(c.Request.Context(), actor.UserID, c.Param("id"), newPwd)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "reset_user_password", "user", updated.ID, c.ClientIP(), map[string]any{"phone": updated.Phone})
	}
	response.OK(c, dto.ActionResultResponse{
		Reset: true,
		ID:    updated.ID,
		Phone: updated.Phone,
	})
}

func (h *Handler) AdminAdjustUserCredits(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.AdjustCreditsRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	wallet, target, err := h.svc.AdjustUserCreditsAdmin(c.Request.Context(), actor.UserID, c.Param("id"), req.DeltaYuan, req.Remark)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "adjust_user_balance", "user", target.ID, c.ClientIP(), map[string]any{
			"phone":      target.Phone,
			"delta_yuan": req.DeltaYuan.String(),
			"remark":     req.Remark,
		})
	}
	response.OK(c, wallet)
}

func (h *Handler) AdminSetUserRole(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.SetUserRoleRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	updated, err := h.svc.SetUserRole(c.Request.Context(), actor.UserID, c.Param("id"), req.Role)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "set_user_role", "user", updated.ID, c.ClientIP(), map[string]any{
			"phone": updated.Phone,
			"role":  updated.Role,
		})
	}
	response.OK(c, updated)
}

func (h *Handler) AdminUpdateUserStatus(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpdateUserStatusRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	updated, err := h.svc.SetUserStatusAdmin(c.Request.Context(), actor.UserID, c.Param("id"), req.Status)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "update_user_status", "user", updated.ID, c.ClientIP(), map[string]any{
			"phone":  updated.Phone,
			"status": updated.Status,
		})
	}
	response.OK(c, updated)
}

func (h *Handler) AdminListAdmins(c *gin.Context) {
	list, err := h.svc.ListAdmins(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminCreateAdmin(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.CreateAdminRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	created, err := h.svc.CreateAdminAccount(c.Request.Context(), actor.UserID, req.Phone, req.Password, req.Name, req.Role)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "create_admin", "user", created.ID, c.ClientIP(), map[string]any{
			"phone": created.Phone,
			"role":  created.Role,
		})
	}
	response.OK(c, created)
}

func (h *Handler) AdminListPermissions(c *gin.Context) {
	response.OK(c, opregistry.Default.All())
}

func (h *Handler) AdminListRoles(c *gin.Context) {
	roles, err := h.svc.ListRoles(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, roles)
}

func (h *Handler) AdminUpsertRole(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpsertRoleRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	saved, err := h.svc.UpsertRole(c.Request.Context(), actor.UserID, service.UpsertRoleInput{
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
		Permissions: req.Permissions,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "upsert_role", "sys_role", saved.Code, c.ClientIP(), map[string]any{"name": saved.Name})
	}
	response.OK(c, saved)
}

func (h *Handler) AdminUpdateRolePermissions(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	var req dto.UpdateRolePermsRequest
	if err := bind.JSON(c, &req); err != nil {
		response.Fail(c, err)
		return
	}
	updated, err := h.svc.UpdateRolePermissions(c.Request.Context(), actor.UserID, c.Param("code"), req.Permissions)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "update_role_permissions", "sys_role", updated.Code, c.ClientIP(), map[string]any{"perm_count": len(updated.Permissions)})
	}
	response.OK(c, updated)
}

func (h *Handler) AdminDeleteRole(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	roleCode := c.Param("code")
	if err := h.svc.DeleteRole(c.Request.Context(), actor.UserID, roleCode); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_role", "sys_role", roleCode, c.ClientIP(), nil)
	}
	response.OK(c, dto.ActionResultResponse{Deleted: true, Code: roleCode})
}
