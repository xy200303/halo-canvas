import { Button, Card, Form, Input, InputNumber, Modal, Select, Space, Table, Tag, message } from 'antd';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { useUrlTableState } from '../hooks/useUrlTableState';
import { useAdminStore } from '../stores/useAdminStore';

interface ModelCatalogDTO {
  model_key: string;
  display_name: string;
  media_type: string;
  provider_code: string;
  upstream_model_id: string;
  min_tier_level: number;
  pricing_rule: { mode: string; base_credits: number; upstream_cost_fen: number };
  is_active: boolean;
}

interface ProviderAccountDTO {
  id: string;
  provider_code: string;
  name: string;
  base_url: string;
  masked_api_key: string;
  qps_limit: number;
  is_active: boolean;
}

interface GenTaskDTO {
  id: string;
  user_id: string;
  media_type: string;
  model_key: string;
  status: string;
  estimated_credits: number;
  charged_credits: number;
  created_at: string;
}

const defaultModels: ModelCatalogDTO[] = [
  { model_key: 'seedance-1.5-lite', display_name: 'Seedance 1.5 Lite', media_type: 'video', provider_code: 'volc_seedance', upstream_model_id: 'doubao-seedance-1-5-lite', min_tier_level: 0, pricing_rule: { mode: 'matrix', base_credits: 20, upstream_cost_fen: 100 }, is_active: true },
  { model_key: 'seedance-2.0-pro', display_name: 'Seedance 2.0 Pro 影视旗舰', media_type: 'video', provider_code: 'volc_seedance', upstream_model_id: 'doubao-seedance-2-0-pro', min_tier_level: 20, pricing_rule: { mode: 'matrix', base_credits: 45, upstream_cost_fen: 220 }, is_active: true },
  { model_key: 'kling-v2.5-pro', display_name: '可灵 Kling v2.5 Pro', media_type: 'video', provider_code: 'kling_video', upstream_model_id: 'kling-v2-5-pro', min_tier_level: 20, pricing_rule: { mode: 'fixed', base_credits: 60, upstream_cost_fen: 280 }, is_active: true },
  { model_key: 'flux-kontext-pro', display_name: 'Flux Kontext Pro', media_type: 'image', provider_code: 'flux_image', upstream_model_id: 'flux-kontext-pro', min_tier_level: 0, pricing_rule: { mode: 'fixed', base_credits: 8, upstream_cost_fen: 32 }, is_active: true },
  { model_key: 'minimax-speech-2.8', display_name: 'MiniMax Speech 2.8 口播与声音复刻', media_type: 'audio', provider_code: 'minimax_tts', upstream_model_id: 'speech-02-hd', min_tier_level: 0, pricing_rule: { mode: 'fixed', base_credits: 3, upstream_cost_fen: 10 }, is_active: true },
];

const defaultProviders: ProviderAccountDTO[] = [
  { id: 'prov_volc', provider_code: 'volc_seedance', name: '火山方舟官方通道', base_url: 'https://ark.cn-beijing.volces.com/api/v3', masked_api_key: 'sk-s****dmin', qps_limit: 20, is_active: true },
  { id: 'prov_kling', provider_code: 'kling_video', name: '可灵官方商业通道', base_url: 'https://api.klingai.com/v1', masked_api_key: 'sk-s****dmin', qps_limit: 15, is_active: true },
  { id: 'prov_flux', provider_code: 'flux_image', name: 'Flux 图像通道', base_url: 'https://api.bfl.ai/v1', masked_api_key: 'sk-s****dmin', qps_limit: 30, is_active: true },
];

