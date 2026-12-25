import { createFileRoute, redirect } from '@tanstack/react-router';
import { LoginPage } from '@/pages/login/LoginPage';
import { authSearch, signedInTarget } from '@/router/search';
import { useAdminStore } from '@/stores/useAdminStore';

export const Route = createFileRoute('/login')({
  validateSearch: authSearch,
  beforeLoad: ({ search }) => {
    if (useAdminStore.getState().token) {
      throw redirect({
        to: signedInTarget(search.redirect, '/dashboard'),
        replace: true,
      });
    }
  },
  component: LoginPage,
});
