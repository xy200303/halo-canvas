package service

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
	billingcontract "halo-canvas/internal/module/billing/contract"
	gatewaycontract "halo-canvas/internal/module/gateway/contract"
	"halo-canvas/internal/shared/errs"
)

const (
	DefaultContextWindowTokens = 131072
	MinContextWindowTokens     = 1024
	MaxContextWindowTokens     = 10485760
	DefaultMaxOutputTokensCap  = 8192
	MinMaxOutputTokensCap      = 128
)

// FormatContextWindow 将精确 Token 数量格式化为可读标签（同时兼容 1024 二进制与 1000 十进制口径）。
func FormatContextWindow(tokens int) string {
	if tokens <= 0 {
		return "128K"
	}
	if tokens%1048576 == 0 {
		return fmt.Sprintf("%dM", tokens/1048576)
	}
	if tokens%1000000 == 0 {
		return fmt.Sprintf("%dM", tokens/1000000)
	}
	if (tokens&(tokens-1)) == 0 && tokens%1024 == 0 {
		return fmt.Sprintf("%dK", tokens/1024)
	}
	if tokens%1000 == 0 {
		return fmt.Sprintf("%dK", tokens/1000)
	}
	if tokens%1024 == 0 {
		return fmt.Sprintf("%dK", tokens/1024)
	}
	return fmt.Sprintf("%d", tokens)
}

func NormalizeTokenLimits(contextTokens, maxOutputCap int) (int, int, error) {
	if contextTokens <= 0 {
		contextTokens = DefaultContextWindowTokens
	}
	if contextTokens < MinContextWindowTokens || contextTokens > MaxContextWindowTokens {
		return 0, 0, errs.BadRequest()
	}
	if maxOutputCap <= 0 {
		maxOutputCap = min(DefaultMaxOutputTokensCap, contextTokens)
	}
	if maxOutputCap < MinMaxOutputTokensCap || maxOutputCap > contextTokens {
		return 0, 0, errs.BadRequest()
	}
	return contextTokens, maxOutputCap, nil
}

func DefaultPricingSyncConfig() PricingSyncConfig {
	return PricingSyncConfig{
		PriceSource:      "hybrid",
		CustomPricingURL: "",
		UsdToCnyRate:     dec("7.25"),
		GlobalMultiplier: dec("2.00"),
		// 分类倍率为 0 表示自动继承 GlobalMultiplier；显式配置正数时覆盖对应模态分类倍率
		TextMultiplier:  decimal.Zero,
		ImageMultiplier: dec("2.50"),
		VideoMultiplier: dec("2.20"),
		TTSMultiplier:   dec("2.50"),
		MusicMultiplier: dec("2.20"),
		ASRMultiplier:   decimal.Zero,
		AudioMultiplier: dec("2.50"),
		LastSyncMessage: "支持全局倍率 → 分类倍率继承 → 单模型独立锁价保护；同步外部报价仅更新成本而不覆盖锁价模型售价",
	}
}

func (cfg PricingSyncConfig) BaseGlobalMultiplier() decimal.Decimal {
	if cfg.GlobalMultiplier.IsPositive() {
		return cfg.GlobalMultiplier
	}
	return dec("2.00")
}

// MultiplierForModality 返回指定模态的生效倍率：若分类倍率显式为正数则采用分类倍率，否则自动继承 GlobalMultiplier。
func (cfg PricingSyncConfig) MultiplierForModality(mediaType string) decimal.Decimal {
	global := cfg.BaseGlobalMultiplier()
	switch NormalizeModality(mediaType) {
	case "text":
		if cfg.TextMultiplier.IsPositive() {
			return cfg.TextMultiplier
		}
	case "image":
		if cfg.ImageMultiplier.IsPositive() {
			return cfg.ImageMultiplier
		}
	case "video":
		if cfg.VideoMultiplier.IsPositive() {
			return cfg.VideoMultiplier
		}
	case "tts":
		if cfg.TTSMultiplier.IsPositive() {
			return cfg.TTSMultiplier
		}
		if cfg.AudioMultiplier.IsPositive() {
			return cfg.AudioMultiplier
		}
	case "music":
		if cfg.MusicMultiplier.IsPositive() {
			return cfg.MusicMultiplier
		}
	case "asr":
		if cfg.ASRMultiplier.IsPositive() {
			return cfg.ASRMultiplier
		}
	}
	return global
}

