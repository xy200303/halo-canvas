import { useMemo, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { Download, FileCheck2 } from 'lucide-react';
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
import { Textarea } from '@/components/ui/textarea';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { formatYuan } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

interface InvoiceRequestDTO {
  id: string;
  user_id: string;
  user_phone?: string;
  order_no: string;
  title_type: 'personal' | 'company' | string;
  title_name?: string;
  buyer_title?: string;
  tax_no?: string;
  buyer_tax_no?: string;
  email?: string;
  buyer_email?: string;
  amount_yuan: string;
  status: 'pending' | 'issued' | 'rejected' | string;
  invoice_no?: string;
  pdf_file_id?: string;
  download_url?: string;
  pdf_base64?: string;
  email_sent?: boolean;
  remark?: string;
  created_at: string;
  issued_at?: string;
}

const MAX_INVOICE_PDF_BYTES = 8 * 1024 * 1024;

function downloadBase64Pdf(base64Raw: string, fileName: string) {
  const cleaned = base64Raw.replace(/^data:application\/pdf;base64,/, '');
  const binary = window.atob(cleaned);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  const blob = new Blob([bytes], { type: 'application/pdf' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName.endsWith('.pdf') ? fileName : `${fileName}.pdf`;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

export function InvoicesPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const canWrite = useAdminStore((s) => s.hasPerm('billing:write'));
  const { page, pageSize } = tablePage(search, 'inv', 20, 100);

  const [issueModal, setIssueModal] = useState<{
    invoice: InvoiceRequestDTO;
    invoice_no: string;
    pdf_base64: string;
    pdf_name: string;
    remark: string;
  } | null>(null);

  const invoicesQuery = useQuery({
    queryKey: [
      'admin-billing-invoices',
      sessionKey,
      page,
      pageSize,
      search.inv_status ?? '',
      search.inv_order_no ?? '',
      search.inv_user_id ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/invoices', {
        query: {
          page,
          page_size: pageSize,
          status: search.inv_status,
          order_no: search.inv_order_no,
          user_id: search.inv_user_id,
        },
      });
      return normalizePage<InvoiceRequestDTO>(raw, page, pageSize);
    },
  });

  const issueMutation = useMutation({
    mutationFn: async (params: { id: string; invoice_no: string; pdf_base64: string; remark: string }) =>
      adminRequest(`/admin/api/v1/invoices/${encodeURIComponent(params.id)}/issue`, {
        method: 'POST',
        body: {
          invoice_no: params.invoice_no,
          pdf_base64: params.pdf_base64 || undefined,
          remark: params.remark,
        },
      }),
    onSuccess: () => {
      toast.success('电子发票已签发');
      setIssueModal(null);
      void queryClient.invalidateQueries({ queryKey: ['admin-billing-invoices'] });
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : t('common.actionFailed')),
  });

  const columns = useMemo<ColumnDef<InvoiceRequestDTO>[]>(
    () => [
      {
        id: 'id',
        header: '申请单号',
        size: 145,
        cell: ({ row }) => <RecordId label="申请 ID" value={row.original.id} />,
      },
      {
        id: 'order_no',
        header: '关联订单',
        size: 165,
        cell: ({ row }) => <RecordId label="订单号" value={row.original.order_no} />,
      },
      {
        id: 'buyer_title',
        header: '发票抬头 / 税号',
        size: 215,
        cell: ({ row }) => {
          const inv = row.original;
          const title = inv.title_name || inv.buyer_title || '—';
          const taxNo = inv.tax_no || inv.buyer_tax_no;
          return (
            <div className="space-y-0.5">
              <div className="flex items-center gap-1.5">
                <Badge tone={inv.title_type === 'company' ? 'blue' : 'default'}>
                  {inv.title_type === 'company' ? '企业' : '个人'}
                </Badge>
                <span className="font-medium">{title}</span>
              </div>
              {taxNo && <div className="font-mono text-xs text-muted-foreground">{taxNo}</div>}
            </div>
          );
        },
      },
      {
        id: 'amount_yuan',
        header: '开票金额',
        size: 130,
        meta: { align: 'right' },
        cell: ({ row }) => <span className="font-semibold">{formatYuan(row.original.amount_yuan)}</span>,
      },
      {
        id: 'status',
        header: t('common.status'),
        size: 120,
        cell: ({ row }) => (
          <Badge tone={row.original.status === 'issued' ? 'success' : 'warning'}>
            {row.original.status === 'issued' ? '已签发' : '待签发'}
          </Badge>
        ),
      },
      {
        id: 'created_at',
        header: '申请/签发时间',
        size: 170,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatBeijingDateTime(row.original.issued_at || row.original.created_at)}
          </span>
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 205,
        enableHiding: false,
        cell: ({ row }) => {
          const inv = row.original;
          const title = inv.title_name || inv.buyer_title || '—';
          const taxNo = inv.tax_no || inv.buyer_tax_no || '—';
          const email = inv.email || inv.buyer_email || '—';
          return (
            <div className="flex flex-wrap items-center justify-center gap-1">
              <RecordDetails
                title={`发票申请 · ${title}`}
                fields={[
                  ['申请 ID', <RecordId key="id" label="申请 ID" value={inv.id} full />],
                  ['用户 ID', <RecordId key="u" label="用户 ID" value={inv.user_id} full />],
                  ['关联订单号', <RecordId key="o" label="订单号" value={inv.order_no} full />],
                  ['抬头类型', inv.title_type],
                  ['发票抬头', title],
                  ['纳税人识别号', taxNo],
                  ['接收邮箱', email],
                  ['开票金额', formatYuan(inv.amount_yuan)],
                  ['电子发票号', inv.invoice_no || inv.pdf_file_id || '—'],
                  ['申请时间', formatBeijingDateTime(inv.created_at)],
                  ['签发时间', formatBeijingDateTime(inv.issued_at)],
                  ['备注', inv.remark || '—'],
                ]}
              />
              {canWrite && inv.status !== 'issued' && (
                <Button
                  id={`issue-inv-${inv.id}`}
                  variant="link"
                  size="link"
                  onClick={() =>
                    setIssueModal({
                      invoice: inv,
                      invoice_no: inv.invoice_no || '',
                      pdf_base64: '',
                      pdf_name: '',
                      remark: inv.remark || '',
                    })
                  }
                >
                  <FileCheck2 />
                  签发 PDF
                </Button>
              )}
              {inv.download_url ? (
                <a
                  href={inv.download_url}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 px-1 text-xs font-medium text-primary no-underline hover:underline"
                >
                  <Download className="size-3.5" />
                  下载 PDF
                </a>
              ) : inv.pdf_base64 ? (
                <Button
                  variant="link"
                  size="link"
                  onClick={() => downloadBase64Pdf(inv.pdf_base64!, `invoice_${inv.invoice_no || inv.id}.pdf`)}
                >
                  <Download />
                  下载 PDF
                </Button>
              ) : null}
              {canWrite && (
                <DeleteButton
                  onDelete={async () => {
                    await adminRequest(`/admin/api/v1/invoices/${encodeURIComponent(inv.id)}`, { method: 'DELETE' });
                    toast.success(t('common.actionSuccess'));
                    void invoicesQuery.refetch();
                  }}
                />
              )}
            </div>
          );
        },
      },
    ],
    [canWrite, invoicesQuery, t],
  );

  return (
    <>
      <DataTable
        title={t('menu.billingInvoices')}
        description="处理用户在线订单开票申请，支持上传税局电子发票 PDF 或由系统自动签发电子凭证。"
        data={invoicesQuery.data?.items ?? []}
        rowKey="id"
        columns={columns}
        urlPrefix="inv"
        remotePage={{
          total: invoicesQuery.data?.total ?? 0,
          exportRows: () =>
            fetchAllAdminPages<InvoiceRequestDTO>('/admin/api/v1/invoices', {
              status: search.inv_status,
              order_no: search.inv_order_no,
              user_id: search.inv_user_id,
            }),
        }}
        loading={invoicesQuery.isLoading}
        error={invoicesQuery.error instanceof Error ? invoicesQuery.error.message : null}
        onRefresh={() => void invoicesQuery.refetch()}
        exportFileName="halo_invoices"
        filters={[
          { name: 'order_no', label: '关联订单号', placeholder: '输入订单号…' },
          { name: 'user_id', label: '用户 ID', placeholder: '输入用户标识…' },
          {
            name: 'status',
            label: '开票状态',
            options: [
              { value: 'pending', label: '待签发 (pending)' },
              { value: 'issued', label: '已签发 (issued)' },
            ],
          },
        ]}
        bulkActions={
          canWrite
            ? (selected, clear) => (
                <DeleteButton
                  batch
                  onDelete={async () => {
                    for (const inv of selected) {
                      await adminRequest(`/admin/api/v1/invoices/${encodeURIComponent(inv.id)}`, { method: 'DELETE' });
                    }
                    clear();
                    toast.success(t('common.actionSuccess'));
                    void invoicesQuery.refetch();
                  }}
                />
              )
            : undefined
        }
      />

      {issueModal && (
        <FormDialog
          title={`签发电子发票 · ${issueModal.invoice.title_name || issueModal.invoice.buyer_title || issueModal.invoice.order_no}`}
          triggerId={`issue-inv-${issueModal.invoice.id}`}
          busy={issueMutation.isPending}
          submitLabel="确认签发"
          onClose={() => setIssueModal(null)}
          onSubmit={(e) => {
            e.preventDefault();
            issueMutation.mutate({
              id: issueModal.invoice.id,
              invoice_no: issueModal.invoice_no.trim(),
              pdf_base64: issueModal.pdf_base64,
              remark: issueModal.remark.trim(),
            });
          }}
        >
          <div className="rounded-xl border border-solid border-border bg-muted/35 p-3 text-xs leading-relaxed">
            <div>抬头：{issueModal.invoice.title_name || issueModal.invoice.buyer_title || '—'}</div>
            {(issueModal.invoice.tax_no || issueModal.invoice.buyer_tax_no) && (
              <div>税号：{issueModal.invoice.tax_no || issueModal.invoice.buyer_tax_no}</div>
            )}
            <div>开票金额：{formatYuan(issueModal.invoice.amount_yuan)}</div>
          </div>
          <Field id="inv-no" label="电子发票号码" hint="留空则由后端自动编号">
            <Input
              id="inv-no"
              placeholder="例如 26312000000012345678"
              value={issueModal.invoice_no}
              onChange={(e) => setIssueModal({ ...issueModal, invoice_no: e.target.value })}
            />
          </Field>
          <Field
            id="inv-pdf"
            label="上传电子发票 PDF (可选)"
            hint={issueModal.pdf_name ? `已选择：${issueModal.pdf_name}` : '未上传时由系统自动生成标准 PDF 电子凭证'}
          >
            <Input
              id="inv-pdf"
              type="file"
              accept="application/pdf"
              onChange={(e) => {
                const file = e.target.files?.[0];
                if (!file) return;
                if (file.size > MAX_INVOICE_PDF_BYTES) {
                  e.target.value = '';
                  toast.error('上传的 PDF 发票文件不能超过 8 MB');
                  return;
                }
                const reader = new FileReader();
                reader.onload = () => {
                  const res = typeof reader.result === 'string' ? reader.result : '';
                  const b64 = res.includes(',') ? res.split(',')[1] : res;
                  setIssueModal((prev) => (prev ? { ...prev, pdf_base64: b64, pdf_name: file.name } : prev));
                };
                reader.readAsDataURL(file);
              }}
            />
          </Field>
          <Field id="inv-remark" label="备注说明">
            <Textarea
              id="inv-remark"
              rows={2}
              value={issueModal.remark}
              onChange={(e) => setIssueModal({ ...issueModal, remark: e.target.value })}
            />
          </Field>
        </FormDialog>
      )}
    </>
  );
}
