package service

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	billingcontract "halo-canvas/internal/module/billing/contract"
	"halo-canvas/internal/shared/crypto"
)

const (
	DurationHour     = "hour"
	DurationDay      = "day"
	DurationLifetime = "lifetime"
	CycleWindow      = 30 * 24 * time.Hour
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
	UserPhone                string          `json:"user_phone,omitempty"`
	Phone                    string          `json:"phone,omitempty"`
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
	CurrentCycleGrantYuan    decimal.Decimal `json:"current_cycle_grant_yuan"`
	CurrentCycleConsumedYuan decimal.Decimal `json:"current_cycle_consumed_yuan"`
	RebindUsedCount          int             `json:"rebind_used_count"`
	RebindResetAt            *time.Time      `json:"rebind_reset_at"`
}

type WalletAccount struct {
	ID        string          `json:"id"`
	UserID    string          `json:"user_id"`
	UserPhone string          `json:"user_phone,omitempty"`
	Currency  string          `json:"currency"`
	Balance   decimal.Decimal `json:"balance_yuan"`
	Frozen    decimal.Decimal `json:"frozen_yuan"`
	LedgerSeq int64           `json:"ledger_seq"`
	HoldSeq   int64           `json:"hold_seq"`
	Status    string          `json:"status"`
	UpdatedAt time.Time       `json:"updated_at"`
}

func (w WalletAccount) Available() decimal.Decimal {
	avail := w.Balance.Sub(w.Frozen).Round(6)
	if avail.IsNegative() {
		return decimal.Zero
	}
	return avail
}

func (w WalletAccount) Summary() billingcontract.WalletSummary {
	return billingcontract.WalletSummary{
		WalletID:  w.ID,
		UserID:    w.UserID,
		Currency:  w.Currency,
		Balance:   w.Balance,
		Frozen:    w.Frozen,
		Available: w.Available(),
		LedgerSeq: w.LedgerSeq,
		HoldSeq:   w.HoldSeq,
		Status:    w.Status,
		UpdatedAt: w.UpdatedAt,
	}
}

type LedgerEntry struct {
	ID            string          `json:"id"`
	WalletID      string          `json:"wallet_id"`
	UserID        string          `json:"user_id"`
	UserPhone     string          `json:"user_phone,omitempty"`
	Seq           int64           `json:"seq"`
	OperationKey  string          `json:"operation_key"`
	Currency      string          `json:"currency"`
	Kind          string          `json:"kind"` // topup | grant | consume | refund | reversal
	BalanceBefore decimal.Decimal `json:"balance_before_yuan"`
	Amount        decimal.Decimal `json:"delta_yuan"`
	BalanceAfter  decimal.Decimal `json:"balance_after_yuan"`
	HoldID        string          `json:"hold_id,omitempty"`
	OrderNo       string          `json:"order_no,omitempty"`
	OriginalID    string          `json:"original_id,omitempty"`
	OperatorID    string          `json:"operator_id,omitempty"`
	ReasonCode    string          `json:"reason_code,omitempty"`
	Remark        string          `json:"remark"`
	CreatedAt     time.Time       `json:"created_at"`
}

type HoldEvent struct {
	ID           string          `json:"id"`
	WalletID     string          `json:"wallet_id"`
	HoldID       string          `json:"hold_id"`
	Seq          int64           `json:"seq"`
	EventKey     string          `json:"event_key"`
	Kind         string          `json:"kind"` // reserve | release
	Delta        decimal.Decimal `json:"delta"`
	FrozenBefore decimal.Decimal `json:"frozen_before"`
	FrozenAfter  decimal.Decimal `json:"frozen_after"`
	ReasonCode   string          `json:"reason_code"`
	CreatedAt    time.Time       `json:"created_at"`
}

