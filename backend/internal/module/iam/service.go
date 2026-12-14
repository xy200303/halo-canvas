package iam

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casbin/casbin/v2"
	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/redisx"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/sms"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var validPhoneRegexp = regexp.MustCompile(`^(1\d{10}|\+[1-9]\d{6,14})$`)

func IsValidPhone(phone string) bool {
	return validPhoneRegexp.MatchString(strings.TrimSpace(phone))
}

// User uses Phone as the sole primary key across all tables and APIs.
// Software membership tiers live independently in module/billing; User.Role is strictly the Casbin RBAC role (`admin` / `user`).
type User struct {
	Phone           string    `json:"phone"`
	Nickname        string    `json:"nickname"`
	AvatarURL       string    `json:"avatar_url"`
	Role            string    `json:"role"`
	WeChatBound     bool      `json:"wechat_bound"`
	WeChatOpenID    string    `json:"-"`
	WeChatUnionID   string    `json:"-"`
	PreferredLocale string    `json:"preferred_locale"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	passwordHash    string
}

// AdminUser also uses Phone as the primary key.
type AdminUser struct {
	Phone        string    `json:"phone"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	Permissions  []string  `json:"permissions"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	passwordHash string
}

type AuthResult struct {
	AccessToken string `json:"access_token"`
	ExpiresAt   int64  `json:"expires_at"`
	User        User   `json:"user"`
	IsNewUser   bool   `json:"is_new_user,omitempty"`
}

type AdminAuthResult struct {
	AccessToken string    `json:"access_token"`
	ExpiresAt   int64     `json:"expires_at"`
	Admin       AdminUser `json:"admin"`
}

type PublicAuthConfig struct {
	RegisterEnabled     bool   `json:"register_enabled"`
	SMSLoginEnabled     bool   `json:"sms_login_enabled"`
	WeChatLoginEnabled  bool   `json:"wechat_login_enabled"`
	WeChatWebConfigured bool   `json:"wechat_web_configured"`
	WeChatAppConfigured bool   `json:"wechat_app_configured"`
	WeChatAppID         string `json:"wechat_app_id,omitempty"`
	WeChatRedirectURI   string `json:"wechat_redirect_uri,omitempty"`
	AdminInitialized    bool   `json:"admin_initialized"`
}

type AdminAuthSettings struct {
	RegisterEnabled      bool   `json:"register_enabled"`
	SMSLoginEnabled      bool   `json:"sms_login_enabled"`
	SMSEnvConfigured     bool   `json:"sms_env_configured"`
	WeChatLoginEnabled   bool   `json:"wechat_login_enabled"`
	WeChatWebConfigured  bool   `json:"wechat_web_configured"`
	WeChatAppIDMasked    string `json:"wechat_app_id_masked"`
	WeChatAppConfigured  bool   `json:"wechat_app_configured"`
	WeChatRedirectURI    string `json:"wechat_redirect_uri"`
}

type UpdateAuthSettingsInput struct {
	RegisterEnabled *bool `json:"register_enabled"`
}

type RegisterInput struct {
	Phone            string `json:"phone"`
	Password         string `json:"password"`
	Nickname         string `json:"nickname"`
	SMSCode          string `json:"sms_code,omitempty"`
	WeChatBindTicket string `json:"wechat_bind_ticket,omitempty"`
	Locale           string `json:"locale,omitempty"`
}

type WeChatQRCode struct {
	Enabled      bool   `json:"enabled"`
	Configured   bool   `json:"configured"`
	IsSandbox    bool   `json:"is_sandbox"`
	State        string `json:"state"`
	AppID        string `json:"app_id"`
	RedirectURI  string `json:"redirect_uri"`
	AuthorizeURL string `json:"authorize_url"`
}

type WeChatScanStatus struct {
	State  string                `json:"state"`
	Status string                `json:"status"` // pending | authenticated | bind_required | expired
	Result *WeChatCallbackResult `json:"result,omitempty"`
}

type WeChatCallbackResult struct {
	Bound      bool        `json:"bound"`
	BindTicket string      `json:"bind_ticket,omitempty"`
	Nickname   string      `json:"nickname,omitempty"`
	Login      *AuthResult `json:"login,omitempty"`
}

type WeChatBindInput struct {
	BindTicket string `json:"bind_ticket"`
	Phone      string `json:"phone"`
	Password   string `json:"password,omitempty"`
	SMSCode    string `json:"sms_code,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
	Locale     string `json:"locale,omitempty"`
}

type BootstrapInput struct {
	AdminPhone       string `json:"admin_phone"`
	AdminPassword    string `json:"admin_password"`
	AdminName        string `json:"admin_name"`
	InitUserPhone    string `json:"init_user_phone,omitempty"`
	InitUserPassword string `json:"init_user_password,omitempty"`
	InitUserName     string `json:"init_user_name,omitempty"`
}

