package billing

import (
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/shopspring/decimal"
)

const cycleWindow = 30 * 24 * time.Hour

// ValidatePlanFiniteGrant enforces the core business invariant:
// software entitlement may be 'lifetime', but balance grant cycles MUST always be finite (>= 0)
// and prices/grants must never be negative.
func ValidatePlanFiniteGrant(p Plan) error {
	if p.GrantCyclesLimit < 0 {
		return errs.BadRequest(map[string]string{"reason": errs.CodePlanFiniteGrantRequired})
	}
	if p.PriceYuan.IsNegative() || p.InitialGrantYuan.IsNegative() || p.CycleGrantYuan.IsNegative() {
		return errs.BadRequest()
	}
	if p.PromoPriceYuan != nil && p.PromoPriceYuan.IsNegative() {
		return errs.BadRequest()
	}
	switch p.DurationUnit {
	case DurationHour, DurationDay:
		if p.DurationValue <= 0 {
			return errs.BadRequest()
		}
	case DurationLifetime:
		// Lifetime entitlement has no expiration date, while GrantCyclesLimit remains strictly finite.
	default:
		return errs.BadRequest()
	}
	return nil
}

// EffectivePlanPrice returns the active early-bird promotional price when promo seats remain, or regular price.
func EffectivePlanPrice(p Plan) (priceYuan decimal.Decimal, isPromo bool) {
	if p.PromoPriceYuan != nil && p.PromoLimit > 0 && (p.PromoSold+p.PromoReserved) < p.PromoLimit {
		return p.PromoPriceYuan.Round(2), true
	}
	return p.PriceYuan.Round(2), false
}

// ValidateSubscriptionPurchase enforces single-active-subscription rules:
// 1) In-period same-tier stacking is blocked (SUBSCRIPTION_ALREADY_ACTIVE);
// 2) In-period downgrade is blocked (SUBSCRIPTION_ALREADY_HIGHER_TIER).
func ValidateSubscriptionPurchase(current *Subscription, target Plan) error {
	if !target.IsPurchasable || !target.IsActive {
		return errs.BadRequest()
	}
	if current == nil || current.Status != "active" {
		return nil
	}
	if current.PlanCode == target.Code || current.TierLevel == target.TierLevel {
		return errs.Conflict(errs.CodeSubscriptionAlreadySame)
	}
	if target.TierLevel < current.TierLevel {
		return errs.Conflict(errs.CodeSubscriptionHigherTier, map[string]string{
			"current_plan": current.PlanCode,
		})
	}
	return nil
}

// CalculatePlanExpiry returns nil for lifetime plans or now + duration for timed plans.
func CalculatePlanExpiry(p Plan, now time.Time) *time.Time {
	switch p.DurationUnit {
	case DurationLifetime:
		return nil
	case DurationHour:
		exp := now.Add(time.Duration(p.DurationValue) * time.Hour)
		return &exp
	default:
		exp := now.Add(time.Duration(p.DurationValue) * 24 * time.Hour)
		return &exp
	}
}

