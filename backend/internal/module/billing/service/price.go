package service

import (
	"net/http"

	"github.com/shopspring/decimal"
	billingcontract "halo-canvas/internal/module/billing/contract"
	"halo-canvas/internal/shared/errs"
)

var (
	oneMillion  = decimal.NewFromInt(1_000_000)
	oneThousand = decimal.NewFromInt(1_000)
)

// ValidateSnapshot 拒绝负数、越界或未知计费单位的价格快照。
func ValidateSnapshot(snap billingcontract.PriceSnapshot) error {
	switch snap.Unit {
	case "per_1m_tokens":
		if snap.MaxOutputCap <= 0 {
			return errs.New(errs.CodePriceNotConfigured, http.StatusBadRequest, nil)
		}
	case "per_call", "per_image", "per_second", "per_1k_chars":
	default:
		return errs.New(errs.CodePriceNotConfigured, http.StatusBadRequest, nil)
	}
	for _, r := range []decimal.Decimal{
		snap.CostInputPerM, snap.CostOutputPerM, snap.CostCachedPerM,
		snap.SaleInputPerM, snap.SaleOutputPerM, snap.SaleCachedPerM,
		snap.CostUnit, snap.SaleUnit, snap.MinChargeYuan,
	} {
		if r.IsNegative() || r.GreaterThanOrEqual(decimal.New(1, 14)) {
			return errs.New(errs.CodePriceNotConfigured, http.StatusBadRequest, nil)
		}
	}
	return nil
}

// IsSnapshotFree 判断该价格快照是否免收平台算力费（仍记录用量与调用明细）。
func IsSnapshotFree(snap billingcontract.PriceSnapshot) bool {
	if snap.IsFree {
		return true
	}
	if snap.Unit != "per_1m_tokens" {
		return snap.SaleUnit.IsZero() && snap.MinChargeYuan.IsZero()
	}
	return snap.SaleInputPerM.IsZero() && snap.SaleOutputPerM.IsZero() && snap.SaleCachedPerM.IsZero()
}

// EstimateReservation 按可用余额计算预冻结上限并在 Token 计费模式下动态钳制最大可承受输出 Token。
func EstimateReservation(in billingcontract.PreChargeInput, available decimal.Decimal) (reserved decimal.Decimal, clampedMax int, err error) {
	snap := in.Snapshot
	if vErr := ValidateSnapshot(snap); vErr != nil {
		return decimal.Zero, 0, vErr
	}
	limit := in.MaxTokens
	if snap.Unit == "per_1m_tokens" {
		if limit <= 0 || limit > snap.MaxOutputCap {
			limit = snap.MaxOutputCap
		}
	}
	if IsSnapshotFree(snap) {
		return decimal.Zero, limit, nil
	}

	disc := snap.DiscountRate
	if !disc.IsPositive() {
		disc = decimal.NewFromInt(1)
	}

	if snap.Unit != "per_1m_tokens" {
		units := in.Units
		if !units.IsPositive() {
			units = decimal.NewFromInt(1)
		}
		var raw decimal.Decimal
		if snap.Unit == "per_1k_chars" {
			raw = units.Mul(snap.SaleUnit).Div(oneThousand)
		} else {
			raw = units.Mul(snap.SaleUnit)
		}
		raw = raw.Mul(disc)
		if snap.MinChargeYuan.GreaterThan(raw) {
			raw = snap.MinChargeYuan
		}
		amount := raw.RoundCeil(6)
		if amount.GreaterThan(available) {
			return decimal.Zero, 0, errs.PaymentRequired(errs.CodeCreditsInsufficient, map[string]string{
				"required":  amount.StringFixed(2),
				"available": available.StringFixed(2),
			})
		}
		return amount, limit, nil
	}

	// Token 模式：未知缓存命中时按最贵可达输入单价预留，输出按可用余额动态钳制
	saleIn := snap.SaleInputPerM.Mul(disc)
	saleCached := snap.SaleCachedPerM.Mul(disc)
	saleOut := snap.SaleOutputPerM.Mul(disc)
	maxInputRate := decimal.Max(saleIn, saleCached)

	estPrompt := in.EstimatedPrompt
	if estPrompt < 64 {
		estPrompt = 64
	}
	promptScaled := decimal.NewFromInt(int64(estPrompt)).Mul(maxInputRate)
	remScaled := available.Mul(oneMillion).Sub(promptScaled)
	if remScaled.IsNegative() {
		req := promptScaled.Div(oneMillion).RoundCeil(2)
		return decimal.Zero, 0, errs.PaymentRequired(errs.CodeCreditsInsufficient, map[string]string{
			"required":  req.StringFixed(2),
			"available": available.StringFixed(2),
		})
	}
	if saleOut.IsPositive() {
		affordable := decimal.Min(decimal.NewFromInt(int64(limit)), remScaled.DivRound(saleOut, 24)).IntPart()
		minAllowed := int64(32)
		if int64(limit) < minAllowed {
			minAllowed = int64(limit)
		}
		if affordable < minAllowed {
			req := promptScaled.Add(decimal.NewFromInt(minAllowed).Mul(saleOut)).Div(oneMillion).RoundCeil(2)
			return decimal.Zero, 0, errs.PaymentRequired(errs.CodeCreditsInsufficient, map[string]string{
				"required":  req.StringFixed(2),
				"available": available.StringFixed(2),
			})
		}
		limit = int(affordable)
	}
	amount := promptScaled.Add(decimal.NewFromInt(int64(limit)).Mul(saleOut)).Div(oneMillion).RoundCeil(6)
	if snap.MinChargeYuan.GreaterThan(amount) {
		amount = snap.MinChargeYuan.RoundCeil(6)
	}
	if amount.GreaterThan(available) {
		return decimal.Zero, 0, errs.PaymentRequired(errs.CodeCreditsInsufficient, map[string]string{
			"required":  amount.StringFixed(2),
			"available": available.StringFixed(2),
		})
	}
	return amount, limit, nil
}

