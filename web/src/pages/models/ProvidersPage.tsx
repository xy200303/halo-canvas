import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Activity, ExternalLink, Pencil, Plus, Sparkles, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage, queryClient } from '@/api/client';
import { AiBrandIcon } from '@/components/AiBrandIcon';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import {
  type ChannelPresetSpecDTO,
  FALLBACK_PROTOCOLS,
  MODALITY_TABS,
  type ModalityKey,
  type PresetsCatalogDTO,
  type ProviderAccountDTO,
  type ProviderProbeResultDTO,
  isModalityKey,
} from '@/shared/modelPresets';
import { useAdminStore } from '@/stores/useAdminStore';

interface ProviderFormState {
  id: string;
  modality: ModalityKey;
  provider_code: string;
  protocol: string;
  vendor_preset: string;
  name: string;
  base_url: string;
  api_key: string;
  masked_api_key: string;
  priority: string;
  weight: string;
  qps_limit: string;
  cost_factor: string;
  supported_models_text: string;
  model_mapping_text: string;
  is_active: boolean;
}

function emptyProviderForm(modality: ModalityKey = 'text'): ProviderFormState {
  const defaultProtocol =
    FALLBACK_PROTOCOLS.find((p) => p.modality === modality)?.code ?? 'openai_chat';
  return {
    id: '',
    modality,
    provider_code: '',
    protocol: defaultProtocol,
    vendor_preset: '',
    name: '',
    base_url: 'https://api.openai.com',
    api_key: '',
    masked_api_key: '',
    priority: '10',
    weight: '100',
    qps_limit: '20',
    cost_factor: '1.00',
    supported_models_text: '',
    model_mapping_text: '',
    is_active: true,
  };
}

function providerToForm(p: ProviderAccountDTO): ProviderFormState {
  const mappingLines = Object.entries(p.model_mapping ?? {})
    .map(([k, v]) => `${k}=${v}`)
    .join('\n');
  return {
    id: p.id,
    modality: isModalityKey(p.modality) ? p.modality : 'text',
    provider_code: p.provider_code || '',
    protocol: p.protocol || 'openai_chat',
    vendor_preset: p.vendor_preset || '',
    name: p.name || '',
    base_url: p.base_url || '',
    api_key: '',
    masked_api_key: p.masked_api_key || '',
    priority: String(p.priority ?? 10),
    weight: String(p.weight ?? 100),
    qps_limit: String(p.qps_limit ?? 20),
    cost_factor: p.cost_factor || '1.00',
    supported_models_text: (p.supported_models ?? []).join(', '),
    model_mapping_text: mappingLines,
    is_active: p.is_active,
  };
}

function parseMappingText(raw: string): Record<string, string> {
  const trimmed = raw.trim();
  if (!trimmed) return {};
  if (trimmed.startsWith('{')) {
    const parsed = JSON.parse(trimmed) as Record<string, unknown>;
    return Object.fromEntries(Object.entries(parsed).map(([k, v]) => [k.trim(), String(v).trim()]));
  }
  const map: Record<string, string> = {};
  for (const line of trimmed.split(/\r?\n/)) {
    const idx = line.indexOf('=');
    if (idx > 0) {
      const k = line.slice(0, idx).trim();
      const v = line.slice(idx + 1).trim();
      if (k && v) map[k] = v;
    }
  }
  return map;
}

