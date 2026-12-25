import { createFileRoute } from '@tanstack/react-router';
import { AuditLogsPage } from '@/pages/system/AuditLogsPage';

export const Route = createFileRoute('/_authenticated/system/audit-logs')({
  component: AuditLogsPage,
});
