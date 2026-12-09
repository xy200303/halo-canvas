import {
  AccountBookOutlined,
  ApiOutlined,
  AppstoreOutlined,
  AuditOutlined,
  BookOutlined,
  CloudUploadOutlined,
  CrownOutlined,
  DashboardOutlined,
  DollarOutlined,
  FileTextOutlined,
  GiftOutlined,
  IdcardOutlined,
  KeyOutlined,
  LockOutlined,
  MonitorOutlined,
  NotificationOutlined,
  ReadOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  SlidersOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  WalletOutlined,
} from '@ant-design/icons';
import { Menu } from 'antd';
import type { MenuProps } from 'antd';
import { type ReactNode, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  type AdminIconKey,
  type AdminMenuItem,
  findBreadcrumbChain,
} from '../router/adminMenus';

const ADMIN_ICON_REGISTRY: Record<AdminIconKey, ReactNode> = {
  dashboard: <DashboardOutlined />,
  billing: <DollarOutlined />,
  crown: <CrownOutlined />,
  thunderbolt: <ThunderboltOutlined />,
  idcard: <IdcardOutlined />,
  wallet: <WalletOutlined />,
  gift: <GiftOutlined />,
  'account-book': <AccountBookOutlined />,
  models: <ApiOutlined />,
  appstore: <AppstoreOutlined />,
  key: <KeyOutlined />,
  monitor: <MonitorOutlined />,
  content: <ReadOutlined />,
  'file-text': <FileTextOutlined />,
  safety: <SafetyCertificateOutlined />,
  notification: <NotificationOutlined />,
  'cloud-upload': <CloudUploadOutlined />,
  system: <SettingOutlined />,
  team: <TeamOutlined />,
  lock: <LockOutlined />,
  book: <BookOutlined />,
  audit: <AuditOutlined />,
  sliders: <SlidersOutlined />,
};

function buildMenuTreeItems(
  nodes: readonly AdminMenuItem[],
  translate: (key: string) => string,
): NonNullable<MenuProps['items']> {
  return nodes.map((node) => {
    const icon = ADMIN_ICON_REGISTRY[node.icon];
    if (node.children && node.children.length > 0) {
      return {
        key: node.key,
        icon,
        label: translate(node.labelKey),
        children: buildMenuTreeItems(node.children, translate),
      };
    }
    return {
      key: node.key,
      icon,
      label: translate(node.labelKey),
    };
  });
}

export interface SidebarMenuTreeProps {
  nodes: readonly AdminMenuItem[];
  selectedPath: string;
  collapsed: boolean;
  onNavigate: (path: string) => void;
}

export function SidebarMenuTree({
  nodes,
  selectedPath,
  collapsed,
  onNavigate,
}: SidebarMenuTreeProps) {
  const { t } = useTranslation();

  const activeAncestors = useMemo(() => {
    const chain = findBreadcrumbChain(nodes, selectedPath);
    return chain.slice(0, -1).map((n) => n.key);
  }, [nodes, selectedPath]);

  const [openKeys, setOpenKeys] = useState<string[]>(activeAncestors);

  useEffect(() => {
    if (!collapsed && activeAncestors.length > 0) {
      setOpenKeys(activeAncestors);
    }
  }, [activeAncestors, collapsed]);

  const rootGroupKeys = useMemo(
    () => new Set(nodes.filter((n) => n.children && n.children.length > 0).map((n) => n.key)),
    [nodes],
  );

  const items = useMemo(() => buildMenuTreeItems(nodes, t), [nodes, t]);

  return (
    <Menu
      className="pm-sidebar-menu"
      mode="inline"
      theme="dark"
      inlineCollapsed={collapsed}
      selectedKeys={[selectedPath]}
      openKeys={collapsed ? [] : openKeys}
      onOpenChange={(nextKeys) => {
        const latestKey = nextKeys.find((k) => !openKeys.includes(k));
        if (latestKey && rootGroupKeys.has(latestKey)) {
          setOpenKeys([latestKey]);
        } else {
          setOpenKeys(nextKeys);
        }
      }}
      onClick={({ key }) => onNavigate(String(key))}
      items={items}
    />
  );
}
