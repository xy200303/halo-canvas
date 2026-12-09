import Decimal from 'decimal.js';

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

export function toFixedDecimalString(value: Decimal.Value | null | undefined, places = 2): string {
  return toDecimal(value).toDecimalPlaces(places, Decimal.ROUND_HALF_UP).toFixed(places);
}

export function formatYuan(
  value: Decimal.Value | null | undefined,
  options: { minDecimals?: number; maxDecimals?: number; withSymbol?: boolean } = {},
): string {
  const minDecimals = options.minDecimals ?? 2;
  const maxDecimals = Math.max(minDecimals, options.maxDecimals ?? 6);
  const withSymbol = options.withSymbol ?? true;

  const d = toDecimal(value).toDecimalPlaces(maxDecimals, Decimal.ROUND_HALF_UP);
  const isNeg = d.isNegative() && !d.isZero();
  const absStr = d.abs().toFixed(maxDecimals);
  const [intPart, rawFrac = ''] = absStr.split('.');

  let trimmedFrac = rawFrac.replace(/0+$/, '');
  if (trimmedFrac.length < minDecimals) {
    trimmedFrac = trimmedFrac.padEnd(minDecimals, '0');
  }

  const groupedInt = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  const numText = trimmedFrac.length > 0 ? `${groupedInt}.${trimmedFrac}` : groupedInt;
  const prefix = withSymbol ? '¥' : '';
  return isNeg ? `-${prefix}${numText}` : `${prefix}${numText}`;
}

export function formatSignedYuan(value: Decimal.Value | null | undefined, maxDecimals = 6): string {
  const d = toDecimal(value);
  const formatted = formatYuan(d.abs(), { minDecimals: 2, maxDecimals, withSymbol: true });
  return d.isNegative() && !d.isZero() ? `-${formatted}` : `+${formatted}`;
}

export function yuanToDisplayCreditsText(
  yuan: Decimal.Value | null | undefined,
  creditsPerYuan: Decimal.Value = '100',
): string {
  const ratio = toDecimal(creditsPerYuan, '100');
  const safeRatio = ratio.gt(0) ? ratio : new Decimal('100');
  const credits = toDecimal(yuan).mul(safeRatio).toDecimalPlaces(4, Decimal.ROUND_HALF_UP);
  const raw = credits.toFixed(4);
  const [intPart, fracPart = ''] = raw.split('.');
  const cleanFrac = fracPart.replace(/0+$/, '');
  const groupedInt = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  return cleanFrac.length > 0 ? `${groupedInt}.${cleanFrac}` : groupedInt;
}

export function calcMarkupMultiplier(
  costYuan: Decimal.Value | null | undefined,
  priceYuan: Decimal.Value | null | undefined,
): number | null {
  const cost = toDecimal(costYuan);
  const price = toDecimal(priceYuan);
  if (cost.lte(0) || price.lt(0)) {
    return null;
  }
  return Number(price.div(cost).toDecimalPlaces(2, Decimal.ROUND_HALF_UP).toFixed(2));
}

export function calcSalePriceFromMultiplier(
  costYuan: Decimal.Value | null | undefined,
  multiplier: Decimal.Value | null | undefined,
  decimals = 4,
): string {
  const cost = toDecimal(costYuan);
  const mult = toDecimal(multiplier);
  if (cost.lt(0) || mult.lt(0)) {
    return '0';
  }
  return cost.mul(mult).toDecimalPlaces(decimals, Decimal.ROUND_HALF_UP).toString();
}

export interface TierMarginWarning {
  label: string;
  costYuan: string;
  salePriceYuan: string;
  discountedPriceYuan: string;
  lossYuan: string;
}

export function checkLowestDiscountLoss(
  label: string,
  costYuan: Decimal.Value | null | undefined,
  salePriceYuan: Decimal.Value | null | undefined,
  lowestDiscountRate: Decimal.Value = '0.85',
): TierMarginWarning | null {
  const cost = toDecimal(costYuan);
  const price = toDecimal(salePriceYuan);
  const rate = toDecimal(lowestDiscountRate, '0.85');
  if (cost.lte(0)) {
    return null;
  }
  const discounted = price.mul(rate);
  const diff = discounted.sub(cost);
  if (diff.gte(0)) {
    return null;
  }
  return {
    label,
    costYuan: formatYuan(cost, { minDecimals: 2, maxDecimals: 6 }),
    salePriceYuan: formatYuan(price, { minDecimals: 2, maxDecimals: 6 }),
    discountedPriceYuan: formatYuan(discounted, { minDecimals: 2, maxDecimals: 6 }),
    lossYuan: formatYuan(diff.abs(), { minDecimals: 2, maxDecimals: 6 }),
  };
}
