import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Pencil, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { formatYuan, toDecimal, yuanToDisplayCreditsText } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

export interface PlanEntitlementsDTO {
  byok_enabled?: boolean;
  mcp_enabled?: boolean;
  cli_enabled?: boolean;
  watermark_free?: boolean;
  max_devices?: number;
  max_device_rebinds?: number;
  max_concurrency?: number;
  cloud_sync_mb?: number;
  model_discount_rate?: string;
}

export interface MembershipPlanDTO {
  code: string;
  name: string;
  name_i18n?: Record<string, string>;
  description?: string;
  description_i18n?: Record<string, string>;
  tier_level: number;
  duration_unit: 'hour' | 'day' | 'lifetime';
  duration_value: number;
  is_purchasable?: boolean;
  is_recommended?: boolean;
  price_yuan: string;
  promo_price_yuan?: string | null;
  promo_limit?: number;
  promo_sold?: number;
  initial_grant_yuan?: string;
  cycle_grant_yuan?: string;
  grant_yuan_per_cycle?: string;
  grant_cycles_limit: number;
  entitlements?: PlanEntitlementsDTO;
  sort_order?: number;
  is_active: boolean;
}

interface PlanFormState {
  code: string;
  name: string;
  description: string;
  tier_level: string;
  duration_unit: 'hour' | 'day' | 'lifetime';
  duration_value: string;
  is_purchasable: boolean;
  is_recommended: boolean;
  price_yuan: string;
  promo_price_yuan: string;
  promo_limit: string;
  initial_grant_yuan: string;
  cycle_grant_yuan: string;
  grant_cycles_limit: string;
  max_devices: string;
  max_device_rebinds: string;
  max_concurrency: string;
  cloud_sync_mb: string;
  sort_order: string;
  is_active: boolean;
  byok_enabled: boolean;
  mcp_enabled: boolean;
  cli_enabled: boolean;
  watermark_free: boolean;
  model_discount_rate: string;
}

const BUILTIN_PLAN_CODES = new Set(['free', 'trial_26h', 'monthly', 'quarterly', 'yearly', 'lifetime']);

function emptyPlanForm(): PlanFormState {
  return {
    code: '',
    name: '',
    description: '',
    tier_level: '20',
    duration_unit: 'day',
    duration_value: '30',
    is_purchasable: true,
    is_recommended: false,
    price_yuan: '29.00',
    promo_price_yuan: '',
    promo_limit: '0',
    initial_grant_yuan: '0.00',
    cycle_grant_yuan: '15.00',
    grant_cycles_limit: '1',
    max_devices: '2',
    max_device_rebinds: '2',
    max_concurrency: '3',
    cloud_sync_mb: '2048',
    sort_order: '10',
    is_active: true,
    byok_enabled: true,
    mcp_enabled: true,
    cli_enabled: true,
    watermark_free: true,
    model_discount_rate: '0.95',
  };
}

function planToForm(plan: MembershipPlanDTO): PlanFormState {
  const ent = plan.entitlements ?? {};
  return {
    code: plan.code,
    name: plan.name,
    description: plan.description ?? '',
    tier_level: String(plan.tier_level ?? 1),
    duration_unit: plan.duration_unit || 'day',
    duration_value: String(plan.duration_value ?? 30),
    is_purchasable: plan.is_purchasable !== false,
    is_recommended: Boolean(plan.is_recommended),
    price_yuan: plan.price_yuan ?? '0.00',
    promo_price_yuan: plan.promo_price_yuan ?? '',
    promo_limit: String(plan.promo_limit ?? 0),
    initial_grant_yuan: plan.initial_grant_yuan ?? '0.00',
    cycle_grant_yuan: plan.cycle_grant_yuan ?? plan.grant_yuan_per_cycle ?? '0.00',
    grant_cycles_limit: String(plan.grant_cycles_limit ?? 1),
    max_devices: String(ent.max_devices ?? 2),
    max_device_rebinds: String(ent.max_device_rebinds ?? 2),
    max_concurrency: String(ent.max_concurrency ?? 3),
    cloud_sync_mb: String(ent.cloud_sync_mb ?? 2048),
    sort_order: String(plan.sort_order ?? 10),
    is_active: plan.is_active,
    byok_enabled: Boolean(ent.byok_enabled),
    mcp_enabled: ent.mcp_enabled !== false,
    cli_enabled: ent.cli_enabled !== false,
    watermark_free: Boolean(ent.watermark_free),
    model_discount_rate: String(ent.model_discount_rate ?? '1.00'),
  };
}

