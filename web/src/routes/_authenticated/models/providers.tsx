import { createFileRoute } from '@tanstack/react-router';
import { ProvidersPage } from '@/pages/models/ProvidersPage';

export const Route = createFileRoute('/_authenticated/models/providers')({
  component: ProvidersPage,
});