type Contract interface {
	GetPublicAuthConfig(ctx context.Context) PublicAuthConfig
	GetAdminAuthSettings(ctx context.Context) AdminAuthSettings
	UpdateAdminAuthSettings(ctx context.Context, in UpdateAuthSettingsInput) AdminAuthSettings
	BootstrapAccounts(ctx context.Context, in BootstrapInput) (*AdminAuthResult, error)
	LoginByPassword(ctx context.Context, phone, password, locale string) (*AuthResult, error)
	RegisterByPhone(ctx context.Context, in RegisterInput) (*AuthResult, error)
	SendSMSCode(ctx context.Context, phone string) (int, error)
	LoginBySMS(ctx context.Context, phone, code, locale string) (*AuthResult, error)
	BuildWeChatQRCode(ctx context.Context, fallbackRedirectURI string) (*WeChatQRCode, error)
	HandleWeChatCallback(ctx context.Context, code, state, loginType, locale string) (*WeChatCallbackResult, error)
	CheckWeChatScanStatus(ctx context.Context, state string) (*WeChatScanStatus, error)
	SimulateWeChatScanDev(ctx context.Context, state, mode, locale string) (*WeChatCallbackResult, error)
	BindWeChatPhone(ctx context.Context, in WeChatBindInput) (*AuthResult, error)
	AdminLogin(ctx context.Context, phone, password string) (*AdminAuthResult, error)
	GetUser(ctx context.Context, phone string) (*User, error)
	UpdateLocale(ctx context.Context, phone, locale string) (*User, error)
	ListUsers(ctx context.Context, query string) ([]User, error)
	CreateUserAdmin(ctx context.Context, phone, password, nickname string) (*User, error)
	ResetUserPasswordAdmin(ctx context.Context, phone, newPassword string) error
	DeleteUserAdmin(ctx context.Context, operatorPhone, targetPhone string) error
	ListAdmins(ctx context.Context) ([]AdminUser, error)
	CreateAdminAccount(ctx context.Context, phone, password, name, role string) (*AdminUser, error)
	HasPermission(roleCode, permCode string) bool
	GetAdminProfile(ctx context.Context, phone string) (*AdminUser, error)
	ListRoles(ctx context.Context) ([]RoleRecord, error)
	UpsertRole(ctx context.Context, in UpsertRoleInput) (*RoleRecord, error)
	UpdateRolePermissions(ctx context.Context, roleCode string, perms []string) (*RoleRecord, error)
	DeleteRole(ctx context.Context, roleCode string) error
	SetUserRole(ctx context.Context, phone, roleCode string) (*User, error)
	ValidateRoleGrant(operatorPhone, operatorRole, targetRoleCode string, grantedPerms []string, targetUserPhone string) error
}

type wechatBindTicket struct {
	OpenID    string
	UnionID   string
	Nickname  string
	ExpiresAt time.Time
}

type wechatScanSession struct {
	Result    *WeChatCallbackResult
	ExpiresAt time.Time
}

type Service struct {
	mu                sync.RWMutex
	db                *gorm.DB
	redis             *redisx.Client
	cfg               config.Config
	smsSender         *sms.Sender
	otpStore          *sms.OTPStore
	wechatAPIBase     string
	registerEnabled   bool
	users             map[string]*User       // keyed by phone PK
	admins            map[string]*AdminUser  // keyed by phone PK
	roles             map[string]*RoleRecord // keyed by Casbin role code (`admin`, `user`, ...)
	enforcer          *casbin.SyncedEnforcer
	wechatStates      map[string]time.Time
	wechatScanResults map[string]wechatScanSession
	wechatBindTickets map[string]wechatBindTicket
}

func isProdEnv(appEnv string) bool {
	e := strings.ToLower(strings.TrimSpace(appEnv))
	return e == "prod" || e == "production"
}

func NewService(cfg config.Config, smsSender *sms.Sender) *Service {
	if smsSender == nil {
		smsSender = sms.NewSender(cfg.SMS)
	}
	s := &Service{
		cfg:               cfg,
		smsSender:         smsSender,
		otpStore:          sms.NewOTPStore(),
		wechatAPIBase:     "https://api.weixin.qq.com",
		registerEnabled:   true,
		users:             make(map[string]*User),
		admins:            make(map[string]*AdminUser),
		roles:             make(map[string]*RoleRecord),
		enforcer:          newCasbinEnforcer(),
		wechatStates:      make(map[string]time.Time),
		wechatScanResults: make(map[string]wechatScanSession),
		wechatBindTickets: make(map[string]wechatBindTicket),
	}
	s.initBaselineCasbinRolesLocked()

	// Idempotent bootstrap initialization from environment variables (ADMIN_PHONE & INIT_USER_PHONE)
	if adminPhone := strings.TrimSpace(cfg.AdminPhone); IsValidPhone(adminPhone) && strings.TrimSpace(cfg.AdminPassword) != "" {
		adminHash, _ := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
		name := strings.TrimSpace(cfg.AdminName)
		if name == "" {
			name = "系统管理员"
		}
		s.admins[adminPhone] = &AdminUser{
			Phone:        adminPhone,
			Name:         name,
			Role:         "admin",
			Permissions:  s.rolePermissionsLocked("admin"),
			IsActive:     true,
			CreatedAt:    time.Now(),
			passwordHash: string(adminHash),
		}
		s.users[adminPhone] = &User{
			Phone:           adminPhone,
			Nickname:        name,
			Role:            "admin",
			PreferredLocale: i18n.LocaleZhCN,
			Status:          "active",
			CreatedAt:       time.Now(),
			passwordHash:    string(adminHash),
		}
	}

	if initPhone := strings.TrimSpace(cfg.InitUserPhone); IsValidPhone(initPhone) && strings.TrimSpace(cfg.InitUserPassword) != "" {
		userHash, _ := bcrypt.GenerateFromPassword([]byte(cfg.InitUserPassword), bcrypt.DefaultCost)
		nick := strings.TrimSpace(cfg.InitUserName)
		if nick == "" {
			nick = "默认创作者"
		}
		s.users[initPhone] = &User{
			Phone:           initPhone,
			Nickname:        nick,
			Role:            "user",
			PreferredLocale: i18n.LocaleZhCN,
			Status:          "active",
			CreatedAt:       time.Now(),
			passwordHash:    string(userHash),
		}
	}
	return s
}