func EffectiveModelMultiplier(cfg PricingSyncConfig, item ModelCatalogItem) decimal.Decimal {
	if !item.FollowDefaultMultiplier && item.CustomMultiplier != nil && item.CustomMultiplier.IsPositive() {
		return *item.CustomMultiplier
	}
	return cfg.MultiplierForModality(item.MediaType)
}

// ApplyMultiplierToRule 根据上游成本与倍率重算销售价；当 independentPricing=true（锁价）时保留全部现有销售价不变！
func ApplyMultiplierToRule(rule gatewaycontract.PricingRule, mult decimal.Decimal, independentPricing bool) gatewaycontract.PricingRule {
	if independentPricing {
		return rule
	}
	if !mult.IsPositive() {
		mult = dec("2.00")
	}
	out := rule
	switch out.Mode {
	case "token":
		if !out.UpstreamInputCostPerMYuan.IsNegative() {
			out.InputPricePerMYuan = out.UpstreamInputCostPerMYuan.Mul(mult).Round(4)
		}
		if !out.UpstreamOutputCostPerMYuan.IsNegative() {
			out.OutputPricePerMYuan = out.UpstreamOutputCostPerMYuan.Mul(mult).Round(4)
		}
		if out.UpstreamCachedCostPerMYuan != nil && !out.UpstreamCachedCostPerMYuan.IsNegative() {
			cachedSale := out.UpstreamCachedCostPerMYuan.Mul(mult).Round(4)
			out.CachedPricePerMYuan = &cachedSale
		}
		if out.FallbackPriceYuan.LessThanOrEqual(decimal.Zero) {
			out.FallbackPriceYuan = dec("0.02")
		}
		out.BasePriceYuan = out.FallbackPriceYuan
		if out.MaxOutputCap <= 0 {
			out.MaxOutputCap = 8192
		}

	case "char":
		if out.UpstreamCostPerKCharsYuan.IsPositive() {
			out.PricePerKCharsYuan = out.UpstreamCostPerKCharsYuan.Mul(mult).Round(4)
			out.BasePriceYuan = out.PricePerKCharsYuan.Div(decimal.NewFromInt(10)).Round(6)
		}
		if out.MinChargeYuan.LessThanOrEqual(decimal.Zero) {
			out.MinChargeYuan = dec("0.01")
		}

	case "matrix":
		nextRows := make([]gatewaycontract.PricingMatrixRow, 0, len(out.Rules))
		for _, r := range out.Rules {
			nr := r
			if nr.UpstreamCostYuan.IsPositive() {
				nr.PriceYuan = nr.UpstreamCostYuan.Mul(mult).Round(4)
			}
			nextRows = append(nextRows, nr)
		}
		out.Rules = nextRows
		if len(nextRows) > 0 {
			out.UpstreamCostYuan = nextRows[0].UpstreamCostYuan
			out.BasePriceYuan = nextRows[0].PriceYuan
		} else if out.UpstreamCostYuan.IsPositive() {
			out.BasePriceYuan = out.UpstreamCostYuan.Mul(mult).Round(4)
		}

	default:
		out.Mode = "fixed"
		if out.UpstreamCostYuan.IsPositive() {
			out.BasePriceYuan = out.UpstreamCostYuan.Mul(mult).Round(4)
		}
	}
	return out
}

