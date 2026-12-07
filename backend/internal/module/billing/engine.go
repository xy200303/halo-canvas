package billing

import (
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/shopspring/decimal"
)

const cycleWindow = 30 * 24 * time.Hour

// ValidatePlanFiniteGrant enforces the core business invariant:
// software entitlement may be 'lifetime', but credit grant cycles MUST always be finite (>= 0).
func ValidatePlanFiniteGrant(p Plan) error {
	if p.GrantCyclesLimit < 0 {
		return errs.BadRequest(map[string]string{"reason": errs.CodePlanFiniteGrantRequired})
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
func EffectivePlanPrice(p Plan) (priceFen int, isPromo bool) {
	if p.PromoPriceFen != nil && p.PromoLimit > 0 && (p.PromoSold+p.PromoReserved) < p.PromoLimit {
		return *p.PromoPriceFen, true
	}
	return p.PriceFen, false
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

// CalculateUpgradeQuote computes the segmented anti-abuse proration quote using shopspring/decimal (zero float64).
// Formula: prorated_credit_fen = floor((paid_amount_fen / N) * (unissued_full_cycles + min(time_ratio, unfrozen_grant_ratio)))
func CalculateUpgradeQuote(
	sub Subscription,
	toPlan Plan,
	cycleStart time.Time,
	cycleEnd time.Time,
	now time.Time,
	currentCycleUnfrozenGrant int64,
) (*UpgradeQuote, error) {
	if err := ValidateSubscriptionPurchase(&sub, toPlan); err != nil {
		return nil, err
	}

	targetPriceFen, _ := EffectivePlanPrice(toPlan)
	proratedFen := 0
	unissuedCycles := 0
	cycleRatioStr := "0.0000"

	if sub.PaidAmountFen > 0 && sub.MaxGrantCycles > 0 {
		totalCyclesDec := decimal.NewFromInt(int64(sub.MaxGrantCycles))
		singleCyclePrice := decimal.NewFromInt(int64(sub.PaidAmountFen)).Div(totalCyclesDec)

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
		if sub.TotalGrantedCredits > 0 && currentCycleUnfrozenGrant > 0 {
			clamped := currentCycleUnfrozenGrant
			if clamped > sub.TotalGrantedCredits {
				clamped = sub.TotalGrantedCredits
			}
			grantRatio = decimal.NewFromInt(clamped).Div(decimal.NewFromInt(sub.TotalGrantedCredits))
		}

		currentRatio := decimal.Min(timeRatio, grantRatio)
		cycleRatioStr = currentRatio.StringFixed(4)

		totalCreditDec := singleCyclePrice.Mul(decimal.NewFromInt(int64(unissuedCycles)).Add(currentRatio))
		proratedFen = int(totalCreditDec.Floor().IntPart())
		if proratedFen > targetPriceFen {
			proratedFen = targetPriceFen
		}
		if proratedFen < 0 {
			proratedFen = 0
		}
	}

	var newExpiresStr *string
	if exp := CalculatePlanExpiry(toPlan, now); exp != nil {
		formatted := exp.UTC().Format(time.RFC3339)
		newExpiresStr = &formatted
	}

	immediateCredits := toPlan.InitialGrantCredits
	if toPlan.GrantCyclesLimit > 0 {
		immediateCredits += toPlan.CycleGrantCredits
	}

	return &UpgradeQuote{
		FromPlanCode:          sub.PlanCode,
		ToPlanCode:            toPlan.Code,
		OriginalFen:           targetPriceFen,
		ProratedCreditFen:     proratedFen,
		PayableFen:            targetPriceFen - proratedFen,
		UnissuedFullCycles:    unissuedCycles,
		CurrentCycleRatio:     cycleRatioStr,
		NewExpiresAt:          newExpiresStr,
		ImmediateGrantCredits: immediateCredits,
		MaxGrantCycles:        toPlan.GrantCyclesLimit,
	}, nil
}

// AdvanceRollingGrants performs lazy 30-day rolling credit settlement while enforcing finite max_grant_cycles.
// If a multi-month subscriber was offline across multiple 30-day windows, skipped windows are not hoarded;
// at most 1 current 30-day batch is issued and NextGrantAt becomes nil once GrantedCycles reaches MaxGrantCycles.
func AdvanceRollingGrants(
	sub *Subscription,
	plan Plan,
	wallet *CreditWallet,
	batches []*CreditGrant,
	now time.Time,
) (newBatch *CreditGrant, expiredTotal int64) {
	// Always sweep any batch whose individual ExpiresAt has passed (7d promo, 180d welcome gift, etc.).
	for _, b := range batches {
		if b.Status == "active" && b.ExpiresAt != nil && !now.Before(*b.ExpiresAt) && b.RemainingAmount > 0 {
			expiredTotal += b.RemainingAmount
			if b.Bucket == BucketGrant {
				wallet.GrantAvailable -= b.RemainingAmount
			} else {
				wallet.TopupAvailable -= b.RemainingAmount
			}
			b.RemainingAmount = 0
			b.Status = "expired"
		}
	}
	if wallet.GrantAvailable < 0 {
		wallet.GrantAvailable = 0
	}
	if wallet.TopupAvailable < 0 {
		wallet.TopupAvailable = 0
	}

	if sub == nil || sub.Status != "active" {
		return nil, expiredTotal
	}
	if sub.ExpiresAt != nil && !now.Before(*sub.ExpiresAt) {
		sub.Status = "expired"
		sub.NextGrantAt = nil
		for _, b := range batches {
			if b.Status == "active" && b.Bucket == BucketGrant && b.SubscriptionID != nil && *b.SubscriptionID == sub.ID && b.RemainingAmount > 0 {
				expiredTotal += b.RemainingAmount
				wallet.GrantAvailable -= b.RemainingAmount
				b.RemainingAmount = 0
				b.Status = "expired"
			}
		}
		if wallet.GrantAvailable < 0 {
			wallet.GrantAvailable = 0
		}
		return nil, expiredTotal
	}

	if sub.NextGrantAt == nil || now.Before(*sub.NextGrantAt) {
		return nil, expiredTotal
	}

	// Expire previous cycle unspent subscription grant batches first.
	for _, b := range batches {
		if b.Status == "active" && b.Bucket == BucketGrant && b.SubscriptionID != nil && *b.SubscriptionID == sub.ID && b.RemainingAmount > 0 {
			expiredTotal += b.RemainingAmount
			wallet.GrantAvailable -= b.RemainingAmount
			b.RemainingAmount = 0
			b.Status = "expired"
		}
	}
	if wallet.GrantAvailable < 0 {
		wallet.GrantAvailable = 0
	}

	if sub.GrantedCycles >= sub.MaxGrantCycles || plan.CycleGrantCredits <= 0 {
		sub.NextGrantAt = nil
		return nil, expiredTotal
	}

	// Calculate how many 30-day windows elapsed since NextGrantAt (offline catch-up without hoarding).
	elapsedWindows := int(now.Sub(*sub.NextGrantAt)/cycleWindow) + 1
	targetCycle := sub.GrantedCycles + elapsedWindows
	if targetCycle > sub.MaxGrantCycles {
		targetCycle = sub.MaxGrantCycles
	}
	windowStart := sub.NextGrantAt.Add(time.Duration(elapsedWindows-1) * cycleWindow)
	batchExp := windowStart.Add(cycleWindow)
	if sub.ExpiresAt != nil && batchExp.After(*sub.ExpiresAt) {
		batchExp = *sub.ExpiresAt
	}

	sub.GrantedCycles = targetCycle
	sub.TotalGrantedCredits = plan.CycleGrantCredits
	if sub.GrantedCycles < sub.MaxGrantCycles && (sub.ExpiresAt == nil || batchExp.Before(*sub.ExpiresAt)) {
		next := batchExp
		sub.NextGrantAt = &next
	} else {
		sub.NextGrantAt = nil
	}

	// Only issue the current window if it hasn't already expired.
	if now.Before(batchExp) {
		subID := sub.ID
		newBatch = &CreditGrant{
			ID:              uuid.NewString(),
			UserID:          sub.UserID,
			Bucket:          BucketGrant,
			SourceType:      "subscription_cycle",
			SourceID:        sub.ID,
			SubscriptionID:  &subID,
			InitialAmount:   plan.CycleGrantCredits,
			RemainingAmount: plan.CycleGrantCredits,
			ExpiresAt:       &batchExp,
			Status:          "active",
			CreatedAt:       now,
		}
		wallet.GrantAvailable += plan.CycleGrantCredits
	}
	return newBatch, expiredTotal
}

// AllocateFIFOHold deducts across active credit batches ordered by ExpiresAt ASC NULLS LAST.
func AllocateFIFOHold(
	wallet *CreditWallet,
	batches []*CreditGrant,
	taskID string,
	activeSubID *string,
	required int64,
	now time.Time,
) (*CreditHold, error) {
	if required <= 0 {
		return nil, errs.BadRequest()
	}
	if wallet.DebtCredits > 0 {
		return nil, errs.Forbidden(errs.CodeAccountDebtFrozen, map[string]string{
			"debt": strconv.FormatInt(wallet.DebtCredits, 10),
		})
	}

	eligible := make([]*CreditGrant, 0, len(batches))
	var totalAvail int64
	for _, b := range batches {
		if b.Status != "active" || b.RemainingAmount <= 0 {
			continue
		}
		if b.ExpiresAt != nil && !now.Before(*b.ExpiresAt) {
			wallet.GrantAvailable -= b.RemainingAmount
			if wallet.GrantAvailable < 0 {
				wallet.GrantAvailable = 0
			}
			b.RemainingAmount = 0
			b.Status = "expired"
			continue
		}
		eligible = append(eligible, b)
		totalAvail += b.RemainingAmount
	}

	if totalAvail < required {
		return nil, errs.PaymentRequired(errs.CodeCreditsInsufficient, map[string]string{
			"required":  strconv.FormatInt(required, 10),
			"available": strconv.FormatInt(totalAvail, 10),
		})
	}

	slices.SortFunc(eligible, func(a, b *CreditGrant) int {
		if a.ExpiresAt == nil && b.ExpiresAt == nil {
			return a.CreatedAt.Compare(b.CreatedAt)
		}
		if a.ExpiresAt == nil {
			return 1 // NULLS LAST: permanent topup consumed last
		}
		if b.ExpiresAt == nil {
			return -1
		}
		return a.ExpiresAt.Compare(*b.ExpiresAt)
	})

	remaining := required
	allocs := make([]BatchAllocation, 0, 2)
	var grantHold, topupHold int64
	for _, b := range eligible {
		if remaining <= 0 {
			break
		}
		take := b.RemainingAmount
		if take > remaining {
			take = remaining
		}
		b.RemainingAmount -= take
		if b.RemainingAmount == 0 {
			b.Status = "exhausted"
		}
		remaining -= take
		allocs = append(allocs, BatchAllocation{
			BatchID: b.ID,
			Bucket:  b.Bucket,
			Amount:  take,
		})
		if b.Bucket == BucketGrant {
			grantHold += take
			wallet.GrantAvailable -= take
			wallet.GrantFrozen += take
		} else {
			topupHold += take
			wallet.TopupAvailable -= take
			wallet.TopupFrozen += take
		}
	}

	var srcSubCopy *string
	if activeSubID != nil {
		s := *activeSubID
		srcSubCopy = &s
	}

	return &CreditHold{
		ID:                   uuid.NewString(),
		UserID:               wallet.UserID,
		TaskID:               taskID,
		SourceSubscriptionID: srcSubCopy,
		GrantAmount:          grantHold,
		TopupAmount:          topupHold,
		BatchAllocations:     allocs,
		Status:               "pending",
		CreatedAt:            now,
	}, nil
}

// ReleaseHold releases frozen credits on task failure while isolating pre-upgrade/expired subscription grants.
func ReleaseHold(
	wallet *CreditWallet,
	batchMap map[string]*CreditGrant,
	hold *CreditHold,
	currentActiveSubID *string,
	now time.Time,
) (refundedGrant int64, refundedTopup int64, expiredReleaseGrant int64) {
	if hold == nil || hold.Status != "pending" {
		return 0, 0, 0
	}
	wallet.GrantFrozen -= hold.GrantAmount
	if wallet.GrantFrozen < 0 {
		wallet.GrantFrozen = 0
	}
	wallet.TopupFrozen -= hold.TopupAmount
	if wallet.TopupFrozen < 0 {
		wallet.TopupFrozen = 0
	}

	sameActiveSub := hold.SourceSubscriptionID != nil &&
		currentActiveSubID != nil &&
		*hold.SourceSubscriptionID == *currentActiveSubID

	for _, alloc := range hold.BatchAllocations {
		batch := batchMap[alloc.BatchID]
		if alloc.Bucket == BucketTopup {
			refundedTopup += alloc.Amount
			wallet.TopupAvailable += alloc.Amount
			if batch != nil {
				batch.RemainingAmount += alloc.Amount
				batch.Status = "active"
			}
			continue
		}

		// Grant bucket: if source subscription was upgraded/expired OR batch expired, write off as expired_release!
		batchStillValid := batch != nil && (batch.ExpiresAt == nil || now.Before(*batch.ExpiresAt))
		if sameActiveSub && batchStillValid {
			refundedGrant += alloc.Amount
			wallet.GrantAvailable += alloc.Amount
			batch.RemainingAmount += alloc.Amount
			batch.Status = "active"
		} else {
			expiredReleaseGrant += alloc.Amount
		}
	}

	hold.Status = "released"
	return refundedGrant, refundedTopup, expiredReleaseGrant
}

// ApplyClawback deducts refunded order credits and records unrecovered deficit in DebtCredits.
func ApplyClawback(wallet *CreditWallet, batches []*CreditGrant, revokeCredits int64) (deducted int64, newDebt int64) {
	rem := revokeCredits
	for _, b := range batches {
		if rem <= 0 {
			break
		}
		if b.Status != "active" || b.RemainingAmount <= 0 {
			continue
		}
		take := b.RemainingAmount
		if take > rem {
			take = rem
		}
		b.RemainingAmount -= take
		if b.RemainingAmount == 0 {
			b.Status = "clawed_back"
		}
		rem -= take
		deducted += take
		if b.Bucket == BucketGrant {
			wallet.GrantAvailable -= take
		} else {
			wallet.TopupAvailable -= take
		}
	}
	if wallet.GrantAvailable < 0 {
		wallet.GrantAvailable = 0
	}
	if wallet.TopupAvailable < 0 {
		wallet.TopupAvailable = 0
	}
	if rem > 0 {
		wallet.DebtCredits += rem
		newDebt = rem
	}
	return deducted, newDebt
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
