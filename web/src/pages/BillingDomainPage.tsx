import {
  Alert,
  Button,
  Card,
  Drawer,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  message,
} from 'antd';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { useUrlTableState } from '../hooks/useUrlTableState';
import { useAdminStore } from '../stores/useAdminStore';

interface PlanDTO {
  code: string;
  name: string;
  tier_level: number;
  duration_unit: 'hour' | 'day' | 'lifetime';
  duration_value: number;
  price_fen: number;
  promo_price_fen?: number | null;
  promo_limit?: number;
  promo_sold?: number;
  initial_grant_credits: number;
  cycle_grant_credits: number;
  grant_cycles_limit: number;
  is_purchasable: boolean;
  entitlements?: { max_devices?: number; max_device_rebinds?: number };
}

interface CreditPackDTO {
  code: string;
  name: string;
  credits: number;
  bonus_credits: number;
  price_fen: number;
  min_tier_level: number;
  is_active: boolean;
}

interface SubscriptionDTO {
  id: string;
  user_id: string;
  plan_code: string;
  tier_level: number;
  status: string;
  granted_cycles: number;
  max_grant_cycles: number;
  expires_at: string | null;
}

interface OrderDTO {
  order_no: string;
  user_id: string;
  order_type: string;
  target_id: string;
  payable_fen: number;
  status: string;
  created_at: string;
}

interface RedeemCodeDTO {
  id: string;
  batch_no: string;
  reward_type: string;
  plan_code?: string;
  grant_credits: number;
  used_count: number;
  max_uses: number;
}

interface LedgerDTO {
  id: number;
  user_id: string;
  tx_type: string;
  bucket: string;
  delta: number;
  balance_after: number;
  ref_id: string;
  remark: string;
}

const defaultPlans: PlanDTO[] = [
  { code: 'trial_26h', name: '新客 26 小时体验卡', tier_level: 10, duration_unit: 'hour', duration_value: 26, price_fen: 0, initial_grant_credits: 200, cycle_grant_credits: 0, grant_cycles_limit: 0, is_purchasable: false, entitlements: { max_devices: 1, max_device_rebinds: 0 } },
  { code: 'monthly', name: 'Pro 月付版', tier_level: 20, duration_unit: 'day', duration_value: 30, price_fen: 4900, initial_grant_credits: 0, cycle_grant_credits: 1000, grant_cycles_limit: 1, is_purchasable: true, entitlements: { max_devices: 1, max_device_rebinds: 1 } },
  { code: 'quarterly', name: 'Pro 季付版', tier_level: 30, duration_unit: 'day', duration_value: 90, price_fen: 12900, initial_grant_credits: 0, cycle_grant_credits: 1500, grant_cycles_limit: 3, is_purchasable: true, entitlements: { max_devices: 2, max_device_rebinds: 2 } },
  { code: 'yearly', name: 'Studio 年付版', tier_level: 40, duration_unit: 'day', duration_value: 365, price_fen: 49900, initial_grant_credits: 0, cycle_grant_credits: 2500, grant_cycles_limit: 12, is_purchasable: true, entitlements: { max_devices: 2, max_device_rebinds: 3 } },
  { code: 'lifetime', name: '永久权益授权版', tier_level: 99, duration_unit: 'lifetime', duration_value: 0, price_fen: 128800, promo_price_fen: 88800, promo_limit: 10, promo_sold: 3, initial_grant_credits: 5000, cycle_grant_credits: 0, grant_cycles_limit: 0, is_purchasable: true, entitlements: { max_devices: 3, max_device_rebinds: 3 } },
];

const defaultPacks: CreditPackDTO[] = [
  { code: 'pack_1000', name: '1,000 算力积分包', credits: 1000, bonus_credits: 0, price_fen: 2900, min_tier_level: 0, is_active: true },
  { code: 'pack_5000', name: '5,000 算力积分包', credits: 5000, bonus_credits: 500, price_fen: 12900, min_tier_level: 0, is_active: true },
  { code: 'pack_20000_vip', name: '20,000 会员专享巨量包', credits: 20000, bonus_credits: 3000, price_fen: 45900, min_tier_level: 20, is_active: true },
];

