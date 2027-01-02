import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { CheckCircle2, LoaderCircle, RefreshCw, Scale, ShieldAlert, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { adminRequest, fetchAllAdminPages, normalizePage } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { tablePage } from '@/components/admin/tablePage';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { formatSignedYuan, formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

interface LedgerEntryDTO {
  id?: string | number;
  seq?: number;
  user_id: string;
  operation_key?: string;
  idempotency_key?: string;
  tx_type?: string;
  kind?: string;
  balance_before_yuan?: string;
  delta_yuan?: string;
  amount_yuan?: string;
  balance_after_yuan: string;
  ref_id?: string;
  order_no?: string;
  hold_id?: string;
  remark?: string;
  created_at: string;
}

interface ReconcileIssueDTO {
  user_id?: string;
  wallet_id?: string;
  kind?: string;
  code?: string;
  type?: string;
  message?: string;
  detail?: string;
  expected?: string;
  observed?: string;
  actual?: string;
}

interface ReconcileReportDTO {
  checked_wallets: number;
  ok_wallets: number;
  issue_count: number;
  issues?: ReconcileIssueDTO[];
  checked_at?: string;
}

export function LedgerPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const { page, pageSize } = tablePage(search, 'ledger', 20, 100);
  const [reconcileOpen, setReconcileOpen] = useState(false);

  const ledgerQuery = useQuery({
    queryKey: [
      'admin-billing-ledger',
      sessionKey,
      page,
      pageSize,
      search.ledger_user_id ?? '',
      search.ledger_tx_type ?? '',
      search.ledger_order_no ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/ledger', {
        query: {
          page,
          page_size: pageSize,
          user_id: search.ledger_user_id,
          tx_type: search.ledger_tx_type,
          kind: search.ledger_tx_type,
          order_no: search.ledger_order_no,
          ref_id: search.ledger_order_no,
        },
      });
      const res = normalizePage<LedgerEntryDTO>(raw, page, pageSize);
      const items = res.items.map((item, index) => ({
        ...item,
        _rowKey: String(item.id ?? `${item.user_id}-${item.seq ?? index}-${item.created_at}`),
      }));
      return { ...res, items };
    },
  });

  const reconcileQuery = useQuery({
    queryKey: ['admin-billing-reconcile', sessionKey],
    enabled: reconcileOpen,
    queryFn: () => adminRequest<ReconcileReportDTO>('/admin/api/v1/billing/reconcile'),
  });

  type RowType = LedgerEntryDTO & { _rowKey: string };

  const columns = useMemo<ColumnDef<RowType>[]>(
    () => [
      {
        id: 'seq',
        header: '序号 (seq)',
        size: 105,
        cell: ({ row }) => (
          <Badge tone="outline" className="font-mono">
            #{row.original.seq ?? row.original.id ?? '—'}
          </Badge>
        ),
      },
      {
        id: 'user_id',
        header: '钱包用户 ID',
        size: 165,
        cell: ({ row }) => <RecordId label="用户 ID" value={row.original.user_id} />,
      },
      {
        id: 'operation_key',
        header: '幂等操作键 (operation_key)',
        size: 185,
        cell: ({ row }) => (
          <RecordId label="幂等键" value={row.original.operation_key || row.original.idempotency_key} />
        ),
      },
      {
        id: 'tx_type',
        header: '流水类型',
        size: 130,
        cell: ({ row }) => {
          const kind = row.original.tx_type || row.original.kind || '—';
          const tone =
            kind.includes('grant') || kind.includes('topup') || kind.includes('recharge')
              ? 'green'
              : kind.includes('refund') || kind.includes('release')
                ? 'cyan'
                : kind.includes('settle') || kind.includes('consume')
                  ? 'purple'
                  : 'blue';
          return <Badge tone={tone}>{kind}</Badge>;
        },
      },
      {
        id: 'balance_before_yuan',
        header: '变动前余额',
        size: 140,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const delta = toDecimal(row.original.delta_yuan ?? row.original.amount_yuan);
          const before =
            row.original.balance_before_yuan !== undefined
              ? row.original.balance_before_yuan
              : toDecimal(row.original.balance_after_yuan).sub(delta).toString();
          return (
            <span className="text-muted-foreground">
              {formatYuan(before, { minDecimals: 2, maxDecimals: 6 })}
            </span>
          );
        },
      },
      {
        id: 'delta_yuan',
        header: '变动金额 (delta)',
        size: 145,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const rawDelta = row.original.delta_yuan ?? row.original.amount_yuan ?? '0';
          const d = toDecimal(rawDelta);
          return (
            <span
              className={
                d.isNegative()
                  ? 'font-semibold text-destructive'
                  : 'font-semibold text-success'
              }
            >
              {formatSignedYuan(rawDelta, 6)}
            </span>
          );
        },
      },
      {
        id: 'balance_after_yuan',
        header: '变动后余额',
        size: 145,
        meta: { align: 'right' },
        cell: ({ row }) => (
          <span className="font-semibold text-foreground">
            {formatYuan(row.original.balance_after_yuan, { minDecimals: 2, maxDecimals: 6 })}
          </span>
        ),
      },
      {
        id: 'ref_id',
        header: '关联单号 (ref_id)',
        size: 165,
        cell: ({ row }) => (
          <RecordId label="关联单号" value={row.original.ref_id || row.original.order_no || row.original.hold_id} />
        ),
      },
      {
        id: 'created_at',
        header: '入账时间',
        size: 165,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatBeijingDateTime(row.original.created_at)}
          </span>
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 95,
        enableHiding: false,
        cell: ({ row }) => {
          const item = row.original;
          const rawDelta = item.delta_yuan ?? item.amount_yuan ?? '0';
          const before =
            item.balance_before_yuan !== undefined
              ? item.balance_before_yuan
              : toDecimal(item.balance_after_yuan).sub(toDecimal(rawDelta)).toString();
          return (
            <RecordDetails
              title={`账本流水 #${item.seq ?? item.id ?? ''}`}
              fields={[
                ['钱包内序号 (seq)', `#${item.seq ?? item.id ?? '—'}`],
                ['用户 ID', <RecordId key="u" label="用户 ID" value={item.user_id} full />],
                ['幂等操作键', <RecordId key="op" label="幂等键" value={item.operation_key || item.idempotency_key} full />],
                ['流水类型', item.tx_type || item.kind || '—'],
                ['变动前余额 (balance_before)', formatYuan(before, { minDecimals: 2, maxDecimals: 6 })],
                ['变动净额 (delta)', formatSignedYuan(rawDelta, 6)],
                ['变动后余额 (balance_after)', formatYuan(item.balance_after_yuan, { minDecimals: 2, maxDecimals: 6 })],
                ['关联业务单号', <RecordId key="r" label="关联单号" value={item.ref_id || item.order_no || item.hold_id} full />],
                ['审计备注', item.remark || '—'],
                ['入账时间 (北京时间)', formatBeijingDateTime(item.created_at)],
              ]}
            />
          );
        },
      },
    ],
    [t],
  );

  const report = reconcileQuery.data;
  const issues = report?.issues ?? [];

  return (
    <>
      <DataTable
        title={t('menu.billingLedger')}
        description="仅追加链式不可变钱包流水（严格满足钱包内 seq 连续递增且 balance_before + delta = balance_after）。"
        data={ledgerQuery.data?.items ?? []}
        rowKey="_rowKey"
        columns={columns}
        urlPrefix="ledger"
        remotePage={{
          total: ledgerQuery.data?.total ?? 0,
          exportRows: async () => {
            const list = await fetchAllAdminPages<LedgerEntryDTO>('/admin/api/v1/ledger', {
              user_id: search.ledger_user_id,
              tx_type: search.ledger_tx_type,
              kind: search.ledger_tx_type,
              order_no: search.ledger_order_no,
              ref_id: search.ledger_order_no,
            });
            return list.map((item, index) => ({
              ...item,
              _rowKey: String(item.id ?? `${item.user_id}-${item.seq ?? index}-${item.created_at}`),
            }));
          },
        }}
        loading={ledgerQuery.isLoading}
        error={ledgerQuery.error instanceof Error ? ledgerQuery.error.message : null}
        onRefresh={() => void ledgerQuery.refetch()}
        exportFileName="halo_wallet_ledger"
        filters={[
          { name: 'user_id', label: '用户 ID', placeholder: '输入用户 UUIDv7…' },
          {
            name: 'tx_type',
            label: '流水类型',
            options: [
              { value: 'grant', label: '套餐/活动赠额 (grant)' },
              { value: 'topup', label: '在线充值入账 (topup)' },
              { value: 'consume', label: '算力实扣消费 (consume)' },
              { value: 'refund', label: '退款退回 (refund)' },
              { value: 'reversal', label: '账务冲正扣减 (reversal)' },
            ],
          },
          { name: 'order_no', label: '关联单号 / Hold ID', placeholder: '输入订单号或预冻单号…' },
        ]}
        actions={
          <Button
            variant="outline"
            onClick={() => {
              setReconcileOpen(true);
              if (reconcileOpen) void reconcileQuery.refetch();
            }}
          >
            <Scale />
            账本对账
          </Button>
        }
      />

      <Dialog open={reconcileOpen} onOpenChange={setReconcileOpen}>
        <DialogContent className="flex max-h-[88dvh] w-[min(48rem,94vw)] flex-col gap-0 overflow-clip p-0">
            <div className="flex shrink-0 items-center justify-between gap-3 border-0 border-b border-solid border-border/70 px-6 py-4">
              <DialogTitle className="flex items-center gap-2">
                <Scale className="size-5 text-primary" />
                全量钱包链式账本对账报告
              </DialogTitle>
              <div className="flex items-center gap-1">
                <Button
                  variant="ghost"
                  size="icon"
                  className="pointer-fine:size-8"
                  disabled={reconcileQuery.isFetching}
                  onClick={() => void reconcileQuery.refetch()}
                  aria-label={t('common.refresh')}
                >
                  <RefreshCw className={reconcileQuery.isFetching ? 'motion-safe:animate-spin' : ''} />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  className="pointer-fine:size-8"
                  onClick={() => setReconcileOpen(false)}
                  aria-label={t('common.close')}
                >
                  <X />
                </Button>
              </div>
            </div>

            <div className="grid min-h-0 flex-1 gap-4 overflow-y-auto px-6 py-5">
              {reconcileQuery.isLoading ? (
                <div className="flex items-center justify-center gap-2 py-12 text-sm text-muted-foreground">
                  <LoaderCircle className="size-5 text-primary motion-safe:animate-spin" />
                  正在逐户复算链式账本与预冻结单余额…
                </div>
              ) : reconcileQuery.error ? (
                <div className="rounded-xl bg-destructive/10 p-4 text-sm text-destructive">
                  {reconcileQuery.error instanceof Error ? reconcileQuery.error.message : t('common.loadFailed')}
                </div>
              ) : (
                <>
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                    <div className="rounded-xl border border-solid border-border bg-muted/35 p-3.5">
                      <div className="text-xs text-muted-foreground">已核验钱包数 (checked_wallets)</div>
                      <div className="mt-1 text-2xl font-bold tabular-nums">{report?.checked_wallets ?? 0}</div>
                    </div>
                    <div className="rounded-xl border border-solid border-success/22 bg-success/8 p-3.5">
                      <div className="text-xs text-success">一致性通过钱包 (ok_wallets)</div>
                      <div className="mt-1 text-2xl font-bold text-success tabular-nums">
                        {report?.ok_wallets ?? 0}
                      </div>
                    </div>
                    <div
                      className={
                        (report?.issue_count ?? 0) > 0
                          ? 'rounded-xl border border-solid border-destructive/25 bg-destructive/8 p-3.5'
                          : 'rounded-xl border border-solid border-border bg-muted/35 p-3.5'
                      }
                    >
                      <div className="text-xs text-muted-foreground">发现异常差异数 (issue_count)</div>
                      <div
                        className={`mt-1 text-2xl font-bold tabular-nums ${(report?.issue_count ?? 0) > 0 ? 'text-destructive' : 'text-foreground'}`}
                      >
                        {report?.issue_count ?? 0}
                      </div>
                    </div>
                  </div>

                  {(report?.issue_count ?? 0) === 0 && issues.length === 0 ? (
                    <div className="flex items-center gap-3 rounded-xl border border-solid border-success/22 bg-success/8 p-4 text-sm text-success">
                      <CheckCircle2 className="size-5 shrink-0" />
                      <div>
                        <div className="font-semibold">全量钱包链式流水与预冻结余额 100% 一致</div>
                        <div className="mt-0.5 text-xs text-muted-foreground">
                          所有钱包均满足 seq 连续递增、balance_before + amount = balance_after 且活跃 Hold 冻结总额与 wallet.frozen 完全吻合。
                        </div>
                      </div>
                    </div>
                  ) : (
                    <div className="overflow-hidden rounded-xl border border-solid border-destructive/25">
                      <Table aria-label="对账异常列表">
                        <TableHeader>
                          <TableRow>
                            <TableHead>钱包 / 用户</TableHead>
                            <TableHead>差异编码</TableHead>
                            <TableHead>核查详情</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {issues.map((iss, idx) => (
                            <TableRow key={`${iss.user_id || iss.wallet_id || idx}`}>
                              <TableCell>
                                <RecordId label="钱包" value={iss.user_id || iss.wallet_id || '—'} />
                              </TableCell>
                              <TableCell>
                                <Badge tone="red">
                                  <ShieldAlert className="size-3" />
                                  {iss.kind || iss.code || iss.type || 'MISMATCH'}
                                </Badge>
                              </TableCell>
                              <TableCell className="text-xs">
                                {iss.message || iss.detail || JSON.stringify(iss)}
                              </TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </div>
                  )}
                </>
              )}
            </div>
          </DialogContent>
        </Dialog>
    </>
  );
}
