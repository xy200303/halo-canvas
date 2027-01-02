import { Autocomplete } from '@base-ui/react/autocomplete';
import { zodResolver } from '@hookform/resolvers/zod';
import { BookIcon, DownloadIcon, ExternalLinkIcon, X, ZapIcon } from 'lucide-react';
import { useMemo, useState } from 'react';
import { Controller, useForm, useWatch } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { z } from 'zod';
import { adminRequest, queryClient } from '@/api/client';
import { AiBrandIcon } from '@/components/AiBrandIcon';
import { AdminDisclosure } from '@/components/admin/AdminDisclosure';
import { SelectionTable } from '@/components/admin/SelectionTable';
import { Field, FormDialog, PasswordInput } from '@/components/common/FormDialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import {
  type ChannelPresetSpecDTO,
  type DiscoveredModelItemDTO,
  FALLBACK_PROTOCOLS,
  MODALITIES,
  type ModalityKey,
  type ModelCatalogDTO,
  type PresetsCatalogDTO,
  type ProtocolSpecDTO,
  type ProviderAccountDTO,
  type ProviderDiscoveryResultDTO,
  type ProviderProbeResultDTO,
  canDiscoverProtocol,
  inferMediaModalityFromCode,
  isModalityKey,
  normalizeModalityKey,
} from '@/shared/modelPresets';

interface Props {
  initialKind: ModalityKey;
  editingProvider: ProviderAccountDTO | null;
  existingModels: ModelCatalogDTO[];
  presetsCatalog?: PresetsCatalogDTO;
  onClose: () => void;
  onSaved: (nextKind: ModalityKey) => Promise<void>;
}

const CUSTOM_PRESET_ID = '__custom__';

function extractUrlOrigin(raw?: string): string | null {
  const trimmed = (raw || '').trim();
  if (!trimmed) return null;
  try {
    const u = new URL(trimmed);
    return `${u.protocol.toLowerCase()}//${u.host.toLowerCase()}`;
  } catch {
    return null;
  }
}

