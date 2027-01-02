package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casbin/casbin/v3"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/bcrypt"
	"halo-canvas/internal/config"
	"halo-canvas/internal/infrastructure/redisstore"
	"halo-canvas/internal/infrastructure/sms"
	billingcontract "halo-canvas/internal/module/billing/contract"
	filecontract "halo-canvas/internal/module/file/contract"
	iamcontract "halo-canvas/internal/module/iam/contract"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/crypto"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/i18n"
	"halo-canvas/internal/shared/uuidv7"
)

const compactWeChatQrCSS = `.impowerBox .qrcode{width:184px;margin-top:0;border:0;box-shadow:none;}.impowerBox .title,.impowerBox .info,.impowerBox .status{display:none;}.wrp_code{margin-top:0;}`

type wechatBindTicket struct {
	OpenID    string    `json:"open_id"`
	UnionID   string    `json:"union_id"`
	Nickname  string    `json:"nickname"`
	ExpiresAt time.Time `json:"expires_at"`
}

type wechatScanSession struct {
	Result    *WeChatCallbackResult `json:"result"`
	ExpiresAt time.Time             `json:"expires_at"`
}

type Service struct {
	mu                sync.RWMutex
	extMu             sync.RWMutex
	cfg               config.Config
	store             Store
	redis             *redisstore.Client
	smsSender         *sms.Sender
	otpStore          *sms.OTPStore
	wxClient          WeChatClient
	billing           billingcontract.Service
	files             filecontract.Service
	settings          systemcontract.SettingsReader
	registerEnabled   bool
	roles             map[string]*RoleRecord
	enforcer          *casbin.SyncedEnforcer
	wechatStates      map[string]time.Time
	wechatScanResults map[string]wechatScanSession
	wechatBindTickets map[string]wechatBindTicket
}

var (
	_ iamcontract.SessionResolver = (*Service)(nil)
	_ iamcontract.Directory       = (*Service)(nil)
)

func New(
	cfg config.Config,
	store Store,
	smsSender *sms.Sender,
	redisCli *redisstore.Client,
	wxClient WeChatClient,
	billing billingcontract.Service,
	settings systemcontract.SettingsReader,
) *Service {
	if smsSender == nil {
		smsSender = sms.NewSender(cfg.SMS)
	}
	otp := sms.NewOTPStore()
	if redisCli != nil {
		otp.AttachRedis(redisCli)
	}
	s := &Service{
		cfg:               cfg,
		store:             store,
		redis:             redisCli,
		smsSender:         smsSender,
		otpStore:          otp,
		wxClient:          wxClient,
		billing:           billing,
		settings:          settings,
		registerEnabled:   true,
		roles:             make(map[string]*RoleRecord),
		enforcer:          newCasbinEnforcer(),
		wechatStates:      make(map[string]time.Time),
		wechatScanResults: make(map[string]wechatScanSession),
		wechatBindTickets: make(map[string]wechatBindTicket),
	}

	ctx := context.Background()
	if store != nil {
		if regEnabled, ok, err := store.LoadRegisterEnabled(ctx); err == nil && ok {
			s.registerEnabled = regEnabled
		}
	}
	s.initBaselineRolesAndPolicies(ctx)
	s.seedEnvAccounts(ctx)
	return s
}

func (s *Service) seedEnvAccounts(ctx context.Context) {
	if s.store == nil {
		return
	}
	s.seedSingleEnvAccount(ctx, SeedUserSuperAdminID, s.cfg.AdminPhone, s.cfg.AdminPassword, s.cfg.AdminName, "系统管理员", "admin")
	s.seedSingleEnvAccount(ctx, SeedUserCreatorID, s.cfg.InitUserPhone, s.cfg.InitUserPassword, s.cfg.InitUserName, "默认创作者", "user")

	// Migrate any legacy phone-keyed Casbin g-rules to user.ID UUIDv7
	if users, err := s.store.ListUsers(ctx, ""); err == nil {
		for _, u := range users {
			existingUIDRoles, _ := s.enforcer.GetRolesForUser(u.ID)
			if len(existingUIDRoles) == 0 {
				legacyRoles, _ := s.enforcer.GetRolesForUser(u.Phone)
				if len(legacyRoles) > 0 {
					for _, sub := range legacyRoles {
						_, _ = s.enforcer.AddGroupingPolicy(u.ID, sub)
					}
					_, _ = s.enforcer.RemoveFilteredGroupingPolicy(0, u.Phone)
				} else {
					_, _ = s.enforcer.AddGroupingPolicy(u.ID, "role:user")
				}
			}
		}
	}
}

func (s *Service) seedSingleEnvAccount(ctx context.Context, seedID, rawPhone, rawPass, rawName, fallbackName, roleCode string) {
	phone := strings.TrimSpace(rawPhone)
	pass := strings.TrimSpace(rawPass)
	if !IsValidPhone(phone) || pass == "" {
		return
	}
	existing, err := s.store.GetUserByPhone(ctx, phone)
	if err == nil && existing != nil {
		if roles, _ := s.enforcer.GetRolesForUser(existing.ID); len(roles) == 0 || roleCode == "admin" {
			s.assignUserRoleCasbinLocked(existing.ID, existing.Phone, roleCode)
		}
		s.onNewUserProvisioned(ctx, existing.ID)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return
	}
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = fallbackName
	}
	uid := seedID
	if !uuidv7.IsValid(uid) {
		uid = uuidv7.New()
	}
	saved, err := s.store.SaveUser(ctx, User{
		ID:              uid,
		Phone:           phone,
		Nickname:        name,
		PreferredLocale: i18n.LocaleZhCN,
		Status:          "active",
		CreatedAt:       time.Now(),
		PasswordHash:    string(hash),
	})
	if err != nil || saved == nil {
		return
	}
	s.assignUserRoleCasbinLocked(saved.ID, saved.Phone, roleCode)
	s.onNewUserProvisioned(ctx, saved.ID)
}

