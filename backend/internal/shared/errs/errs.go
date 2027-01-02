package errs

import "net/http"

const (
	CodeBadRequest               = "BAD_REQUEST"
	CodeUnauthorized             = "UNAUTHORIZED"
	CodeInvalidCredentials       = "INVALID_CREDENTIALS"
	CodePasswordTooShort         = "PASSWORD_TOO_SHORT"
	CodeAccountDisabled          = "ACCOUNT_DISABLED"
	CodeAdminAccessDenied        = "ADMIN_ACCESS_DENIED"
	CodeSelfRoleChangeForbidden  = "SELF_ROLE_CHANGE_FORBIDDEN"
	CodeBuiltinRoleProtected     = "BUILTIN_ROLE_PROTECTED"
	CodeBuiltinDictProtected     = "BUILTIN_DICT_PROTECTED"
	CodeCreditsAdjustInvalid     = "CREDITS_ADJUST_INVALID"
	CodeInvoiceFieldsRequired    = "INVOICE_FIELDS_REQUIRED"
	CodePromptSourceInvalid      = "PROMPT_SOURCE_INVALID"
	CodePluginRegistryInvalid    = "PLUGIN_REGISTRY_INVALID"
	CodeDocsURLInvalid           = "DOCS_URL_INVALID"
	CodeSnapshotQuotaExceeded    = "SNAPSHOT_QUOTA_EXCEEDED"
	CodeForbidden                = "FORBIDDEN"
	CodeNotFound                 = "NOT_FOUND"
	CodeRateLimited              = "RATE_LIMITED"
	CodeInternal                 = "INTERNAL_ERROR"
	CodeInvalidPhone             = "INVALID_PHONE"
	CodePhoneAlreadyExists       = "PHONE_ALREADY_EXISTS"
	CodeRegisterDisabled         = "REGISTER_DISABLED"
	CodeSMSLoginDisabled         = "SMS_LOGIN_DISABLED"
	CodeSMSCooldownActive        = "SMS_COOLDOWN_ACTIVE"
	CodeSMSCodeInvalid           = "SMS_CODE_INVALID"
	CodeWeChatLoginDisabled      = "WECHAT_LOGIN_DISABLED"
	CodeWeChatStateExpired       = "WECHAT_STATE_EXPIRED"
	CodeWeChatBindTicketExpired  = "WECHAT_BIND_TICKET_EXPIRED"
	CodeBootstrapAlreadyInit     = "BOOTSTRAP_ALREADY_INITIALIZED"
	CodeCreditsInsufficient      = "CREDITS_INSUFFICIENT"
	CodeAccountDebtFrozen        = "ACCOUNT_DEBT_FROZEN"
	CodeSubscriptionAlreadySame  = "SUBSCRIPTION_ALREADY_ACTIVE"
	CodeSubscriptionHigherTier   = "SUBSCRIPTION_ALREADY_HIGHER_TIER"
	CodePlanFiniteGrantRequired  = "PLAN_FINITE_GRANT_REQUIRED"
	CodePackTierRequired         = "CREDIT_PACK_TIER_REQUIRED"
	CodeOrderAlreadyPending      = "ORDER_ALREADY_PENDING"
	CodePromoSoldOut             = "PROMO_SOLD_OUT"
	CodeDeviceLimitReached       = "DEVICE_LIMIT_REACHED"
	CodeDeviceRebindExhausted    = "DEVICE_REBIND_EXHAUSTED"
	CodeTrialAlreadyClaimed      = "TRIAL_ALREADY_CLAIMED"
	CodeRedeemCodeInvalid        = "REDEEM_CODE_INVALID"
	CodeModelTierRequired        = "MODEL_TIER_REQUIRED"
	CodeModerationBlocked        = "MODERATION_BLOCKED"
	CodePresignLimitExceeded     = "PRESIGN_LIMIT_EXCEEDED"
	CodeCommunityShareNotFound   = "COMMUNITY_SHARE_NOT_FOUND"
	CodeCommunityCommentEmpty    = "COMMUNITY_COMMENT_EMPTY"
	CodePaymentChannelUnconfig   = "PAYMENT_CHANNEL_UNCONFIGURED"
	CodePaymentGatewayError      = "PAYMENT_GATEWAY_ERROR"
	CodeSelfDeleteForbidden      = "SELF_DELETE_FORBIDDEN"
	CodeBuiltinPlanProtected     = "BUILTIN_PLAN_PROTECTED"
	CodeResourceInUse            = "RESOURCE_IN_USE"
	CodePaidOrderProtected       = "PAID_ORDER_PROTECTED"
	CodeTaskStillRunning         = "TASK_STILL_RUNNING"
	CodeHoldConflict             = "HOLD_CONFLICT"
	CodeDispatchForbidden        = "DISPATCH_FORBIDDEN"
	CodeReviewClosed             = "REVIEW_CLOSED"
	CodePriceNotConfigured       = "PRICE_NOT_CONFIGURED"
	CodeProfileInvalid           = "PROFILE_INVALID"
	CodeAvatarInvalid            = "AVATAR_INVALID"
	CodeCurrentPasswordWrong     = "CURRENT_PASSWORD_INCORRECT"
	CodePasswordRuleInvalid      = "PASSWORD_RULE_INVALID"
	CodeUpstreamDiscoveryFailed  = "UPSTREAM_DISCOVERY_FAILED"
)

type AppError struct {
	Code       string            `json:"code"`
	HTTPStatus int               `json:"-"`
	Params     map[string]string `json:"params,omitempty"`
}

func (e *AppError) Error() string {
	return e.Code
}

func New(code string, status int, params map[string]string) *AppError {
	return &AppError{
		Code:       code,
		HTTPStatus: status,
		Params:     params,
	}
}

func BadRequest(params ...map[string]string) *AppError {
	return New(CodeBadRequest, http.StatusBadRequest, firstParams(params))
}

func Unauthorized() *AppError {
	return New(CodeUnauthorized, http.StatusUnauthorized, nil)
}

func Forbidden(code string, params ...map[string]string) *AppError {
	if code == "" {
		code = CodeForbidden
	}
	return New(code, http.StatusForbidden, firstParams(params))
}

func Conflict(code string, params ...map[string]string) *AppError {
	return New(code, http.StatusConflict, firstParams(params))
}

func PaymentRequired(code string, params ...map[string]string) *AppError {
	return New(code, http.StatusPaymentRequired, firstParams(params))
}

func NotFound() *AppError {
	return New(CodeNotFound, http.StatusNotFound, nil)
}

func firstParams(list []map[string]string) map[string]string {
	if len(list) > 0 {
		return list[0]
	}
	return nil
}
