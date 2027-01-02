import { useState } from 'react';
import { Settings, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, queryClient } from '@/api/client';
import { ConfirmModal } from '@/components/common/ConfirmModal';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Sheet, SheetClose, SheetContent, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import {
  MODALITIES,
  type ModalityKey,
  type ModelCatalogDTO,
  type PricingSyncConfigDTO,
  isModelIndependentPricing,
  normalizeModalityKey,
} from '@/shared/modelPresets';
import { toDecimal } from '@/shared/money';

interface Props {
  config?: PricingSyncConfigDTO;
  models: ModelCatalogDTO[];
  disabled?: boolean;
  onRefresh: () => Promise<unknown>;
}

type RuleTarget = 'global' | ModalityKey;

function validMultiplier(raw: string): boolean {
  const trimmed = raw.trim();
  if (!/^(?:[0-9]{1,3}(?:\.[0-9]{1,4})?|1000(?:\.0{1,4})?)$/.test(trimmed)) return false;
  const dec = toDecimal(trimmed);
  return dec.gte('0.0001') && dec.lte(1000);
}

function modalityMultiplierField(kind: ModalityKey): keyof PricingSyncConfigDTO {
  switch (kind) {
    case 'text':
      return 'text_multiplier';
    case 'image':
      return 'image_multiplier';
    case 'video':
      return 'video_multiplier';
    case 'tts':
      return 'tts_multiplier';
    case 'music':
      return 'music_multiplier';
    case 'asr':
      return 'asr_multiplier';
  }
}

function hasCustomModalityMultiplier(config: PricingSyncConfigDTO | undefined, kind: ModalityKey): boolean {
  if (!config) return false;
  const raw = String(config[modalityMultiplierField(kind)] ?? '').trim();
  if (!raw) return false;
  return toDecimal(raw).gt(0);
}

function effectiveRuleValue(config: PricingSyncConfigDTO | undefined, target: RuleTarget): string {
  const globalVal = config?.global_multiplier && toDecimal(config.global_multiplier).gt(0)
    ? toDecimal(config.global_multiplier).toFixed(2)
    : '2.00';
  if (target === 'global') return globalVal;
  if (!hasCustomModalityMultiplier(config, target)) return globalVal;
  return toDecimal(String(config?.[modalityMultiplierField(target)])).toFixed(2);
}

export function PricingRulesSheet({ config, models, disabled, onRefresh }: Props) {
  const { t } = useTranslation();

  return (
    <Sheet>
      <SheetTrigger render={<Button variant="outline" disabled={disabled || !config} />}>
        <Settings />
        {t('models.pricingRulesBtn')}
      </SheetTrigger>
      <SheetContent className="w-[min(36rem,100vw)] gap-5 p-5">
        <div className="flex items-center justify-between">
          <SheetTitle className="m-0 text-lg font-semibold">{t('models.pricingRulesTitle')}</SheetTitle>
          <SheetClose render={<Button variant="ghost" size="icon" aria-label={t('common.close')} />}>
            <X />
          </SheetClose>
        </div>
        {config && <MultipliersBody config={config} models={models} disabled={disabled} onRefresh={onRefresh} />}
      </SheetContent>
    </Sheet>
  );
}

