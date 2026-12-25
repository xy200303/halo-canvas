import { createFileRoute } from '@tanstack/react-router';
import { LedgerPage } from '@/pages/billing/LedgerPage';

export const Route = createFileRoute('/_authenticated/billing/ledger')({
  component: LedgerPage,
});
