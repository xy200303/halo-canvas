package service

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/casbin/casbin/v3"
)

const (
	SeedRoleAdminID      = "01940000-0000-7000-8000-000000000001"
	SeedRoleUserID       = "01940000-0000-7000-8000-000000000002"
	SeedUserSuperAdminID = "01940000-0000-7000-8000-000000000011"
	SeedUserCreatorID    = "01940000-0000-7000-8000-000000000012"
)

var validPhoneRegexp = regexp.MustCompile(`^(1\d{10}|\+[1-9]\d{6,14})$`)

func IsValidPhone(phone string) bool {
	return validPhoneRegexp.MatchString(strings.TrimSpace(phone))
}

// User 表示统一账号实体（标准 36 字符 UUIDv7 主键 + 唯一手机号标识）。
type User struct {
	ID                 string     `json:"id"`
	Phone              string     `json:"phone"`
	Nickname           string     `json:"nickname"`
	Signature          string     `json:"signature"`
	AvatarURL          string     `json:"avatar_url"`
	Role               string     `json:"role"`
	Roles              []string   `json:"roles,omitempty"`
	WeChatBound        bool       `json:"wechat_bound"`
	PhoneChangeEnabled bool       `json:"phone_change_enabled"`
	WeChatOpenID       string     `json:"-"`
	WeChatUnionID      string     `json:"-"`
	PreferredLocale    string     `json:"preferred_locale"`
	Status             string     `json:"status"`
	TokenVersion       int        `json:"-"`
	LastLoginAt        *time.Time `json:"last_login_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	PasswordHash       string     `json:"-"`
}

// AdminProfile 同时兼容旧版字段（name/role/is_active）与新版 shadcn-admin 鉴权快照（id/nickname/signature/roles/permissions/is_super_admin）。
type AdminProfile struct {
	ID                 string    `json:"id"`
	Phone              string    `json:"phone"`
	Name               string    `json:"name"`
	Nickname           string    `json:"nickname"`
	Signature          string    `json:"signature"`
	AvatarURL          string    `json:"avatar_url"`
	PhoneChangeEnabled bool      `json:"phone_change_enabled"`
	Role               string    `json:"role"`
	Roles              []string  `json:"roles"`
	Permissions        []string  `json:"permissions"`
	IsSuperAdmin       bool      `json:"is_super_admin"`
	IsActive           bool      `json:"is_active"`
	Status             string    `json:"status"`
	CreatedAt          time.Time `json:"created_at"`
}

type AuthResult struct {
	AccessToken string `json:"access_token"`
	ExpiresAt   int64  `json:"expires_at"`
	User        User   `json:"user"`
	IsNewUser   bool   `json:"is_new_user,omitempty"`
}

type AdminAuthResult struct {
	AccessToken string       `json:"access_token"`
	ExpiresAt   int64        `json:"expires_at"`
	Admin       AdminProfile `json:"admin"`
}

type AdminAuthSettings struct {
	RegisterEnabled     bool   `json:"register_enabled"`
	SMSLoginEnabled     bool   `json:"sms_login_enabled"`
	SMSEnvConfigured    bool   `json:"sms_env_configured"`
	WeChatLoginEnabled  bool   `json:"wechat_login_enabled"`
	WeChatWebConfigured bool   `json:"wechat_web_configured"`
	WeChatAppIDMasked   string `json:"wechat_app_id_masked"`
	WeChatAppConfigured bool   `json:"wechat_app_configured"`
	WeChatRedirectURI   string `json:"wechat_redirect_uri"`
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

type RoleRecord struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsBuiltin   bool      `json:"is_builtin"`
	Status      string    `json:"status"`
	UserCount   int       `json:"user_count"`
	Permissions []string  `json:"permissions"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type UpdateProfileInput struct {
	Name      string
	Signature string
	Avatar    *string
}

type UpdatedProfileResult struct {
	Name      string `json:"name"`
	Nickname  string `json:"nickname"`
	Signature string `json:"signature"`
	AvatarURL string `json:"avatar_url"`
}

type UpsertRoleInput struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions,omitempty"`
}

type WeChatIdentity struct {
	OpenID   string
	UnionID  string
	Nickname string
}

// Store 抽象 IAM 领域持久化能力（含 Casbin 适配器绑定），由 iam/model 实现注入。
type Store interface {
	BindCasbin(enforcer *casbin.SyncedEnforcer) error
	LoadRegisterEnabled(ctx context.Context) (bool, bool, error)
	SaveRegisterEnabled(ctx context.Context, enabled bool) error

	ListRoles(ctx context.Context) ([]RoleRecord, error)
	SaveRole(ctx context.Context, role RoleRecord) error
	DeleteRole(ctx context.Context, code string) error

	ListUsers(ctx context.Context, keyword string) ([]User, error)
	GetUser(ctx context.Context, idOrPhone string) (*User, error)
	GetUserByPhone(ctx context.Context, phone string) (*User, error)
	GetUserByWeChat(ctx context.Context, unionID, openID string) (*User, error)
	GetUsersByKeys(ctx context.Context, idOrPhones []string) ([]User, error)
	CountUsers(ctx context.Context) (int64, error)
	SaveUser(ctx context.Context, user User) (*User, error)
	DeleteUser(ctx context.Context, userID string) error
}

// WeChatClient 抽象微信开放平台 OAuth2 code 换取身份信息，由 iam/client 实现注入。
type WeChatClient interface {
	ExchangeCode(ctx context.Context, appID, appSecret, code string) (*WeChatIdentity, error)
	SetBaseURL(baseURL string)
}
