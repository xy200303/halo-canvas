import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { ColumnDef } from '@tanstack/react-table';
import { useTranslation } from 'react-i18next';
import { adminRequest, fetchAllAdminPages, normalizePage } from '@/api/client';
import { DataTable } from '@/components/admin/data-table/DataTable';
import { RecordDetails, RecordId } from '@/components/admin/data-table/RecordDetails';
import { tablePage } from '@/components/admin/tablePage';
import { Badge } from '@/components/ui/badge';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { useAdminStore } from '@/stores/useAdminStore';

interface AuditLogDTO {
  id: string;
  operator_id?: string;
  operator_phone?: string;
  admin_id?: string;
  actor_id?: string;
  actor_phone?: string;
  actor?: string;
  action: string;
  target_type?: string;
  target_id?: string;
  ip?: string;
  ip_address?: string;
  request_id?: string;
  detail?: unknown;
  payload?: unknown;
  created_at: string;
}

export function AuditLogsPage() {
  const { t } = useTranslation();
  const { search } = useAdminSearch();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const { page, pageSize } = tablePage(search, 'audit', 20, 100);

  const auditQuery = useQuery({
    queryKey: [
      'admin-system-audit-logs',
      sessionKey,
      page,
      pageSize,
      search.audit_actor ?? '',
      search.audit_action ?? '',
      search.audit_target_type ?? '',
    ],
    queryFn: async () => {
      const raw = await adminRequest<unknown>('/admin/api/v1/audit-logs', {
        query: {
          page,
          page_size: pageSize,
          actor: search.audit_actor,
          actor_id: search.audit_actor,
          action: search.audit_action,
          target_type: search.audit_target_type,
        },
      });
      return normalizePage<AuditLogDTO>(raw, page, pageSize);
    },
  });

  const columns = useMemo<ColumnDef<AuditLogDTO>[]>(
    () => [
      {
        id: 'id',
        header: '审计流水 ID',
        size: 155,
        cell: ({ row }) => <RecordId label="审计 ID" value={row.original.id} />,
      },
      {
        id: 'actor',
        header: '操作管理员',
        size: 175,
        cell: ({ row }) => {
          const item = row.original;
          const opId = item.operator_id || item.actor_id || item.admin_id || item.actor;
          const opPhone = item.operator_phone || item.actor_phone;
          return (
            <div className="space-y-0.5">
              <RecordId label="操作人" value={opId || opPhone} />
              {opPhone && opId && opPhone !== opId && (
                <div className="font-mono text-xs text-muted-foreground">{opPhone}</div>
              )}
            </div>
          );
        },
      },
      {
        id: 'action',
        header: '操作动作码',
        size: 185,
        cell: ({ row }) => {
          const act = row.original.action || '';
          const tone =
            act.includes('delete') || act.includes('refund')
              ? 'red'
              : act.includes('adjust') || act.includes('role') || act.includes('perm')
                ? 'gold'
                : 'blue';
          return <Badge tone={tone}>{act}</Badge>;
        },
      },
      {
        id: 'target',
        header: '作用对象 / 标识',
        size: 200,
        cell: ({ row }) => (
          <div className="space-y-0.5 text-xs">
            {row.original.target_type && <Badge tone="outline">{row.original.target_type}</Badge>}
            {row.original.target_id && (
              <div>
                <RecordId label="目标 ID" value={row.original.target_id} />
              </div>
            )}
          </div>
        ),
      },
      {
        id: 'ip_address',
        header: '来源 IP',
        size: 135,
        cell: ({ row }) => <code className="text-xs">{row.original.ip || row.original.ip_address || '—'}</code>,
      },
      {
        id: 'created_at',
        header: '操作时间 (北京时间)',
        size: 175,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatBeijingDateTime(row.original.created_at)}
          </span>
        ),
      },
      {
        id: 'actions',
        header: t('common.actions'),
        size: 100,
        enableHiding: false,
        cell: ({ row }) => {
          const item = row.original;
          const bodyObj = item.detail ?? item.payload;
          return (
            <RecordDetails
              title={`审计记录 · ${item.action}`}
              fields={[
                ['审计 ID', <RecordId key="id" label="审计 ID" value={item.id} full />],
                ['请求追踪 X-Request-Id', <RecordId key="req" label="Request ID" value={item.request_id} full />],
                ['操作管理员', item.operator_phone || item.actor_phone || item.operator_id || item.actor_id || item.admin_id || item.actor || '—'],
                ['动作码', item.action],
                ['目标资源类型', item.target_type || '—'],
                ['目标资源 ID', <RecordId key="tid" label="目标 ID" value={item.target_id} full />],
                ['客户端 IP', item.ip || item.ip_address || '—'],
                ['发生时间 (北京时间)', formatBeijingDateTime(item.created_at)],
                [
                  '变更载荷 JSON',
                  <pre key="json" className="m-0 max-h-72 overflow-auto rounded-lg bg-muted p-2.5 font-mono text-xs">
                    {typeof bodyObj === 'string' ? bodyObj : JSON.stringify(bodyObj ?? {}, null, 2)}
                  </pre>,
                ],
              ]}
            />
          );
        },
      },
    ],
    [t],
  );

  return (
    <DataTable
      title={t('menu.systemAuditLogs')}
      description="不可篡改的管理台高敏写操作审计流水（覆盖调额、退款、改角色、Casbin 权限矩阵与模型改价）。"
      data={auditQuery.data?.items ?? []}
      rowKey="id"
      columns={columns}
      urlPrefix="audit"
      remotePage={{
        total: auditQuery.data?.total ?? 0,
        exportRows: () =>
          fetchAllAdminPages<AuditLogDTO>('/admin/api/v1/audit-logs', {
            actor: search.audit_actor,
            actor_id: search.audit_actor,
            action: search.audit_action,
            target_type: search.audit_target_type,
          }),
      }}
      loading={auditQuery.isLoading}
      error={auditQuery.error instanceof Error ? auditQuery.error.message : null}
      onRefresh={() => void auditQuery.refetch()}
      exportFileName="halo_audit_logs"
      filters={[
        { name: 'actor', label: '操作管理员', placeholder: '输入管理员 ID 或手机号…' },
        { name: 'action', label: '操作动作码', placeholder: '如 adjust / refund / role…' },
        { name: 'target_type', label: '资源类型', placeholder: '如 user / order / model…' },
      ]}
    />
  );
}
