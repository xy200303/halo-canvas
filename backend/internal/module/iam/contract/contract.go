package contract

import (
	"context"
	"time"
)

type UserSummary struct {
	ID              string    `json:"id"`
	Phone           string    `json:"phone"`
	Nickname        string    `json:"nickname"`
	Signature       string    `json:"signature"`
	AvatarURL       string    `json:"avatar_url"`
	Role            string    `json:"role"`
	WeChatBound     bool      `json:"wechat_bound"`
	PreferredLocale string    `json:"preferred_locale"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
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

type Directory interface {
	SessionResolver
	GetPublicAuthConfig(ctx context.Context) PublicAuthConfig
	FindUser(ctx context.Context, idOrPhone string) (*UserSummary, error)
	ResolveUsers(ctx context.Context, userIDs []string) (map[string]UserSummary, error)
	CountUsers(ctx context.Context) (int64, error)
}
