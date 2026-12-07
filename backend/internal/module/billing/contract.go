package billing

import (
	"context"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/crypto"
)

const (
	DurationHour     = "hour"
	DurationDay      = "day"
	DurationLifetime = "lifetime"

	BucketGrant = "grant"
	BucketTopup = "topup"
)

type Plan struct {
	ID                    string                `json:"id"`
	Code                  string                `json:"code"`
	TierLevel             int                   `json:"tier_level"`
	Name                  string                `json:"name"`
	NameI18n              map[string]string     `json:"name_i18n"`
	Description           string                `json:"description"`
	DescriptionI18n       map[string]string     `json:"description_i18n"`
	DurationUnit          string                `json:"duration_unit"`
	DurationValue         int                   `json:"duration_value"`
	IsPurchasable         bool                  `json:"is_purchasable"`
	PriceFen              int                   `json:"price_fen"`
	PromoPriceFen         *int                  `json:"promo_price_fen"`
	PromoLimit            int                   `json:"promo_limit"`
	PromoReserved         int                   `json:"promo_reserved"`
	PromoSold             int                   `json:"promo_sold"`
	InitialGrantCredits   int64                 `json:"initial_grant_credits"`
	InitialGrantValidDays int                   `json:"initial_grant_valid_days"`
	CycleGrantCredits     int64                 `json:"cycle_grant_credits"`
	GrantCyclesLimit      int                   `json:"grant_cycles_limit"`
	Entitlements          crypto.EntitlementSet `json:"entitlements"`
	SortOrder             int                   `json:"sort_order"`
	IsRecommended         bool                  `json:"is_recommended"`
	IsActive              bool                  `json:"is_active"`
}

type CreditPack struct {
	ID            string            `json:"id"`
	Code          string            `json:"code"`
	Name          string            `json:"name"`
	NameI18n      map[string]string `json:"name_i18n"`
	Credits       int64             `json:"credits"`
	BonusCredits  int64             `json:"bonus_credits"`
	PriceFen      int               `json:"price_fen"`
	MinTierLevel  int               `json:"min_tier_level"`
	SortOrder     int               `json:"sort_order"`
	IsActive      bool              `json:"is_active"`
}

type Subscription struct {
	ID                   string                 `json:"id"`
	UserID               string                 `json:"user_id"`
	PlanID               string                 `json:"plan_id"`
	PlanCode             string                 `json:"plan_code"`
	TierLevel            int                    `json:"tier_level"`
	OrderID              string                 `json:"order_id,omitempty"`
	PaidAmountFen        int                    `json:"paid_amount_fen"`
	Source               string                 `json:"source"`
	Status               string                 `json:"status"`
	UpgradedToID         string                 `json:"upgraded_to_id,omitempty"`
	StartedAt            time.Time              `json:"started_at"`
	ExpiresAt            *time.Time             `json:"expires_at"`
	NextGrantAt          *time.Time             `json:"next_grant_at"`
	MaxGrantCycles       int                    `json:"max_grant_cycles"`
	GrantedCycles        int                    `json:"granted_cycles"`
	TotalGrantedCredits  int64                  `json:"total_granted_credits"`
	RebindUsedCount      int                    `json:"rebind_used_count"`
	RebindResetAt        *time.Time             `json:"rebind_reset_at"`
	OverrideEntitlements map[string]any         `json:"override_entitlements,omitempty"`
}

type CreditWallet struct {
	UserID         string    `json:"user_id"`
	GrantAvailable int64     `json:"grant_available"`
	GrantFrozen    int64     `json:"grant_frozen"`
	TopupAvailable int64     `json:"topup_available"`
	TopupFrozen    int64     `json:"topup_frozen"`
	DebtCredits    int64     `json:"debt_credits"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type CreditGrant struct {
	ID              string     `json:"id"`
	UserID          string     `json:"user_id"`
	Bucket          string     `json:"bucket"`
	SourceType      string     `json:"source_type"`
	SourceID        string     `json:"source_id"`
	SubscriptionID  *string    `json:"subscription_id,omitempty"`
	InitialAmount   int64      `json:"initial_amount"`
	RemainingAmount int64      `json:"remaining_amount"`
	ExpiresAt       *time.Time `json:"expires_at"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
}

type BatchAllocation struct {
	BatchID string `json:"batch_id"`
	Bucket  string `json:"bucket"`
	Amount  int64  `json:"amount"`
}

type CreditHold struct {
	ID                   string            `json:"id"`
	UserID               string            `json:"user_id"`
	TaskID               string            `json:"task_id"`
	SourceSubscriptionID *string           `json:"source_subscription_id,omitempty"`
	GrantAmount          int64             `json:"grant_amount"`
	TopupAmount          int64             `json:"topup_amount"`
	BatchAllocations     []BatchAllocation `json:"batch_allocations"`
	Status               string            `json:"status"`
	CreatedAt            time.Time         `json:"created_at"`
}

