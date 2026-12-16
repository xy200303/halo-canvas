import { App as AntdApp, ConfigProvider, Skeleton } from 'antd';
import enUS from 'antd/locale/en_US';
import zhCN from 'antd/locale/zh_CN';
import { type ReactNode, useEffect } from 'react';
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { AdminLayout } from './pages/AdminLayout';
import { BillingDomainPage } from './pages/BillingDomainPage';
import { ContentDomainPage } from './pages/ContentDomainPage';
import { DashboardPage } from './pages/DashboardPage';
import { LoginPage } from './pages/LoginPage';
import { ModelsDomainPage } from './pages/ModelsDomainPage';
import { SystemDomainPage } from './pages/SystemDomainPage';
import { useAdminStore } from './stores/useAdminStore';
import { buildAdminAntdTheme } from './theme/antdTheme';

function RequireAuth({ children }: { children: ReactNode }) {
  const location = useLocation();
  const ready = useAdminStore((s) => s.ready);
  const token = useAdminStore((s) => s.token);

  if (!ready) {
    return (
      <div style={{ padding: 48, minHeight: '100vh', background: 'var(--ant-color-bg-layout)' }}>
        <Skeleton active paragraph={{ rows: 8 }} />
      </div>
    );
  }
  if (!token) {
    const redirect = encodeURIComponent(`${location.pathname}${location.search}`);
    return <Navigate to={`/login?redirect=${redirect}`} replace />;
  }
  return <>{children}</>;
}

function PublicOnlyLogin() {
  const ready = useAdminStore((s) => s.ready);
  const token = useAdminStore((s) => s.token);
  if (!ready) {
    return (
      <div style={{ padding: 48, minHeight: '100vh', background: 'var(--ant-color-bg-layout)' }}>
        <Skeleton active paragraph={{ rows: 6 }} />
      </div>
    );
  }
  if (token) {
    return <Navigate to="/dashboard" replace />;
  }
  return <LoginPage />;
}

export function App() {
  const locale = useAdminStore((s) => s.locale);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const bootstrapAuth = useAdminStore((s) => s.bootstrapAuth);

  useEffect(() => {
    void bootstrapAuth();
  }, [bootstrapAuth]);

  useEffect(() => {
    const root = document.documentElement;
    root.dataset.theme = colorScheme;
    root.style.colorScheme = colorScheme;
    root.lang = locale;
    const metaTheme = document.getElementById('halo-theme-color');
    if (metaTheme) {
      metaTheme.setAttribute('content', colorScheme === 'dark' ? '#0D0F14' : '#F5F6F8');
    }
  }, [colorScheme, locale]);

  return (
    <ConfigProvider
      locale={locale === 'en-US' ? enUS : zhCN}
      theme={buildAdminAntdTheme(colorScheme)}
    >
      <AntdApp>
        <BrowserRouter basename={import.meta.env.BASE_URL.replace(/\/+$/, '') || '/'}>
          <Routes>
            <Route path="/login" element={<PublicOnlyLogin />} />
            <Route
              path="/"
              element={
                <RequireAuth>
                  <AdminLayout />
                </RequireAuth>
              }
            >
              <Route index element={<Navigate to="/dashboard" replace />} />
              <Route path="dashboard" element={<DashboardPage />} />
              <Route path="billing/*" element={<BillingDomainPage />} />
              <Route path="models/*" element={<ModelsDomainPage />} />
              <Route path="content/*" element={<ContentDomainPage />} />
              <Route path="system/*" element={<SystemDomainPage />} />
            </Route>
            <Route path="*" element={<Navigate to="/dashboard" replace />} />
          </Routes>
        </BrowserRouter>
      </AntdApp>
    </ConfigProvider>
  );
}
