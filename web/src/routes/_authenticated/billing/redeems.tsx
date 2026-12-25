import { createFileRoute } from '@tanstack/react-router';
import { RedeemsPage } from '@/pages/billing/RedeemsPage';

export const Route = createFileRoute('/_authenticated/billing/redeems')({
  component: RedeemsPage,
});