type BillingHold struct {
	ID                  string                        `json:"id"`
	WalletID            string                        `json:"wallet_id"`
	UserID              string                        `json:"user_id"`
	RequestKey          string                        `json:"request_key"`
	RequestDigest       string                        `json:"request_digest"`
	ModelKey            string                        `json:"model_key"`
	MediaType           string                        `json:"media_type"`
	Unit                string                        `json:"unit"`
	Funding             string                        `json:"funding"`
	PriceSnapshot       billingcontract.PriceSnapshot `json:"price_snapshot"`
	ReservedYuan        decimal.Decimal               `json:"reserved_yuan"`
	OutstandingHold     decimal.Decimal               `json:"outstanding_hold"`
	SettledYuan         *decimal.Decimal              `json:"settled_yuan,omitempty"`
	CostYuan            *decimal.Decimal              `json:"cost_yuan,omitempty"`
	ClampedMaxTokens    int                           `json:"clamped_max_tokens"`
	SubscriptionID      string                        `json:"subscription_id,omitempty"`
	SubCyclePortionYuan decimal.Decimal               `json:"sub_cycle_portion_yuan"`
	ClientKind          string                        `json:"client_kind,omitempty"`
	DispatchedAt        *time.Time                    `json:"dispatched_at,omitempty"`
	State               string                        `json:"state"`
	PromptTokens        int                           `json:"prompt_tokens"`
	CompletionTokens    int                           `json:"completion_tokens"`
	CachedTokens        int                           `json:"cached_tokens"`
	UsageUnits          decimal.Decimal               `json:"usage_units"`
	UpstreamID          string                        `json:"upstream_id,omitempty"`
	ReasonCode          string                        `json:"reason_code,omitempty"`
	ExpiresAt           time.Time                     `json:"expires_at"`
	ReviewDeadline      time.Time                     `json:"review_deadline"`
	SettledAt           *time.Time                    `json:"settled_at,omitempty"`
	CreatedAt           time.Time                     `json:"created_at"`
	UpdatedAt           time.Time                     `json:"updated_at"`
}

type SettlementQueueItem struct {
	ID          string    `json:"id"`
	HoldID      string    `json:"hold_id"`
	Payload     string    `json:"payload"`
	Attempts    int       `json:"attempts"`
	State       string    `json:"state"`
	LastError   string    `json:"last_error,omitempty"`
	NextRetryAt time.Time `json:"next_retry_at"`
	CreatedAt   time.Time `json:"created_at"`
}

type ReconcileIssue struct {
	WalletID string `json:"wallet_id"`
	UserID   string `json:"user_id"`
	Kind     string `json:"kind"`
	Expected string `json:"expected"`
	Observed string `json:"observed"`
	Detail   string `json:"detail"`
}

