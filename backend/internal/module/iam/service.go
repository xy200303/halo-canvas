package iam

import (
	"context"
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

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/sms"
	"golang.org/x/crypto/bcrypt"
)

var validPhoneRegexp = regexp.MustCompile(`^(1\d{10}|\+[1-9]\d{6,14})$`)

func IsValidPhone(phone string) bool {
	return validPhoneRegexp.MatchString(strings.TrimSpace(phone))
}

// User uses Phone as the sole primary key across all tables and APIs.
type User struct {
	Phone           string    `json:"phone"`
	Nickname        string    `json:"nickname"`
	AvatarURL       string    `json:"avatar_url"`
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
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	passwordHash string
}

type AuthResult struct {
	AccessToken string `json:"access_token"`
	ExpiresAt   int64  `json:"expires_at"`
	User        User   `json:"user"`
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
	RegisterEnabled    *bool `json:"register_enabled"`
	SMSLoginEnabled    *bool `json:"sms_login_enabled"`
	WeChatLoginEnabled *bool `json:"wechat_login_enabled"`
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
	State        string `json:"state"`
	AppID        string `json:"app_id"`
	RedirectURI  string `json:"redirect_uri"`
	AuthorizeURL string `json:"authorize_url"`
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
	BindWeChatPhone(ctx context.Context, in WeChatBindInput) (*AuthResult, error)
	AdminLogin(ctx context.Context, phone, password string) (*AdminAuthResult, error)
	GetUser(ctx context.Context, phone string) (*User, error)
	UpdateLocale(ctx context.Context, phone, locale string) (*User, error)
	ListUsers(ctx context.Context, query string) ([]User, error)
	CreateUserAdmin(ctx context.Context, phone, password, nickname string) (*User, error)
	ResetUserPasswordAdmin(ctx context.Context, phone, newPassword string) error
	ListAdmins(ctx context.Context) ([]AdminUser, error)
	CreateAdminAccount(ctx context.Context, phone, password, name, role string) (*AdminUser, error)
}

type wechatBindTicket struct {
	OpenID    string
	UnionID   string
	Nickname  string
	ExpiresAt time.Time
}

type Service struct {
	mu                sync.RWMutex
	cfg               config.Config
	smsSender         *sms.Sender
	otpStore          *sms.OTPStore
	wechatAPIBase     string
	registerEnabled   bool
	smsLoginSwitch    bool
	wechatLoginSwitch bool
	users             map[string]*User      // keyed by phone PK
	admins            map[string]*AdminUser // keyed by phone PK
	wechatStates      map[string]time.Time
	wechatBindTickets map[string]wechatBindTicket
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
		smsLoginSwitch:    cfg.SMS.Enabled,
		wechatLoginSwitch: true,
		users:             make(map[string]*User),
		admins:            make(map[string]*AdminUser),
		wechatStates:      make(map[string]time.Time),
		wechatBindTickets: make(map[string]wechatBindTicket),
	}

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
			Role:         "super_admin",
			IsActive:     true,
			CreatedAt:    time.Now(),
			passwordHash: string(adminHash),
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
	smsOn := s.smsLoginSwitch && s.smsSender.Enabled()
	wxWebCfg := s.cfg.WeChatWeb.Configured()
	wxAppCfg := s.cfg.WeChatApp.Configured()
	return PublicAuthConfig{
		RegisterEnabled:     s.registerEnabled,
		SMSLoginEnabled:     smsOn,
		WeChatLoginEnabled:  s.wechatLoginSwitch && (wxWebCfg || wxAppCfg),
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
	return AdminAuthSettings{
		RegisterEnabled:     s.registerEnabled,
		SMSLoginEnabled:     s.smsLoginSwitch,
		SMSEnvConfigured:    s.smsSender.Enabled(),
		WeChatLoginEnabled:  s.wechatLoginSwitch,
		WeChatWebConfigured: s.cfg.WeChatWeb.Configured(),
		WeChatAppIDMasked:   maskAppID(s.cfg.WeChatWeb.AppID),
		WeChatAppConfigured: s.cfg.WeChatApp.Configured(),
		WeChatRedirectURI:   s.cfg.WeChatWeb.RedirectURI,
	}
}

