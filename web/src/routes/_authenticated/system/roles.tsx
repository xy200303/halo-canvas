import { createFileRoute } from '@tanstack/react-router';
import { RolesPage } from '@/pages/system/RolesPage';

export const Route = createFileRoute('/_authenticated/system/roles')({
  component: RolesPage,
});
