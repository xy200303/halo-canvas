package billing

import (
	"context"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
	"github.com/shopspring/decimal"
)

const (
	DurationHour     = "hour"
	DurationDay      = "day"
	DurationLifetime = "lifetime"
)

type Plan struct {
	ID               string                `json:"id"`
	Code             string                `json:"code"`
	TierLevel        int                   `json:"tier_level"`
	Name             string                `json:"name"`
	NameI18n         map[string]string     `json:"name_i18n"`
	Description      string                `json:"description"`
	DescriptionI18n  map[string]string     `json:"description_i18n"`
	DurationUnit     string                `json:"duration_unit"`
	DurationValue    int                   `json:"duration_value"`
	IsPurchasable    bool                  `json:"is_purchasable"`
	PriceYuan        decimal.Decimal       `json:"price_yuan"`
	PromoPriceYuan   *decimal.Decimal      `json:"promo_price_yuan"`
	PromoLimit       int                   `json:"promo_limit"`
	PromoReserved    int                   `json:"promo_reserved"`
	PromoSold        int                   `json:"promo_sold"`
	InitialGrantYuan decimal.Decimal       `json:"initial_grant_yuan"`
	CycleGrantYuan   decimal.Decimal       `json:"cycle_grant_yuan"`
	GrantCyclesLimit int                   `json:"grant_cycles_limit"`
	Entitlements     crypto.EntitlementSet `json:"entitlements"`
	SortOrder        int                   `json:"sort_order"`
	IsRecommended    bool                  `json:"is_recommended"`
	IsActive         bool                  `json:"is_active"`
}

type CreditPack struct {
	ID           string            `json:"id"`
	Code         string            `json:"code"`
	Name         string            `json:"name"`
	NameI18n     map[string]string `json:"name_i18n"`
	AmountYuan   decimal.Decimal   `json:"amount_yuan"`
	BonusYuan    decimal.Decimal   `json:"bonus_yuan"`
	PriceYuan    decimal.Decimal   `json:"price_yuan"`
	MinTierLevel int               `json:"min_tier_level"`
	SortOrder    int               `json:"sort_order"`
	IsActive     bool              `json:"is_active"`
}

type Subscription struct {
	ID                       string          `json:"id"`
	UserID                   string          `json:"user_id"`
	PlanID                   string          `json:"plan_id"`
	PlanCode                 string          `json:"plan_code"`
	TierLevel                int             `json:"tier_level"`
	OrderID                  string          `json:"order_id,omitempty"`
	PaidAmountYuan           decimal.Decimal `json:"paid_amount_yuan"`
	Source                   string          `json:"source"`
	Status                   string          `json:"status"`
	UpgradedToID             string          `json:"upgraded_to_id,omitempty"`
	StartedAt                time.Time       `json:"started_at"`
	ExpiresAt                *time.Time      `json:"expires_at"`
	NextGrantAt              *time.Time      `json:"next_grant_at"`
	MaxGrantCycles           int             `json:"max_grant_cycles"`
	GrantedCycles            int             `json:"granted_cycles"`
	TotalGrantedYuan         decimal.Decimal `json:"total_granted_yuan"`
	RebindUsedCount          int             `json:"rebind_used_count"`
	RebindResetAt            *time.Time      `json:"rebind_reset_at"`
	OverrideEntitlements     map[string]any  `json:"override_entitlements,omitempty"`
	currentCycleGrantYuan    decimal.Decimal
	currentCycleConsumedYuan decimal.Decimal
}

