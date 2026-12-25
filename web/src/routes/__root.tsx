import { useEffect } from 'react';
import { createRootRoute, Outlet, useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { useAdminStore } from '@/stores/useAdminStore';

function RootNotFound() {
  const navigate = useNavigate();
  const token = useAdminStore((s) => s.token);
  useEffect(() => {
    void navigate({ to: token ? '/dashboard' : '/login', replace: true });
  }, [navigate, token]);
  return null;
}

function RootLoading() {
  const { t } = useTranslation();
  return (
    <div className="entry-state" role="status">
      {t('common.loading')}
    </div>
  );
}

export const Route = createRootRoute({
  component: Outlet,
  pendingComponent: RootLoading,
  notFoundComponent: RootNotFound,
});
