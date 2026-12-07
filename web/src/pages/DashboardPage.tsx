import { Card, Col, Row, Statistic, Table, Tag } from 'antd';
import * as echarts from 'echarts';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { adminRequest } from '../api/client';
import { useAdminStore } from '../stores/useAdminStore';

interface DashboardSummaryDTO {
  total_revenue_fen: number;
  active_paid_subscribers: number;
  total_credits_consumed: number;
  estimated_gross_margin_pct: string;
  provider_health: Array<{
    provider_code: string;
    avg_latency_ms: number;
    error_rate_pct: string;
    status: string;
  }>;
}

const fallbackHealth = [
  { provider_code: 'volc_seedance (火山方舟)', avg_latency_ms: 14200, error_rate_pct: '0.40', status: 'healthy' },
  { provider_code: 'kling_video (可灵商业)', avg_latency_ms: 18500, error_rate_pct: '0.85', status: 'healthy' },
  { provider_code: 'flux_image (Flux Kontext)', avg_latency_ms: 3100, error_rate_pct: '0.15', status: 'healthy' },
  { provider_code: 'minimax_tts (Speech 2.8)', avg_latency_ms: 920, error_rate_pct: '0.10', status: 'healthy' },
];

export function DashboardPage() {
  const { t } = useTranslation();
  const token = useAdminStore((s) => s.token);
  const chartRef = useRef<HTMLDivElement | null>(null);
  const [summary, setSummary] = useState<DashboardSummaryDTO>({
    total_revenue_fen: 4618000,
    active_paid_subscribers: 328,
    total_credits_consumed: 483500,
    estimated_gross_margin_pct: '74.60',
    provider_health: fallbackHealth,
  });

  useEffect(() => {
    if (!token) return;
    const ac = new AbortController();
    void adminRequest<DashboardSummaryDTO>('/admin/api/v1/dashboard/summary', { token, signal: ac.signal })
      .then((live) => setSummary(live))
      .catch(() => {});
    return () => ac.abort();
  }, [token]);

  useEffect(() => {
    if (!chartRef.current) return;
    const chart = echarts.init(chartRef.current);
    chart.setOption({
      tooltip: { trigger: 'axis' },
      legend: { data: ['Revenue (CNY)', 'Credits Consumed'] },
      xAxis: { type: 'category', data: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] },
      yAxis: [{ type: 'value' }, { type: 'value' }],
      series: [
        { name: 'Revenue (CNY)', type: 'line', smooth: true, data: [3890, 5120, 4880, 6490, 7820, 9120, 8860] },
        { name: 'Credits Consumed', type: 'bar', yAxisIndex: 1, data: [42000, 56000, 51000, 68000, 81000, 95000, 90500] },
      ],
    });
    return () => chart.dispose();
  }, []);

  return (
    <div className="halo-admin-page">
      <Row gutter={[16, 16]}>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic
              title={t('dashboard.revenue')}
              value={(summary.total_revenue_fen / 100).toFixed(2)}
              prefix="¥"
              className="tabular-nums"
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title={t('dashboard.activePaid')} value={summary.active_paid_subscribers} suffix="VIP" className="tabular-nums" />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title={t('dashboard.creditsConsumed')} value={summary.total_credits_consumed} className="tabular-nums" />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title={t('dashboard.grossMargin')} value={summary.estimated_gross_margin_pct} suffix="%" className="tabular-nums" />
          </Card>
        </Col>
      </Row>

      <Card style={{ marginTop: 16 }}>
        <div ref={chartRef} style={{ width: '100%', height: 280 }} />
      </Card>

      <Card title={t('dashboard.providerHealth')} style={{ marginTop: 16 }}>
        <Table
          rowKey="provider_code"
          size="middle"
          pagination={false}
          dataSource={summary.provider_health}
          columns={[
            { title: 'Provider', dataIndex: 'provider_code' },
            {
              title: 'Avg Latency (15m)',
              dataIndex: 'avg_latency_ms',
              align: 'right',
              render: (ms: number) => `${(ms / 1000).toFixed(1)}s`,
            },
            {
              title: 'Error Rate',
              dataIndex: 'error_rate_pct',
              align: 'right',
              render: (pct: string) => `${pct}%`,
            },
            {
              title: 'Status',
              dataIndex: 'status',
              render: (v: string) => <Tag color={v === 'healthy' ? 'success' : 'warning'}>{v.toUpperCase()}</Tag>,
            },
          ]}
        />
      </Card>
    </div>
  );
}
