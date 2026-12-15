import { EditOutlined, EyeOutlined } from '@ant-design/icons';
import {
  Alert,
  App as AntdApp,
  Badge,
  Button,
  Col,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Row,
  Select,
  Space,
  Switch,
  Tag,
} from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { DetailDrawer } from '../components/DetailDrawer';
import { EnterpriseTable, useUrlPaginationParams } from '../components/EnterpriseTable';
import { formatBeijingDateTime } from '../shared/beijingTime';
import {
  formatSignedYuan,
  formatYuan,
  toDecimal,
  toFixedDecimalString,
  yuanToDisplayCreditsText,
} from '../shared/money';
import { useAdminStore } from '../stores/useAdminStore';

interface PlanEntitlementsDTO {
  byok_enabled?: boolean;
  mcp_enabled?: boolean;
  cli_enabled?: boolean;
  watermark_free?: boolean;
  max_byok_muse_slots?: number;
  max_byok_doubao_slots?: number;
  max_publish_per_platform?: number;
  max_devices?: number;
  max_device_rebinds?: number;
  max_concurrency?: number;
  cloud_sync_mb?: number;
  model_discount_rate?: string;
}

interface PlanDTO {
  id?: string;
  code: string;
  name: string;
  description?: string;
  tier_level: number;
  duration_unit: 'hour' | 'day' | 'lifetime';
  duration_value: number;
  price_yuan: string;
  promo_price_yuan?: string | null;
  promo_limit?: number;
  promo_sold?: number;
  initial_grant_yuan: string;
  cycle_grant_yuan: string;
  grant_cycles_limit: number;
  is_purchasable: boolean;
  is_recommended?: boolean;
  is_active?: boolean;
  sort_order?: number;
  entitlements?: PlanEntitlementsDTO;
}

interface CreditPackDTO {
  id?: string;
  code: string;
  name: string;
  amount_yuan: string;
  bonus_yuan: string;
  price_yuan: string;
  min_tier_level: number;
  sort_order?: number;
  is_active: boolean;
}

interface SubscriptionDTO {
  id: string;
  user_id: string;
  plan_code: string;
  tier_level: number;
  paid_amount_yuan?: string;
  source?: string;
  total_granted_yuan?: string;
  status: string;
  granted_cycles: number;
  max_grant_cycles: number;
  started_at?: string;
  next_grant_at?: string | null;
  expires_at: string | null;
}

interface OrderDTO {
  order_no: string;
  user_id: string;
  order_type: string;
  target_id: string;
  original_yuan?: string;
  discount_yuan?: string;
  payable_yuan: string;
  is_promo?: boolean;
  tos_version?: string;
  status: string;
  paid_at?: string;
  created_at: string;
}

interface RedeemCodeDTO {
  id: string;
  batch_no: string;
  reward_type: string;
  plan_code?: string;
  grant_yuan: string;
  used_count: number;
  max_uses: number;
  is_active?: boolean;
  created_at?: string;
}

interface LedgerDTO {
  id: number;
  user_id: string;
  idempotency_key?: string;
  tx_type: string;
  balance_before_yuan?: string;
  delta_yuan: string;
  balance_after_yuan: string;
  ref_type?: string;
  ref_id: string;
  remark: string;
  created_at?: string;
}

interface InvoiceDTO {
  id: string;
  user_phone: string;
  order_no: string;
  title_type: string;
  title_name: string;
  tax_no: string;
  amount_yuan: string;
  email: string;
  status: string;
  pdf_file_id: string;
  email_sent?: boolean;
  email_error?: string;
  issued_at?: string;
  created_at: string;
}

const LEDGER_TX_META: Record<string, { label: string; color: string }> = {
  SIGNUP_WELCOME: { label: '新客注册赠送', color: 'cyan' },
  GRANT: { label: '套餐额度发放', color: 'blue' },
  TOPUP: { label: '算力充值入账', color: 'green' },
  REDEEM: { label: '卡密兑换入账', color: 'purple' },
  HOLD: { label: '模型调用预扣', color: 'orange' },
  CAPTURE: { label: '模型调用结算', color: 'geekblue' },
  RELEASE: { label: '失败/差额退回', color: 'lime' },
  REFUND_CLAWBACK: { label: '订单退款倒扣', color: 'red' },
  ADMIN_ADJUST: { label: '后台人工调账', color: 'gold' },
};

type BillingViewTarget =
  | { kind: 'plan'; data: PlanDTO }
  | { kind: 'pack'; data: CreditPackDTO }
  | { kind: 'sub'; data: SubscriptionDTO }
  | { kind: 'order'; data: OrderDTO }
  | { kind: 'redeem'; data: RedeemCodeDTO }
  | { kind: 'ledger'; data: LedgerDTO }
  | null;

const DEFAULT_NEW_PLAN_VALUES = {
  code: '',
  name: '',
  description: '',
  durationUnit: 'day' as const,
  durationValue: 30,
  tierLevel: 25,
  priceYuan: 99,
  promoPriceYuan: null as number | null,
  promoLimit: 0,
  initialGrantYuan: 0,
  cycleGrantYuan: 12,
  grantCyclesLimit: 1,
  maxDevices: 2,
  maxRebinds: 2,
  maxConcurrency: 4,
  cloudSyncMb: 1024,
  maxPublishPerPlatform: 5,
  modelDiscountRate: '0.95',
  byokEnabled: true,
  mcpEnabled: true,
  cliEnabled: true,
  watermarkFree: true,
  isPurchasable: true,
  isActive: true,
};