// BindExternal 允许在 bootstrap 中延后绑定计费与系统配置读取契约，并自动补齐种子账号钱包。
func (s *Service) BindExternal(billing billingcontract.Service, settings systemcontract.SettingsReader) {
	s.extMu.Lock()
	if billing != nil {
		s.billing = billing
	}
	if settings != nil {
		s.settings = settings
	}
	s.extMu.Unlock()
}

// BindFiles 绑定文件存储契约，用于个人头像保存与动态签名访问地址解析。
func (s *Service) BindFiles(files filecontract.Service) {
	s.extMu.Lock()
	if files != nil {
		s.files = files
	}
	s.extMu.Unlock()
}

func (s *Service) resolveAvatarURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if fileID, ok := strings.CutPrefix(trimmed, "file:"); ok {
		s.extMu.RLock()
		f := s.files
		s.extMu.RUnlock()
		if f != nil && strings.TrimSpace(fileID) != "" {
			return f.SignedURL(strings.TrimSpace(fileID))
		}
	}
	return trimmed
}

func (s *Service) ProvisionSeedWallets(ctx context.Context) {
	if s.store == nil {
		return
	}
	for _, ph := range []string{strings.TrimSpace(s.cfg.AdminPhone), strings.TrimSpace(s.cfg.InitUserPhone)} {
		if IsValidPhone(ph) {
			if u, err := s.store.GetUserByPhone(ctx, ph); err == nil && u != nil {
				s.onNewUserProvisioned(ctx, u.ID)
			}
		}
	}
}

func (s *Service) onNewUserProvisioned(ctx context.Context, userID string) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return
	}
	s.extMu.RLock()
	b := s.billing
	st := s.settings
	s.extMu.RUnlock()

	if b == nil {
		return
	}
	_, _ = b.EnsureWallet(ctx, uid)
	if st != nil {
		welcome := st.GetSystemSettings(ctx).NewUserWelcomeYuan
		if welcome.IsPositive() {
			_, _ = b.GrantWelcomeOnce(ctx, uid, welcome)
		}
	}
}

func (s *Service) SetWeChatAPIBaseForTest(baseURL string) {
	if s.wxClient != nil {
		s.wxClient.SetBaseURL(baseURL)
	}
}

func (s *Service) AttachRedis(cli *redisstore.Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.redis = cli
	s.otpStore.AttachRedis(cli)
}

func (s *Service) InjectOTPForTest(phone, code string) {
	s.otpStore.Save(phone, code, time.Now())
}

func maskAppID(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	if len(v) <= 8 {
		return v[:2] + "••••"
	}
	return v[:4] + "••••" + v[len(v)-4:]
}

func (s *Service) GetPublicAuthConfig(ctx context.Context) iamcontract.PublicAuthConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	smsOn := s.smsSender.Enabled()
	wxWebCfg := s.cfg.WeChatWeb.Configured()
	wxAppCfg := s.cfg.WeChatApp.Configured()
	return iamcontract.PublicAuthConfig{
		RegisterEnabled:     s.registerEnabled,
		SMSLoginEnabled:     smsOn,
		WeChatLoginEnabled:  wxWebCfg || wxAppCfg,
		WeChatWebConfigured: wxWebCfg,
		WeChatAppConfigured: wxAppCfg,
		WeChatAppID:         s.cfg.WeChatWeb.AppID,
		WeChatRedirectURI:   s.cfg.WeChatWeb.RedirectURI,
		AdminInitialized:    s.hasAdminInitializedLocked(ctx),
	}
}

func (s *Service) GetAdminAuthSettings(_ context.Context) AdminAuthSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	smsReady := s.smsSender.Enabled()
	wxWebReady := s.cfg.WeChatWeb.Configured()
	wxAppReady := s.cfg.WeChatApp.Configured()
	return AdminAuthSettings{
		RegisterEnabled:     s.registerEnabled,
		SMSLoginEnabled:     smsReady,
		SMSEnvConfigured:    smsReady,
		WeChatLoginEnabled:  wxWebReady || wxAppReady,
		WeChatWebConfigured: wxWebReady,
		WeChatAppIDMasked:   maskAppID(s.cfg.WeChatWeb.AppID),
		WeChatAppConfigured: wxAppReady,
		WeChatRedirectURI:   s.cfg.WeChatWeb.RedirectURI,
	}
}

func (s *Service) UpdateAdminAuthSettings(ctx context.Context, in UpdateAuthSettingsInput) AdminAuthSettings {
	s.mu.Lock()
	if in.RegisterEnabled != nil {
		s.registerEnabled = *in.RegisterEnabled
		if s.store != nil {
			_ = s.store.SaveRegisterEnabled(ctx, s.registerEnabled)
		}
	}
	s.mu.Unlock()
	return s.GetAdminAuthSettings(ctx)
}

