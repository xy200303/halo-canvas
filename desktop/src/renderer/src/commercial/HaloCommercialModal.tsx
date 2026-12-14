import { useEffect, useState } from 'react';
import { Dialog, Tabs } from 'radix-ui';
import {
  ArrowUpRight,
  Check,
  Crown,
  Download,
  FileText,
  Laptop,
  Lock,
  LogOut,
  ReceiptText,
  ShieldCheck,
  Sparkles,
  UserRound,
  X,
  Zap,
} from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Input } from '@infinite-canvas/plugin-sdk/ui/input';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { useConfigStore } from '@workbench/stores/use-config-store';
import {
  computeUnitText,
  formatCashYuan,
  formatComputeAmount,
  toDecimal,
} from '../../../shared/billingDisplay';
import { haloT, type HaloLocale } from '../../../shared/i18n';
import { HaloPaymentCheckoutModal } from './HaloPaymentCheckoutModal';
import { type HaloCommercialTab, useHaloCommercialStore } from './useHaloCommercialStore';

function tierLabel(locale: HaloLocale, planCode: string): string {
  switch (planCode) {
    case 'trial_26h':
      return haloT(locale, 'status.trialTier');
    case 'monthly':
      return haloT(locale, 'status.monthlyTier');
    case 'quarterly':
      return haloT(locale, 'status.quarterlyTier');
    case 'yearly':
      return haloT(locale, 'status.yearlyTier');
    case 'lifetime':
      return haloT(locale, 'status.lifetimeTier');
    default:
      return haloT(locale, 'status.freeTier');
  }
}

function formatDiscountLabel(locale: HaloLocale, rateStr: string): string {
  const rate = toDecimal(rateStr, '1.00');
  if (rate.gte(1) || rate.lte(0)) {
    return locale === 'en-US' ? 'Standard compute rate' : '标准算力费率';
  }
  if (locale === 'en-US') {
    const offPct = toDecimal('1').sub(rate).mul(100).toDecimalPlaces(0).toString();
    return `${offPct}% off official models`;
  }
  const zhe = rate.mul(10).toDecimalPlaces(1).toString().replace(/\.0$/, '');
  return `官方模型 ${zhe} 折优惠`;
}

