import { lazy, Suspense, useCallback, useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { EChartsOption } from 'echarts';
import {
  CalendarDays,
  ChartNoAxesColumn,
  CircleDollarSignIcon,
  RefreshCwIcon,
  UsersRoundIcon,
  WalletIcon,
  ZapIcon,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { adminRequest, normalizePage } from '@/api/client';
import type { EChartProps } from '@/components/charts/EChart';
import { Button } from '@/components/ui/button';
import { formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';
import { usePalette } from '@/theme/palette';
import type { ChartCssPalette } from '@/theme/chartPalette';

const Chart = lazy(() => import('@/components/charts/EChart').then((m) => ({ default: m.EChart })));

function DashboardChart(props: EChartProps) {
  const paletteId = usePalette((s) => s.palette.id);
  return (
    <Suspense fallback={<div style={{ height: props.height }} className="rounded-lg bg-muted motion-safe:animate-pulse" />}>
      <Chart key={paletteId} {...props} />
    </Suspense>
  );
}

interface ProviderHealthItem {
  provider_code: string;
  name?: string;
  avg_latency_ms: number;
  error_rate_pct?: string;
  status: string;
}

interface DailyTrendPoint {
  date: string;
  revenue_yuan?: string;
  order_revenue_yuan?: string;
  consumed_yuan?: string;
  model_sales_yuan?: string;
}

interface ModalitySharePoint {
  modality?: string;
  media_type?: string;
  count?: number;
  calls?: number;
  sales_yuan?: string;
  sale_yuan?: string;
}

interface DashboardSummaryDTO {
  total_users?: number;
  active_paid_subscribers?: number;
  active_subscriptions?: number;
  total_revenue_yuan?: string;
  order_revenue_yuan?: string;
  wallet_balance_total_yuan?: string;
  total_wallet_balance_yuan?: string;
  wallet_balance_yuan?: string;
  wallet_frozen_total_yuan?: string;
  total_wallet_frozen_yuan?: string;
  wallet_frozen_yuan?: string;
  total_consumed_yuan?: string;
  model_sales_yuan?: string;
  total_upstream_cost_yuan?: string;
  model_cost_yuan?: string;
  gross_profit_yuan?: string;
  estimated_gross_margin_pct?: string;
  community_canvases_count?: number;
  total_community_canvases?: number;
  daily_trends?: DailyTrendPoint[];
  trend?: DailyTrendPoint[];
  modality_breakdown?: ModalitySharePoint[];
  provider_health?: ProviderHealthItem[];
}

interface WalletBrief {
  balance_yuan?: string;
  available_yuan?: string;
  frozen_yuan?: string;
}

export function DashboardPage() {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const locale = useAdminStore((s) => s.locale);
  const isEn = locale === 'en-US';

  const { dateText, weekText } = useMemo(() => {
    const now = new Date();
    return {
      dateText:
        locale === 'en-US'
          ? now.toLocaleDateString('en-US', { year: 'numeric', month: 'short', day: 'numeric' })
          : now.toLocaleDateString('zh-CN', { year: 'numeric', month: 'long', day: 'numeric' }),
      weekText: now.toLocaleDateString(locale === 'en-US' ? 'en-US' : 'zh-CN', { weekday: 'long' }),
    };
  }, [locale]);

  const summaryQuery = useQuery({
    queryKey: ['admin-dashboard-summary', sessionKey],
    queryFn: async ({ signal }) => {
      const summary = await adminRequest<DashboardSummaryDTO>('/admin/api/v1/dashboard/summary', { signal });
      let totalUsers = summary.total_users;
      let communityCount = summary.community_canvases_count ?? summary.total_community_canvases;
      let walletBalance =
        summary.wallet_balance_total_yuan ?? summary.wallet_balance_yuan ?? summary.total_wallet_balance_yuan;
      let walletFrozen =
        summary.wallet_frozen_total_yuan ?? summary.wallet_frozen_yuan ?? summary.total_wallet_frozen_yuan;

      const tasks: Promise<void>[] = [];
      if (totalUsers === undefined) {
        tasks.push(
          adminRequest('/admin/api/v1/users', { query: { page: 1, page_size: 1 }, signal })
            .then((raw) => {
              totalUsers = normalizePage(raw).total;
            })
            .catch(() => {
              totalUsers = 0;
            }),
        );
      }
      if (communityCount === undefined) {
        tasks.push(
          adminRequest('/admin/api/v1/community/canvases', { query: { page: 1, page_size: 1 }, signal })
            .then((raw) => {
              communityCount = normalizePage(raw).total;
            })
            .catch(() => {
              communityCount = 0;
            }),
        );
      }
      if (walletBalance === undefined) {
        tasks.push(
          adminRequest('/admin/api/v1/wallets', { query: { page: 1, page_size: 100 }, signal })
            .then((raw) => {
              const wallets = normalizePage<WalletBrief>(raw).items;
              let sumBal = toDecimal(0);
              let sumFrz = toDecimal(0);
              for (const w of wallets) {
                const frz = toDecimal(w.frozen_yuan);
                const bal = w.balance_yuan !== undefined ? toDecimal(w.balance_yuan) : toDecimal(w.available_yuan).add(frz);
                sumBal = sumBal.add(bal);
                sumFrz = sumFrz.add(frz);
              }
              walletBalance = sumBal.toString();
              walletFrozen = sumFrz.toString();
            })
            .catch(() => {
              walletBalance = '0';
              walletFrozen = '0';
            }),
        );
      }
      if (tasks.length > 0) {
        await Promise.all(tasks);
      }
      return {
        ...summary,
        total_users: totalUsers ?? 0,
        community_canvases_count: communityCount ?? 0,
        wallet_balance_yuan: walletBalance ?? '0',
        wallet_frozen_yuan: walletFrozen ?? '0',
      };
    },
  });

  const data = summaryQuery.data;
  const orderRevenue = data?.order_revenue_yuan ?? data?.total_revenue_yuan ?? '0';
  const activeSubs = data?.active_subscriptions ?? data?.active_paid_subscribers ?? 0;
  const walletBalance =
    data?.wallet_balance_total_yuan ?? data?.wallet_balance_yuan ?? data?.total_wallet_balance_yuan ?? '0';
  const walletFrozen =
    data?.wallet_frozen_total_yuan ?? data?.wallet_frozen_yuan ?? data?.total_wallet_frozen_yuan ?? '0';
  const modelSales = data?.model_sales_yuan ?? data?.total_consumed_yuan ?? '0';
  const modelCost = data?.model_cost_yuan ?? data?.total_upstream_cost_yuan ?? '0';
  const grossProfit = useMemo(() => {
    if (data?.gross_profit_yuan !== undefined) return data.gross_profit_yuan;
    return toDecimal(modelSales).sub(toDecimal(modelCost)).toString();
  }, [data?.gross_profit_yuan, modelCost, modelSales]);
  const marginPct = useMemo(() => {
    if (data?.estimated_gross_margin_pct !== undefined) return data.estimated_gross_margin_pct;
    const salesDec = toDecimal(modelSales);
    if (salesDec.lte(0)) return '0.00';
    return toDecimal(grossProfit).div(salesDec).mul(100).toFixed(2);
  }, [data?.estimated_gross_margin_pct, grossProfit, modelSales]);

  const trendPoints = useMemo(() => data?.daily_trends ?? data?.trend ?? [], [data?.daily_trends, data?.trend]);
  const modalityList = useMemo(() => data?.modality_breakdown ?? [], [data?.modality_breakdown]);
  const providerHealth = useMemo(() => data?.provider_health ?? [], [data?.provider_health]);

  const buildTrendOption = useCallback(
    (p: ChartCssPalette): EChartsOption => {
      const revSeriesName = isEn ? 'Order Revenue' : '订单营收';
      const salesSeriesName = isEn ? 'Model Sales' : '模型销售额';
      return {
        tooltip: {
          confine: true,
          trigger: 'axis',
          backgroundColor: p.bgElevated,
          borderColor: p.border,
          textStyle: { color: p.text },
        },
        legend: {
          type: 'scroll',
          left: 0,
          top: 0,
          itemWidth: 14,
          itemHeight: 7,
          itemGap: 16,
          textStyle: { color: p.textSecondary },
          pageTextStyle: { color: p.textSecondary },
        },
        grid: { left: 2, right: 18, top: 44, bottom: 8, containLabel: true },
        xAxis: {
          type: 'category',
          boundaryGap: false,
          data: trendPoints.map((day) => (day.date.length > 5 ? day.date.slice(5) : day.date)),
          axisLabel: { color: p.textSecondary },
          axisLine: { lineStyle: { color: p.border } },
        },
        yAxis: {
          type: 'value',
          axisLabel: { color: p.textSecondary, formatter: '¥{value}' },
          splitLine: { lineStyle: { color: p.border, type: 'solid' } },
        },
        series: [
          {
            name: revSeriesName,
            type: 'line',
            showSymbol: false,
            lineStyle: { width: 2 },
            areaStyle: { opacity: 0.045 },
            itemStyle: { color: p.primary },
            data: trendPoints.map((pt) => Number(toDecimal(pt.order_revenue_yuan ?? pt.revenue_yuan).toFixed(2))),
          },
          {
            name: salesSeriesName,
            type: 'line',
            showSymbol: false,
            lineStyle: { type: 'dashed' },
            itemStyle: { color: p.secondary },
            data: trendPoints.map((pt) => Number(toDecimal(pt.model_sales_yuan ?? pt.consumed_yuan).toFixed(2))),
          },
        ],
      };
    },
    [isEn, trendPoints],
  );

  const buildLatencyOption = useCallback(
    (p: ChartCssPalette): EChartsOption => ({
      tooltip: {
        confine: true,
        trigger: 'axis',
        backgroundColor: p.bgElevated,
        borderColor: p.border,
        textStyle: { color: p.text },
      },
      grid: { left: 12, right: 24, top: 14, bottom: 24, containLabel: true },
      xAxis: {
        type: 'value',
        splitNumber: 3,
        axisLabel: {
          color: p.textSecondary,
          hideOverlap: true,
          formatter: (val: number) =>
            val >= 1000 ? `${Number((val / 1000).toFixed(1))}s` : `${val}ms`,
        },
        splitLine: { lineStyle: { color: p.border, type: 'solid' } },
      },
      yAxis: {
        type: 'category',
        data: providerHealth.map((c) => (c.name || c.provider_code).replace(/\s*\([^)]*\)\s*$/, '')),
        axisLabel: {
          color: p.textSecondary,
          width: 168,
          overflow: 'truncate',
        },
        axisLine: { lineStyle: { color: p.border } },
      },
      series: [
        {
          type: 'bar',
          barMaxWidth: 10,
          itemStyle: { color: p.primary, borderRadius: [0, 3, 3, 0] },
          data: providerHealth.map((c) => c.avg_latency_ms || 0),
        },
      ],
    }),
    [providerHealth],
  );

  const buildModalityOption = useCallback(
    (p: ChartCssPalette): EChartsOption => ({
      tooltip: {
        confine: true,
        trigger: 'item',
        backgroundColor: p.bgElevated,
        borderColor: p.border,
        textStyle: { color: p.text },
      },
      grid: { left: 12, right: 12, bottom: 24, top: 24, containLabel: true },
      xAxis: {
        type: 'category',
        data: modalityList.map((item) => item.media_type || item.modality || 'unknown'),
        axisLabel: { color: p.textSecondary, interval: 0 },
        axisLine: { lineStyle: { color: p.border } },
      },
      yAxis: {
        type: 'value',
        minInterval: 1,
        axisLabel: { color: p.textSecondary },
        splitLine: { lineStyle: { color: p.border, type: 'solid' } },
      },
      series: [
        {
          type: 'bar',
          barMaxWidth: 28,
          label: { show: true, position: 'top', color: p.text },
          data: modalityList.map(
            (item) => item.calls ?? item.count ?? Number(toDecimal(item.sale_yuan ?? item.sales_yuan).toFixed(2)),
          ),
          itemStyle: { color: p.primary, borderRadius: [3, 3, 0, 0] },
        },
      ],
    }),
    [modalityList],
  );

  if (summaryQuery.isError) {
    return (
      <div role="alert" className="ui-panel flex flex-wrap items-center gap-3 p-5 text-destructive">
        {t('common.loadFailed')}
        <Button variant="outline" disabled={summaryQuery.isFetching} onClick={() => void summaryQuery.refetch()}>
          {t('common.refresh')}
        </Button>
      </div>
    );
  }

  if (!data) {
    return (
      <div role="status" className="p-5 text-muted-foreground">
        {t('common.loading')}
      </div>
    );
  }

  const stats = [
    {
      title: t('dashboard.revenue'),
      value: formatYuan(orderRevenue, { minDecimals: 2, maxDecimals: 2 }),
      desc: `${t('dashboard.activePaid')} ${activeSubs.toLocaleString(locale)}`,
      icon: <CircleDollarSignIcon className="size-4" />,
    },
    {
      title: t('dashboard.walletPool'),
      value: formatYuan(walletBalance, { minDecimals: 2, maxDecimals: 4 }),
      desc: t('dashboard.walletPoolNote', { frozen: formatYuan(walletFrozen, { minDecimals: 2, maxDecimals: 4 }) }),
      icon: <WalletIcon className="size-4" />,
    },
    {
      title: t('dashboard.creditsConsumed'),
      value: formatYuan(modelSales, { minDecimals: 2, maxDecimals: 4 }),
      desc: `${t('dashboard.creditsConsumedNote', { cost: formatYuan(modelCost, { minDecimals: 2, maxDecimals: 4 }) })} · ${t('dashboard.grossMarginNote', { rate: marginPct })}`,
      icon: <ZapIcon className="size-4" />,
    },
    {
      title: t('dashboard.totalUsers'),
      value: `${(data.total_users ?? 0).toLocaleString(locale)} / ${(data.community_canvases_count ?? 0).toLocaleString(locale)}`,
      desc: `${t('dashboard.totalUsers')} ${(data.total_users ?? 0).toLocaleString(locale)} · ${t('dashboard.communityWorks')} ${(data.community_canvases_count ?? 0).toLocaleString(locale)}`,
      icon: <UsersRoundIcon className="size-4" />,
    },
  ];

  const card = 'ui-panel min-w-0 p-4 md:p-5';
  const heading = 'm-0 text-base font-semibold leading-6 tracking-tight';
  const emptyChart = (text: string) => (
    <div className="mt-3 flex min-h-44 flex-col items-center justify-center gap-2 p-4 text-center text-sm text-muted-foreground">
      <ChartNoAxesColumn aria-hidden className="size-5" />
      {text}
    </div>
  );

  return (
    <div className="grid min-w-0 grid-cols-1 gap-5">
      <dl className="m-0 grid grid-cols-2 gap-y-5 border-0 border-b border-solid border-border pb-5 @4xl/content:grid-cols-4">
        {stats.map(({ title, icon, value, desc }) => (
          <div
            key={title}
            className="min-w-0 border-0 border-solid border-border px-3 odd:pl-0 even:border-l @4xl/content:not-first:border-l @4xl/content:not-first:pl-5"
          >
            <dt className="flex items-center gap-2 text-[0.8125rem] font-medium text-muted-foreground">
              <span className="hidden @md/content:inline-flex">{icon}</span>
              <span>{title}</span>
            </dt>
            <dd className="m-0 mt-1.5 text-xl font-semibold tracking-tight tabular-nums [overflow-wrap:anywhere] @xl/content:text-[1.75rem]">
              {value}
            </dd>
            {desc && <dd className="m-0 mt-1 text-xs leading-relaxed text-muted-foreground">{desc}</dd>}
          </div>
        ))}
      </dl>

      <section className="grid min-w-0 grid-cols-1 gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className={heading}>{t('dashboard.trendTitle')}</h2>
          <div className="flex items-center gap-2 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1.5">
              <CalendarDays className="size-3.5" />
              {dateText} · {weekText}
            </span>
            <Button
              size="icon"
              variant="ghost"
              className="pointer-fine:size-8"
              aria-label={t('common.refresh')}
              title={t('common.refresh')}
              disabled={summaryQuery.isFetching}
              onClick={() => void summaryQuery.refetch()}
            >
              <RefreshCwIcon className={summaryQuery.isFetching ? 'motion-safe:animate-spin' : ''} />
            </Button>
          </div>
        </div>
        {trendPoints.length > 0 ? (
          <DashboardChart label={t('dashboard.trendTitle')} buildOption={buildTrendOption} height={256} />
        ) : (
          emptyChart(t('common.emptyData'))
        )}
      </section>

      <div className="grid min-w-0 grid-cols-1 gap-4 @3xl/content:grid-cols-2">
        <section className={card}>
          <h2 className={heading}>{t('dashboard.providerHealth')}</h2>
          {providerHealth.length > 0 ? (
            <DashboardChart label={t('dashboard.providerHealth')} buildOption={buildLatencyOption} height={220} />
          ) : (
            emptyChart(t('common.emptyData'))
          )}
        </section>
        <section className={card}>
          <h2 className={heading}>{t('dashboard.modalityTitle')}</h2>
          {modalityList.length > 0 ? (
            <DashboardChart label={t('dashboard.modalityTitle')} buildOption={buildModalityOption} height={220} />
          ) : (
            emptyChart(t('common.emptyData'))
          )}
        </section>
      </div>
    </div>
  );
}
