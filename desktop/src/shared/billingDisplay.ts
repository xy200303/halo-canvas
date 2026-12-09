import Decimal from 'decimal.js';
import type { HaloLocale } from './i18n';

export type BillingDisplayMode = 'credits' | 'cny';

export interface BillingDisplayConfig {
  mode: BillingDisplayMode;
  creditsPerYuan: string;
}

export interface OfficialModelPricingRule {
  mode: string;
  base_price_yuan?: string;
  rules?: Array<{
    resolution: string;
    duration_sec: number;
    price_yuan: string;
    min_tier_level?: number;
  }>;
  input_price_per_m_yuan?: string;
  output_price_per_m_yuan?: string;
  fallback_price_yuan?: string;
  price_per_k_chars_yuan?: string;
  min_charge_yuan?: string;
}

export const DEFAULT_BILLING_DISPLAY: BillingDisplayConfig = {
  mode: 'credits',
  creditsPerYuan: '100',
};

export function toDecimal(value: Decimal.Value | null | undefined, fallback: Decimal.Value = '0'): Decimal {
  if (value === null || value === undefined || value === '') {
    return new Decimal(fallback);
  }
  try {
    const d = new Decimal(value);
    return d.isFinite() ? d : new Decimal(fallback);
  } catch {
    return new Decimal(fallback);
  }
}

function formatGroupedDecimal(d: Decimal, minDecimals: number, maxDecimals: number): string {
  const rounded = d.toDecimalPlaces(maxDecimals, Decimal.ROUND_HALF_UP);
  const isNeg = rounded.isNegative() && !rounded.isZero();
  const absFixed = rounded.abs().toFixed(maxDecimals);
  const [intPart, rawFrac = ''] = absFixed.split('.');
  let frac = rawFrac.replace(/0+$/, '');
  if (frac.length < minDecimals) {
    frac = frac.padEnd(minDecimals, '0');
  }
  const groupedInt = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  const body = frac.length > 0 ? `${groupedInt}.${frac}` : groupedInt;
  return isNeg ? `-${body}` : body;
}

export function formatCashYuan(
  yuan: Decimal.Value | null | undefined,
  options: { minDecimals?: number; maxDecimals?: number } = {},
): string {
  const d = toDecimal(yuan);
  const isWhole = d.mod(1).isZero();
  const minDec = options.minDecimals ?? (isWhole ? 0 : 2);
  const maxDec = Math.max(minDec, options.maxDecimals ?? 2);
  const body = formatGroupedDecimal(d, minDec, maxDec);
  return body.startsWith('-') ? `-¥${body.slice(1)}` : `¥${body}`;
}

export function computeUnitText(cfg: BillingDisplayConfig, locale: HaloLocale): string {
  if (cfg.mode === 'cny') {
    return locale === 'en-US' ? 'CNY' : '元';
  }
  return locale === 'en-US' ? 'Credits' : '积分';
}

export function formatComputeAmount(
  yuan: Decimal.Value | null | undefined,
  cfg: BillingDisplayConfig = DEFAULT_BILLING_DISPLAY,
  locale: HaloLocale = 'zh-CN',
  options: { withUnit?: boolean; maxDecimals?: number } = {},
): string {
  const withUnit = options.withUnit ?? true;
  const base = toDecimal(yuan);

  if (cfg.mode === 'cny') {
    const maxDec = options.maxDecimals ?? 4;
    const minDec = base.abs().gt(0) && base.abs().lt('0.01') ? 4 : 2;
    const body = formatGroupedDecimal(base, Math.min(minDec, maxDec), Math.max(minDec, maxDec));
    return body.startsWith('-') ? `-¥${body.slice(1)}` : `¥${body}`;
  }

  const ratio = toDecimal(cfg.creditsPerYuan, '100');
  const safeRatio = ratio.gt(0) ? ratio : new Decimal('100');
  const credits = base.mul(safeRatio);
  const maxDec = options.maxDecimals ?? 2;
  const body = formatGroupedDecimal(credits, 0, maxDec);
  if (!withUnit) return body;
  return `${body} ${computeUnitText(cfg, locale)}`;
}

export function formatCompactBadgeBalance(
  yuan: Decimal.Value | null | undefined,
  cfg: BillingDisplayConfig = DEFAULT_BILLING_DISPLAY,
): string {
  if (cfg.mode === 'cny') {
    return `¥${formatGroupedDecimal(toDecimal(yuan), 2, 2)}`;
  }
  const ratio = toDecimal(cfg.creditsPerYuan, '100');
  const safeRatio = ratio.gt(0) ? ratio : new Decimal('100');
  return formatGroupedDecimal(toDecimal(yuan).mul(safeRatio), 0, 2);
}

