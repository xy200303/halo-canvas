package service

import (
	"time"

	"github.com/shopspring/decimal"
	"halo-canvas/internal/shared/errs"
)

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
	default:
		return errs.BadRequest()
	}
	return nil
}

func EffectivePlanPrice(p Plan) (priceYuan decimal.Decimal, isPromo bool) {
	if p.PromoPriceYuan != nil && p.PromoLimit > 0 && (p.PromoSold+p.PromoReserved) < p.PromoLimit {
		return p.PromoPriceYuan.Round(2), true
	}
	return p.PriceYuan.Round(2), false
}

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

func RefreshLifetimeRebindWindow(sub *Subscription, now time.Time) {
	if sub == nil || sub.ExpiresAt != nil {
		return
	}
	if sub.RebindResetAt == nil || !now.Before(*sub.RebindResetAt) {
		sub.RebindUsedCount = 0
		next := now.Add(365 * 24 * time.Hour)
		sub.RebindResetAt = &next
	}
}

// CalculateUpgradeQuote 使用 shopspring/decimal 计算跨高档位升级分段补差价（零浮点数）。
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
		cycleGrantBase := sub.CurrentCycleGrantYuan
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
