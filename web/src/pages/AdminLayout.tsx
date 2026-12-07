import {
  AppstoreOutlined,
  DashboardOutlined,
  DollarOutlined,
  GlobalOutlined,
  LoginOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  RobotOutlined,
  SettingOutlined,
} from '@ant-design/icons';
import { ProLayout } from '@ant-design/pro-components';
import { Button, Form, Input, Modal, Space, Tag, message } from 'antd';
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { adminRequest } from '../api/client';
import { ADMIN_MENU_TREE } from '../router/adminMenus';
import { useAdminStore } from '../stores/useAdminStore';

const domainIcons: Record<string, ReactNode> = {
  '/dashboard': <DashboardOutlined />,
  '/billing': <DollarOutlined />,
  '/models': <RobotOutlined />,
  '/content': <AppstoreOutlined />,
  '/system': <SettingOutlined />,
};

export function AdminLayout() {
  const { t } = useTranslation();
  const location = useLocation();
  const navigate = useNavigate();
  const collapsed = useAdminStore((s) => s.sidebarCollapsed);
  const setCollapsed = useAdminStore((s) => s.setSidebarCollapsed);
  const toggleLocale = useAdminStore((s) => s.toggleLocale);
  const token = useAdminStore((s) => s.token);
  const username = useAdminStore((s) => s.username);
  const setAuth = useAdminStore((s) => s.setAuth);
  const clearAuth = useAdminStore((s) => s.clearAuth);

  const [loginOpen, setLoginOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [form] = Form.useForm<{ phone: string; password: string }>();

  const routes = ADMIN_MENU_TREE.map((item) => ({
    path: item.key,
    name: t(item.labelKey),
    icon: domainIcons[item.key],
    children: item.children?.map((child) => ({
      path: child.key,
      name: t(child.labelKey),
    })),
  }));

  const handleAdminLogin = async () => {
    const vals = await form.validateFields();
    setSubmitting(true);
    try {
      const res = await adminRequest<{ access_token: string; admin: { phone: string; name: string } }>(
        '/admin/api/v1/auth/login',
        { method: 'POST', body: { phone: vals.phone, password: vals.password } },
      );
      setAuth(res.access_token, `${res.admin.phone} (${res.admin.name})`);
      setLoginOpen(false);
      void message.success('已连接云端管理后端');
    } catch (err) {
      void message.error(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <ProLayout
        title={t('brand.title')}
        layout="side"
        siderWidth={220}
        collapsed={collapsed}
        onCollapse={setCollapsed}
        location={{ pathname: location.pathname }}
        route={{ path: '/', routes }}
        menuItemRender={(item, dom) => (
          <div
            onClick={() => {
              if (item.path) navigate(item.path);
            }}
          >
            {dom}
          </div>
        )}
        headerContentRender={() => (
          <Space>
            <Button
              type="text"
              icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
              onClick={() => setCollapsed(!collapsed)}
            />
            <Tag color="blue">{t('brand.envProd')}</Tag>
          </Space>
        )}
        actionsRender={() => [
          <Button key="lang" size="small" icon={<GlobalOutlined />} onClick={toggleLocale}>
            {t('brand.switchLang')}
          </Button>,
          token ? (
            <Space key="authed" size={6}>
              <Tag color="green">{username}</Tag>
              <Button size="small" icon={<LogoutOutlined />} onClick={clearAuth}>
                退出
              </Button>
            </Space>
          ) : (
            <Button key="login" size="small" type="primary" icon={<LoginOutlined />} onClick={() => setLoginOpen(true)}>
              管理员手机号登录
            </Button>
          ),
        ]}
      >
        <Outlet />
      </ProLayout>

      <Modal
        title="管理员登录（手机号全局主键）"
        open={loginOpen}
        onCancel={() => setLoginOpen(false)}
        onOk={() => void handleAdminLogin()}
        confirmLoading={submitting}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" initialValues={{ phone: '13800000000', password: 'Admin@2026' }}>
          <Form.Item name="phone" label="管理员手机号（ADMIN_PHONE）" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="password" label="登录密码（ADMIN_PASSWORD）" rules={[{ required: true }]}>
            <Input.Password />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
}
