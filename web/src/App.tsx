import { ConfigProvider } from 'antd';
import enUS from 'antd/locale/en_US';
import zhCN from 'antd/locale/zh_CN';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AdminLayout } from './pages/AdminLayout';
import { BillingDomainPage } from './pages/BillingDomainPage';
import { ContentDomainPage } from './pages/ContentDomainPage';
import { DashboardPage } from './pages/DashboardPage';
import { ModelsDomainPage } from './pages/ModelsDomainPage';
import { SystemDomainPage } from './pages/SystemDomainPage';
import { useAdminStore } from './stores/useAdminStore';

export function App() {
  const locale = useAdminStore((s) => s.locale);

  return (
    <ConfigProvider
      locale={locale === 'en-US' ? enUS : zhCN}
      theme={{
        cssVar: {},
        token: {
          colorPrimary: '#4F46E5',
          borderRadius: 8,
        },
      }}
    >
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<AdminLayout />}>
            <Route index element={<Navigate to="/dashboard" replace />} />
            <Route path="dashboard" element={<DashboardPage />} />
            <Route path="billing/*" element={<BillingDomainPage />} />
            <Route path="models/*" element={<ModelsDomainPage />} />
            <Route path="content/*" element={<ContentDomainPage />} />
            <Route path="system/*" element={<SystemDomainPage />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </ConfigProvider>
  );
}
