import { zodResolver } from '@hookform/resolvers/zod';
import { AlertTriangle, PlusIcon, Sparkles, Trash2Icon } from 'lucide-react';
import { useMemo, useState } from 'react';
import { Controller, useForm, useWatch } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { z } from 'zod';
import { adminRequest, queryClient } from '@/api/client';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Button } from '@/components/ui/button';
import { Combobox } from '@/components/ui/combobox';
import { Input } from '@/components/ui/input';
import { MultiSelect } from '@/components/ui/multi-select';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import {
  CONTEXT_WINDOW_PRESETS,
  FALLBACK_PROTOCOLS,
  MAX_OUTPUT_PRESETS,
  MODALITIES,
  MODALITY_TABS,
  type ModalityKey,
  type ModelCatalogDTO,
  type PricingMatrixRowDTO,
  type PricingRuleDTO,
  type ProtocolSpecDTO,
  type ProviderAccountDTO,
  type PublicModelBenchmarkDTO,
  type ReasoningEffort,
  TEXT_CAPABILITIES,
  formatTokenCountShort,
  inferTextCapabilitiesFromCode,
  isModelIndependentPricing,
  normalizeModalityKey,
} from '@/shared/modelPresets';
import {
  calcSalePriceFromMultiplier,
  checkLowestDiscountLoss,
  formatYuan,
  toDecimal,
} from '@/shared/money';

interface Props {
  initialKind: ModalityKey;
  editingModel: ModelCatalogDTO | null;
  existingModels: ModelCatalogDTO[];
  providers: ProviderAccountDTO[];
  benchmarks: PublicModelBenchmarkDTO[];
  protocols: ProtocolSpecDTO[];
  effectiveMultipliers: Record<ModalityKey, string>;
  onClose: () => void;
  onSaved: (nextKind: ModalityKey) => Promise<void>;
}

interface MatrixDraftRow {
  id: string;
  resolution: string;
  durationSec: string;
  costYuan: string;
  saleYuan: string;
  minTierLevel?: number;
}

const STANDARD_TIER_LEVELS = [
  { level: 0, labelKey: 'models.tierFreeAll' },
  { level: 10, labelKey: 'models.tierTrial' },
  { level: 20, labelKey: 'models.tierMonthly' },
  { level: 30, labelKey: 'models.tierQuarterly' },
  { level: 40, labelKey: 'models.tierYearly' },
  { level: 99, labelKey: 'models.tierLifetime' },
] as const;

const VIDEO_RESOLUTIONS = ['480p', '720p', '1080p', '2k', '4k'] as const;
const REASONING_EFFORTS: readonly ReasoningEffort[] = ['low', 'medium', 'high'];

function validDecimalPrice(raw: string): boolean {
  return /^[0-9]{1,14}(?:\.[0-9]{1,6})?$/.test(raw.trim());
}

const modelSchema = z.object({
  model_key: z.string().trim().min(1).max(128),
  display_name: z.string().trim().min(1).max(128),
  provider_code: z.string().trim().min(1),
  min_tier_level: z.number().int().min(0).max(100),
  rpm_limit: z.number().int().min(1).max(5000),
  sort_order: z.number().int().min(0).max(9999),
  is_active: z.boolean(),
  context_window_tokens: z.number().int().min(1024).max(10485760),
  max_output_tokens_cap: z.number().int().min(128).max(1048576),
  text_capabilities: z.array(z.string()),
  reasoning_effort: z.enum(['low', 'medium', 'high']),
  pricing_mode: z.enum(['token', 'fixed', 'char', 'matrix']),
  input_cost: z.string().trim(),
  output_cost: z.string().trim(),
  cached_cost: z.string().trim(),
  input_sale: z.string().trim(),
  output_sale: z.string().trim(),
  cached_sale: z.string().trim(),
  fixed_cost: z.string().trim(),
  fixed_sale: z.string().trim(),
  char_cost: z.string().trim(),
  char_sale: z.string().trim(),
  min_charge: z.string().trim(),
  fallback_sale: z.string().trim(),
});

