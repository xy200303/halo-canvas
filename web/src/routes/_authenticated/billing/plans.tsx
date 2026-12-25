import { createFileRoute } from '@tanstack/react-router';
import { PlansPage } from '@/pages/billing/PlansPage';

export const Route = createFileRoute('/_authenticated/billing/plans')({
  component: PlansPage,
});
