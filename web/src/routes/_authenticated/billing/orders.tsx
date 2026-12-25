import { createFileRoute } from '@tanstack/react-router';
import { OrdersPage } from '@/pages/billing/OrdersPage';

export const Route = createFileRoute('/_authenticated/billing/orders')({
  component: OrdersPage,
});