export function PlansPage() {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('billing:write'));

  const [editing, setEditing] = useState<{
    isNew: boolean;
    form: PlanFormState;
    original?: MembershipPlanDTO;
  } | null>(null);

  const settingsQuery = useQuery({
    queryKey: ['admin-settings-brief', sessionKey],
    queryFn: () => adminRequest<{ credits_per_yuan?: string }>('/admin/api/v1/settings'),
  });
  const creditsPerYuan = settingsQuery.data?.credits_per_yuan || '100';

  const plansQuery = useQuery({
    queryKey: ['admin-billing-plans', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/plans', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<MembershipPlanDTO>(raw, 1, 200).items;
    },
  });

  const saveMutation = useMutation({
    mutationFn: async (payload: Record<string, unknown>) =>
      adminRequest('/admin/api/v1/plans', { method: 'POST', body: payload }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-plans'] });
    },
    onError: (err) => {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    },
  });

  const deletePlan = async (code: string) => {
    await adminRequest(`/admin/api/v1/plans/${encodeURIComponent(code)}`, { method: 'DELETE' });
    toast.success(t('common.actionSuccess'));
    void queryClient.invalidateQueries({ queryKey: ['admin-billing-plans'] });
  };

  const columns = useMemo<ColumnDef<MembershipPlanDTO>[]>(
    () => [
      {
        id: 'code',
        header: '套餐编码',
        size: 140,
        cell: ({ row }) => <RecordId label="编码" value={row.original.code} full />,
      },
      {
        id: 'name',
        header: '套餐名称',
        size: 170,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <div className="font-semibold text-foreground">{row.original.name}</div>
            <Badge tone={row.original.tier_level >= 40 ? 'gold' : row.original.tier_level >= 20 ? 'blue' : 'default'}>
              Lv.{row.original.tier_level}
            </Badge>
          </div>
        ),
      },
      {
        id: 'duration',
        header: '有效期类型',
        size: 130,
        cell: ({ row }) => {
          const p = row.original;
          if (p.duration_unit === 'lifetime') {
            return <Badge tone="gold">终身有效 (Lifetime)</Badge>;
          }
          if (p.duration_unit === 'hour') {
            return <Badge tone="cyan">{p.duration_value} 小时试用</Badge>;
          }
          return <Badge tone="geekblue">{p.duration_value} 天周期</Badge>;
        },
      },
      {
        id: 'price',
        header: '销售价 / 早鸟价',
        size: 165,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const p = row.original;
          const hasPromo = p.promo_price_yuan && toDecimal(p.promo_price_yuan).gt(0);
          return (
            <div className="space-y-0.5">
              <div className="font-semibold text-foreground">{formatYuan(p.price_yuan)}</div>
              {hasPromo && (
                <div className="text-xs text-warning">
                  早鸟 {formatYuan(p.promo_price_yuan)} ({p.promo_sold ?? 0}/{p.promo_limit ?? 0})
                </div>
              )}
            </div>
          );
        },
      },
      {
        id: 'grant_rule',
        header: '有限赠送规则',
        size: 205,
        cell: ({ row }) => {
          const p = row.original;
          const initG = toDecimal(p.initial_grant_yuan);
          const cycG = toDecimal(p.cycle_grant_yuan ?? p.grant_yuan_per_cycle);
          const totalGrant = initG.add(cycG.mul(p.grant_cycles_limit || 0));
          return (
            <div className="space-y-0.5 text-xs">
              <div className="font-medium text-foreground">
                {initG.gt(0) ? `首赠 ${formatYuan(initG)} + ` : ''}
                每期 {formatYuan(cycG)} × 封顶 {p.grant_cycles_limit} 期
              </div>
              <div className="text-muted-foreground">
                共赠 {formatYuan(totalGrant)}（≈ {yuanToDisplayCreditsText(totalGrant, creditsPerYuan)} 积分）
              </div>
            </div>
          );
        },
      },
      {
        id: 'entitlements',
        header: '核心会员权益',
        size: 225,
        cell: ({ row }) => {
          const ent = row.original.entitlements ?? {};
          return (
            <div className="flex flex-wrap gap-1">
              {ent.model_discount_rate && toDecimal(ent.model_discount_rate).lt(1) && (
                <Badge tone="purple">{toDecimal(ent.model_discount_rate).mul(10).toFixed(1)} 折算力</Badge>
              )}
              {ent.byok_enabled && <Badge tone="blue">BYOK</Badge>}
              {(ent.mcp_enabled || ent.cli_enabled) && <Badge tone="cyan">MCP/CLI</Badge>}
              {ent.watermark_free && <Badge tone="green">去水印</Badge>}
              <Badge tone="outline">{ent.max_devices ?? 1} 台设备</Badge>
            </div>
          );
        },
      },
      {
        id: 'is_active',
        header: '上架状态',
        size: 105,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换套餐 ${row.original.name}`}
            disabled={!canWrite || saveMutation.isPending}
            checked={row.original.is_active}
            onCheckedChange={(checked) =>
              saveMutation.mutate({
                ...row.original,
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
          const item = row.original;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`${item.name} (${item.code})`}
                fields={[
                  ['套餐编码', <RecordId key="c" label="编码" value={item.code} full />],
                  ['套餐名称', item.name],
                  ['会员等级', `Lv.${item.tier_level}`],
                  ['有效期', item.duration_unit === 'lifetime' ? '终身永久 (expires_at = NULL)' : `${item.duration_value} ${item.duration_unit}`],
                  ['标准售价', formatYuan(item.price_yuan)],
                  ['早鸟特惠', item.promo_price_yuan ? `${formatYuan(item.promo_price_yuan)} (已售 ${item.promo_sold ?? 0}/${item.promo_limit ?? 0})` : '未开启'],
                  ['赠送期数封顶', `首赠 ${formatYuan(item.initial_grant_yuan ?? '0')} + 每 30 天发放 ${formatYuan(item.cycle_grant_yuan ?? item.grant_yuan_per_cycle ?? '0')}，上限 ${item.grant_cycles_limit} 期`],
                  ['最大设备数', `${item.entitlements?.max_devices ?? 1} 台`],
                  [
                    '权益 JSON',
                    <pre key="json" className="m-0 max-h-60 overflow-auto rounded-lg bg-muted p-2.5 font-mono text-xs">
                      {JSON.stringify(item.entitlements ?? {}, null, 2)}
                    </pre>,
                  ],
                ]}
              />
              {canWrite && (
                <>
                  <Button
                    id={`edit-plan-${item.code}`}
                    variant="link"
                    size="link"
                    onClick={() => setEditing({ isNew: false, form: planToForm(item), original: item })}
                  >
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton
                    disabled={BUILTIN_PLAN_CODES.has(item.code)}
                    hint={BUILTIN_PLAN_CODES.has(item.code) ? '系统内置套餐不可删除' : undefined}
                    onDelete={() => deletePlan(item.code)}
                  />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, creditsPerYuan, saveMutation, t],
  );

  function submitForm(e: React.FormEvent) {
    e.preventDefault();
    if (!editing) return;
    const f = editing.form;
    if (!f.code.trim() || !f.name.trim()) {
      toast.error('请填写套餐编码与名称');
      return;
    }
    const cyclesLimit = Number(f.grant_cycles_limit);
    if (!Number.isInteger(cyclesLimit) || cyclesLimit < 0) {
      toast.error('赠送期数封顶必须为非负整数');
      return;
    }
    const promoTrim = f.promo_price_yuan.trim();
    const payload: Record<string, unknown> = {
      code: f.code.trim(),
      name: f.name.trim(),
      description: f.description.trim(),
      ...(!editing.isNew && editing.original?.name_i18n ? { name_i18n: editing.original.name_i18n } : {}),
      ...(!editing.isNew && editing.original?.description_i18n
        ? { description_i18n: editing.original.description_i18n }
        : {}),
      tier_level: Number(f.tier_level) || 0,
      duration_unit: f.duration_unit,
      duration_value: f.duration_unit === 'lifetime' ? 0 : Number(f.duration_value) || 30,
      is_purchasable: f.is_purchasable,
      is_recommended: f.is_recommended,
      price_yuan: toDecimal(f.price_yuan).toFixed(2),
      promo_price_yuan: promoTrim ? toDecimal(promoTrim).toFixed(2) : null,
      promo_limit: Number(f.promo_limit) || 0,
      initial_grant_yuan: toDecimal(f.initial_grant_yuan).toFixed(2),
      cycle_grant_yuan: toDecimal(f.cycle_grant_yuan).toFixed(2),
      grant_cycles_limit: cyclesLimit,
      sort_order: Number(f.sort_order) || 10,
      is_active: f.is_active,
      entitlements: {
        byok_enabled: f.byok_enabled,
        mcp_enabled: f.mcp_enabled,
        cli_enabled: f.cli_enabled,
        watermark_free: f.watermark_free,
        max_devices: Number(f.max_devices) || 1,
        max_device_rebinds: Number(f.max_device_rebinds) || 0,
        max_concurrency: Number(f.max_concurrency) || 1,
        cloud_sync_mb: Number(f.cloud_sync_mb) || 128,
        model_discount_rate: toDecimal(f.model_discount_rate, '1.00').toFixed(2),
      },
    };
    saveMutation.mutate(payload);
  }

  return (
    <>
      <DataTable
        title={t('menu.billingPlans')}
        description="管理 26h 试用、月/季/年卡及终身永久版（Lifetime）会员套餐；所有套餐赠送算力期数强制有限封顶（grant_cycles_limit）。"
        data={plansQuery.data ?? []}
        rowKey="code"
        columns={columns}
        urlPrefix="plans"
        loading={plansQuery.isLoading}
        error={plansQuery.error instanceof Error ? plansQuery.error.message : null}
        onRefresh={() => void plansQuery.refetch()}
        exportFileName="halo_membership_plans"
        canSelect={(row) => !BUILTIN_PLAN_CODES.has(row.code)}
        filters={[
          { name: 'keyword', label: '编码或名称', placeholder: '搜索套餐编码/名称…' },
          {
            name: 'duration_unit',
            label: '有效期类型',
            options: [
              { value: 'hour', label: '小时试用 (hour)' },
              { value: 'day', label: '按天周期 (day)' },
              { value: 'lifetime', label: '终身永久 (lifetime)' },
            ],
          },
        ]}
        matchFilter={(row, filters) => {
          const kw = (filters.keyword || '').toLowerCase();
          if (kw && !row.code.toLowerCase().includes(kw) && !row.name.toLowerCase().includes(kw)) return false;
          if (filters.duration_unit && row.duration_unit !== filters.duration_unit) return false;
          return true;
        }}
        actions={
          canWrite && (
            <Button
              id="create-plan-btn"
              onClick={() => setEditing({ isNew: true, form: emptyPlanForm() })}
            >
              <Plus />
              {t('billing.createPlan')}
            </Button>
          )
        }
        bulkActions={
          canWrite
            ? (selected, clear) => (
                <DeleteButton
                  batch
                  onDelete={async () => {
                    for (const p of selected) {
                      await adminRequest(`/admin/api/v1/plans/${encodeURIComponent(p.code)}`, { method: 'DELETE' });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void queryClient.invalidateQueries({ queryKey: ['admin-billing-plans'] });
                  }}
                />
              )
            : undefined
        }
      />

      {editing && (
        <FormDialog
          wide
          title={editing.isNew ? '新建会员套餐' : `编辑套餐 · ${editing.form.name}`}
          triggerId={editing.isNew ? 'create-plan-btn' : `edit-plan-${editing.form.code}`}
          busy={saveMutation.isPending}
          onClose={() => setEditing(null)}
          onSubmit={submitForm}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="plan-code" label="套餐唯一编码" required hint="如 trial_26h / pro_monthly / lifetime_founder">
              <Input
                id="plan-code"
                disabled={!editing.isNew}
                value={editing.form.code}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, code: e.target.value } })}
              />
            </Field>
            <Field id="plan-name" label="套餐展示名称" required>
              <Input
                id="plan-name"
                value={editing.form.name}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, name: e.target.value } })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Field id="plan-tier" label="会员等级 (Tier 0-100)">
              <Input
                id="plan-tier"
                type="number"
                min={0}
                max={100}
                value={editing.form.tier_level}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, tier_level: e.target.value } })}
              />
            </Field>
            <Field id="plan-unit" label="时长单位">
              <Select
                id="plan-unit"
                value={editing.form.duration_unit}
                options={[
                  { value: 'hour', label: '小时试用 (hour)' },
                  { value: 'day', label: '周期天数 (day)' },
                  { value: 'lifetime', label: '终身永久 (lifetime)' },
                ]}
                onValueChange={(v) => setEditing({ ...editing, form: { ...editing.form, duration_unit: v } })}
              />
            </Field>
            <Field id="plan-duration" label="时长数值" hint={editing.form.duration_unit === 'lifetime' ? '终身版自动设为无过期时间' : undefined}>
              <Input
                id="plan-duration"
                type="number"
                min={0}
                disabled={editing.form.duration_unit === 'lifetime'}
                value={editing.form.duration_unit === 'lifetime' ? '0' : editing.form.duration_value}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, duration_value: e.target.value } })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Field id="plan-price" label="标准销售价 (¥)" required>
              <Input
                id="plan-price"
                value={editing.form.price_yuan}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, price_yuan: e.target.value } })}
              />
            </Field>
            <Field id="plan-promo-price" label="早鸟特惠价 (¥)" hint="留空表示不启用早鸟价">
              <Input
                id="plan-promo-price"
                placeholder="例如 199.00"
                value={editing.form.promo_price_yuan}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, promo_price_yuan: e.target.value } })}
              />
            </Field>
            <Field id="plan-promo-limit" label="早鸟限量席位">
              <Input
                id="plan-promo-limit"
                type="number"
                min={0}
                value={editing.form.promo_limit}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, promo_limit: e.target.value } })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-4 rounded-xl border border-solid border-border bg-muted/30 p-3.5 sm:grid-cols-3">
            <Field id="plan-init-grant" label="激活首赠余额 (¥)" hint="例如终身版首赠 120.00">
              <Input
                id="plan-init-grant"
                value={editing.form.initial_grant_yuan}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, initial_grant_yuan: e.target.value } })}
              />
            </Field>
            <Field id="plan-grant-yuan" label="每 30 天周期赠送余额 (¥)">
              <Input
                id="plan-grant-yuan"
                value={editing.form.cycle_grant_yuan}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, cycle_grant_yuan: e.target.value } })}
              />
            </Field>
            <Field id="plan-grant-cycles" label="赠送期数封顶 (期)" required hint="强制有限，终身版亦不可无限送">
              <Input
                id="plan-grant-cycles"
                type="number"
                min={0}
                value={editing.form.grant_cycles_limit}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, grant_cycles_limit: e.target.value } })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-4">
            <Field id="plan-discount" label="算力折扣系数" hint="0.85 代表 85 折">
              <Input
                id="plan-discount"
                value={editing.form.model_discount_rate}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, model_discount_rate: e.target.value } })}
              />
            </Field>
            <Field id="plan-devices" label="最大绑定设备数">
              <Input
                id="plan-devices"
                type="number"
                min={1}
                value={editing.form.max_devices}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, max_devices: e.target.value } })}
              />
            </Field>
            <Field id="plan-cloud-mb" label="云同步空间 (MB)">
              <Input
                id="plan-cloud-mb"
                type="number"
                value={editing.form.cloud_sync_mb}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, cloud_sync_mb: e.target.value } })}
              />
            </Field>
            <Field id="plan-sort" label="前端排序权重">
              <Input
                id="plan-sort"
                type="number"
                value={editing.form.sort_order}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, sort_order: e.target.value } })}
              />
            </Field>
          </div>

          <div className="grid grid-cols-2 gap-3 rounded-xl border border-solid border-border p-3.5 sm:grid-cols-6">
            <label className="flex items-center gap-2 text-xs font-medium">
              <Switch
                checked={editing.form.byok_enabled}
                onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, byok_enabled: v } })}
              />
              解锁 BYOK
            </label>
            <label className="flex items-center gap-2 text-xs font-medium">
              <Switch
                checked={editing.form.mcp_enabled}
                onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, mcp_enabled: v } })}
              />
              解锁 MCP
            </label>
            <label className="flex items-center gap-2 text-xs font-medium">
              <Switch
                checked={editing.form.cli_enabled}
                onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, cli_enabled: v } })}
              />
              解锁 CLI
            </label>
            <label className="flex items-center gap-2 text-xs font-medium">
              <Switch
                checked={editing.form.watermark_free}
                onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, watermark_free: v } })}
              />
              去品牌水印
            </label>
            <label className="flex items-center gap-2 text-xs font-medium">
              <Switch
                checked={editing.form.is_purchasable}
                onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, is_purchasable: v } })}
              />
              开放购买
            </label>
            <label className="flex items-center gap-2 text-xs font-medium">
              <Switch
                checked={editing.form.is_active}
                onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, is_active: v } })}
              />
              立即上架
            </label>
          </div>

          <Field id="plan-desc" label="套餐权益简介">
            <Textarea
              id="plan-desc"
              rows={2}
              value={editing.form.description}
              onChange={(e) => setEditing({ ...editing, form: { ...editing.form, description: e.target.value } })}
            />
          </Field>
        </FormDialog>
      )}
    </>
  );
}