func (s *Service) BootstrapAccounts(ctx context.Context, in BootstrapInput) (*AdminAuthResult, error) {
	adminPhone := strings.TrimSpace(in.AdminPhone)
	if !IsValidPhone(adminPhone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if err := ValidatePasswordPolicy(in.AdminPassword); err != nil {
		return nil, err
	}

	s.mu.Lock()
	if s.hasAdminInitializedLocked(ctx) {
		s.mu.Unlock()
		return nil, errs.Conflict(errs.CodeBootstrapAlreadyInit)
	}

	adminHash, err := bcrypt.GenerateFromPassword([]byte(in.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	adminName := strings.TrimSpace(in.AdminName)
	if adminName == "" {
		adminName = "系统管理员"
	}
	now := time.Now()
	savedAdmin, err := s.store.SaveUser(ctx, User{
		ID:              uuidv7.New(),
		Phone:           adminPhone,
		Nickname:        adminName,
		PreferredLocale: i18n.LocaleZhCN,
		Status:          "active",
		TokenVersion:    1,
		CreatedAt:       now,
		PasswordHash:    string(adminHash),
	})
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.assignUserRoleCasbinLocked(savedAdmin.ID, savedAdmin.Phone, "admin")

	var createdInitID string
	if userPhone := strings.TrimSpace(in.InitUserPhone); IsValidPhone(userPhone) && ValidatePasswordPolicy(in.InitUserPassword) == nil {
		if existing, _ := s.store.GetUserByPhone(ctx, userPhone); existing == nil {
			uHash, _ := bcrypt.GenerateFromPassword([]byte(in.InitUserPassword), bcrypt.DefaultCost)
			uName := strings.TrimSpace(in.InitUserName)
			if uName == "" {
				uName = "默认创作者"
			}
			if savedInit, uErr := s.store.SaveUser(ctx, User{
				ID:              uuidv7.New(),
				Phone:           userPhone,
				Nickname:        uName,
				PreferredLocale: i18n.LocaleZhCN,
				Status:          "active",
				TokenVersion:    1,
				CreatedAt:       now,
				PasswordHash:    string(uHash),
			}); uErr == nil && savedInit != nil {
				s.assignUserRoleCasbinLocked(savedInit.ID, savedInit.Phone, "user")
				createdInitID = savedInit.ID
			}
		}
	}

	prof := s.userToAdminProfileLocked(*savedAdmin)
	res, err := s.issueAdminTokenLocked(prof, savedAdmin.TokenVersion)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}

	s.onNewUserProvisioned(ctx, savedAdmin.ID)
	if createdInitID != "" {
		s.onNewUserProvisioned(ctx, createdInitID)
	}
	return res, nil
}

func (s *Service) LoginByPassword(ctx context.Context, phone, password, locale string) (*AuthResult, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if len(password) < 6 || s.store == nil {
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}

	u, err := s.store.GetUserByPhone(ctx, phone)
	if err != nil || u == nil {
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}
	if u.Status != "active" {
		return nil, errs.Forbidden(errs.CodeAccountDisabled)
	}
	if u.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}

	now := time.Now()
	u.LastLoginAt = &now
	if locale != "" {
		u.PreferredLocale = i18n.NormalizeLocale(locale)
	}
	saved, _ := s.store.SaveUser(ctx, *u)
	if saved != nil {
		u = saved
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.issueUserTokenLocked(*u)
}

func (s *Service) RegisterByPhone(ctx context.Context, in RegisterInput) (*AuthResult, error) {
	phone := strings.TrimSpace(in.Phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if err := ValidatePasswordPolicy(in.Password); err != nil {
		return nil, err
	}

	s.mu.Lock()
	if !s.registerEnabled {
		s.mu.Unlock()
		return nil, errs.Forbidden(errs.CodeRegisterDisabled)
	}
	if existing, _ := s.store.GetUserByPhone(ctx, phone); existing != nil {
		s.mu.Unlock()
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": phone})
	}
	now := time.Now()
	if s.smsSender.Enabled() {
		if strings.TrimSpace(in.SMSCode) == "" || !s.otpStore.Verify(phone, in.SMSCode, now) {
			s.mu.Unlock()
			return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, nil)
		}
	}

	nick := strings.TrimSpace(in.Nickname)
	var openID, unionID string
	if ticketKey := strings.TrimSpace(in.WeChatBindTicket); ticketKey != "" {
		tk, ok := s.popWeChatTicketLocked(ticketKey, now)
		if !ok {
			s.mu.Unlock()
			return nil, errs.New(errs.CodeWeChatBindTicketExpired, http.StatusBadRequest, nil)
		}
		openID = tk.OpenID
		unionID = tk.UnionID
		if nick == "" {
			nick = tk.Nickname
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	if nick == "" {
		nick = "用户" + phone[max(0, len(phone)-4):]
	}

	saved, err := s.store.SaveUser(ctx, User{
		ID:              uuidv7.New(),
		Phone:           phone,
		Nickname:        nick,
		WeChatBound:     openID != "" || unionID != "",
		WeChatOpenID:    openID,
		WeChatUnionID:   unionID,
		PreferredLocale: i18n.NormalizeLocale(in.Locale),
		Status:          "active",
		TokenVersion:    1,
		LastLoginAt:     &now,
		CreatedAt:       now,
		PasswordHash:    string(hash),
	})
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.assignUserRoleCasbinLocked(saved.ID, saved.Phone, "user")
	res, err := s.issueUserTokenLocked(*saved)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	res.IsNewUser = true
	s.onNewUserProvisioned(ctx, saved.ID)
	return res, nil
}

func (s *Service) SendSMSCode(_ context.Context, phone string) (int, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return 0, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	s.mu.RLock()
	smsAllowed := s.smsSender.Enabled()
	s.mu.RUnlock()
	if !smsAllowed {
		return 0, errs.Forbidden(errs.CodeSMSLoginDisabled)
	}

	now := time.Now()
	if retryAfter := s.otpStore.CheckCooldown(phone, now); retryAfter > 0 {
		return retryAfter, errs.New(errs.CodeSMSCooldownActive, http.StatusTooManyRequests, map[string]string{
			"retry_after": strconv.Itoa(retryAfter),
		})
	}

	code, err := sms.GenerateSecureCode()
	if err != nil {
		return 0, errs.New(errs.CodeInternal, http.StatusInternalServerError, nil)
	}
	if err := s.smsSender.SendCode(phone, code, int(sms.CodeTTL.Minutes())); err != nil {
		return 0, errs.New(errs.CodeInternal, http.StatusBadGateway, nil)
	}
	s.otpStore.Save(phone, code, now)
	return int(sms.SendCooldown.Seconds()), nil
}

func (s *Service) LoginBySMS(ctx context.Context, phone, code, locale string) (*AuthResult, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}

	s.mu.RLock()
	smsAllowed := s.smsSender.Enabled()
	s.mu.RUnlock()
	if !smsAllowed {
		return nil, errs.Forbidden(errs.CodeSMSLoginDisabled)
	}
	if !s.otpStore.Verify(phone, code, time.Now()) {
		return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, nil)
	}

	s.mu.Lock()
	existing, _ := s.store.GetUserByPhone(ctx, phone)
	createdNew := false
	now := time.Now()
	var targetUser User

	if existing == nil {
		if !s.registerEnabled {
			s.mu.Unlock()
			return nil, errs.Forbidden(errs.CodeRegisterDisabled)
		}
		saved, err := s.store.SaveUser(ctx, User{
			ID:              uuidv7.New(),
			Phone:           phone,
			Nickname:        "用户" + phone[max(0, len(phone)-4):],
			PreferredLocale: i18n.NormalizeLocale(locale),
			Status:          "active",
			LastLoginAt:     &now,
			CreatedAt:       now,
		})
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}
		s.assignUserRoleCasbinLocked(saved.ID, saved.Phone, "user")
		targetUser = *saved
		createdNew = true
	} else {
		if existing.Status != "active" {
			s.mu.Unlock()
			return nil, errs.Forbidden(errs.CodeAccountDisabled)
		}
		existing.LastLoginAt = &now
		if locale != "" {
			existing.PreferredLocale = i18n.NormalizeLocale(locale)
		}
		if saved, err := s.store.SaveUser(ctx, *existing); err == nil && saved != nil {
			targetUser = *saved
		} else {
			targetUser = *existing
		}
	}

	res, err := s.issueUserTokenLocked(targetUser)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	res.IsNewUser = createdNew
	if createdNew {
		s.onNewUserProvisioned(ctx, targetUser.ID)
	}
	return res, nil
}

func (s *Service) BuildWeChatQRCode(_ context.Context, fallbackRedirectURI string) (*WeChatQRCode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	wxConfigured := s.cfg.WeChatWeb.Configured()
	if !wxConfigured {
		return nil, errs.Forbidden(errs.CodeWeChatLoginDisabled)
	}

	redirectURI := strings.TrimSpace(s.cfg.WeChatWeb.RedirectURI)
	if redirectURI == "" {
		redirectURI = strings.TrimSpace(fallbackRedirectURI)
	}
	if redirectURI == "" && strings.TrimSpace(s.cfg.AppBaseURL) != "" {
		redirectURI = strings.TrimRight(s.cfg.AppBaseURL, "/") + "/api/v1/auth/wechat/callback"
	}

	state := uuidv7.New()
	s.wechatStates[state] = time.Now().Add(5 * time.Minute)
	delete(s.wechatScanResults, state)
	if s.redis != nil && s.redis.Enabled() {
		_ = s.redis.Set("halocanvas:wxstate:"+state, "pending", 5*time.Minute)
		_ = s.redis.Del("halocanvas:wxscan:" + state)
	}

	cssHref := "data:text/css;base64," + base64.StdEncoding.EncodeToString([]byte(compactWeChatQrCSS))
	authURL := fmt.Sprintf(
		"https://open.weixin.qq.com/connect/qrconnect?appid=%s&redirect_uri=%s&response_type=code&scope=snsapi_login&state=%s&self_redirect=true&style=black&href=%s#wechat_redirect",
		url.QueryEscape(s.cfg.WeChatWeb.AppID),
		url.QueryEscape(redirectURI),
		url.QueryEscape(state),
		url.QueryEscape(cssHref),
	)
	return &WeChatQRCode{
		Enabled:      true,
		Configured:   true,
		State:        state,
		AppID:        s.cfg.WeChatWeb.AppID,
		RedirectURI:  redirectURI,
		AuthorizeURL: authURL,
	}, nil
}

func (s *Service) HandleWeChatCallback(ctx context.Context, code, state, loginType, locale string) (*WeChatCallbackResult, error) {
	code = strings.TrimSpace(code)
	state = strings.TrimSpace(state)
	lt := strings.ToLower(strings.TrimSpace(loginType))
	if lt == "" {
		lt = "web"
	}
	if code == "" || s.wxClient == nil {
		return nil, errs.BadRequest()
	}

	s.mu.Lock()
	if !s.cfg.WeChatWeb.Configured() && !s.cfg.WeChatApp.Configured() {
		s.mu.Unlock()
		return nil, errs.Forbidden(errs.CodeWeChatLoginDisabled)
	}
	var appID, appSecret string
	if lt == "app" {
		if !s.cfg.WeChatApp.Configured() {
			s.mu.Unlock()
			return nil, errs.Forbidden(errs.CodeWeChatLoginDisabled)
		}
		appID = s.cfg.WeChatApp.AppID
		appSecret = s.cfg.WeChatApp.AppSecret
	} else {
		exp, ok := s.wechatStates[state]
		delete(s.wechatStates, state)
		if (!ok || time.Now().After(exp)) && s.redis != nil && s.redis.Enabled() {
			if _, rOK, rErr := s.redis.Get("halocanvas:wxstate:" + state); rErr == nil && rOK {
				ok = true
				exp = time.Now().Add(time.Minute)
			}
		}
		if s.redis != nil && s.redis.Enabled() {
			_ = s.redis.Del("halocanvas:wxstate:" + state)
		}
		if !ok || time.Now().After(exp) {
			s.mu.Unlock()
			return nil, errs.New(errs.CodeWeChatStateExpired, http.StatusBadRequest, nil)
		}
		if !s.cfg.WeChatWeb.Configured() {
			s.mu.Unlock()
			return nil, errs.Forbidden(errs.CodeWeChatLoginDisabled)
		}
		appID = s.cfg.WeChatWeb.AppID
		appSecret = s.cfg.WeChatWeb.AppSecret
	}
	s.mu.Unlock()

	wxIdent, err := s.wxClient.ExchangeCode(ctx, appID, appSecret, code)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	matched, _ := s.store.GetUserByWeChat(ctx, wxIdent.UnionID, wxIdent.OpenID)
	if matched != nil {
		if matched.Status != "active" {
			return nil, errs.Forbidden(errs.CodeAccountDisabled)
		}
		now := time.Now()
		matched.LastLoginAt = &now
		if locale != "" {
			matched.PreferredLocale = i18n.NormalizeLocale(locale)
		}
		if saved, sErr := s.store.SaveUser(ctx, *matched); sErr == nil && saved != nil {
			matched = saved
		}
		authRes, err := s.issueUserTokenLocked(*matched)
		if err != nil {
			return nil, err
		}
		res := &WeChatCallbackResult{Bound: true, Login: authRes}
		s.saveScanSessionLocked(state, res)
		return res, nil
	}

	ticket := uuidv7.New()
	tkEntry := wechatBindTicket{
		OpenID:    wxIdent.OpenID,
		UnionID:   wxIdent.UnionID,
		Nickname:  wxIdent.Nickname,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	}
	s.wechatBindTickets[ticket] = tkEntry
	if s.redis != nil && s.redis.Enabled() {
		if b, mErr := json.Marshal(tkEntry); mErr == nil {
			_ = s.redis.Set("halocanvas:wxticket:"+ticket, string(b), 10*time.Minute)
		}
	}
	res := &WeChatCallbackResult{
		Bound:      false,
		BindTicket: ticket,
		Nickname:   wxIdent.Nickname,
	}
	s.saveScanSessionLocked(state, res)
	return res, nil
}

func (s *Service) saveScanSessionLocked(state string, res *WeChatCallbackResult) {
	if state == "" || res == nil {
		return
	}
	sess := wechatScanSession{
		Result:    res,
		ExpiresAt: time.Now().Add(3 * time.Minute),
	}
	s.wechatScanResults[state] = sess
	if s.redis != nil && s.redis.Enabled() {
		if b, err := json.Marshal(sess); err == nil {
			_ = s.redis.Set("halocanvas:wxscan:"+state, string(b), 3*time.Minute)
		}
	}
}

func (s *Service) CheckWeChatScanStatus(_ context.Context, state string) (*WeChatScanStatus, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		return nil, errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	done, ok := s.wechatScanResults[state]
	if !ok && s.redis != nil && s.redis.Enabled() {
		if raw, rOK, rErr := s.redis.Get("halocanvas:wxscan:" + state); rErr == nil && rOK && raw != "" {
			if json.Unmarshal([]byte(raw), &done) == nil {
				ok = true
			}
		}
	}
	if ok {
		delete(s.wechatScanResults, state)
		if s.redis != nil && s.redis.Enabled() {
			_ = s.redis.Del("halocanvas:wxscan:" + state)
		}
		if now.After(done.ExpiresAt) || done.Result == nil {
			return &WeChatScanStatus{State: state, Status: "expired"}, nil
		}
		status := "bind_required"
		if done.Result.Bound {
			status = "authenticated"
		}
		return &WeChatScanStatus{
			State:  state,
			Status: status,
			Result: done.Result,
		}, nil
	}

	exp, pending := s.wechatStates[state]
	if (!pending || now.After(exp)) && s.redis != nil && s.redis.Enabled() {
		if _, rOK, rErr := s.redis.Get("halocanvas:wxstate:" + state); rErr == nil && rOK {
			pending = true
			exp = now.Add(time.Minute)
		}
	}
	if !pending || now.After(exp) {
		delete(s.wechatStates, state)
		return &WeChatScanStatus{State: state, Status: "expired"}, nil
	}
	return &WeChatScanStatus{State: state, Status: "pending"}, nil
}

func (s *Service) BindWeChatPhone(ctx context.Context, in WeChatBindInput) (*AuthResult, error) {
	phone := strings.TrimSpace(in.Phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	ticketKey := strings.TrimSpace(in.BindTicket)
	if ticketKey == "" {
		return nil, errs.New(errs.CodeWeChatBindTicketExpired, http.StatusBadRequest, nil)
	}

	s.mu.Lock()
	tk, ok := s.peekWeChatTicketLocked(ticketKey, time.Now())
	if !ok {
		s.mu.Unlock()
		return nil, errs.New(errs.CodeWeChatBindTicketExpired, http.StatusBadRequest, nil)
	}

	existing, _ := s.store.GetUserByPhone(ctx, phone)
	if existing != nil && existing.Status != "active" {
		s.mu.Unlock()
		return nil, errs.Forbidden(errs.CodeAccountDisabled)
	}

	if strings.TrimSpace(in.SMSCode) != "" {
		smsAllowed := s.smsSender.Enabled()
		if !smsAllowed {
			s.mu.Unlock()
			return nil, errs.Forbidden(errs.CodeSMSLoginDisabled)
		}
		if existing == nil && !s.registerEnabled {
			s.mu.Unlock()
			return nil, errs.Forbidden(errs.CodeRegisterDisabled)
		}
		var newPassHash string
		if existing == nil && strings.TrimSpace(in.Password) != "" {
			if err := ValidatePasswordPolicy(in.Password); err != nil {
				s.mu.Unlock()
				return nil, err
			}
			h, hErr := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
			if hErr != nil {
				s.mu.Unlock()
				return nil, hErr
			}
			newPassHash = string(h)
		}
		if !s.otpStore.Verify(phone, in.SMSCode, time.Now()) {
			s.mu.Unlock()
			return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, nil)
		}

		// Re-check user & consume ticket atomically only AFTER OTP verification succeeded
		tk, ok = s.popWeChatTicketLocked(ticketKey, time.Now())
		if !ok {
			s.mu.Unlock()
			return nil, errs.New(errs.CodeWeChatBindTicketExpired, http.StatusBadRequest, nil)
		}
		existing, _ = s.store.GetUserByPhone(ctx, phone)
		createdNew := existing == nil
		now := time.Now()
		var target User
		if existing == nil {
			if !s.registerEnabled {
				s.mu.Unlock()
				return nil, errs.Forbidden(errs.CodeRegisterDisabled)
			}
			nick := strings.TrimSpace(in.Nickname)
			if nick == "" {
				nick = tk.Nickname
			}
			if nick == "" {
				nick = "用户" + phone[max(0, len(phone)-4):]
			}
			target = User{
				ID:              uuidv7.New(),
				Phone:           phone,
				Nickname:        nick,
				PreferredLocale: i18n.NormalizeLocale(in.Locale),
				Status:          "active",
				TokenVersion:    1,
				CreatedAt:       now,
				PasswordHash:    newPassHash,
			}
		} else {
			if existing.Status != "active" {
				s.mu.Unlock()
				return nil, errs.Forbidden(errs.CodeAccountDisabled)
			}
			target = *existing
		}
		target.WeChatOpenID = tk.OpenID
		if tk.UnionID != "" {
			target.WeChatUnionID = tk.UnionID
		}
		target.WeChatBound = true
		target.LastLoginAt = &now
		saved, err := s.store.SaveUser(ctx, target)
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}
		if createdNew {
			s.assignUserRoleCasbinLocked(saved.ID, saved.Phone, "user")
		}
		res, err := s.issueUserTokenLocked(*saved)
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
		res.IsNewUser = createdNew
		if createdNew {
			s.onNewUserProvisioned(ctx, saved.ID)
		}
		return res, nil
	}

	createdNew := existing == nil
	now := time.Now()
	var target User
	if existing != nil {
		if len(in.Password) < 6 || len(in.Password) > 72 || existing.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(existing.PasswordHash), []byte(in.Password)) != nil {
			s.mu.Unlock()
			return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
		}
		target = *existing
	} else {
		if s.smsSender.Enabled() {
			s.mu.Unlock()
			return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, nil)
		}
		if err := ValidatePasswordPolicy(in.Password); err != nil {
			s.mu.Unlock()
			return nil, err
		}
		if !s.registerEnabled {
			s.mu.Unlock()
			return nil, errs.Forbidden(errs.CodeRegisterDisabled)
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}
		nick := strings.TrimSpace(in.Nickname)
		if nick == "" {
			nick = tk.Nickname
		}
		if nick == "" {
			nick = "用户" + phone[max(0, len(phone)-4):]
		}
		target = User{
			ID:              uuidv7.New(),
			Phone:           phone,
			Nickname:        nick,
			PreferredLocale: i18n.NormalizeLocale(in.Locale),
			Status:          "active",
			TokenVersion:    1,
			CreatedAt:       now,
			PasswordHash:    string(hash),
		}
	}

	// Consume ticket only AFTER password & registration checks succeeded
	tk, ok = s.popWeChatTicketLocked(ticketKey, now)
	if !ok {
		s.mu.Unlock()
		return nil, errs.New(errs.CodeWeChatBindTicketExpired, http.StatusBadRequest, nil)
	}
	target.WeChatOpenID = tk.OpenID
	if tk.UnionID != "" {
		target.WeChatUnionID = tk.UnionID
	}
	target.WeChatBound = true
	target.LastLoginAt = &now
	saved, err := s.store.SaveUser(ctx, target)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	if createdNew {
		s.assignUserRoleCasbinLocked(saved.ID, saved.Phone, "user")
	}
	res, err := s.issueUserTokenLocked(*saved)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	res.IsNewUser = createdNew
	if createdNew {
		s.onNewUserProvisioned(ctx, saved.ID)
	}
	return res, nil
}

