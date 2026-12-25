import { createFileRoute } from '@tanstack/react-router';
import { PacksPage } from '@/pages/billing/PacksPage';

export const Route = createFileRoute('/_authenticated/billing/packs')({
  component: PacksPage,
});
