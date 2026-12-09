import { Badge, Col, Row, Table } from 'antd';
import * as echarts from 'echarts';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { adminRequest } from '../api/client';
import { formatYuan } from '../shared/money';
import { useAdminStore } from '../stores/useAdminStore';
import { readChartCssPalette } from '../theme/antdTheme';

interface DashboardSummaryDTO {
  total_revenue_yuan: string;
  active_paid_subscribers: number;
  total_consumed_yuan: string;
  total_upstream_cost_yuan: string;
  estimated_gross_margin_pct: string;
  provider_health: Array<{
    provider_code: string;
    avg_latency_ms: number;
    error_rate_pct: string;
    status: string;
  }>;
}

export function DashboardPage() {
  const { t } = useTranslation();
  const token = useAdminStore((s) => s.token);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const locale = useAdminStore((s) => s.locale);

  const trendRef = useRef<HTMLDivElement | null>(null);
  const donutRef = useRef<HTMLDivElement | null>(null);

  const [summary, setSummary] = useState<DashboardSummaryDTO>({
    total_revenue_yuan: '0.00',
    active_paid_subscribers: 0,
    total_consumed_yuan: '0.00',
    total_upstream_cost_yuan: '0.00',
    estimated_gross_margin_pct: '0.00',
    provider_health: [],
  });

  useEffect(() => {
    if (!token) return;
    const ac = new AbortController();
    void adminRequest<DashboardSummaryDTO>('/admin/api/v1/dashboard/summary', {
      token,
      signal: ac.signal,
    })
      .then((live) => setSummary(live))
      .catch(() => undefined);
    return () => ac.abort();
  }, [token]);

  useEffect(() => {
    if (!trendRef.current || !donutRef.current) return;
    const palette = readChartCssPalette();
    const trendChart = echarts.init(trendRef.current);
    const donutChart = echarts.init(donutRef.current);

    const isEn = locale === 'en-US';
    const revSeriesName = isEn ? 'Revenue (¥)' : '订单营收 (¥)';
    const consumedSeriesName = isEn ? 'Compute Consumed (¥)' : '算力消耗 (¥)';
    const dayLabels = isEn
      ? ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
      : ['周一', '周二', '周三', '周四', '周五', '周六', '周日'];

    trendChart.setOption({
      tooltip: {
        trigger: 'axis',
        backgroundColor: palette.bgElevated,
        borderColor: palette.border,
        textStyle: { color: palette.text, fontSize: 12 },
      },
      legend: {
        right: 0,
        top: 0,
        itemWidth: 10,
        itemHeight: 10,
        data: [revSeriesName, consumedSeriesName],
        textStyle: { color: palette.textSecondary, fontSize: 12 },
      },
      grid: { left: 48, right: 48, top: 38, bottom: 26 },
      xAxis: {
        type: 'category',
        data: dayLabels,
        axisLine: { lineStyle: { color: palette.border } },
        axisTick: { show: false },
        axisLabel: { color: palette.textSecondary, fontSize: 11.5 },
      },
      yAxis: [
        {
          type: 'value',
          axisLabel: { color: palette.textSecondary, fontSize: 11.5, formatter: '¥{value}' },
          splitLine: { lineStyle: { color: palette.border, type: 'dashed' } },
        },
        {
          type: 'value',
          axisLabel: { color: palette.textSecondary, fontSize: 11.5, formatter: '¥{value}' },
          splitLine: { show: false },
        },
      ],
      series: [
        {
          name: revSeriesName,
          type: 'line',
          smooth: 0.3,
          symbol: 'circle',
          symbolSize: 5,
          lineStyle: { width: 2, color: palette.primary },
          itemStyle: { color: palette.primary },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: palette.primaryAreaStart },
              { offset: 1, color: palette.primaryAreaEnd },
            ]),
          },
          data: [3890, 5120, 4880, 6490, 7820, 9120, 8860],
        },
        {
          name: consumedSeriesName,
          type: 'bar',
          yAxisIndex: 1,
          barMaxWidth: 15,
          itemStyle: {
            color: palette.barNeutral,
            borderRadius: [3, 3, 0, 0],
          },
          data: [420, 560, 510, 680, 810, 950, 905],
        },
      ],
    });

    donutChart.setOption({
      tooltip: {
        trigger: 'item',
        backgroundColor: palette.bgElevated,
        borderColor: palette.border,
        textStyle: { color: palette.text, fontSize: 12 },
      },
      legend: {
        bottom: 0,
        itemWidth: 9,
        itemHeight: 9,
        textStyle: { color: palette.textSecondary, fontSize: 11.5 },
      },
      series: [
        {
          type: 'pie',
          radius: ['53%', '73%'],
          center: ['50%', '43%'],
          itemStyle: { borderRadius: 4, borderColor: palette.bgElevated, borderWidth: 2 },
          label: { show: false },
          data: [
            { value: 58, name: isEn ? 'Video' : '视频分镜', itemStyle: { color: palette.primary } },
            { value: 24, name: isEn ? 'Image' : '图像生成', itemStyle: { color: palette.ink } },
            { value: 12, name: isEn ? 'Audio' : '配音合成', itemStyle: { color: palette.amber } },
            { value: 6, name: isEn ? 'Script' : '脚本推理', itemStyle: { color: palette.muted } },
          ],
        },
      ],
    });

    const ro = new ResizeObserver(() => {
      trendChart.resize();
      donutChart.resize();
    });
    ro.observe(trendRef.current);

    return () => {
      ro.disconnect();
      trendChart.dispose();
      donutChart.dispose();
    };
  }, [colorScheme, locale]);

  const metrics = [
    {
      key: 'revenue',
      title: t('dashboard.revenue'),
      value: formatYuan(summary.total_revenue_yuan, { minDecimals: 2, maxDecimals: 2 }),
      note: t('dashboard.revenueNote'),
    },
    {
      key: 'subscribers',
      title: t('dashboard.activePaid'),
      value: summary.active_paid_subscribers.toLocaleString(locale),
      note: t('dashboard.activePaidNote'),
    },
    {
      key: 'consumed',
      title: t('dashboard.creditsConsumed'),
      value: formatYuan(summary.total_consumed_yuan, { minDecimals: 2, maxDecimals: 4 }),
      note: `${t('dashboard.creditsConsumedNote')}（上游成本 ${formatYuan(summary.total_upstream_cost_yuan, { minDecimals: 2, maxDecimals: 4 })}）`,
    },
    {
      key: 'margin',
      title: t('dashboard.grossMargin'),
      value: `${summary.estimated_gross_margin_pct}%`,
      note: t('dashboard.grossMarginNote'),
    },
  ];

  return (
    <div>
      <section className="pm-metric-strip" aria-label="Business metrics">
        {metrics.map((m) => (
          <div className="pm-metric-cell" key={m.key}>
            <div className="pm-metric-label">{m.title}</div>
            <div className="pm-metric-value">{m.value}</div>
            <div className="pm-metric-note">{m.note}</div>
          </div>
        ))}
      </section>

      <Row gutter={[20, 20]}>
        <Col xs={24} lg={16}>
          <div className="pm-block-card">
            <h2 className="pm-block-title">{t('dashboard.trendTitle')}</h2>
            <div ref={trendRef} style={{ width: '100%', height: 296, marginTop: 12 }} />
          </div>
        </Col>
        <Col xs={24} lg={8}>
          <div className="pm-block-card">
            <h2 className="pm-block-title">{t('dashboard.modalityTitle')}</h2>
            <div ref={donutRef} style={{ width: '100%', height: 296, marginTop: 12 }} />
          </div>
        </Col>
      </Row>

      <div className="pm-block-card">
        <div style={{ marginBottom: 16 }}>
          <h2 className="pm-block-title">{t('dashboard.providerHealth')}</h2>
        </div>
        <Table
          rowKey="provider_code"
          pagination={false}
          dataSource={summary.provider_health}
          columns={[
            {
              title: locale === 'en-US' ? 'Channel' : '通道标识',
              dataIndex: 'provider_code',
              render: (v: string) => <code translate="no">{v}</code>,
            },
            {
              title: locale === 'en-US' ? 'Avg Latency' : '平均耗时',
              dataIndex: 'avg_latency_ms',
              align: 'right',
              render: (ms: number) => (
                <span className="tabular-nums">{`${(ms / 1000).toFixed(2)} s`}</span>
              ),
            },
            {
              title: locale === 'en-US' ? 'Error Rate' : '错误率',
              dataIndex: 'error_rate_pct',
              align: 'right',
              render: (pct: string) => <span className="tabular-nums">{`${pct}%`}</span>,
            },
            {
              title: locale === 'en-US' ? 'Status' : '状态',
              dataIndex: 'status',
              render: (v: string) => (
                <Badge
                  status={v === 'healthy' ? 'success' : 'warning'}
                  text={
                    v === 'healthy'
                      ? locale === 'en-US'
                        ? 'Healthy'
                        : '正常'
                      : locale === 'en-US'
                        ? 'Degraded'
                        : '波动'
                  }
                />
              ),
            },
          ]}
        />
      </div>
    </div>
  );
}
