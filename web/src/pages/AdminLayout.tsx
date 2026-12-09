import {
  CloseOutlined,
  DownOutlined,
  FullscreenExitOutlined,
  FullscreenOutlined,
  GlobalOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  MoonOutlined,
  SunOutlined,
} from '@ant-design/icons';
import {
  Avatar,
  Breadcrumb,
  Button,
  Dropdown,
  Flex,
  Result,
  Tooltip,
} from 'antd';
import type { MenuProps } from 'antd';
import { type CSSProperties, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { HaloAdminLogo } from '../components/HaloAdminLogo';
import { SidebarMenuTree } from '../components/SidebarMenuTree';
import {
  filterAuthorizedMenuTree,
  findBreadcrumbChain,
  flattenAuthorizedLeafPaths,
} from '../router/adminMenus';
import { useAdminStore } from '../stores/useAdminStore';
import { useTagsViewStore } from '../stores/useTagsViewStore';
import { ADMIN_SIDEBAR_VARS } from '../theme/antdTheme';

export function AdminLayout() {
  const { t } = useTranslation();
  const location = useLocation();
  const navigate = useNavigate();

  const token = useAdminStore((s) => s.token);
  const name = useAdminStore((s) => s.name);
  const phone = useAdminStore((s) => s.phone);
  const permissions = useAdminStore((s) => s.permissions);
  const locale = useAdminStore((s) => s.locale);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const collapsed = useAdminStore((s) => s.sidebarCollapsed);

  const setLocale = useAdminStore((s) => s.setLocale);
  const toggleColorScheme = useAdminStore((s) => s.toggleColorScheme);
  const setSidebarCollapsed = useAdminStore((s) => s.setSidebarCollapsed);
  const clearAuth = useAdminStore((s) => s.clearAuth);

  const tags = useTagsViewStore((s) => s.tags);
  const visitTag = useTagsViewStore((s) => s.visitTag);
  const closeTag = useTagsViewStore((s) => s.closeTag);
  const closeOthers = useTagsViewStore((s) => s.closeOthers);
  const closeAll = useTagsViewStore((s) => s.closeAll);
  const resetTags = useTagsViewStore((s) => s.resetTags);

  const [isFullscreen, setIsFullscreen] = useState(false);

  const authorizedTree = useMemo(
    () => filterAuthorizedMenuTree(permissions),
    [permissions],
  );
  const authorizedLeafs = useMemo(
    () => flattenAuthorizedLeafPaths(authorizedTree),
    [authorizedTree],
  );
  const breadcrumbChain = useMemo(
    () => findBreadcrumbChain(authorizedTree, location.pathname),
    [authorizedTree, location.pathname],
  );
  const activeLeafNode = breadcrumbChain[breadcrumbChain.length - 1];

  useEffect(() => {
    if (activeLeafNode) {
      visitTag({
        path: activeLeafNode.key,
        labelKey: activeLeafNode.labelKey,
        affix: activeLeafNode.key === '/dashboard',
      });
      document.title = `${t(activeLeafNode.labelKey)} - ${t('brand.consoleTitle')}`;
    }
  }, [activeLeafNode, t, visitTag]);

  useEffect(() => {
    for (const tagItem of tags) {
      if (!tagItem.affix && !authorizedLeafs.includes(tagItem.path)) {
        closeTag(tagItem.path);
      }
    }
  }, [authorizedLeafs, closeTag, tags]);

  // Redirect domain group paths (e.g. /billing -> /billing/plans) to their first authorized leaf
  if (location.pathname === '/' || ['/billing', '/models', '/content', '/system'].includes(location.pathname)) {
    const domainMatch = authorizedLeafs.find((p) =>
      location.pathname === '/' ? true : p.startsWith(`${location.pathname}/`),
    );
    if (domainMatch) {
      return <Navigate to={domainMatch} replace />;
    }
  }

  const currentAllowed = Boolean(token) && authorizedLeafs.includes(location.pathname);

  const toggleFullscreen = () => {
    if (document.fullscreenElement) {
      void document.exitFullscreen();
      setIsFullscreen(false);
    } else {
      void document.documentElement.requestFullscreen();
      setIsFullscreen(true);
    }
  };

  const displayName = name || phone || 'Admin';

  const userDropdownItems: MenuProps['items'] = [
    {
      key: 'profile',
      disabled: true,
      label: phone ? `${displayName} (${phone})` : displayName,
    },
    { type: 'divider' },
    {
      key: 'logout',
      icon: <LogoutOutlined />,
      danger: true,
      label: t('common.logout'),
    },
  ];

  const handleUserMenuClick: MenuProps['onClick'] = ({ key }) => {
    if (key === 'logout') {
      clearAuth();
      resetTags();
      void navigate('/login', { replace: true });
    }
  };

  return (
    <div className="pm-admin-wrapper" style={ADMIN_SIDEBAR_VARS as CSSProperties}>
      {/* Left Studio Graphite Sidebar */}
      <aside className={`pm-sidebar${collapsed ? ' collapsed' : ''}`}>
        <button
          type="button"
          className="pm-sidebar-logo"
          onClick={() => void navigate('/dashboard')}
        >
          <HaloAdminLogo size={28} />
          {!collapsed && (
            <div className="pm-sidebar-logo-lockup">
              <span className="pm-sidebar-logo-text">{t('brand.title')}</span>
              <span className="pm-sidebar-logo-badge">{t('admin.badge')}</span>
            </div>
          )}
        </button>

        <div className="pm-sidebar-scroll">
          <SidebarMenuTree
            nodes={authorizedTree}
            selectedPath={location.pathname}
            collapsed={collapsed}
            onNavigate={(p) => void navigate(p)}
          />
        </div>
      </aside>

      {/* Right Main Column: 48px Navbar + 34px Studio Tabs + Dynamic AppMain */}
      <div className="pm-main-area">
        <header className="pm-navbar">
          <Flex align="center" gap={12} style={{ minWidth: 0 }}>
            <Button
              type="text"
              aria-label={collapsed ? t('common.expandSidebar') : t('common.collapseSidebar')}
              icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
              onClick={() => setSidebarCollapsed(!collapsed)}
            />
            <Breadcrumb
              items={breadcrumbChain.map((node) => ({
                title: t(node.labelKey),
              }))}
            />
          </Flex>

          <Flex align="center" gap={8} style={{ flexShrink: 0 }}>
            <Dropdown
              trigger={['click']}
              placement="bottomRight"
              menu={{
                selectable: true,
                selectedKeys: [locale],
                items: [
                  { key: 'zh-CN', label: t('common.langZh') },
                  { key: 'en-US', label: t('common.langEn') },
                ],
                onClick: ({ key }) => setLocale(key as 'zh-CN' | 'en-US'),
              }}
            >
              <Button type="text" aria-label={t('common.switchLang')} icon={<GlobalOutlined />}>
                <Flex align="center" gap={6}>
                  <span style={{ fontSize: 14 }}>
                    {locale === 'zh-CN' ? t('common.langZh') : t('common.langEn')}
                  </span>
                  <DownOutlined style={{ fontSize: 11, color: 'var(--ant-color-text-tertiary)' }} />
                </Flex>
              </Button>
            </Dropdown>

            <Tooltip title={colorScheme === 'light' ? t('common.darkMode') : t('common.lightMode')}>
              <Button
                type="text"
                shape="circle"
                aria-label={t('common.switchTheme')}
                icon={colorScheme === 'light' ? <MoonOutlined /> : <SunOutlined />}
                onClick={toggleColorScheme}
              />
            </Tooltip>

            <Tooltip title={t('common.fullscreen')}>
              <Button
                type="text"
                shape="circle"
                aria-label={t('common.fullscreen')}
                icon={isFullscreen ? <FullscreenExitOutlined /> : <FullscreenOutlined />}
                onClick={toggleFullscreen}
              />
            </Tooltip>

            <Dropdown menu={{ items: userDropdownItems, onClick: handleUserMenuClick }} trigger={['click']}>
              <Button type="text" style={{ paddingInline: 10, height: 36 }}>
                <Flex align="center" gap={8}>
                  <Avatar size={26} className="pm-user-avatar">
                    {displayName.slice(0, 1)}
                  </Avatar>
                  <span style={{ fontSize: 14 }}>{displayName}</span>
                  <DownOutlined style={{ fontSize: 11, color: 'var(--ant-color-text-tertiary)' }} />
                </Flex>
              </Button>
            </Dropdown>
          </Flex>
        </header>

        {/* Studio Document Tab Strip */}
        <nav className="pm-tags-view" role="tablist" aria-label="Workspace tabs">
          {tags.map((tag) => {
            const active = location.pathname === tag.path;
            return (
              <Dropdown
                key={tag.path}
                trigger={['contextMenu']}
                menu={{
                  items: [
                    {
                      key: 'others',
                      label: t('admin.tags.closeOthers'),
                      onClick: () => {
                        closeOthers(tag.path);
                        if (location.pathname !== tag.path) void navigate(tag.path);
                      },
                    },
                    {
                      key: 'all',
                      label: t('admin.tags.closeAll'),
                      onClick: () => {
                        closeAll();
                        void navigate('/dashboard');
                      },
                    },
                  ],
                }}
              >
                <div
                  role="tab"
                  tabIndex={0}
                  aria-selected={active}
                  className={`pm-tag-item${active ? ' active' : ''}`}
                  onClick={() => void navigate(tag.path)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      void navigate(tag.path);
                    }
                  }}
                >
                  <span>{t(tag.labelKey)}</span>
                  {!tag.affix && (
                    <button
                      type="button"
                      className="pm-tag-close"
                      aria-label={`${t('admin.tags.closeTab')} ${t(tag.labelKey)}`}
                      onClick={(e) => {
                        e.stopPropagation();
                        const nextPath = closeTag(tag.path);
                        if (location.pathname === tag.path) void navigate(nextPath);
                      }}
                    >
                      <CloseOutlined style={{ fontSize: 9 }} />
                    </button>
                  )}
                </div>
              </Dropdown>
            );
          })}
        </nav>

        <main className="pm-app-main">
          {currentAllowed ? (
            <Outlet />
          ) : (
            <Result
              status="403"
              title={t('common.forbiddenTitle')}
              subTitle={t('common.forbiddenDesc')}
              extra={
                <Button
                  type="primary"
                  onClick={() => {
                    clearAuth();
                    resetTags();
                    void navigate('/login', { replace: true });
                  }}
                >
                  {t('common.backToLogin')}
                </Button>
              }
            />
          )}
        </main>
      </div>
    </div>
  );
}