export function ModelEditorModal({
  initialKind,
  editingModel: editing,
  existingModels,
  providers,
  benchmarks,
  protocols,
  effectiveMultipliers,
  onClose,
  onSaved,
}: Props) {
  const { t } = useTranslation();
  const initialModality: ModalityKey = editing ? normalizeModalityKey(editing.media_type) : initialKind;
  const [kind, setKind] = useState<ModalityKey>(initialModality);
  const [locked, setLocked] = useState<boolean>(() => isModelIndependentPricing(editing));

  const initialBoundChannelIds = useMemo(
    () =>
      editing
        ? providers
            .filter((p) => (p.supported_models ?? []).includes(editing.model_key))
            .map((p) => p.id)
        : [],
    [editing, providers],
  );
  const [boundChannelIds, setBoundChannelIds] = useState<string[]>(initialBoundChannelIds);

  const [matrixRows, setMatrixRows] = useState<MatrixDraftRow[]>(() => {
    const existingRules = editing?.pricing_rule?.rules ?? [];
    if (existingRules.length > 0) {
      return existingRules.map((r, i) => ({
        id: `${i}-${r.resolution}-${r.duration_sec}`,
        resolution: r.resolution || '720p',
        durationSec: String(r.duration_sec || 5),
        costYuan: r.upstream_cost_yuan ?? '0.80',
        saleYuan: r.price_yuan ?? '1.60',
        minTierLevel: r.min_tier_level ?? 0,
      }));
    }
    return [
      {
        id: 'default-720p-5',
        resolution: '720p',
        durationSec: '5',
        costYuan: '0.80',
        saleYuan: '1.60',
        minTierLevel: 0,
      },
    ];
  });

  const allProtocols = protocols.length ? protocols : FALLBACK_PROTOCOLS;
  const defaultModeForKind =
    MODALITY_TABS.find((m) => m.key === initialModality)?.defaultPricingMode ?? 'token';
  const rule = editing?.pricing_rule;

  const {
    register,
    control,
    setValue,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm({
    resolver: zodResolver(
      modelSchema.superRefine((vals, ctx) => {
        if (kind === 'text' && vals.max_output_tokens_cap > vals.context_window_tokens) {
          ctx.addIssue({
            code: 'custom',
            path: ['max_output_tokens_cap'],
            message: t('models.maxOutputExceedsContext'),
          });
        }
        if (vals.pricing_mode === 'token') {
          if (!validDecimalPrice(vals.input_cost)) {
            ctx.addIssue({ code: 'custom', path: ['input_cost'], message: t('common.checkField') });
          }
          if (!validDecimalPrice(vals.output_cost)) {
            ctx.addIssue({ code: 'custom', path: ['output_cost'], message: t('common.checkField') });
          }
          if (vals.cached_cost && !validDecimalPrice(vals.cached_cost)) {
            ctx.addIssue({ code: 'custom', path: ['cached_cost'], message: t('common.checkField') });
          }
          if (locked) {
            if (!validDecimalPrice(vals.input_sale)) {
              ctx.addIssue({ code: 'custom', path: ['input_sale'], message: t('common.checkField') });
            }
            if (!validDecimalPrice(vals.output_sale)) {
              ctx.addIssue({ code: 'custom', path: ['output_sale'], message: t('common.checkField') });
            }
            if (vals.cached_sale && !validDecimalPrice(vals.cached_sale)) {
              ctx.addIssue({ code: 'custom', path: ['cached_sale'], message: t('common.checkField') });
            }
          }
        } else if (vals.pricing_mode === 'fixed') {
          if (!validDecimalPrice(vals.fixed_cost)) {
            ctx.addIssue({ code: 'custom', path: ['fixed_cost'], message: t('common.checkField') });
          }
          if (locked && !validDecimalPrice(vals.fixed_sale)) {
            ctx.addIssue({ code: 'custom', path: ['fixed_sale'], message: t('common.checkField') });
          }
        } else if (vals.pricing_mode === 'char') {
          if (!validDecimalPrice(vals.char_cost)) {
            ctx.addIssue({ code: 'custom', path: ['char_cost'], message: t('common.checkField') });
          }
          if (locked && !validDecimalPrice(vals.char_sale)) {
            ctx.addIssue({ code: 'custom', path: ['char_sale'], message: t('common.checkField') });
          }
        }
      }),
    ),
    defaultValues: {
      model_key: editing?.model_key ?? '',
      display_name: editing?.display_name ?? '',
      provider_code:
        editing?.protocol ||
        editing?.provider_code ||
        allProtocols.find((p) => normalizeModalityKey(p.modality) === initialModality)?.code ||
        'openai_chat',
      min_tier_level: editing?.min_tier_level ?? 0,
      rpm_limit: editing?.rpm_limit ?? 120,
      sort_order: editing?.sort_order ?? 10,
      is_active: editing?.is_active ?? true,
      context_window_tokens: editing?.context_window_tokens ?? rule?.context_window_tokens ?? 131072,
      max_output_tokens_cap: editing?.max_output_tokens_cap ?? rule?.max_output_tokens_cap ?? 8192,
      text_capabilities: editing?.capabilities?.text_capabilities?.length
        ? editing.capabilities.text_capabilities
        : ['tool_call', 'structured_output'],
      reasoning_effort: editing?.reasoning_effort ?? 'medium',
      pricing_mode: rule?.mode ?? defaultModeForKind,
      input_cost: rule?.upstream_input_cost_per_m_yuan ?? '2.00',
      output_cost: rule?.upstream_output_cost_per_m_yuan ?? '8.00',
      cached_cost: rule?.upstream_cached_cost_per_m_yuan ?? '',
      input_sale: rule?.input_price_per_m_yuan ?? '4.00',
      output_sale: rule?.output_price_per_m_yuan ?? '16.00',
      cached_sale: rule?.cached_price_per_m_yuan ?? '',
      fixed_cost: rule?.upstream_cost_yuan ?? '0.10',
      fixed_sale: rule?.base_price_yuan ?? '0.20',
      char_cost: rule?.upstream_cost_per_k_chars_yuan ?? '0.15',
      char_sale: rule?.price_per_k_chars_yuan ?? '0.30',
      min_charge: rule?.min_charge_yuan ?? '0.01',
      fallback_sale: rule?.fallback_price_yuan ?? '1.60',
    },
  });

  const draft = useWatch({ control });
  const activeFactor = effectiveMultipliers[kind] || '2.00';
  const hasReasoning = kind === 'text' && (draft.text_capabilities ?? []).includes('reasoning');

  const channelsForKind = useMemo(
    () =>
      providers.filter(
        (p) =>
          normalizeModalityKey(p.modality) === kind ||
          initialBoundChannelIds.includes(p.id),
      ),
    [initialBoundChannelIds, kind, providers],
  );

  const benchmarksForKind = useMemo(
    () => benchmarks.filter((b) => normalizeModalityKey(b.modality) === kind),
    [benchmarks, kind],
  );

  function applyBenchmark(bmkKey: string) {
    const bmk = benchmarksForKind.find((b) => b.model_key === bmkKey);
    if (!bmk) return;
    setValue('model_key', bmk.model_key, { shouldDirty: true, shouldValidate: true });
    setValue('display_name', bmk.display_name, { shouldDirty: true, shouldValidate: true });
    if (bmk.default_protocol) {
      setValue('provider_code', bmk.default_protocol, { shouldDirty: true });
    }
    setValue('pricing_mode', bmk.pricing_mode, { shouldDirty: true });
    if (kind === 'text') {
      setValue('context_window_tokens', bmk.context_window_tokens || 131072, { shouldDirty: true });
      setValue('max_output_tokens_cap', bmk.max_output_tokens_cap || 8192, { shouldDirty: true });
      setValue('text_capabilities', inferTextCapabilitiesFromCode(bmk.model_key), { shouldDirty: true });
    }
    if (bmk.pricing_mode === 'token') {
      const inCost = String(bmk.upstream_input_cost_per_m_yuan || '2.00');
      const outCost = String(bmk.upstream_output_cost_per_m_yuan || '8.00');
      const cacheCost =
        bmk.upstream_cached_cost_per_m_yuan && toDecimal(bmk.upstream_cached_cost_per_m_yuan).gt(0)
          ? String(bmk.upstream_cached_cost_per_m_yuan)
          : '';
      setValue('input_cost', inCost, { shouldDirty: true });
      setValue('output_cost', outCost, { shouldDirty: true });
      setValue('cached_cost', cacheCost, { shouldDirty: true });
      setValue('input_sale', calcSalePriceFromMultiplier(inCost, activeFactor), { shouldDirty: true });
      setValue('output_sale', calcSalePriceFromMultiplier(outCost, activeFactor), { shouldDirty: true });
      setValue('cached_sale', cacheCost ? calcSalePriceFromMultiplier(cacheCost, activeFactor) : '', {
        shouldDirty: true,
      });
    } else if (bmk.pricing_mode === 'fixed') {
      const cost = String(bmk.upstream_cost_yuan || '0.10');
      setValue('fixed_cost', cost, { shouldDirty: true });
      setValue('fixed_sale', calcSalePriceFromMultiplier(cost, activeFactor), { shouldDirty: true });
    } else if (bmk.pricing_mode === 'char') {
      const cost = String(bmk.upstream_cost_per_k_chars_yuan || '0.15');
      setValue('char_cost', cost, { shouldDirty: true });
      setValue('char_sale', calcSalePriceFromMultiplier(cost, activeFactor), { shouldDirty: true });
    } else if (bmk.pricing_mode === 'matrix' && bmk.matrix_costs?.length) {
      setMatrixRows(
        bmk.matrix_costs.map((r, idx) => ({
          id: `${idx}-${r.resolution}-${r.duration_sec}`,
          resolution: r.resolution,
          durationSec: String(r.duration_sec),
          costYuan: String(r.upstream_cost_yuan),
          saleYuan: calcSalePriceFromMultiplier(String(r.upstream_cost_yuan), activeFactor),
          minTierLevel: r.min_tier_level ?? 0,
        })),
      );
    }
    toast.success(t('models.benchmarkFilledToast', { key: bmk.model_key }));
  }

  const lossWarnings = useMemo(() => {
    const mode = draft.pricing_mode ?? 'token';
    const pairs: Array<[string, string, string]> = [];
    if (mode === 'token') {
      const inCost = draft.input_cost || '0';
      const outCost = draft.output_cost || '0';
      const inSale = locked ? draft.input_sale || '0' : calcSalePriceFromMultiplier(inCost, activeFactor);
      const outSale = locked ? draft.output_sale || '0' : calcSalePriceFromMultiplier(outCost, activeFactor);
      pairs.push(['input', inSale, inCost], ['output', outSale, outCost]);
    } else if (mode === 'fixed') {
      const cost = draft.fixed_cost || '0';
      const sale = locked ? draft.fixed_sale || '0' : calcSalePriceFromMultiplier(cost, activeFactor);
      pairs.push(['fixed', sale, cost]);
    } else if (mode === 'char') {
      const cost = draft.char_cost || '0';
      const sale = locked ? draft.char_sale || '0' : calcSalePriceFromMultiplier(cost, activeFactor);
      pairs.push(['char', sale, cost]);
    } else if (mode === 'matrix') {
      for (const r of matrixRows) {
        const sale = locked ? r.saleYuan || '0' : calcSalePriceFromMultiplier(r.costYuan || '0', activeFactor);
        pairs.push([`${r.resolution}:${r.durationSec}s`, sale, r.costYuan || '0']);
      }
    }
    for (const [label, sale, cost] of pairs) {
      if (validDecimalPrice(sale) && validDecimalPrice(cost) && toDecimal(cost).gt(0)) {
        if (toDecimal(sale).lt(toDecimal(cost))) {
          return { directLoss: true, discountedPriceYuan: formatYuan(sale) };
        }
        const warn = checkLowestDiscountLoss(label, cost, sale, '0.70');
        if (warn) {
          return { directLoss: false, discountedPriceYuan: warn.discountedPriceYuan };
        }
      }
    }
    return null;
  }, [activeFactor, draft, locked, matrixRows]);

  async function onSubmit(values: z.infer<typeof modelSchema>) {
    const cleanKey = values.model_key.trim();
    if (!editing && existingModels.some((m) => m.model_key.toLowerCase() === cleanKey.toLowerCase())) {
      toast.warning(t('models.duplicateModelKey'));
      return;
    }

    let matrixRules: PricingMatrixRowDTO[] | undefined;
    if (values.pricing_mode === 'matrix') {
      const seen = new Set<string>();
      matrixRules = [];
      for (const r of matrixRows) {
        const sec = Number(r.durationSec);
        const dupKey = `${r.resolution}:${sec}`;
        if (
          !Number.isInteger(sec) ||
          sec < 1 ||
          sec > 3600 ||
          !validDecimalPrice(r.costYuan) ||
          (locked && !validDecimalPrice(r.saleYuan)) ||
          seen.has(dupKey)
        ) {
          toast.error(t('common.checkField'));
          return;
        }
        seen.add(dupKey);
        matrixRules.push({
          resolution: r.resolution,
          duration_sec: sec,
          upstream_cost_yuan: r.costYuan.trim(),
          price_yuan: locked ? r.saleYuan.trim() : calcSalePriceFromMultiplier(r.costYuan.trim(), activeFactor),
          min_tier_level: r.minTierLevel ?? 0,
        });
      }
    }

    const pricingRule: PricingRuleDTO = {
      mode: values.pricing_mode,
      ...(kind === 'text'
        ? {
            context_window_tokens: values.context_window_tokens,
            max_output_tokens_cap: values.max_output_tokens_cap,
          }
        : {}),
    };

    if (values.pricing_mode === 'token') {
      const cachedCostTrim = values.cached_cost.trim();
      const cachedSaleTrim = values.cached_sale.trim();
      pricingRule.upstream_input_cost_per_m_yuan = values.input_cost;
      pricingRule.upstream_output_cost_per_m_yuan = values.output_cost;
      if (cachedCostTrim !== '') {
        pricingRule.upstream_cached_cost_per_m_yuan = cachedCostTrim;
      }
      pricingRule.input_price_per_m_yuan = locked
        ? values.input_sale
        : calcSalePriceFromMultiplier(values.input_cost, activeFactor);
      pricingRule.output_price_per_m_yuan = locked
        ? values.output_sale
        : calcSalePriceFromMultiplier(values.output_cost, activeFactor);
      if (locked && cachedSaleTrim !== '') {
        pricingRule.cached_price_per_m_yuan = cachedSaleTrim;
      } else if (cachedCostTrim !== '') {
        pricingRule.cached_price_per_m_yuan = calcSalePriceFromMultiplier(cachedCostTrim, activeFactor);
      }
      pricingRule.fallback_price_yuan = '0.05';
    } else if (values.pricing_mode === 'fixed') {
      pricingRule.upstream_cost_yuan = values.fixed_cost;
      pricingRule.base_price_yuan = locked
        ? values.fixed_sale
        : calcSalePriceFromMultiplier(values.fixed_cost, activeFactor);
    } else if (values.pricing_mode === 'char') {
      pricingRule.upstream_cost_per_k_chars_yuan = values.char_cost;
      pricingRule.price_per_k_chars_yuan = locked
        ? values.char_sale
        : calcSalePriceFromMultiplier(values.char_cost, activeFactor);
      pricingRule.min_charge_yuan = validDecimalPrice(values.min_charge) ? values.min_charge : '0.01';
    } else if (values.pricing_mode === 'matrix') {
      pricingRule.rules = matrixRules;
      pricingRule.upstream_cost_yuan = matrixRules?.[0]?.upstream_cost_yuan;
      pricingRule.base_price_yuan = matrixRules?.[0]?.price_yuan;
      pricingRule.fallback_price_yuan = validDecimalPrice(values.fallback_sale)
        ? values.fallback_sale
        : matrixRules?.[0]?.price_yuan ?? '1.60';
    }

    try {
      await adminRequest('/admin/api/v1/models', {
        method: 'POST',
        body: {
          id: editing?.id || '',
          model_key: cleanKey,
          display_name: values.display_name.trim(),
          media_type: kind,
          provider_code: values.provider_code.trim(),
          protocol: values.provider_code.trim(),
          min_tier_level: values.min_tier_level,
          rpm_limit: values.rpm_limit,
          sort_order: values.sort_order,
          is_active: values.is_active,
          ...(editing
            ? {
                allowed_plan_codes: editing.allowed_plan_codes,
                custom_multiplier: editing.custom_multiplier,
                script_id: editing.script_id,
              }
            : {}),
          ...(kind === 'text'
            ? {
                context_window_tokens: values.context_window_tokens,
                max_output_tokens_cap: values.max_output_tokens_cap,
                reasoning_effort: values.reasoning_effort,
                capabilities: {
                  ...(editing?.capabilities ?? {}),
                  text_capabilities: values.text_capabilities,
                },
              }
            : {
                capabilities: editing?.capabilities ?? {},
              }),
          independent_pricing: locked,
          follow_default_multiplier: !locked,
          pricing_rule: pricingRule,
        },
      });

      // Synchronize bidirectional channel bindings if modified
      const prevSet = new Set(initialBoundChannelIds);
      const nextSet = new Set(boundChannelIds);
      const changedProviders = providers.filter(
        (p) => prevSet.has(p.id) !== nextSet.has(p.id),
      );
      if (changedProviders.length > 0) {
        await Promise.all(
          changedProviders.map((p) => {
            const currentModels = new Set(p.supported_models ?? []);
            if (nextSet.has(p.id)) currentModels.add(cleanKey);
            else currentModels.delete(cleanKey);
            return adminRequest('/admin/api/v1/providers', {
              method: 'POST',
              body: {
                id: p.id,
                modality: p.modality,
                provider_code: p.provider_code,
                protocol: p.protocol,
                vendor_preset: p.vendor_preset,
                name: p.name,
                base_url: p.base_url,
                priority: p.priority ?? 10,
                weight: p.weight ?? 100,
                qps_limit: p.qps_limit ?? 20,
                cost_factor: p.cost_factor ? String(p.cost_factor) : '1.00',
                supported_models: [...currentModels],
                model_mapping: p.model_mapping ?? {},
                is_active: p.is_active,
              },
            });
          }),
        );
      }

      toast.success(t('common.savedSuccess'));
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] }),
        queryClient.invalidateQueries({ queryKey: ['admin-models-providers'] }),
      ]);
      await onSaved(kind);
      onClose();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    }
  }

  const protocolsForKind = useMemo(() => {
    const filtered = allProtocols.filter((p) => normalizeModalityKey(p.modality) === kind);
    return filtered.length ? filtered : allProtocols;
  }, [allProtocols, kind]);

  return (
    <FormDialog
      wide
      submitLabel={editing ? undefined : t('common.create')}
      title={
        editing
          ? `${t('models.editModelTitle')} · ${editing.display_name}`
          : t('models.newModelBtn', { type: t(`models.modality_${kind}`) })
      }
      busy={isSubmitting}
      onSubmit={handleSubmit(onSubmit)}
      onClose={onClose}
    >
      {!editing && benchmarksForKind.length > 0 && (
        <div className="rounded-xl border border-solid border-border/80 bg-muted/35 p-3">
          <div className="mb-1.5 flex items-center gap-1.5 text-xs font-medium text-primary">
            <Sparkles className="size-3.5" />
            {t('models.quickFillBenchmark')}
          </div>
          <Combobox
            value=""
            label={t('models.quickFillPlaceholder')}
            options={benchmarksForKind.map((b) => ({
              value: b.model_key,
              label: `${b.display_name} (${b.model_key}) · ${b.source}`,
            }))}
            onChange={(val) => {
              if (val) applyBenchmark(val);
            }}
          />
        </div>
      )}

      <div className="grid min-w-0 gap-3 @xl/form:grid-cols-3">
        <Field id="model-code" label={t('models.colModelKey')} invalid={Boolean(errors.model_key)}>
          <Input
            id="model-code"
            readOnly={Boolean(editing)}
            className="font-mono"
            maxLength={128}
            placeholder="deepseek-v3 / gpt-4.1"
            {...register('model_key')}
          />
        </Field>
        <Field id="model-name" label={t('models.colDisplayName')} invalid={Boolean(errors.display_name)}>
          <Input id="model-name" maxLength={128} placeholder="DeepSeek V3" {...register('display_name')} />
        </Field>
        <Field id="model-kind" label={t('models.modalityLabel')}>
          <Select
            id="model-kind"
            value={kind}
            options={MODALITIES.map((value) => ({ value, label: t(`models.modality_${value}`) }))}
            onValueChange={(next) => {
              const nextMod = next as ModalityKey;
              setKind(nextMod);
              const nextMode = MODALITY_TABS.find((m) => m.key === nextMod)?.defaultPricingMode ?? 'token';
              setValue('pricing_mode', nextMode, { shouldDirty: true });
              const firstProto = allProtocols.find((p) => normalizeModalityKey(p.modality) === nextMod);
              if (firstProto) {
                setValue('provider_code', firstProto.code, { shouldDirty: true });
              }
            }}
          />
        </Field>
      </div>

      <div className="grid gap-3 @lg/form:grid-cols-[1.4fr_1fr_0.8fr_auto]">
        <Field id="model-protocol" label={t('models.wireProtocol')}>
          <Controller
            name="provider_code"
            control={control}
            render={({ field }) => (
              <Select
                id="model-protocol"
                value={field.value}
                options={protocolsForKind.map((p) => ({ value: p.code, label: p.name }))}
                onValueChange={field.onChange}
              />
            )}
          />
        </Field>
        <Field id="model-tier" label={t('models.minTierLabel')} invalid={Boolean(errors.min_tier_level)}>
          <Controller
            name="min_tier_level"
            control={control}
            render={({ field }) => {
              const standardSet = new Set<number>(STANDARD_TIER_LEVELS.map((item) => item.level));
              const customLevels = new Set<number>();
              if (typeof editing?.min_tier_level === 'number' && !standardSet.has(editing.min_tier_level)) {
                customLevels.add(editing.min_tier_level);
              }
              if (typeof field.value === 'number' && Number.isFinite(field.value) && !standardSet.has(field.value)) {
                customLevels.add(field.value);
              }
              const tierOptions = [
                ...STANDARD_TIER_LEVELS.map((item) => ({
                  num: item.level,
                  value: String(item.level),
                  label: t(item.labelKey),
                })),
                ...[...customLevels].map((num) => ({
                  num,
                  value: String(num),
                  label: `Lv.${num}`,
                })),
              ]
                .sort((a, b) => a.num - b.num)
                .map(({ value, label }) => ({ value, label }));

              return (
                <Select
                  id="model-tier"
                  value={String(field.value ?? 0)}
                  options={tierOptions}
                  onValueChange={(v) => field.onChange(Number(v))}
                />
              );
            }}
          />
        </Field>
        <Field id="model-rpm" label={t('models.rpmLimitLabel')} invalid={Boolean(errors.rpm_limit)}>
          <Input
            id="model-rpm"
            inputMode="numeric"
            type="number"
            min={1}
            max={5000}
            {...register('rpm_limit', { valueAsNumber: true })}
          />
        </Field>
        <Field id="model-active" label={t('models.colActive')}>
          <Controller
            name="is_active"
            control={control}
            render={({ field }) => (
              <Switch id="model-active" checked={field.value} onCheckedChange={field.onChange} />
            )}
          />
        </Field>
      </div>

      <Field id="model-channels" label={t('models.bindChannelsLabel')}>
        <MultiSelect
          id="model-channels"
          aria-label={t('models.bindChannelsLabel')}
          placeholder={t('models.bindChannelsPlaceholder')}
          value={boundChannelIds}
          options={channelsForKind.map((ch) => ({
            value: ch.id,
            label: `${ch.name} (${ch.protocol || ch.provider_code})`,
          }))}
          onValueChange={setBoundChannelIds}
        />
      </Field>

      {kind === 'text' && (
        <>
          <div className="grid min-w-0 gap-3 @lg/form:grid-cols-2">
            <div className="grid min-w-0 gap-1.5">
              <Field
                id="model-context-window"
                label={`${t('models.contextWindowTokens')} · ${formatTokenCountShort(draft.context_window_tokens)}`}
                invalid={Boolean(errors.context_window_tokens)}
              >
                <Input
                  id="model-context-window"
                  inputMode="numeric"
                  type="number"
                  min={1024}
                  max={10485760}
                  {...register('context_window_tokens', { valueAsNumber: true })}
                />
              </Field>
              <div className="flex flex-wrap gap-1.5">
                {CONTEXT_WINDOW_PRESETS.map((preset) => {
                  const active = draft.context_window_tokens === preset.tokens;
                  return (
                    <button
                      key={preset.label}
                      type="button"
                      aria-pressed={active}
                      onClick={() => {
                        setValue('context_window_tokens', preset.tokens, {
                          shouldDirty: true,
                          shouldValidate: true,
                        });
                        if ((draft.max_output_tokens_cap ?? 8192) > preset.tokens) {
                          setValue('max_output_tokens_cap', Math.min(8192, preset.tokens), {
                            shouldDirty: true,
                            shouldValidate: true,
                          });
                        }
                      }}
                      className={
                        'cursor-pointer appearance-none rounded-md border border-solid px-2 py-0.5 text-xs font-medium tabular-nums transition-colors focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none ' +
                        (active
                          ? 'border-primary bg-primary/10 text-primary'
                          : 'border-border bg-muted/40 text-muted-foreground hover:bg-muted hover:text-foreground')
                      }
                    >
                      {preset.label}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="grid min-w-0 gap-1.5">
              <Field
                id="model-max-output"
                label={`${t('models.maxOutputTokensCap')} · ${formatTokenCountShort(draft.max_output_tokens_cap)}`}
                invalid={Boolean(errors.max_output_tokens_cap)}
              >
                <Input
                  id="model-max-output"
                  inputMode="numeric"
                  type="number"
                  min={128}
                  max={1048576}
                  {...register('max_output_tokens_cap', { valueAsNumber: true })}
                />
              </Field>
              <div className="flex flex-wrap gap-1.5">
                {MAX_OUTPUT_PRESETS.map((preset) => {
                  const active = draft.max_output_tokens_cap === preset.tokens;
                  const exceeds = preset.tokens > (draft.context_window_tokens ?? 131072);
                  return (
                    <button
                      key={preset.label}
                      type="button"
                      disabled={exceeds}
                      aria-pressed={active}
                      onClick={() =>
                        setValue('max_output_tokens_cap', preset.tokens, {
                          shouldDirty: true,
                          shouldValidate: true,
                        })
                      }
                      className={
                        'appearance-none rounded-md border border-solid px-2 py-0.5 text-xs font-medium tabular-nums transition-colors focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none ' +
                        (exceeds
                          ? 'cursor-not-allowed border-border/50 bg-transparent text-muted-foreground/40'
                          : active
                            ? 'cursor-pointer border-primary bg-primary/10 text-primary'
                            : 'cursor-pointer border-border bg-muted/40 text-muted-foreground hover:bg-muted hover:text-foreground')
                      }
                    >
                      {preset.label}
                    </button>
                  );
                })}
              </div>
              {errors.max_output_tokens_cap?.message && (
                <span role="alert" className="text-xs text-destructive">
                  {errors.max_output_tokens_cap.message}
                </span>
              )}
            </div>
          </div>

          <div className={'grid min-w-0 gap-3 ' + (hasReasoning ? '@lg/form:grid-cols-[2fr_1fr]' : '')}>
            <Field id="model-caps" label={t('models.capabilitiesLabel')}>
              <Controller
                name="text_capabilities"
                control={control}
                render={({ field }) => (
                  <MultiSelect
                    id="model-caps"
                    aria-label={t('models.capabilitiesLabel')}
                    placeholder={t('models.capabilitiesPlaceholder')}
                    value={field.value ?? []}
                    options={TEXT_CAPABILITIES.map((cap) => ({
                      value: cap,
                      label: t(`models.cap_${cap}`),
                    }))}
                    onValueChange={field.onChange}
                  />
                )}
              />
            </Field>
            {hasReasoning && (
              <Field id="model-reasoning-effort" label={t('models.reasoningEffortLabel')}>
                <Controller
                  name="reasoning_effort"
                  control={control}
                  render={({ field }) => (
                    <Select
                      id="model-reasoning-effort"
                      aria-label={t('models.reasoningEffortLabel')}
                      value={field.value}
                      options={REASONING_EFFORTS.map((effort) => ({
                        value: effort,
                        label: t(`models.effort_${effort}`),
                      }))}
                      onValueChange={(next) => {
                        if (next) field.onChange(next);
                      }}
                    />
                  )}
                />
              </Field>
            )}
          </div>
        </>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3 border-0 border-t border-solid border-border/70 pt-3">
        <div className="flex flex-wrap items-center gap-2">
          <strong className="text-sm font-semibold">{t('models.pricingSectionTitle')}</strong>
          <Controller
            name="pricing_mode"
            control={control}
            render={({ field }) => (
              <Select
                aria-label={t('models.pricingModeLabel')}
                className="w-40 pointer-fine:h-8"
                value={field.value}
                options={[
                  { value: 'token', label: t('models.mode_token') },
                  { value: 'fixed', label: t('models.mode_fixed') },
                  { value: 'char', label: t('models.mode_char') },
                  { value: 'matrix', label: t('models.mode_matrix') },
                ]}
                onValueChange={field.onChange}
              />
            )}
          />
        </div>

        <label className="flex cursor-pointer flex-wrap items-center gap-2 text-sm">
          {!locked && (
            <span className="text-xs text-muted-foreground tabular-nums">
              {t('models.followModalityRate', { rate: activeFactor })}
            </span>
          )}
          <Switch checked={locked} aria-label={t('models.strategyLocked')} onCheckedChange={setLocked} />
          <span>{t('models.strategyLocked')}</span>
        </label>
      </div>

      {draft.pricing_mode === 'token' && (
        <div className="grid gap-3">
          <div className="grid gap-3 @xl/form:grid-cols-3">
            <Field id="in-cost" label={t('models.inputCostPerM')} invalid={Boolean(errors.input_cost)}>
              <Input id="in-cost" inputMode="decimal" className="tabular-nums" {...register('input_cost')} />
            </Field>
            <Field id="out-cost" label={t('models.outputCostPerM')} invalid={Boolean(errors.output_cost)}>
              <Input id="out-cost" inputMode="decimal" className="tabular-nums" {...register('output_cost')} />
            </Field>
            <Field id="cache-cost" label={t('models.cachedCostPerM')} invalid={Boolean(errors.cached_cost)}>
              <Input
                id="cache-cost"
                inputMode="decimal"
                className="tabular-nums"
                placeholder="0.00"
                {...register('cached_cost')}
              />
            </Field>
          </div>

          {locked ? (
            <div className="grid gap-3 @xl/form:grid-cols-3">
              <Field id="in-sale" label={t('models.inputSalePerM')} invalid={Boolean(errors.input_sale)}>
                <Input id="in-sale" inputMode="decimal" className="tabular-nums" {...register('input_sale')} />
              </Field>
              <Field id="out-sale" label={t('models.outputSalePerM')} invalid={Boolean(errors.output_sale)}>
                <Input id="out-sale" inputMode="decimal" className="tabular-nums" {...register('output_sale')} />
              </Field>
              <Field id="cache-sale" label={t('models.cachedSalePerM')} invalid={Boolean(errors.cached_sale)}>
                <Input
                  id="cache-sale"
                  inputMode="decimal"
                  className="tabular-nums"
                  placeholder="0.00"
                  {...register('cached_sale')}
                />
              </Field>
            </div>
          ) : (
            <div className="rounded-lg bg-muted/45 px-3 py-2 text-xs text-muted-foreground tabular-nums">
              {t('models.derivedSalePreview')}:{' '}
              <strong className="text-foreground">
                {formatYuan(calcSalePriceFromMultiplier(draft.input_cost || '0', activeFactor))} /{' '}
                {formatYuan(calcSalePriceFromMultiplier(draft.output_cost || '0', activeFactor))}
                {draft.cached_cost
                  ? ` / ${formatYuan(calcSalePriceFromMultiplier(draft.cached_cost, activeFactor))}`
                  : ''}{' '}
                / 1M Tokens
              </strong>
            </div>
          )}
        </div>
      )}

      {draft.pricing_mode === 'fixed' && (
        <div className={'grid gap-3 ' + (locked ? '@lg/form:grid-cols-2' : '')}>
          <Field id="fixed-cost" label={t('models.fixedCostPerCall')} invalid={Boolean(errors.fixed_cost)}>
            <Input id="fixed-cost" inputMode="decimal" className="tabular-nums" {...register('fixed_cost')} />
          </Field>
          {locked ? (
            <Field id="fixed-sale" label={t('models.fixedSalePerCall')} invalid={Boolean(errors.fixed_sale)}>
              <Input id="fixed-sale" inputMode="decimal" className="tabular-nums" {...register('fixed_sale')} />
            </Field>
          ) : (
            <div className="rounded-lg bg-muted/45 px-3 py-2 text-xs text-muted-foreground tabular-nums">
              {t('models.derivedSalePreview')}:{' '}
              <strong className="text-foreground">
                {formatYuan(calcSalePriceFromMultiplier(draft.fixed_cost || '0', activeFactor))} / {t('models.unitCall')}
              </strong>
            </div>
          )}
        </div>
      )}

      {draft.pricing_mode === 'char' && (
        <div className="grid gap-3 @lg/form:grid-cols-3">
          <Field id="char-cost" label={t('models.charCostPerK')} invalid={Boolean(errors.char_cost)}>
            <Input id="char-cost" inputMode="decimal" className="tabular-nums" {...register('char_cost')} />
          </Field>
          {locked && (
            <Field id="char-sale" label={t('models.charSalePerK')} invalid={Boolean(errors.char_sale)}>
              <Input id="char-sale" inputMode="decimal" className="tabular-nums" {...register('char_sale')} />
            </Field>
          )}
          <Field id="min-charge" label={t('models.minChargeYuan')}>
            <Input id="min-charge" inputMode="decimal" className="tabular-nums" {...register('min_charge')} />
          </Field>
        </div>
      )}

      {draft.pricing_mode === 'matrix' && (
        <div className="grid gap-3 rounded-xl border border-solid border-border/75 bg-muted/30 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="grid gap-0.5">
              <strong className="text-sm font-medium">{t('models.matrixTitle')}</strong>
              <span className="text-xs text-muted-foreground">{t('models.matrixHint')}</span>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() =>
                setMatrixRows((prev) => [
                  ...prev,
                  {
                    id: `${Date.now()}-${prev.length}`,
                    resolution: prev.some((r) => r.resolution === '720p') ? '1080p' : '720p',
                    durationSec: '5',
                    costYuan: '1.00',
                    saleYuan: calcSalePriceFromMultiplier('1.00', activeFactor),
                    minTierLevel: 0,
                  },
                ])
              }
            >
              <PlusIcon />
              {t('models.matrixAddTier')}
            </Button>
          </div>
          {matrixRows.map((row, idx) => (
            <div
              key={row.id}
              className={
                'grid items-end gap-2 ' +
                (locked
                  ? '@xl/form:grid-cols-[1fr_0.9fr_1.2fr_1.2fr_auto]'
                  : '@xl/form:grid-cols-[1fr_0.9fr_1.4fr_1.2fr_auto]')
              }
            >
              <Field id={`m-res-${idx}`} label={t('models.matrixResolution')}>
                <Select
                  id={`m-res-${idx}`}
                  value={row.resolution}
                  options={VIDEO_RESOLUTIONS.map((res) => ({ value: res, label: res.toUpperCase() }))}
                  onValueChange={(val) =>
                    setMatrixRows((prev) => prev.map((r) => (r.id === row.id ? { ...r, resolution: val } : r)))
                  }
                />
              </Field>
              <Field id={`m-sec-${idx}`} label={t('models.matrixSeconds')}>
                <Input
                  id={`m-sec-${idx}`}
                  inputMode="numeric"
                  type="number"
                  min={1}
                  max={3600}
                  value={row.durationSec}
                  onChange={(e) =>
                    setMatrixRows((prev) =>
                      prev.map((r) => (r.id === row.id ? { ...r, durationSec: e.target.value } : r)),
                    )
                  }
                />
              </Field>
              <Field id={`m-cost-${idx}`} label={`${t('models.costShort')} (¥)`}>
                <Input
                  id={`m-cost-${idx}`}
                  inputMode="decimal"
                  className="tabular-nums"
                  value={row.costYuan}
                  onChange={(e) =>
                    setMatrixRows((prev) =>
                      prev.map((r) => (r.id === row.id ? { ...r, costYuan: e.target.value } : r)),
                    )
                  }
                />
              </Field>
              {locked ? (
                <Field id={`m-sale-${idx}`} label={`${t('models.saleShort')} (¥)`}>
                  <Input
                    id={`m-sale-${idx}`}
                    inputMode="decimal"
                    className="tabular-nums"
                    value={row.saleYuan}
                    onChange={(e) =>
                      setMatrixRows((prev) =>
                        prev.map((r) => (r.id === row.id ? { ...r, saleYuan: e.target.value } : r)),
                      )
                    }
                  />
                </Field>
              ) : (
                <div className="pb-2 text-xs text-muted-foreground tabular-nums">
                  {t('models.saleShort')}:{' '}
                  <strong className="text-foreground">
                    {formatYuan(calcSalePriceFromMultiplier(row.costYuan || '0', activeFactor))}
                  </strong>
                </div>
              )}
              <Button
                type="button"
                variant="ghost"
                size="icon"
                disabled={matrixRows.length <= 1}
                aria-label={t('common.delete')}
                onClick={() => setMatrixRows((prev) => prev.filter((r) => r.id !== row.id))}
              >
                <Trash2Icon className="size-4 text-muted-foreground" />
              </Button>
            </div>
          ))}
        </div>
      )}

      {lossWarnings && (
        <div
          role="alert"
          className="flex items-center gap-2 rounded-lg border border-solid border-warning/30 bg-warning/10 px-3 py-2 text-xs text-warning"
        >
          <AlertTriangle className="size-4 shrink-0" />
          <span>
            {lossWarnings.directLoss
              ? t('models.directLossAlert')
              : t('models.discountLossAlert', {
                  net: lossWarnings.discountedPriceYuan,
                })}
          </span>
        </div>
      )}

      <p className="m-0 text-xs leading-relaxed text-muted-foreground">
        {t(locked ? 'models.lockedHintText' : 'models.followHintText')}
      </p>
    </FormDialog>
  );
}
