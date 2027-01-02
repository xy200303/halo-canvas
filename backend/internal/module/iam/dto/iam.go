package dto

import "github.com/shopspring/decimal"

type PublicConfigResponse struct {
	RegisterEnabled     bool     `json:"register_enabled"`
	SMSLoginEnabled     bool     `json:"sms_login_enabled"`
	WeChatLoginEnabled  bool     `json:"wechat_login_enabled"`
	WeChatWebConfigured bool     `json:"wechat_web_configured"`
	WeChatAppConfigured bool     `json:"wechat_app_configured"`
	WeChatAppID         string   `json:"wechat_app_id,omitempty"`
	WeChatRedirectURI   string   `json:"wechat_redirect_uri,omitempty"`
	AdminInitialized    bool     `json:"admin_initialized"`
	StorageDriver       string   `json:"storage_driver"`
	DocsURL             string   `json:"docs_url"`
	SupportContact      string   `json:"support_contact"`
	BillingDisplayMode  string   `json:"billing_display_mode"`
	CreditsPerYuan      string   `json:"credits_per_yuan"`
	PaymentChannels     []string `json:"payment_channels"`
}

type BootstrapRequest struct {
	AdminPhone       string `json:"admin_phone"`
	AdminPassword    string `json:"admin_password"`
	AdminName        string `json:"admin_name"`
	InitUserPhone    string `json:"init_user_phone,omitempty"`
	InitUserPassword string `json:"init_user_password,omitempty"`
	InitUserName     string `json:"init_user_name,omitempty"`
}

type PasswordLoginRequest struct {
	Phone    string `json:"phone"`
	Account  string `json:"account"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type RegisterRequest struct {
	Phone            string `json:"phone"`
	Password         string `json:"password"`
	Nickname         string `json:"nickname"`
	SMSCode          string `json:"sms_code,omitempty"`
	WeChatBindTicket string `json:"wechat_bind_ticket,omitempty"`
	Locale           string `json:"locale,omitempty"`
}

type SMSSendRequest struct {
	Phone string `json:"phone"`
}

type SMSSendResponse struct {
	CooldownSeconds int `json:"cooldown_seconds"`
}

type SMSLoginRequest struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

type WeChatCallbackRequest struct {
	Code      string `json:"code"`
	State     string `json:"state"`
	LoginType string `json:"login_type"`
}

type WeChatBindRequest struct {
	BindTicket string `json:"bind_ticket"`
	Phone      string `json:"phone"`
	Password   string `json:"password,omitempty"`
	SMSCode    string `json:"sms_code,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
	Locale     string `json:"locale,omitempty"`
}

type UpdateLocaleRequest struct {
	Locale string `json:"locale"`
}

type UpdateProfileRequest struct {
	Name      string  `json:"name"`
	Nickname  string  `json:"nickname"`
	Signature string  `json:"signature"`
	Avatar    *string `json:"avatar"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type SendPhoneChangeCodeRequest struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

type ChangePhoneRequest struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

type UpdateAuthSettingsRequest struct {
	RegisterEnabled *bool `json:"register_enabled"`
}

type CreateUserAdminRequest struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
	Nickname string `json:"nickname"`
	Name     string `json:"name"`
	Role     string `json:"role"`
}

type ResetPasswordRequest struct {
	NewPassword string `json:"new_password"`
	Password    string `json:"password"`
}

type AdjustCreditsRequest struct {
	DeltaYuan decimal.Decimal `json:"delta_yuan"`
	Remark    string          `json:"remark"`
}

type SetUserRoleRequest struct {
	Role string `json:"role"`
}

type UpdateUserStatusRequest struct {
	Status string `json:"status"`
}

type CreateAdminRequest struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Role     string `json:"role"`
}

type UpsertRoleRequest struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions,omitempty"`
}

type UpdateRolePermsRequest struct {
	Permissions []string `json:"permissions"`
}

type ActionResultResponse struct {
	Deleted bool   `json:"deleted,omitempty"`
	Reset   bool   `json:"reset,omitempty"`
	ID      string `json:"id,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Code    string `json:"code,omitempty"`
}
