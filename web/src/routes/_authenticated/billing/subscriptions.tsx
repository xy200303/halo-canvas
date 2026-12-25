import { createFileRoute } from '@tanstack/react-router';
import { SubscriptionsWalletsPage } from '@/pages/billing/SubscriptionsWalletsPage';

export const Route = createFileRoute('/_authenticated/billing/subscriptions')({
  component: SubscriptionsWalletsPage,
});