func (s *Service) AdminLogin(ctx context.Context, phone, password string) (*AdminAuthResult, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if len(password) < 6 || s.store == nil {
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}

	u, err := s.store.GetUserByPhone(ctx, phone)
	if err != nil || u == nil {
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}
	if u.Status != "active" {
		return nil, errs.Forbidden(errs.CodeAccountDisabled)
	}
	if u.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}

	now := time.Now()
	u.LastLoginAt = &now
	if saved, sErr := s.store.SaveUser(ctx, *u); sErr == nil && saved != nil {
		u = saved
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.userHasAdminAccessByIDLocked(u.ID, u.Phone) {
		return nil, errs.Forbidden(errs.CodeAdminAccessDenied)
	}
	prof := s.userToAdminProfileLocked(*u)
	return s.issueAdminTokenLocked(prof, u.TokenVersion)
}

func (s *Service) GetUser(ctx context.Context, idOrPhone string) (*User, error) {
	if s.store == nil {
		return nil, errs.NotFound()
	}
	u, err := s.store.GetUser(ctx, strings.TrimSpace(idOrPhone))
	if err != nil || u == nil {
		return nil, errs.NotFound()
	}
	s.mu.RLock()
	enriched := s.enrichUserLocked(*u)
	s.mu.RUnlock()
	return &enriched, nil
}