export function BillingDomainPage() {
  const { t } = useTranslation();
  const location = useLocation();
  const token = useAdminStore((s) => s.token);
  const { page, pageSize, updateQuery } = useUrlTableState(20);

  const subView = location.pathname.split('/')[2] || 'plans';

  const [plans, setPlans] = useState<PlanDTO[]>(defaultPlans);
  const [packs, setPacks] = useState<CreditPackDTO[]>(defaultPacks);
  const [subs, setSubs] = useState<SubscriptionDTO[]>([
    { id: 'sub_init_01', user_id: '13800138000', plan_code: 'lifetime', tier_level: 99, status: 'active', granted_cycles: 0, max_grant_cycles: 0, expires_at: null },
  ]);
  const [orders, setOrders] = useState<OrderDTO[]>([
    { order_no: 'HC202612070001', user_id: '13800138000', order_type: 'subscription', target_id: 'lifetime', payable_fen: 88800, status: 'paid', created_at: '2026-12-07T08:00:00Z' },
  ]);
  const [redeems, setRedeems] = useState<RedeemCodeDTO[]>([]);
  const [generatedCodes, setGeneratedCodes] = useState<string[]>([]);
  const [ledger, setLedger] = useState<LedgerDTO[]>([
    { id: 1, user_id: '13800138000', tx_type: 'GRANT', bucket: 'grant', delta: 5000, balance_after: 5000, ref_id: 'sub_init_01', remark: '永久授权开卡有限赠分' },
  ]);

  const [planDrawerOpen, setPlanDrawerOpen] = useState(false);
  const [packModalOpen, setPackModalOpen] = useState(false);
  const [redeemModalOpen, setRedeemModalOpen] = useState(false);
  const [planForm] = Form.useForm();
  const [packForm] = Form.useForm();
  const [redeemForm] = Form.useForm();

  useEffect(() => {
    if (!token) return;
    const ac = new AbortController();
    const qs = `?page=${page}&page_size=${pageSize}`;
    if (subView === 'plans') {
      void adminRequest<PagePayload<PlanDTO>>(`/admin/api/v1/plans${qs}`, { token, signal: ac.signal })
        .then((res) => setPlans(res.list))
        .catch(() => {});
    } else if (subView === 'packs') {
      void adminRequest<PagePayload<CreditPackDTO>>(`/admin/api/v1/credit-packs${qs}`, { token, signal: ac.signal })
        .then((res) => setPacks(res.list))
        .catch(() => {});
    } else if (subView === 'subscriptions') {
      void adminRequest<PagePayload<SubscriptionDTO>>(`/admin/api/v1/subscriptions${qs}`, { token, signal: ac.signal })
        .then((res) => setSubs(res.list))
        .catch(() => {});
    } else if (subView === 'orders') {
      void adminRequest<PagePayload<OrderDTO>>(`/admin/api/v1/orders${qs}`, { token, signal: ac.signal })
        .then((res) => setOrders(res.list))
        .catch(() => {});
    } else if (subView === 'redeems') {
      void adminRequest<PagePayload<RedeemCodeDTO>>(`/admin/api/v1/redeem-codes${qs}`, { token, signal: ac.signal })
        .then((res) => setRedeems(res.list))
        .catch(() => {});
    } else if (subView === 'ledger') {
      void adminRequest<PagePayload<LedgerDTO>>(`/admin/api/v1/ledger${qs}`, { token, signal: ac.signal })
        .then((res) => setLedger(res.list))
        .catch(() => {});
    }
    return () => ac.abort();
  }, [token, subView, page, pageSize]);

  return (
    <div className="halo-admin-page">
      <Alert type="info" showIcon message={t('billing.finiteGrantNote')} style={{ marginBottom: 16 }} />

      {subView === 'plans' ? (
        <Card
          title={`${t('menu.billing')} · ${t('menu.billingPlans')}`}
          extra={
            <Button type="primary" onClick={() => setPlanDrawerOpen(true)}>
              {t('billing.createPlan')}
            </Button>
          }
        >
          <Table
            rowKey="code"
            dataSource={plans}
            scroll={{ x: 'max-content' }}
            pagination={{ current: page, pageSize, total: plans.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: t('billing.colCode'), dataIndex: 'code' },
              { title: t('billing.colName'), dataIndex: 'name' },
              { title: t('billing.colTier'), dataIndex: 'tier_level', align: 'right' },
              {
                title: t('billing.colDuration'),
                render: (_, r) =>
                  r.duration_unit === 'lifetime' ? (
                    <Tag color="gold">{t('billing.lifetimeLabel')}</Tag>
                  ) : (
                    <Tag>{`${r.duration_value} ${r.duration_unit}`}</Tag>
                  ),
              },
              {
                title: t('billing.colPrice'),
                render: (_, r) =>
                  r.promo_price_fen
                    ? `早鸟 ¥${(r.promo_price_fen / 100).toFixed(0)} (${r.promo_sold ?? 0}/${r.promo_limit ?? 0}) / 原价 ¥${(r.price_fen / 100).toFixed(0)}`
                    : `¥${(r.price_fen / 100).toFixed(0)}`,
              },
              {
                title: t('billing.colGrantRule'),
                render: (_, r) => `首赠 ${r.initial_grant_credits} + 每30天 ${r.cycle_grant_credits} × ${r.grant_cycles_limit} 期`,
              },
              {
                title: t('billing.colDevices'),
                render: (_, r) => `${r.entitlements?.max_devices ?? 1} 台 / ${r.entitlements?.max_device_rebinds ?? 0} 次换绑`,
              },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'packs' ? (
        <Card
          title={`${t('menu.billing')} · ${t('menu.billingPacks')}`}
          extra={
            <Button type="primary" onClick={() => setPackModalOpen(true)}>
              新建积分加油包
            </Button>
          }
        >
          <Table
            rowKey="code"
            dataSource={packs}
            pagination={{ current: page, pageSize, total: packs.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '编码', dataIndex: 'code' },
              { title: '加油包名称', dataIndex: 'name' },
              { title: '基础积分', dataIndex: 'credits', align: 'right' },
              { title: '赠送积分', dataIndex: 'bonus_credits', align: 'right' },
              { title: '售价', dataIndex: 'price_fen', align: 'right', render: (fen: number) => `¥${(fen / 100).toFixed(2)}` },
              {
                title: '会员门槛',
                dataIndex: 'min_tier_level',
                render: (lv: number) => (lv > 0 ? <Tag color="gold">等级 &gt;= {lv}</Tag> : <Tag color="green">全员可购（含永久版）</Tag>),
              },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'subscriptions' ? (
        <Card title={`${t('menu.billing')} · ${t('menu.billingSubscriptions')}`}>
          <Table
            rowKey="id"
            dataSource={subs}
            pagination={{ current: page, pageSize, total: subs.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '用户手机号（PK）', dataIndex: 'user_id' },
              { title: '套餐编码', dataIndex: 'plan_code', render: (v: string) => <Tag color={v === 'lifetime' ? 'gold' : 'blue'}>{v}</Tag> },
              { title: '状态', dataIndex: 'status', render: (s: string) => <Tag color={s === 'active' ? 'green' : 'default'}>{s}</Tag> },
              {
                title: '已发期数 / 有限总期数',
                render: (_, r) => `${r.granted_cycles} / ${r.max_grant_cycles} 期`,
              },
              {
                title: '软件权益到期时间',
                dataIndex: 'expires_at',
                render: (exp: string | null) => (exp ? exp : <Tag color="gold">永久有效 (NULL)</Tag>),
              },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'orders' ? (
        <Card title={`${t('menu.billing')} · ${t('menu.billingOrders')}`}>
          <Table
            rowKey="order_no"
            dataSource={orders}
            pagination={{ current: page, pageSize, total: orders.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '订单号', dataIndex: 'order_no' },
              { title: '用户手机号（PK）', dataIndex: 'user_id' },
              { title: '类型', dataIndex: 'order_type' },
              { title: '标的', dataIndex: 'target_id' },
              { title: '实付金额', dataIndex: 'payable_fen', align: 'right', render: (v: number) => `¥${(v / 100).toFixed(2)}` },
              { title: '状态', dataIndex: 'status', render: (s: string) => <Tag color={s === 'paid' ? 'green' : s === 'refunded' ? 'red' : 'orange'}>{s}</Tag> },
              {
                title: '操作',
                render: (_, r) =>
                  r.status === 'paid' ? (
                    <Button
                      size="small"
                      danger
                      onClick={async () => {
                        if (token) {
                          await adminRequest(`/admin/api/v1/orders/${r.order_no}/refund`, {
                            method: 'POST',
                            token,
                            body: { reason: '后台人工退款并倒扣积分' },
                          });
                        }
                        setOrders((prev) => prev.map((o) => (o.order_no === r.order_no ? { ...o, status: 'refunded' } : o)));
                        void message.success(`已退款订单 ${r.order_no} 并回收对应批次积分`);
                      }}
                    >
                      退款倒扣积分
                    </Button>
                  ) : null,
              },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'redeems' ? (
        <Card
          title={`${t('menu.billing')} · ${t('menu.billingRedeems')}`}
          extra={
            <Button type="primary" onClick={() => setRedeemModalOpen(true)}>
              批量生成兑换卡密
            </Button>
          }
        >
          {generatedCodes.length > 0 ? (
            <Alert
              type="success"
              showIcon
              style={{ marginBottom: 12 }}
              message={`最新生成卡密（仅明文展示一次）：${generatedCodes.join(' , ')}`}
            />
          ) : null}
          <Table
            rowKey="id"
            dataSource={redeems}
            pagination={{ current: page, pageSize, total: redeems.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '批次号', dataIndex: 'batch_no' },
              { title: '奖励类型', dataIndex: 'reward_type' },
              { title: '套餐 / 积分', render: (_, r) => (r.reward_type === 'plan' ? r.plan_code : `${r.grant_credits} 积分`) },
              { title: '核销进度', render: (_, r) => `${r.used_count} / ${r.max_uses}` },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'ledger' ? (
        <Card title={`${t('menu.billing')} · ${t('menu.billingLedger')}`}>
          <Table
            rowKey="id"
            dataSource={ledger}
            pagination={{ current: page, pageSize, total: ledger.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '流水号', dataIndex: 'id' },
              { title: '手机号（PK）', dataIndex: 'user_id' },
              { title: '动作', dataIndex: 'tx_type', render: (v: string) => <Tag>{v}</Tag> },
              { title: '积分桶', dataIndex: 'bucket' },
              { title: '变动积分', dataIndex: 'delta', align: 'right' },
              { title: '变动后可用', dataIndex: 'balance_after', align: 'right' },
              { title: '关联单据', dataIndex: 'ref_id' },
              { title: '备注', dataIndex: 'remark' },
            ]}
          />
        </Card>
      ) : null}

      <Drawer
        title={t('billing.createPlan')}
        width={640}
        open={planDrawerOpen}
        onClose={() => setPlanDrawerOpen(false)}
        extra={
          <Button
            type="primary"
            onClick={async () => {
              const vals = await planForm.validateFields();
              const payload: PlanDTO = {
                code: String(vals.code),
                name: String(vals.name),
                tier_level: Number(vals.tierLevel),
                duration_unit: vals.durationUnit,
                duration_value: vals.durationUnit === 'lifetime' ? 0 : Number(vals.durationValue),
                price_fen: Math.round(Number(vals.priceYuan) * 100),
                initial_grant_credits: Number(vals.initialCredits),
                cycle_grant_credits: Number(vals.cycleCredits),
                grant_cycles_limit: Number(vals.grantCyclesLimit),
                is_purchasable: Boolean(vals.isPurchasable),
                entitlements: { max_devices: Number(vals.maxDevices), max_device_rebinds: Number(vals.maxRebinds) },
              };
              if (token) {
                await adminRequest('/admin/api/v1/plans', { method: 'POST', token, body: { ...payload, is_active: true } });
              }
              setPlans((prev) => [...prev.filter((p) => p.code !== payload.code), payload]);
              setPlanDrawerOpen(false);
              void message.success('套餐配置已保存');
            }}
          >
            保存套餐
          </Button>
        }
      >
        <Form
          form={planForm}
          layout="vertical"
          initialValues={{
            durationUnit: 'day',
            durationValue: 30,
            tierLevel: 25,
            priceYuan: 99,
            initialCredits: 0,
            cycleCredits: 1200,
            grantCyclesLimit: 1,
            maxDevices: 2,
            maxRebinds: 2,
            isPurchasable: true,
          }}
        >
          <Form.Item name="code" label={t('billing.colCode')} rules={[{ required: true }]}>
            <Input placeholder="e.g. pro_semi_annual" />
          </Form.Item>
          <Form.Item name="name" label={t('billing.colName')} rules={[{ required: true }]}>
            <Input placeholder="套餐名称" />
          </Form.Item>
          <Space size="middle" wrap>
            <Form.Item name="tierLevel" label={t('billing.colTier')} rules={[{ required: true }]}>
              <InputNumber min={0} max={100} />
            </Form.Item>
            <Form.Item name="durationUnit" label="有效期单位" rules={[{ required: true }]}>
              <Select
                style={{ width: 170 }}
                options={[
                  { value: 'hour', label: 'Hour (小时)' },
                  { value: 'day', label: 'Day (天)' },
                  { value: 'lifetime', label: 'Lifetime (永久权益)' },
                ]}
              />
            </Form.Item>
            <Form.Item name="durationValue" label="时长数值">
              <InputNumber min={0} max={3650} />
            </Form.Item>
          </Space>
          <Space size="middle" wrap>
            <Form.Item name="priceYuan" label="价格 (¥)" rules={[{ required: true }]}>
              <InputNumber min={0} />
            </Form.Item>
            <Form.Item name="initialCredits" label="首赠有限积分">
              <InputNumber min={0} />
            </Form.Item>
            <Form.Item name="grantCyclesLimit" label="有限赠送期数上限" rules={[{ required: true }]}>
              <InputNumber min={0} max={36} />
            </Form.Item>
            <Form.Item name="cycleCredits" label="每30天发放积分">
              <InputNumber min={0} />
            </Form.Item>
          </Space>
          <Space size="middle">
            <Form.Item name="maxDevices" label="设备绑定上限">
              <InputNumber min={1} max={10} />
            </Form.Item>
            <Form.Item name="maxRebinds" label="自助换绑次数">
              <InputNumber min={0} max={10} />
            </Form.Item>
            <Form.Item name="isPurchasable" label="公开售卖" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Space>
        </Form>
      </Drawer>

      <Modal
        title="新建永久积分加油包"
        open={packModalOpen}
        onCancel={() => setPackModalOpen(false)}
        onOk={async () => {
          const vals = await packForm.validateFields();
          const pack: CreditPackDTO = {
            code: String(vals.code),
            name: String(vals.name),
            credits: Number(vals.credits),
            bonus_credits: Number(vals.bonusCredits),
            price_fen: Math.round(Number(vals.priceYuan) * 100),
            min_tier_level: Number(vals.minTierLevel),
            is_active: true,
          };
          if (token) {
            await adminRequest('/admin/api/v1/credit-packs', { method: 'POST', token, body: pack });
          }
          setPacks((prev) => [...prev.filter((p) => p.code !== pack.code), pack]);
          setPackModalOpen(false);
          void message.success('积分包已保存');
        }}
      >
        <Form form={packForm} layout="vertical" initialValues={{ credits: 3000, bonusCredits: 300, priceYuan: 79, minTierLevel: 0 }}>
          <Form.Item name="code" label="加油包编码" rules={[{ required: true }]}>
            <Input placeholder="pack_3000" />
          </Form.Item>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}>
            <Input placeholder="3,000 算力积分包" />
          </Form.Item>
          <Space wrap>
            <Form.Item name="credits" label="基础积分" rules={[{ required: true }]}>
              <InputNumber min={10} />
            </Form.Item>
            <Form.Item name="bonusCredits" label="加赠积分">
              <InputNumber min={0} />
            </Form.Item>
            <Form.Item name="priceYuan" label="售价 (¥)" rules={[{ required: true }]}>
              <InputNumber min={1} />
            </Form.Item>
            <Form.Item name="minTierLevel" label="最低会员等级门槛">
              <InputNumber min={0} max={99} />
            </Form.Item>
          </Space>
        </Form>
      </Modal>

      <Modal
        title="批量生成兑换卡密"
        open={redeemModalOpen}
        onCancel={() => setRedeemModalOpen(false)}
        onOk={async () => {
          const vals = await redeemForm.validateFields();
          if (token) {
            const res = await adminRequest<{ codes: string[] }>('/admin/api/v1/redeem-batches', {
              method: 'POST',
              token,
              body: {
                batch_no: vals.batchNo,
                reward_type: vals.rewardType,
                plan_code: vals.planCode,
                grant_credits: Number(vals.grantCredits),
                valid_days: Number(vals.validDays),
                count: Number(vals.count),
              },
            });
            setGeneratedCodes(res.codes);
          } else {
            setGeneratedCodes([`HALO-${String(vals.batchNo).toUpperCase()}-DEMO8888`]);
          }
          setRedeemModalOpen(false);
          void message.success('卡密批次已生成');
        }}
      >
        <Form form={redeemForm} layout="vertical" initialValues={{ batchNo: 'LAUNCH2026', rewardType: 'credits', grantCredits: 1000, validDays: 90, count: 5 }}>
          <Form.Item name="batchNo" label="批次号" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="rewardType" label="奖励类型" rules={[{ required: true }]}>
            <Select options={[{ value: 'credits', label: '赠送有限期积分' }, { value: 'plan', label: '兑换会员套餐' }]} />
          </Form.Item>
          <Space wrap>
            <Form.Item name="planCode" label="套餐编码（选套餐时填）">
              <Input placeholder="monthly / lifetime" />
            </Form.Item>
            <Form.Item name="grantCredits" label="赠送积分数">
              <InputNumber min={0} />
            </Form.Item>
            <Form.Item name="validDays" label="有效天数">
              <InputNumber min={1} max={365} />
            </Form.Item>
            <Form.Item name="count" label="生成张数" rules={[{ required: true }]}>
              <InputNumber min={1} max={200} />
            </Form.Item>
          </Space>
        </Form>
      </Modal>
    </div>
  );
}