func (s *Service) UpdateAdminAuthSettings(_ context.Context, in UpdateAuthSettingsInput) AdminAuthSettings {
	s.mu.Lock()
	if in.RegisterEnabled != nil {
		s.registerEnabled = *in.RegisterEnabled
	}
	if in.SMSLoginEnabled != nil {
		s.smsLoginSwitch = *in.SMSLoginEnabled
	}
	if in.WeChatLoginEnabled != nil {
		s.wechatLoginSwitch = *in.WeChatLoginEnabled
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
		return nil, errs.BadRequest()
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
		Role:         "super_admin",
		IsActive:     true,
		CreatedAt:    time.Now(),
		passwordHash: string(adminHash),
	}
	s.admins[adminPhone] = adm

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
				PreferredLocale: i18n.LocaleZhCN,
				Status:          "active",
				CreatedAt:       time.Now(),
				passwordHash:    string(uHash),
			}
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
		return nil, errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	u, exists := s.users[phone]
	if !exists {
		return nil, errs.Unauthorized()
	}
	if u.Status != "active" {
		return nil, errs.Forbidden(errs.CodeForbidden)
	}
	if u.passwordHash == "" || bcrypt.CompareHashAndPassword([]byte(u.passwordHash), []byte(password)) != nil {
		return nil, errs.Unauthorized()
	}
	if locale != "" {
		u.PreferredLocale = i18n.NormalizeLocale(locale)
	}
	return s.issueUserTokenLocked(u)
}

