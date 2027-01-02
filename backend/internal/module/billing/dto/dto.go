package dto

import (
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/shared/crypto"
)

type EntitlementRequest struct {
	DeviceFingerprint string `json:"device_fingerprint"`
	DeviceName        string `json:"device_name"`
	Platform          string `json:"platform"`
}

type RebindDeviceRequest struct {
	OldDeviceFingerprint string `json:"old_device_fingerprint"`
	NewDeviceFingerprint string `json:"new_device_fingerprint"`
	NewDeviceName        string `json:"new_device_name"`
	Platform             string `json:"platform"`
}

type UpgradeQuoteRequest struct {
	TargetPlanCode string `json:"target_plan_code"`
}

type CreateOrderRequest struct {
	OrderType  string `json:"order_type"`
	TargetCode string `json:"target_code"`
	TargetID   string `json:"target_id"`
	TosVersion string `json:"tos_version"`
	PayChannel string `json:"pay_channel"`
}

type SwitchPayChannelRequest struct {
	PayChannel string `json:"pay_channel"`
}

type OrderCheckoutView struct {
	ID                string          `json:"id"`
	OrderNo           string          `json:"order_no"`
	UserID            string          `json:"user_id"`
	UserPhone         string          `json:"user_phone,omitempty"`
	OrderType         string          `json:"order_type"`
	TargetID          string          `json:"target_id"`
	OriginalYuan      decimal.Decimal `json:"original_yuan"`
	DiscountYuan      decimal.Decimal `json:"discount_yuan"`
	PayableYuan       decimal.Decimal `json:"payable_yuan"`
	IsPromo           bool            `json:"is_promo"`
	TosVersion        string          `json:"tos_version"`
	PayChannel        string          `json:"pay_channel,omitempty"`
	ChannelTxID       string          `json:"channel_tx_id,omitempty"`
	CodeURL           string          `json:"code_url,omitempty"`
	QRSVGDataURL      string          `json:"qr_svg_data_url,omitempty"`
	AvailableChannels []string        `json:"available_channels"`
	Status            string          `json:"status"`
	ExpiresAt         time.Time       `json:"expires_at"`
	PaidAt            *time.Time      `json:"paid_at,omitempty"`
	RefundedAt        *time.Time      `json:"refunded_at,omitempty"`
	RefundReason      string          `json:"refund_reason,omitempty"`
	RefundTxID        string          `json:"refund_tx_id,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
}

type WalletView struct {
	WalletID  string          `json:"wallet_id"`
	UserID    string          `json:"user_id"`
	UserPhone string          `json:"user_phone,omitempty"`
	Phone     string          `json:"phone,omitempty"`
	Currency  string          `json:"currency"`
	Balance   decimal.Decimal `json:"balance_yuan"`
	Frozen    decimal.Decimal `json:"frozen_yuan"`
	Available decimal.Decimal `json:"available_yuan"`
	Debt      decimal.Decimal `json:"debt_yuan"`
	LedgerSeq int64           `json:"ledger_seq"`
	HoldSeq   int64           `json:"hold_seq"`
	Status    string          `json:"status"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type LedgerEntryView struct {
	ID            string          `json:"id"`
	WalletID      string          `json:"wallet_id"`
	UserID        string          `json:"user_id"`
	UserPhone     string          `json:"user_phone,omitempty"`
	Seq           int64           `json:"seq"`
	OperationKey  string          `json:"operation_key"`
	Currency      string          `json:"currency"`
	Kind          string          `json:"kind"`
	TxType        string          `json:"tx_type"`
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

type RedeemRequest struct {
	Code string `json:"code"`
}

type CreateInvoiceRequest struct {
	OrderNo   string `json:"order_no"`
	TitleType string `json:"title_type"`
	TitleName string `json:"title_name"`
	TaxNo     string `json:"tax_no"`
	Email     string `json:"email"`
}

type PlanUpsertRequest struct {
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
	InitialGrantYuan decimal.Decimal       `json:"initial_grant_yuan"`
	CycleGrantYuan   decimal.Decimal       `json:"cycle_grant_yuan"`
	GrantCyclesLimit int                   `json:"grant_cycles_limit"`
	Entitlements     crypto.EntitlementSet `json:"entitlements"`
	SortOrder        int                   `json:"sort_order"`
	IsRecommended    bool                  `json:"is_recommended"`
	IsActive         bool                  `json:"is_active"`
}

type CreditPackUpsertRequest struct {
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

type RefundOrderRequest struct {
	Reason string `json:"reason"`
}

type CreateRedeemBatchRequest struct {
	BatchNo     string          `json:"batch_no"`
	Prefix      string          `json:"prefix"`
	RewardType  string          `json:"reward_type"`
	TargetType  string          `json:"target_type"`
	PlanCode    string          `json:"plan_code"`
	TargetCode  string          `json:"target_code"`
	GrantYuan   decimal.Decimal `json:"grant_yuan"`
	Count       int             `json:"count"`
	MaxUses     int             `json:"max_uses"`
	ExpiresDays int             `json:"expires_days"`
	ExpiresAt   *time.Time      `json:"expires_at"`
}

type IssueInvoiceRequest struct {
	InvoiceNo string `json:"invoice_no"`
	PDFBase64 string `json:"pdf_base64"`
	Remark    string `json:"remark"`
}

type WalletAdjustRequest struct {
	DeltaYuan decimal.Decimal `json:"delta_yuan"`
	Remark    string          `json:"remark"`
}