func toUserSummary(u User) iamcontract.UserSummary {
	return iamcontract.UserSummary{
		ID:              u.ID,
		Phone:           u.Phone,
		Nickname:        u.Nickname,
		Signature:       u.Signature,
		AvatarURL:       u.AvatarURL,
		Role:            u.Role,
		WeChatBound:     u.WeChatBound,
		PreferredLocale: u.PreferredLocale,
		Status:          u.Status,
		CreatedAt:       u.CreatedAt,
	}
}

func (s *Service) FindUser(ctx context.Context, idOrPhone string) (*iamcontract.UserSummary, error) {
	u, err := s.GetUser(ctx, idOrPhone)
	if err != nil || u == nil {
		return nil, err
	}
	sum := toUserSummary(*u)
	return &sum, nil
}

func (s *Service) ResolveUsers(ctx context.Context, userIDs []string) (map[string]iamcontract.UserSummary, error) {
	res := make(map[string]iamcontract.UserSummary, len(userIDs))
	if len(userIDs) == 0 || s.store == nil {
		return res, nil
	}
	users, err := s.store.GetUsersByKeys(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	for _, u := range users {
		enriched := s.enrichUserLocked(u)
		sum := toUserSummary(enriched)
		res[sum.ID] = sum
		if sum.Phone != "" {
			res[sum.Phone] = sum
		}
	}
	s.mu.RUnlock()
	return res, nil
}

func (s *Service) CountUsers(ctx context.Context) (int64, error) {
	if s.store == nil {
		return 0, nil
	}
	return s.store.CountUsers(ctx)
}

func (s *Service) UpdateLocale(ctx context.Context, idOrPhone, locale string) (*User, error) {
	if s.store == nil {
		return nil, errs.NotFound()
	}
	u, err := s.store.GetUser(ctx, strings.TrimSpace(idOrPhone))
	if err != nil || u == nil {
		return nil, errs.NotFound()
	}
	u.PreferredLocale = i18n.NormalizeLocale(locale)
	saved, err := s.store.SaveUser(ctx, *u)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	enriched := s.enrichUserLocked(*saved)
	s.mu.RUnlock()
	return &enriched, nil
}

func (s *Service) ListUsers(ctx context.Context, query string) ([]User, error) {
	if s.store == nil {
		return []User{}, nil
	}
	users, err := s.store.ListUsers(ctx, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	out := make([]User, 0, len(users))
	for _, u := range users {
		out = append(out, s.enrichUserLocked(u))
	}
	s.mu.RUnlock()
	return out, nil
}

func (s *Service) CreateUserAdmin(ctx context.Context, phone, password, nickname string) (*User, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if err := ValidatePasswordPolicy(password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if existing, _ := s.store.GetUserByPhone(ctx, phone); existing != nil {
		s.mu.Unlock()
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": phone})
	}
	nick := strings.TrimSpace(nickname)
	if nick == "" {
		nick = "用户" + phone[max(0, len(phone)-4):]
	}
	saved, err := s.store.SaveUser(ctx, User{
		ID:              uuidv7.New(),
		Phone:           phone,
		Nickname:        nick,
		PreferredLocale: i18n.LocaleZhCN,
		Status:          "active",
		TokenVersion:    1,
		CreatedAt:       time.Now(),
		PasswordHash:    string(hash),
	})
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.assignUserRoleCasbinLocked(saved.ID, saved.Phone, "user")
	enriched := s.enrichUserLocked(*saved)
	s.mu.Unlock()

	s.onNewUserProvisioned(ctx, saved.ID)
	return &enriched, nil
}

func (s *Service) ResetUserPasswordAdmin(ctx context.Context, operatorIDOrPhone, targetIDOrPhone, newPassword string) (*User, error) {
	if err := ValidatePasswordPolicy(newPassword); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	op, tgt := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, targetIDOrPhone)
	if tgt == nil {
		return nil, errs.NotFound()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.validateRoleGrantLocked(op, operatorIDOrPhone, "", nil, tgt, targetIDOrPhone); err != nil {
		return nil, err
	}
	tgt.PasswordHash = string(hash)
	tgt.TokenVersion = max(1, tgt.TokenVersion) + 1
	saved, err := s.store.SaveUser(ctx, *tgt)
	if err != nil {
		return nil, err
	}
	enriched := s.enrichUserLocked(*saved)
	return &enriched, nil
}

func (s *Service) SetUserStatusAdmin(ctx context.Context, operatorIDOrPhone, targetIDOrPhone, status string) (*User, error) {
	st := strings.ToLower(strings.TrimSpace(status))
	if st != "active" && st != "disabled" {
		return nil, errs.BadRequest()
	}
	targetKey := strings.TrimSpace(targetIDOrPhone)
	if targetKey == "" {
		return nil, errs.BadRequest()
	}
	op, tgt := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, targetKey)
	if tgt == nil {
		return nil, errs.NotFound()
	}
	opKey := strings.TrimSpace(operatorIDOrPhone)
	if (op != nil && op.ID == tgt.ID) || (opKey != "" && (opKey == tgt.ID || opKey == tgt.Phone)) {
		return nil, errs.Forbidden(errs.CodeSelfRoleChangeForbidden)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.validateRoleGrantLocked(op, opKey, "", nil, tgt, targetKey); err != nil {
		return nil, err
	}
	if st == "disabled" && slices.Contains(s.userRolesByIDLocked(tgt.ID, tgt.Phone), "admin") {
		allUsers, _ := s.store.ListUsers(ctx, "")
		otherActiveAdmins := 0
		for _, u := range allUsers {
			if u.ID != tgt.ID && u.Status == "active" && slices.Contains(s.userRolesByIDLocked(u.ID, u.Phone), "admin") {
				otherActiveAdmins++
			}
		}
		if otherActiveAdmins == 0 {
			return nil, errs.Conflict(errs.CodeBuiltinRoleProtected)
		}
	}

	tgt.Status = st
	if st == "disabled" {
		tgt.TokenVersion = max(1, tgt.TokenVersion) + 1
	}
	saved, err := s.store.SaveUser(ctx, *tgt)
	if err != nil {
		return nil, err
	}
	enriched := s.enrichUserLocked(*saved)
	return &enriched, nil
}

func (s *Service) DeleteUserAdmin(ctx context.Context, operatorIDOrPhone, targetIDOrPhone string) (*User, error) {
	targetKey := strings.TrimSpace(targetIDOrPhone)
	if targetKey == "" {
		return nil, errs.BadRequest()
	}
	op, tgt := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, targetKey)
	if tgt == nil {
		return nil, errs.NotFound()
	}
	opKey := strings.TrimSpace(operatorIDOrPhone)
	if (op != nil && op.ID == tgt.ID) || (opKey != "" && (opKey == tgt.ID || opKey == tgt.Phone)) {
		return nil, errs.Forbidden(errs.CodeSelfDeleteForbidden)
	}

	s.mu.RLock()
	grantErr := s.validateRoleGrantLocked(op, opKey, "", nil, tgt, targetKey)
	s.mu.RUnlock()
	if grantErr != nil {
		return nil, grantErr
	}

	s.extMu.RLock()
	b := s.billing
	s.extMu.RUnlock()
	if b != nil {
		hasPaid, err := b.HasPaidHistory(ctx, tgt.ID)
		if err != nil {
			return nil, err
		}
		if hasPaid {
			return nil, errs.Conflict(errs.CodePaidOrderProtected, nil)
		}
	}

	s.mu.Lock()
	_, _ = s.enforcer.RemoveFilteredGroupingPolicy(0, tgt.ID)
	if tgt.Phone != "" {
		_, _ = s.enforcer.RemoveFilteredGroupingPolicy(0, tgt.Phone)
	}
	err := s.store.DeleteUser(ctx, tgt.ID)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return tgt, nil
}

func (s *Service) AdjustUserCreditsAdmin(ctx context.Context, operatorIDOrPhone, targetIDOrPhone string, deltaYuan decimal.Decimal, remark string) (*billingcontract.WalletSummary, *User, error) {
	if deltaYuan.IsZero() {
		return nil, nil, errs.New(errs.CodeCreditsAdjustInvalid, http.StatusBadRequest, nil)
	}
	op, tgt := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, targetIDOrPhone)
	if tgt == nil {
		return nil, nil, errs.NotFound()
	}
	opID := strings.TrimSpace(operatorIDOrPhone)
	if op != nil {
		opID = op.ID
	}

	s.extMu.RLock()
	b := s.billing
	s.extMu.RUnlock()
	if b == nil {
		return nil, nil, errs.New(errs.CodeInternal, http.StatusInternalServerError, nil)
	}

	wallet, err := b.AdjustWalletAdmin(ctx, opID, tgt.ID, deltaYuan, remark)
	if err != nil {
		return nil, nil, err
	}
	return wallet, tgt, nil
}

func (s *Service) ListAdmins(ctx context.Context) ([]AdminProfile, error) {
	if s.store == nil {
		return []AdminProfile{}, nil
	}
	users, err := s.store.ListUsers(ctx, "")
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AdminProfile, 0)
	for _, u := range users {
		if s.userHasAdminAccessByIDLocked(u.ID, u.Phone) {
			out = append(out, s.userToAdminProfileLocked(u))
		}
	}
	return out, nil
}