export function ProvidersPage() {
  const { t } = useTranslation();
  const { search, updateSearch } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('models:write'));

  const activeModality = search.prov_modality || 'all';
  const [editing, setEditing] = useState<{ isNew: boolean; form: ProviderFormState } | null>(null);
  const [presetOpen, setPresetOpen] = useState(false);
  const [probingId, setProbingId] = useState<string | null>(null);

  const presetsQuery = useQuery({
    queryKey: ['admin-models-presets', sessionKey],
    queryFn: () => adminRequest<PresetsCatalogDTO>('/admin/api/v1/models/presets'),
  });

  const protocols = presetsQuery.data?.protocols?.length ? presetsQuery.data.protocols : FALLBACK_PROTOCOLS;
  const presets = presetsQuery.data?.presets ?? [];

  const providersQuery = useQuery({
    queryKey: ['admin-models-providers', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/providers');
      return normalizePage<ProviderAccountDTO>(raw, 1, 500).items;
    },
  });

  const saveMutation = useMutation({
    mutationFn: (payload: Record<string, unknown>) =>
      adminRequest('/admin/api/v1/providers', { method: 'POST', body: payload }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-models-providers'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  async function probeChannel(id: string) {
    setProbingId(id);
    try {
      const res = await adminRequest<ProviderProbeResultDTO>(
        `/admin/api/v1/providers/${encodeURIComponent(id)}/test`,
        { method: 'POST' },
      );
      if (res.reachable) {
        toast.success(`连通正常 · ${res.channel_name} (${res.latency_ms} ms)`);
      } else {
        toast.warning(`探测异常 · ${res.status_text}`);
      }
      void providersQuery.refetch();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '连通性探测失败');
    } finally {
      setProbingId(null);
    }
  }

  function applyPreset(preset: ChannelPresetSpecDTO) {
    setPresetOpen(false);
    setEditing({
      isNew: true,
      form: {
        id: '',
        modality: preset.modality,
        provider_code: preset.id,
        protocol: preset.default_protocol,
        vendor_preset: preset.id,
        name: preset.default_channel_name,
        base_url: preset.default_base_url,
        api_key: '',
        masked_api_key: '',
        priority: '10',
        weight: '100',
        qps_limit: '20',
        cost_factor: '1.00',
        supported_models_text: (preset.recommended_models ?? []).join(', '),
        model_mapping_text: '',
        is_active: true,
      },
    });
  }

  const modalityFilteredRows = useMemo(() => {
    const all = providersQuery.data ?? [];
    if (activeModality === 'all') return all;
    return all.filter((p) => p.modality === activeModality);
  }, [activeModality, providersQuery.data]);

  const columns = useMemo<ColumnDef<ProviderAccountDTO>[]>(
    () => [
      {
        id: 'name',
        header: '渠道名称 / 编码',
        size: 215,
        cell: ({ row }) => {
          const p = row.original;
          return (
            <div className="flex items-center gap-2.5">
              <AiBrandIcon brand={p.vendor_preset || p.provider_code} modelOrName={p.name} protocol={p.protocol} size={20} />
              <div className="min-w-0">
                <div className="truncate font-semibold text-foreground">{p.name}</div>
                <div className="truncate font-mono text-xs text-muted-foreground">{p.provider_code}</div>
              </div>
            </div>
          );
        },
      },
      {
        id: 'modality',
        header: '模态 / 协议',
        size: 175,
        cell: ({ row }) => {
          const p = row.original;
          const tab = MODALITY_TABS.find((m) => m.key === p.modality);
          return (
            <div className="space-y-1">
              <Badge tone={tab?.tagColor ?? 'blue'}>{tab?.label ?? p.modality}</Badge>
              <div className="font-mono text-xs text-muted-foreground">{p.protocol || '—'}</div>
            </div>
          );
        },
      },
      {
        id: 'base_url',
        header: '上游端点 & 密钥池',
        size: 220,
        cell: ({ row }) => {
          const p = row.original;
          return (
            <div className="space-y-0.5 text-xs">
              <div className="truncate font-mono text-foreground" title={p.base_url}>
                {p.base_url}
              </div>
              <div className="flex items-center gap-1.5 text-muted-foreground">
                <code>{p.masked_api_key || '未配置密钥'}</code>
                {(p.key_count ?? 0) > 1 && <Badge tone="cyan">{p.key_count} Keys 轮询</Badge>}
              </div>
            </div>
          );
        },
      },
      {
        id: 'routing',
        header: '调度权重 / QPS',
        size: 155,
        cell: ({ row }) => {
          const p = row.original;
          return (
            <div className="space-y-0.5 text-xs tabular-nums">
              <div>
                P{p.priority ?? 10} · W{p.weight ?? 100} · {p.qps_limit} QPS
              </div>
              <div className="text-muted-foreground">
                支持 {(p.supported_models ?? []).length} 个模型 · 成本系数 {p.cost_factor ?? '1.00'}
              </div>
            </div>
          );
        },
      },
      {
        id: 'health',
        header: '健康状态',
        size: 135,
        cell: ({ row }) => {
          const p = row.original;
          const st = p.health_status || (p.is_active ? 'healthy' : 'disabled');
          return (
            <div className="space-y-0.5 text-xs">
              <Badge tone={st === 'healthy' ? 'success' : st === 'cooldown' ? 'warning' : 'default'}>
                {st === 'healthy' ? '健康在线' : st === 'cooldown' ? '熔断冷却' : '已停用'}
              </Badge>
              {p.avg_latency_ms ? <div className="text-muted-foreground tabular-nums">{p.avg_latency_ms} ms</div> : null}
            </div>
          );
        },
      },
      {
        id: 'is_active',
        header: '启用',
        size: 85,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换渠道 ${row.original.name}`}
            disabled={!canWrite || saveMutation.isPending}
            checked={row.original.is_active}
            onCheckedChange={(checked) => saveMutation.mutate({ ...row.original, is_active: checked })}
          />
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 210,
        enableHiding: false,
        cell: ({ row }) => {
          const p = row.original;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`上游渠道 · ${p.name}`}
                fields={[
                  ['渠道 ID', <RecordId key="id" label="渠道 ID" value={p.id} full />],
                  ['渠道编码', p.provider_code],
                  ['所属模态', p.modality],
                  ['协议适配器', p.protocol || '—'],
                  ['Base URL', <code key="url">{p.base_url}</code>],
                  ['掩码密钥状态', `${p.masked_api_key || '未配置'} (${p.key_count ?? 1} Keys)`],
                  ['优先级 / 权重 / QPS', `Priority ${p.priority ?? 10} / Weight ${p.weight ?? 100} / ${p.qps_limit} QPS`],
                  ['支持模型列表', (p.supported_models ?? []).join(', ') || '全部通配'],
                  [
                    '模型 ID 映射',
                    <pre key="map" className="m-0 rounded-lg bg-muted p-2 font-mono text-xs">
                      {JSON.stringify(p.model_mapping ?? {}, null, 2)}
                    </pre>,
                  ],
                  ['成功 / 失败次数', `${p.success_count ?? 0} / ${p.failure_count ?? 0}`],
                ]}
              />
              <Button
                variant="link"
                size="link"
                disabled={probingId === p.id}
                onClick={() => void probeChannel(p.id)}
              >
                <Activity className={probingId === p.id ? 'motion-safe:animate-spin' : ''} />
                探测
              </Button>
              {canWrite && (
                <>
                  <Button
                    id={`edit-provider-${p.id}`}
                    variant="link"
                    size="link"
                    onClick={() => setEditing({ isNew: false, form: providerToForm(p) })}
                  >
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton
                    onDelete={async () => {
                      await adminRequest(`/admin/api/v1/providers/${encodeURIComponent(p.id)}`, { method: 'DELETE' });
                      toast.success(t('common.actionSuccess'));
                      void providersQuery.refetch();
                    }}
                  />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, probingId, providersQuery, saveMutation, t],
  );

  const modalityTabs = (
    <Tabs
      value={activeModality}
      onValueChange={(next) => updateSearch({ ...search, prov_modality: next, prov_page: '1' })}
    >
      <TabsList variant="pill" className="flex-wrap">
        <TabsTrigger value="all">全部模态 ({providersQuery.data?.length ?? 0})</TabsTrigger>
        {MODALITY_TABS.map((m) => {
          const count = (providersQuery.data ?? []).filter((p) => p.modality === m.key).length;
          return (
            <TabsTrigger key={m.key} value={m.key}>
              {m.label} ({count})
            </TabsTrigger>
          );
        })}
      </TabsList>
    </Tabs>
  );

  const modalityProtocols = useMemo(() => {
    if (!editing) return protocols;
    const matched = protocols.filter((p) => p.modality === editing.form.modality);
    return matched.length > 0 ? matched : protocols;
  }, [editing, protocols]);

  return (
    <>
      <DataTable
        title={t('menu.modelsProviders')}
        description="配置六模态上游大模型渠道账号池、协议适配器、模型映射及故障熔断权重，密钥全程掩码保护。"
        topSlot={modalityTabs}
        data={modalityFilteredRows}
        rowKey="id"
        columns={columns}
        urlPrefix="prov"
        loading={providersQuery.isLoading}
        error={providersQuery.error instanceof Error ? providersQuery.error.message : null}
        onRefresh={() => void providersQuery.refetch()}
        exportFileName="halo_upstream_providers"
        filters={[
          { name: 'keyword', label: '搜索渠道', placeholder: '名称、编码、URL 或模型…' },
          {
            name: 'status',
            label: '启用状态',
            options: [
              { value: 'active', label: '已启用' },
              { value: 'disabled', label: '已停用' },
            ],
          },
        ]}
        matchFilter={(row, filters) => {
          const kw = (filters.keyword || '').toLowerCase();
          if (
            kw &&
            !row.name.toLowerCase().includes(kw) &&
            !row.provider_code.toLowerCase().includes(kw) &&
            !row.base_url.toLowerCase().includes(kw) &&
            !(row.supported_models ?? []).some((m) => m.toLowerCase().includes(kw))
          ) {
            return false;
          }
          if (filters.status === 'active' && !row.is_active) return false;
          if (filters.status === 'disabled' && row.is_active) return false;
          return true;
        }}
        actions={
          canWrite && (
            <div className="flex flex-wrap items-center gap-2">
              {presets.length > 0 && (
                <Button variant="outline" onClick={() => setPresetOpen(true)}>
                  <Sparkles />
                  一键预设导入
                </Button>
              )}
              <Button
                id="create-provider-btn"
                onClick={() =>
                  setEditing({
                    isNew: true,
                    form: emptyProviderForm(isModalityKey(activeModality) ? activeModality : 'text'),
                  })
                }
              >
                <Plus />
                新建渠道
              </Button>
            </div>
          )
        }
        bulkActions={
          canWrite
            ? (selected, clear) => (
                <DeleteButton
                  batch
                  onDelete={async () => {
                    for (const p of selected) {
                      await adminRequest(`/admin/api/v1/providers/${encodeURIComponent(p.id)}`, { method: 'DELETE' });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void providersQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {/* One-Click Preset Import Modal */}
      {presetOpen && (
        <Dialog open onOpenChange={(open) => { if (!open) setPresetOpen(false); }}>
          <DialogContent className="flex max-h-[88dvh] w-[min(52rem,95vw)] flex-col gap-0 overflow-clip p-0">
            <div className="flex shrink-0 items-center justify-between border-0 border-b border-solid border-border/70 px-6 py-4">
              <DialogTitle className="flex items-center gap-2">
                <Sparkles className="size-5 text-primary" />
                选择厂商官方预设快速建渠
              </DialogTitle>
              <Button variant="ghost" size="icon" onClick={() => setPresetOpen(false)} aria-label={t('common.close')}>
                <X />
              </Button>
            </div>
            <div className="grid min-h-0 flex-1 grid-cols-1 gap-3 overflow-y-auto p-6 sm:grid-cols-2">
              {presets
                .filter((pr) => activeModality === 'all' || pr.modality === activeModality)
                .map((pr) => {
                  const modTab = MODALITY_TABS.find((m) => m.key === pr.modality);
                  return (
                    <div
                      key={pr.id}
                      className="flex flex-col justify-between gap-3 rounded-xl border border-solid border-border p-4 transition-colors hover:border-primary/50"
                    >
                      <div className="space-y-1.5">
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex items-center gap-2 font-semibold">
                            <AiBrandIcon brand={pr.icon_brand || pr.id} modelOrName={pr.vendor_name} size={18} />
                            {pr.vendor_name}
                          </div>
                          <Badge tone={modTab?.tagColor ?? 'blue'}>{modTab?.shortLabel ?? pr.modality}</Badge>
                        </div>
                        <div className="font-mono text-xs text-muted-foreground">{pr.default_base_url}</div>
                        <div className="text-xs leading-relaxed text-muted-foreground">{pr.setup_notes}</div>
                      </div>
                      <div className="flex items-center justify-between gap-2 pt-1">
                        {pr.console_url ? (
                          <a
                            href={pr.console_url}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center gap-1 text-xs text-primary no-underline hover:underline"
                          >
                            获取密钥 <ExternalLink className="size-3" />
                          </a>
                        ) : (
                          <span />
                        )}
                        <Button size="sm" onClick={() => applyPreset(pr)}>
                          使用此预设
                        </Button>
                      </div>
                    </div>
                  );
                })}
            </div>
          </DialogContent>
        </Dialog>
      )}

      {/* Create / Edit Provider FormDialog */}
      {editing && (
        <FormDialog
          wide
          title={editing.isNew ? '新建上游模型渠道' : `编辑上游渠道 · ${editing.form.name}`}
          triggerId={editing.isNew ? 'create-provider-btn' : `edit-provider-${editing.form.id}`}
          busy={saveMutation.isPending}
          onClose={() => setEditing(null)}
          onSubmit={(e) => {
            e.preventDefault();
            const f = editing.form;
            if (!f.name.trim() || !f.provider_code.trim() || !f.base_url.trim()) {
              toast.error('请填写渠道名称、编码与上游 Base URL');
              return;
            }
            let mapping: Record<string, string>;
            try {
              mapping = parseMappingText(f.model_mapping_text);
            } catch {
              toast.error('模型映射格式错误，请使用 key=upstream_id 每行一条或标准 JSON');
              return;
            }
            const supportedModels = f.supported_models_text
              .split(/[\n,]+/)
              .map((s) => s.trim())
              .filter(Boolean);

            const payload: Record<string, unknown> = {
              id: f.id || undefined,
              modality: f.modality,
              provider_code: f.provider_code.trim(),
              protocol: f.protocol,
              vendor_preset: f.vendor_preset || undefined,
              name: f.name.trim(),
              base_url: f.base_url.trim(),
              priority: Number(f.priority) || 10,
              weight: Number(f.weight) || 100,
              qps_limit: Number(f.qps_limit) || 20,
              cost_factor: f.cost_factor.trim() || '1.00',
              supported_models: supportedModels,
              model_mapping: mapping,
              is_active: f.is_active,
            };
            if (f.api_key.trim()) {
              payload.api_key = f.api_key.trim();
            }
            saveMutation.mutate(payload);
          }}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Field id="prov-mod" label="所属模态" required>
              <Select
                id="prov-mod"
                value={editing.form.modality}
                options={MODALITY_TABS.map((m) => ({ value: m.key, label: m.label }))}
                onValueChange={(next) => {
                  const firstProto = protocols.find((p) => p.modality === next)?.code ?? editing.form.protocol;
                  setEditing({
                    ...editing,
                    form: { ...editing.form, modality: next, protocol: firstProto },
                  });
                }}
              />
            </Field>
            <Field id="prov-code" label="渠道编码 (provider_code)" required>
              <Input
                id="prov-code"
                placeholder="如 volc_ark / openai_main"
                value={editing.form.provider_code}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, provider_code: e.target.value } })}
              />
            </Field>
            <Field id="prov-name" label="渠道展示名称" required>
              <Input
                id="prov-name"
                placeholder="如 火山方舟主通道"
                value={editing.form.name}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, name: e.target.value } })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="prov-proto" label="协议适配器 (protocol)" required>
              <Select
                id="prov-proto"
                searchable
                value={editing.form.protocol}
                options={modalityProtocols.map((p) => ({ value: p.code, label: p.name }))}
                onValueChange={(v) => setEditing({ ...editing, form: { ...editing.form, protocol: v } })}
              />
            </Field>
            <Field id="prov-url" label="上游端点 Base URL" required>
              <Input
                id="prov-url"
                placeholder="https://api.openai.com"
                value={editing.form.base_url}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, base_url: e.target.value } })}
              />
            </Field>
          </div>

          <Field
            id="prov-keys"
            label="API Key 密钥池"
            required={editing.isNew}
            hint={
              editing.isNew
                ? '支持填写多个 Key（换行或逗号分隔自动轮询负载均衡）'
                : `当前已存掩码：${editing.form.masked_api_key || '已加密'}。留空则保持原密钥不变，输入新值将覆盖`
            }
          >
            <Textarea
              id="prov-keys"
              rows={2}
              className="font-mono text-xs"
              placeholder={editing.isNew ? 'sk-...' : '留空保留现有密钥…'}
              value={editing.form.api_key}
              onChange={(e) => setEditing({ ...editing, form: { ...editing.form, api_key: e.target.value } })}
            />
          </Field>

          <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
            <Field id="prov-prio" label="优先级 (越小越优先)">
              <Input
                id="prov-prio"
                type="number"
                value={editing.form.priority}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, priority: e.target.value } })}
              />
            </Field>
            <Field id="prov-weight" label="同级负载均衡权重">
              <Input
                id="prov-weight"
                type="number"
                value={editing.form.weight}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, weight: e.target.value } })}
              />
            </Field>
            <Field id="prov-qps" label="单通道 QPS 上限">
              <Input
                id="prov-qps"
                type="number"
                value={editing.form.qps_limit}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, qps_limit: e.target.value } })}
              />
            </Field>
            <Field id="prov-cost-factor" label="成本折算系数">
              <Input
                id="prov-cost-factor"
                value={editing.form.cost_factor}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, cost_factor: e.target.value } })}
              />
            </Field>
          </div>

          <Field
            id="prov-models"
            label="支持模型白名单 (supported_models)"
            hint="逗号或换行分隔平台 model_key；留空代表通配该 provider_code 下所有模型"
          >
            <Textarea
              id="prov-models"
              rows={2}
              className="font-mono text-xs"
              placeholder="gpt-4.1, deepseek-v3, doubao-seedance-1-5-pro"
              value={editing.form.supported_models_text}
              onChange={(e) => setEditing({ ...editing, form: { ...editing.form, supported_models_text: e.target.value } })}
            />
          </Field>

          <Field
            id="prov-mapping"
            label="上游模型 ID 映射 (model_mapping)"
            hint="每行一条：平台model_key=上游真实endpoint_id（如火山方舟 ep-2026xxxx）"
          >
            <Textarea
              id="prov-mapping"
              rows={2}
              className="font-mono text-xs"
              placeholder="doubao-seedance-1-5-pro=ep-20260301-xxxxx"
              value={editing.form.model_mapping_text}
              onChange={(e) => setEditing({ ...editing, form: { ...editing.form, model_mapping_text: e.target.value } })}
            />
          </Field>

          <label className="flex items-center gap-2.5 text-sm font-medium">
            <Switch
              checked={editing.form.is_active}
              onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, is_active: v } })}
            />
            启用该上游渠道参与网关调度
          </label>
        </FormDialog>
      )}
    </>
  );
}
