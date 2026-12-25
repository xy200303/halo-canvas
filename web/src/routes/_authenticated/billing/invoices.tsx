import { createFileRoute } from '@tanstack/react-router';
import { InvoicesPage } from '@/pages/billing/InvoicesPage';

export const Route = createFileRoute('/_authenticated/billing/invoices')({
  component: InvoicesPage,
});
