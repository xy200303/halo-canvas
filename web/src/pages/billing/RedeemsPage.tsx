import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Copy, Gift, Plus, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, fetchAllAdminPages, normalizePage, queryClient } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { tablePage } from '@/components/admin/tablePage';
import { Field, FormDialog } from '@/components/common/FormDialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { formatYuan } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

interface RedeemCodeDTO {
  id: string;
  batch_no: string;
  code_preview?: string;
  code?: string;
  reward_type?: 'plan' | 'credit' | string;
  target_type?: 'plan' | 'credit_pack' | string;
  plan_code?: string;
  target_code?: string;
  grant_yuan?: string;
  max_uses?: number;
  used_count?: number;
  is_active?: boolean;
  status?: 'unused' | 'redeemed' | 'expired' | string;
  redeemed_by?: string;
  redeemed_at?: string;
  expires_at?: string;
  created_at: string;
}

interface BatchCreateResultDTO {
  batch_no: string;
  count?: number;
  codes?: string[];
  plain_codes?: string[];
  plaintext_codes?: string[];
}

function resolveRedeemStatus(item: RedeemCodeDTO): 'unused' | 'redeemed' | 'disabled' | string {
  if (item.status) return item.status;
  if ((item.max_uses ?? 1) > 0 && (item.used_count ?? 0) >= (item.max_uses ?? 1)) return 'redeemed';
  if (item.is_active === false) return 'disabled';
  return 'unused';
}

