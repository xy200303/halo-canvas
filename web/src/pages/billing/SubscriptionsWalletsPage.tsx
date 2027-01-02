import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Coins, Crown, Wallet } from 'lucide-react';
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
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

interface SubscriptionRowDTO {
  id: string;
  user_id: string;
  user_phone?: string;
  phone?: string;
  plan_code: string;
  plan_name?: string;
  tier_level?: number;
  status: string;
  started_at: string;
  expires_at?: string | null;
  granted_cycles?: number;
  max_grant_cycles?: number;
  grant_cycles_limit?: number;
  next_grant_at?: string | null;
  order_id?: string;
  source_order_no?: string;
}

interface WalletRowDTO {
  user_id: string;
  user_phone?: string;
  phone?: string;
  name?: string;
  balance_yuan?: string;
  frozen_yuan: string;
  available_yuan: string;
  ledger_seq?: number;
  seq?: number;
  total_recharged_yuan?: string;
  total_consumed_yuan?: string;
  updated_at?: string;
}

export function SubscriptionsWalletsPage() {
  const { t } = useTranslation();
  const { search, updateSearch } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('billing:write'));

  const viewTab = search.view === 'wallets' ? 'wallets' : 'subscriptions';
  const [adjustTarget, setAdjustTarget] = useState<{
    userId: string;
    label: string;
    deltaYuan: string;
    remark: string;
  } | null>(null);

  const subPage = tablePage(search, 'subs', 20, 100);
  const walletPage = tablePage(search, 'wallets', 20, 100);

  const subsQuery = useQuery({
    queryKey: [
      'admin-billing-subscriptions',
      sessionKey,
      subPage.page,
      subPage.pageSize,
      search.subs_user_id ?? '',
      search.subs_status ?? '',
    ],
    enabled: viewTab === 'subscriptions',
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/subscriptions', {
        query: {
          page: subPage.page,
          page_size: subPage.pageSize,
          user_id: search.subs_user_id,
          status: search.subs_status,
        },
      });
      return normalizePage<SubscriptionRowDTO>(raw, subPage.page, subPage.pageSize);
    },
  });

  const walletsQuery = useQuery({
    queryKey: [
      'admin-billing-wallets',
      sessionKey,
      walletPage.page,
      walletPage.pageSize,
      search.wallets_keyword ?? '',
    ],
    enabled: viewTab === 'wallets',
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/wallets', {
        query: {
          page: walletPage.page,
          page_size: walletPage.pageSize,
          keyword: search.wallets_keyword,
          user_id: search.wallets_keyword,
        },
      });
      return normalizePage<WalletRowDTO>(raw, walletPage.page, walletPage.pageSize);
    },
  });

  const adjustMutation = useMutation({
    mutationFn: async (params: { userId: string; amount_yuan: string; remark: string }) =>
      adminRequest(`/admin/api/v1/wallets/${encodeURIComponent(params.userId)}/adjust`, {
        method: 'POST',
        body: {
          amount_yuan: params.amount_yuan,
          remark: params.remark,
        },
      }),
    onSuccess: () => {
      toast.success('钱包赠款/调额已入账');
      setAdjustTarget(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-wallets'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-ledger'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-system-users'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-dashboard-summary'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const subColumns = useMemo<ColumnDef<SubscriptionRowDTO>[]>(
    () => [
      {
        id: 'id',
        header: '订阅 ID',
        size: 150,
        cell: ({ row }) => <RecordId label="订阅 ID" value={row.original.id} />,
      },
      {
        id: 'user_id',
        header: '用户标识',
        size: 170,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <RecordId label="用户 ID" value={row.original.user_id} />
            {row.original.phone && <div className="font-mono text-xs text-muted-foreground">{row.original.phone}</div>}
          </div>
        ),
      },
      {
        id: 'plan',
        header: '会员套餐',
        size: 170,
        cell: ({ row }) => (
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="font-semibold">{row.original.plan_name || row.original.plan_code}</span>
            {row.original.tier_level !== undefined && <Badge tone="blue">Lv.{row.original.tier_level}</Badge>}
          </div>
        ),
      },
      {
        id: 'period',
        header: '生效与到期时间',
        size: 210,
        cell: ({ row }) => (
          <div className="space-y-0.5 text-xs tabular-nums">
            <div>起：{formatBeijingDateTime(row.original.started_at)}</div>
            <div>
              止：
              {row.original.expires_at ? (
                formatBeijingDateTime(row.original.expires_at)
              ) : (
                <Badge tone="gold">终身有效 (NULL)</Badge>
              )}
            </div>
          </div>
        ),
      },
      {
        id: 'cycles',
        header: '赠额期数进度',
        size: 145,
        cell: ({ row }) => {
          const maxCycles = row.original.max_grant_cycles ?? row.original.grant_cycles_limit ?? 0;
          return (
            <div className="space-y-0.5 text-xs tabular-nums">
              <div className="font-medium">
                {row.original.granted_cycles ?? 0} / {maxCycles} 期
              </div>
              {row.original.next_grant_at && (
                <div className="text-muted-foreground">下期 {formatBeijingDateTime(row.original.next_grant_at)}</div>
              )}
            </div>
          );
        },
      },
      {
        id: 'status',
        header: t('common.status'),
        size: 115,
        cell: ({ row }) => {
          const st = row.original.status;
          const tone = st === 'active' ? 'success' : st === 'superseded' ? 'blue' : 'default';
          return <Badge tone={tone}>{st}</Badge>;
        },
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 145,
        enableHiding: false,
        cell: ({ row }) => {
          const s = row.original;
          const maxCycles = s.max_grant_cycles ?? s.grant_cycles_limit ?? 0;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`订阅详情 · ${s.plan_code}`}
                fields={[
                  ['订阅 ID', <RecordId key="id" label="订阅 ID" value={s.id} full />],
                  ['用户 ID', <RecordId key="uid" label="用户 ID" value={s.user_id} full />],
                  ['关联手机号', s.phone || s.user_phone || '—'],
                  ['套餐编码', s.plan_code],
                  ['当前状态', s.status],
                  ['生效时间', formatBeijingDateTime(s.started_at)],
                  ['到期时间', s.expires_at ? formatBeijingDateTime(s.expires_at) : '终身有效 (expires_at = NULL)'],
                  ['已发期数 / 上限', `${s.granted_cycles ?? 0} / ${maxCycles}`],
                  ['下期发放时间', s.next_grant_at ? formatBeijingDateTime(s.next_grant_at) : '无待发期次'],
                  ['来源订单号', s.source_order_no || s.order_id || '—'],
                ]}
              />
              {canWrite && s.status !== 'active' && (
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/subscriptions/${encodeURIComponent(s.id)}`, {
                      method: 'DELETE',
                    });
                    toast.success(t('common.actionSuccess'));
                    void subsQuery.refetch();
                  }}
                />
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, subsQuery, t],
  );

  const walletColumns = useMemo<ColumnDef<WalletRowDTO>[]>(
    () => [
      {
        id: 'user_id',
        header: '用户 ID / 手机号',
        size: 200,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <RecordId label="用户 ID" value={row.original.user_id} />
            {(row.original.phone || row.original.name) && (
              <div className="text-xs text-muted-foreground">
                {[row.original.name, row.original.phone].filter(Boolean).join(' · ')}
              </div>
            )}
          </div>
        ),
      },
      {
        id: 'balance_yuan',
        header: '钱包总额 (balance)',
        size: 155,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const w = row.original;
          const balance =
            w.balance_yuan !== undefined
              ? w.balance_yuan
              : toDecimal(w.available_yuan).add(toDecimal(w.frozen_yuan)).toString();
          return <span className="font-semibold text-foreground">{formatYuan(balance, { minDecimals: 2, maxDecimals: 6 })}</span>;
        },
      },
      {
        id: 'frozen_yuan',
        header: '预冻结额 (frozen)',
        size: 150,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const frz = toDecimal(row.original.frozen_yuan);
          return (
            <span className={frz.gt(0) ? 'font-medium text-warning' : 'text-muted-foreground'}>
              {formatYuan(frz, { minDecimals: 2, maxDecimals: 6 })}
            </span>
          );
        },
      },
      {
        id: 'available_yuan',
        header: '可用余额 (available)',
        size: 165,
        meta: { align: 'right' },
        cell: ({ row }) => (
          <span className="font-semibold text-success">
            {formatYuan(row.original.available_yuan, { minDecimals: 2, maxDecimals: 6 })}
          </span>
        ),
      },
      {
        id: 'ledger_seq',
        header: '链式序号 (seq)',
        size: 120,
        meta: { align: 'right' },
        cell: ({ row }) => (
          <Badge tone="outline" className="font-mono">
            #{row.original.ledger_seq ?? row.original.seq ?? 0}
          </Badge>
        ),
      },
      {
        id: 'updated_at',
        header: '最近变动时间',
        size: 170,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatBeijingDateTime(row.original.updated_at)}
          </span>
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 185,
        enableHiding: false,
        cell: ({ row }) => {
          const w = row.original;
          const balance =
            w.balance_yuan !== undefined
              ? w.balance_yuan
              : toDecimal(w.available_yuan).add(toDecimal(w.frozen_yuan)).toString();
          return (
            <div className="flex flex-wrap items-center justify-center gap-1.5">
              <RecordDetails
                title={`钱包账本快照 · ${w.phone || w.user_id}`}
                fields={[
                  ['用户 ID', <RecordId key="u" label="用户 ID" value={w.user_id} full />],
                  ['手机号', w.phone || '—'],
                  ['钱包总余额 (balance)', formatYuan(balance, { minDecimals: 2, maxDecimals: 6 })],
                  ['预冻结资金 (frozen)', formatYuan(w.frozen_yuan, { minDecimals: 2, maxDecimals: 6 })],
                  ['实时可用额 (available)', formatYuan(w.available_yuan, { minDecimals: 2, maxDecimals: 6 })],
                  ['账本最新序号 (ledger_seq)', `#${w.ledger_seq ?? w.seq ?? 0}`],
                  ['累计入账总额', w.total_recharged_yuan ? formatYuan(w.total_recharged_yuan) : '—'],
                  ['累计消费总额', w.total_consumed_yuan ? formatYuan(w.total_consumed_yuan) : '—'],
                  ['更新时间', formatBeijingDateTime(w.updated_at)],
                ]}
              />
              {canWrite && (
                <Button
                  id={`adjust-wallet-${w.user_id}`}
                  variant="link"
                  size="link"
                  onClick={() =>
                    setAdjustTarget({
                      userId: w.user_id,
                      label: w.phone ? `${w.phone} (${w.user_id})` : w.user_id,
                      deltaYuan: '10.00',
                      remark: '运营后台人工赠款/调额',
                    })
                  }
                >
                  <Coins />
                  赠款/调额
                </Button>
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, t],
  );

  const tabSwitcher = (
    <Tabs
      value={viewTab}
      onValueChange={(next) => updateSearch({ ...search, view: next === 'wallets' ? 'wallets' : 'subscriptions' })}
    >
      <TabsList variant="pill">
        <TabsTrigger value="subscriptions">
          <Crown className="size-3.5" />
          活跃订阅列表
        </TabsTrigger>
        <TabsTrigger value="wallets">
          <Wallet className="size-3.5" />
          用户钱包列表
        </TabsTrigger>
      </TabsList>
    </Tabs>
  );

  return (
    <div className="grid gap-4">
      {viewTab === 'subscriptions' ? (
        <DataTable
          title={t('menu.billingSubscriptions')}
          description="查看全平台会员生效与历史订阅周期，或切换至「用户钱包列表」核查单钱包 balance / frozen / available 与人工调额。"
          topSlot={tabSwitcher}
          data={subsQuery.data?.items ?? []}
          rowKey="id"
          columns={subColumns}
          urlPrefix="subs"
          remotePage={{
            total: subsQuery.data?.total ?? 0,
            exportRows: () =>
              fetchAllAdminPages<SubscriptionRowDTO>('/admin/api/v1/subscriptions', {
                user_id: search.subs_user_id,
                status: search.subs_status,
              }),
          }}
          loading={subsQuery.isLoading}
          error={subsQuery.error instanceof Error ? subsQuery.error.message : null}
          onRefresh={() => void subsQuery.refetch()}
          exportFileName="halo_subscriptions"
          canSelect={(s) => s.status !== 'active'}
          filters={[
            { name: 'user_id', label: '用户 ID / 手机号', placeholder: '输入 UUIDv7 或手机号…' },
            {
              name: 'status',
              label: '订阅状态',
              options: [
                { value: 'active', label: '生效中 (active)' },
                { value: 'expired', label: '已过期 (expired)' },
                { value: 'superseded', label: '已升级折算 (superseded)' },
              ],
            },
          ]}
          bulkActions={
            canWrite
              ? (selected, clear) => (
                  <DeleteButton
                    batch
                    onDelete={async () => {
                      for (const item of selected) {
                        await adminRequest(`/admin/api/v1/subscriptions/${encodeURIComponent(item.id)}`, {
                          method: 'DELETE',
                        });
                      }
                      clear();
                      toast.success(t('common.actionSuccess'));
                      void subsQuery.refetch();
                    }}
                  />
                )
              : undefined
          }
        />
      ) : (
        <DataTable
          title="用户钱包列表"
          description="单钱包十进制人民币账本（不变量 balance >= frozen >= 0，available = balance - frozen 实时派生，支持人工赠款与调额）。"
          topSlot={tabSwitcher}
          data={walletsQuery.data?.items ?? []}
          rowKey="user_id"
          columns={walletColumns}
          urlPrefix="wallets"
          remotePage={{
            total: walletsQuery.data?.total ?? 0,
            exportRows: () =>
              fetchAllAdminPages<WalletRowDTO>('/admin/api/v1/wallets', {
                keyword: search.wallets_keyword,
                user_id: search.wallets_keyword,
              }),
          }}
          loading={walletsQuery.isLoading}
          error={walletsQuery.error instanceof Error ? walletsQuery.error.message : null}
          onRefresh={() => void walletsQuery.refetch()}
          exportFileName="halo_user_wallets"
          filters={[{ name: 'keyword', label: '用户检索', placeholder: '输入用户 UUIDv7 或手机号…' }]}
        />
      )}

      {adjustTarget && (
        <FormDialog
          title="人工赠款 / 钱包调额"
          triggerId={`adjust-wallet-${adjustTarget.userId}`}
          busy={adjustMutation.isPending}
          onClose={() => setAdjustTarget(null)}
          onSubmit={(e) => {
            e.preventDefault();
            const d = toDecimal(adjustTarget.deltaYuan);
            if (d.isZero()) {
              toast.error('变动金额不能为 0');
              return;
            }
            if (!adjustTarget.remark.trim()) {
              toast.error('请填写审计备注原因');
              return;
            }
            adjustMutation.mutate({
              userId: adjustTarget.userId,
              amount_yuan: d.toFixed(6).replace(/\.?0+$/, '') || '0',
              remark: adjustTarget.remark.trim(),
            });
          }}
        >
          <Field id="adj-user" label="目标用户">
            <Input id="adj-user" disabled value={adjustTarget.label} />
          </Field>
          <Field
            id="adj-delta"
            label="调额金额 (¥)"
            required
            hint="正数代表人工赠款入账，负数代表人工冲正扣减（不可扣穿当前可用余额 available）"
          >
            <Input
              id="adj-delta"
              placeholder="例如 50.00 或 -10.00"
              value={adjustTarget.deltaYuan}
              onChange={(e) => setAdjustTarget({ ...adjustTarget, deltaYuan: e.target.value })}
            />
          </Field>
          <Field id="adj-remark" label="账本流水审计备注" required>
            <Textarea
              id="adj-remark"
              rows={3}
              value={adjustTarget.remark}
              onChange={(e) => setAdjustTarget({ ...adjustTarget, remark: e.target.value })}
            />
          </Field>
        </FormDialog>
      )}
    </div>
  );
}