func (s *Service) CreateAdminAccount(ctx context.Context, operatorIDOrPhone, phone, password, name, role string) (*AdminProfile, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if err := ValidatePasswordPolicy(password); err != nil {
		return nil, err
	}
	role = normalizeRole(role)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	op, _ := s.resolveOperatorAndTarget(ctx, operatorIDOrPhone, "")

	s.mu.Lock()
	if _, ok := s.roles[role]; !ok {
		role = "admin"
	}
	if err := s.validateRoleGrantLocked(op, operatorIDOrPhone, role, nil, nil, phone); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	if existing, _ := s.store.GetUserByPhone(ctx, phone); existing != nil {
		s.mu.Unlock()
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": phone})
	}
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = "运营管理员"
	}
	saved, err := s.store.SaveUser(ctx, User{
		ID:              uuidv7.New(),
		Phone:           phone,
		Nickname:        displayName,
		PreferredLocale: i18n.LocaleZhCN,
		Status:          "active",
		TokenVersion:    1,
		CreatedAt:       time.Now(),
		PasswordHash:    string(hash),
	})
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.assignUserRoleCasbinLocked(saved.ID, saved.Phone, role)
	prof := s.userToAdminProfileLocked(*saved)
	s.mu.Unlock()

	s.onNewUserProvisioned(ctx, saved.ID)
	return &prof, nil
}