// MergeBenchmarkIntoRule 将外部同步基准成本合并入现有模型规则：若 independentPricing=true，仅更新上游成本，绝不覆盖人工锁定售价。
func MergeBenchmarkIntoRule(existing gatewaycontract.PricingRule, b PublicModelBenchmark, mult decimal.Decimal, independentPricing bool) gatewaycontract.PricingRule {
	next := existing
	if next.Mode == "" {
		next.Mode = b.PricingMode
	}
	switch b.PricingMode {
	case "token":
		next.Mode = "token"
		next.UpstreamInputCostPerMYuan = b.UpstreamInputCostPerMYuan
		next.UpstreamOutputCostPerMYuan = b.UpstreamOutputCostPerMYuan
		if b.UpstreamCachedCostPerMYuan != nil {
			v := *b.UpstreamCachedCostPerMYuan
			next.UpstreamCachedCostPerMYuan = &v
		}
		if next.ContextWindowTokens <= 0 && b.ContextWindowTokens >= MinContextWindowTokens {
			next.ContextWindowTokens = min(b.ContextWindowTokens, MaxContextWindowTokens)
		}
		if next.MaxOutputCap <= 0 && b.MaxOutputTokensCap >= MinMaxOutputTokensCap {
			next.MaxOutputCap = b.MaxOutputTokensCap
		}
	case "char":
		next.Mode = "char"
		next.UpstreamCostPerKCharsYuan = b.UpstreamCostPerKCharsYuan
		next.UpstreamCostYuan = b.UpstreamCostYuan
	case "matrix":
		next.Mode = "matrix"
		next.UpstreamCostYuan = b.UpstreamCostYuan
		if len(b.MatrixCosts) > 0 {
			mergedRows := make([]gatewaycontract.PricingMatrixRow, 0, len(b.MatrixCosts))
			for _, bc := range b.MatrixCosts {
				row := bc
				for _, oldRow := range existing.Rules {
					if strings.EqualFold(oldRow.Resolution, bc.Resolution) && oldRow.DurationSec == bc.DurationSec {
						row.PriceYuan = oldRow.PriceYuan
						row.MinTierLevel = oldRow.MinTierLevel
						break
					}
				}
				mergedRows = append(mergedRows, row)
			}
			next.Rules = mergedRows
		}
	default:
		next.Mode = "fixed"
		next.UpstreamCostYuan = b.UpstreamCostYuan
	}
	return ApplyMultiplierToRule(next, mult, independentPricing)
}

func NormalizePricingRule(rule gatewaycontract.PricingRule) (gatewaycontract.PricingRule, error) {
	switch rule.Mode {
	case "", "fixed":
		rule.Mode = "fixed"
		if rule.BasePriceYuan.IsNegative() || rule.UpstreamCostYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
	case "matrix":
		if rule.BasePriceYuan.IsNegative() || rule.UpstreamCostYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
		for _, r := range rule.Rules {
			if r.PriceYuan.IsNegative() || r.UpstreamCostYuan.IsNegative() {
				return rule, errs.BadRequest()
			}
		}
	case "token":
		if rule.InputPricePerMYuan.IsNegative() ||
			rule.OutputPricePerMYuan.IsNegative() ||
			rule.UpstreamInputCostPerMYuan.IsNegative() ||
			rule.UpstreamOutputCostPerMYuan.IsNegative() ||
			rule.FallbackPriceYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
		if rule.CachedPricePerMYuan != nil && rule.CachedPricePerMYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
		if rule.UpstreamCachedCostPerMYuan != nil && rule.UpstreamCachedCostPerMYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
		if rule.FallbackPriceYuan.LessThanOrEqual(decimal.Zero) {
			rule.FallbackPriceYuan = dec("0.02")
		}
		if rule.BasePriceYuan.LessThanOrEqual(decimal.Zero) {
			rule.BasePriceYuan = rule.FallbackPriceYuan
		}
		cw, mo, err := NormalizeTokenLimits(rule.ContextWindowTokens, rule.MaxOutputCap)
		if err != nil {
			return rule, err
		}
		rule.ContextWindowTokens = cw
		rule.MaxOutputCap = mo
	case "char":
		if rule.PricePerKCharsYuan.IsNegative() ||
			rule.UpstreamCostPerKCharsYuan.IsNegative() ||
			rule.MinChargeYuan.IsNegative() {
			return rule, errs.BadRequest()
		}
		if rule.MinChargeYuan.LessThanOrEqual(decimal.Zero) {
			rule.MinChargeYuan = dec("0.001")
		}
		if rule.BasePriceYuan.LessThanOrEqual(decimal.Zero) {
			rule.BasePriceYuan = rule.PricePerKCharsYuan.Div(decimal.NewFromInt(10)).Round(6)
		}
	default:
		return rule, errs.BadRequest()
	}
	return rule, nil
}

