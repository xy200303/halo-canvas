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
import { Switch } from '@/components/ui/switch';
import { formatYuan, toDecimal, yuanToDisplayCreditsText } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

export interface CreditPackDTO {
  code: string;
  name: string;
  name_i18n?: Record<string, string>;
  description?: string;
  description_i18n?: Record<string, string>;
  amount_yuan: string;
  bonus_yuan?: string;
  price_yuan: string;
  min_tier_level?: number;
  sort_order?: number;
  is_active: boolean;
}

interface PackFormState {
  code: string;
  name: string;
  amount_yuan: string;
  bonus_yuan: string;
  price_yuan: string;
  min_tier_level: string;
  sort_order: string;
  is_active: boolean;
}

export function PacksPage() {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('billing:write'));
  const [editing, setEditing] = useState<{
    isNew: boolean;
    form: PackFormState;
    original?: CreditPackDTO;
  } | null>(null);

  const settingsQuery = useQuery({
    queryKey: ['admin-settings-brief', sessionKey],
    queryFn: () => adminRequest<{ credits_per_yuan?: string }>('/admin/api/v1/settings'),
  });
  const creditsPerYuan = settingsQuery.data?.credits_per_yuan || '100';

  const packsQuery = useQuery({
    queryKey: ['admin-billing-packs', sessionKey],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/credit-packs', {
        query: { page: 1, page_size: 200 },
      });
      return normalizePage<CreditPackDTO>(raw, 1, 200).items;
    },
  });

  const saveMutation = useMutation({
    mutationFn: (payload: CreditPackDTO) =>
      adminRequest('/admin/api/v1/credit-packs', { method: 'POST', body: payload }),
    onSuccess: () => {
      toast.success(t('common.savedSuccess'));
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-packs'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const deletePack = async (code: string) => {
    await adminRequest(`/admin/api/v1/credit-packs/${encodeURIComponent(code)}`, { method: 'DELETE' });
    toast.success(t('common.actionSuccess'));
    void queryClient.invalidateQueries({ queryKey: ['admin-billing-packs'] });
  };

  const columns = useMemo<ColumnDef<CreditPackDTO>[]>(
    () => [
      {
        id: 'code',
        header: '充值包编码',
        size: 150,
        cell: ({ row }) => <RecordId label="编码" value={row.original.code} full />,
      },
      {
        id: 'name',
        header: '展示名称',
        size: 180,
        cell: ({ row }) => <span className="font-semibold text-foreground">{row.original.name}</span>,
      },
      {
        id: 'amount_yuan',
        header: '到账钱包余额',
        size: 180,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const totalIn = toDecimal(row.original.amount_yuan).add(toDecimal(row.original.bonus_yuan));
          return (
            <div className="space-y-0.5">
              <div className="font-semibold text-success">
                {formatYuan(totalIn)}
              </div>
              <div className="text-xs text-muted-foreground">
                ≈ {yuanToDisplayCreditsText(totalIn, creditsPerYuan)} 积分 · 永不过期
              </div>
            </div>
          );
        },
      },
      {
        id: 'price_yuan',
        header: '实付售价',
        size: 140,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const bonus = toDecimal(row.original.bonus_yuan).gt(0)
            ? toDecimal(row.original.bonus_yuan)
            : toDecimal(row.original.amount_yuan).sub(row.original.price_yuan);
          return (
            <div className="space-y-0.5">
              <div className="font-semibold">{formatYuan(row.original.price_yuan)}</div>
              {bonus.gt(0) && <Badge tone="gold">赠 {formatYuan(bonus)}</Badge>}
            </div>
          );
        },
      },
      {
        id: 'sort_order',
        header: '排序',
        size: 90,
        meta: { align: 'right' },
        cell: ({ row }) => row.original.sort_order ?? 10,
      },
      {
        id: 'is_active',
        header: '上架状态',
        size: 105,
        cell: ({ row }) => (
          <Switch
            aria-label={`切换充值包 ${row.original.name}`}
            disabled={!canWrite || saveMutation.isPending}
            checked={row.original.is_active}
            onCheckedChange={(checked) => saveMutation.mutate({ ...row.original, is_active: checked })}
          />
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 170,
        enableHiding: false,
        cell: ({ row }) => {
          const item = row.original;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`${item.name} (${item.code})`}
                fields={[
                  ['充值包编码', <RecordId key="c" label="编码" value={item.code} full />],
                  ['充值包名称', item.name],
                  ['到账余额', `${formatYuan(item.amount_yuan)}（永不过期）`],
                  ['前端积分折算', `${yuanToDisplayCreditsText(item.amount_yuan, creditsPerYuan)} 积分`],
                  ['销售价格', formatYuan(item.price_yuan)],
                  ['排序权重', String(item.sort_order ?? 10)],
                ]}
              />
              {canWrite && (
                <>
                  <Button
                    id={`edit-pack-${item.code}`}
                    variant="link"
                    size="link"
                    onClick={() =>
                      setEditing({
                        isNew: false,
                        original: item,
                        form: {
                          code: item.code,
                          name: item.name,
                          amount_yuan: item.amount_yuan,
                          bonus_yuan: item.bonus_yuan ?? '0.00',
                          price_yuan: item.price_yuan,
                          min_tier_level: String(item.min_tier_level ?? 0),
                          sort_order: String(item.sort_order ?? 10),
                          is_active: item.is_active,
                        },
                      })
                    }
                  >
                    <Pencil />
                    {t('common.edit')}
                  </Button>
                  <DeleteButton onDelete={() => deletePack(item.code)} />
                </>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, creditsPerYuan, saveMutation, t],
  );

  return (
    <>
      <DataTable
        title={t('menu.billingPacks')}
        description="管理单钱包人民币充值包（到账余额进入单钱包 balance，永不过期，与会员算力折扣叠加生效）。"
        data={packsQuery.data ?? []}
        rowKey="code"
        columns={columns}
        urlPrefix="packs"
        loading={packsQuery.isLoading}
        error={packsQuery.error instanceof Error ? packsQuery.error.message : null}
        onRefresh={() => void packsQuery.refetch()}
        exportFileName="halo_credit_packs"
        filters={[{ name: 'keyword', label: '搜索充值包', placeholder: '编码或名称…' }]}
        matchFilter={(row, filters) => {
          const kw = (filters.keyword || '').toLowerCase();
          return !kw || row.code.toLowerCase().includes(kw) || row.name.toLowerCase().includes(kw);
        }}
        actions={
          canWrite && (
            <Button
              id="create-pack-btn"
              onClick={() =>
                setEditing({
                  isNew: true,
                  form: {
                    code: '',
                    name: '',
                    amount_yuan: '50.00',
                    bonus_yuan: '5.00',
                    price_yuan: '50.00',
                    min_tier_level: '0',
                    sort_order: '10',
                    is_active: true,
                  },
                })
              }
            >
              <Plus />
              新建充值包
            </Button>
          )
        }
        bulkActions={
          canWrite
            ? (selected, clear) => (
                <DeleteButton
                  batch
                  onDelete={async () => {
                    for (const item of selected) {
                      await adminRequest(`/admin/api/v1/credit-packs/${encodeURIComponent(item.code)}`, {
                        method: 'DELETE',
                      });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void queryClient.invalidateQueries({ queryKey: ['admin-billing-packs'] });
                  }}
                />
              )
            : undefined
        }
      />

      {editing && (
        <FormDialog
          title={editing.isNew ? '新建算力充值包' : `编辑充值包 · ${editing.form.name}`}
          triggerId={editing.isNew ? 'create-pack-btn' : `edit-pack-${editing.form.code}`}
          busy={saveMutation.isPending}
          onClose={() => setEditing(null)}
          onSubmit={(e) => {
            e.preventDefault();
            const f = editing.form;
            if (!f.code.trim() || !f.name.trim()) {
              toast.error('请填写充值包编码和名称');
              return;
            }
            saveMutation.mutate({
              ...(!editing.isNew && editing.original?.description !== undefined
                ? { description: editing.original.description }
                : {}),
              ...(!editing.isNew && editing.original?.name_i18n
                ? { name_i18n: editing.original.name_i18n }
                : {}),
              ...(!editing.isNew && editing.original?.description_i18n
                ? { description_i18n: editing.original.description_i18n }
                : {}),
              code: f.code.trim(),
              name: f.name.trim(),
              amount_yuan: toDecimal(f.amount_yuan).toFixed(2),
              bonus_yuan: toDecimal(f.bonus_yuan).toFixed(2),
              price_yuan: toDecimal(f.price_yuan).toFixed(2),
              min_tier_level: Number(f.min_tier_level) || 0,
              sort_order: Number(f.sort_order) || 10,
              is_active: f.is_active,
            });
          }}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="pack-code" label="充值包编码" required>
              <Input
                id="pack-code"
                disabled={!editing.isNew}
                placeholder="如 pack_50"
                value={editing.form.code}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, code: e.target.value } })}
              />
            </Field>
            <Field id="pack-name" label="展示名称" required>
              <Input
                id="pack-name"
                placeholder="如 50 元算力加油包"
                value={editing.form.name}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, name: e.target.value } })}
              />
            </Field>
          </div>
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
            <Field
              id="pack-amount"
              label="基础面额 (¥)"
              required
              hint={`折合 ${yuanToDisplayCreditsText(editing.form.amount_yuan, creditsPerYuan)} 积分`}
            >
              <Input
                id="pack-amount"
                value={editing.form.amount_yuan}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, amount_yuan: e.target.value } })}
              />
            </Field>
            <Field id="pack-bonus" label="额外赠送余额 (¥)">
              <Input
                id="pack-bonus"
                value={editing.form.bonus_yuan}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, bonus_yuan: e.target.value } })}
              />
            </Field>
            <Field id="pack-price" label="销售实付价 (¥)" required>
              <Input
                id="pack-price"
                value={editing.form.price_yuan}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, price_yuan: e.target.value } })}
              />
            </Field>
            <Field id="pack-sort" label="排序权重">
              <Input
                id="pack-sort"
                type="number"
                value={editing.form.sort_order}
                onChange={(e) => setEditing({ ...editing, form: { ...editing.form, sort_order: e.target.value } })}
              />
            </Field>
          </div>
          <label className="flex items-center gap-2.5 text-sm font-medium">
            <Switch
              checked={editing.form.is_active}
              onCheckedChange={(v) => setEditing({ ...editing, form: { ...editing.form, is_active: v } })}
            />
            上架开放购买
          </label>
        </FormDialog>
      )}
    </>
  );
}