function sameUrlOrigin(a?: string, b?: string): boolean {
  const oa = extractUrlOrigin(a);
  const ob = extractUrlOrigin(b);
  if (oa && ob) return oa === ob;
  return (a || '').trim().replace(/\/+$/, '').toLowerCase() === (b || '').trim().replace(/\/+$/, '').toLowerCase();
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

function formatMappingText(mapping?: Record<string, string>): string {
  return Object.entries(mapping ?? {})
    .map(([k, v]) => `${k}=${v}`)
    .join('\n');
}

const channelSchema = z.object({
  name: z.string().trim().min(1),
  base_url: z.string().trim().min(1),
  api_key: z.string(),
  is_active: z.boolean(),
  provider_code: z.string().trim(),
  priority: z.number().int().min(1).max(1000),
  weight: z.number().int().min(1).max(10000),
  qps_limit: z.number().int().min(1).max(5000),
  cost_factor: z.string().trim().min(1),
  model_mapping_text: z.string(),
});

export function ModelIntegrationModal({
  initialKind,
  editingProvider: current,
  existingModels,
  presetsCatalog,
  onClose,
  onSaved,
}: Props) {
  const { t } = useTranslation();
  const allProtocols: ProtocolSpecDTO[] = presetsCatalog?.protocols?.length
    ? presetsCatalog.protocols
    : FALLBACK_PROTOCOLS;
  const allPresets: ChannelPresetSpecDTO[] = presetsCatalog?.presets ?? [];

  const initialModality: ModalityKey = current && isModalityKey(current.modality) ? current.modality : initialKind;
  const [kind, setKind] = useState<ModalityKey>(initialModality);

  const presetsForKind = useMemo(
    () => allPresets.filter((item) => normalizeModalityKey(item.modality) === kind),
    [allPresets, kind],
  );
  const protocolsForKind = useMemo(() => {
    const list = allProtocols.filter((p) => normalizeModalityKey(p.modality) === kind);
    return list.length ? list : FALLBACK_PROTOCOLS.filter((p) => p.modality === kind);
  }, [allProtocols, kind]);

  const initialPreset = useMemo(() => {
    if (current) {
      return (
        presetsForKind.find(
          (item) =>
            item.id === current.vendor_preset ||
            item.id === current.provider_code ||
            (item.default_base_url &&
              current.base_url.replace(/\/+$/, '').toLowerCase() ===
                item.default_base_url.replace(/\/+$/, '').toLowerCase()),
        ) ?? null
      );
    }
    return presetsForKind[0] ?? null;
  }, [current, presetsForKind]);

  const [presetId, setPresetId] = useState<string>(initialPreset?.id ?? CUSTOM_PRESET_ID);
  const activePreset = useMemo(
    () => presetsForKind.find((item) => item.id === presetId) ?? null,
    [presetId, presetsForKind],
  );

  const defaultProtocol =
    current?.protocol ||
    activePreset?.default_protocol ||
    protocolsForKind[0]?.code ||
    'openai_chat';
  const [protocol, setProtocol] = useState<string>(defaultProtocol);

  const { register, control, setValue, handleSubmit, formState: { errors } } = useForm({
    resolver: zodResolver(channelSchema),
    defaultValues: {
      name: current?.name ?? activePreset?.default_channel_name ?? '',
      base_url: current?.base_url ?? activePreset?.default_base_url ?? 'https://api.openai.com/v1',
      api_key: '',
      is_active: current?.is_active ?? true,
      provider_code: current?.provider_code ?? activePreset?.id ?? defaultProtocol,
      priority: current?.priority ?? 10,
      weight: current?.weight ?? 100,
      qps_limit: current?.qps_limit ?? 20,
      cost_factor: current?.cost_factor ? String(current.cost_factor) : '1.00',
      model_mapping_text: formatMappingText(current?.model_mapping),
    },
  });

  const [name, baseUrl, apiKey] = useWatch({
    control,
    name: ['name', 'base_url', 'api_key'],
  });

  const [codes, setCodes] = useState<string[]>(() =>
    current ? [...(current.supported_models ?? [])] : [...(activePreset?.recommended_models ?? [])],
  );
  const [draftCode, setDraftCode] = useState('');
  const [busy, setBusy] = useState<'' | 'fetch' | 'test' | 'save'>('');
  const [probeStatus, setProbeStatus] = useState<{ ok: boolean; text: string } | null>(null);

  const [pickerOpen, setPickerOpen] = useState(false);
  const [discovered, setDiscovered] = useState<DiscoveredModelItemDTO[]>([]);
  const [pickerSearch, setPickerSearch] = useState('');
  const [pickedIds, setPickedIds] = useState<string[]>([]);

  const codesSet = useMemo(() => new Set(codes), [codes]);
  const changedHost = Boolean(current) && !sameUrlOrigin(baseUrl, current?.base_url);
  const canConnect = Boolean((baseUrl || '').trim()) && (Boolean((apiKey || '').trim()) || (Boolean(current) && !changedHost));
  const discoverSupported = canDiscoverProtocol(protocol);

  const currentProtocolSpec = protocolsForKind.find((p) => p.code === protocol) ?? allProtocols.find((p) => p.code === protocol);
  const recommendedCodes = activePreset?.recommended_models ?? [];
  const autocompletePool = useMemo(() => {
    const catalogCodes = existingModels
      .filter((m) => normalizeModalityKey(m.media_type) === kind)
      .map((m) => m.model_key);
    return [...new Set([...recommendedCodes, ...catalogCodes])].filter((c) => !codesSet.has(c));
  }, [codesSet, existingModels, kind, recommendedCodes]);

  const mismatchedCodes = useMemo(
    () =>
      codes.filter((code) => {
        const inferred = inferMediaModalityFromCode(code);
        return inferred && inferred !== kind && !existingModels.some((m) => m.model_key === code && normalizeModalityKey(m.media_type) === kind);
      }),
    [codes, existingModels, kind],
  );

  const pickerRows = useMemo(() => {
    const kw = pickerSearch.trim().toLowerCase();
    return discovered.filter((item) => {
      if (codesSet.has(item.id)) return false;
      const itemMod = isModalityKey(item.modality) ? item.modality : 'text';
      if (itemMod !== kind && kind !== 'text') return false;
      if (kind === 'text' && itemMod !== 'text') return false;
      if (!kw) return true;
      return `${item.id} ${item.display_name}`.toLowerCase().includes(kw);
    });
  }, [codesSet, discovered, kind, pickerSearch]);

  function applyPresetChoice(nextPresetId: string, nextModality: ModalityKey) {
    setPresetId(nextPresetId);
    setProbeStatus(null);
    const list = allPresets.filter((item) => normalizeModalityKey(item.modality) === nextModality);
    const chosen = list.find((item) => item.id === nextPresetId) ?? null;
    if (chosen) {
      setProtocol(chosen.default_protocol);
      setValue('name', chosen.default_channel_name);
      setValue('base_url', chosen.default_base_url);
      setValue('provider_code', chosen.id);
      setValue('api_key', '');
      if (!current) {
        setCodes([...(chosen.recommended_models ?? [])]);
      }
    } else {
      const fallbackProto =
        allProtocols.find((p) => normalizeModalityKey(p.modality) === nextModality)?.code ?? 'openai_chat';
      setProtocol(fallbackProto);
      if (!current) {
        setValue('name', '');
        setValue('base_url', '');
        setValue('provider_code', fallbackProto);
        setCodes([]);
      }
    }
  }

  function appendCodes(raw: string) {
    const additions = raw
      .split(/[,，\n]/)
      .map((item) => item.trim())
      .filter(Boolean);
    if (additions.length === 0) return;
    setCodes((prev) => [...new Set([...prev, ...additions])]);
    setDraftCode('');
  }

  async function handleDiscover() {
    if (busy || !canConnect || !discoverSupported) return;
    setBusy('fetch');
    setProbeStatus(null);
    try {
      const res = await adminRequest<ProviderDiscoveryResultDTO>('/admin/api/v1/providers/discover', {
        method: 'POST',
        body: {
          provider_id: current?.id || undefined,
          protocol,
          base_url: baseUrl.trim(),
          api_key: apiKey.trim() || undefined,
        },
      });
      setDiscovered(res.models ?? []);
      setPickedIds([]);
      setPickerSearch('');
      setPickerOpen(true);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'));
    } finally {
      setBusy('');
    }
  }

  async function handleProbe() {
    if (busy || !canConnect) return;
    setBusy('test');
    setProbeStatus(null);
    try {
      const res = await adminRequest<ProviderProbeResultDTO>('/admin/api/v1/providers/probe', {
        method: 'POST',
        body: {
          provider_id: current?.id || undefined,
          protocol,
          base_url: baseUrl.trim(),
          api_key: apiKey.trim() || undefined,
          model_keys: codes,
        },
      });
      const unverified = (res.checks ?? []).filter((c) => !c.verified).map((c) => c.model_key);
      if (res.reachable) {
        const baseMsg = t('models.probeOkMsg', {
          ms: res.latency_ms,
          count: res.discovered_count ?? codes.length,
        });
        const suffix = unverified.length
          ? ` · ${t('models.probeMissingModels')}: ${unverified.join(', ')}`
          : '';
        setProbeStatus({ ok: true, text: baseMsg + suffix });
      } else {
        setProbeStatus({ ok: false, text: res.status_text || t('common.actionFailed') });
      }
    } catch (err) {
      setProbeStatus({
        ok: false,
        text: err instanceof Error ? err.message : t('common.actionFailed'),
      });
    } finally {
      setBusy('');
    }
  }

  async function onSubmit(values: z.infer<typeof channelSchema>) {
    if (busy || !canConnect) return;
    let mapping: Record<string, string>;
    try {
      mapping = parseMappingText(values.model_mapping_text);
    } catch {
      toast.error(t('models.invalidMappingFormat'));
      return;
    }

    const finalCodes = draftCode.trim()
      ? [...new Set([...codes, ...draftCode.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean)])]
      : codes;

    setBusy('save');
    try {
      await adminRequest('/admin/api/v1/providers', {
        method: 'POST',
        body: {
          id: current?.id || '',
          modality: kind,
          provider_code: values.provider_code.trim() || activePreset?.id || protocol,
          protocol,
          vendor_preset: presetId === CUSTOM_PRESET_ID ? '' : presetId,
          name: values.name.trim(),
          base_url: values.base_url.trim(),
          api_key: values.api_key.trim() || undefined,
          priority: values.priority,
          weight: values.weight,
          qps_limit: values.qps_limit,
          cost_factor: values.cost_factor.trim() || '1.00',
          supported_models: finalCodes,
          model_mapping: mapping,
          is_active: values.is_active,
        },
      });
      toast.success(t('common.savedSuccess'));
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['admin-models-providers'] }),
        queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] }),
      ]);
      await onSaved(kind);
      onClose();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy('');
    }
  }

  return (
    <>
      <FormDialog
        wide
        title={t(current ? 'models.editChannelTitle' : 'models.addChannelTitle')}
        onClose={onClose}
        busy={Boolean(busy)}
        disabled={!name?.trim() || !canConnect}
        onSubmit={handleSubmit(onSubmit)}
      >
        <fieldset disabled={Boolean(busy)} className="m-0 grid min-w-0 grid-cols-1 gap-4 border-0 p-0">
          <div className="grid items-end gap-3 @lg/form:grid-cols-[1fr_2fr]">
            <Field id="channel-kind" label={t('models.modalityLabel')}>
              <Select
                id="channel-kind"
                value={kind}
                disabled={Boolean(current)}
                options={MODALITIES.map((value) => ({ value, label: t(`models.modality_${value}`) }))}
                onValueChange={(next) => {
                  const nextKind = next as ModalityKey;
                  setKind(nextKind);
                  const firstForNext = allPresets.find((p) => normalizeModalityKey(p.modality) === nextKind);
                  applyPresetChoice(firstForNext?.id ?? CUSTOM_PRESET_ID, nextKind);
                }}
              />
            </Field>

            <div className="grid min-w-0 gap-1.5">
              <div className="flex flex-wrap items-center gap-3 text-[0.8125rem] [&_a]:inline-flex [&_a]:items-center [&_a]:gap-1 [&_a]:text-primary [&_svg]:size-3.5">
                <label htmlFor="channel-template" className="mr-auto font-medium">
                  {t('models.vendorTemplate')}
                </label>
                {activePreset?.console_url && (
                  <a href={activePreset.console_url} target="_blank" rel="noopener noreferrer">
                    <ExternalLinkIcon />
                    {t('models.getApiKeyLink')}
                  </a>
                )}
                {activePreset?.docs_url && (
                  <a href={activePreset.docs_url} target="_blank" rel="noopener noreferrer">
                    <BookIcon />
                    {t('models.docsLink')}
                  </a>
                )}
              </div>
              <div className="flex items-center gap-2">
                <AiBrandIcon
                  brand={activePreset?.icon_brand || activePreset?.id}
                  modelOrName={name}
                  protocol={protocol}
                  size={18}
                />
                <Select
                  id="channel-template"
                  className="flex-1"
                  value={presetId}
                  options={[
                    ...presetsForKind.map((item) => ({
                      value: item.id,
                      label: item.vendor_name,
                    })),
                    { value: CUSTOM_PRESET_ID, label: t('models.customVendorTemplate') },
                  ]}
                  onValueChange={(val) => applyPresetChoice(val, kind)}
                />
              </div>
            </div>
          </div>

          <div className="grid gap-3 @lg/form:grid-cols-[1.2fr_1.1fr_auto]">
            <Field id="channel-protocol" label={t('models.wireProtocol')}>
              <Select
                id="channel-protocol"
                value={protocol}
                options={protocolsForKind.map((p) => ({
                  value: p.code,
                  label: p.name,
                }))}
                onValueChange={(val) => {
                  setProtocol(val);
                  setProbeStatus(null);
                }}
              />
            </Field>
            <Field id="channel-name" label={t('models.channelName')} invalid={Boolean(errors.name)}>
              <Input id="channel-name" {...register('name')} />
            </Field>
            <Field id="channel-enabled" label={t('common.status')}>
              <Controller
                control={control}
                name="is_active"
                render={({ field }) => (
                  <Switch id="channel-enabled" checked={field.value} onCheckedChange={field.onChange} />
                )}
              />
            </Field>
          </div>

          <Field id="channel-base" label={t('models.baseUrl')} invalid={Boolean(errors.base_url)}>
            <Input
              id="channel-base"
              placeholder="https://api.openai.com/v1"
              value={baseUrl}
              onChange={(e) => {
                const val = e.target.value;
                setValue('base_url', val, { shouldDirty: true });
                setProbeStatus(null);
              }}
            />
            {(currentProtocolSpec?.endpoint_hint || activePreset?.setup_notes) && (
              <span className="text-xs text-muted-foreground">
                {[currentProtocolSpec?.endpoint_hint, activePreset?.setup_notes].filter(Boolean).join(' · ')}
              </span>
            )}
          </Field>

          <Field id="channel-key" label={t('models.apiKeyPoolLabel')}>
            <PasswordInput
              id="channel-key"
              autoComplete="new-password"
              {...register('api_key', { onChange: () => setProbeStatus(null) })}
              placeholder={
                current && !changedHost
                  ? t('models.apiKeyKeepPlaceholder', { masked: current.masked_api_key || '****' })
                  : t('models.apiKeyPoolPlaceholder')
              }
            />
            {changedHost && (
              <span className="text-xs text-warning">{t('models.hostChangedReenterKey')}</span>
            )}
          </Field>

          <div className="grid gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <label htmlFor="channel-models" className="mr-auto text-[0.8125rem] font-medium">
                {t('models.supportedModels')}
              </label>
              <Button
                variant="outline"
                size="sm"
                disabled={!discoverSupported || !canConnect || Boolean(busy)}
                onClick={() => void handleDiscover()}
              >
                <DownloadIcon />
                {busy === 'fetch' ? t('common.loading') : t('models.pullModelsBtn')}
              </Button>
              <Button
                variant="outline"
                size="sm"
                disabled={recommendedCodes.length === 0 || Boolean(busy)}
                onClick={() => setCodes((prev) => [...new Set([...prev, ...recommendedCodes])])}
              >
                {t('models.fillRecommendedBtn')}
              </Button>
            </div>
            {!discoverSupported && (
              <span className="text-xs text-muted-foreground">{t('models.manualModelsNote')}</span>
            )}

            <div className="flex items-center gap-2">
              <Autocomplete.Root
                items={autocompletePool}
                value={draftCode}
                openOnInputClick
                limit={10}
                onValueChange={(value, { reason, event }) => {
                  if (reason === 'item-press' || (/[,，]/.test(value) && !(event as InputEvent)?.isComposing)) {
                    appendCodes(value);
                  } else {
                    setDraftCode(value);
                  }
                }}
              >
                <Autocomplete.Input
                  id="channel-models"
                  render={<Input className="flex-1 font-mono text-xs" />}
                  placeholder={t('models.enterModelCodesPlaceholder')}
                  onKeyDown={(event) => {
                    if (
                      event.key === 'Enter' &&
                      !event.nativeEvent.isComposing &&
                      !event.currentTarget.hasAttribute('aria-activedescendant')
                    ) {
                      event.preventDefault();
                      appendCodes(draftCode);
                    }
                  }}
                />
                <Autocomplete.Portal>
                  <Autocomplete.Positioner
                    align="start"
                    sideOffset={4}
                    collisionPadding={8}
                    className="z-[1300] data-[anchor-hidden]:invisible data-empty:hidden"
                  >
                    <Autocomplete.Popup
                      data-slot="floating-content"
                      className="w-[var(--anchor-width)] rounded-xl border border-solid border-border bg-popover p-1 text-popover-foreground shadow-floating"
                    >
                      <Autocomplete.List className="max-h-[min(12rem,var(--available-height))] overflow-y-auto overscroll-contain [scrollbar-width:thin]">
                        {(code: string) => (
                          <Autocomplete.Item
                            key={code}
                            value={code}
                            className="flex min-h-10 cursor-pointer items-center gap-2 rounded-lg px-2.5 py-1.5 font-mono text-xs data-highlighted:bg-muted pointer-fine:min-h-9"
                          >
                            <AiBrandIcon modelOrName={code} size={15} />
                            <span className="truncate">{code}</span>
                          </Autocomplete.Item>
                        )}
                      </Autocomplete.List>
                    </Autocomplete.Popup>
                  </Autocomplete.Positioner>
                </Autocomplete.Portal>
              </Autocomplete.Root>
              <Button
                variant="outline"
                className="pointer-fine:min-h-9"
                disabled={!draftCode.trim()}
                onClick={() => appendCodes(draftCode)}
              >
                {t('models.addCodeBtn')}
              </Button>
            </div>

            {codes.length > 0 && (
              <div className="flex max-h-36 flex-wrap gap-1.5 overflow-y-auto pt-0.5">
                {codes.map((code) => (
                  <span
                    key={code}
                    className="inline-flex max-w-full items-center gap-1 rounded-lg bg-muted pl-2.5 font-mono text-xs"
                  >
                    <AiBrandIcon modelOrName={code} size={13} />
                    <span className="truncate" title={code}>
                      {code}
                    </span>
                    <Button
                      size="icon"
                      variant="ghost"
                      className="pointer-fine:size-6.5"
                      aria-label={`${t('common.delete')} ${code}`}
                      onClick={() => setCodes(codes.filter((v) => v !== code))}
                    >
                      <X className="size-3" />
                    </Button>
                  </span>
                ))}
              </div>
            )}

            {mismatchedCodes.length > 0 && (
              <div role="alert" className="text-xs text-warning">
                {t('models.modalityMismatchWarning', { models: mismatchedCodes.join(', ') })}
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <Button
              variant="outline"
              disabled={!canConnect || Boolean(busy)}
              onClick={() => void handleProbe()}
            >
              <ZapIcon />
              {busy === 'test' ? t('common.loading') : t('models.testConnectionBtn')}
            </Button>
            {probeStatus && (
              <span
                role="status"
                className={`text-xs [overflow-wrap:anywhere] ${
                  probeStatus.ok ? 'text-primary' : 'text-destructive'
                }`}
              >
                {probeStatus.text}
              </span>
            )}
          </div>

          <AdminDisclosure title={t('models.advancedRoutingTitle')}>
            <div className="mt-2 grid gap-3">
              <div className="grid gap-3 @lg/form:grid-cols-4">
                <Field id="channel-priority" label={t('models.priorityLabel')}>
                  <Input
                    id="channel-priority"
                    type="number"
                    min={1}
                    max={1000}
                    {...register('priority', { valueAsNumber: true })}
                  />
                </Field>
                <Field id="channel-weight" label={t('models.weightLabel')}>
                  <Input
                    id="channel-weight"
                    type="number"
                    min={1}
                    max={10000}
                    {...register('weight', { valueAsNumber: true })}
                  />
                </Field>
                <Field id="channel-qps" label={t('models.qpsLimitLabel')}>
                  <Input
                    id="channel-qps"
                    type="number"
                    min={1}
                    max={5000}
                    {...register('qps_limit', { valueAsNumber: true })}
                  />
                </Field>
                <Field id="channel-cost-factor" label={t('models.costFactorLabel')}>
                  <Input id="channel-cost-factor" inputMode="decimal" {...register('cost_factor')} />
                </Field>
              </div>
              <Field id="channel-provider-code" label={t('models.vendorCodeLabel')}>
                <Input id="channel-provider-code" {...register('provider_code')} />
              </Field>
              <Field id="channel-mapping" label={t('models.modelMappingLabel')}>
                <Textarea
                  id="channel-mapping"
                  rows={3}
                  className="font-mono text-xs"
                  placeholder="deepseek-v3=ep-20260301-xxxxx"
                  {...register('model_mapping_text')}
                />
              </Field>
            </div>
          </AdminDisclosure>
        </fieldset>
      </FormDialog>

      {pickerOpen && (
        <FormDialog
          title={`${t('models.pullModalTitle')} · ${t(`models.modality_${kind}`)}`}
          onClose={() => setPickerOpen(false)}
          submitLabel={t('models.pullAddSelected', { count: pickedIds.length })}
          disabled={pickedIds.length === 0}
          onSubmit={(event) => {
            event.preventDefault();
            setCodes((prev) => [...new Set([...prev, ...pickedIds])]);
            setPickerOpen(false);
          }}
        >
          <Field id="pull-search" label={t('common.query')}>
            <Input
              id="pull-search"
              type="search"
              value={pickerSearch}
              onChange={(e) => setPickerSearch(e.target.value)}
              placeholder={t('models.pullSearchPlaceholder')}
            />
          </Field>
          <SelectionTable<DiscoveredModelItemDTO>
            data={pickerRows}
            getId={(item) => item.id}
            label={(item) => item.id}
            selected={pickedIds}
            onChange={setPickedIds}
            pageSize={8}
            columns={[
              {
                header: t('models.colModelKey'),
                accessorKey: 'id',
                cell: ({ row }) => (
                  <div className="flex items-center gap-2 font-mono text-xs">
                    <AiBrandIcon modelOrName={row.original.id} size={16} />
                    <span>{row.original.id}</span>
                  </div>
                ),
              },
              {
                header: t('models.modalityLabel'),
                id: 'modality',
                cell: ({ row }) =>
                  t(`models.modality_${isModalityKey(row.original.modality) ? row.original.modality : kind}`),
              },
            ]}
          />
        </FormDialog>
      )}
    </>
  );
}