func (s *Service) RegisterByPhone(_ context.Context, in RegisterInput) (*AuthResult, error) {
	phone := strings.TrimSpace(in.Phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	if len(in.Password) < 6 {
		return nil, errs.BadRequest()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.registerEnabled {
		return nil, errs.Forbidden(errs.CodeRegisterDisabled)
	}
	if _, exists := s.users[phone]; exists {
		return nil, errs.Conflict(errs.CodePhoneAlreadyExists, map[string]string{"phone": phone})
	}
	if strings.TrimSpace(in.SMSCode) != "" && s.smsLoginSwitch && s.smsSender.Enabled() {
		if !s.otpStore.Verify(phone, in.SMSCode, time.Now()) {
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
		WeChatBound:     openID != "" || unionID != "",
		WeChatOpenID:    openID,
		WeChatUnionID:   unionID,
		PreferredLocale: i18n.NormalizeLocale(in.Locale),
		Status:          "active",
		CreatedAt:       time.Now(),
		passwordHash:    string(hash),
	}
	s.users[phone] = u
	return s.issueUserTokenLocked(u)
}

// SendSMSCode validates phone & Fail-Closed Tencent SMS configuration, enforces 60s cooldown, and sends a 6-digit OTP.
func (s *Service) SendSMSCode(_ context.Context, phone string) (int, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return 0, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}

	s.mu.RLock()
	smsAllowed := s.smsLoginSwitch && s.smsSender.Enabled()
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
	smsAllowed := s.smsLoginSwitch && s.smsSender.Enabled()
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
	if !exists {
		if !s.registerEnabled {
			return nil, errs.Forbidden(errs.CodeRegisterDisabled)
		}
		u = &User{
			Phone:           phone,
			Nickname:        "用户" + phone[max(0, len(phone)-4):],
			PreferredLocale: i18n.NormalizeLocale(locale),
			Status:          "active",
			CreatedAt:       time.Now(),
		}
		s.users[phone] = u
	} else if u.Status != "active" {
		return nil, errs.Forbidden(errs.CodeForbidden)
	}
	return s.issueUserTokenLocked(u)
}

func (s *Service) BuildWeChatQRCode(_ context.Context, fallbackRedirectURI string) (*WeChatQRCode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.wechatLoginSwitch || !s.cfg.WeChatWeb.Configured() {
		return nil, errs.Forbidden(errs.CodeWeChatLoginDisabled)
	}
	redirectURI := strings.TrimSpace(s.cfg.WeChatWeb.RedirectURI)
	if redirectURI == "" {
		redirectURI = strings.TrimSpace(fallbackRedirectURI)
	}
	state := "wcs_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	s.wechatStates[state] = time.Now().Add(5 * time.Minute)

	authURL := fmt.Sprintf(
		"https://open.weixin.qq.com/connect/qrconnect?appid=%s&redirect_uri=%s&response_type=code&scope=snsapi_login&state=%s#wechat_redirect",
		url.QueryEscape(s.cfg.WeChatWeb.AppID),
		url.QueryEscape(redirectURI),
		url.QueryEscape(state),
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
	if !s.wechatLoginSwitch {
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
		return &WeChatCallbackResult{Bound: true, Login: authRes}, nil
	}

	ticket := "wbt_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
	s.wechatBindTickets[ticket] = wechatBindTicket{
		OpenID:    wxTok.OpenID,
		UnionID:   wxTok.UnionID,
		Nickname:  nickname,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	}
	return &WeChatCallbackResult{
		Bound:      false,
		BindTicket: ticket,
		Nickname:   nickname,
	}, nil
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
		smsAllowed := s.smsLoginSwitch && s.smsSender.Enabled()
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
		return s.issueUserTokenLocked(u)
	}

	// Verification mode 2: Password of existing phone account (or auto-create if password >= 6 & registerEnabled)
	defer s.mu.Unlock()
	if len(in.Password) < 6 {
		return nil, errs.BadRequest()
	}
	u, exists := s.users[phone]
	if exists {
		if u.Status != "active" {
			return nil, errs.Forbidden(errs.CodeForbidden)
		}
		if u.passwordHash == "" || bcrypt.CompareHashAndPassword([]byte(u.passwordHash), []byte(in.Password)) != nil {
			return nil, errs.Unauthorized()
		}
	} else {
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
	return s.issueUserTokenLocked(u)
}

func (s *Service) AdminLogin(_ context.Context, phone, password string) (*AdminAuthResult, error) {
	phone = strings.TrimSpace(phone)
	s.mu.RLock()
	adm, ok := s.admins[phone]
	s.mu.RUnlock()
	if !ok || !adm.IsActive {
		return nil, errs.Unauthorized()
	}
	if bcrypt.CompareHashAndPassword([]byte(adm.passwordHash), []byte(password)) != nil {
		return nil, errs.Unauthorized()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.issueAdminTokenLocked(adm)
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
			out = append(out, *u)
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
	if len(pwd) < 6 {
		pwd = s.cfg.InitUserPassword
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
		PreferredLocale: i18n.LocaleZhCN,
		Status:          "active",
		CreatedAt:       time.Now(),
		passwordHash:    string(hash),
	}
	s.users[phone] = u
	cp := *u
	return &cp, nil
}

func (s *Service) ResetUserPasswordAdmin(_ context.Context, phone, newPassword string) error {
	phone = strings.TrimSpace(phone)
	pwd := strings.TrimSpace(newPassword)
	if len(pwd) < 6 {
		pwd = s.cfg.InitUserPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, exists := s.users[phone]
	if !exists {
		return errs.NotFound()
	}
	u.passwordHash = string(hash)
	return nil
}

func (s *Service) ListAdmins(_ context.Context) ([]AdminUser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AdminUser, 0, len(s.admins))
	for _, a := range s.admins {
		out = append(out, *a)
	}
	return out, nil
}

func (s *Service) CreateAdminAccount(_ context.Context, phone, password, name, role string) (*AdminUser, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return nil, errs.New(errs.CodeInvalidPhone, http.StatusBadRequest, nil)
	}
	pwd := strings.TrimSpace(password)
	if len(pwd) < 6 {
		pwd = s.cfg.AdminPassword
	}
	role = strings.TrimSpace(role)
	if role != "super_admin" && role != "operator" && role != "finance" {
		role = "operator"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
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
		IsActive:     true,
		CreatedAt:    time.Now(),
		passwordHash: string(hash),
	}
	s.admins[phone] = adm
	cp := *adm
	return &cp, nil
}

func (s *Service) popWeChatTicketLocked(ticket string, now time.Time) (wechatBindTicket, bool) {
	tk, ok := s.wechatBindTickets[ticket]
	delete(s.wechatBindTickets, ticket)
	if !ok || now.After(tk.ExpiresAt) || tk.OpenID == "" {
		return wechatBindTicket{}, false
	}
	return tk, true
}

func (s *Service) issueUserTokenLocked(u *User) (*AuthResult, error) {
	now := time.Now()
	exp := now.Add(7 * 24 * time.Hour).Unix()
	tok, err := crypto.SignHS256(s.cfg.JWTSecret, crypto.SessionClaims{
		UserID:   u.Phone, // Phone is the sole user primary key
		Role:     "user",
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
	tok, err := crypto.SignHS256(s.cfg.JWTSecret, crypto.SessionClaims{
		UserID:   adm.Phone, // Admin phone primary key
		Role:     adm.Role,
		IssuedAt: now.Unix(),
		Exp:      exp,
	})
	if err != nil {
		return nil, err
	}
	return &AdminAuthResult{AccessToken: tok, ExpiresAt: exp, Admin: *adm}, nil
}