func IsTierAllowed(item ModelCatalogItem, userTier int, userPlanCode string) bool {
	if userTier < item.MinTierLevel {
		return false
	}
	if len(item.AllowedPlanCodes) > 0 && !slices.Contains(item.AllowedPlanCodes, userPlanCode) {
		return false
	}
	return true
}

// ResolveCachedTokenRates 解析缓存命中输入单价：未配置（nil）时回退至普通输入单价；显式配置为 0 时代表缓存读取免费。
func ResolveCachedTokenRates(rule gatewaycontract.PricingRule) (costCachedPerM, saleCachedPerM decimal.Decimal) {
	costCachedPerM = rule.UpstreamInputCostPerMYuan
	if rule.UpstreamCachedCostPerMYuan != nil {
		costCachedPerM = *rule.UpstreamCachedCostPerMYuan
	}
	saleCachedPerM = rule.InputPricePerMYuan
	if rule.CachedPricePerMYuan != nil {
		saleCachedPerM = *rule.CachedPricePerMYuan
	}
	return costCachedPerM, saleCachedPerM
}

// BuildPriceSnapshot 校验调用者会员档位，并为本次请求构造冻结时锁定的 PriceSnapshot（同时包含采购成本与销售单价）。
func BuildPriceSnapshot(
	item ModelCatalogItem,
	resolution string,
	durationSec int,
	requestedUnits decimal.Decimal,
	userTier int,
	userPlanCode string,
	discountRate decimal.Decimal,
	costFactor decimal.Decimal,
) (billingcontract.PriceSnapshot, decimal.Decimal, error) {
	if !IsTierAllowed(item, userTier, userPlanCode) {
		return billingcontract.PriceSnapshot{}, decimal.Zero, errs.Forbidden(errs.CodeModelTierRequired, map[string]string{
			"model":         item.DisplayName,
			"required_tier": fmt.Sprintf("%d", item.MinTierLevel),
		})
	}
	cf := costFactor
	if !cf.IsPositive() {
		cf = decimal.NewFromInt(1)
	}
	disc := discountRate
	if !disc.IsPositive() {
		disc = decimal.NewFromInt(1)
	}

	rule := item.PricingRule
	snap := billingcontract.PriceSnapshot{
		ModelKey:      item.ModelKey,
		MediaType:     item.MediaType,
		MinChargeYuan: rule.MinChargeYuan,
		DiscountRate:  disc,
	}

	switch rule.Mode {
	case "token":
		costCached, saleCached := ResolveCachedTokenRates(rule)
		maxCap := rule.MaxOutputCap
		if maxCap <= 0 {
			maxCap = 8192
		}
		snap.Unit = "per_1m_tokens"
		snap.CostInputPerM = rule.UpstreamInputCostPerMYuan.Mul(cf).Round(6)
		snap.CostOutputPerM = rule.UpstreamOutputCostPerMYuan.Mul(cf).Round(6)
		snap.CostCachedPerM = costCached.Mul(cf).Round(6)
		snap.SaleInputPerM = rule.InputPricePerMYuan.Round(6)
		snap.SaleOutputPerM = rule.OutputPricePerMYuan.Round(6)
		snap.SaleCachedPerM = saleCached.Round(6)
		snap.MaxOutputCap = maxCap
		return snap, decimal.NewFromInt(1), nil

	case "char":
		units := requestedUnits
		if !units.IsPositive() {
			units = decimal.NewFromInt(1)
		}
		snap.Unit = "per_1k_chars"
		snap.CostUnit = rule.UpstreamCostPerKCharsYuan.Mul(cf).Round(6)
		snap.SaleUnit = rule.PricePerKCharsYuan.Round(6)
		return snap, units, nil

	case "matrix":
		saleUnit := rule.BasePriceYuan
		costUnit := rule.UpstreamCostYuan
		if len(rule.Rules) > 0 {
			matchedRow, scaleNum, scaleDen := selectMatrixPricingRow(rule.Rules, resolution, durationSec)
			if userTier < matchedRow.MinTierLevel {
				return billingcontract.PriceSnapshot{}, decimal.Zero, errs.Forbidden(errs.CodeModelTierRequired, map[string]string{
					"model":         item.DisplayName,
					"required_tier": fmt.Sprintf("%d", matchedRow.MinTierLevel),
				})
			}
			saleUnit = matchedRow.PriceYuan
			costUnit = matchedRow.UpstreamCostYuan
			if scaleNum > 0 && scaleDen > 0 && scaleNum != scaleDen {
				ratio := decimal.NewFromInt(int64(scaleNum)).Div(decimal.NewFromInt(int64(scaleDen)))
				saleUnit = saleUnit.Mul(ratio).Round(6)
				costUnit = costUnit.Mul(ratio).Round(6)
			}
		}
		units := requestedUnits
		if !units.IsPositive() {
			units = decimal.NewFromInt(1)
		}
		snap.Unit = "per_call"
		snap.CostUnit = costUnit.Mul(cf).Round(6)
		snap.SaleUnit = saleUnit.Round(6)
		return snap, units, nil

	default: // fixed
		units := requestedUnits
		if !units.IsPositive() {
			units = decimal.NewFromInt(1)
		}
		unitName := "per_call"
		if NormalizeModality(item.MediaType) == "image" {
			unitName = "per_image"
		}
		snap.Unit = unitName
		snap.CostUnit = rule.UpstreamCostYuan.Mul(cf).Round(6)
		snap.SaleUnit = rule.BasePriceYuan.Round(6)
		return snap, units, nil
	}
}