// SetWeChatAPIBaseForTest overrides the WeChat Open Platform API base URL in unit tests.
func (s *Service) SetWeChatAPIBaseForTest(baseURL string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wechatAPIBase = strings.TrimRight(baseURL, "/")
}

func (s *Service) AttachRedis(cli *redisx.Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.redis = cli
	s.otpStore.AttachRedis(cli)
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

func (s *Service) GetPublicAuthConfig(_ context.Context) PublicAuthConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	smsOn := s.smsSender.Enabled()
	wxWebCfg := s.cfg.WeChatWeb.Configured()
	wxAppCfg := s.cfg.WeChatApp.Configured()
	wxAllowed := wxWebCfg || wxAppCfg
	return PublicAuthConfig{
		RegisterEnabled:     s.registerEnabled,
		SMSLoginEnabled:     smsOn,
		WeChatLoginEnabled:  wxAllowed,
		WeChatWebConfigured: wxWebCfg,
		WeChatAppConfigured: wxAppCfg,
		WeChatAppID:         s.cfg.WeChatWeb.AppID,
		WeChatRedirectURI:   s.cfg.WeChatWeb.RedirectURI,
		AdminInitialized:    len(s.admins) > 0,
	}
}

func (s *Service) GetAdminAuthSettings(_ context.Context) AdminAuthSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	smsReady := s.smsSender.Enabled()
	wxWebReady := s.cfg.WeChatWeb.Configured()
	wxAppReady := s.cfg.WeChatApp.Configured()
	wxAllowed := wxWebReady || wxAppReady
	return AdminAuthSettings{
		RegisterEnabled:     s.registerEnabled,
		SMSLoginEnabled:     smsReady,
		SMSEnvConfigured:    smsReady,
		WeChatLoginEnabled:  wxAllowed,
		WeChatWebConfigured: wxWebReady,
		WeChatAppIDMasked:   maskAppID(s.cfg.WeChatWeb.AppID),
		WeChatAppConfigured: wxAppReady,
		WeChatRedirectURI:   s.cfg.WeChatWeb.RedirectURI,
	}
}

func (s *Service) UpdateAdminAuthSettings(_ context.Context, in UpdateAuthSettingsInput) AdminAuthSettings {
	s.mu.Lock()
	if in.RegisterEnabled != nil {
		s.registerEnabled = *in.RegisterEnabled
		s.persistRegisterSettingLocked()
	}
	s.mu.Unlock()
	return s.GetAdminAuthSettings(context.Background())
}