// CalculateUpgradeQuote computes the segmented anti-abuse proration quote using shopspring/decimal (zero float64 / zero int64 scaling).
// Formula: prorated_credit_yuan = RoundDown((paid_amount_yuan / N) * (unissued_full_cycles + min(time_ratio, unfrozen_grant_ratio)), 2)
func CalculateUpgradeQuote(
	sub Subscription,
	toPlan Plan,
	cycleStart time.Time,
	cycleEnd time.Time,
	now time.Time,
	currentCycleUnfrozenGrantYuan decimal.Decimal,
) (*UpgradeQuote, error) {
	if err := ValidateSubscriptionPurchase(&sub, toPlan); err != nil {
		return nil, err
	}

	targetPriceYuan, _ := EffectivePlanPrice(toPlan)
	proratedYuan := decimal.Zero
	unissuedCycles := 0
	cycleRatioStr := "0.0000"

	if sub.PaidAmountYuan.GreaterThan(decimal.Zero) && sub.MaxGrantCycles > 0 {
		totalCyclesDec := decimal.NewFromInt(int64(sub.MaxGrantCycles))
		singleCyclePrice := sub.PaidAmountYuan.Div(totalCyclesDec)

		if sub.MaxGrantCycles > sub.GrantedCycles {
			unissuedCycles = sub.MaxGrantCycles - sub.GrantedCycles
		}

		timeRatio := decimal.Zero
		totalSec := int64(cycleEnd.Sub(cycleStart) / time.Second)
		remSec := int64(cycleEnd.Sub(now) / time.Second)
		if totalSec > 0 && remSec > 0 {
			if remSec > totalSec {
				remSec = totalSec
			}
			timeRatio = decimal.NewFromInt(remSec).Div(decimal.NewFromInt(totalSec))
		}

		grantRatio := decimal.Zero
		cycleGrantBase := sub.currentCycleGrantYuan
		if cycleGrantBase.LessThanOrEqual(decimal.Zero) {
			cycleGrantBase = sub.TotalGrantedYuan
		}
		if cycleGrantBase.GreaterThan(decimal.Zero) && currentCycleUnfrozenGrantYuan.GreaterThan(decimal.Zero) {
			clamped := currentCycleUnfrozenGrantYuan
			if clamped.GreaterThan(cycleGrantBase) {
				clamped = cycleGrantBase
			}
			grantRatio = clamped.Div(cycleGrantBase)
		}

		currentRatio := decimal.Min(timeRatio, grantRatio)
		cycleRatioStr = currentRatio.StringFixed(4)

		totalCreditDec := singleCyclePrice.Mul(decimal.NewFromInt(int64(unissuedCycles)).Add(currentRatio))
		proratedYuan = totalCreditDec.RoundDown(2)
		if proratedYuan.GreaterThan(targetPriceYuan) {
			proratedYuan = targetPriceYuan
		}
		if proratedYuan.IsNegative() {
			proratedYuan = decimal.Zero
		}
	}

	var newExpiresStr *string
	if exp := CalculatePlanExpiry(toPlan, now); exp != nil {
		formatted := exp.UTC().Format(time.RFC3339)
		newExpiresStr = &formatted
	}

	immediateYuan := toPlan.InitialGrantYuan
	if toPlan.GrantCyclesLimit > 0 {
		immediateYuan = immediateYuan.Add(toPlan.CycleGrantYuan)
	}

	payableYuan := targetPriceYuan.Sub(proratedYuan)
	if payableYuan.IsNegative() {
		payableYuan = decimal.Zero
	}

	return &UpgradeQuote{
		FromPlanCode:       sub.PlanCode,
		ToPlanCode:         toPlan.Code,
		OriginalYuan:       targetPriceYuan.StringFixed(2),
		ProratedCreditYuan: proratedYuan.StringFixed(2),
		PayableYuan:        payableYuan.StringFixed(2),
		UnissuedFullCycles: unissuedCycles,
		CurrentCycleRatio:  cycleRatioStr,
		NewExpiresAt:       newExpiresStr,
		ImmediateGrantYuan: immediateYuan.StringFixed(2),
		MaxGrantCycles:     toPlan.GrantCyclesLimit,
	}, nil
}

// AdvanceRollingGrants performs lazy 30-day rolling balance grants into the single non-expiring CNY wallet
// while strictly enforcing finite max_grant_cycles (granted balance never expires once credited).
func AdvanceRollingGrants(
	sub *Subscription,
	plan Plan,
	wallet *CreditWallet,
	now time.Time,
) (grantedYuan decimal.Decimal, cyclesIssued int) {
	if sub == nil || sub.Status != "active" {
		return decimal.Zero, 0
	}

	// Issue any 30-day cycles whose grant timestamp arrived before subscription expiration, bounded by MaxGrantCycles.
	for sub.NextGrantAt != nil && !now.Before(*sub.NextGrantAt) && sub.GrantedCycles < sub.MaxGrantCycles {
		if sub.ExpiresAt != nil && !sub.NextGrantAt.Before(*sub.ExpiresAt) {
			sub.NextGrantAt = nil
			break
		}
		sub.GrantedCycles++
		if plan.CycleGrantYuan.GreaterThan(decimal.Zero) {
			wallet.AvailableYuan = wallet.AvailableYuan.Add(plan.CycleGrantYuan).Round(6)
			sub.TotalGrantedYuan = sub.TotalGrantedYuan.Add(plan.CycleGrantYuan).Round(6)
			sub.currentCycleGrantYuan = plan.CycleGrantYuan
			sub.currentCycleConsumedYuan = decimal.Zero
			grantedYuan = grantedYuan.Add(plan.CycleGrantYuan).Round(6)
			cyclesIssued++
		}
		if sub.GrantedCycles < sub.MaxGrantCycles {
			next := sub.NextGrantAt.Add(cycleWindow)
			if sub.ExpiresAt != nil && !next.Before(*sub.ExpiresAt) {
				sub.NextGrantAt = nil
			} else {
				sub.NextGrantAt = &next
			}
		} else {
			sub.NextGrantAt = nil
		}
	}

	if sub.ExpiresAt != nil && !now.Before(*sub.ExpiresAt) {
		sub.Status = "expired"
		sub.NextGrantAt = nil
		sub.currentCycleGrantYuan = decimal.Zero
		sub.currentCycleConsumedYuan = decimal.Zero
	}

	return grantedYuan, cyclesIssued
}