function MultipliersBody({
  config,
  models,
  disabled,
  onRefresh,
}: {
  config: PricingSyncConfigDTO;
  models: ModelCatalogDTO[];
  disabled?: boolean;
  onRefresh: () => Promise<unknown>;
}) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [pending, setPending] = useState<{
    target: RuleTarget;
    value: string | null;
    title: string;
  } | null>(null);

  const globalValue = effectiveRuleValue(config, 'global');

  async function applyChange() {
    if (!pending || saving || disabled) return;
    setSaving(true);
    try {
      const nextPayload: PricingSyncConfigDTO = {
        ...config,
        global_multiplier: globalValue,
      };
      if (pending.target === 'global' && pending.value) {
        nextPayload.global_multiplier = pending.value;
      } else if (pending.target !== 'global') {
        const field = modalityMultiplierField(pending.target);
        (nextPayload as unknown as Record<string, string>)[field] = pending.value ?? '0';
      }
      await adminRequest('/admin/api/v1/models/pricing-config', {
        method: 'PUT',
        body: {
          config: nextPayload,
          recalculate_following: true,
        },
      });
      setDraft((prev) => {
        const copy = { ...prev };
        delete copy[pending.target];
        return copy;
      });
      setPending(null);
      toast.success(t('common.savedSuccess'));
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['admin-models-pricing-config'] }),
        queryClient.invalidateQueries({ queryKey: ['admin-models-catalog'] }),
        onRefresh(),
      ]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setSaving(false);
    }
  }

  const targets: RuleTarget[] = ['global', ...MODALITIES];

  return (
    <div className="grid gap-4 overflow-y-auto pr-1">
      <p className="m-0 text-sm leading-relaxed text-muted-foreground">{t('models.pricingImpactNote')}</p>
      {targets.map((target) => {
        const isGlobal = target === 'global';
        const label = isGlobal ? t('models.globalMultiplier') : t(`models.modality_${target}`);
        const hasCustom = !isGlobal && hasCustomModalityMultiplier(config, target);
        const current = effectiveRuleValue(config, target);
        const value = draft[target] ?? current;
        const valid = validMultiplier(value);

        const count = models.filter((row) => {
          if (isModelIndependentPricing(row)) return false;
          if (row.custom_multiplier && toDecimal(row.custom_multiplier).gt(0)) return false;
          const mod = normalizeModalityKey(row.media_type);
          return isGlobal ? !hasCustomModalityMultiplier(config, mod) : mod === target;
        }).length;

        return (
          <div
            key={target}
            className={
              'flex flex-wrap items-center justify-between gap-2 ' +
              (isGlobal ? 'rounded-xl bg-muted p-3.5' : 'border-0 border-b border-solid border-border/70 pb-3')
            }
          >
            <label className="grid gap-0.5" htmlFor={`factor-${target}`}>
              <strong className="font-medium text-foreground">{label}</strong>
              <span className="text-xs text-muted-foreground">
                {!isGlobal && !hasCustom
                  ? `${t('models.inheritedFromGlobal')} (${globalValue}×) · ${t('models.followingModelsCount', { count })}`
                  : t('models.followingModelsCount', { count })}
              </span>
            </label>
            <div className="flex flex-wrap items-center gap-2">
              {!isGlobal && hasCustom && (
                <Button
                  variant="link"
                  size="link"
                  disabled={saving || disabled}
                  onClick={() =>
                    setPending({
                      target,
                      value: null,
                      title: t('models.resetToGlobalConfirm', {
                        type: label,
                        count,
                        value: globalValue,
                      }),
                    })
                  }
                >
                  {t('models.resetToGlobal')}
                </Button>
              )}
              <Input
                id={`factor-${target}`}
                className="w-24 tabular-nums"
                inputMode="decimal"
                aria-label={label}
                value={value}
                disabled={saving || disabled}
                aria-invalid={!valid && draft[target] !== undefined}
                onChange={(e) => setDraft({ ...draft, [target]: e.target.value })}
              />
              <span aria-hidden className="text-muted-foreground">
                ×
              </span>
              <Button
                variant="outline"
                disabled={!valid || Boolean(disabled) || saving || (current === value.trim() && (isGlobal || hasCustom))}
                onClick={() =>
                  setPending({
                    target,
                    value: value.trim(),
                    title: t('models.applyMultiplierConfirm', {
                      type: label,
                      count,
                      value: value.trim(),
                    }),
                  })
                }
              >
                {t('models.applyBtn')}
              </Button>
            </div>
            {!valid && draft[target] !== undefined && (
              <span className="w-full text-end text-xs text-destructive" role="alert">
                0.0001 – 1000
              </span>
            )}
          </div>
        );
      })}
      {pending && (
        <ConfirmModal
          open
          danger={false}
          title={pending.title}
          description={t('models.pricingImpactNote')}
          loading={saving}
          onCancel={() => setPending(null)}
          onConfirm={applyChange}
        />
      )}
    </div>
  );
}
