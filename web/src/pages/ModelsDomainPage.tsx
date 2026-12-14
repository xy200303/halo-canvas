import {
  CheckCircleOutlined,
  DeleteOutlined,
  EditOutlined,
  EyeOutlined,
  LinkOutlined,
  PlusOutlined,
  SyncOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons';
import {
  Alert,
  App as AntdApp,
  Badge,
  Button,
  Col,
  Flex,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Row,
  Segmented,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
} from 'antd';
import { startTransition, useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useSearchParams } from 'react-router-dom';
import { adminRequest, type PagePayload } from '../api/client';
import { AiBrandIcon } from '../components/AiBrandIcon';
import { DetailDrawer } from '../components/DetailDrawer';
import { EnterpriseTable, useUrlPaginationParams } from '../components/EnterpriseTable';
import {
  FALLBACK_PROTOCOLS,
  MODALITY_TABS,
  type BoundChannelBriefDTO,
  type ChannelPresetSpecDTO,
  type GenTaskDTO,
  type ModalityKey,
  type ModelCatalogDTO,
  type ModelPriceDiffDTO,
  type PresetsCatalogDTO,
  type PricingMatrixRowDTO,
  type PricingRuleDTO,
  type PricingSyncConfigDTO,
  type PricingSyncPreviewDTO,
  type PricingSyncResultDTO,
  type ProtocolSpecDTO,
  type ProviderAccountDTO,
  type ProviderProbeResultDTO,
  type PublicModelBenchmarkDTO,
  type RouteAttemptDTO,
  formatPriceSourceLabel,
  formatTaskUsageSummary,
  isModalityKey,
  normalizeModalityKey,
} from '../shared/modelPresets';
import {
  type TierMarginWarning,
  calcMarkupMultiplier,
  calcSalePriceFromMultiplier,
  checkLowestDiscountLoss,
  formatSignedYuan,
  formatYuan,
  toDecimal,
  toFixedDecimalString,
  yuanToDisplayCreditsText,
} from '../shared/money';
import { useDictOptions } from '../shared/useDictOptions';
import { useAdminStore } from '../stores/useAdminStore';

interface PlanDiscountDTO {
  is_active?: boolean;
  entitlements?: { model_discount_rate?: string };
}

interface MatrixFormRow {
  resolution: string;
  durationSec: number;
  upstreamCostYuan: number;
  multiplier: number | null;
  priceYuan: number;
  minTierLevel: number;
}

interface MappingFormRow {
  fromModel: string;
  toUpstream: string;
}

function summarizeModelPrice(
  rule: PricingRuleDTO | undefined,
  displayMode: 'credits' | 'cny',
  creditsPerYuan: string,
): { main: string; costSub: string; clientSub: string } {
  const r = rule ?? { mode: 'fixed', base_price_yuan: '0' };
  const credHint = (yuan: string, unit: string) =>
    displayMode === 'credits' ? `客户端: ${yuanToDisplayCreditsText(yuan, creditsPerYuan)} 积分/${unit}` : '';

  switch (r.mode) {
    case 'matrix': {
      const rows = r.rules ?? [];
      if (rows.length === 0) {
        const base = r.base_price_yuan ?? '0';
        return {
          main: `${formatYuan(base, { maxDecimals: 4 })} / 次`,
          costSub: `基准成本 ${formatYuan(r.upstream_cost_yuan ?? '0', { maxDecimals: 4 })}`,
          clientSub: credHint(base, '次'),
        };
      }
      let minP = toDecimal(rows[0].price_yuan);
      let maxP = minP;
      let minC = toDecimal(rows[0].upstream_cost_yuan);
      let maxC = minC;
      for (const row of rows) {
        const p = toDecimal(row.price_yuan);
        const c = toDecimal(row.upstream_cost_yuan);
        if (p.lt(minP)) minP = p;
        if (p.gt(maxP)) maxP = p;
        if (c.lt(minC)) minC = c;
        if (c.gt(maxC)) maxC = c;
      }
      const rangeStr = minP.eq(maxP)
        ? `${formatYuan(minP, { maxDecimals: 4 })} / 次`
        : `${formatYuan(minP, { maxDecimals: 4 })} ~ ${formatYuan(maxP, { maxDecimals: 4 })} / 次`;
      const costRange = minC.eq(maxC)
        ? formatYuan(minC, { maxDecimals: 4 })
        : `${formatYuan(minC, { maxDecimals: 4 })}~${formatYuan(maxC, { maxDecimals: 4 })}`;
      return {
        main: `${rangeStr}（${rows.length} 档）`,
        costSub: `基准成本 ${costRange}`,
        clientSub:
          displayMode === 'credits'
            ? `客户端: ${yuanToDisplayCreditsText(minP, creditsPerYuan)}~${yuanToDisplayCreditsText(maxP, creditsPerYuan)} 积分/次`
            : '',
      };
    }
    case 'token': {
      const inP = r.input_price_per_m_yuan ?? '0';
      const outP = r.output_price_per_m_yuan ?? '0';
      return {
        main: `输入 ${formatYuan(inP, { maxDecimals: 4 })} / 输出 ${formatYuan(outP, { maxDecimals: 4 })} (百万Token)`,
        costSub: `基准成本 ${formatYuan(r.upstream_input_cost_per_m_yuan ?? '0', { maxDecimals: 4 })} / ${formatYuan(r.upstream_output_cost_per_m_yuan ?? '0', { maxDecimals: 4 })}`,
        clientSub:
          displayMode === 'credits'
            ? `客户端: 输入 ${yuanToDisplayCreditsText(inP, creditsPerYuan)} / 输出 ${yuanToDisplayCreditsText(outP, creditsPerYuan)} 积分/M`
            : '',
      };
    }
    case 'char': {
      const perK = r.price_per_k_chars_yuan ?? '0';
      return {
        main: `${formatYuan(perK, { maxDecimals: 4 })} / 千字符`,
        costSub: `基准成本 ${formatYuan(r.upstream_cost_per_k_chars_yuan ?? '0', { maxDecimals: 4 })} / 千字`,
        clientSub:
          displayMode === 'credits'
            ? `客户端: ${yuanToDisplayCreditsText(perK, creditsPerYuan)} 积分/千字`
            : '',
      };
    }
    default: {
      const base = r.base_price_yuan ?? '0';
      return {
        main: `${formatYuan(base, { maxDecimals: 4 })} / 次`,
        costSub: `基准成本 ${formatYuan(r.upstream_cost_yuan ?? '0', { maxDecimals: 4 })}`,
        clientSub: credHint(base, '次'),
      };
    }
  }
}

const DEFAULT_SYNC_CFG: PricingSyncConfigDTO = {
  price_source: 'hybrid',
  custom_pricing_url: '',
  usd_to_cny_rate: '7.25',
  text_multiplier: '2.00',
  image_multiplier: '2.50',
  video_multiplier: '2.20',
  tts_multiplier: '2.50',
  music_multiplier: '2.20',
  asr_multiplier: '2.00',
};

const MODALITY_SEGMENT_OPTIONS = MODALITY_TABS.map((m) => ({
  value: m.key,
  label: m.label,
}));

const TASK_MODALITY_SEGMENT_OPTIONS = [
  { value: 'all', label: '全部模态' },
  ...MODALITY_SEGMENT_OPTIONS,
];

export function ModelsDomainPage() {
  const { t } = useTranslation();
  const { message, modal } = AntdApp.useApp();
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const token = useAdminStore((s) => s.token);
  const subView = location.pathname.split('/')[2] || 'providers';
  const { page, pageSize } = useUrlPaginationParams(20);
  const { selectOptions, findDictItem } = useDictOptions();

  const rawModParam = searchParams.get('modality');
  const urlModality: ModalityKey = isModalityKey(rawModParam)
    ? rawModParam
    : rawModParam === 'audio'
      ? 'tts'
      : 'text';
  const urlTaskModality: 'all' | ModalityKey = isModalityKey(rawModParam)
    ? rawModParam
    : rawModParam === 'audio'
      ? 'tts'
      : 'all';

  // Urgent UI state for <Segmented> pill (renders in <1ms so CSS thumb animation starts on frame 1),
  // paired with Transition state for heavy Table swap so clicking segments never drops a frame.
  const [uiModality, setUiModality] = useState<ModalityKey>(urlModality);
  const [activeModality, setActiveModality] = useState<ModalityKey>(urlModality);
  const [uiTaskModality, setUiTaskModality] = useState<'all' | ModalityKey>(urlTaskModality);
  const [taskModalityFilter, setTaskModalityFilter] = useState<'all' | ModalityKey>(urlTaskModality);

  useEffect(() => {
    setUiModality(urlModality);
    setActiveModality(urlModality);
    setUiTaskModality(urlTaskModality);
    setTaskModalityFilter(urlTaskModality);
  }, [urlModality, urlTaskModality]);

  const switchModalityParam = useCallback(
    (nextMod: string) => {
      if (nextMod === 'all') {
        setUiTaskModality('all');
      } else {
        const typed = nextMod as ModalityKey;
        setUiModality(typed);
        setUiTaskModality(typed);
      }
      startTransition(() => {
        if (nextMod === 'all') {
          setTaskModalityFilter('all');
        } else {
          const typed = nextMod as ModalityKey;
          setActiveModality(typed);
          setTaskModalityFilter(typed);
        }
        const next = new URLSearchParams(searchParams);
        if (nextMod === 'all') {
          next.delete('modality');
        } else {
          next.set('modality', nextMod);
        }
        next.set('page', '1');
        setSearchParams(next, { replace: true });
      });
    },
    [searchParams, setSearchParams],
  );

  const [allCatalogModels, setAllCatalogModels] = useState<ModelCatalogDTO[]>([]);
  const [allProviders, setAllProviders] = useState<ProviderAccountDTO[]>([]);
  const [tasks, setTasks] = useState<GenTaskDTO[]>([]);
  const [tasksTotal, setTasksTotal] = useState(0);

  const [protocols, setProtocols] = useState<ProtocolSpecDTO[]>(FALLBACK_PROTOCOLS);
  const [presets, setPresets] = useState<ChannelPresetSpecDTO[]>([]);
  const [benchmarks, setBenchmarks] = useState<PublicModelBenchmarkDTO[]>([]);
  const [pricingCfg, setPricingCfg] = useState<PricingSyncConfigDTO>(DEFAULT_SYNC_CFG);
  const [quickMultDraft, setQuickMultDraft] = useState<number>(2.0);
  const [syncingPrices, setSyncingPrices] = useState(false);
  const [refreshingRemotePrices, setRefreshingRemotePrices] = useState(false);
  const [applyingSync, setApplyingSync] = useState(false);
  const [syncPreview, setSyncPreview] = useState<PricingSyncPreviewDTO | null>(null);
  const [selectedSyncKeys, setSelectedSyncKeys] = useState<string[]>([]);
  const [diffFilterMode, setDiffFilterMode] = useState<'all' | 'conflict'>('all');
  const [savingQuickMult, setSavingQuickMult] = useState(false);
  const [probingId, setProbingId] = useState<string | null>(null);

  const [lowestDiscountRate, setLowestDiscountRate] = useState<string>('0.85');
  const [clientDisplayMode, setClientDisplayMode] = useState<'credits' | 'cny'>('credits');
  const [creditsPerYuan, setCreditsPerYuan] = useState<string>('100');

  const [modelModalOpen, setModelModalOpen] = useState(false);
  const [editingModel, setEditingModel] = useState<ModelCatalogDTO | null>(null);
  const [provModalOpen, setProvModalOpen] = useState(false);
  const [editingProvider, setEditingProvider] = useState<ProviderAccountDTO | null>(null);
  const [selectedPresetId, setSelectedPresetId] = useState<string>('');

  const [viewingModel, setViewingModel] = useState<ModelCatalogDTO | null>(null);
  const [viewingProvider, setViewingProvider] = useState<ProviderAccountDTO | null>(null);
  const [viewingTask, setViewingTask] = useState<GenTaskDTO | null>(null);

  const [modelForm] = Form.useForm();
  const [provForm] = Form.useForm();

  const watchedProvModality = (Form.useWatch('modality', provForm) as ModalityKey | undefined) || activeModality;
  const watchedProvProtocol = Form.useWatch('providerCode', provForm) as string | undefined;

  const watchedModelMedia = (Form.useWatch('mediaType', modelForm) as string | undefined) || activeModality;
  const watchedFollowDefault = Form.useWatch('followDefaultMultiplier', modelForm) as boolean | undefined;
  const watchedMode = Form.useWatch('pricingMode', modelForm) as PricingRuleDTO['mode'] | undefined;
  const watchedFixedCost = Form.useWatch('upstreamCostYuan', modelForm);
  const watchedFixedPrice = Form.useWatch('basePriceYuan', modelForm);
  const watchedMatrixRows = Form.useWatch('matrixRows', modelForm) as MatrixFormRow[] | undefined;
  const watchedTokenInCost = Form.useWatch('upstreamInputCostPerMYuan', modelForm);
  const watchedTokenInPrice = Form.useWatch('inputPricePerMYuan', modelForm);
  const watchedTokenOutCost = Form.useWatch('upstreamOutputCostPerMYuan', modelForm);
  const watchedTokenOutPrice = Form.useWatch('outputPricePerMYuan', modelForm);
  const watchedCharCost = Form.useWatch('upstreamCostPerKCharsYuan', modelForm);
  const watchedCharPrice = Form.useWatch('pricePerKCharsYuan', modelForm);

  const getModalityDefaultMultiplier = useCallback(
    (mod: string, cfg: PricingSyncConfigDTO = pricingCfg): number => {
      const m = normalizeModalityKey(mod);
      if (m === 'image') return Number(toDecimal(cfg.image_multiplier, '2.50').toString());
      if (m === 'video') return Number(toDecimal(cfg.video_multiplier, '2.20').toString());
      if (m === 'tts') return Number(toDecimal(cfg.tts_multiplier || cfg.audio_multiplier, '2.50').toString());
      if (m === 'music') return Number(toDecimal(cfg.music_multiplier, '2.20').toString());
      if (m === 'asr') return Number(toDecimal(cfg.asr_multiplier, '2.00').toString());
      return Number(toDecimal(cfg.text_multiplier, '2.00').toString());
    },
    [pricingCfg],
  );

  useEffect(() => {
    setQuickMultDraft(getModalityDefaultMultiplier(uiModality));
  }, [uiModality, getModalityDefaultMultiplier]);

  const loadMetadata = useCallback(async () => {
    if (!token) return;
    const [presetRes, benchRes, cfgRes, sRes, planRes] = await Promise.all([
      adminRequest<PresetsCatalogDTO>('/admin/api/v1/models/presets', { token }).catch(() => null),
      adminRequest<PublicModelBenchmarkDTO[]>('/admin/api/v1/models/public-benchmarks', { token }).catch(() => null),
      adminRequest<PricingSyncConfigDTO>('/admin/api/v1/models/pricing-config', { token }).catch(() => null),
      adminRequest<Record<string, unknown>>('/admin/api/v1/system/settings', { token }).catch(() => null),
      adminRequest<PagePayload<PlanDiscountDTO>>('/admin/api/v1/plans?page=1&page_size=200', { token }).catch(
        () => null,
      ),
    ]);
    if (presetRes?.protocols?.length) setProtocols(presetRes.protocols);
    if (presetRes?.presets) setPresets(presetRes.presets);
    if (benchRes) setBenchmarks(benchRes);
    if (cfgRes) setPricingCfg(cfgRes);
    if (sRes) {
      if (sRes.billing_display_mode === 'cny' || sRes.billing_display_mode === 'credits') {
        setClientDisplayMode(sRes.billing_display_mode);
      }
      if (sRes.credits_per_yuan) {
        setCreditsPerYuan(String(sRes.credits_per_yuan));
      }
    }
    if (planRes?.list?.length) {
      let minRate = toDecimal('1.00');
      for (const pl of planRes.list) {
        if (pl.is_active === false) continue;
        const r = toDecimal(pl.entitlements?.model_discount_rate ?? '1.00', '1.00');
        if (r.gt(0) && r.lt(minRate)) minRate = r;
      }
      setLowestDiscountRate(minRate.toFixed(2));
    }
  }, [token]);

  // Load full catalog & provider pool once per subView or mutation; switching modalities filters in memory in 0ms!
  const loadCatalogAndProviders = useCallback(async () => {
    if (!token) return;
    const [allMRes, allPRes] = await Promise.all([
      adminRequest<PagePayload<ModelCatalogDTO>>('/admin/api/v1/models?page=1&page_size=200', { token }),
      adminRequest<PagePayload<ProviderAccountDTO>>('/admin/api/v1/providers?page=1&page_size=200', { token }),
    ]);
    setAllCatalogModels(allMRes.list ?? []);
    setAllProviders(allPRes.list ?? []);
  }, [token]);

  const loadTasks = useCallback(async () => {
    if (!token) return;
    const qs = `?page=${page}&page_size=${pageSize}`;
    const modQuery = taskModalityFilter === 'all' ? '' : `&modality=${encodeURIComponent(taskModalityFilter)}`;
    const res = await adminRequest<PagePayload<GenTaskDTO>>(`/admin/api/v1/tasks${qs}${modQuery}`, { token });
    setTasks(res.list ?? []);
    setTasksTotal(res.total ?? 0);
  }, [page, pageSize, taskModalityFilter, token]);

  const loadData = useCallback(async () => {
    if (subView === 'tasks') {
      await loadTasks();
    } else {
      await loadCatalogAndProviders();
    }
  }, [loadCatalogAndProviders, loadTasks, subView]);

  useEffect(() => {
    void loadMetadata();
  }, [loadMetadata]);

  useEffect(() => {
    if (subView !== 'tasks') {
      void loadCatalogAndProviders().catch(() => undefined);
    }
  }, [loadCatalogAndProviders, subView]);

  useEffect(() => {
    if (subView === 'tasks') {
      void loadTasks().catch(() => undefined);
    }
  }, [loadTasks, subView]);

  const models = useMemo(
    () => allCatalogModels.filter((m) => normalizeModalityKey(m.media_type) === activeModality),
    [activeModality, allCatalogModels],
  );

  const providers = useMemo(
    () => allProviders.filter((p) => normalizeModalityKey(p.modality || p.provider_code) === activeModality),
    [activeModality, allProviders],
  );

  const protocolsForProvModal = useMemo(
    () => protocols.filter((p) => p.modality === normalizeModalityKey(watchedProvModality)),
    [protocols, watchedProvModality],
  );

  const presetsForProvModal = useMemo(
    () => presets.filter((p) => p.modality === normalizeModalityKey(watchedProvModality)),
    [presets, watchedProvModality],
  );

  const activePresetObj = useMemo(
    () => presets.find((p) => p.id === selectedPresetId) ?? null,
    [presets, selectedPresetId],
  );

  const activeProtocolObj = useMemo(
    () => protocols.find((p) => p.code === watchedProvProtocol) ?? null,
    [protocols, watchedProvProtocol],
  );

  const candidateModelsForProvModal = useMemo(() => {
    const mod = normalizeModalityKey(watchedProvModality);
    const seen = new Map<string, string>();
    for (const m of allCatalogModels) {
      if (normalizeModalityKey(m.media_type) === mod) {
        seen.set(m.model_key, `${m.display_name} (${m.model_key})`);
      }
    }
    for (const b of benchmarks) {
      if (normalizeModalityKey(b.modality) === mod && !seen.has(b.model_key)) {
        seen.set(b.model_key, `${b.display_name} (${b.model_key}) · 自动匹配公开成本`);
      }
    }
    for (const rec of activePresetObj?.recommended_models ?? []) {
      if (!seen.has(rec)) {
        seen.set(rec, `${rec} · 模板推荐`);
      }
    }
    return Array.from(seen.entries()).map(([value, label]) => ({ value, label }));
  }, [activePresetObj?.recommended_models, allCatalogModels, benchmarks, watchedProvModality]);

  const benchmarksForModelModal = useMemo(
    () => benchmarks.filter((b) => normalizeModalityKey(b.modality) === normalizeModalityKey(watchedModelMedia)),
    [benchmarks, watchedModelMedia],
  );

  const findProtocolLabel = useCallback(
    (code?: string) => {
      if (!code) return '-';
      const found = protocols.find((p) => p.code === code);
      if (found) return found.name;
      const dictIt = findDictItem('provider_adapter', code);
      return dictIt?.item_label || code;
    },
    [findDictItem, protocols],
  );

  const lossWarnings = useMemo<TierMarginWarning[]>(() => {
    if (!modelModalOpen) return [];
    const out: TierMarginWarning[] = [];
    const mode = watchedMode || 'fixed';
    if (mode === 'fixed') {
      const w = checkLowestDiscountLoss('单次标准调用', watchedFixedCost, watchedFixedPrice, lowestDiscountRate);
      if (w) out.push(w);
    } else if (mode === 'matrix') {
      for (const row of watchedMatrixRows ?? []) {
        const w = checkLowestDiscountLoss(
          `规格 ${row?.resolution || '-'} / ${row?.durationSec || 0}s`,
          row?.upstreamCostYuan,
          row?.priceYuan,
          lowestDiscountRate,
        );
        if (w) out.push(w);
      }
    } else if (mode === 'token') {
      const wIn = checkLowestDiscountLoss('输入百万 Token', watchedTokenInCost, watchedTokenInPrice, lowestDiscountRate);
      if (wIn) out.push(wIn);
      const wOut = checkLowestDiscountLoss(
        '输出百万 Token',
        watchedTokenOutCost,
        watchedTokenOutPrice,
        lowestDiscountRate,
      );
      if (wOut) out.push(wOut);
    } else if (mode === 'char') {
      const wChar = checkLowestDiscountLoss('每千字符语音', watchedCharCost, watchedCharPrice, lowestDiscountRate);
      if (wChar) out.push(wChar);
    }
    return out;
  }, [
    lowestDiscountRate,
    modelModalOpen,
    watchedCharCost,
    watchedCharPrice,
    watchedFixedCost,
    watchedFixedPrice,
    watchedMatrixRows,
    watchedMode,
    watchedTokenInCost,
    watchedTokenInPrice,
    watchedTokenOutCost,
    watchedTokenOutPrice,
  ]);

  const applyMultiplierAcrossForm = useCallback(
    (multVal: number) => {
      if (!multVal || multVal <= 0) return;
      const fCost = modelForm.getFieldValue('upstreamCostYuan') ?? 0;
      modelForm.setFieldValue('fixedMultiplier', multVal);
      modelForm.setFieldValue('basePriceYuan', Number(calcSalePriceFromMultiplier(fCost, multVal, 4)));

      const inCost = modelForm.getFieldValue('upstreamInputCostPerMYuan') ?? 0;
      const outCost = modelForm.getFieldValue('upstreamOutputCostPerMYuan') ?? 0;
      modelForm.setFieldValue('inTokenMultiplier', multVal);
      modelForm.setFieldValue('outTokenMultiplier', multVal);
      modelForm.setFieldValue('inputPricePerMYuan', Number(calcSalePriceFromMultiplier(inCost, multVal, 4)));
      modelForm.setFieldValue('outputPricePerMYuan', Number(calcSalePriceFromMultiplier(outCost, multVal, 4)));

      const cCost = modelForm.getFieldValue('upstreamCostPerKCharsYuan') ?? 0;
      modelForm.setFieldValue('charMultiplier', multVal);
      modelForm.setFieldValue('pricePerKCharsYuan', Number(calcSalePriceFromMultiplier(cCost, multVal, 4)));

      const rows = [...((modelForm.getFieldValue('matrixRows') as MatrixFormRow[]) ?? [])];
      if (rows.length > 0) {
        const nextRows = rows.map((r) => ({
          ...r,
          multiplier: multVal,
          priceYuan: Number(calcSalePriceFromMultiplier(r.upstreamCostYuan, multVal, 4)),
        }));
        modelForm.setFieldValue('matrixRows', nextRows);
      }
    },
    [modelForm],
  );

  const linkPairFields = (costField: string, multField: string, priceField: string, changed: 'cost' | 'mult' | 'price') => {
    const cost = modelForm.getFieldValue(costField);
    const followDef = Boolean(modelForm.getFieldValue('followDefaultMultiplier'));
    const mult = followDef
      ? getModalityDefaultMultiplier(modelForm.getFieldValue('mediaType') || activeModality)
      : modelForm.getFieldValue(multField);
    const price = modelForm.getFieldValue(priceField);
    if (changed === 'cost') {
      if (mult !== null && mult !== undefined && toDecimal(mult).gt(0)) {
        modelForm.setFieldValue(multField, mult);
        modelForm.setFieldValue(priceField, Number(calcSalePriceFromMultiplier(cost, mult, 4)));
      } else {
        modelForm.setFieldValue(multField, calcMarkupMultiplier(cost, price));
      }
    } else if (changed === 'mult') {
      if (toDecimal(cost).gt(0) && mult !== null && mult !== undefined) {
        modelForm.setFieldValue(priceField, Number(calcSalePriceFromMultiplier(cost, mult, 4)));
      }
    } else {
      modelForm.setFieldValue(multField, calcMarkupMultiplier(cost, price));
    }
  };

  const linkMatrixRow = (idx: number, changed: 'cost' | 'mult' | 'price') => {
    const rows = [...((modelForm.getFieldValue('matrixRows') as MatrixFormRow[]) ?? [])];
    const row = rows[idx];
    if (!row) return;
    const followDef = Boolean(modelForm.getFieldValue('followDefaultMultiplier'));
    if (followDef) {
      row.multiplier = getModalityDefaultMultiplier(modelForm.getFieldValue('mediaType') || activeModality);
    }
    if (changed === 'cost') {
      if (row.multiplier !== null && row.multiplier !== undefined && toDecimal(row.multiplier).gt(0)) {
        row.priceYuan = Number(calcSalePriceFromMultiplier(row.upstreamCostYuan, row.multiplier, 4));
      } else {
        row.multiplier = calcMarkupMultiplier(row.upstreamCostYuan, row.priceYuan);
      }
    } else if (changed === 'mult') {
      if (toDecimal(row.upstreamCostYuan).gt(0) && row.multiplier !== null && row.multiplier !== undefined) {
        row.priceYuan = Number(calcSalePriceFromMultiplier(row.upstreamCostYuan, row.multiplier, 4));
      }
    } else {
      row.multiplier = calcMarkupMultiplier(row.upstreamCostYuan, row.priceYuan);
    }
    rows[idx] = { ...row };
    modelForm.setFieldValue('matrixRows', rows);
  };

  const applyPresetToProviderForm = (preset: ChannelPresetSpecDTO) => {
    setSelectedPresetId(preset.id);
    provForm.setFieldsValue({
      modality: preset.modality,
      vendorPreset: preset.id,
      providerCode: preset.default_protocol,
      name: preset.default_channel_name,
      baseUrl: preset.default_base_url,
      supportedModels: preset.recommended_models,
    });
  };

  const openCreateProvider = () => {
    setEditingProvider(null);
    const modPresets = presets.filter((p) => p.modality === activeModality);
    const firstPreset = modPresets[0];
    const firstProto = protocols.find((p) => p.modality === activeModality)?.code || 'openai_chat';
    setSelectedPresetId(firstPreset?.id || '');
    provForm.setFieldsValue({
      modality: activeModality,
      vendorPreset: firstPreset?.id || '',
      providerCode: firstPreset?.default_protocol || firstProto,
      name: firstPreset?.default_channel_name || '',
      baseUrl: firstPreset?.default_base_url || 'https://api.example.com/v1',
      plainApiKey: '',
      priority: 10,
      weight: 100,
      qpsLimit: 25,
      costFactor: 1.0,
      supportedModels: firstPreset?.recommended_models ?? [],
      mappingRows: [],
      isActive: true,
    });
    setProvModalOpen(true);
  };

  const openEditProvider = (record: ProviderAccountDTO) => {
    setEditingProvider(record);
    setSelectedPresetId(record.vendor_preset || '');
    const mappingRows: MappingFormRow[] = Object.entries(record.model_mapping ?? {}).map(([fromModel, toUpstream]) => ({
      fromModel,
      toUpstream,
    }));
    provForm.setFieldsValue({
      modality: normalizeModalityKey(record.modality || record.provider_code),
      vendorPreset: record.vendor_preset || '',
      providerCode: record.protocol || record.provider_code,
      name: record.name,
      baseUrl: record.base_url,
      plainApiKey: '',
      priority: record.priority ?? 10,
      weight: record.weight ?? 100,
      qpsLimit: record.qps_limit ?? 25,
      costFactor: Number(toDecimal(record.cost_factor ?? '1.00', '1.00').toString()),
      supportedModels: record.supported_models ?? [],
      mappingRows,
      isActive: record.is_active !== false,
    });
    setProvModalOpen(true);
  };

  const fillModelFromBenchmark = (benchKey: string) => {
    const b = benchmarks.find((it) => it.model_key === benchKey);
    if (!b) return;
    const defMult = getModalityDefaultMultiplier(b.modality);
    const matrixRows: MatrixFormRow[] =
      b.pricing_mode === 'matrix' && (b.matrix_costs?.length ?? 0) > 0
        ? (b.matrix_costs ?? []).map((r) => {
            const c = Number(toDecimal(r.upstream_cost_yuan).toString());
            return {
              resolution: r.resolution,
              durationSec: r.duration_sec,
              upstreamCostYuan: c,
              multiplier: defMult,
              priceYuan: Number(calcSalePriceFromMultiplier(c, defMult, 4)),
              minTierLevel: r.min_tier_level ?? 0,
            };
          })
        : [
            {
              resolution: '720p',
              durationSec: 5,
              upstreamCostYuan: 0.09,
              multiplier: defMult,
              priceYuan: Number(calcSalePriceFromMultiplier(0.09, defMult, 4)),
              minTierLevel: 0,
            },
          ];

    const fCost = Number(toDecimal(b.upstream_cost_yuan || '0.10').toString());
    const inCost = Number(toDecimal(b.upstream_input_cost_per_m_yuan || '1.00').toString());
    const outCost = Number(toDecimal(b.upstream_output_cost_per_m_yuan || '4.00').toString());
    const chCost = Number(toDecimal(b.upstream_cost_per_k_chars_yuan || '0.12').toString());

    modelForm.setFieldsValue({
      modelKey: b.model_key,
      displayName: b.display_name,
      mediaType: b.modality,
      upstreamModelId: b.aliases?.[0] || b.model_key,
      pricingMode: b.pricing_mode,
      followDefaultMultiplier: true,
      priceSyncSource: b.source,
      upstreamCostYuan: fCost,
      fixedMultiplier: defMult,
      basePriceYuan: Number(calcSalePriceFromMultiplier(fCost, defMult, 4)),
      matrixRows,
      upstreamInputCostPerMYuan: inCost,
      inTokenMultiplier: defMult,
      inputPricePerMYuan: Number(calcSalePriceFromMultiplier(inCost, defMult, 4)),
      upstreamOutputCostPerMYuan: outCost,
      outTokenMultiplier: defMult,
      outputPricePerMYuan: Number(calcSalePriceFromMultiplier(outCost, defMult, 4)),
      upstreamCostPerKCharsYuan: chCost,
      charMultiplier: defMult,
      pricePerKCharsYuan: Number(calcSalePriceFromMultiplier(chCost, defMult, 4)),
    });
    void message.success(`已带出「${b.display_name}」公开基准成本并按 ${defMult}× 倍率算好售价`);
  };

  const openCreateModel = () => {
    setEditingModel(null);
    const modTab = MODALITY_TABS.find((m) => m.key === activeModality) ?? MODALITY_TABS[0];
    const defMult = getModalityDefaultMultiplier(activeModality);
    modelForm.setFieldsValue({
      benchmarkPicker: undefined,
      modelKey: '',
      displayName: '',
      mediaType: activeModality,
      upstreamModelId: '',
      minTierLevel: 0,
      pricingMode: modTab.defaultPricingMode,
      followDefaultMultiplier: true,
      priceSyncSource: 'builtin_cn_catalog',
      upstreamCostYuan: 0.12,
      fixedMultiplier: defMult,
      basePriceYuan: Number(calcSalePriceFromMultiplier(0.12, defMult, 4)),
      matrixRows: [
        {
          resolution: '720p',
          durationSec: 5,
          upstreamCostYuan: 0.09,
          multiplier: defMult,
          priceYuan: Number(calcSalePriceFromMultiplier(0.09, defMult, 4)),
          minTierLevel: 0,
        },
        {
          resolution: '1080p',
          durationSec: 5,
          upstreamCostYuan: 0.16,
          multiplier: defMult,
          priceYuan: Number(calcSalePriceFromMultiplier(0.16, defMult, 4)),
          minTierLevel: 20,
        },
      ],
      upstreamInputCostPerMYuan: 1.0,
      inTokenMultiplier: defMult,
      inputPricePerMYuan: Number(calcSalePriceFromMultiplier(1.0, defMult, 4)),
      upstreamOutputCostPerMYuan: 4.0,
      outTokenMultiplier: defMult,
      outputPricePerMYuan: Number(calcSalePriceFromMultiplier(4.0, defMult, 4)),
      fallbackPriceYuan: 0.02,
      upstreamCostPerKCharsYuan: 0.12,
      charMultiplier: defMult,
      pricePerKCharsYuan: Number(calcSalePriceFromMultiplier(0.12, defMult, 4)),
      minChargeYuan: 0.01,
      isActive: true,
    });
    setModelModalOpen(true);
  };

  const openEditModel = (record: ModelCatalogDTO) => {
    setEditingModel(record);
    const pr = record.pricing_rule ?? { mode: 'fixed' };
    const mode = pr.mode || 'fixed';
    const fixedCost = Number(toDecimal(pr.upstream_cost_yuan ?? '0').toString());
    const fixedPrice = Number(toDecimal(pr.base_price_yuan ?? '0').toString());
    const inCost = Number(toDecimal(pr.upstream_input_cost_per_m_yuan ?? '1').toString());
    const inPrice = Number(toDecimal(pr.input_price_per_m_yuan ?? '2').toString());
    const outCost = Number(toDecimal(pr.upstream_output_cost_per_m_yuan ?? '4').toString());
    const outPrice = Number(toDecimal(pr.output_price_per_m_yuan ?? '8').toString());
    const charCost = Number(toDecimal(pr.upstream_cost_per_k_chars_yuan ?? '0.12').toString());
    const charPrice = Number(toDecimal(pr.price_per_k_chars_yuan ?? '0.3').toString());

    const matrixRows: MatrixFormRow[] = (pr.rules ?? []).map((r) => {
      const c = Number(toDecimal(r.upstream_cost_yuan).toString());
      const p = Number(toDecimal(r.price_yuan).toString());
      return {
        resolution: r.resolution,
        durationSec: r.duration_sec,
        upstreamCostYuan: c,
        multiplier: calcMarkupMultiplier(c, p),
        priceYuan: p,
        minTierLevel: r.min_tier_level ?? 0,
      };
    });

    modelForm.setFieldsValue({
      benchmarkPicker: undefined,
      modelKey: record.model_key,
      displayName: record.display_name,
      mediaType: record.media_type,
      upstreamModelId: record.upstream_model_id,
      minTierLevel: record.min_tier_level,
      pricingMode: mode,
      followDefaultMultiplier: record.follow_default_multiplier !== false,
      priceSyncSource: record.price_sync_source || 'manual',
      upstreamCostYuan: fixedCost,
      fixedMultiplier: calcMarkupMultiplier(fixedCost, fixedPrice),
      basePriceYuan: fixedPrice,
      matrixRows:
        matrixRows.length > 0
          ? matrixRows
          : [{ resolution: '720p', durationSec: 5, upstreamCostYuan: 0.09, multiplier: 2.2, priceYuan: 0.2, minTierLevel: 0 }],
      upstreamInputCostPerMYuan: inCost,
      inTokenMultiplier: calcMarkupMultiplier(inCost, inPrice),
      inputPricePerMYuan: inPrice,
      upstreamOutputCostPerMYuan: outCost,
      outTokenMultiplier: calcMarkupMultiplier(outCost, outPrice),
      outputPricePerMYuan: outPrice,
      fallbackPriceYuan: Number(toDecimal(pr.fallback_price_yuan ?? '0.02').toString()),
      upstreamCostPerKCharsYuan: charCost,
      charMultiplier: calcMarkupMultiplier(charCost, charPrice),
      pricePerKCharsYuan: charPrice,
      minChargeYuan: Number(toDecimal(pr.min_charge_yuan ?? '0.01').toString()),
      isActive: record.is_active !== false,
    });
    setModelModalOpen(true);
  };

  const handlePreviewPublicPriceSync = async (refreshRemote = false) => {
    if (!token) return;
    if (refreshRemote) {
      setRefreshingRemotePrices(true);
    } else {
      setSyncingPrices(true);
    }
    try {
      const qs = refreshRemote ? '?refresh_remote=1' : '';
      const preview = await adminRequest<PricingSyncPreviewDTO>(`/admin/api/v1/models/sync-preview${qs}`, {
        method: 'POST',
        token,
      });
      if (refreshRemote) {
        const benchRes = await adminRequest<PublicModelBenchmarkDTO[]>('/admin/api/v1/models/public-benchmarks', {
          token,
        }).catch(() => null);
        if (benchRes) setBenchmarks(benchRes);
      }
      if (!preview.diffs || preview.diffs.length === 0) {
        if (refreshRemote && syncPreview) {
          setSyncPreview(null);
          setSelectedSyncKeys([]);
        }
        void message.success(`所有模型价格已与公开基准一致（共核对 ${preview.unchanged_count} 个模型）`);
        return;
      }
      setDiffFilterMode('all');
      setSelectedSyncKeys(preview.diffs.filter((d) => !d.has_conflict).map((d) => d.model_key));
      setSyncPreview(preview);
      if (refreshRemote) {
        void message.success(`已拉取最新远端公开库（共 ${preview.total_benchmarks} 个基准模型）`);
      }
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '拉取公开价格对比失败');
    } finally {
      setSyncingPrices(false);
      setRefreshingRemotePrices(false);
    }
  };

  const handleConfirmApplyPriceSync = async () => {
    if (!token || selectedSyncKeys.length === 0) return;
    setApplyingSync(true);
    try {
      const res = await adminRequest<PricingSyncResultDTO>('/admin/api/v1/models/sync-apply', {
        method: 'POST',
        token,
        body: { model_keys: selectedSyncKeys },
      });
      setSyncPreview(null);
      setSelectedSyncKeys([]);
      void message.success(`已更新 ${res.updated_models} 个模型价格`);
      await loadCatalogAndProviders();
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '应用价格同步失败');
    } finally {
      setApplyingSync(false);
    }
  };

  const handleApplyQuickModalityMultiplier = async () => {
    if (!token || !quickMultDraft || quickMultDraft <= 0) return;
    setSavingQuickMult(true);
    try {
      const nextCfg: PricingSyncConfigDTO = {
        ...pricingCfg,
        text_multiplier:
          uiModality === 'text' ? toFixedDecimalString(quickMultDraft, 2) : pricingCfg.text_multiplier,
        image_multiplier:
          uiModality === 'image' ? toFixedDecimalString(quickMultDraft, 2) : pricingCfg.image_multiplier,
        video_multiplier:
          uiModality === 'video' ? toFixedDecimalString(quickMultDraft, 2) : pricingCfg.video_multiplier,
        tts_multiplier:
          uiModality === 'tts'
            ? toFixedDecimalString(quickMultDraft, 2)
            : pricingCfg.tts_multiplier || pricingCfg.audio_multiplier || '2.50',
        music_multiplier:
          uiModality === 'music' ? toFixedDecimalString(quickMultDraft, 2) : pricingCfg.music_multiplier || '2.20',
        asr_multiplier:
          uiModality === 'asr' ? toFixedDecimalString(quickMultDraft, 2) : pricingCfg.asr_multiplier || '2.00',
      };
      const res = await adminRequest<{ config: PricingSyncConfigDTO; updated_models: number }>(
        '/admin/api/v1/models/pricing-config',
        {
          method: 'PUT',
          token,
          body: { config: nextCfg, recalculate_following: true },
        },
      );
      setPricingCfg(res.config);
      void message.success(`已应用默认倍率 ${quickMultDraft}×，共自动重算 ${res.updated_models} 个跟随模型售价`);
      await loadData();
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '应用模态默认倍率失败');
    } finally {
      setSavingQuickMult(false);
    }
  };

  const submitModelPayload = async () => {
    if (!token) return;
    const vals = await modelForm.validateFields();
    const mode = (vals.pricingMode || 'fixed') as PricingRuleDTO['mode'];
    const followDefault = Boolean(vals.followDefaultMultiplier);

    const matrixRules: PricingMatrixRowDTO[] =
      mode === 'matrix'
        ? ((vals.matrixRows as MatrixFormRow[]) ?? []).map((r) => ({
            resolution: String(r.resolution || '720p').trim(),
            duration_sec: Number(r.durationSec ?? 5),
            upstream_cost_yuan: toDecimal(r.upstreamCostYuan).toString(),
            price_yuan: toDecimal(r.priceYuan).toString(),
            min_tier_level: Number(r.minTierLevel ?? 0),
          }))
        : [];

    const pricingRule: PricingRuleDTO = {
      mode,
      base_price_yuan:
        mode === 'matrix' && matrixRules.length > 0
          ? matrixRules[0].price_yuan
          : toDecimal(vals.basePriceYuan ?? 0).toString(),
      upstream_cost_yuan:
        mode === 'matrix' && matrixRules.length > 0
          ? matrixRules[0].upstream_cost_yuan
          : toDecimal(vals.upstreamCostYuan ?? 0).toString(),
      rules: mode === 'matrix' ? matrixRules : undefined,
      input_price_per_m_yuan: toDecimal(vals.inputPricePerMYuan ?? 0).toString(),
      output_price_per_m_yuan: toDecimal(vals.outputPricePerMYuan ?? 0).toString(),
      upstream_input_cost_per_m_yuan: toDecimal(vals.upstreamInputCostPerMYuan ?? 0).toString(),
      upstream_output_cost_per_m_yuan: toDecimal(vals.upstreamOutputCostPerMYuan ?? 0).toString(),
      fallback_price_yuan: toDecimal(vals.fallbackPriceYuan ?? '0.02').toString(),
      price_per_k_chars_yuan: toDecimal(vals.pricePerKCharsYuan ?? 0).toString(),
      upstream_cost_per_k_chars_yuan: toDecimal(vals.upstreamCostPerKCharsYuan ?? 0).toString(),
      min_charge_yuan: toDecimal(vals.minChargeYuan ?? '0.01').toString(),
    };

    const doSave = async () => {
      const item: ModelCatalogDTO = {
        ...(editingModel ?? {}),
        model_key: String(vals.modelKey).trim(),
        display_name: String(vals.displayName).trim(),
        media_type: vals.mediaType,
        provider_code: editingModel?.provider_code || '',
        upstream_model_id: String(vals.upstreamModelId || vals.modelKey).trim(),
        min_tier_level: Number(vals.minTierLevel ?? 0),
        follow_default_multiplier: followDefault,
        price_sync_source: followDefault ? vals.priceSyncSource || 'builtin_cn_catalog' : 'manual',
        pricing_rule: pricingRule,
        is_active: vals.isActive !== false,
      };
      await adminRequest('/admin/api/v1/models', {
        method: 'POST',
        token,
        body: item,
      });
      setModelModalOpen(false);
      setEditingModel(null);
      void message.success(editingModel ? '模型价格已更新' : '模型已添加');
      await loadData();
    };

    if (lossWarnings.length > 0) {
      await new Promise<void>((resolve, reject) => {
        modal.confirm({
          title: '检测到会员折后价低于基准成本，确认继续保存？',
          content: `当前最低会员折扣率 (${lowestDiscountRate}) 下有 ${lossWarnings.length} 项规格可能产生负毛利。`,
          okText: '确认按当前售价保存',
          cancelText: '返回调整',
          onOk: async () => {
            try {
              await doSave();
              resolve();
            } catch (err) {
              void message.error(err instanceof Error ? err.message : '保存模型失败');
              reject(err);
            }
          },
          onCancel: () => reject(new Error('cancelled')),
        });
      });
      return;
    }

    try {
      await doSave();
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '保存模型失败');
      throw err;
    }
  };

  const modalityHeaderCard = (
    <div className="pm-table-card" style={{ padding: '12px 16px', marginBottom: 14 }}>
      <Flex align="center" justify="space-between" wrap gap={12}>
        <Segmented
          value={uiModality}
          options={MODALITY_SEGMENT_OPTIONS}
          onChange={(val) => switchModalityParam(String(val))}
        />

        {subView === 'catalog' && (
          <Space size={8} wrap>
            <span style={{ fontSize: 13, opacity: 0.78 }}>
              {`${MODALITY_TABS.find((m) => m.key === uiModality)?.shortLabel ?? ''}默认倍率`}
            </span>
            <InputNumber
              size="small"
              min={0.5}
              max={50}
              step={0.1}
              precision={2}
              value={quickMultDraft}
              addonAfter="×"
              style={{ width: 112 }}
              onChange={(v) => setQuickMultDraft(Number(v ?? 2))}
            />
            <Button
              size="small"
              loading={savingQuickMult}
              onClick={() => void handleApplyQuickModalityMultiplier()}
            >
              应用倍率
            </Button>
            <Button
              type="primary"
              ghost
              size="small"
              icon={<SyncOutlined spin={syncingPrices} />}
              loading={syncingPrices}
              onClick={() => void handlePreviewPublicPriceSync(false)}
            >
              同步公开价格
            </Button>
          </Space>
        )}
      </Flex>
    </div>
  );

  return (
    <div>
      {/* ==================== 1. 渠道配置 (/models/providers) ==================== */}
      {subView === 'providers' && (
        <>
          {modalityHeaderCard}

          <EnterpriseTable<ProviderAccountDTO>
            rowKey="id"
            headerTitle={`${MODALITY_TABS.find((m) => m.key === activeModality)?.label ?? ''} · 负载渠道池`}
            data={providers}
            onRefresh={loadData}
            exportFileName={`halocanvas_channels_${activeModality}`}
            filterFields={[
              { name: 'kw', label: '渠道检索', placeholder: '渠道名称、Base URL 或承载模型', width: 220 },
              {
                name: 'proto',
                label: '调用协议',
                type: 'select',
                width: 220,
                options: protocols
                  .filter((p) => p.modality === activeModality)
                  .map((p) => ({ value: p.code, label: p.name })),
              },
            ]}
            matchFilter={(r, f) => {
              if (
                f.kw &&
                !`${r.name} ${r.base_url} ${(r.supported_models ?? []).join(' ')}`
                  .toLowerCase()
                  .includes(f.kw.toLowerCase())
              ) {
                return false;
              }
              if (f.proto && (r.protocol || r.provider_code) !== f.proto) return false;
              return true;
            }}
            primaryAction={{
              label: `新增${MODALITY_TABS.find((m) => m.key === activeModality)?.shortLabel ?? ''}渠道`,
              icon: <PlusOutlined />,
              onClick: openCreateProvider,
            }}
            onBatchDelete={async (ids) => {
              if (!token) return;
              await Promise.all(
                ids.map((id) =>
                  adminRequest(`/admin/api/v1/providers/${encodeURIComponent(id)}`, {
                    method: 'DELETE',
                    token,
                  }),
                ),
              );
              setViewingProvider(null);
              await loadData();
            }}
            columns={[
              {
                title: '渠道名称',
                dataIndex: 'name',
                render: (v: string, r) => (
                  <Flex align="center" gap={10}>
                    <AiBrandIcon brand={r.vendor_preset} modelOrName={v} protocol={r.provider_code} size={20} />
                    <div style={{ minWidth: 0 }}>
                      <strong>{v}</strong>
                      <div style={{ fontSize: 12, opacity: 0.65 }}>{r.base_url}</div>
                    </div>
                  </Flex>
                ),
              },
              {
                title: '调用协议',
                dataIndex: 'provider_code',
                render: (v: string) => {
                  const it = findDictItem('provider_adapter', v);
                  return <Tag color={it?.tag_color || 'geekblue'}>{findProtocolLabel(v)}</Tag>;
                },
              },
              {
                title: '负载均衡与成本系数',
                key: 'lb',
                render: (_, r) => (
                  <Space size={4} wrap>
                    <Tag color="blue" style={{ margin: 0 }}>{`优先级 P${r.priority ?? 10}`}</Tag>
                    <Tag style={{ margin: 0 }}>{`权重 ${r.weight ?? 100}`}</Tag>
                    <Tag
                      color={toDecimal(r.cost_factor ?? '1', '1').lt(1) ? 'green' : 'default'}
                      style={{ margin: 0 }}
                    >
                      {`成本系数 ${toFixedDecimalString(r.cost_factor ?? '1.00', 2)}×`}
                    </Tag>
                  </Space>
                ),
              },
              {
                title: '承载模型池',
                key: 'models',
                render: (_, r) => {
                  const list = r.supported_models ?? [];
                  if (list.length === 0) {
                    return <span style={{ opacity: 0.45, fontSize: 12 }}>未绑定模型</span>;
                  }
                  const mapping = r.model_mapping ?? {};
                  return (
                    <Flex wrap gap={4}>
                      {list.slice(0, 4).map((mk) => (
                        <Tag key={mk} style={{ margin: 0 }}>
                          <code>{mapping[mk] ? `${mk} → ${mapping[mk]}` : mk}</code>
                        </Tag>
                      ))}
                      {list.length > 4 && <Tag style={{ margin: 0 }}>{`+${list.length - 4}`}</Tag>}
                    </Flex>
                  );
                },
              },
              {
                title: '密钥池',
                dataIndex: 'masked_api_key',
                render: (v: string) =>
                  !v || v === 'sk-s****dmin' || v === '****' ? (
                    <Tag color="warning" style={{ margin: 0 }}>
                      待填写真实密钥
                    </Tag>
                  ) : (
                    <code>{v}</code>
                  ),
              },
              {
                title: '健康度与延迟',
                key: 'health',
                render: (_, r) => {
                  const unconfiguredKey =
                    !r.masked_api_key ||
                    r.masked_api_key === 'sk-s****dmin' ||
                    r.masked_api_key === '****';
                  if (r.is_active && unconfiguredKey) {
                    return <Badge status="warning" text="待填密钥（客户端暂隐藏）" />;
                  }
                  const hs = r.health_status || (r.is_active ? 'healthy' : 'disabled');
                  return (
                    <div>
                      <Badge
                        status={hs === 'healthy' ? 'success' : hs === 'cooldown' ? 'warning' : 'default'}
                        text={hs === 'healthy' ? '健康在线' : hs === 'cooldown' ? '故障熔断冷却中' : '已停用'}
                      />
                      {r.avg_latency_ms ? (
                        <div className="tabular-nums" style={{ fontSize: 12, opacity: 0.65 }}>
                          {`平均 ${r.avg_latency_ms} ms`}
                        </div>
                      ) : null}
                    </div>
                  );
                },
              },
              {
                title: '启用',
                dataIndex: 'is_active',
                width: 92,
                render: (v: boolean, r) => (
                  <Switch
                    size="small"
                    checked={v !== false}
                    checkedChildren="在线"
                    unCheckedChildren="停用"
                    onChange={async (checked) => {
                      if (!token) return;
                      try {
                        await adminRequest('/admin/api/v1/providers', {
                          method: 'POST',
                          token,
                          body: {
                            account: { ...r, is_active: checked },
                            plain_api_key: '',
                          },
                        });
                        void message.success(checked ? '渠道已加入负载池' : '渠道已摘除');
                        await loadData();
                      } catch (err) {
                        void message.error(err instanceof Error ? err.message : '更新渠道状态失败');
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
                    <Button
                      size="small"
                      icon={<ThunderboltOutlined />}
                      loading={probingId === r.id}
                      onClick={async () => {
                        if (!token) return;
                        setProbingId(r.id);
                        try {
                          const probe = await adminRequest<ProviderProbeResultDTO>(
                            `/admin/api/v1/providers/${encodeURIComponent(r.id)}/test`,
                            { method: 'POST', token },
                          );
                          if (probe.reachable) {
                            void message.success(`${probe.channel_name} 连通正常（${probe.latency_ms}ms · ${probe.status_text}）`);
                          } else {
                            void message.warning(`${probe.channel_name} 探测异常：${probe.status_text}`);
                          }
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '测速失败');
                        } finally {
                          setProbingId(null);
                        }
                      }}
                    >
                      测速
                    </Button>
                    <Button size="small" icon={<EyeOutlined />} onClick={() => setViewingProvider(r)}>
                      查看
                    </Button>
                    <Button size="small" icon={<EditOutlined />} onClick={() => openEditProvider(r)}>
                      编辑
                    </Button>
                    <Popconfirm
                      title={`确认删除渠道「${r.name}」？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/providers/${encodeURIComponent(r.id)}`, {
                            method: 'DELETE',
                            token,
                          });
                          void message.success('渠道已删除');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除渠道失败');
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

      {/* ==================== 2. 模型列表 (/models/catalog) ==================== */}
      {subView === 'catalog' && (
        <>
          {modalityHeaderCard}

          <EnterpriseTable<ModelCatalogDTO>
            rowKey="model_key"
            headerTitle={`${MODALITY_TABS.find((m) => m.key === activeModality)?.label ?? ''} · 定价与负载总览`}
            data={models}
            onRefresh={loadData}
            exportFileName={`halocanvas_models_${activeModality}`}
            filterFields={[
              { name: 'kw', label: '模型检索', placeholder: 'Model Key 或展示名称', width: 210 },
              {
                name: 'sync_mode',
                label: '定价策略',
                type: 'select',
                width: 165,
                options: [
                  { value: 'follow', label: '跟随模态默认倍率' },
                  { value: 'manual', label: '独立自定义定价' },
                ],
              },
            ]}
            matchFilter={(r, f) => {
              if (f.kw && !`${r.model_key} ${r.display_name}`.toLowerCase().includes(f.kw.toLowerCase())) return false;
              if (f.sync_mode === 'follow' && r.follow_default_multiplier === false) return false;
              if (f.sync_mode === 'manual' && r.follow_default_multiplier !== false) return false;
              return true;
            }}
            primaryAction={{
              label: `新增${MODALITY_TABS.find((m) => m.key === activeModality)?.shortLabel ?? ''}模型`,
              icon: <PlusOutlined />,
              onClick: openCreateModel,
            }}
            onBatchDelete={async (keys) => {
              if (!token) return;
              await Promise.all(
                keys.map((mk) =>
                  adminRequest(`/admin/api/v1/models/${encodeURIComponent(mk)}`, {
                    method: 'DELETE',
                    token,
                  }),
                ),
              );
              setViewingModel(null);
              await loadData();
            }}
            columns={[
              { title: '模型标识', dataIndex: 'model_key', render: (v: string) => <code>{v}</code> },
              {
                title: '展示名称',
                dataIndex: 'display_name',
                render: (v: string, r) => (
                  <Space size={8}>
                    <AiBrandIcon modelOrName={`${r.model_key} ${v}`} protocol={r.provider_code} size={18} />
                    <strong>{v}</strong>
                  </Space>
                ),
              },
              {
                title: '倍率策略与成本源',
                key: 'strategy',
                render: (_, r) => {
                  const srcInfo = formatPriceSourceLabel(r.price_sync_source);
                  const follow = r.follow_default_multiplier !== false;
                  return (
                    <Space size={4} wrap>
                      <Tag color={follow ? 'blue' : 'gold'} style={{ margin: 0 }}>
                        {follow ? `跟随默认 ${r.effective_multiplier || '2.00'}×` : '独立定价'}
                      </Tag>
                      <Tag color={srcInfo.color} style={{ margin: 0 }}>
                        {srcInfo.text}
                      </Tag>
                    </Space>
                  );
                },
              },
              {
                title: '平台对外售价 (¥) 与基准成本',
                key: 'pricing',
                render: (_, r) => {
                  const s = summarizeModelPrice(r.pricing_rule, clientDisplayMode, creditsPerYuan);
                  return (
                    <div>
                      <div className="tabular-nums" style={{ fontWeight: 600 }}>
                        {s.main}
                      </div>
                      <div className="tabular-nums" style={{ fontSize: 12, opacity: 0.68 }}>
                        {s.costSub}
                        {s.clientSub ? ` · ${s.clientSub}` : ''}
                      </div>
                    </div>
                  );
                },
              },
              {
                title: '智能负载渠道池',
                key: 'channels',
                render: (_, r) => {
                  const bound = r.bound_channels ?? [];
                  const activeCnt = r.active_channel_count ?? 0;
                  if (activeCnt === 0) {
                    return <Tag color="error">无在线渠道（客户端已隐藏）</Tag>;
                  }
                  if (r.has_live_channel === false) {
                    return (
                      <Space size={4} wrap>
                        <Tag color="warning" style={{ margin: 0 }}>
                          待填密钥（客户端暂隐藏）
                        </Tag>
                        {bound.slice(0, 1).map((ch) => (
                          <Tag key={ch.id} style={{ margin: 0 }}>
                            {ch.name}
                          </Tag>
                        ))}
                      </Space>
                    );
                  }
                  return (
                    <Space size={4} wrap>
                      <Tag color="success" style={{ margin: 0 }}>{`${activeCnt} 渠道就绪`}</Tag>
                      {bound.slice(0, 2).map((ch) => (
                        <Tooltip
                          key={ch.id}
                          title={`协议: ${findProtocolLabel(ch.protocol)} · 权重 ${ch.weight} · 成本系数 ${ch.cost_factor}×`}
                        >
                          <Tag
                            color={ch.health_status === 'cooldown' ? 'warning' : 'default'}
                            style={{ margin: 0 }}
                          >
                            {`${ch.name} (P${ch.priority})`}
                          </Tag>
                        </Tooltip>
                      ))}
                      {bound.length > 2 && <Tag style={{ margin: 0 }}>{`+${bound.length - 2}`}</Tag>}
                    </Space>
                  );
                },
              },
              {
                title: '可用范围',
                dataIndex: 'min_tier_level',
                width: 105,
                render: (tier: number) =>
                  tier >= 20 ? <Tag color="warning">{`会员 ≥ ${tier}`}</Tag> : <Tag>全员可用</Tag>,
              },
              {
                title: '上架状态',
                dataIndex: 'is_active',
                width: 92,
                render: (active: boolean, r) => (
                  <Switch
                    size="small"
                    checked={active !== false}
                    checkedChildren="启用"
                    unCheckedChildren="停用"
                    onChange={async (checked) => {
                      if (!token) return;
                      try {
                        await adminRequest('/admin/api/v1/models', {
                          method: 'POST',
                          token,
                          body: { ...r, is_active: checked },
                        });
                        void message.success(checked ? `已上架 ${r.display_name}` : `已下架 ${r.display_name}`);
                        await loadData();
                      } catch (err) {
                        void message.error(err instanceof Error ? err.message : '切换模型状态失败');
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
                    <Button size="small" icon={<EyeOutlined />} onClick={() => setViewingModel(r)}>
                      查看
                    </Button>
                    <Button size="small" icon={<EditOutlined />} onClick={() => openEditModel(r)}>
                      编辑定价
                    </Button>
                    <Popconfirm
                      title={`确认删除模型「${r.display_name}」？`}
                      onConfirm={async () => {
                        if (!token) return;
                        try {
                          await adminRequest(`/admin/api/v1/models/${encodeURIComponent(r.model_key)}`, {
                            method: 'DELETE',
                            token,
                          });
                          void message.success('模型已删除');
                          await loadData();
                        } catch (err) {
                          void message.error(err instanceof Error ? err.message : '删除模型失败');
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

      {/* ==================== 3. 调用明细 (/models/tasks) ==================== */}
      {subView === 'tasks' && (
        <>
          <div className="pm-table-card" style={{ padding: '12px 16px', marginBottom: 14 }}>
            <Segmented
              value={uiTaskModality}
              options={TASK_MODALITY_SEGMENT_OPTIONS}
              onChange={(val) => switchModalityParam(String(val))}
            />
          </div>

          <EnterpriseTable<GenTaskDTO>
            rowKey="id"
            headerTitle={t('menu.modelsTasks')}
            data={tasks}
            serverTotal={tasksTotal}
            onBatchDelete={async (_, rows) => {
              if (!token) return;
              const deletable = rows.filter((r) => r.status !== 'running' && r.status !== 'queued');
              if (deletable.length === 0) {
                throw new Error('运行中或排队中的任务不可直接删除');
              }
              await Promise.all(
                deletable.map((r) =>
                  adminRequest(`/admin/api/v1/tasks/${encodeURIComponent(r.id)}`, {
                    method: 'DELETE',
                    token,
                  }),
                ),
              );
              setViewingTask(null);
              await loadData();
            }}
            batchActions={[
              {
                key: 'batch-retry',
                label: '批量重试异步任务',
                onClick: async (ids, rows, clear) => {
                  if (!token) return;
                  const asyncRows = rows.filter((r) => r.call_mode !== 'sync');
                  if (asyncRows.length === 0) {
                    void message.info('同步对话记录无需异步队列重试');
                    return;
                  }
                  await Promise.all(
                    asyncRows.map((r) => adminRequest(`/admin/api/v1/tasks/${r.id}/retry`, { method: 'POST', token })),
                  );
                  clear();
                  void message.success(`已重试 ${ids.length} 条任务`);
                  await loadData();
                },
              },
              {
                key: 'batch-refund',
                label: '批量退回冻结款',
                danger: true,
                onClick: async (ids, _, clear) => {
                  if (!token) return;
                  await Promise.all(
                    ids.map((id) => adminRequest(`/admin/api/v1/tasks/${id}/refund`, { method: 'POST', token })),
                  );
                  clear();
                  void message.success(`已批量处理 ${ids.length} 条记录退款`);
                  await loadData();
                },
              },
            ]}
            onRefresh={loadData}
            exportFileName="halocanvas_model_call_logs"
            filterFields={[
              { name: 'phone', label: '用户手机号', width: 165 },
              { name: 'model', label: '模型或渠道', placeholder: '模型标识或命中渠道名', width: 190 },
              {
                name: 'status',
                label: '调用状态',
                type: 'select',
                width: 145,
                options: [
                  { value: 'succeeded', label: '成功 (succeeded)' },
                  { value: 'running', label: '进行中 (running)' },
                  { value: 'failed', label: '失败/已退 (failed)' },
                ],
              },
            ]}
            matchFilter={(r, f) => {
              if (f.phone && !r.user_id.includes(f.phone)) return false;
              if (
                f.model &&
                !`${r.model_key} ${r.channel_name || ''} ${r.protocol || ''}`
                  .toLowerCase()
                  .includes(f.model.toLowerCase())
              ) {
                return false;
              }
              if (f.status && r.status !== f.status) return false;
              return true;
            }}
            columns={[
              {
                title: '调用单号 / 时间',
                dataIndex: 'id',
                render: (v: string, r) => (
                  <div>
                    <code>{v.length > 18 ? `${v.slice(0, 18)}…` : v}</code>
                    <div className="tabular-nums" style={{ fontSize: 12, opacity: 0.65 }}>
                      {r.created_at}
                    </div>
                  </div>
                ),
              },
              { title: '用户手机号', dataIndex: 'user_id', render: (v: string) => <span className="tabular-nums">{v}</span> },
              {
                title: '模态与模型',
                key: 'model',
                render: (_, r) => {
                  const it = findDictItem('media_modality', r.media_type);
                  return (
                    <div>
                      <Space size={6}>
                        <AiBrandIcon modelOrName={r.model_key} protocol={r.protocol} size={16} />
                        <Tag color={it?.tag_color || 'blue'} style={{ margin: 0 }}>
                          {MODALITY_TABS.find((m) => m.key === normalizeModalityKey(r.media_type))?.shortLabel ??
                            r.media_type}
                        </Tag>
                        <strong>{r.model_key}</strong>
                      </Space>
                      {r.upstream_model_id && r.upstream_model_id !== r.model_key ? (
                        <div style={{ fontSize: 12, opacity: 0.65 }}>{`上游映射: ${r.upstream_model_id}`}</div>
                      ) : null}
                    </div>
                  );
                },
              },
              {
                title: '命中负载渠道 & 协议',
                key: 'channel',
                render: (_, r) => {
                  const retries = (r.route_attempts?.length ?? 0) > 1 ? (r.route_attempts?.length ?? 1) - 1 : 0;
                  return (
                    <div>
                      <Space size={4} wrap>
                        <span>{r.channel_name || '默认官方池'}</span>
                        {retries > 0 && (
                          <Tag color="warning" style={{ margin: 0 }}>{`故障切换×${retries}`}</Tag>
                        )}
                      </Space>
                      {r.protocol ? (
                        <div style={{ fontSize: 12, opacity: 0.65 }}>{findProtocolLabel(r.protocol)}</div>
                      ) : null}
                    </div>
                  );
                },
              },
              {
                title: '真实用量',
                key: 'usage',
                render: (_, r) => <span className="tabular-nums">{formatTaskUsageSummary(r)}</span>,
              },
              {
                title: '实扣 (¥)',
                dataIndex: 'charged_yuan',
                align: 'right',
                render: (v: string) => (
                  <span className="tabular-nums" style={{ fontWeight: 600 }}>
                    {formatYuan(v, { minDecimals: 2, maxDecimals: 6 })}
                  </span>
                ),
              },
              {
                title: '渠道成本 (¥)',
                dataIndex: 'upstream_cost_yuan',
                align: 'right',
                render: (v: string) => (
                  <span className="tabular-nums">{formatYuan(v, { minDecimals: 2, maxDecimals: 6 })}</span>
                ),
              },
              {
                title: '单笔毛利 (¥)',
                key: 'profit',
                align: 'right',
                render: (_, r) => {
                  const prof =
                    r.gross_profit_yuan !== undefined
                      ? toDecimal(r.gross_profit_yuan)
                      : toDecimal(r.charged_yuan).sub(toDecimal(r.upstream_cost_yuan));
                  return (
                    <span
                      className="tabular-nums"
                      style={{
                        fontWeight: 600,
                        color: prof.gte(0) ? 'var(--ant-color-success)' : 'var(--ant-color-error)',
                      }}
                    >
                      {formatSignedYuan(prof, 6)}
                    </span>
                  );
                },
              },
              {
                title: '耗时',
                dataIndex: 'latency_ms',
                align: 'right',
                width: 88,
                render: (ms?: number) =>
                  ms ? (
                    <span className="tabular-nums">{ms >= 1000 ? `${(ms / 1000).toFixed(1)}s` : `${ms}ms`}</span>
                  ) : (
                    '-'
                  ),
              },
              {
                title: '状态',
                dataIndex: 'status',
                width: 96,
                render: (s: string) => (
                  <Badge
                    status={s === 'succeeded' ? 'success' : s === 'failed' ? 'error' : 'processing'}
                    text={s === 'succeeded' ? '成功' : s === 'failed' ? '失败' : s === 'running' ? '进行中' : s}
                  />
                ),
              },
              {
                title: '操作',
                fixed: 'right',
                render: (_, r) => (
                  <Space size={6}>
                    <Button size="small" icon={<EyeOutlined />} onClick={() => setViewingTask(r)}>
                      查看
                    </Button>
                    {r.call_mode !== 'sync' && (
                      <Button
                        size="small"
                        onClick={async () => {
                          if (!token) return;
                          try {
                            await adminRequest(`/admin/api/v1/tasks/${r.id}/retry`, { method: 'POST', token });
                            void message.success('已重新投递异步执行队列');
                            await loadData();
                          } catch (err) {
                            void message.error(err instanceof Error ? err.message : '任务重试失败');
                          }
                        }}
                      >
                        重试
                      </Button>
                    )}
                    {r.status !== 'failed' && r.call_mode !== 'sync' && (
                      <Popconfirm
                        title="确认强制释放并退还该任务冻结金额？"
                        onConfirm={async () => {
                          if (!token) return;
                          try {
                            await adminRequest(`/admin/api/v1/tasks/${r.id}/refund`, { method: 'POST', token });
                            void message.success('已退还冻结余额');
                            await loadData();
                          } catch (err) {
                            void message.error(err instanceof Error ? err.message : '退款失败');
                          }
                        }}
                      >
                        <Button size="small" danger>
                          退回
                        </Button>
                      </Popconfirm>
                    )}
                    {r.status !== 'running' && r.status !== 'queued' && (
                      <Popconfirm
                        title="确认删除该调用明细记录？"
                        onConfirm={async () => {
                          if (!token) return;
                          try {
                            await adminRequest(`/admin/api/v1/tasks/${encodeURIComponent(r.id)}`, {
                              method: 'DELETE',
                              token,
                            });
                            if (viewingTask?.id === r.id) {
                              setViewingTask(null);
                            }
                            void message.success('已删除调用记录');
                            await loadData();
                          } catch (err) {
                            void message.error(err instanceof Error ? err.message : '删除调用记录失败');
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
        </>
      )}

      {/* ==================== Modal 1: 新增 / 编辑渠道（内置厂商预填模板 + 协议独立下拉 + 多渠道负载均衡） ==================== */}
      <Modal
        centered
        width={800}
        title={editingProvider ? `编辑渠道 · ${editingProvider.name}` : '新增渠道'}
        okText={editingProvider ? '保存渠道' : '创建渠道'}
        open={provModalOpen}
        onCancel={() => {
          setProvModalOpen(false);
          setEditingProvider(null);
        }}
        onOk={async () => {
          if (!token) return;
          const vals = await provForm.validateFields();
          const mapping: Record<string, string> = {};
          for (const row of (vals.mappingRows as MappingFormRow[]) ?? []) {
            const k = String(row?.fromModel ?? '').trim();
            const v = String(row?.toUpstream ?? '').trim();
            if (k && v) mapping[k] = v;
          }
          try {
            await adminRequest<ProviderAccountDTO>('/admin/api/v1/providers', {
              method: 'POST',
              token,
              body: {
                account: {
                  ...(editingProvider ?? {}),
                  modality: vals.modality,
                  vendor_preset: vals.vendorPreset || selectedPresetId || '',
                  provider_code: vals.providerCode,
                  protocol: vals.providerCode,
                  name: String(vals.name).trim(),
                  base_url: String(vals.baseUrl).trim(),
                  priority: Number(vals.priority ?? 10),
                  weight: Number(vals.weight ?? 100),
                  qps_limit: Number(vals.qpsLimit ?? 25),
                  cost_factor: toFixedDecimalString(vals.costFactor ?? 1, 4),
                  supported_models: vals.supportedModels ?? [],
                  model_mapping: mapping,
                  is_active: vals.isActive !== false,
                },
                plain_api_key: String(vals.plainApiKey ?? '').trim(),
              },
            });
            setProvModalOpen(false);
            setEditingProvider(null);
            void message.success(
              editingProvider
                ? '渠道配置与负载权重已更新'
                : '渠道已加密保存，新增绑定模型已自动按公开基准成本×默认倍率生成定价',
            );
            await loadData();
          } catch (err) {
            void message.error(err instanceof Error ? err.message : '保存渠道失败');
            throw err;
          }
        }}
      >
        <Form form={provForm} layout="vertical">
          <Form.Item name="vendorPreset" hidden>
            <Input />
          </Form.Item>

          <Form.Item name="modality" label="模型类型" style={{ marginBottom: 12 }}>
            <Segmented
              block
              options={MODALITY_TABS.map((m) => ({ value: m.key, label: m.label }))}
              onChange={(nextMod) => {
                const mod = nextMod as ModalityKey;
                const firstPreset = presets.find((p) => p.modality === mod);
                const firstProto = protocols.find((p) => p.modality === mod)?.code || 'openai_chat';
                if (!editingProvider && firstPreset) {
                  applyPresetToProviderForm(firstPreset);
                } else {
                  setSelectedPresetId('');
                  provForm.setFieldValue('providerCode', firstProto);
                }
              }}
            />
          </Form.Item>

          {presetsForProvModal.length > 0 && (
            <div style={{ marginBottom: 14 }}>
              <div style={{ fontSize: 13, fontWeight: 500, marginBottom: 8 }}>快捷厂商模板</div>
              <Flex wrap gap={8}>
                {presetsForProvModal.map((pr) => {
                  const active = selectedPresetId === pr.id;
                  return (
                    <Button
                      key={pr.id}
                      size="small"
                      type={active ? 'primary' : 'default'}
                      ghost={active}
                      icon={
                        active ? (
                          <CheckCircleOutlined />
                        ) : (
                          <AiBrandIcon brand={pr.icon_brand} modelOrName={pr.vendor_name} protocol={pr.default_protocol} size={14} />
                        )
                      }
                      onClick={() => applyPresetToProviderForm(pr)}
                    >
                      {pr.vendor_name}
                    </Button>
                  );
                })}
                <Button
                  size="small"
                  type={selectedPresetId === '' ? 'primary' : 'dashed'}
                  ghost={selectedPresetId === ''}
                  onClick={() => {
                    setSelectedPresetId('');
                    provForm.setFieldValue('vendorPreset', '');
                  }}
                >
                  自定义空白渠道
                </Button>
              </Flex>
            </div>
          )}

          {activePresetObj && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 14 }}
              message={`${activePresetObj.vendor_name} · 控制台密钥位置与官方接入文档`}
              description={
                <div style={{ fontSize: 12.5, lineHeight: 1.7 }}>
                  <div>
                    <strong>控制台获取位置：</strong>
                    {activePresetObj.console_location}
                  </div>
                  {activePresetObj.setup_notes && (
                    <div>
                      <strong>接入提示：</strong>
                      {activePresetObj.setup_notes}
                    </div>
                  )}
                  <Space size={16} style={{ marginTop: 4 }}>
                    {activePresetObj.console_url && (
                      <a href={activePresetObj.console_url} target="_blank" rel="noreferrer">
                        <LinkOutlined /> 打开厂商控制台获取 API Key ↗
                      </a>
                    )}
                    {activePresetObj.docs_url && (
                      <a href={activePresetObj.docs_url} target="_blank" rel="noreferrer">
                        <LinkOutlined /> 查看官方 API 接入文档 ↗
                      </a>
                    )}
                  </Space>
                </div>
              }
            />
          )}

          <Row gutter={12}>
            <Col span={10}>
              <Form.Item
                name="providerCode"
                label="调用协议"
                rules={[{ required: true }]}
                tooltip={activeProtocolObj ? activeProtocolObj.endpoint_hint : undefined}
              >
                <Select
                  showSearch
                  optionFilterProp="label"
                  options={protocolsForProvModal.map((p) => ({
                    value: p.code,
                    label: p.name,
                  }))}
                />
              </Form.Item>
            </Col>
            <Col span={10}>
              <Form.Item name="name" label="渠道名称" rules={[{ required: true }]}>
                <Input placeholder="例如：字节火山方舟主力池 / 阿里云百炼备份池" />
              </Form.Item>
            </Col>
            <Col span={4}>
              <Form.Item name="isActive" label="渠道状态" valuePropName="checked">
                <Switch checkedChildren="在线" unCheckedChildren="停用" />
              </Form.Item>
            </Col>
          </Row>

          <Form.Item name="baseUrl" label="上游接口地址 (Base URL)" rules={[{ required: true }]}>
            <Input
              placeholder={
                activeProtocolObj?.endpoint_hint
                  ? `https://api.deepseek.com/v1（${activeProtocolObj.endpoint_hint}）`
                  : 'https://api.deepseek.com/v1'
              }
            />
          </Form.Item>

          <Form.Item
            name="plainApiKey"
            label={
              editingProvider
                ? `API Key 密钥池（当前 ${editingProvider.masked_api_key}，留空不变）`
                : 'API Key 密钥池（每行一个，支持多 Key 自动轮询）'
            }
            rules={[{ required: !editingProvider }]}
          >
            <Input.TextArea
              rows={2}
              placeholder={
                editingProvider
                  ? '留空保持原加密密钥不变；输入新密钥（支持多行多 Key）将重新加密覆盖'
                  : 'sk-xxxx（可粘贴多行同厂商密钥自动轮询抗限流）'
              }
            />
          </Form.Item>

          <div className="pm-form-section-title">负载均衡与承载模型</div>

          <Row gutter={12}>
            <Col span={6}>
              <Form.Item
                name="priority"
                label="负载优先级"
                tooltip="数字越大越优先路由（如主力渠道设 10，保底备份渠道设 5；主力限流报错时自动降级到保底）"
              >
                <InputNumber min={1} max={100} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={6}>
              <Form.Item name="weight" label="同级权重" tooltip="相同优先级下按权重比例智能分配流量">
                <InputNumber min={1} max={1000} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={6}>
              <Form.Item name="qpsLimit" label="并发上限">
                <InputNumber min={1} max={1000} addonAfter="QPS" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={6}>
              <Form.Item
                name="costFactor"
                label="成本系数"
                tooltip="默认 1.00 表示按公开基准成本记上游成本；若为 7 折优惠拿货渠道可填 0.70，用于精确计算单笔毛利"
              >
                <InputNumber min={0.05} max={5} step={0.05} precision={2} addonAfter="×" style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>

          <Form.Item name="supportedModels" label="承载模型">
            <Select
              mode="tags"
              allowClear
              placeholder="选择或输入模型标识，例如 deepseek-v3-storyboard / qwen-max / seedance-1.5-lite"
              options={candidateModelsForProvModal}
            />
          </Form.Item>

          <Form.List name="mappingRows">
            {(fields, { add, remove }) => (
              <div>
                <Flex align="center" justify="space-between" style={{ marginBottom: fields.length > 0 ? 8 : 0 }}>
                  <span style={{ fontSize: 13, fontWeight: 500, color: 'var(--ant-color-text-secondary)' }}>
                    模型名重定向映射
                  </span>
                  <Button
                    type="dashed"
                    size="small"
                    icon={<PlusOutlined />}
                    onClick={() => add({ fromModel: '', toUpstream: '' })}
                  >
                    添加模型映射
                  </Button>
                </Flex>
                {fields.map((field) => (
                  <div className="pm-mapping-grid-row" key={field.key}>
                    <Form.Item {...field} name={[field.name, 'fromModel']}>
                      <Input placeholder="对外统一模型标识（如 deepseek-v3-storyboard）" />
                    </Form.Item>
                    <span style={{ textAlign: 'center', opacity: 0.45 }}>→</span>
                    <Form.Item {...field} name={[field.name, 'toUpstream']}>
                      <Input placeholder="该渠道上游真实模型 ID（如 ep-2026xxxx）" />
                    </Form.Item>
                    <div className="pm-grid-row-action">
                      <Button
                        type="text"
                        danger
                        aria-label="删除模型映射"
                        icon={<DeleteOutlined />}
                        onClick={() => remove(field.name)}
                      />
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Form.List>
        </Form>
      </Modal>

      {/* ==================== Modal 2: 新增 / 编辑模型定价（统一在模型列表配价 + 公开成本库一键带出） ==================== */}
      <Modal
        centered
        width={840}
        title={editingModel ? `编辑模型定价 · ${editingModel.display_name}` : '新增模型'}
        okText={editingModel ? '保存定价' : '添加模型'}
        open={modelModalOpen}
        onCancel={() => {
          setModelModalOpen(false);
          setEditingModel(null);
        }}
        onOk={submitModelPayload}
      >
        <Form form={modelForm} layout="vertical">
          <Form.Item name="priceSyncSource" hidden>
            <Input />
          </Form.Item>

          {!editingModel && benchmarksForModelModal.length > 0 && (
            <Form.Item name="benchmarkPicker" label="从公开成本库快速带出">
              <Select
                showSearch
                allowClear
                placeholder="搜索公开模型库（如 deepseek-r1 / gpt-4o / claude-sonnet-4 / wan-2.6-i2v / cosyvoice-v2）…"
                optionFilterProp="label"
                options={benchmarksForModelModal.map((b) => ({
                  value: b.model_key,
                  label: `${b.display_name} (${b.model_key}) · ${b.vendor} · 来源: ${b.source}`,
                }))}
                onChange={(val) => {
                  if (val) fillModelFromBenchmark(String(val));
                }}
              />
            </Form.Item>
          )}

          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="modelKey" label="模型标识 (model_key)" rules={[{ required: true }]}>
                <Input placeholder="vidu-q2-turbo / qwen-max" disabled={Boolean(editingModel)} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="displayName" label="客户端展示名称" rules={[{ required: true }]}>
                <Input placeholder="Vidu Q2 多参考视频" />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="mediaType" label="模型类型">
                <Select
                  options={selectOptions('media_modality')}
                  onChange={(m) => {
                    if (m === 'text') modelForm.setFieldValue('pricingMode', 'token');
                    else if (m === 'tts' || m === 'audio') modelForm.setFieldValue('pricingMode', 'char');
                    else if (m === 'video') modelForm.setFieldValue('pricingMode', 'matrix');
                    else modelForm.setFieldValue('pricingMode', 'fixed');
                    if (modelForm.getFieldValue('followDefaultMultiplier')) {
                      applyMultiplierAcrossForm(getModalityDefaultMultiplier(m));
                    }
                  }}
                />
              </Form.Item>
            </Col>
          </Row>

          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="pricingMode" label="计价模式" rules={[{ required: true }]}>
                <Select
                  options={[
                    { value: 'token', label: '按百万 Token（文本）' },
                    { value: 'fixed', label: '单次固定价格' },
                    { value: 'matrix', label: '分辨率 × 时长矩阵' },
                    { value: 'char', label: '按千字符（配音）' },
                  ]}
                />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item
                name="upstreamModelId"
                label="默认上游模型"
                tooltip="渠道配置了模型映射时优先按渠道映射执行"
              >
                <Input placeholder="留空默认与 model_key 一致" />
              </Form.Item>
            </Col>
            <Col span={4}>
              <Form.Item name="minTierLevel" label="会员门槛">
                <InputNumber min={0} max={99} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={4}>
              <Form.Item name="isActive" label="上架状态" valuePropName="checked">
                <Switch checkedChildren="已上架" unCheckedChildren="已下架" />
              </Form.Item>
            </Col>
          </Row>

          <div className="pm-form-section-title">定价规则 · 基准成本 × 加价倍率 = 平台售价</div>

          <div className="pm-form-toggle-banner">
            <span className="pm-form-toggle-banner-title">
              {`跟随模态默认倍率 (${getModalityDefaultMultiplier(watchedModelMedia)}×)`}
            </span>
            <Form.Item name="followDefaultMultiplier" valuePropName="checked">
              <Switch
                checkedChildren="跟随默认倍率"
                unCheckedChildren="单独自定义"
                onChange={(checked) => {
                  if (checked) {
                    applyMultiplierAcrossForm(getModalityDefaultMultiplier(watchedModelMedia));
                  }
                }}
              />
            </Form.Item>
          </div>

          {lossWarnings.length > 0 && (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 14 }}
              message={`低毛利/亏损风险提示（按最低会员折扣率 ${lowestDiscountRate} 测算）`}
              description={
                <div style={{ fontSize: 12.5 }}>
                  {lossWarnings.map((w) => (
                    <div key={w.label}>
                      {`• 【${w.label}】折后实收 ${w.discountedPriceYuan} < 基准成本 ${w.costYuan}，预计每单位亏损 ${w.lossYuan}`}
                    </div>
                  ))}
                </div>
              }
            />
          )}

          {(watchedMode === 'fixed' || !watchedMode) && (
            <Row gutter={12}>
              <Col span={8}>
                <Form.Item name="upstreamCostYuan" label="单次基准成本" rules={[{ required: true }]}>
                  <InputNumber
                    min={0}
                    step={0.01}
                    addonBefore="¥"
                    style={{ width: '100%' }}
                    onChange={() => linkPairFields('upstreamCostYuan', 'fixedMultiplier', 'basePriceYuan', 'cost')}
                  />
                </Form.Item>
              </Col>
              <Col span={8}>
                <Form.Item name="fixedMultiplier" label="加价倍率">
                  <InputNumber
                    min={0.1}
                    step={0.1}
                    addonAfter="×"
                    disabled={Boolean(watchedFollowDefault)}
                    style={{ width: '100%' }}
                    onChange={() => linkPairFields('upstreamCostYuan', 'fixedMultiplier', 'basePriceYuan', 'mult')}
                  />
                </Form.Item>
              </Col>
              <Col span={8}>
                <Form.Item
                  name="basePriceYuan"
                  label="平台单次售价"
                  rules={[{ required: true }]}
                  extra={
                    clientDisplayMode === 'credits'
                      ? `客户端显示：${yuanToDisplayCreditsText(watchedFixedPrice ?? 0, creditsPerYuan)} 积分/次`
                      : undefined
                  }
                >
                  <InputNumber
                    min={0.0001}
                    step={0.01}
                    addonBefore="¥"
                    disabled={Boolean(watchedFollowDefault)}
                    style={{ width: '100%' }}
                    onChange={() => linkPairFields('upstreamCostYuan', 'fixedMultiplier', 'basePriceYuan', 'price')}
                  />
                </Form.Item>
              </Col>
            </Row>
          )}

          {watchedMode === 'matrix' && (
            <Form.List name="matrixRows">
              {(fields, { add, remove }) => (
                <div>
                  <div className="pm-matrix-grid-head">
                    <span>分辨率</span>
                    <span>时长</span>
                    <span>基准成本</span>
                    <span>加价倍率</span>
                    <span>平台售价</span>
                    <span>会员门槛</span>
                    <span />
                  </div>
                  {fields.map((field, idx) => (
                    <div className="pm-matrix-grid-row" key={field.key}>
                      <Form.Item {...field} name={[field.name, 'resolution']}>
                        <Select showSearch options={selectOptions('model_resolution')} />
                      </Form.Item>
                      <Form.Item {...field} name={[field.name, 'durationSec']}>
                        <InputNumber min={1} max={300} addonAfter="秒" style={{ width: '100%' }} />
                      </Form.Item>
                      <Form.Item {...field} name={[field.name, 'upstreamCostYuan']}>
                        <InputNumber
                          min={0}
                          step={0.01}
                          addonBefore="¥"
                          style={{ width: '100%' }}
                          onChange={() => linkMatrixRow(idx, 'cost')}
                        />
                      </Form.Item>
                      <Form.Item {...field} name={[field.name, 'multiplier']}>
                        <InputNumber
                          min={0.1}
                          step={0.1}
                          addonAfter="×"
                          disabled={Boolean(watchedFollowDefault)}
                          style={{ width: '100%' }}
                          onChange={() => linkMatrixRow(idx, 'mult')}
                        />
                      </Form.Item>
                      <Form.Item {...field} name={[field.name, 'priceYuan']}>
                        <InputNumber
                          min={0.0001}
                          step={0.01}
                          addonBefore="¥"
                          disabled={Boolean(watchedFollowDefault)}
                          style={{ width: '100%' }}
                          onChange={() => linkMatrixRow(idx, 'price')}
                        />
                      </Form.Item>
                      <Form.Item {...field} name={[field.name, 'minTierLevel']}>
                        <InputNumber min={0} max={99} style={{ width: '100%' }} />
                      </Form.Item>
                      <div className="pm-grid-row-action">
                        <Button
                          type="text"
                          danger
                          disabled={fields.length <= 1}
                          aria-label="删除规格档位"
                          icon={<DeleteOutlined />}
                          onClick={() => remove(field.name)}
                        />
                      </div>
                    </div>
                  ))}
                  <Button
                    type="dashed"
                    block
                    icon={<PlusOutlined />}
                    style={{ marginTop: 4 }}
                    onClick={() => {
                      const defM = getModalityDefaultMultiplier(watchedModelMedia);
                      add({
                        resolution: '1080p',
                        durationSec: 10,
                        upstreamCostYuan: 0.32,
                        multiplier: defM,
                        priceYuan: Number(calcSalePriceFromMultiplier(0.32, defM, 4)),
                        minTierLevel: 20,
                      });
                    }}
                  >
                    添加分辨率 × 时长定价档位
                  </Button>
                </div>
              )}
            </Form.List>
          )}

          {watchedMode === 'token' && (
            <>
              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item
                    name="upstreamInputCostPerMYuan"
                    label="输入成本（每百万 Token）"
                    rules={[{ required: true }]}
                  >
                    <InputNumber
                      min={0}
                      step={0.1}
                      addonBefore="¥"
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields('upstreamInputCostPerMYuan', 'inTokenMultiplier', 'inputPricePerMYuan', 'cost')
                      }
                    />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="inTokenMultiplier" label="输入加价倍率">
                    <InputNumber
                      min={0.1}
                      step={0.1}
                      addonAfter="×"
                      disabled={Boolean(watchedFollowDefault)}
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields('upstreamInputCostPerMYuan', 'inTokenMultiplier', 'inputPricePerMYuan', 'mult')
                      }
                    />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item
                    name="inputPricePerMYuan"
                    label="输入售价（每百万 Token）"
                    rules={[{ required: true }]}
                    extra={
                      clientDisplayMode === 'credits'
                        ? `客户端显示：${yuanToDisplayCreditsText(watchedTokenInPrice ?? 0, creditsPerYuan)} 积分/M`
                        : undefined
                    }
                  >
                    <InputNumber
                      min={0.0001}
                      step={0.1}
                      addonBefore="¥"
                      disabled={Boolean(watchedFollowDefault)}
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields('upstreamInputCostPerMYuan', 'inTokenMultiplier', 'inputPricePerMYuan', 'price')
                      }
                    />
                  </Form.Item>
                </Col>
              </Row>

              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item
                    name="upstreamOutputCostPerMYuan"
                    label="输出成本（每百万 Token）"
                    rules={[{ required: true }]}
                  >
                    <InputNumber
                      min={0}
                      step={0.1}
                      addonBefore="¥"
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields(
                          'upstreamOutputCostPerMYuan',
                          'outTokenMultiplier',
                          'outputPricePerMYuan',
                          'cost',
                        )
                      }
                    />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="outTokenMultiplier" label="输出加价倍率">
                    <InputNumber
                      min={0.1}
                      step={0.1}
                      addonAfter="×"
                      disabled={Boolean(watchedFollowDefault)}
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields(
                          'upstreamOutputCostPerMYuan',
                          'outTokenMultiplier',
                          'outputPricePerMYuan',
                          'mult',
                        )
                      }
                    />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item
                    name="outputPricePerMYuan"
                    label="输出售价（每百万 Token）"
                    rules={[{ required: true }]}
                    extra={
                      clientDisplayMode === 'credits'
                        ? `客户端显示：${yuanToDisplayCreditsText(watchedTokenOutPrice ?? 0, creditsPerYuan)} 积分/M`
                        : undefined
                    }
                  >
                    <InputNumber
                      min={0.0001}
                      step={0.1}
                      addonBefore="¥"
                      disabled={Boolean(watchedFollowDefault)}
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields(
                          'upstreamOutputCostPerMYuan',
                          'outTokenMultiplier',
                          'outputPricePerMYuan',
                          'price',
                        )
                      }
                    />
                  </Form.Item>
                </Col>
              </Row>

              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item
                    name="fallbackPriceYuan"
                    label="预冻结保底金额"
                    tooltip="调用完成后按真实输入/输出 Token 结算并退回多余预冻结款"
                  >
                    <InputNumber min={0.001} step={0.01} addonBefore="¥" style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>
            </>
          )}

          {watchedMode === 'char' && (
            <>
              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item name="upstreamCostPerKCharsYuan" label="基准成本（每千字符）" rules={[{ required: true }]}>
                    <InputNumber
                      min={0}
                      step={0.01}
                      addonBefore="¥"
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields('upstreamCostPerKCharsYuan', 'charMultiplier', 'pricePerKCharsYuan', 'cost')
                      }
                    />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item name="charMultiplier" label="加价倍率">
                    <InputNumber
                      min={0.1}
                      step={0.1}
                      addonAfter="×"
                      disabled={Boolean(watchedFollowDefault)}
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields('upstreamCostPerKCharsYuan', 'charMultiplier', 'pricePerKCharsYuan', 'mult')
                      }
                    />
                  </Form.Item>
                </Col>
                <Col span={8}>
                  <Form.Item
                    name="pricePerKCharsYuan"
                    label="平台售价（每千字符）"
                    rules={[{ required: true }]}
                    extra={
                      clientDisplayMode === 'credits'
                        ? `客户端显示：${yuanToDisplayCreditsText(watchedCharPrice ?? 0, creditsPerYuan)} 积分/千字`
                        : undefined
                    }
                  >
                    <InputNumber
                      min={0.0001}
                      step={0.01}
                      addonBefore="¥"
                      disabled={Boolean(watchedFollowDefault)}
                      style={{ width: '100%' }}
                      onChange={() =>
                        linkPairFields('upstreamCostPerKCharsYuan', 'charMultiplier', 'pricePerKCharsYuan', 'price')
                      }
                    />
                  </Form.Item>
                </Col>
              </Row>
              <Row gutter={12}>
                <Col span={8}>
                  <Form.Item name="minChargeYuan" label="单次最低起扣">
                    <InputNumber min={0.0001} step={0.005} addonBefore="¥" style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>
            </>
          )}
        </Form>
      </Modal>

      {/* ==================== Modal 3: 手动价格同步 · 左右对比与冲突确认弹窗 ==================== */}
      <Modal
        centered
        width={940}
        title="同步公开价格 · 左右对比确认"
        open={Boolean(syncPreview)}
        onCancel={() => {
          setSyncPreview(null);
          setSelectedSyncKeys([]);
        }}
        okText={`覆盖所选价格 (${selectedSyncKeys.length})`}
        cancelText="取消"
        okButtonProps={{ disabled: selectedSyncKeys.length === 0 }}
        confirmLoading={applyingSync}
        onOk={() => void handleConfirmApplyPriceSync()}
      >
        {syncPreview && (
          <div>
            <div className="pm-diff-toolbar">
              <Space size={8} wrap>
                <span style={{ fontWeight: 600 }}>
                  {`共发现 ${syncPreview.diffs.length} 项价格差异`}
                </span>
                {syncPreview.conflict_count > 0 && (
                  <Tag color="warning" style={{ margin: 0 }}>
                    {`${syncPreview.conflict_count} 项手动改价冲突（默认不勾选）`}
                  </Tag>
                )}
                <span style={{ fontSize: 12.5, opacity: 0.68 }}>
                  {`一致跳过 ${syncPreview.unchanged_count} 项`}
                </span>
              </Space>

              <Space size={8} wrap>
                {syncPreview.conflict_count > 0 && (
                  <Segmented
                    size="small"
                    value={diffFilterMode}
                    options={[
                      { value: 'all', label: `全部 (${syncPreview.diffs.length})` },
                      { value: 'conflict', label: `仅冲突 (${syncPreview.conflict_count})` },
                    ]}
                    onChange={(v) => setDiffFilterMode(v as 'all' | 'conflict')}
                  />
                )}
                <Button
                  size="small"
                  icon={<SyncOutlined spin={refreshingRemotePrices} />}
                  loading={refreshingRemotePrices}
                  onClick={() => void handlePreviewPublicPriceSync(true)}
                >
                  拉取远端最新库
                </Button>
                <Button
                  size="small"
                  onClick={() =>
                    setSelectedSyncKeys(
                      syncPreview.diffs.filter((d) => !d.has_conflict).map((d) => d.model_key),
                    )
                  }
                >
                  仅选未改价项
                </Button>
                <Button
                  size="small"
                  onClick={() => setSelectedSyncKeys(syncPreview.diffs.map((d) => d.model_key))}
                >
                  全选含冲突项
                </Button>
                <Button size="small" onClick={() => setSelectedSyncKeys([])}>
                  清空
                </Button>
              </Space>
            </div>

            <Table<ModelPriceDiffDTO>
              size="small"
              rowKey="model_key"
              pagination={false}
              scroll={{ y: 420 }}
              dataSource={
                diffFilterMode === 'conflict'
                  ? syncPreview.diffs.filter((d) => d.has_conflict)
                  : syncPreview.diffs
              }
              rowSelection={{
                selectedRowKeys: selectedSyncKeys,
                preserveSelectedRowKeys: true,
                onChange: (keys) => setSelectedSyncKeys(keys.map(String)),
              }}
              columns={[
                {
                  title: '模型与状态',
                  key: 'model',
                  width: 230,
                  render: (_, r) => (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
                      <Space size={6} wrap>
                        <AiBrandIcon modelOrName={`${r.model_key} ${r.display_name}`} size={16} />
                        <strong>{r.display_name}</strong>
                        {r.has_conflict ? (
                          <Tag color="warning" style={{ margin: 0 }}>
                            {r.conflict_reason || '曾手动改价'}
                          </Tag>
                        ) : (
                          <Tag style={{ margin: 0 }}>基准价更新</Tag>
                        )}
                      </Space>
                      <div>
                        <code>{r.model_key}</code>
                      </div>
                    </div>
                  ),
                },
                {
                  title: '当前线上价格（旧）',
                  key: 'old_price',
                  width: 290,
                  render: (_, r) => (
                    <div className="pm-diff-price-box">
                      <span className="pm-diff-price-main">{`售价 ${r.old_price_summary}`}</span>
                      <span className="pm-diff-price-sub">{`成本 ${r.old_cost_summary}`}</span>
                    </div>
                  ),
                },
                {
                  title: '',
                  key: 'arrow',
                  width: 36,
                  align: 'center',
                  render: () => <span style={{ opacity: 0.45, fontWeight: 600 }}>→</span>,
                },
                {
                  title: '同步后新价格（公开成本 × 倍率）',
                  key: 'new_price',
                  width: 310,
                  render: (_, r) => (
                    <div className="pm-diff-price-box">
                      <span className="pm-diff-price-main is-new">{`售价 ${r.new_price_summary}`}</span>
                      <span className="pm-diff-price-sub">
                        {`成本 ${r.new_cost_summary} · ${r.applied_multiplier}× · ${formatPriceSourceLabel(r.benchmark_source).text}`}
                      </span>
                    </div>
                  ),
                },
              ]}
            />
          </div>
        )}
      </Modal>

      {/* ==================== DetailDrawers（查看统一右侧侧边栏） ==================== */}
      <DetailDrawer
        open={Boolean(viewingModel)}
        title={`模型详情 · ${viewingModel?.display_name ?? ''}`}
        width={660}
        onClose={() => setViewingModel(null)}
        editLabel="编辑定价"
        onEdit={viewingModel ? () => openEditModel(viewingModel) : undefined}
        sections={
          viewingModel
            ? [
                {
                  key: 'basic',
                  title: '模型标识与定价策略',
                  column: 2,
                  items: [
                    { key: 'key', label: '对外模型标识', children: <code>{viewingModel.model_key}</code> },
                    { key: 'name', label: '展示名称', children: <strong>{viewingModel.display_name}</strong> },
                    {
                      key: 'media',
                      label: '所属模态',
                      children: (() => {
                        const it = findDictItem('media_modality', viewingModel.media_type);
                        return <Tag color={it?.tag_color || 'blue'}>{it?.item_label || viewingModel.media_type}</Tag>;
                      })(),
                    },
                    {
                      key: 'mult',
                      label: '倍率策略',
                      children:
                        viewingModel.follow_default_multiplier !== false ? (
                          <Tag color="blue">{`跟随模态默认 ${viewingModel.effective_multiplier || '2.00'}×`}</Tag>
                        ) : (
                          <Tag color="gold">独立自定义定价</Tag>
                        ),
                    },
                    {
                      key: 'src',
                      label: '基准成本来源',
                      children: (() => {
                        const s = formatPriceSourceLabel(viewingModel.price_sync_source);
                        return <Tag color={s.color}>{s.text}</Tag>;
                      })(),
                    },
                    {
                      key: 'tier',
                      label: '会员门槛',
                      children:
                        viewingModel.min_tier_level >= 20 ? (
                          <Tag color="warning">{`会员 ≥ ${viewingModel.min_tier_level}`}</Tag>
                        ) : (
                          <Tag>全员可用 (0)</Tag>
                        ),
                    },
                    {
                      key: 'summary',
                      label: '对外售价摘要',
                      span: 2,
                      children: summarizeModelPrice(viewingModel.pricing_rule, clientDisplayMode, creditsPerYuan).main,
                    },
                    {
                      key: 'cost',
                      label: '基准成本摘要',
                      span: 2,
                      children: summarizeModelPrice(viewingModel.pricing_rule, clientDisplayMode, creditsPerYuan)
                        .costSub,
                    },
                  ],
                },
              ]
            : []
        }
      >
        {viewingModel && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
            <div>
              <div style={{ fontWeight: 600, marginBottom: 8 }}>
                {`智能负载均衡渠道池（在线 ${viewingModel.active_channel_count ?? 0} 个）`}
              </div>
              <Table<BoundChannelBriefDTO>
                size="small"
                pagination={false}
                rowKey="id"
                locale={{ emptyText: '暂未挂载渠道，请在「渠道配置」中将该模型加入对应渠道' }}
                dataSource={viewingModel.bound_channels ?? []}
                columns={[
                  { title: '渠道名称', dataIndex: 'name', render: (v: string) => <strong>{v}</strong> },
                  { title: '调用协议', dataIndex: 'protocol', render: (v: string) => findProtocolLabel(v) },
                  { title: '优先级', dataIndex: 'priority', render: (p: number) => `P${p}` },
                  { title: '权重', dataIndex: 'weight' },
                  { title: '成本系数', dataIndex: 'cost_factor', render: (c: string) => `${c}×` },
                  {
                    title: '状态',
                    dataIndex: 'health_status',
                    render: (s: string) => (
                      <Badge
                        status={s === 'healthy' ? 'success' : s === 'cooldown' ? 'warning' : 'default'}
                        text={s === 'healthy' ? '健康' : s === 'cooldown' ? '冷却中' : '已停用'}
                      />
                    ),
                  },
                ]}
              />
            </div>

            {viewingModel.pricing_rule?.mode === 'matrix' && (viewingModel.pricing_rule.rules?.length ?? 0) > 0 && (
              <div>
                <div style={{ fontWeight: 600, marginBottom: 8 }}>规格矩阵档位明细</div>
                <Table<PricingMatrixRowDTO>
                  size="small"
                  pagination={false}
                  rowKey={(r) => `${r.resolution}-${r.duration_sec}`}
                  dataSource={viewingModel.pricing_rule.rules}
                  columns={[
                    { title: '分辨率', dataIndex: 'resolution' },
                    { title: '时长', dataIndex: 'duration_sec', render: (s: number) => `${s} 秒` },
                    {
                      title: '基准成本 (¥)',
                      dataIndex: 'upstream_cost_yuan',
                      align: 'right',
                      render: (v: string) => formatYuan(v, { maxDecimals: 4 }),
                    },
                    {
                      title: '对外售价 (¥)',
                      dataIndex: 'price_yuan',
                      align: 'right',
                      render: (v: string) => <strong>{formatYuan(v, { maxDecimals: 4 })}</strong>,
                    },
                    {
                      title: '门槛',
                      dataIndex: 'min_tier_level',
                      render: (lv?: number) => ((lv ?? 0) >= 20 ? `≥ ${lv}` : '全员'),
                    },
                  ]}
                />
              </div>
            )}
          </div>
        )}
      </DetailDrawer>

      <DetailDrawer
        open={Boolean(viewingProvider)}
        title={`渠道详情 · ${viewingProvider?.name ?? ''}`}
        width={600}
        onClose={() => setViewingProvider(null)}
        onEdit={viewingProvider ? () => openEditProvider(viewingProvider) : undefined}
        sections={
          viewingProvider
            ? [
                {
                  key: 'provider',
                  title: '连接协议与负载均衡属性',
                  column: 2,
                  items: [
                    { key: 'id', label: '渠道 ID', span: 2, children: <code>{viewingProvider.id}</code> },
                    {
                      key: 'mod',
                      label: '模型类型',
                      children:
                        MODALITY_TABS.find((m) => m.key === normalizeModalityKey(viewingProvider.modality))?.label ??
                        viewingProvider.modality,
                    },
                    {
                      key: 'proto',
                      label: '调用协议',
                      children: <Tag color="geekblue">{findProtocolLabel(viewingProvider.provider_code)}</Tag>,
                    },
                    { key: 'url', label: 'Base URL', span: 2, children: <code>{viewingProvider.base_url}</code> },
                    {
                      key: 'key',
                      label: '加密密钥池掩码',
                      span: 2,
                      children: <code>{viewingProvider.masked_api_key}</code>,
                    },
                    { key: 'pri', label: '负载优先级', children: `P${viewingProvider.priority ?? 10}` },
                    { key: 'weight', label: '同级分流权重', children: viewingProvider.weight ?? 100 },
                    {
                      key: 'cf',
                      label: '拿货成本系数',
                      children: `${toFixedDecimalString(viewingProvider.cost_factor ?? '1.00', 2)}×`,
                    },
                    { key: 'qps', label: '并发上限 (QPS)', children: viewingProvider.qps_limit },
                    {
                      key: 'stats',
                      label: '调用成功 / 失败统计',
                      children: `${viewingProvider.success_count ?? 0} 成功 / ${viewingProvider.failure_count ?? 0} 失败`,
                    },
                    {
                      key: 'lat',
                      label: '平均响应耗时',
                      children: viewingProvider.avg_latency_ms ? `${viewingProvider.avg_latency_ms} ms` : '-',
                    },
                  ],
                },
              ]
            : []
        }
      >
        {viewingProvider && (
          <div>
            <div style={{ fontWeight: 600, marginBottom: 8 }}>承载模型与上游重定向映射</div>
            <Flex wrap gap={6}>
              {(viewingProvider.supported_models ?? []).length > 0 ? (
                (viewingProvider.supported_models ?? []).map((mk) => {
                  const mapped = viewingProvider.model_mapping?.[mk];
                  return (
                    <Tag key={mk} color="blue">
                      <code>{mapped ? `${mk} → ${mapped}` : mk}</code>
                    </Tag>
                  );
                })
              ) : (
                <span style={{ opacity: 0.5 }}>暂未配置承载模型</span>
              )}
            </Flex>
          </div>
        )}
      </DetailDrawer>

      <DetailDrawer
        open={Boolean(viewingTask)}
        title={`调用明细详情 · ${viewingTask?.id ?? ''}`}
        width={660}
        onClose={() => setViewingTask(null)}
        sections={
          viewingTask
            ? [
                {
                  key: 'task',
                  title: '调用路由、用量与毛利核算',
                  column: 2,
                  items: [
                    { key: 'id', label: '调用单号', span: 2, children: <code>{viewingTask.id}</code> },
                    { key: 'user', label: '用户手机号', children: viewingTask.user_id },
                    {
                      key: 'mode',
                      label: '调用方式',
                      children: viewingTask.call_mode === 'sync' ? '同步实时流/响应' : '异步生成队列',
                    },
                    { key: 'model', label: '请求模型', children: <code>{viewingTask.model_key}</code> },
                    {
                      key: 'up_model',
                      label: '上游实际模型',
                      children: <code>{viewingTask.upstream_model_id || viewingTask.model_key}</code>,
                    },
                    { key: 'ch', label: '命中负载渠道', children: viewingTask.channel_name || '-' },
                    {
                      key: 'proto',
                      label: '执行协议',
                      children: viewingTask.protocol ? findProtocolLabel(viewingTask.protocol) : '-',
                    },
                    { key: 'usage', label: '真实用量', children: formatTaskUsageSummary(viewingTask) },
                    {
                      key: 'lat',
                      label: '端到端耗时',
                      children: viewingTask.latency_ms ? `${viewingTask.latency_ms} ms` : '-',
                    },
                    {
                      key: 'est',
                      label: '预冻结金额 (¥)',
                      children: formatYuan(viewingTask.estimated_yuan, { minDecimals: 2, maxDecimals: 6 }),
                    },
                    {
                      key: 'disc',
                      label: '生效会员折扣',
                      children: viewingTask.discount_rate || '1.00',
                    },
                    {
                      key: 'charged',
                      label: '实扣用户金额 (¥)',
                      children: (
                        <strong>{formatYuan(viewingTask.charged_yuan, { minDecimals: 2, maxDecimals: 6 })}</strong>
                      ),
                    },
                    {
                      key: 'cost',
                      label: '命中渠道成本 (¥)',
                      children: formatYuan(viewingTask.upstream_cost_yuan, { minDecimals: 2, maxDecimals: 6 }),
                    },
                    {
                      key: 'profit',
                      label: '单笔净毛利 (¥)',
                      children: (() => {
                        const prof =
                          viewingTask.gross_profit_yuan !== undefined
                            ? toDecimal(viewingTask.gross_profit_yuan)
                            : toDecimal(viewingTask.charged_yuan).sub(toDecimal(viewingTask.upstream_cost_yuan));
                        return (
                          <strong
                            style={{
                              color: prof.gte(0) ? 'var(--ant-color-success)' : 'var(--ant-color-error)',
                            }}
                          >
                            {formatSignedYuan(prof, 6)}
                          </strong>
                        );
                      })(),
                    },
                    { key: 'created', label: '调用时间', children: viewingTask.created_at },
                    ...(viewingTask.error_message
                      ? [
                          {
                            key: 'err',
                            label: '错误详情',
                            span: 2,
                            children: (
                              <span style={{ color: 'var(--ant-color-error)' }}>
                                {`${viewingTask.error_code ? `[${viewingTask.error_code}] ` : ''}${viewingTask.error_message}`}
                              </span>
                            ),
                          },
                        ]
                      : []),
                  ],
                },
              ]
            : []
        }
      >
        {viewingTask && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
            {(viewingTask.route_attempts?.length ?? 0) > 0 && (
              <div>
                <div style={{ fontWeight: 600, marginBottom: 8 }}>负载均衡调度与故障切换链路</div>
                <Table<RouteAttemptDTO>
                  size="small"
                  pagination={false}
                  rowKey={(r, idx) => `${r.channel_id}-${idx ?? 0}`}
                  dataSource={viewingTask.route_attempts}
                  columns={[
                    { title: '尝试渠道', dataIndex: 'channel_name' },
                    { title: '协议', dataIndex: 'protocol', render: (v: string) => findProtocolLabel(v) },
                    { title: '优先级', dataIndex: 'priority', render: (p: number) => `P${p}` },
                    {
                      title: '结果',
                      dataIndex: 'status',
                      render: (s: string, r) =>
                        s === 'succeeded' ? (
                          <Tag color="success">命中成功</Tag>
                        ) : (
                          <Tag color="error">{`失败切换 (${r.error || 'error'})`}</Tag>
                        ),
                    },
                    { title: '耗时', dataIndex: 'latency_ms', render: (ms: number) => `${ms}ms` },
                  ]}
                />
              </div>
            )}

            {(viewingTask.request_payload || viewingTask.result_payload) && (
              <div>
                <div style={{ fontWeight: 600, marginBottom: 8 }}>请求与响应载荷快照</div>
                <pre
                  style={{
                    margin: 0,
                    padding: 12,
                    borderRadius: 8,
                    fontSize: 12,
                    maxHeight: 260,
                    overflow: 'auto',
                    background: 'var(--ant-color-fill-quaternary)',
                  }}
                >
                  {JSON.stringify(
                    {
                      request_payload: viewingTask.request_payload,
                      result_payload: viewingTask.result_payload,
                      aigc_trace_meta: viewingTask.aigc_trace_meta,
                    },
                    null,
                    2,
                  )}
                </pre>
              </div>
            )}
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