func (s *Service) peekWeChatTicketLocked(ticket string, now time.Time) (wechatBindTicket, bool) {
	tk, ok := s.wechatBindTickets[ticket]
	if (!ok || now.After(tk.ExpiresAt)) && s.redis != nil && s.redis.Enabled() {
		if raw, rOK, rErr := s.redis.Get("halocanvas:wxticket:" + ticket); rErr == nil && rOK && raw != "" {
			if json.Unmarshal([]byte(raw), &tk) == nil {
				ok = true
			}
		}
	}
	if !ok || now.After(tk.ExpiresAt) || tk.OpenID == "" {
		delete(s.wechatBindTickets, ticket)
		if s.redis != nil && s.redis.Enabled() {
			_ = s.redis.Del("halocanvas:wxticket:" + ticket)
		}
		return wechatBindTicket{}, false
	}
	return tk, true
}

func (s *Service) popWeChatTicketLocked(ticket string, now time.Time) (wechatBindTicket, bool) {
	tk, ok := s.wechatBindTickets[ticket]
	delete(s.wechatBindTickets, ticket)
	if (!ok || now.After(tk.ExpiresAt)) && s.redis != nil && s.redis.Enabled() {
		if raw, rOK, rErr := s.redis.Get("halocanvas:wxticket:" + ticket); rErr == nil && rOK && raw != "" {
			if json.Unmarshal([]byte(raw), &tk) == nil {
				ok = true
			}
		}
	}
	if s.redis != nil && s.redis.Enabled() {
		_ = s.redis.Del("halocanvas:wxticket:" + ticket)
	}
	if !ok || now.After(tk.ExpiresAt) || tk.OpenID == "" {
		return wechatBindTicket{}, false
	}
	return tk, true
}

