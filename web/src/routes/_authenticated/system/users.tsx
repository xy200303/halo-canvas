import { createFileRoute } from '@tanstack/react-router';
import { UsersPage } from '@/pages/system/UsersPage';

export const Route = createFileRoute('/_authenticated/system/users')({
  component: UsersPage,
});
