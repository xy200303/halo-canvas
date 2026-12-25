import { createFileRoute, redirect } from '@tanstack/react-router';
import AdminLayout from '@/pages/admin/AdminLayout';
import { normalizeAppPathname } from '@/router/router';
import { adminSearch } from '@/router/search';
import { useAdminStore } from '@/stores/useAdminStore';

export const Route = createFileRoute('/_authenticated')({
  validateSearch: adminSearch,
  beforeLoad: ({ location }) => {
    if (!useAdminStore.getState().token) {
      const pathname = normalizeAppPathname(location.pathname);
      const target = pathname + (location.searchStr || '');
      throw redirect({
        to: '/login',
        search: target === '/' || target === '' ? {} : { redirect: target },
        replace: true,
      });
    }
  },
  component: AdminLayout,
});