// BootstrapAccounts initializes the first super_admin and optional initial user account when uninitialized.
func (s *Service) BootstrapAccounts(_ context.Context, in BootstrapInput) (*AdminAuthResult, error) {
	adminPhone := strings.TrimSpace(in.AdminPhone)
	if !IsValidPhone(adminPhone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if len(strings.TrimSpace(in.AdminPassword)) < 6 {
		return nil, errs.New(errs.CodePasswordTooShort, http.StatusBadRequest, nil)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.admins) > 0 {
		return nil, errs.Conflict(errs.CodeBootstrapAlreadyInit)
	}

	adminHash, err := bcrypt.GenerateFromPassword([]byte(in.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	adminName := strings.TrimSpace(in.AdminName)
	if adminName == "" {
		adminName = "系统管理员"
	}
	adm := &AdminUser{
		Phone:        adminPhone,
		Name:         adminName,
		Role:         "admin",
		Permissions:  s.rolePermissionsLocked("admin"),
		IsActive:     true,
		CreatedAt:    time.Now(),
		passwordHash: string(adminHash),
	}
	s.admins[adminPhone] = adm
	s.persistAdminLocked(adm)
	if _, exists := s.users[adminPhone]; !exists {
		s.users[adminPhone] = &User{
			Phone:           adm.Phone,
			Nickname:        adm.Name,
			Role:            "admin",
			PreferredLocale: i18n.LocaleZhCN,
			Status:          "active",
			CreatedAt:       adm.CreatedAt,
			passwordHash:    adm.passwordHash,
		}
		s.persistUserLocked(s.users[adminPhone])
	}

	if userPhone := strings.TrimSpace(in.InitUserPhone); IsValidPhone(userPhone) && len(strings.TrimSpace(in.InitUserPassword)) >= 6 {
		if _, exists := s.users[userPhone]; !exists {
			uHash, _ := bcrypt.GenerateFromPassword([]byte(in.InitUserPassword), bcrypt.DefaultCost)
			uName := strings.TrimSpace(in.InitUserName)
			if uName == "" {
				uName = "默认创作者"
			}
			s.users[userPhone] = &User{
				Phone:           userPhone,
				Nickname:        uName,
				Role:            "user",
				PreferredLocale: i18n.LocaleZhCN,
				Status:          "active",
				CreatedAt:       time.Now(),
				passwordHash:    string(uHash),
			}
			s.persistUserLocked(s.users[userPhone])
		}
	}

	return s.issueAdminTokenLocked(adm)
}

func (s *Service) LoginByPassword(_ context.Context, phone, password, locale string) (*AuthResult, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if len(password) < 6 {
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	u, exists := s.users[phone]
	if !exists {
		if adm, admOK := s.admins[phone]; admOK && adm.IsActive {
			if bcrypt.CompareHashAndPassword([]byte(adm.passwordHash), []byte(password)) != nil {
				return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
			}
			u = &User{
				Phone:           adm.Phone,
				Nickname:        adm.Name,
				Role:            normalizeRole(adm.Role),
				PreferredLocale: i18n.NormalizeLocale(locale),
				Status:          "active",
				CreatedAt:       adm.CreatedAt,
				passwordHash:    adm.passwordHash,
			}
			s.users[phone] = u
			s.persistUserLocked(u)
			return s.issueUserTokenLocked(u)
		}
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}
	if u.Status != "active" {
		return nil, errs.Forbidden(errs.CodeAccountDisabled)
	}
	if u.passwordHash == "" || bcrypt.CompareHashAndPassword([]byte(u.passwordHash), []byte(password)) != nil {
		// Also check if admin password was updated on s.admins[phone]
		if adm, admOK := s.admins[phone]; admOK && adm.IsActive && bcrypt.CompareHashAndPassword([]byte(adm.passwordHash), []byte(password)) == nil {
			u.passwordHash = adm.passwordHash
		} else {
			return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
		}
	}
	if locale != "" {
		u.PreferredLocale = i18n.NormalizeLocale(locale)
		s.persistUserLocked(u)
	}
	return s.issueUserTokenLocked(u)
}

func (s *Service) RegisterByPhone(_ context.Context, in RegisterInput) (*AuthResult, error) {
	phone := strings.TrimSpace(in.Phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if len(in.Password) < 6 {
		return nil, errs.New(errs.CodePasswordTooShort, http.StatusBadRequest, nil)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.registerEnabled {
		return nil, errs.Forbidden(errs.CodeRegisterDisabled)
	}
	if _, exists := s.users[phone]; exists {
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": phone})
	}
	if _, exists := s.admins[phone]; exists {
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": phone})
	}
	if s.smsSender.Enabled() && strings.TrimSpace(in.WeChatBindTicket) == "" {
		if strings.TrimSpace(in.SMSCode) == "" || !s.otpStore.Verify(phone, in.SMSCode, time.Now()) {
			return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, nil)
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	nick := strings.TrimSpace(in.Nickname)
	var openID, unionID string
	if ticketKey := strings.TrimSpace(in.WeChatBindTicket); ticketKey != "" {
		if tk, ok := s.popWeChatTicketLocked(ticketKey, time.Now()); ok {
			openID = tk.OpenID
			unionID = tk.UnionID
			if nick == "" {
				nick = tk.Nickname
			}
		}
	}
	if nick == "" {
		nick = "用户" + phone[max(0, len(phone)-4):]
	}

	u := &User{
		Phone:           phone,
		Nickname:        nick,
		Role:            "user",
		WeChatBound:     openID != "" || unionID != "",
		WeChatOpenID:    openID,
		WeChatUnionID:   unionID,
		PreferredLocale: i18n.NormalizeLocale(in.Locale),
		Status:          "active",
		CreatedAt:       time.Now(),
		passwordHash:    string(hash),
	}
	s.users[phone] = u
	s.persistUserLocked(u)
	res, err := s.issueUserTokenLocked(u)
	if err != nil {
		return nil, err
	}
	res.IsNewUser = true
	return res, nil
}

// SendSMSCode validates phone & Fail-Closed Tencent SMS configuration, enforces 60s cooldown, and sends a 6-digit OTP.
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

// InjectOTPForTest seeds an OTP directly in unit tests when testing SMS login flow alongside mock SMS sender.
func (s *Service) InjectOTPForTest(phone, code string) {
	s.otpStore.Save(phone, code, time.Now())
}

func (s *Service) LoginBySMS(_ context.Context, phone, code, locale string) (*AuthResult, error) {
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
	defer s.mu.Unlock()

	u, exists := s.users[phone]
	createdNew := false
	if !exists {
		if !s.registerEnabled {
			return nil, errs.Forbidden(errs.CodeRegisterDisabled)
		}
		u = &User{
			Phone:           phone,
			Nickname:        "用户" + phone[max(0, len(phone)-4):],
			Role:            "user",
			PreferredLocale: i18n.NormalizeLocale(locale),
			Status:          "active",
			CreatedAt:       time.Now(),
		}
		s.users[phone] = u
		s.persistUserLocked(u)
		createdNew = true
	} else if u.Status != "active" {
		return nil, errs.Forbidden(errs.CodeAccountDisabled)
	}
	res, err := s.issueUserTokenLocked(u)
	if err != nil {
		return nil, err
	}
	res.IsNewUser = createdNew
	return res, nil
}

const compactWeChatQrCSS = `.impowerBox .qrcode{width:184px;margin-top:0;border:0;box-shadow:none;}.impowerBox .title,.impowerBox .info,.impowerBox .status{display:none;}.wrp_code{margin-top:0;}`

func (s *Service) BuildWeChatQRCode(_ context.Context, fallbackRedirectURI string) (*WeChatQRCode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	wxConfigured := s.cfg.WeChatWeb.Configured()
	if !wxConfigured && !s.cfg.WeChatApp.Configured() {
		return nil, errs.Forbidden(errs.CodeWeChatLoginDisabled)
	}

	redirectURI := strings.TrimSpace(s.cfg.WeChatWeb.RedirectURI)
	if redirectURI == "" {
		redirectURI = strings.TrimSpace(fallbackRedirectURI)
	}
	if redirectURI == "" && strings.TrimSpace(s.cfg.AppBaseURL) != "" {
		redirectURI = strings.TrimRight(s.cfg.AppBaseURL, "/") + "/api/v1/auth/wechat/callback"
	}

	state := "wcs_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	s.wechatStates[state] = time.Now().Add(5 * time.Minute)
	delete(s.wechatScanResults, state)
	if s.redis != nil && s.redis.Enabled() {
		_ = s.redis.Set("halocanvas:wxstate:"+state, "pending", 5*time.Minute)
		_ = s.redis.Del("halocanvas:wxscan:" + state)
	}

	if !wxConfigured {
		return &WeChatQRCode{
			Enabled:      true,
			Configured:   false,
			IsSandbox:    true,
			State:        state,
			AppID:        "wx_dev_sandbox",
			RedirectURI:  redirectURI,
			AuthorizeURL: "halocanvas://wechat-qrconnect?state=" + url.QueryEscape(state),
		}, nil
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
		IsSandbox:    false,
		State:        state,
		AppID:        s.cfg.WeChatWeb.AppID,
		RedirectURI:  redirectURI,
		AuthorizeURL: authURL,
	}, nil
}

func (s *Service) HandleWeChatCallback(_ context.Context, code, state, loginType, locale string) (*WeChatCallbackResult, error) {
	code = strings.TrimSpace(code)
	state = strings.TrimSpace(state)
	lt := strings.ToLower(strings.TrimSpace(loginType))
	if lt == "" {
		lt = "web"
	}
	if code == "" {
		return nil, errs.BadRequest()
	}

	s.mu.Lock()
	if !s.cfg.WeChatWeb.Configured() && !s.cfg.WeChatApp.Configured() {
		s.mu.Unlock()
		return nil, errs.Forbidden(errs.CodeWeChatLoginDisabled)
	}
	var appID, appSecret, apiBase string
	apiBase = s.wechatAPIBase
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

	tokenURL := fmt.Sprintf(
		"%s/sns/oauth2/access_token?appid=%s&secret=%s&code=%s&grant_type=authorization_code",
		apiBase,
		url.QueryEscape(appID),
		url.QueryEscape(appSecret),
		url.QueryEscape(code),
	)
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Get(tokenURL)
	if err != nil {
		return nil, errs.New(errs.CodeInternal, http.StatusBadGateway, nil)
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	var wxTok struct {
		AccessToken string `json:"access_token"`
		OpenID      string `json:"openid"`
		UnionID     string `json:"unionid"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	_ = json.Unmarshal(rawBody, &wxTok)
	if wxTok.ErrCode != 0 || wxTok.OpenID == "" {
		return nil, errs.Unauthorized()
	}

	nickname := ""
	if wxTok.AccessToken != "" {
		infoURL := fmt.Sprintf(
			"%s/sns/userinfo?access_token=%s&openid=%s&lang=zh_CN",
			apiBase,
			url.QueryEscape(wxTok.AccessToken),
			url.QueryEscape(wxTok.OpenID),
		)
		if infoResp, iErr := httpClient.Get(infoURL); iErr == nil {
			b, _ := io.ReadAll(io.LimitReader(infoResp.Body, 4096))
			_ = infoResp.Body.Close()
			var info struct {
				Nickname string `json:"nickname"`
			}
			_ = json.Unmarshal(b, &info)
			nickname = strings.TrimSpace(info.Nickname)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var matched *User
	if wxTok.UnionID != "" {
		for _, u := range s.users {
			if u.WeChatUnionID == wxTok.UnionID && u.Status == "active" {
				matched = u
				break
			}
		}
	}
	if matched == nil {
		for _, u := range s.users {
			if u.WeChatOpenID == wxTok.OpenID && u.Status == "active" {
				matched = u
				break
			}
		}
	}
	if matched != nil {
		if locale != "" {
			matched.PreferredLocale = i18n.NormalizeLocale(locale)
		}
		authRes, err := s.issueUserTokenLocked(matched)
		if err != nil {
			return nil, err
		}
		res := &WeChatCallbackResult{Bound: true, Login: authRes}
		if state != "" {
			s.wechatScanResults[state] = wechatScanSession{
				Result:    res,
				ExpiresAt: time.Now().Add(3 * time.Minute),
			}
		}
		return res, nil
	}

	ticket := "wbt_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
	tkEntry := wechatBindTicket{
		OpenID:    wxTok.OpenID,
		UnionID:   wxTok.UnionID,
		Nickname:  nickname,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	}
	s.wechatBindTickets[ticket] = tkEntry
	if s.redis != nil && s.redis.Enabled() {
		if b, err := json.Marshal(tkEntry); err == nil {
			_ = s.redis.Set("halocanvas:wxticket:"+ticket, string(b), 10*time.Minute)
		}
	}
	res := &WeChatCallbackResult{
		Bound:      false,
		BindTicket: ticket,
		Nickname:   nickname,
	}
	if state != "" {
		s.wechatScanResults[state] = wechatScanSession{
			Result:    res,
			ExpiresAt: time.Now().Add(3 * time.Minute),
		}
	}
	return res, nil
}

func (s *Service) CheckWeChatScanStatus(_ context.Context, state string) (*WeChatScanStatus, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		return nil, errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if done, ok := s.wechatScanResults[state]; ok {
		delete(s.wechatScanResults, state)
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
	if !pending || now.After(exp) {
		delete(s.wechatStates, state)
		return &WeChatScanStatus{State: state, Status: "expired"}, nil
	}
	return &WeChatScanStatus{State: state, Status: "pending"}, nil
}

// SimulateWeChatScanDev enables 1-click end-to-end WeChat QR polling & phone-bind verification in non-prod environments.
func (s *Service) SimulateWeChatScanDev(_ context.Context, state, mode, locale string) (*WeChatCallbackResult, error) {
	if isProdEnv(s.cfg.AppEnv) {
		return nil, errs.Forbidden(errs.CodeForbidden)
	}
	state = strings.TrimSpace(state)
	s.mu.Lock()
	defer s.mu.Unlock()

	exp, ok := s.wechatStates[state]
	if !ok || time.Now().After(exp) {
		delete(s.wechatStates, state)
		return nil, errs.New(errs.CodeWeChatStateExpired, http.StatusBadRequest, nil)
	}
	delete(s.wechatStates, state)

	if strings.TrimSpace(mode) == "unbound" {
		ticket := "wbt_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
		s.wechatBindTickets[ticket] = wechatBindTicket{
			OpenID:    "oid_dev_" + state[max(0, len(state)-8):],
			UnionID:   "uid_dev_" + state[max(0, len(state)-8):],
			Nickname:  "微信创作者",
			ExpiresAt: time.Now().Add(10 * time.Minute),
		}
		res := &WeChatCallbackResult{
			Bound:      false,
			BindTicket: ticket,
			Nickname:   "微信创作者",
		}
		s.wechatScanResults[state] = wechatScanSession{
			Result:    res,
			ExpiresAt: time.Now().Add(3 * time.Minute),
		}
		return res, nil
	}

	targetPhone := strings.TrimSpace(s.cfg.AdminPhone)
	u := s.users[targetPhone]
	if u == nil {
		u = s.users[strings.TrimSpace(s.cfg.InitUserPhone)]
	}
	if u == nil {
		for _, candidate := range s.users {
			if candidate.Status == "active" {
				u = candidate
				break
			}
		}
	}
	if u == nil {
		return nil, errs.NotFound()
	}
	u.WeChatBound = true
	if locale != "" {
		u.PreferredLocale = i18n.NormalizeLocale(locale)
	}
	authRes, err := s.issueUserTokenLocked(u)
	if err != nil {
		return nil, err
	}
	res := &WeChatCallbackResult{Bound: true, Login: authRes}
	s.wechatScanResults[state] = wechatScanSession{
		Result:    res,
		ExpiresAt: time.Now().Add(3 * time.Minute),
	}
	return res, nil
}

// BindWeChatPhone binds a WeChat OpenID/UnionID ticket to a phone-primary-key account via SMS OTP or password.
func (s *Service) BindWeChatPhone(_ context.Context, in WeChatBindInput) (*AuthResult, error) {
	phone := strings.TrimSpace(in.Phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}

	s.mu.Lock()
	tk, ok := s.popWeChatTicketLocked(strings.TrimSpace(in.BindTicket), time.Now())
	if !ok {
		s.mu.Unlock()
		return nil, errs.New(errs.CodeWeChatBindTicketExpired, http.StatusBadRequest, nil)
	}

	// Verification mode 1: SMS OTP code
	if strings.TrimSpace(in.SMSCode) != "" {
		smsAllowed := s.smsSender.Enabled()
		s.mu.Unlock()
		if !smsAllowed {
			return nil, errs.Forbidden(errs.CodeSMSLoginDisabled)
		}
		if !s.otpStore.Verify(phone, in.SMSCode, time.Now()) {
			return nil, errs.New(errs.CodeSMSCodeInvalid, http.StatusBadRequest, nil)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		u, exists := s.users[phone]
		if !exists {
			if !s.registerEnabled {
				return nil, errs.Forbidden(errs.CodeRegisterDisabled)
			}
			nick := strings.TrimSpace(in.Nickname)
			if nick == "" {
				nick = tk.Nickname
			}
			if nick == "" {
				nick = "用户" + phone[max(0, len(phone)-4):]
			}
			u = &User{
				Phone:           phone,
				Nickname:        nick,
				Role:            "user",
				PreferredLocale: i18n.NormalizeLocale(in.Locale),
				Status:          "active",
				CreatedAt:       time.Now(),
			}
			s.users[phone] = u
		}
		u.WeChatOpenID = tk.OpenID
		if tk.UnionID != "" {
			u.WeChatUnionID = tk.UnionID
		}
		u.WeChatBound = true
		s.persistUserLocked(u)
		res, err := s.issueUserTokenLocked(u)
		if err != nil {
			return nil, err
		}
		res.IsNewUser = !exists
		return res, nil
	}

	// Verification mode 2: Password of existing phone account (or auto-create if password >= 6 & registerEnabled)
	defer s.mu.Unlock()
	u, exists := s.users[phone]
	if exists {
		if u.Status != "active" {
			return nil, errs.Forbidden(errs.CodeAccountDisabled)
		}
		if len(in.Password) < 6 || u.passwordHash == "" || bcrypt.CompareHashAndPassword([]byte(u.passwordHash), []byte(in.Password)) != nil {
			return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
		}
	} else {
		if len(in.Password) < 6 {
			return nil, errs.New(errs.CodePasswordTooShort, http.StatusBadRequest, nil)
		}
		if !s.registerEnabled {
			return nil, errs.Forbidden(errs.CodeRegisterDisabled)
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		nick := strings.TrimSpace(in.Nickname)
		if nick == "" {
			nick = tk.Nickname
		}
		if nick == "" {
			nick = "用户" + phone[max(0, len(phone)-4):]
		}
		u = &User{
			Phone:           phone,
			Nickname:        nick,
			Role:            "user",
			PreferredLocale: i18n.NormalizeLocale(in.Locale),
			Status:          "active",
			CreatedAt:       time.Now(),
			passwordHash:    string(hash),
		}
		s.users[phone] = u
	}
	u.WeChatOpenID = tk.OpenID
	if tk.UnionID != "" {
		u.WeChatUnionID = tk.UnionID
	}
	u.WeChatBound = true
	s.persistUserLocked(u)
	res, err := s.issueUserTokenLocked(u)
	if err != nil {
		return nil, err
	}
	res.IsNewUser = !exists
	return res, nil
}

func (s *Service) AdminLogin(_ context.Context, phone, password string) (*AdminAuthResult, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if len(password) < 6 {
		return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if adm, ok := s.admins[phone]; ok {
		if !adm.IsActive {
			return nil, errs.Forbidden(errs.CodeAccountDisabled)
		}
		if bcrypt.CompareHashAndPassword([]byte(adm.passwordHash), []byte(password)) != nil {
			return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
		}
		if !s.roleHasAdminAccessLocked(adm.Role) {
			return nil, errs.Forbidden(errs.CodeAdminAccessDenied)
		}
		return s.issueAdminTokenLocked(adm)
	}

	if u, ok := s.users[phone]; ok {
		if u.Status != "active" {
			return nil, errs.Forbidden(errs.CodeAccountDisabled)
		}
		if u.passwordHash == "" || bcrypt.CompareHashAndPassword([]byte(u.passwordHash), []byte(password)) != nil {
			return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
		}
		roleCode := normalizeRole(u.Role)
		if !s.roleHasAdminAccessLocked(roleCode) {
			return nil, errs.Forbidden(errs.CodeAdminAccessDenied)
		}
		adm := &AdminUser{
			Phone:        u.Phone,
			Name:         u.Nickname,
			Role:         roleCode,
			Permissions:  s.rolePermissionsLocked(roleCode),
			IsActive:     true,
			CreatedAt:    u.CreatedAt,
			passwordHash: u.passwordHash,
		}
		return s.issueAdminTokenLocked(adm)
	}

	return nil, errs.New(errs.CodeInvalidCredentials, http.StatusUnauthorized, nil)
}

func (s *Service) GetUser(_ context.Context, phone string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[strings.TrimSpace(phone)]
	if !ok {
		return nil, errs.NotFound()
	}
	cp := *u
	return &cp, nil
}

func (s *Service) UpdateLocale(_ context.Context, phone, locale string) (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[strings.TrimSpace(phone)]
	if !ok {
		return nil, errs.NotFound()
	}
	u.PreferredLocale = i18n.NormalizeLocale(locale)
	s.persistUserLocked(u)
	cp := *u
	return &cp, nil
}

func (s *Service) ListUsers(_ context.Context, query string) ([]User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]User, 0, len(s.users))
	for _, u := range s.users {
		if q == "" || strings.Contains(strings.ToLower(u.Nickname), q) || strings.Contains(strings.ToLower(u.Phone), q) {
			cp := *u
			cp.Role = normalizeRole(cp.Role)
			out = append(out, cp)
		}
	}
	return out, nil
}

func (s *Service) CreateUserAdmin(_ context.Context, phone, password, nickname string) (*User, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	pwd := strings.TrimSpace(password)
	if pwd == "" {
		pwd = s.cfg.InitUserPassword
	} else if len(pwd) < 6 {
		return nil, errs.New(errs.CodePasswordTooShort, http.StatusBadRequest, nil)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[phone]; exists {
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": phone})
	}
	nick := strings.TrimSpace(nickname)
	if nick == "" {
		nick = "用户" + phone[max(0, len(phone)-4):]
	}
	u := &User{
		Phone:           phone,
		Nickname:        nick,
		Role:            "user",
		PreferredLocale: i18n.LocaleZhCN,
		Status:          "active",
		CreatedAt:       time.Now(),
		passwordHash:    string(hash),
	}
	s.users[phone] = u
	s.persistUserLocked(u)
	cp := *u
	return &cp, nil
}

func (s *Service) ResetUserPasswordAdmin(_ context.Context, phone, newPassword string) error {
	phone = strings.TrimSpace(phone)
	pwd := strings.TrimSpace(newPassword)
	if pwd == "" {
		pwd = s.cfg.InitUserPassword
	} else if len(pwd) < 6 {
		return errs.New(errs.CodePasswordTooShort, http.StatusBadRequest, nil)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, exists := s.users[phone]
	adm, admExists := s.admins[phone]
	if !exists && !admExists {
		return errs.NotFound()
	}
	if exists {
		u.passwordHash = string(hash)
		s.persistUserLocked(u)
	}
	if admExists {
		adm.passwordHash = string(hash)
		s.persistAdminLocked(adm)
	}
	return nil
}

func (s *Service) DeleteUserAdmin(_ context.Context, operatorPhone, targetPhone string) error {
	operatorPhone = strings.TrimSpace(operatorPhone)
	targetPhone = strings.TrimSpace(targetPhone)
	if targetPhone == "" {
		return errs.BadRequest()
	}
	if operatorPhone != "" && operatorPhone == targetPhone {
		return errs.Forbidden(errs.CodeSelfDeleteForbidden)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, uExists := s.users[targetPhone]
	_, admExists := s.admins[targetPhone]
	if !uExists && !admExists {
		return errs.NotFound()
	}
	delete(s.users, targetPhone)
	delete(s.admins, targetPhone)
	s.deletePersistedUserLocked(targetPhone)
	return nil
}

func (s *Service) ListAdmins(_ context.Context) ([]AdminUser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AdminUser, 0, len(s.admins))
	for _, a := range s.admins {
		cp := *a
		cp.Role = normalizeRole(cp.Role)
		cp.Permissions = s.rolePermissionsLocked(cp.Role)
		out = append(out, cp)
	}
	return out, nil
}

func (s *Service) CreateAdminAccount(_ context.Context, phone, password, name, role string) (*AdminUser, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	pwd := strings.TrimSpace(password)
	if pwd == "" {
		pwd = s.cfg.AdminPassword
	} else if len(pwd) < 6 {
		return nil, errs.New(errs.CodePasswordTooShort, http.StatusBadRequest, nil)
	}
	role = normalizeRole(role)
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.roles[role]; !ok {
		role = "admin"
	}
	if _, exists := s.admins[phone]; exists {
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": phone})
	}
	if strings.TrimSpace(name) == "" {
		name = "运营管理员"
	}
	adm := &AdminUser{
		Phone:        phone,
		Name:         strings.TrimSpace(name),
		Role:         role,
		Permissions:  s.rolePermissionsLocked(role),
		IsActive:     true,
		CreatedAt:    time.Now(),
		passwordHash: string(hash),
	}
	s.admins[phone] = adm
	s.persistAdminLocked(adm)
	if _, uExists := s.users[phone]; !uExists {
		s.users[phone] = &User{
			Phone:           adm.Phone,
			Nickname:        adm.Name,
			Role:            adm.Role,
			PreferredLocale: i18n.LocaleZhCN,
			Status:          "active",
			CreatedAt:       adm.CreatedAt,
			passwordHash:    adm.passwordHash,
		}
		s.persistUserLocked(s.users[phone])
	}
	cp := *adm
	return &cp, nil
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

func (s *Service) issueUserTokenLocked(u *User) (*AuthResult, error) {
	now := time.Now()
	exp := now.Add(7 * 24 * time.Hour).Unix()
	roleCode := normalizeRole(u.Role)
	u.Role = roleCode
	tok, err := crypto.SignHS256(s.cfg.JWTSecret, crypto.SessionClaims{
		UserID:   u.Phone, // Phone is the sole user primary key
		Role:     roleCode,
		IssuedAt: now.Unix(),
		Exp:      exp,
	})
	if err != nil {
		return nil, err
	}
	return &AuthResult{AccessToken: tok, ExpiresAt: exp, User: *u}, nil
}

func (s *Service) issueAdminTokenLocked(adm *AdminUser) (*AdminAuthResult, error) {
	now := time.Now()
	exp := now.Add(12 * 3600 * time.Second).Unix()
	roleCode := normalizeRole(adm.Role)
	adm.Role = roleCode
	adm.Permissions = s.rolePermissionsLocked(roleCode)
	tok, err := crypto.SignHS256(s.cfg.JWTSecret, crypto.SessionClaims{
		UserID:   adm.Phone, // Admin phone primary key
		Role:     roleCode,
		IssuedAt: now.Unix(),
		Exp:      exp,
	})
	if err != nil {
		return nil, err
	}
	return &AdminAuthResult{AccessToken: tok, ExpiresAt: exp, Admin: *adm}, nil
}