// CreditWallet is a unified single-bucket non-expiring CNY balance wallet.
type CreditWallet struct {
	UserID        string          `json:"user_id"`
	AvailableYuan decimal.Decimal `json:"available_yuan"`
	FrozenYuan    decimal.Decimal `json:"frozen_yuan"`
	DebtYuan      decimal.Decimal `json:"debt_yuan"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type CreditHold struct {
	ID                   string          `json:"id"`
	UserID               string          `json:"user_id"`
	TaskID               string          `json:"task_id"`
	SourceSubscriptionID *string         `json:"source_subscription_id,omitempty"`
	AmountYuan           decimal.Decimal `json:"amount_yuan"`
	Status               string          `json:"status"`
	CreatedAt            time.Time       `json:"created_at"`
	subCyclePortionYuan  decimal.Decimal
}

type UpgradeQuote struct {
	FromPlanCode       string  `json:"from_plan_code"`
	ToPlanCode         string  `json:"to_plan_code"`
	OriginalYuan       string  `json:"original_yuan"`
	ProratedCreditYuan string  `json:"prorated_credit_yuan"`
	PayableYuan        string  `json:"payable_yuan"`
	UnissuedFullCycles int     `json:"unissued_full_cycles"`
	CurrentCycleRatio  string  `json:"current_cycle_ratio"`
	NewExpiresAt       *string `json:"new_expires_at"`
	ImmediateGrantYuan string  `json:"immediate_grant_yuan"`
	MaxGrantCycles     int     `json:"max_grant_cycles"`
}

type Order struct {
	ID           string          `json:"id"`
	OrderNo      string          `json:"order_no"`
	UserID       string          `json:"user_id"`
	OrderType    string          `json:"order_type"`
	TargetID     string          `json:"target_id"`
	OriginalYuan decimal.Decimal `json:"original_yuan"`
	DiscountYuan decimal.Decimal `json:"discount_yuan"`
	PayableYuan  decimal.Decimal `json:"payable_yuan"`
	IsPromo      bool            `json:"is_promo"`
	TosVersion   string          `json:"tos_version"`
	PayChannel   string          `json:"pay_channel,omitempty"`
	ChannelTxID  string          `json:"channel_tx_id,omitempty"`
	CodeURL      string          `json:"code_url,omitempty"`
	Status       string          `json:"status"`
	ExpiresAt    time.Time       `json:"expires_at"`
	PaidAt       *time.Time      `json:"paid_at,omitempty"`
	RefundedAt   *time.Time      `json:"refunded_at,omitempty"`
	RefundReason string          `json:"refund_reason,omitempty"`
	RefundTxID   string          `json:"refund_tx_id,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

type DeviceRecord struct {
	ID                string    `json:"id"`
	UserID            string    `json:"user_id"`
	DeviceFingerprint string    `json:"device_fingerprint"`
	DeviceName        string    `json:"device_name"`
	Platform          string    `json:"platform"`
	IsActive          bool      `json:"is_active"`
	BoundAt           time.Time `json:"bound_at"`
	LastSeenAt        time.Time `json:"last_seen_at"`
}

type LedgerEntry struct {
	ID                int64           `json:"id"`
	UserID            string          `json:"user_id"`
	IdempotencyKey    string          `json:"idempotency_key"`
	TxType            string          `json:"tx_type"`
	BalanceBeforeYuan decimal.Decimal `json:"balance_before_yuan"`
	DeltaYuan         decimal.Decimal `json:"delta_yuan"`
	BalanceAfterYuan  decimal.Decimal `json:"balance_after_yuan"`
	RefType           string          `json:"ref_type"`
	RefID             string          `json:"ref_id"`
	Remark            string          `json:"remark"`
	CreatedAt         time.Time       `json:"created_at"`
}

type EntitlementBundle struct {
	Token        string                   `json:"entitlement_jwt"`
	PublicKeyHex string                   `json:"public_key_hex"`
	Claims       crypto.EntitlementClaims `json:"claims"`
	Subscription *Subscription            `json:"subscription,omitempty"`
	Wallet       CreditWallet             `json:"wallet"`
	Devices      []DeviceRecord           `json:"devices"`
}

type InvoiceRequest struct {
	ID         string          `json:"id"`
	UserPhone  string          `json:"user_phone"`
	OrderNo    string          `json:"order_no"`
	TitleType  string          `json:"title_type"` // "personal" | "company"
	TitleName  string          `json:"title_name"`
	TaxNo      string          `json:"tax_no"`
	AmountYuan decimal.Decimal `json:"amount_yuan"`
	Email      string          `json:"email"`
	Status     string          `json:"status"` // "pending" | "issued"
	PDFFileID  string          `json:"pdf_file_id"`
	EmailSent  bool            `json:"email_sent"`
	EmailError string          `json:"email_error,omitempty"`
	IssuedAt   *time.Time      `json:"issued_at,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

type RedeemCodeSummary struct {
	ID         string          `json:"id"`
	BatchNo    string          `json:"batch_no"`
	RewardType string          `json:"reward_type"`
	PlanCode   string          `json:"plan_code,omitempty"`
	GrantYuan  decimal.Decimal `json:"grant_yuan"`
	MaxUses    int             `json:"max_uses"`
	UsedCount  int             `json:"used_count"`
	IsActive   bool            `json:"is_active"`
	CreatedAt  time.Time       `json:"created_at"`
}

// Contract exposes billing capabilities to other modules without exposing internal storage tables.
type Contract interface {
	ListCatalog(ctx context.Context, locale string, includeUnpurchasable bool) ([]Plan, []CreditPack, error)
	UpsertPlan(ctx context.Context, plan Plan) (Plan, error)
	UpsertCreditPack(ctx context.Context, pack CreditPack) (CreditPack, error)
	IssueEntitlement(ctx context.Context, userID, deviceFP, deviceName, platform string) (*EntitlementBundle, error)
	ListDevices(ctx context.Context, userID string) ([]DeviceRecord, error)
	RebindDevice(ctx context.Context, userID, oldDeviceFP, newDeviceFP, newDeviceName, platform string) (*EntitlementBundle, error)
	ClaimDeviceTrial(ctx context.Context, userID, deviceFP, clientIP string) (*Subscription, error)
	QuoteUpgrade(ctx context.Context, userID, targetPlanCode string) (*UpgradeQuote, error)
	CreateOrder(ctx context.Context, userID, orderType, targetCode, tosVersion string) (*Order, error)
	GetOrder(ctx context.Context, userID, orderNo string, isAdmin bool) (*Order, error)
	ListUserOrders(ctx context.Context, userID string) ([]Order, error)
	SetOrderPaymentSession(ctx context.Context, orderNo, payChannel, codeURL string) (*Order, error)
	ConfirmOrderPaid(ctx context.Context, orderNo, payChannel, channelTxID string) (*Order, error)
	CancelPendingOrder(ctx context.Context, userID, orderNo string) error
	SetOrderRefundTx(ctx context.Context, orderNo, refundTxID string)
	RefundOrderClawback(ctx context.Context, orderNo, reason string) error
	RedeemCode(ctx context.Context, userID, rawCode, clientIP string) (string, error)
	CreateRedeemBatch(ctx context.Context, batchNo, rewardType, planCode string, grantYuan decimal.Decimal, count int) ([]string, error)
	ListAllRedeemCodesAdmin(ctx context.Context) ([]RedeemCodeSummary, error)
	CreateInvoiceRequest(ctx context.Context, userPhone, orderNo, titleType, titleName, taxNo, email string) (*InvoiceRequest, error)
	ListUserInvoices(ctx context.Context, userPhone string) ([]InvoiceRequest, error)
	ListAllInvoicesAdmin(ctx context.Context) ([]InvoiceRequest, error)
	IssueInvoiceAdmin(ctx context.Context, invoiceID, pdfFileID string) (*InvoiceRequest, error)
	SetInvoiceEmailDelivery(ctx context.Context, invoiceID string, sent bool, errMsg string)
	HoldBalanceForTask(ctx context.Context, userID, taskID string, amountYuan decimal.Decimal) (*CreditHold, error)
	CaptureTaskHold(ctx context.Context, taskID string, actualYuan ...decimal.Decimal) error
	ReleaseTaskHold(ctx context.Context, taskID, reason string) error
	SweepMaintenance(ctx context.Context, holdTimeout time.Duration) ([]string, int)
	GetUserSnapshot(ctx context.Context, userID string) (*Subscription, CreditWallet, []LedgerEntry, error)
	GrantWelcomeBalanceOnce(ctx context.Context, userID string, amountYuan decimal.Decimal) (bool, error)
	AdminAdjustBalance(ctx context.Context, userID string, deltaYuan decimal.Decimal, remark string) (CreditWallet, error)
	ListAllSubscriptions(ctx context.Context) ([]Subscription, error)
	ListAllOrders(ctx context.Context) ([]Order, error)
	ListAllLedger(ctx context.Context) ([]LedgerEntry, error)
	DeletePlan(ctx context.Context, code string) error
	DeleteCreditPack(ctx context.Context, code string) error
	DeleteSubscriptionAdmin(ctx context.Context, id string) error
	DeleteOrderAdmin(ctx context.Context, orderNo string) error
	DeleteInvoiceAdmin(ctx context.Context, id string) error
	DeleteRedeemCodeAdmin(ctx context.Context, id string) error
	HasPaidOrders(ctx context.Context, userID string) bool
	PurgeUnpaidUserBilling(ctx context.Context, userID string)
}