type UpgradeQuote struct {
	FromPlanCode          string  `json:"from_plan_code"`
	ToPlanCode            string  `json:"to_plan_code"`
	OriginalFen           int     `json:"original_fen"`
	ProratedCreditFen     int     `json:"prorated_credit_fen"`
	PayableFen            int     `json:"payable_fen"`
	UnissuedFullCycles    int     `json:"unissued_full_cycles"`
	CurrentCycleRatio     string  `json:"current_cycle_ratio"`
	NewExpiresAt          *string `json:"new_expires_at"`
	ImmediateGrantCredits int64   `json:"immediate_grant_credits"`
	MaxGrantCycles        int     `json:"max_grant_cycles"`
}

type Order struct {
	ID          string     `json:"id"`
	OrderNo     string     `json:"order_no"`
	UserID      string     `json:"user_id"`
	OrderType   string     `json:"order_type"`
	TargetID    string     `json:"target_id"`
	OriginalFen int        `json:"original_fen"`
	DiscountFen int        `json:"discount_fen"`
	PayableFen  int        `json:"payable_fen"`
	IsPromo     bool       `json:"is_promo"`
	TosVersion  string     `json:"tos_version"`
	Status      string     `json:"status"`
	ExpiresAt   time.Time  `json:"expires_at"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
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
	ID             int64     `json:"id"`
	UserID         string    `json:"user_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	TxType         string    `json:"tx_type"`
	Bucket         string    `json:"bucket"`
	Delta          int64     `json:"delta"`
	BalanceAfter   int64     `json:"balance_after"`
	RefType        string    `json:"ref_type"`
	RefID          string    `json:"ref_id"`
	Remark         string    `json:"remark"`
	CreatedAt      time.Time `json:"created_at"`
}

type EntitlementBundle struct {
	Token         string                   `json:"entitlement_jwt"`
	PublicKeyHex  string                   `json:"public_key_hex"`
	Claims        crypto.EntitlementClaims `json:"claims"`
	Subscription  *Subscription            `json:"subscription,omitempty"`
	Wallet        CreditWallet             `json:"wallet"`
	ActiveBatches []CreditGrant            `json:"active_batches"`
	Devices       []DeviceRecord           `json:"devices"`
}

type InvoiceRequest struct {
	ID         string     `json:"id"`
	UserPhone  string     `json:"user_phone"`
	OrderNo    string     `json:"order_no"`
	TitleType  string     `json:"title_type"` // "personal" | "company"
	TitleName  string     `json:"title_name"`
	TaxNo      string     `json:"tax_no"`
	AmountFen  int        `json:"amount_fen"`
	Email      string     `json:"email"`
	Status     string     `json:"status"` // "pending" | "issued"
	PDFFileID  string     `json:"pdf_file_id"`
	IssuedAt   *time.Time `json:"issued_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type RedeemCodeSummary struct {
	ID               string    `json:"id"`
	BatchNo          string    `json:"batch_no"`
	RewardType       string    `json:"reward_type"`
	PlanCode         string    `json:"plan_code,omitempty"`
	GrantCredits     int64     `json:"grant_credits"`
	CreditsValidDays int       `json:"credits_valid_days"`
	MaxUses          int       `json:"max_uses"`
	UsedCount        int       `json:"used_count"`
	IsActive         bool      `json:"is_active"`
	CreatedAt        time.Time `json:"created_at"`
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
	ConfirmOrderPaid(ctx context.Context, orderNo, payChannel, channelTxID string) (*Order, error)
	CancelPendingOrder(ctx context.Context, userID, orderNo string) error
	RefundOrderClawback(ctx context.Context, orderNo, reason string) error
	RedeemCode(ctx context.Context, userID, rawCode, clientIP string) (string, error)
	CreateRedeemBatch(ctx context.Context, batchNo, rewardType, planCode string, grantCredits int64, validDays, count int) ([]string, error)
	ListAllRedeemCodesAdmin(ctx context.Context) ([]RedeemCodeSummary, error)
	CreateInvoiceRequest(ctx context.Context, userPhone, orderNo, titleType, titleName, taxNo, email string) (*InvoiceRequest, error)
	ListUserInvoices(ctx context.Context, userPhone string) ([]InvoiceRequest, error)
	ListAllInvoicesAdmin(ctx context.Context) ([]InvoiceRequest, error)
	IssueInvoiceAdmin(ctx context.Context, invoiceID, pdfFileID string) (*InvoiceRequest, error)
	HoldCreditsForTask(ctx context.Context, userID, taskID string, credits int64) (*CreditHold, error)
	CaptureTaskHold(ctx context.Context, taskID string) error
	ReleaseTaskHold(ctx context.Context, taskID, reason string) error
	GetUserSnapshot(ctx context.Context, userID string) (*Subscription, CreditWallet, []LedgerEntry, error)
	AdminAdjustCredits(ctx context.Context, userID, bucket string, delta int64, remark string) (CreditWallet, error)
	ListAllSubscriptions(ctx context.Context) ([]Subscription, error)
	ListAllOrders(ctx context.Context) ([]Order, error)
	ListAllLedger(ctx context.Context) ([]LedgerEntry, error)
}