export function yuanToThresholdInput(
  yuan: Decimal.Value | null | undefined,
  cfg: BillingDisplayConfig = DEFAULT_BILLING_DISPLAY,
): string {
  const base = toDecimal(yuan, '1.00');
  if (cfg.mode === 'cny') {
    return base.toDecimalPlaces(4, Decimal.ROUND_HALF_UP).toString();
  }
  const ratio = toDecimal(cfg.creditsPerYuan, '100');
  const safeRatio = ratio.gt(0) ? ratio : new Decimal('100');
  return base.mul(safeRatio).toDecimalPlaces(2, Decimal.ROUND_HALF_UP).toString();
}

export function thresholdInputToYuan(
  displayValue: Decimal.Value | null | undefined,
  cfg: BillingDisplayConfig = DEFAULT_BILLING_DISPLAY,
): string {
  const val = Decimal.max(0, toDecimal(displayValue, '0'));
  if (cfg.mode === 'cny') {
    return val.toDecimalPlaces(6, Decimal.ROUND_HALF_UP).toString();
  }
  const ratio = toDecimal(cfg.creditsPerYuan, '100');
  const safeRatio = ratio.gt(0) ? ratio : new Decimal('100');
  return val.div(safeRatio).toDecimalPlaces(6, Decimal.ROUND_HALF_UP).toString();
}

export function formatOfficialModelPriceLabel(
  rule: OfficialModelPricingRule | undefined,
  discountRateStr: string,
  cfg: BillingDisplayConfig = DEFAULT_BILLING_DISPLAY,
  locale: HaloLocale = 'zh-CN',
): string {
  const r = rule ?? { mode: 'fixed', base_price_yuan: '0.01' };
  const rawRate = toDecimal(discountRateStr, '1.00');
  const rate = rawRate.gt(0) && rawRate.lte(1) ? rawRate : new Decimal('1.00');
  const hasDiscount = rate.lt(1);
  const fmt = (y: Decimal) => formatComputeAmount(y, cfg, locale, { withUnit: true, maxDecimals: 4 });
  const fmtBare = (y: Decimal) => formatComputeAmount(y, cfg, locale, { withUnit: false, maxDecimals: 4 });
  const unitSuffix = cfg.mode === 'cny' ? '' : ` ${computeUnitText(cfg, locale)}`;

  switch (r.mode) {
    case 'matrix': {
      const rows = r.rules ?? [];
      if (rows.length === 0) {
        const base = toDecimal(r.base_price_yuan, '0.20');
        return `${fmt(base.mul(rate))}/${locale === 'en-US' ? 'call' : '次'}`;
      }
      let minP = toDecimal(rows[0].price_yuan);
      let maxP = minP;
      for (const row of rows) {
        const p = toDecimal(row.price_yuan);
        if (p.lt(minP)) minP = p;
        if (p.gt(maxP)) maxP = p;
      }
      const dMin = minP.mul(rate);
      const dMax = maxP.mul(rate);
      if (dMin.eq(dMax)) {
        return `${fmt(dMin)}/${locale === 'en-US' ? 'call' : '次'}`;
      }
      return `${fmtBare(dMin)}~${fmtBare(dMax)}${unitSuffix}/${locale === 'en-US' ? 'call' : '次'}`;
    }
    case 'token': {
      const inP = toDecimal(r.input_price_per_m_yuan, '2.00').mul(rate);
      const outP = toDecimal(r.output_price_per_m_yuan, '8.00').mul(rate);
      return locale === 'en-US'
        ? `In ${fmtBare(inP)} / Out ${fmtBare(outP)}${unitSuffix}/1M tok`
        : `输入 ${fmtBare(inP)} / 输出 ${fmtBare(outP)}${unitSuffix}/百万Token`;
    }
    case 'char': {
      const perK = toDecimal(r.price_per_k_chars_yuan, '0.30').mul(rate);
      return `${fmt(perK)}/${locale === 'en-US' ? '1k chars' : '千字'}`;
    }
    default: {
      const base = toDecimal(r.base_price_yuan, '0.01');
      const finalVal = base.mul(rate);
      const main = `${fmt(finalVal)}/${locale === 'en-US' ? 'call' : '次'}`;
      if (hasDiscount && finalVal.lt(base)) {
        return locale === 'en-US'
          ? `${main} (reg ${fmt(base)})`
          : `${main}（原 ${fmt(base)}）`;
      }
      return main;
    }
  }
}