// HasValidUsage 校验上游返回的真实用量是否完整合法（严禁缓存命中超过总输入或负数，严禁缺失用量时用预估扣款）。
func HasValidUsage(snap billingcontract.PriceSnapshot, in billingcontract.SettleInput) bool {
	if in.UsageMissing || in.NotStarted || in.PromptTokens < 0 || in.CompletionTokens < 0 || in.CachedTokens < 0 {
		return false
	}
	if snap.Unit != "per_1m_tokens" {
		return in.UsageUnits.IsPositive()
	}
	return (in.PromptTokens > 0 || in.CompletionTokens > 0) && in.CachedTokens <= in.PromptTokens
}

// ComputeSettlementAmounts 根据冻结时锁定的 PriceSnapshot 与上游实际凭据分别计算销售实扣金额与上游采购成本。
func ComputeSettlementAmounts(snap billingcontract.PriceSnapshot, in billingcontract.SettleInput) (saleYuan, costYuan decimal.Decimal) {
	if in.Failed || in.NotStarted || !HasValidUsage(snap, in) {
		return decimal.Zero, decimal.Zero
	}
	disc := snap.DiscountRate
	if !disc.IsPositive() {
		disc = decimal.NewFromInt(1)
	}

	if snap.Unit != "per_1m_tokens" {
		var saleRaw, costRaw decimal.Decimal
		if snap.Unit == "per_1k_chars" {
			saleRaw = in.UsageUnits.Mul(snap.SaleUnit).Div(oneThousand).Mul(disc)
			costRaw = in.UsageUnits.Mul(snap.CostUnit).Div(oneThousand)
		} else {
			saleRaw = in.UsageUnits.Mul(snap.SaleUnit).Mul(disc)
			costRaw = in.UsageUnits.Mul(snap.CostUnit)
		}
		if !IsSnapshotFree(snap) && snap.MinChargeYuan.GreaterThan(saleRaw) {
			saleRaw = snap.MinChargeYuan
		}
		if IsSnapshotFree(snap) {
			saleRaw = decimal.Zero
		}
		return saleRaw.Round(6), costRaw.Round(6)
	}

	cached := decimal.NewFromInt(int64(in.CachedTokens))
	prompt := decimal.NewFromInt(int64(in.PromptTokens))
	completion := decimal.NewFromInt(int64(in.CompletionTokens))
	uncachedPrompt := prompt.Sub(cached)

	calc := func(inRate, outRate, cacheRate decimal.Decimal) decimal.Decimal {
		return uncachedPrompt.Mul(inRate).Add(cached.Mul(cacheRate)).Add(completion.Mul(outRate)).Div(oneMillion)
	}
	costRaw := calc(snap.CostInputPerM, snap.CostOutputPerM, snap.CostCachedPerM)
	if IsSnapshotFree(snap) {
		return decimal.Zero, costRaw.Round(6)
	}
	saleRaw := calc(snap.SaleInputPerM, snap.SaleOutputPerM, snap.SaleCachedPerM).Mul(disc)
	if snap.MinChargeYuan.GreaterThan(saleRaw) {
		saleRaw = snap.MinChargeYuan
	}
	return saleRaw.Round(6), costRaw.Round(6)
}