export function ModelsDomainPage() {
  const { t } = useTranslation();
  const location = useLocation();
  const token = useAdminStore((s) => s.token);
  const { page, pageSize, updateQuery } = useUrlTableState(20);
  const subView = location.pathname.split('/')[2] || 'catalog';

  const [models, setModels] = useState<ModelCatalogDTO[]>(defaultModels);
  const [providers, setProviders] = useState<ProviderAccountDTO[]>(defaultProviders);
  const [tasks, setTasks] = useState<GenTaskDTO[]>([]);
  const [modelModalOpen, setModelModalOpen] = useState(false);
  const [provModalOpen, setProvModalOpen] = useState(false);
  const [modelForm] = Form.useForm();
  const [provForm] = Form.useForm();

  useEffect(() => {
    if (!token) return;
    const ac = new AbortController();
    const qs = `?page=${page}&page_size=${pageSize}`;
    if (subView === 'catalog') {
      void adminRequest<PagePayload<ModelCatalogDTO>>(`/admin/api/v1/models${qs}`, { token, signal: ac.signal })
        .then((res) => setModels(res.list))
        .catch(() => {});
    } else if (subView === 'providers') {
      void adminRequest<PagePayload<ProviderAccountDTO>>(`/admin/api/v1/providers${qs}`, { token, signal: ac.signal })
        .then((res) => setProviders(res.list))
        .catch(() => {});
    } else if (subView === 'tasks') {
      void adminRequest<PagePayload<GenTaskDTO>>(`/admin/api/v1/tasks${qs}`, { token, signal: ac.signal })
        .then((res) => setTasks(res.list))
        .catch(() => {});
    }
    return () => ac.abort();
  }, [token, subView, page, pageSize]);

  return (
    <div className="halo-admin-page">
      {subView === 'catalog' ? (
        <Card
          title={`${t('menu.models')} · ${t('menu.modelsCatalog')}`}
          extra={
            <Button type="primary" onClick={() => setModelModalOpen(true)}>
              上架 / 配置官方云模型
            </Button>
          }
        >
          <Table
            rowKey="model_key"
            dataSource={models}
            scroll={{ x: 'max-content' }}
            pagination={{ current: page, pageSize, total: models.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: 'Model Key', dataIndex: 'model_key' },
              { title: '展示名称', dataIndex: 'display_name' },
              { title: '模态', dataIndex: 'media_type', render: (v: string) => <Tag color="purple">{v}</Tag> },
              { title: '通道适配器', dataIndex: 'provider_code' },
              {
                title: '会员门槛',
                dataIndex: 'min_tier_level',
                render: (tier: number) =>
                  tier >= 20 ? <Tag color="gold">👑 VIP &gt;= {tier}</Tag> : <Tag color="green">全员开放</Tag>,
              },
              {
                title: '基准算力扣费',
                render: (_, r) => `${r.pricing_rule.base_credits} ⚡ (${r.pricing_rule.mode})`,
              },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'providers' ? (
        <Card
          title={`${t('menu.models')} · ${t('menu.modelsProviders')}（AES-256-GCM 密文保管）`}
          extra={
            <Button type="primary" onClick={() => setProvModalOpen(true)}>
              新增 / 轮换上游渠道密钥
            </Button>
          }
        >
          <Table
            rowKey="id"
            dataSource={providers}
            pagination={{ current: page, pageSize, total: providers.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '适配器编码', dataIndex: 'provider_code' },
              { title: '渠道名称', dataIndex: 'name' },
              { title: '上游 Base URL', dataIndex: 'base_url' },
              { title: '掩码密钥', dataIndex: 'masked_api_key', render: (v: string) => <code>{v}</code> },
              { title: 'QPS 限流', dataIndex: 'qps_limit', align: 'right' },
            ]}
          />
        </Card>
      ) : null}

      {subView === 'tasks' ? (
        <Card title={`${t('menu.models')} · ${t('menu.modelsTasks')}（GB 45438-2025 溯源与异常退分）`}>
          <Table
            rowKey="id"
            dataSource={tasks}
            pagination={{ current: page, pageSize, total: tasks.length, onChange: (p, ps) => updateQuery({ page: p, pageSize: ps }) }}
            columns={[
              { title: '任务 ID', dataIndex: 'id' },
              { title: '手机号（PK）', dataIndex: 'user_id' },
              { title: '模型', dataIndex: 'model_key' },
              { title: '状态', dataIndex: 'status', render: (s: string) => <Tag color={s === 'succeeded' ? 'green' : s === 'failed' ? 'red' : 'blue'}>{s}</Tag> },
              { title: '实扣积分', dataIndex: 'charged_credits', align: 'right' },
              {
                title: '运维操作',
                render: (_, r) => (
                  <Space>
                    <Button
                      size="small"
                      onClick={async () => {
                        if (token) await adminRequest(`/admin/api/v1/tasks/${r.id}/retry`, { method: 'POST', token });
                        void message.success('已重新投递异步执行队列');
                      }}
                    >
                      重试
                    </Button>
                    <Button
                      size="small"
                      danger
                      onClick={async () => {
                        if (token) await adminRequest(`/admin/api/v1/tasks/${r.id}/refund`, { method: 'POST', token });
                        void message.success('已强制释放并退还冻结积分');
                      }}
                    >
                      强制退分
                    </Button>
                  </Space>
                ),
              },
            ]}
          />
        </Card>
      ) : null}

      <Modal
        title="上架或更新官方云端模型"
        open={modelModalOpen}
        onCancel={() => setModelModalOpen(false)}
        onOk={async () => {
          const vals = await modelForm.validateFields();
          const item: ModelCatalogDTO = {
            model_key: String(vals.modelKey),
            display_name: String(vals.displayName),
            media_type: vals.mediaType,
            provider_code: vals.providerCode,
            upstream_model_id: String(vals.upstreamModelId),
            min_tier_level: Number(vals.minTierLevel),
            pricing_rule: { mode: 'fixed', base_credits: Number(vals.baseCredits), upstream_cost_fen: Number(vals.costFen) },
            is_active: true,
          };
          if (token) {
            await adminRequest('/admin/api/v1/models', {
              method: 'POST',
              token,
              body: { ...item, provider_account_id: providers[0]?.id || '' },
            });
          }
          setModels((prev) => [...prev.filter((m) => m.model_key !== item.model_key), item]);
          setModelModalOpen(false);
          void message.success('模型目录已更新');
        }}
      >
        <Form form={modelForm} layout="vertical" initialValues={{ mediaType: 'video', providerCode: 'volc_seedance', minTierLevel: 0, baseCredits: 30, costFen: 120 }}>
          <Form.Item name="modelKey" label="模型唯一标识 (model_key)" rules={[{ required: true }]}>
            <Input placeholder="vidu-q2-turbo" />
          </Form.Item>
          <Form.Item name="displayName" label="前端展示名称" rules={[{ required: true }]}>
            <Input placeholder="Vidu Q2 多参考视频" />
          </Form.Item>
          <Space wrap>
            <Form.Item name="mediaType" label="媒体模态">
              <Select style={{ width: 120 }} options={[{ value: 'video' }, { value: 'image' }, { value: 'audio' }, { value: 'text' }, { value: 'asr' }]} />
            </Form.Item>
            <Form.Item name="providerCode" label="通道适配器">
              <Select style={{ width: 160 }} options={[{ value: 'volc_seedance' }, { value: 'kling_video' }, { value: 'flux_image' }, { value: 'minimax_tts' }, { value: 'openai_compat' }]} />
            </Form.Item>
            <Form.Item name="upstreamModelId" label="上游模型 ID" rules={[{ required: true }]}>
              <Input placeholder="vidu-q2" />
            </Form.Item>
          </Space>
          <Space wrap>
            <Form.Item name="minTierLevel" label="最低会员等级">
              <InputNumber min={0} max={99} />
            </Form.Item>
            <Form.Item name="baseCredits" label="单次消耗积分">
              <InputNumber min={1} />
            </Form.Item>
            <Form.Item name="costFen" label="上游成本(分)">
              <InputNumber min={0} />
            </Form.Item>
          </Space>
        </Form>
      </Modal>

      <Modal
        title="配置上游商业渠道 Master API Key（AES-256-GCM 加密入库）"
        open={provModalOpen}
        onCancel={() => setProvModalOpen(false)}
        onOk={async () => {
          const vals = await provForm.validateFields();
          if (token) {
            const saved = await adminRequest<ProviderAccountDTO>('/admin/api/v1/providers', {
              method: 'POST',
              token,
              body: {
                account: {
                  provider_code: vals.providerCode,
                  name: vals.name,
                  base_url: vals.baseUrl,
                  qps_limit: Number(vals.qpsLimit),
                  weight: 100,
                  is_active: true,
                },
                plain_api_key: vals.plainApiKey,
              },
            });
            setProviders((prev) => [saved, ...prev]);
          } else {
            setProviders((prev) => [
              {
                id: `prov_${Date.now()}`,
                provider_code: vals.providerCode,
                name: vals.name,
                base_url: vals.baseUrl,
                masked_api_key: 'sk-l****live',
                qps_limit: Number(vals.qpsLimit),
                is_active: true,
              },
              ...prev,
            ]);
          }
          setProvModalOpen(false);
          void message.success('渠道密钥已加密保存');
        }}
      >
        <Form form={provForm} layout="vertical" initialValues={{ providerCode: 'openai_compat', baseUrl: 'https://api.deepseek.com/v1', qpsLimit: 25 }}>
          <Form.Item name="providerCode" label="适配器编码" rules={[{ required: true }]}>
            <Select options={[{ value: 'volc_seedance' }, { value: 'kling_video' }, { value: 'flux_image' }, { value: 'minimax_tts' }, { value: 'openai_compat' }]} />
          </Form.Item>
          <Form.Item name="name" label="渠道名称" rules={[{ required: true }]}>
            <Input placeholder="DeepSeek 官方商业主账号" />
          </Form.Item>
          <Form.Item name="baseUrl" label="Base URL" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="plainApiKey" label="明文 API Key（落库后仅保留掩码）" rules={[{ required: true }]}>
            <Input.Password placeholder="sk-..." />
          </Form.Item>
          <Form.Item name="qpsLimit" label="并发 QPS 上限">
            <InputNumber min={1} max={500} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