export function BillingDomainPage() {
  const { t } = useTranslation();
  const { message } = AntdApp.useApp();
  const location = useLocation();
  const token = useAdminStore((s) => s.token);

  const subView = location.pathname.split('/')[2] || 'plans';
  const { page, pageSize } = useUrlPaginationParams(20);

  const [plans, setPlans] = useState<PlanDTO[]>([]);
  const [planOptions, setPlanOptions] = useState<PlanDTO[]>([]);
  const [packs, setPacks] = useState<CreditPackDTO[]>([]);
  const [subs, setSubs] = useState<SubscriptionDTO[]>([]);
  const [orders, setOrders] = useState<OrderDTO[]>([]);
  const [redeems, setRedeems] = useState<RedeemCodeDTO[]>([]);
  const [generatedCodes, setGeneratedCodes] = useState<string[]>([]);
  const [ledger, setLedger] = useState<LedgerDTO[]>([]);
  const [invoices, setInvoices] = useState<InvoiceDTO[]>([]);
  const [issuingInvoice, setIssuingInvoice] = useState<InvoiceDTO | null>(null);
  const [customPdfBase64, setCustomPdfBase64] = useState<string>('');
  const [customPdfName, setCustomPdfName] = useState<string>('');
  const [issuingBusy, setIssuingBusy] = useState(false);
  const [totalCount, setTotalCount] = useState(0);
  const [clientDisplayMode, setClientDisplayMode] = useState<'credits' | 'cny'>('credits');
  const [creditsPerYuan, setCreditsPerYuan] = useState<string>('100');

  const [planModalOpen, setPlanModalOpen] = useState(false);
  const [editingPlan, setEditingPlan] = useState<PlanDTO | null>(null);
  const [packModalOpen, setPackModalOpen] = useState(false);
  const [editingPack, setEditingPack] = useState<CreditPackDTO | null>(null);
  const [redeemModalOpen, setRedeemModalOpen] = useState(false);
  const [viewTarget, setViewTarget] = useState<BillingViewTarget>(null);

  const [planForm] = Form.useForm();
  const [packForm] = Form.useForm();
  const [redeemForm] = Form.useForm();
  const watchedDurationUnit = Form.useWatch('durationUnit', planForm);
  const watchedInitialGrantYuan = Form.useWatch('initialGrantYuan', planForm);
  const watchedCycleGrantYuan = Form.useWatch('cycleGrantYuan', planForm);
  const watchedRewardType = Form.useWatch('rewardType', redeemForm);

  const loadData = useCallback(async () => {
    if (!token) return;
    const qs = `?page=${page}&page_size=${pageSize}`;
    adminRequest<{ billing_display_mode?: string; credits_per_yuan?: string }>(
      '/admin/api/v1/system/settings',
      { token },
    )
      .then((sys) => {
        if (sys.billing_display_mode === 'cny' || sys.billing_display_mode === 'credits') {
          setClientDisplayMode(sys.billing_display_mode);
        }
        if (sys.credits_per_yuan) {
          setCreditsPerYuan(String(sys.credits_per_yuan));
        }
      })
      .catch(() => undefined);

    if (subView === 'plans') {
      const res = await adminRequest<PagePayload<PlanDTO>>(`/admin/api/v1/plans${qs}`, { token });
      setPlans(res.list ?? []);
      setPlanOptions(res.list ?? []);
      setTotalCount(res.total ?? 0);
    } else if (subView === 'packs') {
      const res = await adminRequest<PagePayload<CreditPackDTO>>(`/admin/api/v1/credit-packs${qs}`, { token });
      setPacks(res.list ?? []);
      setTotalCount(res.total ?? 0);
    } else if (subView === 'subscriptions') {
      const res = await adminRequest<PagePayload<SubscriptionDTO>>(`/admin/api/v1/subscriptions${qs}`, { token });
      setSubs(res.list ?? []);
      setTotalCount(res.total ?? 0);
    } else if (subView === 'orders') {
      const res = await adminRequest<PagePayload<OrderDTO>>(`/admin/api/v1/orders${qs}`, { token });
      setOrders(res.list ?? []);
      setTotalCount(res.total ?? 0);
    } else if (subView === 'redeems') {
      const [res, plRes] = await Promise.all([
        adminRequest<PagePayload<RedeemCodeDTO>>(`/admin/api/v1/redeem-codes${qs}`, { token }),
        adminRequest<PagePayload<PlanDTO>>('/admin/api/v1/plans?page=1&page_size=100', { token }).catch(() => null),
      ]);
      setRedeems(res.list ?? []);
      if (plRes?.list) setPlanOptions(plRes.list);
      setTotalCount(res.total ?? 0);
    } else if (subView === 'ledger') {
      const res = await adminRequest<PagePayload<LedgerDTO>>(`/admin/api/v1/ledger${qs}`, { token });
      setLedger(res.list ?? []);
      setTotalCount(res.total ?? 0);
    } else if (subView === 'invoices') {
      const res = await adminRequest<PagePayload<InvoiceDTO>>(`/admin/api/v1/invoices${qs}`, { token });
      setInvoices(res.list ?? []);
      setTotalCount(res.total ?? 0);
    }
  }, [page, pageSize, subView, token]);

  useEffect(() => {
    void loadData().catch(() => undefined);
  }, [loadData]);

  const openCreatePlan = () => {
    setEditingPlan(null);
    planForm.setFieldsValue(DEFAULT_NEW_PLAN_VALUES);
    setPlanModalOpen(true);
  };

  const openEditPlan = (record: PlanDTO) => {
    setEditingPlan(record);
    const ent = record.entitlements ?? {};
    planForm.setFieldsValue({
      code: record.code,
      name: record.name,
      description: record.description ?? '',
      tierLevel: record.tier_level,
      durationUnit: record.duration_unit,
      durationValue: record.duration_unit === 'lifetime' ? 0 : record.duration_value,
      priceYuan: Number(toFixedDecimalString(record.price_yuan, 2)),
      promoPriceYuan:
        record.promo_price_yuan !== null && record.promo_price_yuan !== undefined
          ? Number(toFixedDecimalString(record.promo_price_yuan, 2))
          : null,
      promoLimit: record.promo_limit ?? 0,
      initialGrantYuan: Number(toFixedDecimalString(record.initial_grant_yuan, 2)),
      cycleGrantYuan: Number(toFixedDecimalString(record.cycle_grant_yuan, 2)),
      grantCyclesLimit: record.grant_cycles_limit,
      maxDevices: ent.max_devices ?? 1,
      maxRebinds: ent.max_device_rebinds ?? 0,
      maxConcurrency: ent.max_concurrency ?? 1,
      cloudSyncMb: ent.cloud_sync_mb ?? 128,
      maxPublishPerPlatform: ent.max_publish_per_platform ?? 1,
      modelDiscountRate: ent.model_discount_rate || '1.00',
      byokEnabled: Boolean(ent.byok_enabled),
      mcpEnabled: Boolean(ent.mcp_enabled),
      cliEnabled: Boolean(ent.cli_enabled),
      watermarkFree: Boolean(ent.watermark_free),
      isPurchasable: Boolean(record.is_purchasable),
      isActive: record.is_active !== false,
    });
    setPlanModalOpen(true);
  };

  const openCreatePack = () => {
    setEditingPack(null);
    packForm.setFieldsValue({
      code: '',
      name: '',
      amountYuan: 30,
      bonusYuan: 3,
      priceYuan: 79,
      minTierLevel: 0,
      isActive: true,
    });
    setPackModalOpen(true);
  };

  const openEditPack = (record: CreditPackDTO) => {
    setEditingPack(record);
    packForm.setFieldsValue({
      code: record.code,
      name: record.name,
      amountYuan: Number(toFixedDecimalString(record.amount_yuan, 2)),
      bonusYuan: Number(toFixedDecimalString(record.bonus_yuan, 2)),
      priceYuan: Number(toFixedDecimalString(record.price_yuan, 2)),
      minTierLevel: record.min_tier_level,
      isActive: record.is_active !== false,
    });
    setPackModalOpen(true);
  };

  const renderClientEquiv = (yuanVal: string | number) => {
    if (clientDisplayMode !== 'credits') return null;
    return (
      <span style={{ fontSize: 12, opacity: 0.65, marginLeft: 6 }}>
        {`≈ ${yuanToDisplayCreditsText(yuanVal, creditsPerYuan)} 积分`}
      </span>
    );
  };

  const savePlanModal = async () => {
    if (!token) return;
    const vals = await planForm.validateFields();
    const hasPromo =
      vals.promoPriceYuan !== null &&
      vals.promoPriceYuan !== undefined &&
      vals.promoPriceYuan !== '' &&
      Number(vals.promoLimit) > 0;
    const prevEnt = editingPlan?.entitlements ?? {};
    const payload: PlanDTO = {
      ...(editingPlan ?? {}),
      code: String(vals.code).trim(),
      name: String(vals.name).trim(),
      description: String(vals.description ?? '').trim(),
      tier_level: Number(vals.tierLevel),
      duration_unit: vals.durationUnit,
      duration_value: vals.durationUnit === 'lifetime' ? 0 : Number(vals.durationValue ?? 30),
      price_yuan: toFixedDecimalString(vals.priceYuan ?? 0, 2),
      promo_price_yuan: hasPromo ? toFixedDecimalString(vals.promoPriceYuan, 2) : null,
      promo_limit: hasPromo ? Number(vals.promoLimit) : 0,
      initial_grant_yuan: toFixedDecimalString(vals.initialGrantYuan ?? 0, 2),
      cycle_grant_yuan: toFixedDecimalString(vals.cycleGrantYuan ?? 0, 2),
      grant_cycles_limit: Number(vals.grantCyclesLimit ?? 0),
      is_purchasable: Boolean(vals.isPurchasable),
      is_active: vals.isActive !== false,
      entitlements: {
        ...prevEnt,
        byok_enabled: Boolean(vals.byokEnabled),
        mcp_enabled: Boolean(vals.mcpEnabled),
        cli_enabled: Boolean(vals.cliEnabled),
        watermark_free: Boolean(vals.watermarkFree),
        max_devices: Number(vals.maxDevices ?? 1),
        max_device_rebinds: Number(vals.maxRebinds ?? 0),
        max_concurrency: Number(vals.maxConcurrency ?? 1),
        cloud_sync_mb: Number(vals.cloudSyncMb ?? 128),
        max_publish_per_platform: Number(vals.maxPublishPerPlatform ?? 1),
        model_discount_rate: String(vals.modelDiscountRate || '1.00').trim(),
      },
    };
    try {
      await adminRequest('/admin/api/v1/plans', {
        method: 'POST',
        token,
        body: payload,
      });
      setPlanModalOpen(false);
      setEditingPlan(null);
      void message.success(editingPlan ? '套餐配置已更新' : '新套餐已创建');
      await loadData();
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '保存套餐失败');
      throw err;
    }
  };

  return (
    <div>
      {subView === 'plans' && (
        <EnterpriseTable<PlanDTO>
          rowKey="code"
          headerTitle={t('menu.billingPlans')}
          data={plans}
          serverTotal={totalCount}
          onRefresh={loadData}
          exportFileName="halocanvas_plans"
          filterFields={[
            { name: 'kw', label: '套餐检索', placeholder: '编码或套餐名称', width: 200 },
            {
              name: 'unit',
              label: '权益类型',
              type: 'select',
              width: 150,
              options: [
                { value: 'hour', label: '体验时长 (hour)' },
                { value: 'day', label: '订阅周期 (day)' },
                { value: 'lifetime', label: '永久权益 (lifetime)' },
              ],
            },
          ]}
          matchFilter={(r, f) => {
            if (f.kw && !`${r.code} ${r.name}`.toLowerCase().includes(f.kw.toLowerCase())) return false;
            if (f.unit && r.duration_unit !== f.unit) return false;
            return true;
          }}
          primaryAction={{
            label: t('billing.createPlan'),
            onClick: openCreatePlan,
          }}
          getCheckboxProps={(r) => ({ disabled: r.code === 'free' })}
          onBatchDelete={async (codes) => {
            if (!token) return;
            const deletable = codes.filter((c) => c !== 'free');
            await Promise.all(
              deletable.map((code) =>
                adminRequest(`/admin/api/v1/plans/${encodeURIComponent(code)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            setViewTarget(null);
            await loadData();
          }}
          columns={[
            { title: t('billing.colCode'), dataIndex: 'code', render: (v: string) => <code>{v}</code> },
            {
              title: t('billing.colName'),
              dataIndex: 'name',
              render: (v: string, r) => (
                <Space size={6}>
                  <strong>{v}</strong>
                  {!r.is_purchasable ? <Tag>内部/默认</Tag> : null}
                </Space>
              ),
            },
            { title: t('billing.colTier'), dataIndex: 'tier_level', align: 'right' },
            {
              title: t('billing.colDuration'),
              key: 'duration',
              render: (_, r) =>
                r.duration_unit === 'lifetime' ? (
                  <Tag color="warning">{t('billing.lifetimeLabel')}</Tag>
                ) : (
                  <Tag>{`${r.duration_value} ${r.duration_unit}`}</Tag>
                ),
            },
            {
              title: t('billing.colPrice'),
              key: 'price',
              render: (_, r) =>
                r.promo_price_yuan !== null && r.promo_price_yuan !== undefined && (r.promo_limit ?? 0) > 0 ? (
                  <span className="tabular-nums">
                    {`早鸟 ${formatYuan(r.promo_price_yuan)} (${r.promo_sold ?? 0}/${r.promo_limit ?? 0}) / 原价 ${formatYuan(r.price_yuan)}`}
                  </span>
                ) : (
                  <span className="tabular-nums">{formatYuan(r.price_yuan)}</span>
                ),
            },
            {
              title: t('billing.colGrantRule'),
              key: 'grant_rule',
              render: (_, r) => {
                const initDec = toDecimal(r.initial_grant_yuan);
                const cycleDec = toDecimal(r.cycle_grant_yuan);
                return (
                  <span className="tabular-nums">
                    {`首赠 ${formatYuan(initDec)} + 每30天 ${formatYuan(cycleDec)} × ${r.grant_cycles_limit} 期`}
                    {cycleDec.gt(0)
                      ? renderClientEquiv(cycleDec.toString())
                      : initDec.gt(0)
                        ? renderClientEquiv(initDec.toString())
                        : null}
                  </span>
                );
              },
            },
            {
              title: t('billing.colDevices'),
              key: 'devices',
              render: (_, r) =>
                `${r.entitlements?.max_devices ?? 1} 台 / ${r.entitlements?.max_device_rebinds ?? 0} 次换绑`,
            },
            {
              title: '启用状态',
              key: 'is_active',
              render: (_, r) => (
                <Switch
                  size="small"
                  checked={r.is_active !== false}
                  disabled={r.code === 'free'}
                  checkedChildren="启用"
                  unCheckedChildren="停用"
                  onChange={async (checked) => {
                    if (!token) return;
                    try {
                      await adminRequest('/admin/api/v1/plans', {
                        method: 'POST',
                        token,
                        body: { ...r, is_active: checked },
                      });
                      void message.success(checked ? `已启用套餐 ${r.name}` : `已停用套餐 ${r.name}`);
                      await loadData();
                    } catch (err) {
                      void message.error(err instanceof Error ? err.message : '更新套餐状态失败');
                    }
                  }}
                />
              ),
            },
            {
              title: '操作',
              key: 'actions',
              fixed: 'right',
              render: (_, r) => (
                <Space size={6}>
                  <Button size="small" icon={<EyeOutlined />} onClick={() => setViewTarget({ kind: 'plan', data: r })}>
                    查看
                  </Button>
                  <Button size="small" icon={<EditOutlined />} onClick={() => openEditPlan(r)}>
                    编辑
                  </Button>
                  {r.code !== 'free' ? (
                    <Popconfirm
                      title={`确认删除套餐「${r.name}」？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/plans/${encodeURIComponent(r.code)}`, {
                            method: 'DELETE',
                            token,
                          });
                          if (viewTarget?.kind === 'plan' && viewTarget.data.code === r.code) {
                            setViewTarget(null);
                          }
                          void message.success(`已删除套餐 ${r.name}`);
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除套餐失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  ) : null}
                </Space>
              ),
            },
          ]}
        />
      )}

      {subView === 'packs' && (
        <EnterpriseTable<CreditPackDTO>
          rowKey="code"
          headerTitle={t('menu.billingPacks')}
          data={packs}
          serverTotal={totalCount}
          onRefresh={loadData}
          exportFileName="halocanvas_topup_packs"
          filterFields={[{ name: 'kw', label: '充值包名称', width: 200 }]}
          matchFilter={(r, f) => !f.kw || `${r.code} ${r.name}`.toLowerCase().includes(f.kw.toLowerCase())}
          primaryAction={{
            label: '新建充值套餐',
            onClick: openCreatePack,
          }}
          onBatchDelete={async (codes) => {
            if (!token) return;
            await Promise.all(
              codes.map((code) =>
                adminRequest(`/admin/api/v1/credit-packs/${encodeURIComponent(code)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            setViewTarget(null);
            await loadData();
          }}
          columns={[
            { title: '编码', dataIndex: 'code', render: (v: string) => <code>{v}</code> },
            { title: '充值包名称', dataIndex: 'name', render: (v: string) => <strong>{v}</strong> },
            {
              title: '到账基础额度',
              dataIndex: 'amount_yuan',
              align: 'right',
              render: (v: string) => (
                <span className="tabular-nums">
                  {formatYuan(v)}
                  {renderClientEquiv(v)}
                </span>
              ),
            },
            {
              title: '加赠额度',
              dataIndex: 'bonus_yuan',
              align: 'right',
              render: (v: string) => <span className="tabular-nums">{formatYuan(v)}</span>,
            },
            {
              title: '售价',
              dataIndex: 'price_yuan',
              align: 'right',
              render: (v: string) => <span className="tabular-nums">{formatYuan(v)}</span>,
            },
            {
              title: '购买条件',
              dataIndex: 'min_tier_level',
              render: (lv: number) =>
                lv > 0 ? <Tag color="gold">{`会员等级 ≥ ${lv}`}</Tag> : <Tag color="success">全员可购</Tag>,
            },
            {
              title: '状态',
              dataIndex: 'is_active',
              render: (active: boolean, r) => (
                <Switch
                  size="small"
                  checked={active !== false}
                  checkedChildren="上架"
                  unCheckedChildren="下架"
                  onChange={async (checked) => {
                    if (!token) return;
                    try {
                      await adminRequest('/admin/api/v1/credit-packs', {
                        method: 'POST',
                        token,
                        body: { ...r, is_active: checked },
                      });
                      void message.success(checked ? '充值包已上架' : '充值包已下架');
                      await loadData();
                    } catch (err) {
                      void message.error(err instanceof Error ? err.message : '更新状态失败');
                    }
                  }}
                />
              ),
            },
            {
              title: '操作',
              key: 'actions',
              fixed: 'right',
              render: (_, r) => (
                <Space size={6}>
                  <Button size="small" icon={<EyeOutlined />} onClick={() => setViewTarget({ kind: 'pack', data: r })}>
                    查看
                  </Button>
                  <Button size="small" icon={<EditOutlined />} onClick={() => openEditPack(r)}>
                    编辑
                  </Button>
                  <Popconfirm
                    title={`确认删除充值套餐「${r.name}」？`}
                    onConfirm={async () => {
                      if (!token) return;
                      try {
                        await adminRequest(`/admin/api/v1/credit-packs/${encodeURIComponent(r.code)}`, {
                          method: 'DELETE',
                          token,
                        });
                        if (viewTarget?.kind === 'pack' && viewTarget.data.code === r.code) {
                          setViewTarget(null);
                        }
                        void message.success(`已删除充值套餐 ${r.name}`);
                        await loadData();
                      } catch (err) {
                        void message.error(err instanceof Error ? err.message : '删除充值套餐失败');
                      }
                    }}
                  >
                    <Button size="small" danger>
                      删除
                    </Button>
                  </Popconfirm>
                </Space>
              ),
            },
          ]}
        />
      )}

      {subView === 'subscriptions' && (
        <EnterpriseTable<SubscriptionDTO>
          rowKey="id"
          headerTitle={t('menu.billingSubscriptions')}
          data={subs}
          serverTotal={totalCount}
          onRefresh={loadData}
          exportFileName="halocanvas_subscriptions"
          getCheckboxProps={(r) => ({
            disabled: r.status === 'active' && toDecimal(r.paid_amount_yuan ?? '0').gt(0),
          })}
          onBatchDelete={async (_, rows) => {
            if (!token) return;
            const deletable = rows.filter(
              (r) => !(r.status === 'active' && toDecimal(r.paid_amount_yuan ?? '0').gt(0)),
            );
            await Promise.all(
              deletable.map((r) =>
                adminRequest(`/admin/api/v1/subscriptions/${encodeURIComponent(r.id)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            setViewTarget(null);
            await loadData();
          }}
          filterFields={[
            { name: 'phone', label: '用户手机号', width: 180 },
            {
              name: 'status',
              label: '订阅状态',
              type: 'select',
              width: 140,
              options: [
                { value: 'active', label: '生效中 (active)' },
                { value: 'expired', label: '已到期 (expired)' },
              ],
            },
          ]}
          matchFilter={(r, f) => {
            if (f.phone && !r.user_id.includes(f.phone)) return false;
            if (f.status && r.status !== f.status) return false;
            return true;
          }}
          columns={[
            { title: '手机号', dataIndex: 'user_id', render: (v: string) => <span className="tabular-nums">{v}</span> },
            {
              title: '套餐',
              dataIndex: 'plan_code',
              render: (v: string) => <Tag color={v === 'lifetime' ? 'warning' : 'default'}>{v}</Tag>,
            },
            {
              title: '状态',
              dataIndex: 'status',
              render: (s: string) => (
                <Badge status={s === 'active' ? 'success' : 'default'} text={s === 'active' ? '生效中' : s} />
              ),
            },
            {
              title: '发放进度',
              key: 'cycles',
              render: (_, r) => <span className="tabular-nums">{`${r.granted_cycles} / ${r.max_grant_cycles} 期`}</span>,
            },
            {
              title: '累计发放额度',
              dataIndex: 'total_granted_yuan',
              align: 'right',
              render: (v?: string) => <span className="tabular-nums">{formatYuan(v ?? '0')}</span>,
            },
            {
              title: '到期时间',
              dataIndex: 'expires_at',
              render: (exp: string | null) =>
                exp ? (
                  <span className="tabular-nums">{formatBeijingDateTime(exp)}</span>
                ) : (
                  <Tag color="gold">终身有效</Tag>
                ),
            },
            {
              title: '操作',
              key: 'actions',
              fixed: 'right',
              render: (_, r) => (
                <Space size={6}>
                  <Button size="small" icon={<EyeOutlined />} onClick={() => setViewTarget({ kind: 'sub', data: r })}>
                    查看
                  </Button>
                  {!(r.status === 'active' && toDecimal(r.paid_amount_yuan ?? '0').gt(0)) ? (
                    <Popconfirm
                      title="确认删除该订阅记录？"
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/subscriptions/${encodeURIComponent(r.id)}`, {
                            method: 'DELETE',
                            token,
                          });
                          if (viewTarget?.kind === 'sub' && viewTarget.data.id === r.id) {
                            setViewTarget(null);
                          }
                          void message.success('已删除订阅记录');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除订阅记录失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  ) : null}
                </Space>
              ),
            },
          ]}
        />
      )}

      {subView === 'orders' && (
        <EnterpriseTable<OrderDTO>
          rowKey="order_no"
          headerTitle={t('menu.billingOrders')}
          data={orders}
          serverTotal={totalCount}
          onBatchDelete={async (_, rows) => {
            if (!token) return;
            const deletable = rows.filter((o) => o.status !== 'paid');
            if (deletable.length === 0) {
              throw new Error('已支付订单不可直接删除，请先执行退款');
            }
            await Promise.all(
              deletable.map((o) =>
                adminRequest(`/admin/api/v1/orders/${encodeURIComponent(o.order_no)}`, {
                  method: 'DELETE',
                  token,
                }),
              ),
            );
            setViewTarget(null);
            await loadData();
          }}
          batchActions={[
            {
              key: 'batch-refund',
              label: '批量退款倒扣',
              danger: true,
              onClick: async (_, rows, clear) => {
                if (!token) return;
                const refundable = rows.filter((o) => o.status === 'paid');
                if (refundable.length === 0) {
                  void message.warning('所选订单中没有已支付可退款记录');
                  return;
                }
                await Promise.all(
                  refundable.map((o) =>
                    adminRequest(`/admin/api/v1/orders/${o.order_no}/refund`, {
                      method: 'POST',
                      token,
                      body: { reason: '后台批量人工退款并倒扣额度' },
                    }),
                  ),
                );
                clear();
                void message.success(`已批量退款 ${refundable.length} 笔订单`);
                await loadData();
              },
            },
          ]}
          onRefresh={loadData}
          exportFileName="halocanvas_orders"
          filterFields={[
            { name: 'order_no', label: '订单号', width: 180 },
            { name: 'phone', label: '手机号', width: 165 },
          ]}
          matchFilter={(r, f) => {
            if (f.order_no && !r.order_no.toLowerCase().includes(f.order_no.toLowerCase())) return false;
            if (f.phone && !r.user_id.includes(f.phone)) return false;
            return true;
          }}
          columns={[
            { title: '订单号', dataIndex: 'order_no', render: (v: string) => <code>{v}</code> },
            { title: '手机号', dataIndex: 'user_id', render: (v: string) => <span className="tabular-nums">{v}</span> },
            { title: '类型', dataIndex: 'order_type' },
            { title: '订购项目', dataIndex: 'target_id' },
            {
              title: '实付金额',
              dataIndex: 'payable_yuan',
              align: 'right',
              render: (v: string) => <span className="tabular-nums">{formatYuan(v)}</span>,
            },
            {
              title: '状态',
              dataIndex: 'status',
              render: (s: string) => (
                <Badge
                  status={s === 'paid' ? 'success' : s === 'refunded' ? 'error' : 'warning'}
                  text={s === 'paid' ? '已支付' : s === 'refunded' ? '已退款' : s}
                />
              ),
            },
            {
              title: '下单时间',
              dataIndex: 'created_at',
              width: 176,
              render: (v: string) => <span className="tabular-nums">{formatBeijingDateTime(v)}</span>,
            },
            {
              title: '操作',
              fixed: 'right',
              render: (_, r) => (
                <Space size={6}>
                  <Button size="small" icon={<EyeOutlined />} onClick={() => setViewTarget({ kind: 'order', data: r })}>
                    查看
                  </Button>
                  {r.status === 'paid' ? (
                    <Popconfirm
                      title={`确认退款订单 ${r.order_no} 并倒扣回收关联算力额度？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/orders/${r.order_no}/refund`, {
                            method: 'POST',
                            token,
                            body: { reason: '后台人工退款并倒扣算力额度' },
                          });
                          void message.success(`已退款订单 ${r.order_no}`);
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '订单退款失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        退款倒扣
                      </Button>
                    </Popconfirm>
                  ) : (
                    <Popconfirm
                      title={`确认删除订单 ${r.order_no}？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/orders/${encodeURIComponent(r.order_no)}`, {
                            method: 'DELETE',
                            token,
                          });
                          if (viewTarget?.kind === 'order' && viewTarget.data.order_no === r.order_no) {
                            setViewTarget(null);
                          }
                          void message.success(`已删除订单 ${r.order_no}`);
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除订单失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  )}
                </Space>
              ),
            },
          ]}
        />
      )}

      {subView === 'invoices' && (
        <>
          <EnterpriseTable<InvoiceDTO>
            rowKey="id"
            headerTitle={t('menu.billingInvoices')}
            data={invoices}
            serverTotal={totalCount}
            onRefresh={loadData}
            exportFileName="halocanvas_invoices"
            onBatchDelete={async (ids) => {
              if (!token) return;
              await Promise.all(
                ids.map((id) =>
                  adminRequest(`/admin/api/v1/invoices/${encodeURIComponent(id)}`, {
                    method: 'DELETE',
                    token,
                  }),
                ),
              );
              await loadData();
            }}
            filterFields={[
              { name: 'phone', label: '用户手机号', width: 160 },
              { name: 'order_no', label: '订单号', width: 190 },
              {
                name: 'status',
                label: '开票状态',
                type: 'select',
                width: 140,
                options: [
                  { value: 'pending', label: '待开具' },
                  { value: 'issued', label: '已开具' },
                ],
              },
            ]}
            matchFilter={(r, f) => {
              if (f.phone && !r.user_phone.includes(f.phone)) return false;
              if (f.order_no && !r.order_no.toLowerCase().includes(f.order_no.toLowerCase())) return false;
              if (f.status && r.status !== f.status) return false;
              return true;
            }}
            columns={[
              { title: '订单号', dataIndex: 'order_no', render: (v: string) => <code>{v}</code> },
              { title: '用户手机号', dataIndex: 'user_phone' },
              {
                title: '抬头类型',
                dataIndex: 'title_type',
                render: (v: string) => (
                  <Tag color={v === 'company' ? 'blue' : 'default'}>{v === 'company' ? '企业单位' : '个人'}</Tag>
                ),
              },
              { title: '发票抬头', dataIndex: 'title_name', ellipsis: true },
              { title: '税号', dataIndex: 'tax_no', render: (v: string) => v || '-' },
              {
                title: '开票金额 (¥)',
                dataIndex: 'amount_yuan',
                align: 'right',
                render: (v: string) => <span className="tabular-nums">{formatYuan(v)}</span>,
              },
              { title: '接收邮箱', dataIndex: 'email', ellipsis: true },
              {
                title: '状态与投递',
                key: 'status',
                render: (_, r) => (
                  <Space size={4}>
                    <Badge
                      status={r.status === 'issued' ? 'success' : 'processing'}
                      text={r.status === 'issued' ? '已开具' : '待开具'}
                    />
                    {r.status === 'issued' && r.email_sent && <Tag color="green">邮件已发</Tag>}
                  </Space>
                ),
              },
              {
                title: '操作',
                key: 'actions',
                fixed: 'right',
                render: (_, r) => (
                  <Space size={6}>
                    {r.pdf_file_id ? (
                      <Button
                        size="small"
                        href={r.pdf_file_id}
                        target="_blank"
                        rel="noreferrer"
                      >
                        下载 PDF
                      </Button>
                    ) : null}
                    <Button
                      size="small"
                      type={r.status === 'issued' ? 'default' : 'primary'}
                      onClick={() => {
                        setIssuingInvoice(r);
                        setCustomPdfBase64('');
                        setCustomPdfName('');
                      }}
                    >
                      {r.status === 'issued' ? '重开 / 重发' : '开具发票'}
                    </Button>
                    <Popconfirm
                      title={`确认删除订单 ${r.order_no} 的发票记录？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/invoices/${encodeURIComponent(r.id)}`, {
                            method: 'DELETE',
                            token,
                          });
                          void message.success('已删除发票记录');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除发票记录失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  </Space>
                ),
              },
            ]}
          />

          <Modal
            title={issuingInvoice ? `开具电子发票 · ${issuingInvoice.order_no}` : '开具电子发票'}
            open={Boolean(issuingInvoice)}
            confirmLoading={issuingBusy}
            onCancel={() => setIssuingInvoice(null)}
            okText="确认开具并发送"
            onOk={async () => {
              if (!issuingInvoice || !token) return;
              setIssuingBusy(true);
              try {
                await adminRequest(`/admin/api/v1/invoices/${encodeURIComponent(issuingInvoice.id)}/issue`, {
                  method: 'POST',
                  token,
                  body: {
                    pdf_base64: customPdfBase64 || undefined,
                    file_name: customPdfName || undefined,
                  },
                });
                message.success('电子发票已开具归档，并触发邮箱投递');
                setIssuingInvoice(null);
                await loadData();
              } catch (err) {
                message.error(err instanceof Error ? err.message : '开具失败');
              } finally {
                setIssuingBusy(false);
              }
            }}
          >
            {issuingInvoice && (
              <div style={{ display: 'grid', gap: 12 }}>
                <div style={{ fontSize: 13, lineHeight: 1.8 }}>
                  <div>{`发票抬头：${issuingInvoice.title_name} (${issuingInvoice.title_type === 'company' ? '企业' : '个人'})`}</div>
                  {issuingInvoice.tax_no ? <div>{`纳税人识别号：${issuingInvoice.tax_no}`}</div> : null}
                  <div>{`开票金额：${formatYuan(issuingInvoice.amount_yuan)}`}</div>
                  <div>{`接收邮箱：${issuingInvoice.email}`}</div>
                </div>
                <div>
                  <div style={{ marginBottom: 6, fontSize: 13, fontWeight: 500 }}>
                    上传税务局数电发票 PDF（可选，留空则自动生成标准电子账单凭证 PDF）
                  </div>
                  <input
                    type="file"
                    accept="application/pdf,.pdf"
                    onChange={(e) => {
                      const file = e.target.files?.[0];
                      if (!file) {
                        setCustomPdfBase64('');
                        setCustomPdfName('');
                        return;
                      }
                      setCustomPdfName(file.name);
                      const reader = new FileReader();
                      reader.onload = () => {
                        setCustomPdfBase64(typeof reader.result === 'string' ? reader.result : '');
                      };
                      reader.readAsDataURL(file);
                    }}
                  />
                </div>
              </div>
            )}
          </Modal>
        </>
      )}

      {subView === 'redeems' && (
        <>
          {generatedCodes.length > 0 && (
            <Alert
              type="success"
              showIcon
              closable
              style={{ marginBottom: 14 }}
              message={`最新生成卡密（仅明文展示一次）：${generatedCodes.join(' , ')}`}
            />
          )}
          <EnterpriseTable<RedeemCodeDTO>
            rowKey="id"
            headerTitle={t('menu.billingRedeems')}
            data={redeems}
            serverTotal={totalCount}
            onRefresh={loadData}
            exportFileName="halocanvas_redeem_codes"
            filterFields={[{ name: 'batch', label: '批次号', width: 180 }]}
            matchFilter={(r, f) => !f.batch || r.batch_no.toLowerCase().includes(f.batch.toLowerCase())}
            primaryAction={{
              label: '批量生成兑换卡密',
              onClick: () => setRedeemModalOpen(true),
            }}
            onBatchDelete={async (ids) => {
              if (!token) return;
              await Promise.all(
                ids.map((id) =>
                  adminRequest(`/admin/api/v1/redeem-codes/${encodeURIComponent(id)}`, {
                    method: 'DELETE',
                    token,
                  }),
                ),
              );
              setViewTarget(null);
              await loadData();
            }}
            columns={[
              { title: '批次号', dataIndex: 'batch_no' },
              { title: '奖励类型', dataIndex: 'reward_type' },
              {
                title: '兑换权益 / 到账额度',
                key: 'reward',
                render: (_, r) =>
                  r.reward_type === 'plan' ? (
                    <Tag color="gold">{r.plan_code}</Tag>
                  ) : (
                    <span className="tabular-nums">
                      {formatYuan(r.grant_yuan)}
                      {renderClientEquiv(r.grant_yuan)}
                    </span>
                  ),
              },
              {
                title: '核销进度',
                key: 'progress',
                render: (_, r) => `${r.used_count} / ${r.max_uses}`,
              },
              {
                title: '操作',
                key: 'actions',
                fixed: 'right',
                render: (_, r) => (
                  <Space size={6}>
                    <Button size="small" icon={<EyeOutlined />} onClick={() => setViewTarget({ kind: 'redeem', data: r })}>
                      查看
                    </Button>
                    <Popconfirm
                      title="确认删除该兑换卡密？"
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/redeem-codes/${encodeURIComponent(r.id)}`, {
                            method: 'DELETE',
                            token,
                          });
                          if (viewTarget?.kind === 'redeem' && viewTarget.data.id === r.id) {
                            setViewTarget(null);
                          }
                          void message.success('已删除兑换卡密');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除卡密失败');
                        }
                      }}
                    >
                      <Button size="small" danger>
                        删除
                      </Button>
                    </Popconfirm>
                  </Space>
                ),
              },
            ]}
          />
        </>
      )}

      {subView === 'ledger' && (
        <EnterpriseTable<LedgerDTO>
          rowKey="id"
          headerTitle={t('menu.billingLedger')}
          enableSelection={false}
          data={ledger}
          serverTotal={totalCount}
          onRefresh={loadData}
          exportFileName="halocanvas_transactions_ledger"
          filterFields={[
            { name: 'phone', label: '用户手机号', width: 170 },
            {
              name: 'tx_type',
              label: '流水类型',
              type: 'select',
              width: 175,
              options: Object.entries(LEDGER_TX_META).map(([value, m]) => ({
                value,
                label: `${m.label} (${value})`,
              })),
            },
            { name: 'ref_id', label: '关联单号', placeholder: '订单号或调用单号', width: 190 },
          ]}
          matchFilter={(r, f) => {
            if (f.phone && !r.user_id.includes(f.phone)) return false;
            if (f.tx_type && r.tx_type !== f.tx_type) return false;
            if (f.ref_id && !(r.ref_id || '').toLowerCase().includes(f.ref_id.toLowerCase())) return false;
            return true;
          }}
          columns={[
            { title: '流水号', dataIndex: 'id', width: 88, render: (id: number) => `#${id}` },
            {
              title: '发生时间',
              dataIndex: 'created_at',
              width: 176,
              render: (v?: string) => <span className="tabular-nums">{formatBeijingDateTime(v)}</span>,
            },
            { title: '手机号', dataIndex: 'user_id', render: (v: string) => <span className="tabular-nums">{v}</span> },
            {
              title: '流水类型',
              dataIndex: 'tx_type',
              render: (v: string) => {
                const meta = LEDGER_TX_META[v];
                return <Tag color={meta?.color || 'default'}>{meta?.label || v}</Tag>;
              },
            },
            {
              title: '变动前余额 (¥)',
              key: 'before',
              align: 'right',
              render: (_, r) => {
                const before =
                  r.balance_before_yuan !== undefined
                    ? toDecimal(r.balance_before_yuan)
                    : toDecimal(r.balance_after_yuan).sub(toDecimal(r.delta_yuan));
                return <span className="tabular-nums">{formatYuan(before, { minDecimals: 2, maxDecimals: 6 })}</span>;
              },
            },
            {
              title: '变动金额 (¥)',
              dataIndex: 'delta_yuan',
              align: 'right',
              render: (d: string) => {
                const decVal = toDecimal(d);
                return (
                  <span
                    className="tabular-nums"
                    style={{
                      color: decVal.gt(0)
                        ? 'var(--ant-color-success)'
                        : decVal.lt(0)
                          ? 'var(--ant-color-error)'
                          : undefined,
                      fontWeight: 600,
                    }}
                  >
                    {formatSignedYuan(decVal, 6)}
                  </span>
                );
              },
            },
            {
              title: '变动后余额 (¥)',
              dataIndex: 'balance_after_yuan',
              align: 'right',
              render: (v: string) => (
                <span className="tabular-nums" style={{ fontWeight: 500 }}>
                  {formatYuan(v, { minDecimals: 2, maxDecimals: 6 })}
                </span>
              ),
            },
            {
              title: '关联单号',
              dataIndex: 'ref_id',
              render: (v: string) => (v ? <code>{v.length > 20 ? `${v.slice(0, 20)}…` : v}</code> : '-'),
            },
            { title: '账单摘要', dataIndex: 'remark', ellipsis: true },
            {
              title: '操作',
              key: 'actions',
              fixed: 'right',
              render: (_, r) => (
                <Button size="small" icon={<EyeOutlined />} onClick={() => setViewTarget({ kind: 'ledger', data: r })}>
                  查看
                </Button>
              ),
            },
          ]}
        />
      )}

      {/* 统一规范：新建与编辑套餐使用居中弹窗 Modal */}
      <Modal
        centered
        width={760}
        title={editingPlan ? `编辑套餐 · ${editingPlan.name}` : t('billing.createPlan')}
        open={planModalOpen}
        onCancel={() => {
          setPlanModalOpen(false);
          setEditingPlan(null);
        }}
        onOk={savePlanModal}
        okText="保存套餐"
        styles={{ body: { maxHeight: '72vh', overflowY: 'auto', paddingRight: 6 } }}
      >
        <Form form={planForm} layout="vertical" initialValues={DEFAULT_NEW_PLAN_VALUES}>
          <div className="pm-form-section-title is-first">基础信息与定价</div>
          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="code" label={t('billing.colCode')} rules={[{ required: true }]}>
                <Input placeholder="pro_semi_annual" disabled={Boolean(editingPlan)} />
              </Form.Item>
            </Col>
            <Col span={16}>
              <Form.Item name="name" label={t('billing.colName')} rules={[{ required: true }]}>
                <Input placeholder="套餐展示名称" />
              </Form.Item>
            </Col>
          </Row>

          <Form.Item name="description" label="套餐简介">
            <Input placeholder="例如：30 天会员权益 + ¥10.00 算力额度" />
          </Form.Item>

          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="tierLevel" label={t('billing.colTier')} rules={[{ required: true }]}>
                <InputNumber min={0} max={100} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="durationUnit" label="有效期类型" rules={[{ required: true }]}>
                <Select
                  options={[
                    { value: 'hour', label: '小时体验 (hour)' },
                    { value: 'day', label: '天周期 (day)' },
                    { value: 'lifetime', label: '永久权益 (lifetime)' },
                  ]}
                />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="durationValue" label="有效时长">
                <InputNumber
                  min={0}
                  max={3650}
                  disabled={watchedDurationUnit === 'lifetime'}
                  style={{ width: '100%' }}
                />
              </Form.Item>
            </Col>
          </Row>

          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="priceYuan" label="日常售价" rules={[{ required: true }]}>
                <InputNumber min={0} precision={2} addonBefore="¥" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="promoPriceYuan" label="早鸟特惠价">
                <InputNumber min={0} precision={2} addonBefore="¥" placeholder="留空无早鸟" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="promoLimit" label="早鸟限量席位">
                <InputNumber min={0} max={100000} addonAfter="席" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>

          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="isPurchasable" label="客户端公开售卖" valuePropName="checked">
                <Switch checkedChildren="公开" unCheckedChildren="隐藏" />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="isActive" label="套餐启用状态" valuePropName="checked">
                <Switch
                  disabled={editingPlan?.code === 'free'}
                  checkedChildren="启用"
                  unCheckedChildren="停用"
                />
              </Form.Item>
            </Col>
          </Row>

          <div className="pm-form-section-title">单钱包有限额度发放规则 · 到账不过期</div>
          <Row gutter={12}>
            <Col span={8}>
              <Form.Item
                name="initialGrantYuan"
                label="开卡首赠算力额度"
                extra={
                  clientDisplayMode === 'credits'
                    ? `客户端显示：${yuanToDisplayCreditsText(watchedInitialGrantYuan ?? 0, creditsPerYuan)} 积分`
                    : undefined
                }
              >
                <InputNumber min={0} precision={2} addonBefore="¥" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item
                name="cycleGrantYuan"
                label="每 30 天发放额度"
                extra={
                  clientDisplayMode === 'credits'
                    ? `客户端显示：${yuanToDisplayCreditsText(watchedCycleGrantYuan ?? 0, creditsPerYuan)} 积分/期`
                    : undefined
                }
              >
                <InputNumber min={0} precision={2} addonBefore="¥" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="grantCyclesLimit" label="发放期数上限" rules={[{ required: true }]}>
                <InputNumber min={0} max={60} addonAfter="期" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>

          <div className="pm-form-section-title">软件会员权益与配额</div>
          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="modelDiscountRate" label="官方算力折扣率" rules={[{ required: true }]}>
                <Select
                  options={[
                    { value: '1.00', label: '1.00（标准原价）' },
                    { value: '0.95', label: '0.95（95 折）' },
                    { value: '0.90', label: '0.90（9 折）' },
                    { value: '0.85', label: '0.85（85 折）' },
                    { value: '0.80', label: '0.80（8 折）' },
                    { value: '0.75', label: '0.75（75 折）' },
                  ]}
                />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="maxDevices" label="绑定设备上限">
                <InputNumber min={1} max={20} addonAfter="台" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="maxRebinds" label="周期自助换绑">
                <InputNumber min={0} max={20} addonAfter="次" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>

          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="maxConcurrency" label="最大并发任务">
                <InputNumber min={1} max={32} addonAfter="路" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="cloudSyncMb" label="云同步空间">
                <InputNumber min={32} max={20480} addonAfter="MB" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="maxPublishPerPlatform" label="单平台账号上限">
                <InputNumber min={1} max={50} addonAfter="个" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>

          <Row gutter={12}>
            <Col span={6}>
              <Form.Item name="byokEnabled" label="自有 BYOK 渠道" valuePropName="checked">
                <Switch checkedChildren="解锁" unCheckedChildren="锁定" />
              </Form.Item>
            </Col>
            <Col span={6}>
              <Form.Item name="mcpEnabled" label="本机 MCP 接入" valuePropName="checked">
                <Switch checkedChildren="解锁" unCheckedChildren="锁定" />
              </Form.Item>
            </Col>
            <Col span={6}>
              <Form.Item name="cliEnabled" label="原生 halo CLI" valuePropName="checked">
                <Switch checkedChildren="解锁" unCheckedChildren="锁定" />
              </Form.Item>
            </Col>
            <Col span={6}>
              <Form.Item name="watermarkFree" label="免品牌水印导出" valuePropName="checked">
                <Switch checkedChildren="免水印" unCheckedChildren="含角标" />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>

      {/* 新建与编辑充值套餐弹窗 */}
      <Modal
        centered
        width={560}
        title={editingPack ? `编辑充值套餐 · ${editingPack.name}` : '新建充值套餐'}
        okText={editingPack ? '保存充值包' : '创建充值包'}
        open={packModalOpen}
        onCancel={() => {
          setPackModalOpen(false);
          setEditingPack(null);
        }}
        onOk={async () => {
          if (!token) return;
          const vals = await packForm.validateFields();
          const pack: CreditPackDTO = {
            ...(editingPack ?? {}),
            code: String(vals.code).trim(),
            name: String(vals.name).trim(),
            amount_yuan: toFixedDecimalString(vals.amountYuan, 2),
            bonus_yuan: toFixedDecimalString(vals.bonusYuan ?? 0, 2),
            price_yuan: toFixedDecimalString(vals.priceYuan, 2),
            min_tier_level: Number(vals.minTierLevel ?? 0),
            is_active: vals.isActive !== false,
          };
          try {
            await adminRequest('/admin/api/v1/credit-packs', { method: 'POST', token, body: pack });
            setPackModalOpen(false);
            setEditingPack(null);
            void message.success(editingPack ? '充值套餐配置已更新' : '充值套餐已创建');
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '保存充值套餐失败');
            throw err;
          }
        }}
      >
        <Form
          form={packForm}
          layout="vertical"
          initialValues={{ amountYuan: 30, bonusYuan: 3, priceYuan: 79, minTierLevel: 0, isActive: true }}
        >
          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="code" label="充值包编码" rules={[{ required: true }]}>
                <Input placeholder="pack_3000" disabled={Boolean(editingPack)} />
              </Form.Item>
            </Col>
            <Col span={16}>
              <Form.Item name="name" label="充值包名称" rules={[{ required: true }]}>
                <Input placeholder="进阶算力充值包" />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="priceYuan" label="销售价格" rules={[{ required: true }]}>
                <InputNumber min={0.01} precision={2} addonBefore="¥" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="amountYuan" label="到账基础额度" rules={[{ required: true }]}>
                <InputNumber min={0.01} precision={2} addonBefore="¥" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="bonusYuan" label="加赠算力额度">
                <InputNumber min={0} precision={2} addonBefore="¥" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="minTierLevel" label="会员门槛">
                <InputNumber min={0} max={99} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="isActive" label="上架状态" valuePropName="checked">
                <Switch checkedChildren="已上架" unCheckedChildren="已下架" />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>

      {/* 批量生成兑换卡密弹窗 */}
      <Modal
        centered
        width={540}
        title="批量生成兑换卡密"
        okText="生成卡密"
        open={redeemModalOpen}
        onCancel={() => setRedeemModalOpen(false)}
        onOk={async () => {
          if (!token) return;
          const vals = await redeemForm.validateFields();
          try {
            const res = await adminRequest<{ codes: string[] }>('/admin/api/v1/redeem-batches', {
              method: 'POST',
              token,
              body: {
                batch_no: vals.batchNo,
                reward_type: vals.rewardType,
                plan_code: vals.planCode,
                grant_yuan: toFixedDecimalString(vals.grantYuan ?? 0, 2),
                count: Number(vals.count),
              },
            });
            setGeneratedCodes(res.codes ?? []);
            setRedeemModalOpen(false);
            void message.success('卡密批次已生成');
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '生成兑换卡密失败');
            throw err;
          }
        }}
      >
        <Form
          form={redeemForm}
          layout="vertical"
          initialValues={{ batchNo: 'LAUNCH2026', rewardType: 'balance', planCode: 'monthly', grantYuan: 10, count: 5 }}
        >
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item name="batchNo" label="批次号" rules={[{ required: true }]}>
                <Input />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="rewardType" label="奖励类型" rules={[{ required: true }]}>
                <Select
                  options={[
                    { value: 'balance', label: '充值算力余额（不过期）' },
                    { value: 'plan', label: '兑换会员套餐' },
                  ]}
                />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={12}>
            <Col span={12}>
              {watchedRewardType === 'plan' ? (
                <Form.Item name="planCode" label="兑换会员套餐" rules={[{ required: true }]}>
                  <Select
                    showSearch
                    options={
                      planOptions.length > 0
                        ? planOptions
                            .filter((p) => p.code !== 'free')
                            .map((p) => ({ value: p.code, label: `${p.name} (${p.code})` }))
                        : [
                            { value: 'trial_26h', label: '新客 26 小时体验卡 (trial_26h)' },
                            { value: 'monthly', label: 'Pro 月付版 (monthly)' },
                            { value: 'quarterly', label: 'Pro 季付版 (quarterly)' },
                            { value: 'yearly', label: 'Studio 年付版 (yearly)' },
                            { value: 'lifetime', label: '永久权益授权版 (lifetime)' },
                          ]
                    }
                  />
                </Form.Item>
              ) : (
                <Form.Item name="grantYuan" label="赠送算力额度" rules={[{ required: true }]}>
                  <InputNumber min={0.01} precision={2} addonBefore="¥" style={{ width: '100%' }} />
                </Form.Item>
              )}
            </Col>
            <Col span={12}>
              <Form.Item name="count" label="生成张数" rules={[{ required: true }]}>
                <InputNumber min={1} max={200} addonAfter="张" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>

      {/* 统一规范：查看详情一律使用右侧侧边栏 DetailDrawer */}
      <DetailDrawer
        open={Boolean(viewTarget)}
        onClose={() => setViewTarget(null)}
        title={
          viewTarget?.kind === 'plan'
            ? `套餐详情 · ${viewTarget.data.name}`
            : viewTarget?.kind === 'pack'
              ? `充值套餐详情 · ${viewTarget.data.name}`
              : viewTarget?.kind === 'sub'
                ? `订阅记录详情 · ${viewTarget.data.user_id}`
                : viewTarget?.kind === 'order'
                  ? `订单详情 · ${viewTarget.data.order_no}`
                  : viewTarget?.kind === 'redeem'
                    ? `兑换卡密批次 · ${viewTarget.data.batch_no}`
                    : viewTarget?.kind === 'ledger'
                      ? `资金账本流水 #${viewTarget.data.id}`
                      : '详情'
        }
        onEdit={
          viewTarget?.kind === 'plan'
            ? () => openEditPlan(viewTarget.data)
            : viewTarget?.kind === 'pack'
              ? () => openEditPack(viewTarget.data)
              : undefined
        }
        sections={
          viewTarget?.kind === 'plan'
            ? [
                {
                  key: 'base',
                  title: '基础与定价',
                  items: [
                    { key: 'code', label: '套餐编码', children: <code>{viewTarget.data.code}</code> },
                    { key: 'name', label: '套餐名称', children: viewTarget.data.name },
                    { key: 'desc', label: '套餐简介', children: viewTarget.data.description || '-' },
                    { key: 'tier', label: '会员等级', children: viewTarget.data.tier_level },
                    {
                      key: 'dur',
                      label: '有效期',
                      children:
                        viewTarget.data.duration_unit === 'lifetime'
                          ? '终身有效 (lifetime)'
                          : `${viewTarget.data.duration_value} ${viewTarget.data.duration_unit}`,
                    },
                    { key: 'price', label: '日常售价', children: formatYuan(viewTarget.data.price_yuan) },
                    {
                      key: 'promo',
                      label: '早鸟特惠',
                      children:
                        viewTarget.data.promo_price_yuan && (viewTarget.data.promo_limit ?? 0) > 0
                          ? `${formatYuan(viewTarget.data.promo_price_yuan)}（已售 ${viewTarget.data.promo_sold ?? 0} / ${viewTarget.data.promo_limit} 席）`
                          : '未开启',
                    },
                    {
                      key: 'grant',
                      label: '单钱包赠额规则',
                      children: `首赠 ${formatYuan(viewTarget.data.initial_grant_yuan)} + 每 30 天 ${formatYuan(viewTarget.data.cycle_grant_yuan)} × ${viewTarget.data.grant_cycles_limit} 期（到账不过期）`,
                    },
                  ],
                },
                {
                  key: 'ent',
                  title: '软件会员权益矩阵',
                  column: 2,
                  items: [
                    {
                      key: 'discount',
                      label: '算力折扣率',
                      children: viewTarget.data.entitlements?.model_discount_rate || '1.00',
                    },
                    {
                      key: 'devices',
                      label: '设备与换绑',
                      children: `${viewTarget.data.entitlements?.max_devices ?? 1} 台 / ${viewTarget.data.entitlements?.max_device_rebinds ?? 0} 次`,
                    },
                    {
                      key: 'byok',
                      label: '自有 BYOK',
                      children: viewTarget.data.entitlements?.byok_enabled ? '已解锁' : '未解锁',
                    },
                    {
                      key: 'mcp',
                      label: 'MCP & CLI',
                      children: viewTarget.data.entitlements?.mcp_enabled ? '已解锁' : '未解锁',
                    },
                    {
                      key: 'wm',
                      label: '导出免水印',
                      children: viewTarget.data.entitlements?.watermark_free ? '免品牌水印' : '含角标',
                    },
                    {
                      key: 'cloud',
                      label: '云同步与并发',
                      children: `${viewTarget.data.entitlements?.cloud_sync_mb ?? 128} MB / ${viewTarget.data.entitlements?.max_concurrency ?? 1} 路`,
                    },
                  ],
                },
              ]
            : viewTarget?.kind === 'pack'
              ? [
                  {
                    key: 'pack',
                    title: '充值套餐信息',
                    items: [
                      { key: 'code', label: '编码', children: <code>{viewTarget.data.code}</code> },
                      { key: 'name', label: '名称', children: viewTarget.data.name },
                      { key: 'price', label: '销售价格', children: formatYuan(viewTarget.data.price_yuan) },
                      { key: 'amt', label: '基础到账额度', children: formatYuan(viewTarget.data.amount_yuan) },
                      { key: 'bonus', label: '活动加赠额度', children: formatYuan(viewTarget.data.bonus_yuan) },
                      {
                        key: 'total',
                        label: '合计入账',
                        children: formatYuan(
                          toDecimal(viewTarget.data.amount_yuan).add(toDecimal(viewTarget.data.bonus_yuan)),
                        ),
                      },
                      {
                        key: 'tier',
                        label: '购买门槛',
                        children:
                          viewTarget.data.min_tier_level > 0
                            ? `会员等级 ≥ ${viewTarget.data.min_tier_level}`
                            : '全员可购',
                      },
                    ],
                  },
                ]
              : viewTarget?.kind === 'sub'
                ? [
                    {
                      key: 'sub',
                      title: '用户订阅详情',
                      items: [
                        { key: 'id', label: '订阅 ID', children: <code>{viewTarget.data.id}</code> },
                        { key: 'user', label: '用户手机号', children: viewTarget.data.user_id },
                        { key: 'plan', label: '套餐编码', children: <Tag>{viewTarget.data.plan_code}</Tag> },
                        { key: 'status', label: '当前状态', children: viewTarget.data.status },
                        {
                          key: 'paid',
                          label: '实付金额',
                          children: formatYuan(viewTarget.data.paid_amount_yuan ?? '0'),
                        },
                        {
                          key: 'cycles',
                          label: '有限期发放进度',
                          children: `${viewTarget.data.granted_cycles} / ${viewTarget.data.max_grant_cycles} 期`,
                        },
                        {
                          key: 'granted',
                          label: '累计发放额度',
                          children: formatYuan(viewTarget.data.total_granted_yuan ?? '0'),
                        },
                        {
                          key: 'exp',
                          label: '到期时间',
                          children: viewTarget.data.expires_at
                            ? formatBeijingDateTime(viewTarget.data.expires_at)
                            : '终身有效（不过期）',
                        },
                      ],
                    },
                  ]
                : viewTarget?.kind === 'order'
                  ? [
                      {
                        key: 'order',
                        title: '支付订单明细',
                        items: [
                          { key: 'no', label: '订单号', children: <code>{viewTarget.data.order_no}</code> },
                          { key: 'user', label: '用户手机号', children: viewTarget.data.user_id },
                          { key: 'type', label: '订单类型', children: viewTarget.data.order_type },
                          { key: 'target', label: '购买目标', children: <code>{viewTarget.data.target_id}</code> },
                          {
                            key: 'orig',
                            label: '订单原价',
                            children: formatYuan(viewTarget.data.original_yuan ?? viewTarget.data.payable_yuan),
                          },
                          {
                            key: 'disc',
                            label: '升级折抵金额',
                            children: formatYuan(viewTarget.data.discount_yuan ?? '0'),
                          },
                          { key: 'pay', label: '实付金额', children: formatYuan(viewTarget.data.payable_yuan) },
                          { key: 'status', label: '支付状态', children: viewTarget.data.status },
                          {
                            key: 'created',
                            label: '创建时间',
                            children: formatBeijingDateTime(viewTarget.data.created_at),
                          },
                          ...(viewTarget.data.paid_at
                            ? [
                                {
                                  key: 'paid_at',
                                  label: '支付时间',
                                  children: formatBeijingDateTime(viewTarget.data.paid_at),
                                },
                              ]
                            : []),
                        ],
                      },
                    ]
                  : viewTarget?.kind === 'redeem'
                    ? [
                        {
                          key: 'redeem',
                          title: '兑换卡密信息',
                          items: [
                            { key: 'id', label: '卡密 ID', children: <code>{viewTarget.data.id}</code> },
                            { key: 'batch', label: '批次号', children: viewTarget.data.batch_no },
                            { key: 'type', label: '奖励类型', children: viewTarget.data.reward_type },
                            {
                              key: 'val',
                              label: '兑换内容',
                              children:
                                viewTarget.data.reward_type === 'plan'
                                  ? `会员套餐 ${viewTarget.data.plan_code}`
                                  : `算力余额 ${formatYuan(viewTarget.data.grant_yuan)}`,
                            },
                            {
                              key: 'used',
                              label: '核销进度',
                              children: `${viewTarget.data.used_count} / ${viewTarget.data.max_uses}`,
                            },
                          ],
                        },
                      ]
                    : viewTarget?.kind === 'ledger'
                      ? [
                          {
                            key: 'ledger',
                            title: '流水账单明细',
                            items: [
                              { key: 'id', label: '流水号', children: `#${viewTarget.data.id}` },
                              {
                                key: 'time',
                                label: '发生时间',
                                children: formatBeijingDateTime(viewTarget.data.created_at),
                              },
                              { key: 'user', label: '用户手机号', children: viewTarget.data.user_id },
                              {
                                key: 'tx',
                                label: '流水类型',
                                children: (
                                  <Tag color={LEDGER_TX_META[viewTarget.data.tx_type]?.color || 'default'}>
                                    {`${LEDGER_TX_META[viewTarget.data.tx_type]?.label || viewTarget.data.tx_type} (${viewTarget.data.tx_type})`}
                                  </Tag>
                                ),
                              },
                              {
                                key: 'before',
                                label: '变动前可用余额 (¥)',
                                children: formatYuan(
                                  viewTarget.data.balance_before_yuan !== undefined
                                    ? viewTarget.data.balance_before_yuan
                                    : toDecimal(viewTarget.data.balance_after_yuan).sub(
                                        toDecimal(viewTarget.data.delta_yuan),
                                      ),
                                  { minDecimals: 2, maxDecimals: 6 },
                                ),
                              },
                              {
                                key: 'delta',
                                label: '本次变动金额 (¥)',
                                children: <strong>{formatSignedYuan(viewTarget.data.delta_yuan, 6)}</strong>,
                              },
                              {
                                key: 'after',
                                label: '变动后可用余额 (¥)',
                                children: formatYuan(viewTarget.data.balance_after_yuan, {
                                  minDecimals: 2,
                                  maxDecimals: 6,
                                }),
                              },
                              {
                                key: 'ref_type',
                                label: '关联业务类型',
                                children: viewTarget.data.ref_type || '-',
                              },
                              { key: 'ref', label: '关联业务单号', children: <code>{viewTarget.data.ref_id}</code> },
                              {
                                key: 'idem',
                                label: '账本幂等键',
                                children: <code>{viewTarget.data.idempotency_key || '-'}</code>,
                              },
                              { key: 'remark', label: '账单摘要', children: viewTarget.data.remark || '-' },
                            ],
                          },
                        ]
                      : []
        }
      />
    </div>
  );
}