// AllocateWalletHold freezes required CNY balance from the single-bucket wallet.
func AllocateWalletHold(
	wallet *CreditWallet,
	sub *Subscription,
	taskID string,
	requiredYuan decimal.Decimal,
	now time.Time,
) (*CreditHold, error) {
	req := requiredYuan.RoundCeil(6)
	if req.LessThanOrEqual(decimal.Zero) {
		return nil, errs.BadRequest()
	}
	if wallet.DebtYuan.GreaterThan(decimal.Zero) {
		return nil, errs.Forbidden(errs.CodeAccountDebtFrozen, map[string]string{
			"debt": wallet.DebtYuan.StringFixed(2),
		})
	}
	if wallet.AvailableYuan.LessThan(req) {
		return nil, errs.PaymentRequired(errs.CodeCreditsInsufficient, map[string]string{
			"required":  req.StringFixed(4),
			"available": wallet.AvailableYuan.StringFixed(4),
		})
	}

	wallet.AvailableYuan = wallet.AvailableYuan.Sub(req).Round(6)
	wallet.FrozenYuan = wallet.FrozenYuan.Add(req).Round(6)
	wallet.UpdatedAt = now

	var srcSubCopy *string
	subPortion := decimal.Zero
	if sub != nil && sub.Status == "active" {
		s := sub.ID
		srcSubCopy = &s
		remCycleGrant := sub.currentCycleGrantYuan.Sub(sub.currentCycleConsumedYuan)
		if remCycleGrant.GreaterThan(decimal.Zero) {
			subPortion = decimal.Min(req, remCycleGrant)
			sub.currentCycleConsumedYuan = sub.currentCycleConsumedYuan.Add(subPortion).Round(6)
		}
	}

	return &CreditHold{
		ID:                   uuid.NewString(),
		UserID:               wallet.UserID,
		TaskID:               taskID,
		SourceSubscriptionID: srcSubCopy,
		AmountYuan:           req,
		Status:               "pending",
		CreatedAt:            now,
		subCyclePortionYuan:  subPortion,
	}, nil
}

// ReleaseHold releases frozen balance on task failure while preventing pre-upgrade prorated subscription grants from leaking back.
func ReleaseHold(
	wallet *CreditWallet,
	hold *CreditHold,
	currentActiveSub *Subscription,
	now time.Time,
) (refundedYuan decimal.Decimal, writtenOffSubPortionYuan decimal.Decimal) {
	if hold == nil || hold.Status != "pending" {
		return decimal.Zero, decimal.Zero
	}

	wallet.FrozenYuan = wallet.FrozenYuan.Sub(hold.AmountYuan).Round(6)
	if wallet.FrozenYuan.IsNegative() {
		wallet.FrozenYuan = decimal.Zero
	}

	sameActiveSub := hold.SourceSubscriptionID != nil &&
		currentActiveSub != nil &&
		currentActiveSub.Status == "active" &&
		*hold.SourceSubscriptionID == currentActiveSub.ID

	nonSubPortion := hold.AmountYuan.Sub(hold.subCyclePortionYuan)
	if nonSubPortion.IsNegative() {
		nonSubPortion = decimal.Zero
	}

	if sameActiveSub || hold.SourceSubscriptionID == nil {
		refundedYuan = hold.AmountYuan
		if sameActiveSub && hold.subCyclePortionYuan.GreaterThan(decimal.Zero) {
			currentActiveSub.currentCycleConsumedYuan = currentActiveSub.currentCycleConsumedYuan.Sub(hold.subCyclePortionYuan).Round(6)
			if currentActiveSub.currentCycleConsumedYuan.IsNegative() {
				currentActiveSub.currentCycleConsumedYuan = decimal.Zero
			}
		}
	} else {
		// Source subscription was upgraded/cancelled while task was frozen: restore user's permanent topup portion only.
		refundedYuan = nonSubPortion
		writtenOffSubPortionYuan = hold.subCyclePortionYuan
	}

	wallet.AvailableYuan = wallet.AvailableYuan.Add(refundedYuan).Round(6)
	wallet.UpdatedAt = now
	hold.Status = "released"
	return refundedYuan, writtenOffSubPortionYuan
}

// ApplyClawback deducts refunded order balance from AvailableYuan and records any deficit in DebtYuan.
func ApplyClawback(wallet *CreditWallet, revokeYuan decimal.Decimal, now time.Time) (deductedYuan decimal.Decimal, newDebtYuan decimal.Decimal) {
	rev := revokeYuan.Round(6)
	if rev.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, decimal.Zero
	}
	if wallet.AvailableYuan.GreaterThanOrEqual(rev) {
		wallet.AvailableYuan = wallet.AvailableYuan.Sub(rev).Round(6)
		wallet.UpdatedAt = now
		return rev, decimal.Zero
	}
	deductedYuan = wallet.AvailableYuan
	newDebtYuan = rev.Sub(deductedYuan).Round(6)
	wallet.AvailableYuan = decimal.Zero
	wallet.DebtYuan = wallet.DebtYuan.Add(newDebtYuan).Round(6)
	wallet.UpdatedAt = now
	return deductedYuan, newDebtYuan
}

// RefreshLifetimeRebindWindow resets RebindUsedCount every 365 days for lifetime licenses.
func RefreshLifetimeRebindWindow(sub *Subscription, now time.Time) {
	if sub == nil || sub.ExpiresAt != nil {
		return
	}
	if sub.RebindResetAt == nil {
		next := sub.StartedAt.Add(365 * 24 * time.Hour)
		sub.RebindResetAt = &next
	}
	if !now.Before(*sub.RebindResetAt) {
		sub.RebindUsedCount = 0
		next := now.Add(365 * 24 * time.Hour)
		sub.RebindResetAt = &next
	}
}