type ReconcileReport struct {
	CheckedWallets int              `json:"checked_wallets"`
	OKWallets      int              `json:"ok_wallets"`
	IssueCount     int              `json:"issue_count"`
	Issues         []ReconcileIssue `json:"issues"`
	CheckedAt      time.Time        `json:"checked_at"`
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
	UserPhone    string          `json:"user_phone,omitempty"`
	OrderType    string          `json:"order_type"`
	TargetCode   string          `json:"target_id"`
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

type EntitlementBundle struct {
	Token        string                        `json:"entitlement_jwt"`
	PublicKeyHex string                        `json:"public_key_hex"`
	Claims       crypto.EntitlementClaims      `json:"claims"`
	Subscription *Subscription                 `json:"subscription,omitempty"`
	Wallet       billingcontract.WalletSummary `json:"wallet"`
	Devices      []DeviceRecord                `json:"devices"`
}

type InvoiceRequest struct {
	ID          string          `json:"id"`
	UserID      string          `json:"user_id"`
	UserPhone   string          `json:"user_phone,omitempty"`
	OrderNo     string          `json:"order_no"`
	InvoiceNo   string          `json:"invoice_no"`
	TitleType   string          `json:"title_type"`
	TitleName   string          `json:"title_name"`
	TaxNo       string          `json:"tax_no"`
	AmountYuan  decimal.Decimal `json:"amount_yuan"`
	Email       string          `json:"email"`
	Remark      string          `json:"remark"`
	Status      string          `json:"status"`
	PDFFileID   string          `json:"pdf_file_id"`
	DownloadURL string          `json:"download_url,omitempty"`
	EmailSent   bool            `json:"email_sent"`
	EmailError  string          `json:"email_error,omitempty"`
	IssuedAt    *time.Time      `json:"issued_at,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

type RedeemCode struct {
	ID         string          `json:"id"`
	BatchNo    string          `json:"batch_no"`
	CodeHash   string          `json:"-"`
	RewardType string          `json:"reward_type"`
	PlanCode   string          `json:"plan_code,omitempty"`
	GrantYuan  decimal.Decimal `json:"grant_yuan"`
	MaxUses    int             `json:"max_uses"`
	UsedCount  int             `json:"used_count"`
	IsActive   bool            `json:"is_active"`
	ExpiresAt  *time.Time      `json:"expires_at,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

// Store 由 billing/model 实现，封装全部钱包行锁、链式流水、冻结事件、结算队列与订阅订单原子事务。
type Store interface {
	EnsureWallet(ctx context.Context, userID string, now time.Time) (*WalletAccount, error)
	GetWallet(ctx context.Context, userID string) (*WalletAccount, error)
	ListWallets(ctx context.Context) ([]WalletAccount, error)
	PostCredit(ctx context.Context, userID, opKey, kind string, amount decimal.Decimal, orderNo, operatorID, reasonCode, remark string, now time.Time) (*WalletAccount, bool, error)
	ReserveHold(ctx context.Context, userID, reqKey, reqDigest string, in billingcontract.PreChargeInput, reserved decimal.Decimal, clampedMax int, now time.Time) (*BillingHold, error)
	ClaimDispatch(ctx context.Context, disp billingcontract.Dispatch, now time.Time) error
	EnqueueSettlement(ctx context.Context, holdID, payload string, now time.Time) (*SettlementQueueItem, error)
	ApplySettlement(ctx context.Context, in billingcontract.SettleInput, queueID string, now time.Time) (*billingcontract.SettleReceipt, error)
	ClaimPendingSettlements(ctx context.Context, now time.Time, limit int) ([]SettlementQueueItem, error)
	RefundSettledHold(ctx context.Context, operatorID, holdID, reason string, now time.Time) error
	ReconcileAll(ctx context.Context, now time.Time) (*ReconcileReport, error)
	SweepExpired(ctx context.Context, holdTimeout time.Duration, now time.Time) ([]string, int, error)

	ListPlans(ctx context.Context) ([]Plan, error)
	GetPlan(ctx context.Context, code string) (*Plan, bool)
	SavePlan(ctx context.Context, plan Plan) error
	DeletePlan(ctx context.Context, code string) error

	ListPacks(ctx context.Context) ([]CreditPack, error)
	GetPack(ctx context.Context, code string) (*CreditPack, bool)
	SavePack(ctx context.Context, pack CreditPack) error
	DeletePack(ctx context.Context, code string) error

	GetActiveSubscription(ctx context.Context, userID string, now time.Time) (*Subscription, error)
	ListAllSubscriptions(ctx context.Context) ([]Subscription, error)
	DeleteSubscription(ctx context.Context, id string) error
	ActivateTrial(ctx context.Context, userID, deviceFP, clientIP string, plan Plan, now time.Time) (*Subscription, error)

	ListDevices(ctx context.Context, userID string) ([]DeviceRecord, error)
	SaveDevice(ctx context.Context, dev DeviceRecord) error
	BindDeviceWithLimit(ctx context.Context, dev DeviceRecord, maxDevices int, now time.Time) ([]DeviceRecord, error)
	RebindDevice(ctx context.Context, userID, oldFP string, newDev DeviceRecord, maxRebinds int, now time.Time) error

	CreateOrder(ctx context.Context, ord Order, reservePromoPlanCode string) error
	GetOrder(ctx context.Context, orderNo string) (*Order, bool)
	ListOrders(ctx context.Context, userID string) ([]Order, error)
	UpdateOrderSession(ctx context.Context, orderNo, payChannel, codeURL string) (*Order, error)
	CancelOrder(ctx context.Context, userID, orderNo string) error
	ConfirmOrderPaid(ctx context.Context, orderNo, payChannel, channelTxID string, now time.Time) (*Order, error)
	RefundOrder(ctx context.Context, operatorID, orderNo, reason, refundTxID string, now time.Time) error
	DeleteOrder(ctx context.Context, orderNo string) error
	HasPaidHistory(ctx context.Context, userID string) (bool, error)

	CreateRedeemCodes(ctx context.Context, items []RedeemCode) error
	RedeemCode(ctx context.Context, userID, codeHash, clientIP string, now time.Time) (string, error)
	ListRedeemCodes(ctx context.Context) ([]RedeemCode, error)
	DeleteRedeemCode(ctx context.Context, id string) error

	CreateInvoice(ctx context.Context, inv InvoiceRequest) (*InvoiceRequest, error)
	GetInvoice(ctx context.Context, id string) (*InvoiceRequest, bool)
	ListInvoices(ctx context.Context, userID string) ([]InvoiceRequest, error)
	UpdateInvoice(ctx context.Context, inv InvoiceRequest) error
	DeleteInvoice(ctx context.Context, id string) error

	ListLedger(ctx context.Context, userID string, limit int) ([]LedgerEntry, error)
}