func SummarizeRuleCostAndSale(rule gatewaycontract.PricingRule) (costSummary, saleSummary string) {
	switch rule.Mode {
	case "token":
		costCached, saleCached := ResolveCachedTokenRates(rule)
		costSummary = fmt.Sprintf("入¥%s / 缓¥%s / 出¥%s (每1M)", rule.UpstreamInputCostPerMYuan.StringFixed(2), costCached.StringFixed(2), rule.UpstreamOutputCostPerMYuan.StringFixed(2))
		saleSummary = fmt.Sprintf("入¥%s / 缓¥%s / 出¥%s (每1M)", rule.InputPricePerMYuan.StringFixed(2), saleCached.StringFixed(2), rule.OutputPricePerMYuan.StringFixed(2))
	case "char":
		costSummary = fmt.Sprintf("¥%s / 1K字", rule.UpstreamCostPerKCharsYuan.StringFixed(3))
		saleSummary = fmt.Sprintf("¥%s / 1K字", rule.PricePerKCharsYuan.StringFixed(3))
	default:
		costSummary = fmt.Sprintf("¥%s / 次", rule.UpstreamCostYuan.StringFixed(3))
		saleSummary = fmt.Sprintf("¥%s / 次", rule.BasePriceYuan.StringFixed(3))
	}
	return costSummary, saleSummary
}

func normalizeResolutionRank(raw string) (canonical string, rank int) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "4k") || strings.Contains(s, "2160") || strings.Contains(s, "3840"):
		return "4k", 5
	case strings.Contains(s, "2k") || strings.Contains(s, "1440") || strings.Contains(s, "2560"):
		return "2k", 4
	case strings.Contains(s, "1080") || strings.Contains(s, "1920") || strings.Contains(s, "fhd"):
		return "1080p", 3
	case strings.Contains(s, "480") || strings.Contains(s, "540"):
		return "480p", 1
	case s == "":
		return "", 0
	default:
		return "720p", 2
	}
}

