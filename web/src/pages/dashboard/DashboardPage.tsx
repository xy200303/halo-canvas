import { lazy, Suspense, useCallback, useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { EChartsOption } from 'echarts';
import {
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
import type { ChartCssPalette } from '@/theme/chartPalette';

const Chart = lazy(() => import('@/components/charts/EChart').then((m) => ({ default: m.EChart })));

function DashboardChart(props: EChartProps) {
  return (
    <Suspense fallback={<div style={{ height: props.height }} className="rounded-lg bg-muted motion-safe:animate-pulse" />}>
      <Chart {...props} />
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
  const adminName = useAdminStore((s) => s.name);
  const adminPhone = useAdminStore((s) => s.phone);
  const isEn = locale === 'en-US';
  const shortName = (adminName || adminPhone || 'Admin').split('·')[0].trim();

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
        legend: { top: 0, textStyle: { color: p.textSecondary } },
        grid: { left: 48, right: 20, top: 40, bottom: 32 },
        xAxis: {
          type: 'category',
          data: trendPoints.map((day) => (day.date.length > 5 ? day.date.slice(5) : day.date)),
          axisLabel: { color: p.textSecondary },
          axisLine: { lineStyle: { color: p.border } },
        },
        yAxis: {
          type: 'value',
          axisLabel: { color: p.textSecondary, formatter: '¥{value}' },
          splitLine: { lineStyle: { color: p.border, type: 'dashed' } },
        },
        series: [
          {
            name: revSeriesName,
            type: 'line',
            smooth: true,
            areaStyle: { opacity: 0.1 },
            itemStyle: { color: p.primary },
            data: trendPoints.map((pt) => Number(toDecimal(pt.order_revenue_yuan ?? pt.revenue_yuan).toFixed(2))),
          },
          {
            name: salesSeriesName,
            type: 'line',
            lineStyle: { type: 'dashed' },
            itemStyle: { color: p.warning },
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
      grid: { left: 12, right: 32, top: 14, bottom: 24, containLabel: true },
      xAxis: {
        type: 'value',
        axisLabel: { color: p.textSecondary, formatter: '{value}ms' },
        splitLine: { lineStyle: { color: p.border, type: 'dashed' } },
      },
      yAxis: {
        type: 'category',
        data: providerHealth.map((c) => c.name || c.provider_code),
        axisLabel: { color: p.textSecondary },
        axisLine: { lineStyle: { color: p.border } },
      },
      series: [
        {
          type: 'bar',
          barWidth: 16,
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
      grid: { left: 40, right: 12, bottom: 44, top: 30 },
      xAxis: {
        type: 'category',
        data: modalityList.map((item) => item.media_type || item.modality || 'unknown'),
        axisLabel: { color: p.textSecondary, interval: 0 },
      },
      yAxis: { type: 'value', minInterval: 1, axisLabel: { color: p.textSecondary } },
      series: [
        {
          type: 'bar',
          barMaxWidth: 42,
          label: { show: true, position: 'top', color: p.text },
          data: modalityList.map(
            (item) => item.calls ?? item.count ?? Number(toDecimal(item.sale_yuan ?? item.sales_yuan).toFixed(2)),
          ),
          itemStyle: { color: p.primary },
        },
      ],
    }),
    [modalityList],
  );

  if (summaryQuery.isError) {
    return (
      <div role="alert" className="flex flex-wrap items-center gap-3 rounded-xl bg-card p-5 text-destructive">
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
      icon: <CircleDollarSignIcon />,
    },
    {
      title: t('dashboard.walletPool'),
      value: formatYuan(walletBalance, { minDecimals: 2, maxDecimals: 4 }),
      desc: t('dashboard.walletPoolNote', { frozen: formatYuan(walletFrozen, { minDecimals: 2, maxDecimals: 4 }) }),
      icon: <WalletIcon />,
    },
    {
      title: t('dashboard.creditsConsumed'),
      value: formatYuan(modelSales, { minDecimals: 2, maxDecimals: 4 }),
      desc: `${t('dashboard.creditsConsumedNote', { cost: formatYuan(modelCost, { minDecimals: 2, maxDecimals: 4 }) })} · ${t('dashboard.grossMarginNote', { rate: marginPct })}`,
      icon: <ZapIcon />,
    },
    {
      title: t('dashboard.totalUsers'),
      value: `${(data.total_users ?? 0).toLocaleString(locale)} / ${(data.community_canvases_count ?? 0).toLocaleString(locale)}`,
      desc: `${t('dashboard.totalUsers')} ${(data.total_users ?? 0).toLocaleString(locale)} · ${t('dashboard.communityWorks')} ${(data.community_canvases_count ?? 0).toLocaleString(locale)}`,
      icon: <UsersRoundIcon />,
    },
  ];

  const card =
    'min-w-0 rounded-2xl border border-solid border-border/85 bg-card p-4 shadow-[0_1px_3px_rgb(15_23_42/0.03),0_1px_2px_rgb(15_23_42/0.02)] md:p-5';
  const emptyChart = (text: string) => (
    <div className="flex h-[250px] items-center justify-center rounded-xl bg-muted/25 text-sm text-muted-foreground">
      {text}
    </div>
  );

  return (
    <div className="grid min-w-0 grid-cols-1 gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 [overflow-wrap:anywhere]">
          <h1 className="m-0 text-2xl font-semibold tracking-tight">{t('auth.loginSuccess', { name: shortName })}</h1>
          <p className="m-0 mt-1.5 text-sm text-muted-foreground">
            {`${t('dashboard.walletPool')} ${formatYuan(walletBalance, { minDecimals: 2, maxDecimals: 2 })} · ${t('dashboard.walletPoolNote', { frozen: formatYuan(walletFrozen, { minDecimals: 2, maxDecimals: 2 }) })}`}
          </p>
        </div>
        <div className="flex items-center gap-3">
          <span className="rounded-lg border border-solid border-border/75 bg-card px-3 py-1.5 text-[0.8125rem] text-muted-foreground shadow-2xs">
            {dateText} · {weekText}
          </span>
          <Button
            size="icon"
            variant="outline"
            className="pointer-fine:size-9"
            aria-label={t('common.refresh')}
            disabled={summaryQuery.isFetching}
            onClick={() => void summaryQuery.refetch()}
          >
            <RefreshCwIcon className={summaryQuery.isFetching ? 'motion-safe:animate-spin' : ''} />
          </Button>
        </div>
      </div>

      <dl className="m-0 grid grid-cols-1 gap-3.5 @lg/content:grid-cols-2 @4xl/content:grid-cols-4">
        {stats.map(({ title, icon, value, desc }) => (
          <div key={title} className={card}>
            <dt className="flex items-center justify-between gap-2 text-[0.8125rem] font-medium text-muted-foreground">
              <span>{title}</span>
              <span className="grid size-8.5 shrink-0 place-items-center rounded-xl bg-accent/85 text-primary [&_svg]:size-4">
                {icon}
              </span>
            </dt>
            <dd className="m-0 my-2.5 text-2xl font-semibold tracking-tight tabular-nums [overflow-wrap:anywhere]">
              {value}
            </dd>
            {desc && <dd className="m-0 text-xs leading-relaxed text-muted-foreground">{desc}</dd>}
          </div>
        ))}
      </dl>

      <section className={card}>
        <h2 className="m-0 mb-4 text-base font-semibold tracking-tight">{t('dashboard.trendTitle')}</h2>
        {trendPoints.length > 0 ? (
          <DashboardChart label={t('dashboard.trendTitle')} buildOption={buildTrendOption} height={280} />
        ) : (
          emptyChart(t('common.emptyData'))
        )}
      </section>

      <div className="grid grid-cols-1 gap-4 @3xl/content:grid-cols-2">
        <section className={card}>
          <h2 className="m-0 mb-4 text-base font-semibold tracking-tight">{t('dashboard.providerHealth')}</h2>
          {providerHealth.length > 0 ? (
            <DashboardChart label={t('dashboard.providerHealth')} buildOption={buildLatencyOption} height={250} />
          ) : (
            emptyChart(t('common.emptyData'))
          )}
        </section>
        <section className={card}>
          <h2 className="m-0 mb-4 text-base font-semibold tracking-tight">{t('dashboard.modalityTitle')}</h2>
          {modalityList.length > 0 ? (
            <DashboardChart label={t('dashboard.modalityTitle')} buildOption={buildModalityOption} height={250} />
          ) : (
            emptyChart(t('common.emptyData'))
          )}
        </section>
      </div>
    </div>
  );
}
