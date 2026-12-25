import { lazy, Suspense, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Outlet, useLocation, useNavigate } from '@tanstack/react-router';
import { ShieldAlert } from 'lucide-react';
import { useAdminStore } from '@/stores/useAdminStore';
import { normalizeAppPathname } from '@/router/router';
import {
  ADMIN_MENU_TREE,
  filterAuthorizedMenuTree,
  findBreadcrumbChain,
  flattenAuthorizedLeafPaths,
} from '@/router/adminMenus';
import { Button, buttonVariants } from '@/components/ui/button';
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar';
import { AdminHeader } from './layout/AdminHeader';
import { PageTabs } from './layout/PageTabs';
import { AppSidebar } from './layout/AppSidebar';

const PersonalCenterModal = lazy(() =>
  import('@/components/common/PersonalCenterModal').then((m) => ({ default: m.PersonalCenterModal })),
);
const PreferencesModal = lazy(() =>
  import('@/components/common/PreferencesModal').then((m) => ({ default: m.PreferencesModal })),
);

export default function AdminLayout() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const pathname = normalizeAppPathname(location.pathname);
  const [panel, setPanel] = useState<'personal' | 'settings' | null>(null);
  const token = useAdminStore((s) => s.token);
  const role = useAdminStore((s) => s.role);
  const permissions = useAdminStore((s) => s.permissions);
  const clearAuth = useAdminStore((s) => s.clearAuth);

  const authorizedTree = useMemo(
    () => filterAuthorizedMenuTree(permissions, ADMIN_MENU_TREE, role),
    [permissions, role],
  );
  const authorizedLeafs = useMemo(
    () => flattenAuthorizedLeafPaths(authorizedTree),
    [authorizedTree],
  );
  const chain = useMemo(
    () => findBreadcrumbChain(authorizedTree, pathname),
    [authorizedTree, pathname],
  );
  const active = chain.at(-1);

  const redirectPath = useMemo(() => {
    if (!token) return null;
    if (pathname === '/' && authorizedLeafs.length > 0) {
      return authorizedLeafs[0];
    }
    if (!active && authorizedLeafs.length > 0) {
      return authorizedLeafs.find((leaf) => leaf.startsWith(pathname + '/')) ?? null;
    }
    return null;
  }, [active, authorizedLeafs, pathname, token]);

  useEffect(() => {
    if (!token) {
      void navigate({
        to: '/login',
        search: pathname === '/' ? {} : { redirect: pathname },
        replace: true,
      });
      return;
    }
    if (redirectPath && redirectPath !== pathname) {
      void navigate({ to: redirectPath, replace: true });
    }
  }, [navigate, pathname, redirectPath, token]);

  if (!token || redirectPath) {
    return (
      <div className="entry-state" role="status">
        {t('common.loading')}
      </div>
    );
  }

  if (authorizedLeafs.length === 0) {
    return (
      <main className="entry-state">
        <div className="flex max-w-md flex-col items-center gap-3 text-center">
          <ShieldAlert className="size-10 text-destructive" />
          <h1 className="m-0 text-xl font-semibold">{t('auth.forbiddenTitle')}</h1>
          <p className="m-0 text-sm text-muted-foreground">{t('auth.forbiddenDesc')}</p>
          <Button variant="outline" className="mt-2" onClick={clearAuth}>
            {t('common.logout')}
          </Button>
        </div>
      </main>
    );
  }

  if (!active) {
    return (
      <main className="entry-state">
        <div className="flex max-w-md flex-col items-center gap-3 text-center">
          <ShieldAlert className="size-9 text-muted-foreground" />
          <h1 className="m-0 text-xl font-semibold">{t('auth.forbiddenTitle')}</h1>
          <p className="m-0 text-sm text-muted-foreground">{t('auth.forbiddenDesc')}</p>
          <Link to={authorizedLeafs[0]} className={buttonVariants({ className: 'mt-2 no-underline' })}>
            {t('auth.backFirstAuthorized')}
          </Link>
        </div>
      </main>
    );
  }

  return (
    <SidebarProvider>
      <a href="#halo-admin-main-content" className="halo-skip-link">
        {t('common.skipToMain')}
      </a>
      <AppSidebar nodes={authorizedTree} home={authorizedLeafs[0]} />
      <SidebarInset>
        <AdminHeader
          chain={chain}
          onPersonal={() => setPanel('personal')}
          onSettings={() => setPanel('settings')}
        />
        <PageTabs active={active} nodes={authorizedTree} paths={authorizedLeafs} />
        <main
          id="halo-admin-main-content"
          tabIndex={-1}
          className="min-h-0 flex-1 overflow-auto overscroll-contain bg-sidebar p-3 outline-none md:p-5 xl:p-6"
        >
          <Suspense fallback={<div role="status" className="p-4 text-muted-foreground">{t('common.loading')}</div>}>
            <Outlet />
          </Suspense>
        </main>
      </SidebarInset>
      {panel && (
        <Suspense fallback={<span role="status">{t('common.loading')}</span>}>
          {panel === 'personal' && token && (
            <PersonalCenterModal
              token={token}
              onClose={() => setPanel(null)}
              onCredentialsChanged={() => {
                setPanel(null);
                void navigate({ to: '/login', replace: true });
              }}
            />
          )}
          {panel === 'settings' && <PreferencesModal onClose={() => setPanel(null)} />}
        </Suspense>
      )}
    </SidebarProvider>
  );
}
