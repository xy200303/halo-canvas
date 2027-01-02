import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { ColumnDef } from '@tanstack/react-table';
import {
  FileTextIcon,
  HeadsetIcon,
  ImageIcon,
  Lock,
  MicIcon,
  PencilLineIcon,
  PlusIcon,
  SquarePlayIcon,
  Volume2Icon,
  ZapIcon,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage, queryClient } from '@/api/client';
import { AiBrandIcon } from '@/components/AiBrandIcon';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Switch } from '@/components/ui/switch';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import {
  FALLBACK_PROTOCOLS,
  MODALITIES,
  type ModalityKey,
  type ModelCatalogDTO,
  type PresetsCatalogDTO,
  type PricingRuleDTO,
  type PricingSyncConfigDTO,
  type ProviderAccountDTO,
  type ProviderProbeResultDTO,
  type PublicModelBenchmarkDTO,
  formatPriceSourceLabel,
  formatTokenCountShort,
  isModalityKey,
  isModelIndependentPricing,
  normalizeModalityKey,
} from '@/shared/modelPresets';
import { formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';
import { ModelEditorModal } from './ModelEditorModal';
import { ModelIntegrationModal } from './ModelIntegrationModal';
import { PriceSyncModal } from './PriceSyncModal';
import { PricingRulesSheet } from './PricingRulesSheet';

interface Props {
  defaultView: 'catalog' | 'providers';
}

const MODALITY_ICONS: Record<ModalityKey, React.ReactNode> = {
  text: <FileTextIcon />,
  image: <ImageIcon />,
  video: <SquarePlayIcon />,
  tts: <Volume2Icon />,
  music: <HeadsetIcon />,
  asr: <MicIcon />,
};

function summarizeRule(rule: PricingRuleDTO | undefined, side: 'sale' | 'cost'): string {
  if (!rule) return '—';
  if (rule.mode === 'token') {
    const inp = side === 'sale' ? rule.input_price_per_m_yuan : rule.upstream_input_cost_per_m_yuan;
    const out = side === 'sale' ? rule.output_price_per_m_yuan : rule.upstream_output_cost_per_m_yuan;
    const cached = side === 'sale' ? rule.cached_price_per_m_yuan : rule.upstream_cached_cost_per_m_yuan;
    const parts = [formatYuan(inp), formatYuan(out)];
    if (cached && toDecimal(cached).gt(0)) parts.push(formatYuan(cached));
    return `${parts.join(' / ')} / 1M`;
  }
  if (rule.mode === 'fixed') {
    const val = side === 'sale' ? rule.base_price_yuan : rule.upstream_cost_yuan;
    return `${formatYuan(val)} / 次`;
  }
  if (rule.mode === 'char') {
    const val = side === 'sale' ? rule.price_per_k_chars_yuan : rule.upstream_cost_per_k_chars_yuan;
    return `${formatYuan(val)} / 千字`;
  }
  const rows = rule.rules ?? [];
  if (!rows.length) return '—';
  const first = rows[0];
  const val = side === 'sale' ? first.price_yuan : first.upstream_cost_yuan;
  return `${first.resolution}·${first.duration_sec}s ${formatYuan(val)}`;
}

function computeEffectiveMultipliers(cfg?: PricingSyncConfigDTO): Record<ModalityKey, string> {
  const globalVal = cfg?.global_multiplier && toDecimal(cfg.global_multiplier).gt(0)
    ? toDecimal(cfg.global_multiplier).toFixed(2)
    : '2.00';
  const pick = (raw?: string) => (raw && toDecimal(raw).gt(0) ? toDecimal(raw).toFixed(2) : globalVal);
  return {
    text: pick(cfg?.text_multiplier),
    image: pick(cfg?.image_multiplier),
    video: pick(cfg?.video_multiplier),
    tts: pick(cfg?.tts_multiplier),
    music: pick(cfg?.music_multiplier),
    asr: pick(cfg?.asr_multiplier),
  };
}

export function ModelStudio({ defaultView }: Props) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { search, updateSearch } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('models:write'));

  const rawMod = search.modality || search.cat_modality || search.prov_modality;
  const kind: ModalityKey = isModalityKey(rawMod) ? rawMod : 'text';
  const view: 'catalog' | 'providers' =
    search.view === 'providers' || search.view === 'catalog' ? search.view : defaultView;
  const isProvidersView = view === 'providers';

  const [busyAction, setBusyAction] = useState(false);
  const [probingId, setProbingId] = useState<string | null>(null);
  const [providerEditor, setProviderEditor] = useState<ProviderAccountDTO | null | undefined>(undefined);
  const [modelEditor, setModelEditor] = useState<ModelCatalogDTO | null | undefined>(undefined);

  const presetsQuery = useQuery({
    queryKey: ['admin-models-presets', sessionKey],
    queryFn: () => adminRequest<PresetsCatalogDTO>('/admin/api/v1/models/presets'),
  });

  const modelsQuery = useQuery({
    queryKey: ['admin-models-catalog', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/models', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<ModelCatalogDTO>(raw, 1, 200).items;
    },
  });

  const providersQuery = useQuery({
    queryKey: ['admin-models-providers', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/providers', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<ProviderAccountDTO>(raw, 1, 200).items;
    },
  });

  const pricingCfgQuery = useQuery({
    queryKey: ['admin-models-pricing-config', sessionKey],
    queryFn: () => adminRequest<PricingSyncConfigDTO>('/admin/api/v1/models/pricing-config'),
  });

  const benchmarksQuery = useQuery({
    queryKey: ['admin-models-benchmarks', sessionKey],
    enabled: modelEditor !== undefined,
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/models/public-benchmarks', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<PublicModelBenchmarkDTO>(raw, 1, 200).items;
    },
  });

  const models = useMemo(() => modelsQuery.data ?? [], [modelsQuery.data]);
  const providers = useMemo(() => providersQuery.data ?? [], [providersQuery.data]);
  const protocols = presetsQuery.data?.protocols?.length ? presetsQuery.data.protocols : FALLBACK_PROTOCOLS;
  const pricingCfg = pricingCfgQuery.data;
  const effectiveMultipliers = useMemo(() => computeEffectiveMultipliers(pricingCfg), [pricingCfg]);

  const loading = modelsQuery.isFetching || providersQuery.isFetching;
  const error =
    modelsQuery.error instanceof Error
      ? modelsQuery.error.message
      : providersQuery.error instanceof Error
        ? providersQuery.error.message
        : null;
  const busy = loading || busyAction || Boolean(error);

  async function reloadAll() {
    await Promise.all([
      modelsQuery.refetch(),
      providersQuery.refetch(),
      pricingCfgQuery.refetch(),
    ]);
  }

  function switchModality(nextKind: ModalityKey) {
    const nextSearch: Record<string, string> = { ...search };
    for (const k of Object.keys(nextSearch)) {
      if (/^(mdl|prv|cat|prov)_/.test(k)) delete nextSearch[k];
    }
    nextSearch.modality = nextKind;
    updateSearch(nextSearch);
  }

  function switchView(targetView: 'catalog' | 'providers') {
    const targetPath = targetView === 'providers' ? '/models/providers' : '/models/catalog';
    void navigate({
      to: targetPath,
      search: { modality: kind },
    });
  }

  async function toggleModelActive(item: ModelCatalogDTO, nextActive: boolean) {
    if (!canWrite || busy) return;
    setBusyAction(true);
    try {
      await adminRequest('/admin/api/v1/models', {
        method: 'POST',
        body: {
          ...item,
          is_active: nextActive,
        },
      });
      toast.success(t('common.savedSuccess'));
      await modelsQuery.refetch();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusyAction(false);
    }
  }

  async function toggleProviderActive(item: ProviderAccountDTO, nextActive: boolean) {
    if (!canWrite || busy) return;
    setBusyAction(true);
    try {
      await adminRequest('/admin/api/v1/providers', {
        method: 'POST',
        body: {
          id: item.id,
          modality: item.modality,
          provider_code: item.provider_code,
          protocol: item.protocol,
          vendor_preset: item.vendor_preset,
          name: item.name,
          base_url: item.base_url,
          priority: item.priority ?? 10,
          weight: item.weight ?? 100,
          qps_limit: item.qps_limit ?? 20,
          cost_factor: item.cost_factor ? String(item.cost_factor) : '1.00',
          supported_models: item.supported_models ?? [],
          model_mapping: item.model_mapping ?? {},
          is_active: nextActive,
        },
      });
      toast.success(t('common.savedSuccess'));
      await Promise.all([providersQuery.refetch(), modelsQuery.refetch()]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusyAction(false);
    }
  }

  async function probeSavedChannel(id: string) {
    if (probingId) return;
    setProbingId(id);
    try {
      const res = await adminRequest<ProviderProbeResultDTO>(
        `/admin/api/v1/providers/${encodeURIComponent(id)}/test`,
        { method: 'POST' },
      );
      if (res.reachable) {
        toast.success(
          t('models.probeOkMsg', {
            ms: res.latency_ms,
            count: res.discovered_count ?? 0,
          }),
        );
      } else {
        toast.warning(res.status_text || t('common.actionFailed'));
      }
      await providersQuery.refetch();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setProbingId(null);
    }
  }

  const catalogRows = useMemo(
    () => models.filter((m) => normalizeModalityKey(m.media_type) === kind),
    [kind, models],
  );

  const providerRows = useMemo(
    () =>
      providers.filter((p) => {
        if (normalizeModalityKey(p.modality) === kind) return true;
        return (p.supported_models ?? []).some((mk) => {
          const matched = models.find((m) => m.model_key === mk);
          return matched && normalizeModalityKey(matched.media_type) === kind;
        });
      }),
    [kind, models, providers],
  );

  const protocolName = (code?: string) =>
    protocols.find((p) => p.code === code)?.name ?? code ?? '—';

  const modalityTitle = t(`models.modality_${kind}`);

  const modelColumns = useMemo<ColumnDef<ModelCatalogDTO>[]>(() => {
    const cols: ColumnDef<ModelCatalogDTO>[] = [
      {
        id: 'display_name',
        accessorKey: 'display_name',
        header: t('models.colDisplayName'),
        enableSorting: true,
        size: 210,
        cell: ({ row: { original: item } }) => (
          <div className="flex min-w-0 items-center gap-2.5">
            <AiBrandIcon modelOrName={item.model_key} protocol={item.protocol || item.provider_code} size={20} />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-1.5">
                <strong className="truncate font-medium text-foreground">{item.display_name}</strong>
                {item.min_tier_level > 0 && (
                  <Badge tone="purple">Lv.{item.min_tier_level}+</Badge>
                )}
              </div>
              <RecordId full value={item.model_key} label={t('models.colModelKey')} />
            </div>
          </div>
        ),
      },
    ];

    if (kind === 'text') {
      cols.push({
        id: 'context_window_tokens',
        accessorKey: 'context_window_tokens',
        header: t('models.colContextWindow'),
        enableSorting: true,
        size: 112,
        cell: ({ row: { original: item } }) => {
          const cw = item.context_window_tokens ?? item.pricing_rule?.context_window_tokens ?? 131072;
          const mo = item.max_output_tokens_cap ?? item.pricing_rule?.max_output_tokens_cap ?? 8192;
          return (
            <div className="tabular-nums">
              <strong className="block font-medium">{item.context_window || formatTokenCountShort(cw)}</strong>
              <span className="block text-xs text-muted-foreground">
                {t('models.maxOutShort', { value: formatTokenCountShort(mo) })}
              </span>
            </div>
          );
        },
      });
    }

    cols.push(
      {
        id: 'strategy',
        header: t('models.colStrategy'),
        size: 128,
        cell: ({ row: { original: item } }) => {
          const independent = isModelIndependentPricing(item);
          const srcInfo = formatPriceSourceLabel(item.price_sync_source);
          return (
            <div>
              <span className={independent ? 'font-medium text-warning' : 'font-medium text-primary'}>
                {independent ? (
                  <>
                    <Lock className="mr-1 inline size-3" />
                    {t('models.strategyLocked')}
                  </>
                ) : (
                  `${t('models.strategyFollow')} ${effectiveMultipliers[kind]}×`
                )}
              </span>
              <span className="mt-0.5 block text-xs text-muted-foreground">{srcInfo.text}</span>
            </div>
          );
        },
      },
      {
        id: 'price',
        header:
          t('models.colSaleAndCost') + (kind === 'text' ? ` · ${t('models.rateOrderHint')}` : ''),
        size: kind === 'text' ? 225 : 180,
        cell: ({ row: { original: item } }) => (
          <div className="tabular-nums">
            <strong className="font-medium text-foreground">{summarizeRule(item.pricing_rule, 'sale')}</strong>
            <div className="text-xs text-muted-foreground">
              {t('models.costShort')} {summarizeRule(item.pricing_rule, 'cost')}
            </div>
            {item.pricing_rule?.mode === 'matrix' && (item.pricing_rule.rules?.length ?? 0) > 1 && (
              <div className="text-xs text-primary">
                {t('models.matrixTierCount', { count: item.pricing_rule.rules?.length ?? 0 })}
              </div>
            )}
          </div>
        ),
      },
      {
        id: 'channels',
        header: t('models.colBoundChannels'),
        size: 145,
        cell: ({ row: { original: item } }) => {
          const bound = item.bound_channels ?? [];
          if (!bound.length) {
            return <span className="text-xs text-warning">{t('models.noChannelBound')}</span>;
          }
          return (
            <div className="flex flex-wrap gap-1">
              {bound.slice(0, 2).map((ch) => (
                <span
                  key={ch.id}
                  className="inline-flex items-center gap-1 rounded bg-muted px-1.5 py-0.5 text-xs"
                  title={`${ch.name} (P${ch.priority} · W${ch.weight})`}
                >
                  <span
                    className={`size-1.5 rounded-full ${
                      ch.health_status === 'healthy'
                        ? 'bg-success'
                        : ch.health_status === 'cooldown'
                          ? 'bg-warning'
                          : 'bg-muted-foreground'
                    }`}
                  />
                  <span className="max-w-28 truncate">{ch.name}</span>
                </span>
              ))}
              {bound.length > 2 && (
                <span className="rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">
                  +{bound.length - 2}
                </span>
              )}
            </div>
          );
        },
      },
      {
        id: 'is_active',
        accessorKey: 'is_active',
        header: t('models.colActive'),
        size: 72,
        cell: ({ row: { original: item } }) => (
          <Switch
            aria-label={`${item.display_name} · ${t('models.colActive')}`}
            checked={item.is_active}
            disabled={!canWrite || busy}
            onCheckedChange={(checked) => void toggleModelActive(item, checked)}
          />
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        enableHiding: false,
        size: canWrite ? 175 : 84,
        cell: ({ row: { original: item } }) => {
          const cw = item.context_window_tokens ?? item.pricing_rule?.context_window_tokens ?? 131072;
          const mo = item.max_output_tokens_cap ?? item.pricing_rule?.max_output_tokens_cap ?? 8192;
          const caps = item.capabilities?.text_capabilities ?? [];
          return (
            <div className="flex flex-wrap items-center justify-center gap-2">
              <RecordDetails
                title={item.display_name}
                fields={[
                  [t('models.colModelKey'), item.model_key],
                  [t('models.modalityLabel'), modalityTitle],
                  [t('models.wireProtocol'), protocolName(item.protocol || item.provider_code)],
                  ...(kind === 'text'
                    ? ([
                        [
                          t('models.colContextWindow'),
                          `${formatTokenCountShort(cw)} (${cw.toLocaleString()} tokens)`,
                        ],
                        [
                          t('models.maxOutputTokensCap'),
                          `${formatTokenCountShort(mo)} (${mo.toLocaleString()} tokens)`,
                        ],
                        [
                          t('models.capabilitiesLabel'),
                          caps.length ? caps.map((c) => t(`models.cap_${c}`)).join(' · ') : '—',
                        ],
                      ] as [string, string][])
                    : []),
                  [t('models.saleShort'), summarizeRule(item.pricing_rule, 'sale')],
                  [t('models.costShort'), summarizeRule(item.pricing_rule, 'cost')],
                  [
                    t('models.colBoundChannels'),
                    (item.bound_channels ?? []).map((c) => c.name).join(' · ') || t('models.noChannelBound'),
                  ],
                  [t('models.rpmLimitLabel'), String(item.rpm_limit ?? 120)],
                ]}
              />
              {canWrite && (
                <>
                  <Button
                    variant="link"
                    size="link"
                    disabled={busy}
                    onClick={() => setModelEditor(item)}
                  >
                    <PencilLineIcon />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton
                    disabled={busy}
                    description={`${item.display_name} (${item.model_key})`}
                    onDelete={async () => {
                      await adminRequest(`/admin/api/v1/models/${encodeURIComponent(item.model_key)}`, {
                        method: 'DELETE',
                      });
                      toast.success(t('common.actionSuccess'));
                      await Promise.all([
                        queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] }),
                        queryClient.invalidateQueries({ queryKey: ['admin-models-providers'] }),
                      ]);
                    }}
                  />
                </>
              )}
            </div>
          );
        },
      },
    );

    return cols;
  }, [busy, canWrite, effectiveMultipliers, kind, modalityTitle, protocols, t]);

  const providerColumns = useMemo<ColumnDef<ProviderAccountDTO>[]>(
    () => [
      {
        id: 'name',
        accessorKey: 'name',
        header: t('models.channelName'),
        enableSorting: true,
        size: 180,
        cell: ({ row: { original: item } }) => (
          <div className="flex min-w-0 items-center gap-2.5">
            <AiBrandIcon
              brand={item.vendor_preset || item.provider_code}
              modelOrName={item.name}
              protocol={item.protocol}
              size={19}
            />
            <div className="min-w-0">
              <strong className="block truncate font-medium text-foreground">{item.name}</strong>
              <span className="block truncate font-mono text-xs text-muted-foreground">
                {item.provider_code}
              </span>
            </div>
          </div>
        ),
      },
      {
        id: 'protocol',
        accessorKey: 'protocol',
        header: t('models.wireProtocol'),
        size: 160,
        cell: ({ row: { original: item } }) => (
          <span className="text-xs">{protocolName(item.protocol || item.provider_code)}</span>
        ),
      },
      {
        id: 'base_url',
        accessorKey: 'base_url',
        header: t('models.baseUrl'),
        size: 195,
        cell: ({ row: { original: item } }) => (
          <div className="min-w-0 text-xs">
            <span className="block truncate font-mono" title={item.base_url}>
              {item.base_url}
            </span>
            <span className="text-muted-foreground">
              {item.masked_api_key || '****'}
              {(item.key_count ?? 1) > 1 ? ` · ${item.key_count} keys` : ''}
            </span>
          </div>
        ),
      },
      {
        id: 'supported_models',
        header: t('models.supportedModels'),
        size: 175,
        cell: ({ row: { original: item } }) => {
          const list = item.supported_models ?? [];
          if (!list.length) return <span className="text-xs text-muted-foreground">—</span>;
          return (
            <div className="flex max-h-20 flex-wrap gap-1 overflow-y-auto">
              {list.map((code) => (
                <span key={code} className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">
                  {code}
                </span>
              ))}
            </div>
          );
        },
      },
      {
        id: 'routing',
        header: t('models.colRoutingHealth'),
        size: 125,
        cell: ({ row: { original: item } }) => (
          <div className="text-xs tabular-nums">
            <div className="flex items-center gap-1.5">
              <span
                className={`size-2 rounded-full ${
                  item.health_status === 'healthy'
                    ? 'bg-success'
                    : item.health_status === 'cooldown'
                      ? 'bg-warning'
                      : 'bg-muted-foreground'
                }`}
              />
              <span>
                P{item.priority ?? 10} · W{item.weight ?? 100}
              </span>
            </div>
            {(item.avg_latency_ms ?? 0) > 0 && (
              <span className="text-muted-foreground">{item.avg_latency_ms} ms</span>
            )}
          </div>
        ),
      },
      {
        id: 'is_active',
        accessorKey: 'is_active',
        header: t('common.status'),
        size: 72,
        cell: ({ row: { original: item } }) => (
          <Switch
            aria-label={`${item.name} · ${t('common.status')}`}
            checked={item.is_active}
            disabled={!canWrite || busy}
            onCheckedChange={(checked) => void toggleProviderActive(item, checked)}
          />
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        enableHiding: false,
        size: canWrite ? 200 : 125,
        cell: ({ row: { original: item } }) => (
          <div className="flex flex-wrap items-center justify-center gap-2">
            <Button
              variant="link"
              size="link"
              disabled={busy || Boolean(probingId)}
              onClick={() => void probeSavedChannel(item.id)}
            >
              <ZapIcon />
              {probingId === item.id ? t('common.loading') : t('models.testShortBtn')}
            </Button>
            <RecordDetails
              title={item.name}
              fields={[
                [t('models.wireProtocol'), protocolName(item.protocol || item.provider_code)],
                [t('models.baseUrl'), item.base_url],
                [t('models.apiKeyPoolLabel'), item.masked_api_key || '****'],
                [
                  t('models.colRoutingHealth'),
                  `P${item.priority ?? 10} · W${item.weight ?? 100} · QPS ${item.qps_limit ?? 20}`,
                ],
                [t('models.supportedModels'), (item.supported_models ?? []).join(' · ') || '—'],
              ]}
            />
            {canWrite && (
              <>
                <Button
                  variant="link"
                  size="link"
                  disabled={busy}
                  onClick={() => setProviderEditor(item)}
                >
                  <PencilLineIcon />
                  {t('common.edit')}
                </Button>
                <DeleteButton
                  disabled={busy}
                  description={`${item.name} (${item.base_url})`}
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/providers/${encodeURIComponent(item.id)}`, {
                      method: 'DELETE',
                    });
                    toast.success(t('common.actionSuccess'));
                    await Promise.all([
                      queryClient.invalidateQueries({ queryKey: ['admin-models-providers'] }),
                      queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] }),
                    ]);
                  }}
                />
              </>
            )}
          </div>
        ),
      },
    ],
    [busy, canWrite, probingId, protocols, t],
  );

  const protocolsForCurrentModality = useMemo(
    () => protocols.filter((p) => normalizeModalityKey(p.modality) === kind),
    [kind, protocols],
  );

  return (
    <div className="grid min-w-0 grid-cols-1 gap-4">
      <Tabs value={kind} onValueChange={(val) => switchModality(val as ModalityKey)}>
        <TabsList aria-label={t('models.modalityLabel')} className="flex-wrap">
          {MODALITIES.map((value) => (
            <TabsTrigger key={value} value={value} className="[&_svg]:size-4">
              {MODALITY_ICONS[value]}
              {t(`models.modality_${value}`)}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <Tabs
          value={isProvidersView ? 'providers' : 'catalog'}
          onValueChange={(val) => switchView(val as 'catalog' | 'providers')}
        >
          <TabsList variant="pill">
            <TabsTrigger value="catalog">{t('models.tabCatalog')}</TabsTrigger>
            <TabsTrigger value="providers">{t('models.tabProviders')}</TabsTrigger>
          </TabsList>
        </Tabs>

        {canWrite && !isProvidersView && (
          <div className="flex flex-wrap items-center gap-2">
            <PricingRulesSheet
              config={pricingCfg}
              models={models}
              disabled={busy}
              onRefresh={reloadAll}
            />
            <PriceSyncModal
              key={`${kind}-${effectiveMultipliers[kind]}`}
              kind={kind}
              config={pricingCfg}
              disabled={busy}
              onRefresh={reloadAll}
            />
          </div>
        )}
      </div>

      {isProvidersView ? (
        <DataTable<ProviderAccountDTO>
          key={`prv-${kind}`}
          rowKey="id"
          urlPrefix="prv"
          data={providerRows}
          loading={loading}
          error={error}
          onRefresh={reloadAll}
          exportFileName={`halo_channels_${kind}`}
          title={`${modalityTitle} · ${t('models.tabProviders')}`}
          description={t('models.providersTableHelp')}
          selectionLabel={(row) => row.name}
          filters={[
            {
              name: 'kw',
              label: t('models.searchChannelLabel'),
              placeholder: t('models.searchChannelPlaceholder'),
            },
            {
              name: 'proto',
              label: t('models.wireProtocol'),
              options: protocolsForCurrentModality.map((p) => ({ value: p.code, label: p.name })),
            },
          ]}
          matchFilter={(row, filter) => {
            if (filter.proto && (row.protocol || row.provider_code) !== filter.proto) return false;
            const kw = (filter.kw ?? '').trim().toLowerCase();
            if (!kw) return true;
            return [row.name, row.provider_code, row.base_url, ...(row.supported_models ?? [])]
              .join(' ')
              .toLowerCase()
              .includes(kw);
          }}
          actions={
            canWrite && (
              <Button disabled={busy} onClick={() => setProviderEditor(null)}>
                <PlusIcon />
                {t('models.newChannelBtn', { type: modalityTitle })}
              </Button>
            )
          }
          bulkActions={
            canWrite
              ? (selected, clear) => (
                  <DeleteButton
                    batch
                    disabled={busy}
                    onDelete={async () => {
                      for (const item of selected) {
                        await adminRequest(`/admin/api/v1/providers/${encodeURIComponent(item.id)}`, {
                          method: 'DELETE',
                        });
                      }
                      clear();
                      toast.success(t('common.actionSuccess'));
                      await reloadAll();
                    }}
                  />
                )
              : undefined
          }
          columns={providerColumns}
        />
      ) : (
        <DataTable<ModelCatalogDTO>
          key={`mdl-${kind}`}
          rowKey="model_key"
          urlPrefix="mdl"
          data={catalogRows}
          loading={loading}
          error={error}
          onRefresh={reloadAll}
          exportFileName={`halo_models_${kind}`}
          title={`${modalityTitle} · ${t('models.tabCatalog')}`}
          description={t('models.catalogTableHelp')}
          selectionLabel={(row) => row.display_name}
          filters={[
            {
              name: 'kw',
              label: t('models.searchModelLabel'),
              placeholder: t('models.pullSearchPlaceholder'),
            },
            {
              name: 'strategy',
              label: t('models.colStrategy'),
              options: [
                { value: 'follow', label: t('models.strategyFollow') },
                { value: 'locked', label: t('models.strategyLocked') },
              ],
            },
            {
              name: 'channel_state',
              label: t('models.colBoundChannels'),
              options: [
                { value: 'live', label: t('models.filterHasChannel') },
                { value: 'none', label: t('models.noChannelBound') },
              ],
            },
          ]}
          matchFilter={(row, filter) => {
            if (filter.strategy) {
              const locked = isModelIndependentPricing(row);
              if (filter.strategy === 'locked' && !locked) return false;
              if (filter.strategy === 'follow' && locked) return false;
            }
            if (filter.channel_state === 'live' && !(row.bound_channels?.length)) return false;
            if (filter.channel_state === 'none' && (row.bound_channels?.length ?? 0) > 0) return false;
            const kw = (filter.kw ?? '').trim().toLowerCase();
            if (!kw) return true;
            return [row.model_key, row.display_name, row.provider_code]
              .join(' ')
              .toLowerCase()
              .includes(kw);
          }}
          actions={
            canWrite && (
              <Button disabled={busy} onClick={() => setModelEditor(null)}>
                <PlusIcon />
                {t('models.newModelBtn', { type: modalityTitle })}
              </Button>
            )
          }
          bulkActions={
            canWrite
              ? (selected, clear) => (
                  <DeleteButton
                    batch
                    disabled={busy}
                    onDelete={async () => {
                      for (const item of selected) {
                        await adminRequest(`/admin/api/v1/models/${encodeURIComponent(item.model_key)}`, {
                          method: 'DELETE',
                        });
                      }
                      clear();
                      toast.success(t('common.actionSuccess'));
                      await reloadAll();
                    }}
                  />
                )
              : undefined
          }
          columns={modelColumns}
        />
      )}

      {canWrite && providerEditor !== undefined && (
        <ModelIntegrationModal
          initialKind={kind}
          editingProvider={providerEditor}
          existingModels={models}
          presetsCatalog={presetsQuery.data}
          onClose={() => setProviderEditor(undefined)}
          onSaved={async (nextKind) => {
            if (nextKind !== kind) switchModality(nextKind);
            await reloadAll();
          }}
        />
      )}

      {canWrite && modelEditor !== undefined && (
        <ModelEditorModal
          initialKind={kind}
          editingModel={modelEditor}
          existingModels={models}
          providers={providers}
          benchmarks={benchmarksQuery.data ?? []}
          protocols={protocols}
          effectiveMultipliers={effectiveMultipliers}
          onClose={() => setModelEditor(undefined)}
          onSaved={async (nextKind) => {
            if (nextKind !== kind) switchModality(nextKind);
            await reloadAll();
          }}
        />
      )}
    </div>
  );
}
