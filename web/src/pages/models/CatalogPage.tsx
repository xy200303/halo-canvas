import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import {
  AlertTriangle,
  Calculator,
  Lock,
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
  SlidersHorizontal,
  Trash2,
  Unlock,
  X,
} from 'lucide-react';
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
import { Checkbox } from '@/components/ui/checkbox';
import { Combobox } from '@/components/ui/combobox';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import {
  MODALITY_TABS,
  type ModalityKey,
  type ModelCatalogDTO,
  type PricingMatrixRowDTO,
  type PricingRuleDTO,
  type PricingSyncConfigDTO,
  type PricingSyncPreviewDTO,
  type PricingSyncResultDTO,
  type PublicModelBenchmarkDTO,
  formatPriceSourceLabel,
  isModalityKey,
  isModelIndependentPricing,
  normalizeModalityKey,
} from '@/shared/modelPresets';
import {
  type TierMarginWarning,
  calcMarkupMultiplier,
  calcSalePriceFromMultiplier,
  checkLowestDiscountLoss,
  formatYuan,
} from '@/shared/money';
import { useDictOptions } from '@/shared/useDictOptions';
import { useAdminStore } from '@/stores/useAdminStore';

interface ModelFormState {
  model_key: string;
  display_name: string;
  media_type: ModalityKey;
  provider_code: string;
  min_tier_level: string;
  sort_order: string;
  is_active: boolean;
  independent_pricing: boolean;
  custom_multiplier: string;
  mode: 'token' | 'fixed' | 'matrix' | 'char';
  base_price_yuan: string;
  upstream_cost_yuan: string;
  input_price_per_m_yuan: string;
  output_price_per_m_yuan: string;
  cached_price_per_m_yuan: string;
  upstream_input_cost_per_m_yuan: string;
  upstream_output_cost_per_m_yuan: string;
  upstream_cached_cost_per_m_yuan: string;
  fallback_price_yuan: string;
  price_per_k_chars_yuan: string;
  upstream_cost_per_k_chars_yuan: string;
  min_charge_yuan: string;
  rules: PricingMatrixRowDTO[];
}

function emptyModelForm(modality: ModalityKey = 'text'): ModelFormState {
  const defaultMode = MODALITY_TABS.find((m) => m.key === modality)?.defaultPricingMode ?? 'token';
  return {
    model_key: '',
    display_name: '',
    media_type: modality,
    provider_code: 'openai',
    min_tier_level: '0',
    sort_order: '10',
    is_active: true,
    independent_pricing: false,
    custom_multiplier: '',
    mode: defaultMode,
    base_price_yuan: '0.20',
    upstream_cost_yuan: '0.10',
    input_price_per_m_yuan: '4.00',
    output_price_per_m_yuan: '16.00',
    cached_price_per_m_yuan: '1.00',
    upstream_input_cost_per_m_yuan: '2.00',
    upstream_output_cost_per_m_yuan: '8.00',
    upstream_cached_cost_per_m_yuan: '0.50',
    fallback_price_yuan: '0.05',
    price_per_k_chars_yuan: '0.30',
    upstream_cost_per_k_chars_yuan: '0.15',
    min_charge_yuan: '0.01',
    rules: [{ resolution: '1080p', duration_sec: 5, upstream_cost_yuan: '1.00', price_yuan: '2.00', min_tier_level: 0 }],
  };
}

function modelToForm(m: ModelCatalogDTO): ModelFormState {
  const mod = normalizeModalityKey(m.media_type);
  const r = m.pricing_rule ?? { mode: 'token' };
  return {
    model_key: m.model_key,
    display_name: m.display_name,
    media_type: mod,
    provider_code: m.provider_code || '',
    min_tier_level: String(m.min_tier_level ?? 0),
    sort_order: String(m.sort_order ?? 10),
    is_active: m.is_active,
    independent_pricing: isModelIndependentPricing(m),
    custom_multiplier: m.custom_multiplier ?? '',
    mode: r.mode || 'token',
    base_price_yuan: r.base_price_yuan ?? '0.20',
    upstream_cost_yuan: r.upstream_cost_yuan ?? '0.10',
    input_price_per_m_yuan: r.input_price_per_m_yuan ?? '4.00',
    output_price_per_m_yuan: r.output_price_per_m_yuan ?? '16.00',
    cached_price_per_m_yuan: r.cached_price_per_m_yuan ?? '0.00',
    upstream_input_cost_per_m_yuan: r.upstream_input_cost_per_m_yuan ?? '2.00',
    upstream_output_cost_per_m_yuan: r.upstream_output_cost_per_m_yuan ?? '8.00',
    upstream_cached_cost_per_m_yuan: r.upstream_cached_cost_per_m_yuan ?? '0.00',
    fallback_price_yuan: r.fallback_price_yuan ?? '0.05',
    price_per_k_chars_yuan: r.price_per_k_chars_yuan ?? '0.30',
    upstream_cost_per_k_chars_yuan: r.upstream_cost_per_k_chars_yuan ?? '0.15',
    min_charge_yuan: r.min_charge_yuan ?? '0.01',
    rules:
      r.rules && r.rules.length > 0
        ? r.rules.map((it) => ({ ...it }))
        : [{ resolution: '720p', duration_sec: 5, upstream_cost_yuan: '0.80', price_yuan: '1.60', min_tier_level: 0 }],
  };
}

function summarizeRule(rule: PricingRuleDTO, kind: 'sale' | 'cost'): string {
  if (!rule) return '—';
  if (rule.mode === 'token') {
    const inp = kind === 'sale' ? rule.input_price_per_m_yuan : rule.upstream_input_cost_per_m_yuan;
    const out = kind === 'sale' ? rule.output_price_per_m_yuan : rule.upstream_output_cost_per_m_yuan;
    const cached = kind === 'sale' ? rule.cached_price_per_m_yuan : rule.upstream_cached_cost_per_m_yuan;
    const base = `入 ${formatYuan(inp)} / 出 ${formatYuan(out)}`;
    return cached && Number(cached) > 0 ? `${base} / 缓 ${formatYuan(cached)} /1M` : `${base} /1M`;
  }
  if (rule.mode === 'fixed') {
    const val = kind === 'sale' ? rule.base_price_yuan : rule.upstream_cost_yuan;
    return `${formatYuan(val)} / 次`;
  }
  if (rule.mode === 'char') {
    const val = kind === 'sale' ? rule.price_per_k_chars_yuan : rule.upstream_cost_per_k_chars_yuan;
    return `${formatYuan(val)} / 千字`;
  }
  const rows = rule.rules ?? [];
  if (rows.length === 0) return '矩阵未配置';
  const first = rows[0];
  const v = kind === 'sale' ? first.price_yuan : first.upstream_cost_yuan;
  return `${first.resolution}·${first.duration_sec}s ${formatYuan(v)} (${rows.length}档)`;
}