// selectMatrixPricingRow 在视频规格矩阵中匹配最接近且绝不降档漏费的价格行：
// 1. 分辨率优先精确匹配，若不存在则向上取最近高档（若高于矩阵最高档则取最高档，严禁回退首行低档绕过会员门槛）；
// 2. 时长若存在精确档位则直接采用，否则按同分辨率最近基准档位做线性时长折算（且低于最小档位时不低于最小档位价）。
func selectMatrixPricingRow(rows []gatewaycontract.PricingMatrixRow, resolution string, durationSec int) (chosen gatewaycontract.PricingMatrixRow, scaleNum, scaleDen int) {
	reqCanon, reqRank := normalizeResolutionRank(resolution)
	candidates := make([]gatewaycontract.PricingMatrixRow, 0, len(rows))

	if reqCanon != "" {
		for _, r := range rows {
			rc, _ := normalizeResolutionRank(r.Resolution)
			if rc == reqCanon || strings.EqualFold(strings.TrimSpace(r.Resolution), strings.TrimSpace(resolution)) {
				candidates = append(candidates, r)
			}
		}
		if len(candidates) == 0 {
			// Find smallest configured rank >= reqRank (ceiling resolution tier)
			bestCeilRank := 999
			maxRank := -1
			for _, r := range rows {
				_, rk := normalizeResolutionRank(r.Resolution)
				if rk >= reqRank && rk < bestCeilRank {
					bestCeilRank = rk
				}
				if rk > maxRank {
					maxRank = rk
				}
			}
			targetRank := bestCeilRank
			if targetRank == 999 {
				targetRank = maxRank
			}
			for _, r := range rows {
				_, rk := normalizeResolutionRank(r.Resolution)
				if rk == targetRank {
					candidates = append(candidates, r)
				}
			}
		}
	}
	if len(candidates) == 0 {
		candidates = rows
	}

	// Ensure highest MinTierLevel within this resolution bucket is preserved even when scaling from another duration row
	bucketMinTier := candidates[0].MinTierLevel
	for _, r := range candidates {
		if r.MinTierLevel > bucketMinTier {
			bucketMinTier = r.MinTierLevel
		}
	}

	if durationSec <= 0 {
		out := candidates[0]
		if out.MinTierLevel < bucketMinTier {
			out.MinTierLevel = bucketMinTier
		}
		return out, 1, 1
	}

	for _, r := range candidates {
		if r.DurationSec == durationSec {
			return r, 1, 1
		}
	}

	// Pick closest duration bracket (preferring ceiling bracket >= durationSec, else highest duration bracket)
	bestIdx := 0
	bestCeilDur := 1 << 30
	maxDurIdx := 0
	minDur := candidates[0].DurationSec
	for i, r := range candidates {
		if r.DurationSec > 0 && (minDur <= 0 || r.DurationSec < minDur) {
			minDur = r.DurationSec
		}
		if r.DurationSec > candidates[maxDurIdx].DurationSec {
			maxDurIdx = i
		}
		if r.DurationSec >= durationSec && r.DurationSec < bestCeilDur {
			bestCeilDur = r.DurationSec
			bestIdx = i
		}
	}
	if bestCeilDur == 1<<30 {
		bestIdx = maxDurIdx
	}
	chosen = candidates[bestIdx]
	if chosen.MinTierLevel < bucketMinTier {
		chosen.MinTierLevel = bucketMinTier
	}
	if chosen.DurationSec <= 0 {
		return chosen, 1, 1
	}
	effDur := durationSec
	if minDur > 0 && effDur < minDur {
		effDur = minDur
	}
	return chosen, effDur, chosen.DurationSec
}