func (s *Service) issueUserTokenLocked(u User) (*AuthResult, error) {
	now := time.Now()
	exp := now.Add(7 * 24 * time.Hour).Unix()
	enriched := s.enrichUserLocked(u)
	ver := enriched.TokenVersion
	if ver <= 0 {
		ver = 1
	}
	tok, err := crypto.SignHS256(s.cfg.JWTSecret, crypto.SessionClaims{
		UserID:       enriched.ID,
		Phone:        enriched.Phone,
		Role:         enriched.Role,
		TokenVersion: ver,
		Scope:        "client",
		IssuedAt:     now.Unix(),
		Exp:          exp,
	})
	if err != nil {
		return nil, err
	}
	return &AuthResult{
		AccessToken: tok,
		ExpiresAt:   exp,
		User:        enriched,
	}, nil
}

func (s *Service) issueAdminTokenLocked(adm AdminProfile, tokenVersion int) (*AdminAuthResult, error) {
	now := time.Now()
	exp := now.Add(12 * 3600 * time.Second).Unix()
	ver := tokenVersion
	if ver <= 0 {
		ver = 1
	}
	tok, err := crypto.SignHS256(s.cfg.JWTSecret, crypto.SessionClaims{
		UserID:       adm.ID,
		Phone:        adm.Phone,
		Role:         adm.Role,
		TokenVersion: ver,
		Scope:        "admin",
		IssuedAt:     now.Unix(),
		Exp:          exp,
	})
	if err != nil {
		return nil, err
	}
	return &AdminAuthResult{
		AccessToken: tok,
		ExpiresAt:   exp,
		Admin:       adm,
	}, nil
}