function formatExpiryLabel(
  locale: HaloLocale,
  planCode: string,
  expiresAt: string | null,
): string {
  if (planCode === 'lifetime') {
    return locale === 'en-US' ? 'Lifetime valid (never expires)' : '软件权益终身有效';
  }
  if (!expiresAt || planCode === 'free') {
    return locale === 'en-US' ? 'No active paid plan' : '当前为基础免费权益';
  }
  const d = new Date(expiresAt);
  if (Number.isNaN(d.getTime())) return expiresAt;
  const formatted = d.toLocaleDateString(locale === 'en-US' ? 'en-US' : 'zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  });
  return locale === 'en-US' ? `Valid until ${formatted}` : `有效期至 ${formatted}`;
}

export function HaloCommercialModal() {
  const open = useHaloCommercialStore((s) => s.modalOpen);
  const tab = useHaloCommercialStore((s) => s.modalTab);
  const setTab = useHaloCommercialStore((s) => s.setModalTab);
  const setOpen = useHaloCommercialStore((s) => s.setModalOpen);
  const locale = useHaloCommercialStore((s) => s.locale);
  const signedIn = useHaloCommercialStore((s) => s.signedIn);
  const accountName = useHaloCommercialStore((s) => s.accountName);
  const planCode = useHaloCommercialStore((s) => s.planCode);
  const tierLevel = useHaloCommercialStore((s) => s.tierLevel);
  const subscriptionExpiresAt = useHaloCommercialStore((s) => s.subscriptionExpiresAt);
  const entitlements = useHaloCommercialStore((s) => s.entitlements);
  const availableYuan = useHaloCommercialStore((s) => s.availableYuan);
  const frozenYuan = useHaloCommercialStore((s) => s.frozenYuan);
  const billingDisplay = useHaloCommercialStore((s) => s.billingDisplay);
  const plans = useHaloCommercialStore((s) => s.plans);
  const packs = useHaloCommercialStore((s) => s.packs);
  const activeQuote = useHaloCommercialStore((s) => s.activeQuote);
  const deviceFp = useHaloCommercialStore((s) => s.deviceFingerprint);
  const logout = useHaloCommercialStore((s) => s.logout);
  const fetchQuote = useHaloCommercialStore((s) => s.fetchQuote);
  const purchase = useHaloCommercialStore((s) => s.purchase);
  const redeem = useHaloCommercialStore((s) => s.redeem);
  const orders = useHaloCommercialStore((s) => s.orders);
  const invoices = useHaloCommercialStore((s) => s.invoices);
  const loadOrdersAndInvoices = useHaloCommercialStore((s) => s.loadOrdersAndInvoices);
  const openExistingOrderCheckout = useHaloCommercialStore((s) => s.openExistingOrderCheckout);
  const cancelCheckoutOrder = useHaloCommercialStore((s) => s.cancelCheckoutOrder);
  const requestInvoice = useHaloCommercialStore((s) => s.requestInvoice);

  const openConfigDialog = useConfigStore((s) => s.openConfigDialog);

  const [redeemInput, setRedeemInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [invoiceOrderNo, setInvoiceOrderNo] = useState<string>('');
  const [invoiceTitleType, setInvoiceTitleType] = useState<'personal' | 'company'>('company');
  const [invoiceTitleName, setInvoiceTitleName] = useState('');
  const [invoiceTaxNo, setInvoiceTaxNo] = useState('');
  const [invoiceEmail, setInvoiceEmail] = useState('');

  useEffect(() => {
    if (open && signedIn && tab === 'orders') {
      void loadOrdersAndInvoices();
    }
  }, [loadOrdersAndInvoices, open, signedIn, tab]);

  const navTabs: Array<{ id: HaloCommercialTab; title: string; icon: typeof Crown }> = [
    { id: 'plans', title: haloT(locale, 'modal.tabPlans'), icon: Crown },
    { id: 'packs', title: haloT(locale, 'modal.tabPacks'), icon: Zap },
    { id: 'benefits', title: haloT(locale, 'modal.tabBenefits'), icon: ShieldCheck },
    { id: 'orders', title: haloT(locale, 'modal.tabOrders'), icon: ReceiptText },
    { id: 'account', title: haloT(locale, 'modal.tabAccount'), icon: UserRound },
  ];

  const currentTabMeta = navTabs.find((t) => t.id === tab) ?? navTabs[0];
  const frozenDec = toDecimal(frozenYuan);

  const jumpToSettingsTab = (settingsTabId: string) => {
    setOpen(false);
    openConfigDialog(false, settingsTabId);
  };

  return (
    <Dialog.Root open={open} onOpenChange={(next) => setOpen(next)}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-[1000] flex items-center justify-center overflow-y-auto bg-black/55 p-4 backdrop-blur-[2px]">
          <Dialog.Content
            aria-describedby={undefined}
            className="workbench-dialog relative w-full max-w-[1240px] overflow-hidden rounded-2xl bg-(--workbench-elevated-panel) text-(--workbench-elevated-text) outline-none"
          >
            <header className="flex items-center justify-between border-b border-stone-200/80 py-[18px] pr-3 pl-6 dark:border-white/10">
              <Dialog.Title className="m-0 text-base leading-6 font-semibold">
                {haloT(locale, 'modal.title')}
              </Dialog.Title>
              <Dialog.Close
                aria-label={locale === 'en-US' ? 'Close' : '关闭'}
                className="absolute top-3.5 right-3.5 grid size-8 cursor-pointer place-items-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
              >
                <X aria-hidden className="size-4" />
              </Dialog.Close>
            </header>

            <Tabs.Root
              orientation="vertical"
              className="flex h-[min(700px,calc(100dvh-120px))] min-h-0"
              value={currentTabMeta.id}
              onValueChange={(v) => setTab(v as HaloCommercialTab)}
            >
              <div className="flex w-16 min-h-0 shrink-0 flex-col border-r border-stone-200/80 px-2 py-4 sm:w-44 sm:px-3 sm:py-5 dark:border-white/10">
                <Tabs.List
                  aria-label={haloT(locale, 'modal.title')}
                  className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto"
                >
                  {navTabs.map((item) => {
                    const Icon = item.icon;
                    return (
                      <Tabs.Trigger
                        key={item.id}
                        value={item.id}
                        title={item.title}
                        className="flex min-w-0 shrink-0 cursor-pointer items-center gap-3 rounded-lg px-3 py-2.5 text-left text-sm text-muted-foreground transition-colors outline-none hover:bg-foreground/[0.06] hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary data-[state=active]:bg-foreground/[0.09] data-[state=active]:font-medium data-[state=active]:text-foreground"
                      >
                        <Icon className="size-[18px] shrink-0" />
                        <span className="sr-only sm:not-sr-only">{item.title}</span>
                      </Tabs.Trigger>
                    );
                  })}
                </Tabs.List>
              </div>

              <Tabs.Content
                key={currentTabMeta.id}
                value={currentTabMeta.id}
                className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
              >
                <div className="thin-scrollbar min-h-0 flex-1 overflow-y-auto overscroll-contain p-5 sm:p-6">
                  <h2 className="m-0 mb-5 text-base font-semibold">{currentTabMeta.title}</h2>

                  {/* 1. 会员订阅 */}
                  {currentTabMeta.id === 'plans' ? (
                    <div className="space-y-4">
                      <section className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-border/70 px-5 py-4">
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-semibold">{tierLabel(locale, planCode)}</span>
                            <span className="shrink-0 whitespace-nowrap rounded-md bg-foreground/[0.07] px-2 py-0.5 text-xs text-muted-foreground">
                              {formatDiscountLabel(locale, entitlements.model_discount_rate)}
                            </span>
                          </div>
                          <p className="mt-1 text-xs text-muted-foreground">
                            {formatExpiryLabel(locale, planCode, subscriptionExpiresAt)}
                          </p>
                        </div>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => setTab('benefits')}
                        >
                          <span>{locale === 'en-US' ? 'View Benefits' : '查看已解锁权益'}</span>
                          <ArrowUpRight className="size-3.5" />
                        </Button>
                      </section>

                      {activeQuote ? (
                        <div className="rounded-xl border border-foreground/25 bg-foreground/[0.03] px-5 py-4 text-sm">
                          <div className="font-semibold">
                            {`升级折抵明细：${activeQuote.from_plan_code} → ${activeQuote.to_plan_code}`}
                          </div>
                          <div className="mt-2 flex flex-wrap gap-x-6 gap-y-1.5 text-xs tabular-nums text-muted-foreground">
                            <span>{`新套餐原价：${formatCashYuan(activeQuote.original_yuan, { minDecimals: 2 })}`}</span>
                            <span>{`当前剩余折抵：-${formatCashYuan(activeQuote.prorated_credit_yuan, { minDecimals: 2 })}`}</span>
                            <span className="font-semibold text-foreground">
                              {`本次实付：${formatCashYuan(activeQuote.payable_yuan, { minDecimals: 2 })}`}
                            </span>
                            <span>
                              {`立得算力：${formatComputeAmount(activeQuote.immediate_grant_yuan, billingDisplay, locale)}`}
                            </span>
                          </div>
                        </div>
                      ) : null}

                      <div className="grid gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
                        {plans.map((p) => {
                          const hasPromo =
                            p.promo_price_yuan !== null &&
                            p.promo_price_yuan !== undefined &&
                            p.promo_limit > 0 &&
                            p.promo_sold < p.promo_limit;
                          const effPriceYuan = hasPromo ? p.promo_price_yuan! : p.price_yuan;
                          const isSame = tierLevel > 0 && tierLevel === p.tier_level;
                          const isLower = tierLevel > p.tier_level;
                          const isUpgrade = tierLevel > 0 && p.tier_level > tierLevel;
                          const isFeatured = p.duration_unit === 'lifetime';

                          const cycleSuffix =
                            p.duration_unit === 'lifetime'
                              ? locale === 'en-US'
                                ? '/ lifetime'
                                : '/ 买断'
                              : p.duration_unit === 'hour'
                                ? locale === 'en-US'
                                  ? `/ ${p.duration_value}h`
                                  : `/ ${p.duration_value} 小时`
                                : locale === 'en-US'
                                  ? `/ ${p.duration_value}d`
                                  : `/ ${p.duration_value} 天`;

                          const grantPrimaryLine =
                            p.duration_unit === 'lifetime'
                              ? locale === 'en-US'
                                ? `Includes ${formatComputeAmount(p.initial_grant_yuan, billingDisplay, locale)}`
                                : `开卡首赠 ${formatComputeAmount(p.initial_grant_yuan, billingDisplay, locale)}`
                              : toDecimal(p.cycle_grant_yuan).gt(0)
                                ? locale === 'en-US'
                                  ? `${formatComputeAmount(p.cycle_grant_yuan, billingDisplay, locale)} / 30d`
                                  : `每 30 天赠 ${formatComputeAmount(p.cycle_grant_yuan, billingDisplay, locale)}`
                                : locale === 'en-US'
                                  ? `Includes ${formatComputeAmount(p.initial_grant_yuan, billingDisplay, locale)}`
                                  : `首赠 ${formatComputeAmount(p.initial_grant_yuan, billingDisplay, locale)}`;

                          const grantSecondaryLine =
                            p.duration_unit === 'lifetime'
                              ? locale === 'en-US'
                                ? 'Lifetime software access · Never expires'
                                : '软件权益终身有效 · 到账不过期'
                              : locale === 'en-US'
                                ? `${p.grant_cycles_limit} cycles total · Non-expiring`
                                : `共发放 ${p.grant_cycles_limit} 期 · 到账不过期`;

                          return (
                            <div
                              key={p.code}
                              className={cn(
                                'flex min-w-0 flex-col justify-between rounded-xl border p-4 transition-colors sm:p-5',
                                isFeatured
                                  ? 'border-foreground/30 bg-foreground/[0.03]'
                                  : isSame
                                    ? 'border-emerald-500/35 bg-emerald-500/[0.02]'
                                    : 'border-border/70 bg-transparent',
                              )}
                            >
                              <div className="min-w-0">
                                {/* Row 1: Single-line Title + Non-wrapping Status/Seats Pill */}
                                <div className="flex min-h-6 items-center justify-between gap-2">
                                  <span className="min-w-0 truncate text-sm font-semibold" title={p.name}>
                                    {p.name}
                                  </span>
                                  {isSame ? (
                                    <span className="shrink-0 whitespace-nowrap rounded-md bg-emerald-500/12 px-2 py-0.5 text-xs font-medium text-emerald-600 dark:text-emerald-400">
                                      {locale === 'en-US' ? 'Active' : '生效中'}
                                    </span>
                                  ) : hasPromo ? (
                                    <span className="shrink-0 whitespace-nowrap rounded-md bg-amber-500/14 px-2 py-0.5 text-xs font-medium tabular-nums text-amber-600 dark:text-amber-400">
                                      {locale === 'en-US'
                                        ? `${p.promo_limit - p.promo_sold} left`
                                        : `余 ${p.promo_limit - p.promo_sold} 席`}
                                    </span>
                                  ) : null}
                                </div>

                                {/* Row 2: Strictly Aligned Price Baseline */}
                                <div className="mt-3 flex flex-wrap items-baseline gap-1.5 tabular-nums">
                                  <span className="text-3xl font-semibold tracking-tight">
                                    {formatCashYuan(effPriceYuan)}
                                  </span>
                                  {hasPromo ? (
                                    <span className="text-xs text-muted-foreground line-through">
                                      {formatCashYuan(p.price_yuan)}
                                    </span>
                                  ) : (
                                    <span className="text-xs text-muted-foreground">{cycleSuffix}</span>
                                  )}
                                </div>

                                {/* Row 3: Two-line Non-wrapping Grant Summary */}
                                <div className="mt-3.5 space-y-1 border-t border-border/60 pt-3.5 text-xs">
                                  <div className="flex items-center gap-1.5 truncate font-medium text-foreground">
                                    <Zap className="size-3.5 shrink-0 text-amber-500" />
                                    <span className="truncate">{grantPrimaryLine}</span>
                                  </div>
                                  <div className="truncate text-muted-foreground">{grantSecondaryLine}</div>
                                </div>
                              </div>

                              {/* Row 4: Uniform Single CTA Button + Fixed 20px Sub-Action Slot */}
                              <div className="mt-5">
                                <Button
                                  type="button"
                                  size="sm"
                                  variant={isSame || isLower ? 'outline' : 'default'}
                                  className="w-full overflow-hidden text-ellipsis"
                                  disabled={busy || isSame || isLower}
                                  onClick={async () => {
                                    setBusy(true);
                                    try {
                                      await purchase(
                                        isUpgrade ? 'subscription_upgrade' : 'subscription',
                                        p.code,
                                        p.name,
                                      );
                                    } catch (err) {
                                      toast.error(err instanceof Error ? err.message : String(err));
                                    } finally {
                                      setBusy(false);
                                    }
                                  }}
                                >
                                  <span className="truncate">
                                    {isSame
                                      ? haloT(locale, 'modal.sameTierBtn')
                                      : isLower
                                        ? haloT(locale, 'modal.lowerTierBtn')
                                        : isUpgrade
                                          ? haloT(locale, 'modal.upgradeBtn')
                                          : haloT(locale, 'modal.buyBtn')}
                                  </span>
                                </Button>

                                <div className="mt-2 flex h-5 items-center justify-center text-xs">
                                  {isUpgrade ? (
                                    <button
                                      type="button"
                                      disabled={busy}
                                      onClick={() => {
                                        void fetchQuote(p.code).catch((err) =>
                                          toast.error(err instanceof Error ? err.message : String(err)),
                                        );
                                      }}
                                      className="cursor-pointer truncate text-xs text-muted-foreground underline-offset-4 transition-colors hover:text-foreground hover:underline disabled:opacity-50"
                                    >
                                      {locale === 'en-US' ? 'View proration quote' : '查看升级折抵明细'}
                                    </button>
                                  ) : isSame ? (
                                    <span className="truncate text-muted-foreground/75">
                                      {locale === 'en-US' ? 'Renewable after expiry' : '到期后可续费'}
                                    </span>
                                  ) : isLower ? (
                                    <span className="truncate text-muted-foreground/60">
                                      {locale === 'en-US' ? 'Included in current plan' : '当前等级已覆盖'}
                                    </span>
                                  ) : (
                                    <span className="truncate text-muted-foreground/75">
                                      {p.duration_unit === 'lifetime'
                                        ? locale === 'en-US'
                                          ? 'One-time buyout'
                                          : '一次买断无需续费'
                                        : locale === 'en-US'
                                          ? 'Instant activation'
                                          : '开通即刻生效'}
                                    </span>
                                  )}
                                </div>
                              </div>
                            </div>
                          );
                        })}
                      </div>

                      <div className="rounded-xl border border-border/70 bg-foreground/[0.02] px-5 py-3.5 text-xs leading-6 text-muted-foreground">
                        {haloT(locale, 'modal.lifetimeRule')}
                      </div>
                    </div>
                  ) : null}

                  {/* 2. 算力充值（统一单钱包，到账不过期） */}
                  {currentTabMeta.id === 'packs' ? (
                    <div className="space-y-5">
                      <section className="flex flex-wrap items-center justify-between gap-6 rounded-xl border border-border/70 p-5">
                        <div>
                          <div className="text-xs text-muted-foreground">
                            {locale === 'en-US' ? 'Available Compute Balance' : '当前可用算力余额'}
                          </div>
                          <div className="mt-1.5 text-3xl font-semibold tabular-nums">
                            {formatComputeAmount(availableYuan, billingDisplay, locale, {
                              withUnit: billingDisplay.mode === 'cny',
                              maxDecimals: 4,
                            })}
                            {billingDisplay.mode === 'credits' ? (
                              <span className="ml-1.5 text-sm font-normal text-muted-foreground">
                                {computeUnitText(billingDisplay, locale)}
                              </span>
                            ) : null}
                          </div>
                          <p className="mt-1.5 text-xs text-muted-foreground">
                            {locale === 'en-US'
                              ? 'Unified non-expiring wallet — subscription grants, gift codes, and top-up packs never expire once credited'
                              : '统一单钱包核算 · 套餐发放、卡密核销与充值额度到账后长期有效不过期'}
                          </p>
                        </div>

                        <div className="text-right text-xs text-muted-foreground">
                          {frozenDec.gt(0) ? (
                            <div className="mb-1.5 tabular-nums text-foreground">
                              {locale === 'en-US'
                                ? `In-flight frozen: ${formatComputeAmount(frozenDec, billingDisplay, locale)}`
                                : `生成任务预冻结中：${formatComputeAmount(frozenDec, billingDisplay, locale)}`}
                            </div>
                          ) : null}
                          {billingDisplay.mode === 'credits' ? (
                            <span className="inline-block whitespace-nowrap rounded-md bg-foreground/[0.06] px-2.5 py-1 tabular-nums">
                              {locale === 'en-US'
                                ? `1 CNY = ${billingDisplay.creditsPerYuan} Credits`
                                : `换算基准：¥1 = ${billingDisplay.creditsPerYuan} 积分`}
                            </span>
                          ) : null}
                        </div>
                      </section>

                      <div className="grid gap-4 sm:grid-cols-3">
                        {packs.map((pk) => {
                          const lockedByTier = tierLevel < pk.min_tier_level;
                          const baseDec = toDecimal(pk.amount_yuan);
                          const bonusDec = toDecimal(pk.bonus_yuan);
                          const totalDec = baseDec.add(bonusDec);

                          return (
                            <div
                              key={pk.code}
                              className="flex min-w-0 flex-col justify-between rounded-xl border border-border/70 p-5"
                            >
                              <div className="min-w-0">
                                <div className="flex min-h-6 items-center justify-between gap-2">
                                  <span className="min-w-0 truncate text-sm font-semibold" title={pk.name}>
                                    {pk.name}
                                  </span>
                                  {bonusDec.gt(0) ? (
                                    <span className="shrink-0 whitespace-nowrap rounded-md bg-amber-500/14 px-2 py-0.5 text-xs font-medium tabular-nums text-amber-600 dark:text-amber-400">
                                      {`赠 +${formatComputeAmount(bonusDec, billingDisplay, locale)}`}
                                    </span>
                                  ) : null}
                                </div>
                                <div className="mt-3 text-2xl font-semibold tabular-nums">
                                  {formatComputeAmount(totalDec, billingDisplay, locale, {
                                    withUnit: billingDisplay.mode === 'cny',
                                    maxDecimals: 2,
                                  })}
                                  {billingDisplay.mode === 'credits' ? (
                                    <span className="ml-1 text-xs font-normal text-muted-foreground">
                                      {computeUnitText(billingDisplay, locale)}
                                    </span>
                                  ) : null}
                                </div>
                                <div className="mt-1.5 text-xs tabular-nums text-muted-foreground">
                                  {`到账不过期 · 售价 ${formatCashYuan(pk.price_yuan)}`}
                                </div>
                              </div>
                              <Button
                                type="button"
                                size="sm"
                                variant={lockedByTier ? 'outline' : 'default'}
                                className="mt-5 w-full overflow-hidden text-ellipsis"
                                disabled={busy || lockedByTier}
                                onClick={async () => {
                                  setBusy(true);
                                  try {
                                    await purchase('credit_pack', pk.code, pk.name);
                                  } catch (err) {
                                    toast.error(err instanceof Error ? err.message : String(err));
                                  } finally {
                                    setBusy(false);
                                  }
                                }}
                              >
                                <span className="truncate">
                                  {lockedByTier
                                    ? locale === 'en-US'
                                      ? 'Members Only'
                                      : '需开通会员解锁'
                                    : locale === 'en-US'
                                      ? 'Purchase'
                                      : '立即购买'}
                                </span>
                              </Button>
                            </div>
                          );
                        })}
                      </div>

                      <section className="rounded-xl border border-border/70 p-5">
                        <div className="mb-3 text-sm font-semibold">
                          {locale === 'en-US' ? 'Redeem Code / Gift Key' : '兑换码 / 卡密激活'}
                        </div>
                        <div className="flex items-center gap-2.5">
                          <Sparkles className="size-4 shrink-0 text-muted-foreground" />
                          <Input
                            value={redeemInput}
                            onChange={(e) => setRedeemInput(e.target.value)}
                            placeholder={haloT(locale, 'modal.redeemPlaceholder')}
                          />
                          <Button
                            type="button"
                            disabled={busy || !redeemInput.trim()}
                            onClick={async () => {
                              setBusy(true);
                              try {
                                await redeem(redeemInput.trim());
                                setRedeemInput('');
                                toast.success(locale === 'en-US' ? 'Code redeemed' : '兑换成功');
                              } catch (err) {
                                toast.error(err instanceof Error ? err.message : String(err));
                              } finally {
                                setBusy(false);
                              }
                            }}
                          >
                            {haloT(locale, 'modal.redeemBtn')}
                          </Button>
                        </div>
                      </section>
                    </div>
                  ) : null}

                  {/* 3. 会员权益 */}
                  {currentTabMeta.id === 'benefits' ? (
                    <div className="space-y-5">
                      <section className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-border/70 p-5">
                        <div>
                          <div className="text-sm font-semibold">
                            {locale === 'en-US'
                              ? `Current Tier: ${tierLabel(locale, planCode)}`
                              : `当前生效等级：${tierLabel(locale, planCode)}`}
                          </div>
                          <p className="mt-1 text-xs text-muted-foreground">
                            {locale === 'en-US'
                              ? 'Commercial privileges verified offline via Ed25519 hardware signature. Configure channels and MCP inside Settings.'
                              : '以下权益经本机 Ed25519 硬件签名实时核验；具体渠道密钥与外部 MCP 连接请在「设置」面板中配置。'}
                          </p>
                        </div>
                        {planCode !== 'lifetime' ? (
                          <Button type="button" size="sm" onClick={() => setTab('plans')}>
                            {locale === 'en-US' ? 'Upgrade Plan' : '升级会员等级'}
                          </Button>
                        ) : null}
                      </section>

                      <div className="grid gap-4 sm:grid-cols-2">
                        <div className="flex flex-col justify-between rounded-xl border border-border/70 p-5">
                          <div>
                            <div className="flex items-center justify-between gap-2">
                              <span className="text-sm font-semibold">
                                {locale === 'en-US' ? 'Custom BYOK Channels' : '自定义模型渠道 (BYOK)'}
                              </span>
                              <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground">
                                {entitlements.byok_enabled ? (
                                  <>
                                    <Check className="size-3.5 text-emerald-500" />
                                    <span>{locale === 'en-US' ? 'Unlocked' : '已解锁'}</span>
                                  </>
                                ) : (
                                  <>
                                    <Lock className="size-3.5" />
                                    <span>{locale === 'en-US' ? 'Pro+' : '需升级解锁'}</span>
                                  </>
                                )}
                              </span>
                            </div>
                            <p className="mt-2 text-xs leading-5 text-muted-foreground">
                              {locale === 'en-US'
                                ? 'Connect your own API keys and call scripts directly without spending platform balance.'
                                : '接入自有 API Key 与模型调用脚本，本机直连生成不消耗平台算力余额。'}
                            </p>
                          </div>
                          <div className="mt-4">
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              onClick={() => jumpToSettingsTab('builtin:channels')}
                            >
                              <span>{locale === 'en-US' ? 'Configure in Settings' : '前往设置配置渠道'}</span>
                              <ArrowUpRight className="size-3.5" />
                            </Button>
                          </div>
                        </div>

                        <div className="flex flex-col justify-between rounded-xl border border-border/70 p-5">
                          <div>
                            <div className="flex items-center justify-between gap-2">
                              <span className="text-sm font-semibold">
                                {locale === 'en-US' ? 'Local MCP & halo CLI' : '本机 MCP 与 halo CLI'}
                              </span>
                              <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground">
                                {entitlements.mcp_enabled && entitlements.cli_enabled ? (
                                  <>
                                    <Check className="size-3.5 text-emerald-500" />
                                    <span>{locale === 'en-US' ? 'Enabled' : '已启用'}</span>
                                  </>
                                ) : (
                                  <>
                                    <Lock className="size-3.5" />
                                    <span>{locale === 'en-US' ? 'Restricted' : '受限'}</span>
                                  </>
                                )}
                              </span>
                            </div>
                            <p className="mt-2 text-xs leading-5 text-muted-foreground">
                              {locale === 'en-US'
                                ? 'Allow Cursor, Claude Code, and the native Go halo CLI to orchestrate canvas nodes.'
                                : '允许外部 AI 编程助手（Cursor、Claude Code）及原生 halo CLI 操控当前无限画布。'}
                            </p>
                          </div>
                          <div className="mt-4">
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              onClick={() => jumpToSettingsTab('builtin:external-agent')}
                            >
                              <span>{locale === 'en-US' ? 'Open MCP Settings' : '前往设置接入 MCP'}</span>
                              <ArrowUpRight className="size-3.5" />
                            </Button>
                          </div>
                        </div>

                        <div className="rounded-xl border border-border/70 p-5">
                          <div className="flex items-center justify-between gap-2">
                            <span className="text-sm font-semibold">
                              {locale === 'en-US' ? 'Watermark-Free Export' : '成片导出免品牌水印'}
                            </span>
                            <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground">
                              {entitlements.watermark_free ? (
                                <>
                                  <Check className="size-3.5 text-emerald-500" />
                                  <span>{locale === 'en-US' ? 'Unlocked' : '已解锁'}</span>
                                </>
                              ) : (
                                <>
                                  <Lock className="size-3.5" />
                                  <span>{locale === 'en-US' ? 'Standard' : '含品牌角标'}</span>
                                </>
                              )}
                            </span>
                          </div>
                          <p className="mt-2 text-xs leading-5 text-muted-foreground">
                            {entitlements.watermark_free
                              ? '本地 FFmpeg 合成与高分图片导出均为纯净商业无水印原片。'
                              : '升级任意付费会员或永久授权版后，导出视频与图片自动去除品牌水印。'}
                          </p>
                        </div>

                        <div className="rounded-xl border border-border/70 p-5">
                          <div className="flex items-center justify-between gap-2">
                            <span className="text-sm font-semibold">
                              {locale === 'en-US' ? 'Pool Slots & Cloud Sync' : '并发配额与云端同步'}
                            </span>
                            <span className="text-xs font-medium tabular-nums text-muted-foreground">
                              {`${entitlements.cloud_sync_mb} MB`}
                            </span>
                          </div>
                          <p className="mt-2 text-xs leading-5 text-muted-foreground">
                            {`账号池上限：Muse ${entitlements.max_byok_muse_slots} 席 · 豆包 ${entitlements.max_byok_doubao_slots} 席 · 最大并发 ${entitlements.max_concurrency} 路；支持画布轻量拓扑 JSON 与缩略图云备份。`}
                          </p>
                        </div>
                      </div>
                    </div>
                  ) : null}

                  {/* 3.5 订单发票 */}
                  {currentTabMeta.id === 'orders' ? (
                    <div className="space-y-5">
                      {invoiceOrderNo ? (
                        <section className="rounded-xl border border-foreground/25 bg-foreground/[0.025] p-5">
                          <div className="flex items-center justify-between gap-2">
                            <span className="text-sm font-semibold">
                              {locale === 'en-US'
                                ? `Request Invoice · ${invoiceOrderNo}`
                                : `申请电子发票 · 订单 ${invoiceOrderNo}`}
                            </span>
                            <Button
                              type="button"
                              variant="ghost"
                              size="sm"
                              onClick={() => setInvoiceOrderNo('')}
                            >
                              {locale === 'en-US' ? 'Cancel' : '收起'}
                            </Button>
                          </div>
                          <div className="mt-4 grid gap-3 sm:grid-cols-2">
                            <div className="flex gap-2">
                              {(['company', 'personal'] as const).map((tt) => (
                                <button
                                  key={tt}
                                  type="button"
                                  onClick={() => setInvoiceTitleType(tt)}
                                  className={cn(
                                    'h-9 flex-1 cursor-pointer rounded-lg border text-xs font-medium transition-colors',
                                    invoiceTitleType === tt
                                      ? 'border-foreground/40 bg-foreground/[0.08] text-foreground'
                                      : 'border-border/70 text-muted-foreground hover:text-foreground',
                                  )}
                                >
                                  {tt === 'company'
                                    ? locale === 'en-US'
                                      ? 'Company'
                                      : '企业单位'
                                    : locale === 'en-US'
                                      ? 'Personal'
                                      : '个人抬头'}
                                </button>
                              ))}
                            </div>
                            <Input
                              value={invoiceTitleName}
                              onChange={(e) => setInvoiceTitleName(e.target.value)}
                              placeholder={
                                locale === 'en-US'
                                  ? 'Invoice Title (Company or Full Name)'
                                  : '发票抬头名称（必填）'
                              }
                            />
                            {invoiceTitleType === 'company' ? (
                              <Input
                                value={invoiceTaxNo}
                                onChange={(e) => setInvoiceTaxNo(e.target.value)}
                                placeholder={
                                  locale === 'en-US' ? 'Taxpayer ID / Credit Code' : '纳税人识别号 / 统一社会信用代码'
                                }
                              />
                            ) : null}
                            <Input
                              value={invoiceEmail}
                              onChange={(e) => setInvoiceEmail(e.target.value)}
                              placeholder={
                                locale === 'en-US' ? 'Recipient Email for PDF Invoice' : '接收电子发票 PDF 的邮箱（必填）'
                              }
                            />
                          </div>
                          <div className="mt-4 flex justify-end">
                            <Button
                              type="button"
                              size="sm"
                              disabled={busy || !invoiceTitleName.trim() || !invoiceEmail.trim()}
                              onClick={async () => {
                                setBusy(true);
                                try {
                                  await requestInvoice({
                                    order_no: invoiceOrderNo,
                                    title_type: invoiceTitleType,
                                    title_name: invoiceTitleName.trim(),
                                    tax_no: invoiceTitleType === 'company' ? invoiceTaxNo.trim() : '',
                                    email: invoiceEmail.trim(),
                                  });
                                  setInvoiceOrderNo('');
                                  toast.success(
                                    locale === 'en-US'
                                      ? 'Invoice request submitted'
                                      : '开票申请已提交，开具后将发送至您的邮箱并可在此直接下载',
                                  );
                                } catch (err) {
                                  toast.error(err instanceof Error ? err.message : String(err));
                                } finally {
                                  setBusy(false);
                                }
                              }}
                            >
                              {locale === 'en-US' ? 'Submit Invoice Request' : '提交开票申请'}
                            </Button>
                          </div>
                        </section>
                      ) : null}

                      <section className="rounded-xl border border-border/70 p-5">
                        <div className="mb-3 flex items-center justify-between">
                          <span className="text-sm font-semibold">
                            {locale === 'en-US' ? 'Payment Orders' : '购买订单记录'}
                          </span>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => void loadOrdersAndInvoices()}
                          >
                            {locale === 'en-US' ? 'Refresh' : '刷新'}
                          </Button>
                        </div>
                        {orders.length === 0 ? (
                          <p className="py-6 text-center text-xs text-muted-foreground">
                            {locale === 'en-US' ? 'No orders yet.' : '暂无购买订单记录'}
                          </p>
                        ) : (
                          <div className="divide-y divide-border/60">
                            {orders.map((ord) => {
                              const matchedInv = invoices.find((inv) => inv.order_no === ord.order_no);
                              return (
                                <div
                                  key={ord.order_no}
                                  className="flex flex-wrap items-center justify-between gap-3 py-3 text-xs"
                                >
                                  <div className="min-w-0 space-y-1">
                                    <div className="flex items-center gap-2">
                                      <span className="font-medium text-foreground">{ord.target_id}</span>
                                      <span className="rounded bg-foreground/[0.06] px-2 py-0.5 text-[11px] text-muted-foreground">
                                        {ord.status === 'paid'
                                          ? '已支付'
                                          : ord.status === 'pending'
                                            ? '待扫码支付'
                                            : ord.status === 'refunded'
                                              ? '已退款'
                                              : '已关闭'}
                                      </span>
                                    </div>
                                    <div className="font-mono text-[11px] text-muted-foreground">
                                      {`${ord.order_no} · ${new Date(ord.created_at).toLocaleString()}`}
                                    </div>
                                  </div>

                                  <div className="flex items-center gap-2.5">
                                    <span className="text-sm font-semibold tabular-nums">
                                      {formatCashYuan(ord.payable_yuan, { minDecimals: 2 })}
                                    </span>
                                    {ord.status === 'pending' ? (
                                      <>
                                        <Button
                                          type="button"
                                          size="sm"
                                          onClick={() => void openExistingOrderCheckout(ord)}
                                        >
                                          {locale === 'en-US' ? 'Pay Now' : '继续支付'}
                                        </Button>
                                        <Button
                                          type="button"
                                          variant="ghost"
                                          size="sm"
                                          onClick={() => void cancelCheckoutOrder(ord.order_no)}
                                        >
                                          {locale === 'en-US' ? 'Cancel' : '取消'}
                                        </Button>
                                      </>
                                    ) : null}
                                    {ord.status === 'paid' && !matchedInv ? (
                                      <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        onClick={() => setInvoiceOrderNo(ord.order_no)}
                                      >
                                        <FileText className="size-3.5" />
                                        <span>{locale === 'en-US' ? 'Request Invoice' : '申请发票'}</span>
                                      </Button>
                                    ) : null}
                                    {matchedInv ? (
                                      matchedInv.status === 'issued' && matchedInv.pdf_download_url ? (
                                        <a
                                          href={matchedInv.pdf_download_url}
                                          target="_blank"
                                          rel="noreferrer"
                                          className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-border/70 px-3 text-xs font-medium text-foreground transition-colors hover:bg-foreground/[0.06]"
                                        >
                                          <Download className="size-3.5" />
                                          <span>{locale === 'en-US' ? 'Download PDF' : '下载发票 PDF'}</span>
                                        </a>
                                      ) : (
                                        <span className="text-muted-foreground">
                                          {matchedInv.status === 'issued' ? '发票已开具' : '开票审核中'}
                                        </span>
                                      )
                                    ) : null}
                                  </div>
                                </div>
                              );
                            })}
                          </div>
                        )}
                      </section>
                    </div>
                  ) : null}

                  {/* 4. 账号设备 */}
                  {currentTabMeta.id === 'account' ? (
                    <div className="space-y-6">
                      <section className="rounded-xl border border-border/70 p-5 sm:p-6">
                        <div className="flex flex-wrap items-center justify-between gap-4">
                          <div>
                            <div className="text-sm font-semibold">
                              {signedIn
                                ? locale === 'en-US'
                                  ? `Signed in as ${accountName}`
                                  : `当前登录账号：${accountName}`
                                : locale === 'en-US'
                                  ? 'Sign in to HaloCanvas'
                                  : '登录哈喽画布账号'}
                            </div>
                            <p className="mt-1 text-xs text-muted-foreground">
                              {locale === 'en-US'
                                ? 'Sync membership entitlements, unified wallet balance, and lightweight canvas backups.'
                                : '登录后自动同步会员权益证书、单钱包算力余额与轻量画布拓扑云备份。'}
                            </p>
                          </div>

                          {signedIn ? (
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              onClick={() => {
                                void logout().then(() =>
                                  toast.success(locale === 'en-US' ? 'Signed out' : '已退出登录'),
                                );
                              }}
                            >
                              <LogOut className="size-4" />
                              <span>{locale === 'en-US' ? 'Sign Out' : '退出登录'}</span>
                            </Button>
                          ) : null}
                        </div>
                      </section>

                      <section className="rounded-xl border border-border/70 p-5 sm:p-6">
                        <div className="flex flex-wrap items-center justify-between gap-4">
                          <div className="flex items-center gap-2.5">
                            <Laptop className="size-4 text-muted-foreground" />
                            <span className="text-sm font-semibold">
                              {locale === 'en-US' ? 'Bound Hardware Device' : '本机硬件设备绑定'}
                            </span>
                          </div>
                          <span className="rounded-md bg-foreground/[0.06] px-2.5 py-0.5 text-xs tabular-nums text-muted-foreground">
                            {locale === 'en-US'
                              ? `Quota: ${entitlements.max_devices} devices · ${entitlements.max_device_rebinds} rebinds/yr`
                              : `设备上限 ${entitlements.max_devices} 台 · 可换绑 ${entitlements.max_device_rebinds} 次`}
                          </span>
                        </div>
                        <p className="mt-2 text-xs leading-5 text-muted-foreground">
                          {locale === 'en-US'
                            ? 'Entitlement token is cryptographically bound to this device fingerprint for offline startup & BYOK verification.'
                            : '会员权益证书与当前电脑硬件指纹加密绑定，断网启动客户端时仍可离线校验永久版与订阅权益。'}
                        </p>
                        <div className="mt-4 rounded-lg border border-border/70 bg-foreground/[0.025] px-3.5 py-2.5 font-mono text-xs text-muted-foreground">
                          {deviceFp || '读取本机硬件指纹中…'}
                        </div>
                      </section>
                    </div>
                  ) : null}
                </div>
              </Tabs.Content>
            </Tabs.Root>
          </Dialog.Content>
        </Dialog.Overlay>
      </Dialog.Portal>
      <HaloPaymentCheckoutModal />
    </Dialog.Root>
  );
}
