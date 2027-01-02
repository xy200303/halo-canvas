import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { RotateCcw } from 'lucide-react';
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
import { Textarea } from '@/components/ui/textarea';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

interface PaymentOrderDTO {
  order_no: string;
  user_id: string;
  user_phone?: string;
  phone?: string;
  order_type: string;
  target_id?: string;
  target_code?: string;
  target_name?: string;
  pay_channel: string;
  amount_yuan?: string;
  payable_yuan: string;
  discount_yuan?: string;
  status: string;
  channel_tx_id?: string;
  trade_no?: string;
  refund_reason?: string;
  created_at: string;
  paid_at?: string;
  refunded_at?: string;
}

export function OrdersPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('billing:write'));
  const { page, pageSize } = tablePage(search, 'orders', 20, 100);

  const [refundTarget, setRefundTarget] = useState<{
    orderNos: string[];
    reason: string;
    onDone?: () => void;
  } | null>(null);

  const ordersQuery = useQuery({
    queryKey: [
      'admin-billing-orders',
      sessionKey,
      page,
      pageSize,
      search.orders_order_no ?? '',
      search.orders_user_id ?? '',
      search.orders_status ?? '',
      search.orders_order_type ?? '',
      search.orders_pay_channel ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/orders', {
        query: {
          page,
          page_size: pageSize,
          order_no: search.orders_order_no,
          user_id: search.orders_user_id,
          status: search.orders_status,
          order_type: search.orders_order_type,
          pay_channel: search.orders_pay_channel,
        },
      });
      return normalizePage<PaymentOrderDTO>(raw, page, pageSize);
    },
  });

  const refundMutation = useMutation({
    mutationFn: async (params: { orderNos: string[]; reason: string }) => {
      for (const no of params.orderNos) {
        await adminRequest(`/admin/api/v1/orders/${encodeURIComponent(no)}/refund`, {
          method: 'POST',
          body: { reason: params.reason },
        });
      }
    },
    onSuccess: () => {
      toast.success('订单退款已执行');
      refundTarget?.onDone?.();
      setRefundTarget(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-orders'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-wallets'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-ledger'] });
      void queryClient.invalidateQueries({ queryKey: ['admin-dashboard-summary'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const columns = useMemo<ColumnDef<PaymentOrderDTO>[]>(
    () => [
      {
        id: 'order_no',
        header: '订单号',
        size: 185,
        cell: ({ row }) => <RecordId label="订单号" value={row.original.order_no} />,
      },
      {
        id: 'user_id',
        header: '用户',
        size: 165,
        cell: ({ row }) => (
          <div className="space-y-0.5">
            <RecordId label="用户 ID" value={row.original.user_id} />
            {(row.original.user_phone || row.original.phone) && (
              <div className="font-mono text-xs text-muted-foreground">
                {row.original.user_phone || row.original.phone}
              </div>
            )}
          </div>
        ),
      },
      {
        id: 'target',
        header: '商品类型 / 标的',
        size: 175,
        cell: ({ row }) => {
          const o = row.original;
          return (
            <div className="space-y-0.5">
              <Badge tone={o.order_type === 'plan' ? 'purple' : 'cyan'}>
                {o.order_type === 'plan' ? '会员套餐' : '算力充值'}
              </Badge>
              <div className="text-xs font-medium">{o.target_name || o.target_code || o.target_id || '—'}</div>
            </div>
          );
        },
      },
      {
        id: 'pay_channel',
        header: '支付渠道',
        size: 120,
        cell: ({ row }) => <Badge tone="outline">{row.original.pay_channel || '—'}</Badge>,
      },
      {
        id: 'payable_yuan',
        header: '实付金额',
        size: 145,
        meta: { align: 'right' },
        cell: ({ row }) => {
          const o = row.original;
          const disc = toDecimal(o.discount_yuan);
          return (
            <div className="space-y-0.5">
              <div className="font-semibold text-foreground">{formatYuan(o.payable_yuan)}</div>
              {disc.gt(0) && <div className="text-xs text-muted-foreground">折抵 -{formatYuan(disc)}</div>}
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
          const tone =
            st === 'paid' ? 'success' : st === 'refunded' ? 'warning' : st === 'pending' ? 'blue' : 'default';
          return <Badge tone={tone}>{st}</Badge>;
        },
      },
      {
        id: 'created_at',
        header: '创建时间 (北京时间)',
        size: 170,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatBeijingDateTime(row.original.paid_at || row.original.created_at)}
          </span>
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 185,
        enableHiding: false,
        cell: ({ row }) => {
          const o = row.original;
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`支付订单 · ${o.order_no}`}
                fields={[
                  ['订单号', <RecordId key="no" label="订单号" value={o.order_no} full />],
                  ['用户 ID', <RecordId key="u" label="用户 ID" value={o.user_id} full />],
                  ['商品类型', o.order_type],
                  ['目标编码', o.target_code || o.target_id || '—'],
                  ['支付通道', o.pay_channel || '—'],
                  ['渠道交易流水号', o.channel_tx_id || o.trade_no || '—'],
                  ['应付实收金额', formatYuan(o.payable_yuan)],
                  ['折抵差价', formatYuan(o.discount_yuan || '0')],
                  ['订单状态', o.status],
                  ['创建时间', formatBeijingDateTime(o.created_at)],
                  ['支付完成时间', formatBeijingDateTime(o.paid_at)],
                  ['退款时间', formatBeijingDateTime(o.refunded_at)],
                  ['退款原因', o.refund_reason || '—'],
                ]}
              />
              {canWrite && o.status === 'paid' && (
                <Button
                  id={`refund-order-${o.order_no}`}
                  variant="link"
                  size="link"
                  className="text-warning"
                  onClick={() =>
                    setRefundTarget({
                      orderNos: [o.order_no],
                      reason: '管理员后台审核退款',
                    })
                  }
                >
                  <RotateCcw />
                  退款
                </Button>
              )}
              {canWrite && o.status !== 'paid' && (
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/orders/${encodeURIComponent(o.order_no)}`, {
                      method: 'DELETE',
                    });
                    toast.success(t('common.actionSuccess'));
                    void ordersQuery.refetch();
                  }}
                />
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, ordersQuery, t],
  );

  return (
    <>
      <DataTable
        title={t('menu.billingOrders')}
        description="管理 ZPay / 支付宝 RSA2 / 微信支付 V3 在线收银台订单，支持已支付订单原路/账本冲正退款与未支付关闭订单清理。"
        data={ordersQuery.data?.items ?? []}
        rowKey="order_no"
        columns={columns}
        urlPrefix="orders"
        remotePage={{
          total: ordersQuery.data?.total ?? 0,
          exportRows: () =>
            fetchAllAdminPages<PaymentOrderDTO>('/admin/api/v1/orders', {
              order_no: search.orders_order_no,
              user_id: search.orders_user_id,
              status: search.orders_status,
              order_type: search.orders_order_type,
              pay_channel: search.orders_pay_channel,
            }),
        }}
        loading={ordersQuery.isLoading}
        error={ordersQuery.error instanceof Error ? ordersQuery.error.message : null}
        onRefresh={() => void ordersQuery.refetch()}
        exportFileName="halo_payment_orders"
        filters={[
          { name: 'order_no', label: '订单号', placeholder: '输入订单号…' },
          { name: 'user_id', label: '用户 ID / 手机号', placeholder: '输入用户标识…' },
          {
            name: 'status',
            label: '订单状态',
            options: [
              { value: 'paid', label: '已支付 (paid)' },
              { value: 'pending', label: '待支付 (pending)' },
              { value: 'refunded', label: '已退款 (refunded)' },
              { value: 'cancelled', label: '已取消 (cancelled)' },
            ],
          },
          {
            name: 'order_type',
            label: '订单类型',
            options: [
              { value: 'plan', label: '会员套餐 (plan)' },
              { value: 'credit_pack', label: '算力充值 (credit_pack)' },
            ],
          },
          {
            name: 'pay_channel',
            label: '支付渠道',
            options: [
              { value: 'alipay_qr', label: '支付宝扫码 (alipay_qr)' },
              { value: 'wechat_native', label: '微信支付 Native (wechat_native)' },
              { value: 'proration_zero', label: '差价零元折抵 (proration_zero)' },
            ],
          },
        ]}
        bulkActions={
          canWrite
            ? (selected, clear) => {
                const paidOrders = selected.filter((o) => o.status === 'paid');
                const deletableOrders = selected.filter((o) => o.status !== 'paid');
                return (
                  <div className="flex flex-wrap items-center gap-2">
                    {paidOrders.length > 0 && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() =>
                          setRefundTarget({
                            orderNos: paidOrders.map((o) => o.order_no),
                            reason: '管理员批量退款',
                            onDone: clear,
                          })
                        }
                      >
                        <RotateCcw />
                        批量退款 ({paidOrders.length})
                      </Button>
                    )}
                    {deletableOrders.length > 0 && (
                      <DeleteButton
                        batch
                        label={`删除非支付单 (${deletableOrders.length})`}
                        onDelete={async () => {
                          for (const o of deletableOrders) {
                            await adminRequest(`/admin/api/v1/orders/${encodeURIComponent(o.order_no)}`, {
                              method: 'DELETE',
                            });
                          }
                          clear();
                          toast.success(t('common.actionSuccess'));
                          void ordersQuery.refetch();
                        }}
                      />
                    )}
                  </div>
                );
              }
            : undefined
        }
      />

      {refundTarget && (
        <FormDialog
          title={`确认退款 (${refundTarget.orderNos.length} 笔订单)`}
          busy={refundMutation.isPending}
          submitLabel="确认执行退款"
          onClose={() => setRefundTarget(null)}
          onSubmit={(e) => {
            e.preventDefault();
            if (!refundTarget.reason.trim()) {
              toast.error('请填写退款原因');
              return;
            }
            refundMutation.mutate({
              orderNos: refundTarget.orderNos,
              reason: refundTarget.reason.trim(),
            });
          }}
        >
          <div className="rounded-xl border border-solid border-warning/22 bg-warning/10 p-3 text-xs leading-relaxed text-warning">
            待退订单号：{refundTarget.orderNos.join(', ')}
            。退款后将自动回退对应订单权益或钱包充值余额，并写入不可变退款账本流水。
          </div>
          <Field id="refund-reason" label="退款审计原因" required>
            <Textarea
              id="refund-reason"
              rows={3}
              value={refundTarget.reason}
              onChange={(e) => setRefundTarget({ ...refundTarget, reason: e.target.value })}
            />
          </Field>
        </FormDialog>
      )}
    </>
  );
}