export function RedeemsPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('billing:write'));
  const { page, pageSize } = tablePage(search, 'redeems', 20, 100);

  const [createOpen, setCreateOpen] = useState(false);
  const [generatedBanner, setGeneratedBanner] = useState<{ batchNo: string; codes: string[] } | null>(null);
  const [form, setForm] = useState({
    batch_no: `BATCH_${new Date().toISOString().slice(0, 10).replace(/-/g, '')}`,
    prefix: 'HALO',
    target_type: 'plan' as 'plan' | 'credit_pack',
    target_code: '',
    count: '20',
    expires_days: '90',
  });

  const plansQuery = useQuery({
    queryKey: ['admin-billing-plans', sessionKey],
    queryFn: async () =>
      normalizePage<{ code: string; name: string }>(
        await adminRequest('/admin/api/v1/plans', { query: { page: 1, page_size: 200 } }),
        1,
        200,
      ).items,
  });

  const packsQuery = useQuery({
    queryKey: ['admin-billing-packs', sessionKey],
    queryFn: async () =>
      normalizePage<{ code: string; name: string }>(
        await adminRequest('/admin/api/v1/credit-packs', { query: { page: 1, page_size: 200 } }),
        1,
        200,
      ).items,
  });

  const redeemsQuery = useQuery({
    queryKey: [
      'admin-billing-redeems',
      sessionKey,
      page,
      pageSize,
      search.redeems_batch_no ?? '',
      search.redeems_target_type ?? '',
      search.redeems_status ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/redeem-codes', {
        query: {
          page,
          page_size: pageSize,
          batch_no: search.redeems_batch_no,
          target_type: search.redeems_target_type,
          status: search.redeems_status,
        },
      });
      return normalizePage<RedeemCodeDTO>(raw, page, pageSize);
    },
  });

  const batchMutation = useMutation({
    mutationFn: async () =>
      adminRequest<BatchCreateResultDTO>('/admin/api/v1/redeem-batches', {
        method: 'POST',
        body: {
          batch_no: form.batch_no.trim(),
          prefix: form.prefix.trim().toUpperCase(),
          target_type: form.target_type,
          target_code: form.target_code.trim(),
          count: Number(form.count) || 10,
          expires_days: Number(form.expires_days) || 90,
        },
      }),
    onSuccess: (res) => {
      const codes = res.codes ?? res.plain_codes ?? res.plaintext_codes ?? [];
      if (codes.length > 0) {
        setGeneratedBanner({ batchNo: res.batch_no || form.batch_no, codes });
      }
      toast.success(`成功生成 ${codes.length || form.count} 张兑换卡密`);
      setCreateOpen(false);
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-redeems'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const targetOptions = useMemo(() => {
    const list = form.target_type === 'plan' ? (plansQuery.data ?? []) : (packsQuery.data ?? []);
    return list.map((it) => ({ value: it.code, label: `${it.name} (${it.code})` }));
  }, [form.target_type, packsQuery.data, plansQuery.data]);

  const columns = useMemo<ColumnDef<RedeemCodeDTO>[]>(
    () => [
      {
        id: 'code_preview',
        header: '卡密掩码 / 标识',
        size: 175,
        cell: ({ row }) => (
          <RecordId label="卡密" value={row.original.code_preview || row.original.code || row.original.id} full />
        ),
      },
      {
        id: 'batch_no',
        header: '批次号',
        size: 155,
        cell: ({ row }) => <code>{row.original.batch_no}</code>,
      },
      {
        id: 'target',
        header: '兑换标的',
        size: 195,
        cell: ({ row }) => {
          const r = row.original;
          const isPlan = (r.reward_type || r.target_type) === 'plan';
          const detail = isPlan ? r.plan_code || r.target_code || '—' : formatYuan(r.grant_yuan ?? '0');
          return (
            <div className="flex flex-wrap items-center gap-1.5">
              <Badge tone={isPlan ? 'purple' : 'cyan'}>{isPlan ? '会员套餐' : '算力赠金'}</Badge>
              <code className="text-xs">{detail}</code>
            </div>
          );
        },
      },
      {
        id: 'status',
        header: t('common.status'),
        size: 130,
        cell: ({ row }) => {
          const st = resolveRedeemStatus(row.original);
          const uses =
            row.original.max_uses !== undefined ? ` (${row.original.used_count ?? 0}/${row.original.max_uses})` : '';
          return (
            <Badge tone={st === 'unused' ? 'blue' : st === 'redeemed' ? 'success' : 'default'}>
              {(st === 'unused' ? '未使用' : st === 'redeemed' ? '已核销' : st) + uses}
            </Badge>
          );
        },
      },
      {
        id: 'redeemed_by',
        header: '核销用户',
        size: 155,
        cell: ({ row }) =>
          row.original.redeemed_by ? <RecordId label="用户 ID" value={row.original.redeemed_by} /> : '—',
      },
      {
        id: 'expires_at',
        header: '有效期至',
        size: 165,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {row.original.expires_at ? formatBeijingDateTime(row.original.expires_at) : '长期有效'}
          </span>
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 145,
        enableHiding: false,
        cell: ({ row }) => {
          const item = row.original;
          const st = resolveRedeemStatus(item);
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`兑换卡密 · ${item.batch_no}`}
                fields={[
                  ['记录 ID', <RecordId key="id" label="记录 ID" value={item.id} full />],
                  ['批次号', item.batch_no],
                  ['卡密摘要', item.code_preview || item.code || 'SHA-256 Hash'],
                  ['兑换类型', item.reward_type || item.target_type || '—'],
                  ['兑换标的 / 面额', item.plan_code || item.target_code || (item.grant_yuan ? formatYuan(item.grant_yuan) : '—')],
                  ['当前状态', `${st} (${item.used_count ?? 0}/${item.max_uses ?? 1})`],
                  ['核销用户', item.redeemed_by || '—'],
                  ['核销时间', formatBeijingDateTime(item.redeemed_at)],
                  ['有效期至', item.expires_at ? formatBeijingDateTime(item.expires_at) : '长期有效'],
                  ['创建时间', formatBeijingDateTime(item.created_at)],
                ]}
              />
              {canWrite && st !== 'redeemed' && (
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/redeem-codes/${encodeURIComponent(item.id)}`, {
                      method: 'DELETE',
                    });
                    toast.success(t('common.actionSuccess'));
                    void redeemsQuery.refetch();
                  }}
                />
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, redeemsQuery, t],
  );

  return (
    <div className="grid gap-4">
      {generatedBanner && (
        <section className="rounded-2xl border border-solid border-success/25 bg-success/8 p-4">
          <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 font-semibold text-success">
              <Gift className="size-4" />
              批次 {generatedBanner.batchNo} 明文卡密（仅生成时展示一次，数据库仅存不可逆哈希，请立即复制保存）
            </div>
            <div className="flex items-center gap-2">
              <Button
                size="sm"
                onClick={async () => {
                  await navigator.clipboard.writeText(generatedBanner.codes.join('\n'));
                  toast.success(t('common.copied'));
                }}
              >
                <Copy />
                一键复制全部 ({generatedBanner.codes.length})
              </Button>
              <Button variant="ghost" size="icon" onClick={() => setGeneratedBanner(null)} aria-label={t('common.close')}>
                <X className="size-4" />
              </Button>
            </div>
          </div>
          <pre className="m-0 max-h-48 overflow-auto rounded-xl border border-solid border-border bg-background p-3 font-mono text-xs leading-relaxed">
            {generatedBanner.codes.join('\n')}
          </pre>
        </section>
      )}

      <DataTable
        title={t('menu.billingRedeems')}
        description="批量签发会员套餐或算力充值兑换卡密；数据库仅持久化 SHA-256 摘要，明文卡密仅在创建瞬间返回。"
        data={redeemsQuery.data?.items ?? []}
        rowKey="id"
        columns={columns}
        urlPrefix="redeems"
        remotePage={{
          total: redeemsQuery.data?.total ?? 0,
          exportRows: () =>
            fetchAllAdminPages<RedeemCodeDTO>('/admin/api/v1/redeem-codes', {
              batch_no: search.redeems_batch_no,
              target_type: search.redeems_target_type,
              status: search.redeems_status,
            }),
        }}
        loading={redeemsQuery.isLoading}
        error={redeemsQuery.error instanceof Error ? redeemsQuery.error.message : null}
        onRefresh={() => void redeemsQuery.refetch()}
        exportFileName="halo_redeem_codes"
        canSelect={(r) => resolveRedeemStatus(r) !== 'redeemed'}
        filters={[
          { name: 'batch_no', label: '批次号', placeholder: '搜索批次号…' },
          {
            name: 'target_type',
            label: '兑换类型',
            options: [
              { value: 'plan', label: '会员套餐 (plan)' },
              { value: 'credit_pack', label: '算力充值 (credit_pack)' },
            ],
          },
          {
            name: 'status',
            label: '核销状态',
            options: [
              { value: 'unused', label: '未使用 (unused)' },
              { value: 'redeemed', label: '已核销 (redeemed)' },
              { value: 'expired', label: '已过期 (expired)' },
            ],
          },
        ]}
        actions={
          canWrite && (
            <Button
              id="create-redeem-batch-btn"
              onClick={() => {
                if (!form.target_code && targetOptions[0]) {
                  setForm((prev) => ({ ...prev, target_code: targetOptions[0].value }));
                }
                setCreateOpen(true);
              }}
            >
              <Plus />
              批量生成卡密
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
                      await adminRequest(`/admin/api/v1/redeem-codes/${encodeURIComponent(item.id)}`, {
                        method: 'DELETE',
                      });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void redeemsQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {createOpen && (
        <FormDialog
          title="批量生成兑换卡密"
          triggerId="create-redeem-batch-btn"
          busy={batchMutation.isPending}
          submitLabel="立即生成"
          onClose={() => setCreateOpen(false)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!form.batch_no.trim() || !form.target_code.trim()) {
              toast.error('请填写批次号并选择兑换标的');
              return;
            }
            batchMutation.mutate();
          }}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="rd-batch" label="批次号" required>
              <Input
                id="rd-batch"
                value={form.batch_no}
                onChange={(e) => setForm({ ...form, batch_no: e.target.value })}
              />
            </Field>
            <Field id="rd-prefix" label="卡密前缀 (大写字母)">
              <Input
                id="rd-prefix"
                maxLength={10}
                value={form.prefix}
                onChange={(e) => setForm({ ...form, prefix: e.target.value })}
              />
            </Field>
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="rd-type" label="兑换标的类型">
              <Select
                id="rd-type"
                value={form.target_type}
                options={[
                  { value: 'plan', label: '会员套餐 (plan)' },
                  { value: 'credit_pack', label: '算力充值包 (credit_pack)' },
                ]}
                onValueChange={(v) => {
                  const list = v === 'plan' ? (plansQuery.data ?? []) : (packsQuery.data ?? []);
                  setForm({ ...form, target_type: v, target_code: list[0]?.code ?? '' });
                }}
              />
            </Field>
            <Field id="rd-target" label="目标商品编码" required>
              {targetOptions.length > 0 ? (
                <Select
                  id="rd-target"
                  value={form.target_code}
                  options={targetOptions}
                  onValueChange={(v) => setForm({ ...form, target_code: v })}
                />
              ) : (
                <Input
                  id="rd-target"
                  placeholder="输入套餐或充值包编码"
                  value={form.target_code}
                  onChange={(e) => setForm({ ...form, target_code: e.target.value })}
                />
              )}
            </Field>
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id="rd-count" label="生成张数 (1 - 500)">
              <Input
                id="rd-count"
                type="number"
                min={1}
                max={500}
                value={form.count}
                onChange={(e) => setForm({ ...form, count: e.target.value })}
              />
            </Field>
            <Field id="rd-exp" label="有效天数">
              <Input
                id="rd-exp"
                type="number"
                min={1}
                value={form.expires_days}
                onChange={(e) => setForm({ ...form, expires_days: e.target.value })}
              />
            </Field>
          </div>
        </FormDialog>
      )}
    </div>
  );
}
