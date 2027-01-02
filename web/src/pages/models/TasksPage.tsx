import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Play, RotateCcw } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, fetchAllAdminPages, normalizePage, queryClient } from '@/api/client';
import { AiBrandIcon } from '@/components/AiBrandIcon';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { DeleteButton } from '@/components/admin/DeleteButton';
import { tablePage } from '@/components/admin/tablePage';
import { ConfirmModal } from '@/components/common/ConfirmModal';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import {
  type GenTaskDTO,
  MODALITY_TABS,
  formatTaskUsageSummary,
  normalizeModalityKey,
} from '@/shared/modelPresets';
import { formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

export function TasksPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('models:write'));
  const { page, pageSize } = tablePage(search, 'tasks', 20, 100);

  const [refundTask, setRefundTask] = useState<GenTaskDTO | null>(null);

  const tasksQuery = useQuery({
    queryKey: [
      'admin-models-tasks',
      sessionKey,
      page,
      pageSize,
      search.tasks_user_id ?? '',
      search.tasks_model_key ?? '',
      search.tasks_media_type ?? '',
      search.tasks_status ?? '',
      search.tasks_billing_state ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/tasks', {
        query: {
          page,
          page_size: pageSize,
          user_id: search.tasks_user_id,
          model_key: search.tasks_model_key,
          media_type: search.tasks_media_type,
          status: search.tasks_status,
          billing_state: search.tasks_billing_state,
        },
      });
      return normalizePage<GenTaskDTO>(raw, page, pageSize);
    },
  });

  const retryMutation = useMutation({
    mutationFn: (id: string) =>
      adminRequest(`/admin/api/v1/tasks/${encodeURIComponent(id)}/retry`, { method: 'POST' }),
    onSuccess: () => {
      toast.success('已重新提交异步轮询/重试');
      void queryClient.invalidateQueries({ queryKey: ['admin-models-tasks'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const refundMutation = useMutation({
    mutationFn: (id: string) =>
      adminRequest(`/admin/api/v1/tasks/${encodeURIComponent(id)}/refund`, { method: 'POST' }),
    onSuccess: () => {
      toast.success('调用账单已退费/解冻冲正');
      setRefundTask(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-models-tasks'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-wallets'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-ledger'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const columns = useMemo<ColumnDef<GenTaskDTO>[]>(
    () => [
      {
        id: 'id',
        header: '调用单号 / 用户',
        size: 185,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <RecordId label="任务 ID" value={row.original.id} />
            <div className="text-xs text-muted-foreground">
              用户 <RecordId label="用户 ID" value={row.original.user_id} />
            </div>
          </div>
        ),
      },
      {
        id: 'model',
        header: '调用模型 / 路由通道',
        size: 215,
        cell: ({ row }) => {
          const item = row.original;
          const mod = normalizeModalityKey(item.media_type);
          const tab = MODALITY_TABS.find((m) => m.key === mod);
          return (
            <div className="flex items-start gap-2">
              <AiBrandIcon brand={item.channel_name} modelOrName={item.model_key} protocol={item.protocol} size={18} />
              <div className="min-w-0 space-y-0.5">
                <div className="flex flex-wrap items-center gap-1">
                  <Badge tone={tab?.tagColor ?? 'blue'}>{tab?.shortLabel ?? mod}</Badge>
                  <span className="truncate font-semibold text-foreground">{item.model_key}</span>
                </div>
                <div className="truncate text-xs text-muted-foreground">
                  {item.channel_name || item.protocol || '官方网关路由'}
                </div>
              </div>
            </div>
          );
        },
      },
      {
        id: 'usage',
        header: '真实用量 (含缓存命中)',
        size: 200,
        cell: ({ row }) => {
          const item = row.original;
          return (
            <div className="space-y-0.5 text-xs tabular-nums">
              <div className="font-medium text-foreground">{formatTaskUsageSummary(item)}</div>
              {(item.cached_tokens ?? 0) > 0 && (
                <Badge tone="cyan">缓存命中 {(item.cached_tokens ?? 0).toLocaleString()} Tok</Badge>
              )}
            </div>
          );
        },
      },
      {
        id: 'billing_amounts',
        header: '预冻 / 实扣 / 成本',
        size: 205,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const item = row.original;
          const reserved = item.reserved_yuan ?? item.estimated_yuan ?? '0';
          const settled = item.settled_yuan ?? item.charged_yuan ?? '0';
          const cost = item.cost_yuan ?? item.upstream_cost_yuan ?? '0';
          return (
            <div className="space-y-0.5 text-xs tabular-nums">
              <div className="font-semibold text-foreground">
                实扣 {formatYuan(settled, { minDecimals: 2, maxDecimals: 6 })}
              </div>
              <div className="text-muted-foreground">
                预冻 {formatYuan(reserved, { minDecimals: 2, maxDecimals: 4 })} · 成本{' '}
                {formatYuan(cost, { minDecimals: 2, maxDecimals: 4 })}
              </div>
            </div>
          );
        },
      },
      {
        id: 'billing_state',
        header: '三阶段计费状态',
        size: 135,
        cell: ({ row }) => {
          const bs = row.original.billing_state || (row.original.status === 'succeeded' ? 'settled' : row.original.status);
          const tone =
            bs === 'settled'
              ? 'success'
              : bs === 'held' || bs === 'dispatched' || bs === 'settling'
                ? 'blue'
                : bs === 'pending_usage' || bs === 'pending_verify'
                  ? 'warning'
                  : bs === 'released_review'
                    ? 'cyan'
                    : 'default';
          return <Badge tone={tone}>{bs}</Badge>;
        },
      },
      {
        id: 'status',
        header: '执行状态 / 耗时',
        size: 145,
        cell: ({ row }) => {
          const st = row.original.status;
          const tone =
            st === 'succeeded'
              ? 'success'
              : st === 'failed'
                ? 'error'
                : st === 'running' || st === 'queued'
                  ? 'blue'
                  : 'warning';
          return (
            <div className="space-y-0.5 text-xs">
              <Badge tone={tone}>{st}</Badge>
              {row.original.latency_ms !== undefined && (
                <div className="text-muted-foreground tabular-nums">{row.original.latency_ms} ms</div>
              )}
            </div>
          );
        },
      },
      {
        id: 'created_at',
        header: '调用时间',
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
        size: 205,
        enableHiding: false,
        cell: ({ row }) => {
          const item = row.original;
          const reserved = item.reserved_yuan ?? item.estimated_yuan ?? '0';
          const settled = item.settled_yuan ?? item.charged_yuan ?? '0';
          const cost = item.cost_yuan ?? item.upstream_cost_yuan ?? '0';
          const profit = item.gross_profit_yuan ?? toDecimal(settled).sub(toDecimal(cost)).toString();
          const bs = item.billing_state || (item.status === 'succeeded' ? 'settled' : item.status);
          const canRefund =
            canWrite &&
            item.status !== 'refunded' &&
            !['cancelled', 'released_review', 'refunded'].includes(bs) &&
            (toDecimal(settled).gt(0) || ['dispatched', 'held', 'pending_usage', 'pending_verify'].includes(bs));

          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`调用明细 · ${item.model_key}`}
                fields={[
                  ['调用 ID', <RecordId key="id" label="调用 ID" value={item.id} full />],
                  ['预冻结单号 (hold_id)', <RecordId key="h" label="Hold ID" value={item.hold_id || item.idempotency_key} full />],
                  ['用户 ID', <RecordId key="u" label="用户 ID" value={item.user_id} full />],
                  ['模型标识 / 模态', `${item.model_key} (${item.media_type})`],
                  ['命中上游渠道', `${item.channel_name || '—'} (${item.protocol || '—'})`],
                  ['Token 明细', `Prompt ${item.prompt_tokens ?? 0} / Cached ${item.cached_tokens ?? 0} / Completion ${item.completion_tokens ?? 0}`],
                  ['预冻金额 (PreCharge)', formatYuan(reserved, { minDecimals: 2, maxDecimals: 6 })],
                  ['实扣金额 (Settled)', formatYuan(settled, { minDecimals: 2, maxDecimals: 6 })],
                  ['上游成本 / 毛利', `${formatYuan(cost, { minDecimals: 2, maxDecimals: 6 })} / 毛利 ${formatYuan(profit, { minDecimals: 2, maxDecimals: 6 })}`],
                  ['计费状态 / 执行状态', `${item.billing_state || '—'} / ${item.status}`],
                  ['耗时', item.latency_ms !== undefined ? `${item.latency_ms} ms` : '—'],
                  ['错误信息', item.error_message ? `${item.error_code || ''} ${item.error_message}` : '—'],
                  ['发起 / 完成时间', `${formatBeijingDateTime(item.created_at)} → ${formatBeijingDateTime(item.finished_at)}`],
                ]}
              >
                <div className="grid gap-3">
                  {(item.route_attempts?.length ?? 0) > 0 && (
                    <div>
                      <div className="mb-1.5 text-xs font-semibold text-foreground">网关多通道故障转移轨迹</div>
                      <div className="overflow-hidden rounded-lg border border-solid border-border">
                        <Table aria-label="故障转移轨迹">
                          <TableHeader>
                            <TableRow>
                              <TableHead>通道</TableHead>
                              <TableHead>结果</TableHead>
                              <TableHead className="text-right">耗时</TableHead>
                            </TableRow>
                          </TableHeader>
                          <TableBody>
                            {item.route_attempts!.map((att, idx) => (
                              <TableRow key={idx}>
                                <TableCell className="text-xs">{att.channel_name} ({att.protocol})</TableCell>
                                <TableCell>
                                  <Badge tone={att.status === 'succeeded' ? 'success' : 'error'}>{att.status}</Badge>
                                </TableCell>
                                <TableCell className="text-right text-xs tabular-nums">{att.latency_ms} ms</TableCell>
                              </TableRow>
                            ))}
                          </TableBody>
                        </Table>
                      </div>
                    </div>
                  )}
                  {item.request_payload && (
                    <div>
                      <div className="mb-1 text-xs font-semibold text-foreground">请求参数快照</div>
                      <pre className="m-0 max-h-44 overflow-auto rounded-lg bg-muted p-2.5 font-mono text-xs">
                        {JSON.stringify(item.request_payload, null, 2)}
                      </pre>
                    </div>
                  )}
                  {item.result_payload && (
                    <div>
                      <div className="mb-1 text-xs font-semibold text-foreground">响应凭据快照</div>
                      <pre className="m-0 max-h-44 overflow-auto rounded-lg bg-muted p-2.5 font-mono text-xs">
                        {JSON.stringify(item.result_payload, null, 2)}
                      </pre>
                    </div>
                  )}
                </div>
              </RecordDetails>

              {canWrite && item.call_mode === 'async' && item.status === 'failed' && (
                <Button
                  variant="link"
                  size="link"
                  disabled={retryMutation.isPending}
                  onClick={() => retryMutation.mutate(item.id)}
                >
                  <Play />
                  重试
                </Button>
              )}

              {canRefund && (
                <Button
                  variant="link"
                  size="link"
                  className="text-warning"
                  onClick={() => setRefundTask(item)}
                >
                  <RotateCcw />
                  退费
                </Button>
              )}

              {canWrite && (
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/tasks/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
                    toast.success(t('common.actionSuccess'));
                    void tasksQuery.refetch();
                  }}
                />
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, retryMutation, t, tasksQuery],
  );

  return (
    <>
      <DataTable
        title={t('menu.modelsTasks')}
        description="全模态网关三阶段计费日志（PreCharge 预冻结 → BeginDispatch 唯一发送 → Settle 持久化真实用量解冻实扣，缺失用量挂起待核实绝不乱扣）。"
        data={tasksQuery.data?.items ?? []}
        rowKey="id"
        columns={columns}
        urlPrefix="tasks"
        remotePage={{
          total: tasksQuery.data?.total ?? 0,
          exportRows: () =>
            fetchAllAdminPages<GenTaskDTO>('/admin/api/v1/tasks', {
              user_id: search.tasks_user_id,
              model_key: search.tasks_model_key,
              media_type: search.tasks_media_type,
              status: search.tasks_status,
              billing_state: search.tasks_billing_state,
            }),
        }}
        loading={tasksQuery.isLoading}
        error={tasksQuery.error instanceof Error ? tasksQuery.error.message : null}
        onRefresh={() => void tasksQuery.refetch()}
        exportFileName="halo_model_call_logs"
        filters={[
          { name: 'user_id', label: '用户 ID', placeholder: '输入用户 UUIDv7…' },
          { name: 'model_key', label: '模型标识', placeholder: '输入 model_key…' },
          {
            name: 'media_type',
            label: '生成模态',
            options: MODALITY_TABS.map((m) => ({ value: m.key, label: m.label })),
          },
          {
            name: 'status',
            label: '执行状态',
            options: [
              { value: 'queued', label: '排队中 (queued)' },
              { value: 'running', label: '运行中 (running)' },
              { value: 'succeeded', label: '成功 (succeeded)' },
              { value: 'failed', label: '失败 (failed)' },
              { value: 'refunded', label: '已退费 (refunded)' },
            ],
          },
          {
            name: 'billing_state',
            label: '计费状态',
            options: [
              { value: 'dispatched', label: '已派发预冻中 (dispatched)' },
              { value: 'settled', label: '已实扣结算 (settled)' },
              { value: 'pending_usage', label: '待核实用量 (pending_usage)' },
              { value: 'cancelled', label: '已取消解冻 (cancelled)' },
              { value: 'released_review', label: '合规拦截零扣费 (released_review)' },
              { value: 'refunded', label: '已冲正退回 (refunded)' },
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
                      await adminRequest(`/admin/api/v1/tasks/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void tasksQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      <ConfirmModal
        open={Boolean(refundTask)}
        loading={refundMutation.isPending}
        danger={false}
        title="确认退回本次调用扣费 / 释放预冻结？"
        description={
          refundTask
            ? `调用单 ${refundTask.id}（模型 ${refundTask.model_key}，实扣 ${formatYuan(refundTask.settled_yuan ?? refundTask.charged_yuan ?? '0')}）将原路冲正退回用户钱包。`
            : ''
        }
        confirmText="确认退费冲正"
        onCancel={() => setRefundTask(null)}
        onConfirm={() => {
          if (refundTask) refundMutation.mutate(refundTask.id);
        }}
      />
    </>
  );
}