export function CatalogPage() {
  const { t } = useTranslation();
  const { search, updateSearch } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('models:write'));
  const { selectOptions } = useDictOptions();

  const activeModality = search.cat_modality || 'all';
  const [editing, setEditing] = useState<{ isNew: boolean; form: ModelFormState } | null>(null);
  const [configOpen, setConfigOpen] = useState(false);
  const [configDraft, setConfigDraft] = useState<PricingSyncConfigDTO | null>(null);
  const [syncPreview, setSyncPreview] = useState<PricingSyncPreviewDTO | null>(null);
  const [syncDialogOpen, setSyncDialogOpen] = useState(false);
  const [selectedSyncKeys, setSelectedSyncKeys] = useState<Set<string>>(new Set());
  const [forceOverrideConflicts, setForceOverrideConflicts] = useState(false);

  const modelsQuery = useQuery({
    queryKey: ['admin-models-catalog', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/models');
      return normalizePage<ModelCatalogDTO>(raw, 1, 500).items;
    },
  });

  const pricingCfgQuery = useQuery({
    queryKey: ['admin-models-pricing-config', sessionKey],
    queryFn: () => adminRequest<PricingSyncConfigDTO>('/admin/api/v1/models/pricing-config'),
  });

  const benchmarksQuery = useQuery({
    queryKey: ['admin-models-benchmarks', sessionKey],
    enabled: Boolean(editing),
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/models/public-benchmarks');
      return normalizePage<PublicModelBenchmarkDTO>(raw, 1, 500).items;
    },
  });

  const saveModelMutation = useMutation({
    mutationFn: (payload: Record<string, unknown>) =>
      adminRequest('/admin/api/v1/models', { method: 'POST', body: payload }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const savePricingCfgMutation = useMutation({
    mutationFn: (payload: PricingSyncConfigDTO) =>
      adminRequest('/admin/api/v1/models/pricing-config', { method: 'PUT', body: payload }),
    onSuccess: () => {
      toast.success('全局与模态分类倍率已保存');
      setConfigOpen(false);
      void queryClient.invalidateQueries({ queryKey: ['admin-models-pricing-config'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const syncPreviewMutation = useMutation({
    mutationFn: () => adminRequest<PricingSyncPreviewDTO>('/admin/api/v1/models/sync-preview', { method: 'POST' }),
    onSuccess: (res) => {
      setSyncPreview(res);
      setSyncDialogOpen(true);
      const nonConflicts = (res.diffs ?? []).filter((d) => !d.has_conflict).map((d) => d.model_key);
      setSelectedSyncKeys(new Set(nonConflicts));
      setForceOverrideConflicts(false);
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : '获取外部报价预览失败'),
  });

  const syncApplyMutation = useMutation({
    mutationFn: (params: { model_keys: string[]; force_override_conflicts: boolean }) =>
      adminRequest<PricingSyncResultDTO>('/admin/api/v1/models/sync-apply', {
        method: 'POST',
        body: params,
      }),
    onSuccess: (res) => {
      toast.success(res.message || `已同步更新 ${res.updated_models} 个模型报价`);
      setSyncDialogOpen(false);
      void queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-models-pricing-config'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : '应用报价同步失败'),
  });

  function resolveEffectiveModalityMultiplier(mod: ModalityKey): string {
    const cfg = pricingCfgQuery.data;
    const globalMult = cfg?.global_multiplier?.trim() || '2.00';
    if (!cfg) return globalMult;
    const modField = `${mod}_multiplier` as keyof PricingSyncConfigDTO;
    const val = String(cfg[modField] ?? '').trim();
    return val || globalMult;
  }

  function applyMultiplierToForm(f: ModelFormState): ModelFormState {
    const mult = f.custom_multiplier.trim() || resolveEffectiveModalityMultiplier(f.media_type);
    if (f.mode === 'token') {
      return {
        ...f,
        input_price_per_m_yuan: calcSalePriceFromMultiplier(f.upstream_input_cost_per_m_yuan, mult, 4),
        output_price_per_m_yuan: calcSalePriceFromMultiplier(f.upstream_output_cost_per_m_yuan, mult, 4),
        cached_price_per_m_yuan: calcSalePriceFromMultiplier(f.upstream_cached_cost_per_m_yuan, mult, 4),
      };
    }
    if (f.mode === 'fixed') {
      return {
        ...f,
        base_price_yuan: calcSalePriceFromMultiplier(f.upstream_cost_yuan, mult, 4),
      };
    }
    if (f.mode === 'char') {
      return {
        ...f,
        price_per_k_chars_yuan: calcSalePriceFromMultiplier(f.upstream_cost_per_k_chars_yuan, mult, 4),
      };
    }
    return {
      ...f,
      rules: f.rules.map((r) => ({
        ...r,
        price_yuan: calcSalePriceFromMultiplier(r.upstream_cost_yuan, mult, 4),
      })),
    };
  }

  const marginWarnings = useMemo<TierMarginWarning[]>(() => {
    if (!editing) return [];
    const f = editing.form;
    const list: Array<TierMarginWarning | null> = [];
    if (f.mode === 'token') {
      list.push(checkLowestDiscountLoss('输入 Token', f.upstream_input_cost_per_m_yuan, f.input_price_per_m_yuan));
      list.push(checkLowestDiscountLoss('输出 Token', f.upstream_output_cost_per_m_yuan, f.output_price_per_m_yuan));
      list.push(checkLowestDiscountLoss('缓存命中 Token', f.upstream_cached_cost_per_m_yuan, f.cached_price_per_m_yuan));
    } else if (f.mode === 'fixed') {
      list.push(checkLowestDiscountLoss('按次单价', f.upstream_cost_yuan, f.base_price_yuan));
    } else if (f.mode === 'char') {
      list.push(checkLowestDiscountLoss('千字符单价', f.upstream_cost_per_k_chars_yuan, f.price_per_k_chars_yuan));
    } else {
      for (const r of f.rules) {
        list.push(checkLowestDiscountLoss(`${r.resolution}·${r.duration_sec}s`, r.upstream_cost_yuan, r.price_yuan));
      }
    }
    return list.filter((w): w is TierMarginWarning => w !== null);
  }, [editing]);

  const filteredModels = useMemo(() => {
    const all = modelsQuery.data ?? [];
    if (activeModality === 'all') return all;
    return all.filter((m) => normalizeModalityKey(m.media_type) === activeModality);
  }, [activeModality, modelsQuery.data]);

  const columns = useMemo<ColumnDef<ModelCatalogDTO>[]>(
    () => [
      {
        id: 'model_key',
        header: '模型标识 / 名称',
        size: 230,
        cell: ({ row }) => {
          const m = row.original;
          return (
            <div className="flex items-center gap-2.5">
              <AiBrandIcon brand={m.provider_code} modelOrName={m.model_key} size={20} />
              <div className="min-w-0">
                <div className="truncate font-semibold text-foreground">{m.display_name}</div>
                <RecordId label="模型 Key" value={m.model_key} full />
              </div>
            </div>
          );
        },
      },
      {
        id: 'media_type',
        header: '模态 / 最低等级',
        size: 135,
        cell: ({ row }) => {
          const mod = normalizeModalityKey(row.original.media_type);
          const tab = MODALITY_TABS.find((t) => t.key === mod);
          return (
            <div className="space-y-1">
              <Badge tone={tab?.tagColor ?? 'blue'}>{tab?.label ?? mod}</Badge>
              <div className="text-xs text-muted-foreground">
                {row.original.min_tier_level > 0 ? `需 Lv.${row.original.min_tier_level}+ 会员` : '全员可用'}
              </div>
            </div>
          );
        },
      },
      {
        id: 'cost_sale',
        header: '采购成本 (Cost) → 销售价 (Sale)',
        size: 270,
        cell: ({ row }) => {
          const r = row.original.pricing_rule;
          return (
            <div className="space-y-0.5 text-xs tabular-nums">
              <div className="font-semibold text-foreground">售：{summarizeRule(r, 'sale')}</div>
              <div className="text-muted-foreground">本：{summarizeRule(r, 'cost')}</div>
            </div>
          );
        },
      },
      {
        id: 'pricing_strategy',
        header: '倍率与锁价策略',
        size: 175,
        cell: ({ row }) => {
          const m = row.original;
          const locked = isModelIndependentPricing(m);
          const src = formatPriceSourceLabel(m.price_sync_source);
          const derivedMult =
            m.effective_multiplier ||
            (m.pricing_rule?.mode === 'token'
              ? calcMarkupMultiplier(m.pricing_rule.upstream_input_cost_per_m_yuan, m.pricing_rule.input_price_per_m_yuan)
              : calcMarkupMultiplier(m.pricing_rule?.upstream_cost_yuan, m.pricing_rule?.base_price_yuan));
          return (
            <div className="flex flex-wrap items-center gap-1">
              {locked ? (
                <Badge tone="gold" title="同步外部报价时只更新上游成本，不覆盖售价">
                  <Lock className="size-3" />
                  独立锁价
                </Badge>
              ) : (
                <Badge tone="blue">
                  <Unlock className="size-3" />
                  继承倍率 {derivedMult ? `${derivedMult}x` : ''}
                </Badge>
              )}
              <Badge tone={src.color}>{src.text}</Badge>
            </div>
          );
        },
      },
      {
        id: 'channels',
        header: '绑定在线渠道',
        size: 130,
        cell: ({ row }) => {
          const cnt = row.original.active_channel_count ?? row.original.bound_channels?.length ?? 0;
          return (
            <Badge tone={cnt > 0 || row.original.has_live_channel ? 'success' : 'warning'}>
              {cnt > 0 ? `${cnt} 条在线通道` : row.original.provider_code || '待绑通道'}
            </Badge>
          );
        },
      },
      {
        id: 'is_active',
        header: '上架',
        size: 85,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换模型 ${row.original.display_name}`}
            disabled={!canWrite || saveModelMutation.isPending}
            checked={row.original.is_active}
            onCheckedChange={(checked) =>
              saveModelMutation.mutate({
                ...row.original,
                independent_pricing: isModelIndependentPricing(row.original),
                follow_default_multiplier: !isModelIndependentPricing(row.original),
                is_active: checked,
              })
            }
          />
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 175,
        enableHiding: false,
        cell: ({ row }) => {
          const m = row.original;
          const locked = isModelIndependentPricing(m);
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`${m.display_name} (${m.model_key})`}
                fields={[
                  ['模型 Key', <RecordId key="k" label="模型 Key" value={m.model_key} full />],
                  ['显示名称', m.display_name],
                  ['所属模态', m.media_type],
                  ['渠道分组编码', m.provider_code],
                  ['最低会员等级', `Lv.${m.min_tier_level}`],
                  ['独立锁价开关', locked ? '已开启（同步仅更新成本不覆盖售价）' : '未开启（跟随分类/全局倍率自动联动）'],
                  ['价格来源', formatPriceSourceLabel(m.price_sync_source).text],
                  ['最近调价时间', formatBeijingDateTime(m.price_updated_at)],
                  [
                    '计费规则 JSON',
                    <pre key="rule" className="m-0 max-h-60 overflow-auto rounded-lg bg-muted p-2.5 font-mono text-xs">
                      {JSON.stringify(m.pricing_rule, null, 2)}
                    </pre>,
                  ],
                ]}
              />
              {canWrite && (
                <>
                  <Button
                    id={`edit-model-${m.model_key}`}
                    variant="link"
                    size="link"
                    onClick={() => setEditing({ isNew: false, form: modelToForm(m) })}
                  >
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton
                    onDelete={async () => {
                      await adminRequest(`/admin/api/v1/models/${encodeURIComponent(m.model_key)}`, {
                        method: 'DELETE',
                      });
                      toast.success(t('common.actionSuccess'));
                      void modelsQuery.refetch();
                    }}
                  />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, modelsQuery, saveModelMutation, t],
  );

  const cfg = pricingCfgQuery.data;
  const globalMultDisplay = cfg?.global_multiplier?.trim() || '2.00';

  const topPanel = (
    <div className="grid gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-solid border-border/80 bg-muted/30 px-3.5 py-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-semibold text-foreground">当前倍率继承链：</span>
          <Badge tone="primary">全局倍率 {globalMultDisplay}x</Badge>
          {MODALITY_TABS.map((m) => {
            const rawVal = cfg ? String(cfg[`${m.key}_multiplier` as keyof PricingSyncConfigDTO] ?? '').trim() : '';
            return (
              <Badge key={m.key} tone={rawVal ? m.tagColor : 'outline'}>
                {m.shortLabel}: {rawVal ? `${rawVal}x` : `继承 (${globalMultDisplay}x)`}
              </Badge>
            );
          })}
        </div>
        {cfg?.last_synced_at && (
          <span className="text-muted-foreground">上次同步：{formatBeijingDateTime(cfg.last_synced_at)}</span>
        )}
      </div>

      <Tabs
        value={activeModality}
        onValueChange={(next) => updateSearch({ ...search, cat_modality: next, cat_page: '1' })}
      >
        <TabsList variant="pill" className="flex-wrap">
          <TabsTrigger value="all">全部模型 ({modelsQuery.data?.length ?? 0})</TabsTrigger>
          {MODALITY_TABS.map((m) => {
            const count = (modelsQuery.data ?? []).filter((it) => normalizeModalityKey(it.media_type) === m.key).length;
            return (
              <TabsTrigger key={m.key} value={m.key}>
                {m.label} ({count})
              </TabsTrigger>
            );
          })}
        </TabsList>
      </Tabs>
    </div>
  );

  const resolutionOptions = selectOptions('model_resolution');

  return (
    <>
      <DataTable
        title={t('menu.modelsCatalog')}
        description="分离采购成本（Cost）与销售价（Sale），支持全局倍率 → 六模态分类倍率继承 → 单模型独立锁价（independent_pricing）及缓存命中 Token（CachedTokens）独立计价。"
        topSlot={topPanel}
        data={filteredModels}
        rowKey="model_key"
        columns={columns}
        urlPrefix="cat"
        loading={modelsQuery.isLoading}
        error={modelsQuery.error instanceof Error ? modelsQuery.error.message : null}
        onRefresh={() => void modelsQuery.refetch()}
        exportFileName="halo_model_catalog"
        filters={[
          { name: 'keyword', label: '搜索模型', placeholder: '模型标识、名称或渠道编码…' },
          {
            name: 'pricing_lock',
            label: '锁价策略',
            options: [
              { value: 'locked', label: '独立锁价' },
              { value: 'inherit', label: '继承倍率' },
            ],
          },
        ]}
        matchFilter={(row, filters) => {
          const kw = (filters.keyword || '').toLowerCase();
          if (
            kw &&
            !row.model_key.toLowerCase().includes(kw) &&
            !row.display_name.toLowerCase().includes(kw) &&
            !row.provider_code.toLowerCase().includes(kw)
          ) {
            return false;
          }
          const locked = isModelIndependentPricing(row);
          if (filters.pricing_lock === 'locked' && !locked) return false;
          if (filters.pricing_lock === 'inherit' && locked) return false;
          return true;
        }}
        actions={
          canWrite && (
            <div className="flex flex-wrap items-center gap-2">
              <Button
                id="pricing-config-btn"
                variant="outline"
                onClick={() => {
                  setConfigDraft(
                    cfg ?? {
                      price_source: 'hybrid',
                      custom_pricing_url: '',
                      usd_to_cny_rate: '7.25',
                      global_multiplier: '2.00',
                      text_multiplier: '',
                      image_multiplier: '',
                      video_multiplier: '',
                      tts_multiplier: '',
                      music_multiplier: '',
                      asr_multiplier: '',
                    },
                  );
                  setConfigOpen(true);
                }}
              >
                <SlidersHorizontal />
                倍率与报价源
              </Button>
              <Button
                variant="outline"
                disabled={syncPreviewMutation.isPending}
                onClick={() => syncPreviewMutation.mutate()}
              >
                <RefreshCw className={syncPreviewMutation.isPending ? 'motion-safe:animate-spin' : ''} />
                同步外部报价
              </Button>
              <Button
                id="create-model-btn"
                onClick={() =>
                  setEditing({
                    isNew: true,
                    form: emptyModelForm(isModalityKey(activeModality) ? activeModality : 'text'),
                  })
                }
              >
                <Plus />
                上架模型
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
                    for (const m of selected) {
                      await adminRequest(`/admin/api/v1/models/${encodeURIComponent(m.model_key)}`, {
                        method: 'DELETE',
                      });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void modelsQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {/* Global & Modality Multiplier Configuration Dialog */}
      {configOpen && configDraft && (
        <FormDialog
          wide
          title="全局倍率 · 六模态分类倍率继承 · 外部报价源配置"
          triggerId="pricing-config-btn"
          busy={savePricingCfgMutation.isPending}
          onClose={() => setConfigOpen(false)}
          onSubmit={(e) => {
            e.preventDefault();
            const g = (configDraft.global_multiplier || '2.00').trim();
            savePricingCfgMutation.mutate({
              ...configDraft,
              global_multiplier: g,
            });
          }}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Field id="cfg-source" label="外部公开/New API 报价源">
              <Select
                id="cfg-source"
                value={configDraft.price_source}
                options={[
                  { value: 'hybrid', label: '混合智能源 (models.dev + 国内官方库)' },
                  { value: 'models_dev', label: 'models.dev 开源基准库' },
                  { value: 'litellm', label: 'LiteLLM 公开成本库' },
                  { value: 'custom_newapi', label: '自定义 New API / OneAPI 接口' },
                ]}
                onValueChange={(v) => setConfigDraft({ ...configDraft, price_source: v })}
              />
            </Field>
            <Field id="cfg-rate" label="USD → CNY 结算汇率">
              <Input
                id="cfg-rate"
                value={configDraft.usd_to_cny_rate}
                onChange={(e) => setConfigDraft({ ...configDraft, usd_to_cny_rate: e.target.value })}
              />
            </Field>
            <Field id="cfg-global-mult" label="全局基准倍率 (global_multiplier)" required hint="模态倍率留空时自动继承此值">
              <Input
                id="cfg-global-mult"
                placeholder="2.00"
                value={configDraft.global_multiplier ?? '2.00'}
                onChange={(e) => setConfigDraft({ ...configDraft, global_multiplier: e.target.value })}
              />
            </Field>
          </div>

          {configDraft.price_source === 'custom_newapi' && (
            <Field id="cfg-custom-url" label="自定义 New API 报价端点 URL" hint="例如 https://your-newapi.com/api/pricing">
              <Input
                id="cfg-custom-url"
                placeholder="https://..."
                value={configDraft.custom_pricing_url}
                onChange={(e) => setConfigDraft({ ...configDraft, custom_pricing_url: e.target.value })}
              />
            </Field>
          )}

          <div className="rounded-xl border border-solid border-border bg-muted/25 p-4">
            <div className="mb-3 flex items-center justify-between gap-2">
              <span className="text-sm font-semibold">六模态分类倍率覆盖（清空即可恢复继承全局倍率）</span>
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  setConfigDraft({
                    ...configDraft,
                    text_multiplier: '',
                    image_multiplier: '',
                    video_multiplier: '',
                    tts_multiplier: '',
                    music_multiplier: '',
                    asr_multiplier: '',
                  })
                }
              >
                <RotateCcw className="size-3.5" />
                全部恢复继承全局
              </Button>
            </div>
            <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 md:grid-cols-3">
              {MODALITY_TABS.map((m) => {
                const fieldKey = `${m.key}_multiplier` as
                  | 'text_multiplier'
                  | 'image_multiplier'
                  | 'video_multiplier'
                  | 'tts_multiplier'
                  | 'music_multiplier'
                  | 'asr_multiplier';
                const currentVal = configDraft[fieldKey] ?? '';
                return (
                  <Field
                    key={m.key}
                    id={`cfg-${fieldKey}`}
                    label={m.label}
                    hint={currentVal.trim() ? `当前独立分类倍率 ${currentVal}x` : `继承全局 ${configDraft.global_multiplier || '2.00'}x`}
                  >
                    <div className="flex items-center gap-1.5">
                      <Input
                        id={`cfg-${fieldKey}`}
                        placeholder={`继承 ${configDraft.global_multiplier || '2.00'}`}
                        value={currentVal}
                        onChange={(e) => setConfigDraft({ ...configDraft, [fieldKey]: e.target.value })}
                      />
                      {currentVal.trim() && (
                        <Button
                          variant="outline"
                          size="icon"
                          className="shrink-0 pointer-fine:size-9"
                          title="清空以继承全局倍率"
                          aria-label={`清空 ${m.label} 倍率`}
                          onClick={() => setConfigDraft({ ...configDraft, [fieldKey]: '' })}
                        >
                          <RotateCcw className="size-3.5" />
                        </Button>
                      )}
                    </div>
                  </Field>
                );
              })}
            </div>
          </div>
        </FormDialog>
      )}

      {/* External Price Sync Preview & Apply Modal */}
      {syncPreview && (
        <Dialog
          open={syncDialogOpen}
          onOpenChange={(open) => {
            if (!open && !syncApplyMutation.isPending) setSyncDialogOpen(false);
          }}
          onOpenChangeComplete={(open) => {
            if (!open) setSyncPreview(null);
          }}
        >
          <DialogContent className="flex max-h-[90dvh] w-[min(64rem,95vw)] flex-col gap-0 overflow-clip p-0">
            <div className="flex shrink-0 items-center justify-between border-0 border-b border-solid border-border/70 px-6 py-4">
              <DialogTitle>外部公开 / New API 报价差异预览与勾选同步</DialogTitle>
              <Button variant="ghost" size="icon" onClick={() => setSyncDialogOpen(false)} aria-label={t('common.close')}>
                <X />
              </Button>
            </div>

            <div className="grid min-h-0 flex-1 gap-4 overflow-y-auto px-6 py-4">
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <Badge tone="primary">报价源：{syncPreview.source_used}</Badge>
                <Badge tone="blue">发现差异：{(syncPreview.diffs ?? []).length} 项</Badge>
                <Badge tone="default">无变化：{syncPreview.unchanged_count}</Badge>
                <Badge tone="outline">未匹配：{syncPreview.unmatched_count}</Badge>
                {syncPreview.conflict_count > 0 && (
                  <Badge tone="warning">锁价/冲突提示：{syncPreview.conflict_count}</Badge>
                )}
              </div>

              {(syncPreview.diffs ?? []).length === 0 ? (
                <div className="rounded-xl border border-solid border-border bg-muted/30 py-12 text-center text-sm text-muted-foreground">
                  所有已上架模型成本与外部基准库完全一致，无需更新。
                </div>
              ) : (
                <div className="overflow-hidden rounded-xl border border-solid border-border">
                  <Table aria-label="报价差异列表">
                    <TableHeader>
                      <TableRow>
                        <TableHead className="w-11 text-center">
                          <Checkbox
                            aria-label="全选差异模型"
                            checked={selectedSyncKeys.size === syncPreview.diffs.length}
                            onCheckedChange={(checked) => {
                              if (checked) {
                                setSelectedSyncKeys(new Set(syncPreview.diffs.map((d) => d.model_key)));
                              } else {
                                setSelectedSyncKeys(new Set());
                              }
                            }}
                          />
                        </TableHead>
                        <TableHead>模型</TableHead>
                        <TableHead>原成本 → 新成本</TableHead>
                        <TableHead>原售价 → 新售价</TableHead>
                        <TableHead>策略说明</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {syncPreview.diffs.map((d) => {
                        const checked = selectedSyncKeys.has(d.model_key);
                        return (
                          <TableRow key={d.model_key}>
                            <TableCell className="text-center">
                              <Checkbox
                                aria-label={`选择 ${d.model_key}`}
                                checked={checked}
                                onCheckedChange={(next) => {
                                  setSelectedSyncKeys((prev) => {
                                    const copy = new Set(prev);
                                    if (next) copy.add(d.model_key);
                                    else copy.delete(d.model_key);
                                    return copy;
                                  });
                                }}
                              />
                            </TableCell>
                            <TableCell>
                              <div className="font-semibold">{d.display_name}</div>
                              <code className="text-xs text-muted-foreground">{d.model_key}</code>
                            </TableCell>
                            <TableCell className="text-xs tabular-nums">
                              <div className="text-muted-foreground line-through">{d.old_cost_summary}</div>
                              <div className="font-medium text-foreground">{d.new_cost_summary}</div>
                            </TableCell>
                            <TableCell className="text-xs tabular-nums">
                              <div className="text-muted-foreground">{d.old_price_summary}</div>
                              <div className="font-semibold text-primary">{d.new_price_summary}</div>
                            </TableCell>
                            <TableCell className="text-xs">
                              {d.independent_pricing ? (
                                <Badge tone="gold">
                                  <Lock className="size-3" />
                                  独立锁价（仅更新成本）
                                </Badge>
                              ) : d.has_conflict ? (
                                <Badge tone="warning">{d.conflict_reason || '手动锁价冲突'}</Badge>
                              ) : (
                                <Badge tone="blue">{d.applied_multiplier}x 倍率联动</Badge>
                              )}
                            </TableCell>
                          </TableRow>
                        );
                      })}
                    </TableBody>
                  </Table>
                </div>
              )}

              {syncPreview.conflict_count > 0 && (
                <label className="flex items-center gap-2 text-xs text-amber-700 dark:text-amber-300">
                  <Checkbox
                    checked={forceOverrideConflicts}
                    onCheckedChange={(v) => setForceOverrideConflicts(Boolean(v))}
                  />
                  强制覆盖带有冲突标记的模型售价（未开启时，独立锁价模型仅同步更新上游采购成本 Cost，保留现有销售价 Sale）
                </label>
              )}
            </div>

            <div className="flex shrink-0 justify-end gap-3 border-0 border-t border-solid border-border/70 bg-popover px-6 py-3.5">
              <Button variant="outline" onClick={() => setSyncDialogOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button
                disabled={selectedSyncKeys.size === 0 || syncApplyMutation.isPending}
                onClick={() =>
                  syncApplyMutation.mutate({
                    model_keys: Array.from(selectedSyncKeys),
                    force_override_conflicts: forceOverrideConflicts,
                  })
                }
              >
                应用勾选同步 ({selectedSyncKeys.size})
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      )}

      {/* Create / Edit Model FormDialog */}
      {editing && (
        <FormDialog
          extraWide
          title={editing.isNew ? '上架新模型与定价规则' : `编辑模型定价 · ${editing.form.display_name}`}
          triggerId={editing.isNew ? 'create-model-btn' : `edit-model-${editing.form.model_key}`}
          busy={saveModelMutation.isPending}
          onClose={() => setEditing(null)}
          onSubmit={(e) => {
            e.preventDefault();
            const f = editing.form;
            if (!f.model_key.trim() || !f.display_name.trim()) {
              toast.error('请填写模型唯一标识和显示名称');
              return;
            }
            const pricingRule: PricingRuleDTO = { mode: f.mode };
            if (f.mode === 'token') {
              pricingRule.upstream_input_cost_per_m_yuan = f.upstream_input_cost_per_m_yuan || '0';
              pricingRule.upstream_output_cost_per_m_yuan = f.upstream_output_cost_per_m_yuan || '0';
              pricingRule.upstream_cached_cost_per_m_yuan = f.upstream_cached_cost_per_m_yuan || '0';
              pricingRule.input_price_per_m_yuan = f.input_price_per_m_yuan || '0';
              pricingRule.output_price_per_m_yuan = f.output_price_per_m_yuan || '0';
              pricingRule.cached_price_per_m_yuan = f.cached_price_per_m_yuan || '0';
              pricingRule.fallback_price_yuan = f.fallback_price_yuan || '0.05';
            } else if (f.mode === 'fixed') {
              pricingRule.upstream_cost_yuan = f.upstream_cost_yuan || '0';
              pricingRule.base_price_yuan = f.base_price_yuan || '0';
            } else if (f.mode === 'char') {
              pricingRule.upstream_cost_per_k_chars_yuan = f.upstream_cost_per_k_chars_yuan || '0';
              pricingRule.price_per_k_chars_yuan = f.price_per_k_chars_yuan || '0';
              pricingRule.min_charge_yuan = f.min_charge_yuan || '0.01';
            } else {
              pricingRule.rules = f.rules.map((r) => ({
                resolution: r.resolution.trim() || '720p',
                duration_sec: Number(r.duration_sec) || 5,
                upstream_cost_yuan: r.upstream_cost_yuan || '0',
                price_yuan: r.price_yuan || '0',
                min_tier_level: Number(r.min_tier_level) || 0,
              }));
            }

            saveModelMutation.mutate({
              model_key: f.model_key.trim(),
              display_name: f.display_name.trim(),
              media_type: f.media_type,
              provider_code: f.provider_code.trim() || 'openai',
              min_tier_level: Number(f.min_tier_level) || 0,
              sort_order: Number(f.sort_order) || 10,
              is_active: f.is_active,
              independent_pricing: f.independent_pricing,
              follow_default_multiplier: !f.independent_pricing,
              custom_multiplier: f.custom_multiplier.trim() || null,
              pricing_rule: pricingRule,
            });
          }}
        >
          {editing.isNew && (benchmarksQuery.data?.length ?? 0) > 0 && (
            <Field id="bm-fill" label="从公开模型基准库一键填充成本与参数 (可选)">
              <Combobox
                label="搜索公开基准模型（如 gpt-4.1 / claude-sonnet-4 / seedance / flux）…"
                value=""
                options={(benchmarksQuery.data ?? []).map((b) => ({
                  value: b.model_key,
                  label: `${b.display_name} (${b.model_key}) · ${b.vendor}`,
                }))}
                onChange={(key) => {
                  const bm = benchmarksQuery.data?.find((b) => b.model_key === key);
                  if (!bm) return;
                  const mult = resolveEffectiveModalityMultiplier(bm.modality);
                  setEditing({
                    ...editing,
                    form: applyMultiplierToForm({
                      ...editing.form,
                      model_key: bm.model_key,
                      display_name: bm.display_name,
                      media_type: bm.modality,
                      provider_code: bm.vendor.toLowerCase(),
                      mode: bm.pricing_mode,
                      upstream_cost_yuan: bm.upstream_cost_yuan || '0.10',
                      upstream_input_cost_per_m_yuan: bm.upstream_input_cost_per_m_yuan || '0',
                      upstream_output_cost_per_m_yuan: bm.upstream_output_cost_per_m_yuan || '0',
                      upstream_cached_cost_per_m_yuan: bm.upstream_cached_cost_per_m_yuan || '0',
                      upstream_cost_per_k_chars_yuan: bm.upstream_cost_per_k_chars_yuan || '0',
                      rules:
                        bm.matrix_costs && bm.matrix_costs.length > 0
                          ? bm.matrix_costs.map((r) => ({
                              ...r,
                              price_yuan: calcSalePriceFromMultiplier(r.upstream_cost_yuan, mult, 4),
                            }))
                          : editing.form.rules,
                    }),
                  });
                  toast.success(`已填充 ${bm.display_name} 基准采购成本并按 ${mult}x 倍率推算售价`);
                }}
              />
            </Field>
          )}

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-4">
            <Field id="m-key" label="模型唯一标识 (model_key)" required>
              <Input
                id="m-key"
                disabled={!editing.isNew}
                placeholder="如 gpt-4.1 / seedance-1.5-pro"
                value={editing.form.model_key}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, model_key: e.target.value } })}
              />
            </Field>
            <Field id="m-name" label="前端展示名称" required>
              <Input
                id="m-name"
                placeholder="如 GPT-4.1 旗舰推理"
                value={editing.form.display_name}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, display_name: e.target.value } })}
              />
            </Field>
            <Field id="m-mod" label="所属模态">
              <Select
                id="m-mod"
                value={editing.form.media_type}
                options={MODALITY_TABS.map((m) => ({ value: m.key, label: m.label }))}
                onValueChange={(next) => {
                  const defaultMode = MODALITY_TABS.find((m) => m.key === next)?.defaultPricingMode ?? editing.form.mode;
                  setEditing({
                    ...editing,
                    form: { ...editing.form, media_type: next, mode: defaultMode },
                  });
                }}
              />
            </Field>
            <Field id="m-provider" label="渠道路由编码 (provider_code)">
              <Input
                id="m-provider"
                placeholder="如 openai / volc_ark"
                value={editing.form.provider_code}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, provider_code: e.target.value } })}
              />
            </Field>
          </div>

          {/* Upgraded Pricing Strategy & Independent Lock Bar */}
          <div className="grid grid-cols-1 gap-4 rounded-xl border border-solid border-primary/25 bg-accent/35 p-4 sm:grid-cols-3">
            <div className="sm:col-span-2">
              <label className="flex items-center gap-2.5 text-sm font-semibold text-foreground">
                <Switch
                  checked={editing.form.independent_pricing}
                  onCheckedChange={(v) =>
                    setEditing({ ...editing, form: { ...editing.form, independent_pricing: v } })
                  }
                />
                独立锁价 (independent_pricing)
              </label>
              <p className="mt-1 mb-0 text-xs leading-relaxed text-muted-foreground">
                开启后锁定当前自定义销售价（Sale），同步外部公开/New API 报价时<strong>只更新上游采购成本（Cost）绝不覆盖售价</strong>；关闭时自动继承「
                {resolveEffectiveModalityMultiplier(editing.form.media_type)}x」模态/全局倍率联动推算售价。
              </p>
            </div>
            <div className="flex flex-col justify-between gap-2">
              <Field id="m-mode" label="计价维度模式">
                <Select
                  id="m-mode"
                  value={editing.form.mode}
                  options={[
                    { value: 'token', label: 'Token 计价 (输入/输出/缓存命中)' },
                    { value: 'fixed', label: '按次固定单价 (生图/音乐/识别)' },
                    { value: 'matrix', label: '分辨率 × 时长矩阵 (生视频/生图)' },
                    { value: 'char', label: '按千字符计价 (TTS 语音合成)' },
                  ]}
                  onValueChange={(v) => setEditing({ ...editing, form: { ...editing.form, mode: v } })}
                />
              </Field>
            </div>
          </div>

          <div className="flex flex-wrap items-end justify-between gap-3">
            <div className="w-60">
              <Field id="m-custom-mult" label="单模型倍率辅助推算 (可选)" hint={`留空使用模态生效倍率 ${resolveEffectiveModalityMultiplier(editing.form.media_type)}x`}>
                <Input
                  id="m-custom-mult"
                  placeholder={resolveEffectiveModalityMultiplier(editing.form.media_type)}
                  value={editing.form.custom_multiplier}
                  onChange={(e) => setEditing({ ...editing, form: { ...editing.form, custom_multiplier: e.target.value } })}
                />
              </Field>
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                setEditing({
                  ...editing,
                  form: applyMultiplierToForm(editing.form),
                })
              }
            >
              <Calculator />
              按采购成本 × 倍率自动重算下方售价
            </Button>
          </div>

          {/* Mode-Specific Cost & Sale Inputs */}
          {editing.form.mode === 'token' && (
            <div className="grid grid-cols-1 gap-4 rounded-xl border border-solid border-border p-4 sm:grid-cols-3">
              <Field id="tk-in-cost" label="上游输入成本 (¥ / 1M Tokens)">
                <Input
                  id="tk-in-cost"
                  value={editing.form.upstream_input_cost_per_m_yuan}
                  onChange={(e) =>
                    setEditing({ ...editing, form: { ...editing.form, upstream_input_cost_per_m_yuan: e.target.value } })
                  }
                />
              </Field>
              <Field id="tk-out-cost" label="上游输出成本 (¥ / 1M Tokens)">
                <Input
                  id="tk-out-cost"
                  value={editing.form.upstream_output_cost_per_m_yuan}
                  onChange={(e) =>
                    setEditing({ ...editing, form: { ...editing.form, upstream_output_cost_per_m_yuan: e.target.value } })
                  }
                />
              </Field>
              <Field id="tk-cache-cost" label="上游缓存命中成本 (¥ / 1M Cached)">
                <Input
                  id="tk-cache-cost"
                  value={editing.form.upstream_cached_cost_per_m_yuan}
                  onChange={(e) =>
                    setEditing({ ...editing, form: { ...editing.form, upstream_cached_cost_per_m_yuan: e.target.value } })
                  }
                />
              </Field>

              <Field id="tk-in-sale" label="输入销售单价 (¥ / 1M Tokens)" required>
                <Input
                  id="tk-in-sale"
                  value={editing.form.input_price_per_m_yuan}
                  onChange={(e) =>
                    setEditing({ ...editing, form: { ...editing.form, input_price_per_m_yuan: e.target.value } })
                  }
                />
              </Field>
              <Field id="tk-out-sale" label="输出销售单价 (¥ / 1M Tokens)" required>
                <Input
                  id="tk-out-sale"
                  value={editing.form.output_price_per_m_yuan}
                  onChange={(e) =>
                    setEditing({ ...editing, form: { ...editing.form, output_price_per_m_yuan: e.target.value } })
                  }
                />
              </Field>
              <Field id="tk-cache-sale" label="缓存命中销售单价 (¥ / 1M Cached)" hint="CachedTokens 独立优惠计价">
                <Input
                  id="tk-cache-sale"
                  value={editing.form.cached_price_per_m_yuan}
                  onChange={(e) =>
                    setEditing({ ...editing, form: { ...editing.form, cached_price_per_m_yuan: e.target.value } })
                  }
                />
              </Field>
            </div>
          )}

          {editing.form.mode === 'fixed' && (
            <div className="grid grid-cols-1 gap-4 rounded-xl border border-solid border-border p-4 sm:grid-cols-2">
              <Field id="fx-cost" label="上游单次采购成本 (¥ / 次)">
                <Input
                  id="fx-cost"
                  value={editing.form.upstream_cost_yuan}
                  onChange={(e) => setEditing({ ...editing, form: { ...editing.form, upstream_cost_yuan: e.target.value } })}
                />
              </Field>
              <Field id="fx-sale" label="单次销售价 (¥ / 次)" required>
                <Input
                  id="fx-sale"
                  value={editing.form.base_price_yuan}
                  onChange={(e) => setEditing({ ...editing, form: { ...editing.form, base_price_yuan: e.target.value } })}
                />
              </Field>
            </div>
          )}

          {editing.form.mode === 'char' && (
            <div className="grid grid-cols-1 gap-4 rounded-xl border border-solid border-border p-4 sm:grid-cols-3">
              <Field id="ch-cost" label="上游千字采购成本 (¥ / 1k 字符)">
                <Input
                  id="ch-cost"
                  value={editing.form.upstream_cost_per_k_chars_yuan}
                  onChange={(e) =>
                    setEditing({ ...editing, form: { ...editing.form, upstream_cost_per_k_chars_yuan: e.target.value } })
                  }
                />
              </Field>
              <Field id="ch-sale" label="千字销售价 (¥ / 1k 字符)" required>
                <Input
                  id="ch-sale"
                  value={editing.form.price_per_k_chars_yuan}
                  onChange={(e) =>
                    setEditing({ ...editing, form: { ...editing.form, price_per_k_chars_yuan: e.target.value } })
                  }
                />
              </Field>
              <Field id="ch-min" label="单次最低起扣额 (¥)">
                <Input
                  id="ch-min"
                  value={editing.form.min_charge_yuan}
                  onChange={(e) => setEditing({ ...editing, form: { ...editing.form, min_charge_yuan: e.target.value } })}
                />
              </Field>
            </div>
          )}

          {editing.form.mode === 'matrix' && (
            <div className="grid gap-3 rounded-xl border border-solid border-border p-4">
              <div className="flex items-center justify-between">
                <span className="text-sm font-semibold">分辨率 × 时长阶梯报价矩阵</span>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    setEditing({
                      ...editing,
                      form: {
                        ...editing.form,
                        rules: [
                          ...editing.form.rules,
                          { resolution: '1080p', duration_sec: 10, upstream_cost_yuan: '2.00', price_yuan: '4.00', min_tier_level: 0 },
                        ],
                      },
                    })
                  }
                >
                  <Plus />
                  新增规格行
                </Button>
              </div>
              {editing.form.rules.map((row, idx) => (
                <div key={idx} className="grid grid-cols-2 items-end gap-2.5 sm:grid-cols-[1.2fr_0.8fr_1fr_1fr_auto]">
                  <Field id={`mx-res-${idx}`} label="分辨率">
                    <Select
                      id={`mx-res-${idx}`}
                      value={row.resolution}
                      options={
                        resolutionOptions.some((o) => o.value === row.resolution)
                          ? resolutionOptions
                          : [{ value: row.resolution, label: row.resolution }, ...resolutionOptions]
                      }
                      onValueChange={(v) => {
                        const next = [...editing.form.rules];
                        next[idx] = { ...next[idx], resolution: v };
                        setEditing({ ...editing, form: { ...editing.form, rules: next } });
                      }}
                    />
                  </Field>
                  <Field id={`mx-dur-${idx}`} label="时长 (秒)">
                    <Input
                      id={`mx-dur-${idx}`}
                      type="number"
                      min={0}
                      value={String(row.duration_sec)}
                      onChange={(e) => {
                        const next = [...editing.form.rules];
                        next[idx] = { ...next[idx], duration_sec: Number(e.target.value) || 0 };
                        setEditing({ ...editing, form: { ...editing.form, rules: next } });
                      }}
                    />
                  </Field>
                  <Field id={`mx-cost-${idx}`} label="采购成本 (¥)">
                    <Input
                      id={`mx-cost-${idx}`}
                      value={row.upstream_cost_yuan}
                      onChange={(e) => {
                        const next = [...editing.form.rules];
                        next[idx] = { ...next[idx], upstream_cost_yuan: e.target.value };
                        setEditing({ ...editing, form: { ...editing.form, rules: next } });
                      }}
                    />
                  </Field>
                  <Field id={`mx-sale-${idx}`} label="销售价 (¥)">
                    <Input
                      id={`mx-sale-${idx}`}
                      value={row.price_yuan}
                      onChange={(e) => {
                        const next = [...editing.form.rules];
                        next[idx] = { ...next[idx], price_yuan: e.target.value };
                        setEditing({ ...editing, form: { ...editing.form, rules: next } });
                      }}
                    />
                  </Field>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="text-destructive pointer-fine:size-9"
                    disabled={editing.form.rules.length <= 1}
                    aria-label="删除规格行"
                    onClick={() => {
                      const next = editing.form.rules.filter((_, i) => i !== idx);
                      setEditing({ ...editing, form: { ...editing.form, rules: next } });
                    }}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </div>
              ))}
            </div>
          )}

          {marginWarnings.length > 0 && (
            <div className="rounded-xl border border-solid border-warning/22 bg-warning/10 p-3 text-xs text-warning">
              <div className="mb-1 flex items-center gap-1.5 font-semibold">
                <AlertTriangle className="size-4" />
                最高等级会员折扣（85 折）毛利倒挂预警：
              </div>
              {marginWarnings.map((w) => (
                <div key={w.label}>
                  · {w.label}：采购成本 {w.costYuan}，折后实收 {w.discountedPriceYuan}（单笔倒挂 -{w.lossYuan}）
                </div>
              ))}
            </div>
          )}

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Field id="m-tier" label="最低可用会员等级 (0=全员)">
              <Input
                id="m-tier"
                type="number"
                min={0}
                max={10}
                value={editing.form.min_tier_level}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, min_tier_level: e.target.value } })}
              />
            </Field>
            <Field id="m-sort" label="排序权重">
              <Input
                id="m-sort"
                type="number"
                value={editing.form.sort_order}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, sort_order: e.target.value } })}
              />
            </Field>
            <label className="flex items-center gap-2.5 self-end pb-2 text-sm font-medium">
              <Switch
                checked={editing.form.is_active}
                onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, is_active: v } })}
              />
              立即在客户端模型目录上架
            </label>
          </div>
        </FormDialog>
      )}
    </>
  );
}
