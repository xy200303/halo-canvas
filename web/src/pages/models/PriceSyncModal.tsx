import { useState } from 'react';
import { Lock, RefreshCw, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, queryClient } from '@/api/client';
import { AiBrandIcon } from '@/components/AiBrandIcon';
import { AdminDisclosure } from '@/components/admin/AdminDisclosure';
import { SelectionTable } from '@/components/admin/SelectionTable';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import type {
  ModalityKey,
  ModelPriceDiffDTO,
  PricingSyncConfigDTO,
  PricingSyncPreviewDTO,
  PricingSyncResultDTO,
} from '@/shared/modelPresets';

interface Props {
  kind: ModalityKey;
  config?: PricingSyncConfigDTO;
  disabled?: boolean;
  onRefresh: () => Promise<unknown>;
}

export function PriceSyncModal({ kind, config, disabled, onRefresh }: Props) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [source, setSource] = useState<string>(config?.price_source || 'hybrid');
  const [rate, setRate] = useState<string>(config?.usd_to_cny_rate ? String(config.usd_to_cny_rate) : '7.25');
  const [customUrl, setCustomUrl] = useState<string>(config?.custom_pricing_url || '');
  const [forceOverride, setForceOverride] = useState(false);
  const [preview, setPreview] = useState<PricingSyncPreviewDTO | null>(null);
  const [selected, setSelected] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  const validRate =
    /^(?:[0-9]{1,3}(?:\.[0-9]+)?|1000(?:\.0+)?)$/.test(rate.trim()) &&
    /[1-9]/.test(rate.trim()) &&
    !/^0+\.0000$/.test(rate.trim());

  function invalidate() {
    setPreview(null);
    setSelected([]);
  }

  async function runPreview(nextSource = source, nextRate = rate, nextUrl = customUrl, refreshRemote = true) {
    if (busy || !validRate) return;
    setBusy(true);
    try {
      const res = await adminRequest<PricingSyncPreviewDTO>('/admin/api/v1/models/sync-preview', {
        method: 'POST',
        body: {
          price_source: nextSource,
          usd_to_cny_rate: nextRate.trim(),
          custom_pricing_url: nextSource === 'custom_newapi' ? nextUrl.trim() : '',
          modality: kind,
          refresh_remote: refreshRemote,
        },
      });
      setPreview(res);
      const defaultSelected = (res.diffs ?? [])
        .filter((d) => forceOverride || !d.has_conflict)
        .map((d) => d.model_key);
      setSelected(defaultSelected);
    } catch (err) {
      invalidate();
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'));
    } finally {
      setBusy(false);
    }
  }

  async function applySelected() {
    if (busy || !validRate || selected.length === 0) return;
    setBusy(true);
    try {
      const res = await adminRequest<PricingSyncResultDTO>('/admin/api/v1/models/sync-apply', {
        method: 'POST',
        body: {
          model_keys: selected,
          force_override_conflicts: forceOverride,
          price_source: source,
          usd_to_cny_rate: rate.trim(),
          custom_pricing_url: source === 'custom_newapi' ? customUrl.trim() : '',
          modality: kind,
        },
      });
      toast.success(t('models.syncAppliedToast', { count: res.updated_models }));
      setOpen(false);
      invalidate();
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] }),
        queryClient.invalidateQueries({ queryKey: ['admin-models-pricing-config'] }),
        onRefresh(),
      ]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  function renderPriceCell(costSummary: string, saleSummary: string) {
    return (
      <div className="grid gap-0.5 text-xs tabular-nums">
        <div>
          <span className="text-muted-foreground">{t('models.costShort')} </span>
          <span>{costSummary || '—'}</span>
        </div>
        <div>
          <span className="text-muted-foreground">{t('models.saleShort')} </span>
          <strong className="font-semibold text-foreground">{saleSummary || '—'}</strong>
        </div>
      </div>
    );
  }

  return (
    <Dialog
      open={open}
      disablePointerDismissal
      onOpenChange={(next) => {
        if (busy) return;
        setOpen(next);
        if (next) {
          const initSource = config?.price_source || 'hybrid';
          const initRate = config?.usd_to_cny_rate ? String(config.usd_to_cny_rate) : '7.25';
          const initUrl = config?.custom_pricing_url || '';
          setSource(initSource);
          setRate(initRate);
          setCustomUrl(initUrl);
          setForceOverride(false);
          invalidate();
          void runPreview(initSource, initRate, initUrl, true);
        }
      }}
    >
      <DialogTrigger render={<Button variant="outline" disabled={disabled} />}>
        <RefreshCw />
        {t('models.syncQuotesBtn')}
      </DialogTrigger>
      <DialogContent className="flex max-h-[88dvh] w-[min(64rem,94vw)] flex-col gap-0 overflow-clip p-0">
        <div className="flex shrink-0 items-center justify-between gap-2 border-0 border-b border-solid border-border/70 px-6 py-4">
          <div className="grid gap-1">
            <DialogTitle>
              {t(`models.modality_${kind}`)} · {t('models.syncQuotesTitle')}
            </DialogTitle>
            <DialogDescription>{t('models.syncQuotesHint')}</DialogDescription>
          </div>
          <Button
            size="icon"
            variant="ghost"
            className="pointer-fine:size-8"
            aria-label={t('common.close')}
            disabled={busy}
            onClick={() => setOpen(false)}
          >
            <X />
          </Button>
        </div>

        <div className="relative grid min-h-0 flex-1 grid-cols-1 content-start gap-4 overflow-y-auto overscroll-contain px-6 py-4">
          <div className="flex flex-wrap items-end gap-3">
            <div className="grid min-w-48 gap-1.5">
              <label htmlFor="sync-source" className="text-[0.8125rem] font-medium">
                {t('models.quoteSource')}
              </label>
              <Select
                id="sync-source"
                disabled={busy}
                value={source}
                options={[
                  { value: 'hybrid', label: t('models.quoteSourceHybrid') },
                  { value: 'models_dev', label: 'models.dev' },
                  { value: 'litellm', label: 'LiteLLM' },
                  { value: 'custom_newapi', label: 'New API (/api/pricing)' },
                ]}
                onValueChange={(next) => {
                  invalidate();
                  setSource(next);
                }}
              />
            </div>

            <div className="grid w-32 gap-1.5">
              <label htmlFor="sync-rate" className="text-[0.8125rem] font-medium">
                USD → CNY
              </label>
              <Input
                id="sync-rate"
                inputMode="decimal"
                className="tabular-nums"
                disabled={busy}
                value={rate}
                aria-invalid={!validRate}
                onChange={(e) => {
                  invalidate();
                  setRate(e.target.value);
                }}
              />
            </div>

            {source === 'custom_newapi' && (
              <div className="grid min-w-60 flex-1 gap-1.5">
                <label htmlFor="sync-custom-url" className="text-[0.8125rem] font-medium">
                  {t('models.customPricingUrl')}
                </label>
                <Input
                  id="sync-custom-url"
                  disabled={busy}
                  placeholder="https://your-newapi.example.com/api/pricing"
                  value={customUrl}
                  onChange={(e) => {
                    invalidate();
                    setCustomUrl(e.target.value);
                  }}
                />
              </div>
            )}

            <label className="ml-auto flex cursor-pointer items-center gap-2 pb-1.5 text-[0.8125rem] text-muted-foreground">
              <Checkbox
                checked={forceOverride}
                disabled={busy}
                onCheckedChange={(checked) => {
                  const allow = checked === true;
                  setForceOverride(allow);
                  if (preview) {
                    setSelected(
                      (preview.diffs ?? [])
                        .filter((d) => allow || !d.has_conflict)
                        .map((d) => d.model_key),
                    );
                  }
                }}
              />
              {t('models.forceOverrideLocked')}
            </label>
          </div>
          {!validRate && (
            <span role="alert" className="-mt-2 text-xs text-destructive">
              USD → CNY: 0.0001 – 1000
            </span>
          )}

          {preview && (
            <>
              {!!preview.skipped_keys?.length && (
                <AdminDisclosure title={t('models.skippedModelsCount', { count: preview.skipped_keys.length })}>
                  <div className="mt-2 max-h-24 overflow-auto font-mono text-xs text-muted-foreground [overflow-wrap:anywhere]">
                    {preview.skipped_keys.join(', ')}
                  </div>
                </AdminDisclosure>
              )}

              <SelectionTable<ModelPriceDiffDTO>
                data={preview.diffs ?? []}
                getId={(row) => row.model_key}
                label={(row) => row.model_key}
                selected={selected}
                onChange={setSelected}
                disabled={busy}
                pageSize={6}
                empty={t('models.syncUnchanged')}
                columns={[
                  {
                    header: t('models.colModelKey'),
                    accessorKey: 'model_key',
                    cell: ({ row: { original: item } }) => (
                      <div className="min-w-44">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <AiBrandIcon modelOrName={item.model_key} size={16} />
                          <span className="font-mono text-xs font-semibold text-foreground">{item.model_key}</span>
                          {item.has_conflict && (
                            <Badge tone="gold">
                              <Lock className="mr-0.5 inline size-3" />
                              {t('models.strategyLocked')}
                            </Badge>
                          )}
                        </div>
                        <span className="mt-0.5 block text-xs text-muted-foreground">
                          {item.display_name} · {item.benchmark_source}
                        </span>
                      </div>
                    ),
                  },
                  {
                    header: t('models.colStrategy'),
                    id: 'multiplier',
                    cell: ({ row: { original: item } }) => (
                      <span className="text-xs tabular-nums">
                        {item.independent_pricing ? t('models.strategyLocked') : `${item.applied_multiplier}×`}
                      </span>
                    ),
                  },
                  {
                    header: t('models.syncBefore'),
                    id: 'old',
                    cell: ({ row: { original: item } }) =>
                      renderPriceCell(item.old_cost_summary, item.old_price_summary),
                  },
                  {
                    header: t('models.syncAfter'),
                    id: 'new',
                    cell: ({ row: { original: item } }) =>
                      renderPriceCell(item.new_cost_summary, item.new_price_summary),
                  },
                ]}
              />
            </>
          )}
        </div>

        <div className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-0 border-t border-solid border-border/70 bg-popover px-6 py-3.5">
          {busy && (
            <span role="status" className="mr-auto text-xs text-muted-foreground">
              {t('common.loading')}
            </span>
          )}
          <Button variant="outline" disabled={busy || !validRate} onClick={() => void runPreview()}>
            {t('models.syncPreviewBtn')}
          </Button>
          <Button disabled={busy || selected.length === 0} onClick={() => void applySelected()}>
            {t('models.syncApplyBtn', { count: selected.length })}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
