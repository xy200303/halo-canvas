import {
  useEffect,
  useId,
  useMemo,
  useState,
  type CSSProperties,
  type ReactNode,
} from 'react';
import { Link, useLocation, useMatch, useNavigate } from 'react-router-dom';
import {
  ArrowUpCircle,
  BookOpen,
  Crown,
  Globe,
  Home,
  Images,
  LayoutGrid,
  LoaderCircle,
  LogIn,
  LogOut,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  Puzzle,
  RefreshCw,
  Search,
  Settings,
  Sparkles,
  Sun,
  Zap,
} from 'lucide-react';
import { DropdownMenu } from 'radix-ui';
import { toast } from 'sonner';
import { pages } from '@infinite-canvas/plugin-sdk/builtin';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import {
  NavigationCatalogContext,
  type PluginNavigationEntry,
} from '@infinite-canvas/workbench/constant/navigation-tools';
import { AgentPanel } from '@workbench/components/agent/agent-panel';
import { CanvasMcpBridge } from '@workbench/components/agent/canvas-mcp-bridge';
import { AppConfigModal } from '@workbench/components/layout/app-config-modal';
import { StorageNotice } from '@workbench/components/layout/storage-notice';
import { UserStatusActions } from '@workbench/components/layout/user-status-actions';
import { usePluginViewScope } from '@workbench/hooks/use-plugin-view-scope';
import { getPluginContributions } from '@workbench/lib/plugins/runtime';
import { useAssetStore } from '@workbench/stores/use-asset-store';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useConfigStore } from '@workbench/stores/use-config-store';
import { usePluginStore } from '@workbench/stores/use-plugin-store';
import { useThemeStore } from '@workbench/stores/use-theme-store';
import {
  formatCompactBadgeBalance,
  formatComputeAmount,
} from '../../../shared/billingDisplay';
import { haloT, type HaloLocale } from '../../../shared/i18n';
import { haloLocalApi } from '../api/client';
import { HaloAuthGate } from '../auth/HaloAuthGate';
import { HaloExportShareGlobalModal } from '../commercial/HaloExportPublishModal';
import type { HaloWindowBridgeState } from '../commercial/registerHaloCommercial';
import { useHaloCommercialStore } from '../commercial/useHaloCommercialStore';
import { HaloQuickJumpModal } from './HaloQuickJumpModal';
import { HaloUpdateModal, type HaloRendererUpdateStatus } from './HaloUpdateModal';

const SIDEBAR_STORAGE_KEY = 'halocanvas-sidebar-collapsed';

const DRAG_REGION_STYLE = { WebkitAppRegion: 'drag' } as CSSProperties;
const NO_DRAG_REGION_STYLE = { WebkitAppRegion: 'no-drag' } as CSSProperties;

export function HaloLogoMark({ size = 22 }: { size?: number }) {
  return (
    <img
      src="/logo.svg"
      width={size}
      height={size}
      alt=""
      draggable={false}
      className="shrink-0 select-none object-contain"
      style={{ width: size, height: size }}
      aria-hidden="true"
    />
  );
}

export function HaloWindowControls({
  isMaximized,
  compact = false,
  borderless = false,
  onStateChange,
}: {
  isMaximized: boolean;
  compact?: boolean;
  borderless?: boolean;
  onStateChange: (next: HaloWindowBridgeState) => void;
}) {
  const btnSizeClass = compact ? 'h-7 w-10' : 'h-10 w-11';

  return (
    <div
      className={cn(
        'inline-flex shrink-0 items-center',
        !borderless && 'border-l border-border/60',
      )}
      style={NO_DRAG_REGION_STYLE}
    >
      <button
        type="button"
        aria-label="最小化"
        title="最小化"
        onClick={() => void window.halo?.minimizeWindow?.()}
        className={cn(
          'inline-flex cursor-pointer items-center justify-center text-muted-foreground transition-colors hover:bg-foreground/[0.07] hover:text-foreground',
          btnSizeClass,
        )}
      >
        <svg width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
          <path d="M1 5H9" stroke="currentColor" strokeWidth="1.15" strokeLinecap="round" />
        </svg>
      </button>

      <button
        type="button"
        aria-label={isMaximized ? '向下还原' : '最大化'}
        title={isMaximized ? '向下还原' : '最大化'}
        onClick={() => {
          void window.halo?.toggleMaximizeWindow?.().then((next) => {
            if (next) onStateChange(next);
          });
        }}
        className={cn(
          'inline-flex cursor-pointer items-center justify-center text-muted-foreground transition-colors hover:bg-foreground/[0.07] hover:text-foreground',
          btnSizeClass,
        )}
      >
        {isMaximized ? (
          <svg width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
            <rect
              x="1.2"
              y="2.8"
              width="6"
              height="6"
              rx="0.8"
              stroke="currentColor"
              strokeWidth="1.1"
            />
            <path
              d="M3 2.8V1.8C3 1.36 3.36 1 3.8 1H8.2C8.64 1 9 1.36 9 1.8V6.2C9 6.64 8.64 7 8.2 7H7.2"
              stroke="currentColor"
              strokeWidth="1.1"
            />
          </svg>
        ) : (
          <svg width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
            <rect
              x="1.5"
              y="1.5"
              width="7"
              height="7"
              rx="0.9"
              stroke="currentColor"
              strokeWidth="1.15"
            />
          </svg>
        )}
      </button>

      <button
        type="button"
        aria-label="关闭"
        title="关闭"
        onClick={() => void window.halo?.closeWindow?.()}
        className={cn(
          'inline-flex cursor-pointer items-center justify-center text-muted-foreground transition-colors hover:bg-[#e81123] hover:text-white',
          btnSizeClass,
        )}
      >
        <svg width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
          <path
            d="M1.5 1.5L8.5 8.5M8.5 1.5L1.5 8.5"
            stroke="currentColor"
            strokeWidth="1.15"
            strokeLinecap="round"
          />
        </svg>
      </button>
    </div>
  );
}

function tierBadgeText(locale: HaloLocale, planCode: string): string {
  switch (planCode) {
    case 'trial_26h':
      return haloT(locale, 'status.trialTier');
    case 'monthly':
      return haloT(locale, 'status.monthlyTier');
    case 'quarterly':
      return haloT(locale, 'status.quarterlyTier');
    case 'yearly':
      return haloT(locale, 'status.yearlyTier');
    case 'lifetime':
      return haloT(locale, 'status.lifetimeTier');
    default:
      return haloT(locale, 'status.freeTier');
  }
}

export function HaloLayout({ children }: { children: ReactNode }) {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const canvasMatch = useMatch('/canvas/:id');
  const inCanvas = Boolean(canvasMatch);
  const extensionMatch = useMatch('/extensions/:pageId');

  const viewId = useId();
  const binding = usePluginViewScope(`halo-nav:${viewId}`);
  usePluginStore((s) => s.revision);

  const hydrated = useHaloCommercialStore((s) => s.hydrated);
  const hydrate = useHaloCommercialStore((s) => s.hydrate);
  const locale = useHaloCommercialStore((s) => s.locale);
  const signedIn = useHaloCommercialStore((s) => s.signedIn);
  const accountName = useHaloCommercialStore((s) => s.accountName);
  const planCode = useHaloCommercialStore((s) => s.planCode);
  const availableYuan = useHaloCommercialStore((s) => s.availableYuan);
  const billingDisplay = useHaloCommercialStore((s) => s.billingDisplay);
  const setModalOpen = useHaloCommercialStore((s) => s.setModalOpen);
  const toggleLocale = useHaloCommercialStore((s) => s.toggleLocale);
  const logout = useHaloCommercialStore((s) => s.logout);
  const openConfigDialog = useConfigStore((s) => s.openConfigDialog);
  const setConfigDialogOpen = useConfigStore((s) => s.setConfigDialogOpen);
  const theme = useThemeStore((s) => s.theme);
  const setTheme = useThemeStore((s) => s.setTheme);

  const projects = useCanvasStore((s) => s.projects);
  const projectsHydrated = useCanvasStore((s) => s.hydrated);
  const createProject = useCanvasStore((s) => s.createProject);
  const assetCount = useAssetStore((s) => s.assets.length);

  const hasDesktopWindowControls =
    typeof window !== 'undefined' && typeof window.halo?.closeWindow === 'function';

  const [winState, setWinState] = useState<HaloWindowBridgeState>({
    isFullScreen: false,
    isMaximized: true,
  });
  const [quickJumpOpen, setQuickJumpOpen] = useState(false);
  const [updateOpen, setUpdateOpen] = useState(false);
  const [updateStatus, setUpdateStatus] = useState<HaloRendererUpdateStatus | null>(null);

  const [collapsed, setCollapsed] = useState(() => {
    try {
      return localStorage.getItem(SIDEBAR_STORAGE_KEY) === '1';
    } catch {
      return false;
    }
  });

  useEffect(() => {
    if (!hydrated) void hydrate();
  }, [hydrated, hydrate]);

  useEffect(() => {
    if (!hydrated || !signedIn) return;
    const timer = window.setTimeout(() => {
      void hydrate();
    }, 250);
    return () => window.clearTimeout(timer);
  }, [assetCount, hydrate, hydrated, inCanvas, signedIn]);

  useEffect(() => {
    if (!hydrated) return;
    const timer = window.setTimeout(() => {
      void haloLocalApi<HaloRendererUpdateStatus>('/api/halo/update/status?check=1')
        .then((next) => {
          setUpdateStatus(next);
          if (next.hasUpdate && next.isMandatory) {
            setUpdateOpen(true);
          }
        })
        .catch(() => {});
    }, 800);
    return () => window.clearTimeout(timer);
  }, [hydrated]);

  useEffect(() => {
    const onPreferencesUpdated = () => {
      void hydrate();
    };
    const onOpenCommercial = (event: Event) => {
      const targetTab = (event as CustomEvent<string>).detail === 'packs' ? 'packs' : 'plans';
      setConfigDialogOpen?.(false);
      setModalOpen(true, targetTab);
    };
    const onOpenQuickJump = () => {
      setQuickJumpOpen(true);
    };
    const onSessionExpired = () => {
      setConfigDialogOpen?.(false);
      setModalOpen(false);
      void hydrate();
    };
    window.addEventListener('halocanvas:preferences-updated', onPreferencesUpdated);
    window.addEventListener('halocanvas:open-commercial', onOpenCommercial);
    window.addEventListener('halocanvas:open-quick-jump', onOpenQuickJump);
    window.addEventListener('halocanvas:session-expired', onSessionExpired);
    window.addEventListener('focus', onPreferencesUpdated);
    return () => {
      window.removeEventListener('halocanvas:preferences-updated', onPreferencesUpdated);
      window.removeEventListener('halocanvas:open-commercial', onOpenCommercial);
      window.removeEventListener('halocanvas:open-quick-jump', onOpenQuickJump);
      window.removeEventListener('halocanvas:session-expired', onSessionExpired);
      window.removeEventListener('focus', onPreferencesUpdated);
    };
  }, [hydrate, setConfigDialogOpen, setModalOpen]);

  useEffect(() => {
    if (!window.halo?.getWindowState) return;
    void window.halo
      .getWindowState()
      .then((s) => setWinState(s))
      .catch(() => {});
    const unsubscribe = window.halo.onWindowStateChange?.((next) => setWinState(next));
    return () => unsubscribe?.();
  }, []);

  const toggleSidebar = () => {
    setCollapsed((prev) => {
      const next = !prev;
      try {
        localStorage.setItem(SIDEBAR_STORAGE_KEY, next ? '1' : '0');
      } catch {
        // Ignore storage write restriction
      }
      return next;
    });
  };

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (!signedIn) return;
      if ((event.ctrlKey || event.metaKey) && event.key === ',') {
        event.preventDefault();
        openConfigDialog(false);
        return;
      }
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setQuickJumpOpen((prev) => !prev);
        return;
      }
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'b' && !inCanvas) {
        event.preventDefault();
        toggleSidebar();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [inCanvas, openConfigDialog, signedIn]);

  const coreNav = useMemo(
    () => [
      {
        id: 'home',
        to: '/',
        title: locale === 'en-US' ? 'Explore' : '首页',
        icon: Home,
        active: pathname === '/',
        badge: undefined as number | undefined,
      },
      {
        id: 'create',
        to: '/create',
        title: locale === 'en-US' ? 'Create' : '创作',
        icon: Sparkles,
        active: pathname.startsWith('/create'),
        badge: undefined as number | undefined,
      },
      {
        id: 'canvas',
        to: '/canvas',
        title: locale === 'en-US' ? 'Canvases' : '画布',
        icon: LayoutGrid,
        active: pathname === '/canvas',
        badge: projectsHydrated && projects.length > 0 ? projects.length : undefined,
      },
      {
        id: 'assets',
        to: '/assets',
        title: locale === 'en-US' ? 'Assets' : '资产',
        icon: Images,
        active: pathname.startsWith('/assets'),
        badge: undefined as number | undefined,
      },
      {
        id: 'prompts',
        to: '/prompts',
        title: locale === 'en-US' ? 'Prompts' : '提示词',
        icon: BookOpen,
        active: pathname.startsWith('/prompts'),
        badge: undefined as number | undefined,
      },
    ],
    [locale, pathname, projects.length, projectsHydrated],
  );

  const pluginPages = useMemo(() => {
    if (!binding) return [];
    return getPluginContributions(pages, binding)
      .filter(
        ({ item, entry }) =>
          Boolean(item.navigation) &&
          item.id !== 'halo-studio' &&
          entry.id !== 'builtin:halo-studio',
      )
      .map(({ item, entry }) => {
        const to = `/extensions/${encodeURIComponent(entry.id)}`;
        return {
          id: entry.id,
          to,
          title: item.title,
          icon: item.icon ?? <Puzzle className="size-4" />,
          active: extensionMatch?.params.pageId === entry.id,
        };
      });
  }, [binding, extensionMatch?.params.pageId]);

  const catalogEntries = useMemo<PluginNavigationEntry[]>(() => {
    const base = coreNav.map((item) => {
      const Icon = item.icon;
      return {
        id: item.id,
        title: item.title,
        to: item.to,
        active: item.active,
        label: (
          <>
            <Icon className="size-4" />
            <span>{item.title}</span>
          </>
        ),
      };
    });
    const ext = pluginPages.map((p) => ({
      id: p.id,
      title: p.title,
      to: p.to,
      active: p.active,
      label: (
        <>
          {p.icon}
          <span>{p.title}</span>
        </>
      ),
    }));
    return [...base, ...ext];
  }, [coreNav, pluginPages]);

  const compactBalanceText = formatCompactBadgeBalance(availableYuan, billingDisplay);
  const fullBalanceText = formatComputeAmount(availableYuan, billingDisplay, locale);

  const handleCreateCanvas = () => {
    const nextIdx = projects.length + 1;
    const id = createProject(locale === 'en-US' ? `Canvas ${nextIdx}` : `无限画布 ${nextIdx}`);
    navigate(`/canvas/${id}`);
  };

  if (!hydrated) {
    return (
      <div className="flex h-dvh flex-col overflow-hidden bg-background text-foreground">
        <header
          style={DRAG_REGION_STYLE}
          className="flex h-10 shrink-0 select-none items-center justify-between pl-4 pr-0"
        >
          <div className="inline-flex items-center gap-2 text-sm font-medium tracking-tight">
            <HaloLogoMark size={20} />
            <span>{locale === 'en-US' ? 'HaloCanvas' : '哈喽画布'}</span>
          </div>
          {hasDesktopWindowControls && !winState.isFullScreen ? (
            <HaloWindowControls
              borderless
              isMaximized={winState.isMaximized}
              onStateChange={setWinState}
            />
          ) : null}
        </header>
        <div className="flex flex-1 flex-col items-center justify-center gap-3 text-xs text-muted-foreground">
          <LoaderCircle className="size-5 animate-spin" />
          <span>正在联网校验登录会话…</span>
        </div>
      </div>
    );
  }

  if (!signedIn) {
    return (
      <>
        <HaloAuthGate
          hasDesktopWindowControls={hasDesktopWindowControls}
          winState={winState}
          onWindowStateChange={setWinState}
          updateStatus={updateStatus}
          onOpenUpdate={() => {
            setUpdateOpen(true);
            if (!updateStatus || updateStatus.state === 'idle' || updateStatus.state === 'error') {
              void haloLocalApi<HaloRendererUpdateStatus>('/api/halo/update/status?check=1')
                .then((next) => setUpdateStatus(next))
                .catch(() => {});
            }
          }}
        />
        <HaloUpdateModal
          open={updateOpen}
          locale={locale}
          status={updateStatus}
          onStatusChange={setUpdateStatus}
          onOpenChange={setUpdateOpen}
        />
      </>
    );
  }

  return (
    <NavigationCatalogContext.Provider value={catalogEntries}>
      <div className="flex h-dvh flex-col overflow-hidden bg-background text-foreground">
        {/* In Canvas windowed mode, render ONLY a clean 28px borderless drag strip + window buttons — zero duplicate canvas title */}
        {inCanvas && hasDesktopWindowControls && !winState.isFullScreen ? (
          <div
            style={DRAG_REGION_STYLE}
            className="flex h-7 shrink-0 select-none items-center justify-end bg-background pr-0"
          >
            <HaloWindowControls
              compact
              borderless
              isMaximized={winState.isMaximized}
              onStateChange={setWinState}
            />
          </div>
        ) : null}

        <div className="flex min-h-0 flex-1 overflow-hidden">
          {!inCanvas ? (
            <aside
              className={cn(
                'flex h-full shrink-0 flex-col overflow-hidden border-r border-border bg-foreground/[0.025] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
                collapsed ? 'w-16' : 'w-[220px]',
              )}
            >
              {/* Brand Header — borderless, aligned with native AppSidebar */}
              <div
                style={DRAG_REGION_STYLE}
                className={cn(
                  'flex h-13 shrink-0 select-none items-center gap-2 pt-1',
                  collapsed ? 'justify-center' : 'justify-between px-4',
                )}
              >
                {collapsed ? (
                  <button
                    type="button"
                    style={NO_DRAG_REGION_STYLE}
                    onClick={toggleSidebar}
                    aria-label="展开侧栏"
                    title="展开侧栏 (Ctrl+B)"
                    className="grid size-8 cursor-pointer place-items-center rounded-md text-muted-foreground transition hover:bg-foreground/[0.06] hover:text-foreground"
                  >
                    <PanelLeftOpen className="size-4" />
                  </button>
                ) : (
                  <>
                    <Link
                      to="/"
                      style={NO_DRAG_REGION_STYLE}
                      className="inline-flex min-w-0 items-center gap-2 whitespace-nowrap text-base font-medium tracking-tight text-foreground"
                    >
                      <HaloLogoMark size={20} />
                      <span className="truncate">
                        {locale === 'en-US' ? 'HaloCanvas' : '哈喽画布'}
                      </span>
                    </Link>
                    <button
                      type="button"
                      style={NO_DRAG_REGION_STYLE}
                      onClick={toggleSidebar}
                      aria-label="收起侧栏"
                      title="收起侧栏 (Ctrl+B)"
                      className="grid size-8 shrink-0 cursor-pointer place-items-center rounded-md text-muted-foreground transition hover:text-foreground"
                    >
                      <PanelLeftClose className="size-4" />
                    </button>
                  </>
                )}
              </div>

              {/* Primary Create Action */}
              <div className="shrink-0 px-2.5 pt-1 pb-2">
                <button
                  type="button"
                  onClick={handleCreateCanvas}
                  aria-label={locale === 'en-US' ? 'New Canvas' : '新建画布'}
                  title={locale === 'en-US' ? 'New Canvas' : '新建画布'}
                  className={cn(
                    'flex h-9 w-full cursor-pointer items-center justify-center rounded-lg bg-foreground text-sm font-medium text-background transition-opacity hover:opacity-90',
                    collapsed ? 'px-0' : 'gap-2 px-3',
                  )}
                >
                  <Plus className="size-4 shrink-0" />
                  {!collapsed ? (
                    <span className="truncate">
                      {locale === 'en-US' ? 'New Canvas' : '新建画布'}
                    </span>
                  ) : null}
                </button>
              </div>

              {/* 5 Clean Primary Navigation Items — Zero Redundant History Clutter */}
              <nav aria-label="主导航" className="shrink-0 space-y-1 px-2">
                {coreNav.map((item) => {
                  const Icon = item.icon;
                  return (
                    <Link
                      key={item.id}
                      to={item.to}
                      aria-current={item.active ? 'page' : undefined}
                      aria-label={collapsed ? item.title : undefined}
                      title={collapsed ? item.title : undefined}
                      className={cn(
                        'flex h-10 min-w-0 items-center overflow-hidden rounded-lg text-sm text-muted-foreground transition-colors duration-150 hover:bg-foreground/[0.045] hover:text-foreground',
                        collapsed ? 'justify-center px-0' : 'justify-between gap-2.5 px-3',
                        item.active && 'bg-foreground/[0.07] font-medium text-foreground',
                      )}
                    >
                      <span className="flex min-w-0 items-center gap-2.5">
                        <Icon className="size-4 shrink-0" />
                        {!collapsed ? <span className="truncate">{item.title}</span> : null}
                      </span>
                      {!collapsed && item.badge !== undefined ? (
                        <span className="shrink-0 text-xs tabular-nums text-muted-foreground/75">
                          {item.badge}
                        </span>
                      ) : null}
                    </Link>
                  );
                })}

                {pluginPages.map((p) => (
                  <Link
                    key={p.id}
                    to={p.to}
                    aria-current={p.active ? 'page' : undefined}
                    aria-label={collapsed ? p.title : undefined}
                    title={collapsed ? p.title : undefined}
                    className={cn(
                      'flex h-10 min-w-0 items-center overflow-hidden rounded-lg text-sm text-muted-foreground transition-colors duration-150 hover:bg-foreground/[0.045] hover:text-foreground',
                      collapsed ? 'justify-center px-0' : 'gap-2.5 px-3',
                      p.active && 'bg-foreground/[0.07] font-medium text-foreground',
                    )}
                  >
                    <span className="shrink-0 [&_svg]:size-4">{p.icon}</span>
                    {!collapsed ? <span className="truncate">{p.title}</span> : null}
                  </Link>
                ))}
              </nav>

              <div className="flex-1" />

              {/* Quick Jump & Share Code Trigger (Ctrl+K) */}
              <div className="shrink-0 px-2 pb-2">
                <button
                  type="button"
                  onClick={() => setQuickJumpOpen(true)}
                  aria-label="搜索画布或输入分享口令"
                  title="搜索画布或输入分享口令 (Ctrl+K)"
                  className={cn(
                    'flex h-9 w-full cursor-pointer items-center rounded-lg border border-border/70 bg-background/70 text-xs text-muted-foreground transition-colors hover:border-foreground/20 hover:text-foreground',
                    collapsed ? 'justify-center px-0' : 'justify-between gap-2 px-2.5',
                  )}
                >
                  <span className="flex min-w-0 items-center gap-2">
                    <Search className="size-3.5 shrink-0" />
                    {!collapsed ? <span className="truncate">搜索 / 分享码</span> : null}
                  </span>
                  {!collapsed ? (
                    <kbd className="shrink-0 rounded bg-foreground/[0.05] px-1.5 py-0.5 text-[10px] text-muted-foreground">
                      ⌘K
                    </kbd>
                  ) : null}
                </button>
              </div>

              {/* Single Canonical Account, Membership & Balance Capsule */}
              <div className="shrink-0 border-t border-border/70 p-2">
                <DropdownMenu.Root>
                  <DropdownMenu.Trigger asChild>
                    <button
                      type="button"
                      aria-label={locale === 'en-US' ? 'Account menu' : '账户菜单'}
                      title={
                        collapsed
                          ? `${accountName} · ${tierBadgeText(locale, planCode)} · ${fullBalanceText}`
                          : undefined
                      }
                      className={cn(
                        'w-full cursor-pointer rounded-lg text-left outline-none transition-colors hover:bg-foreground/[0.05] data-[state=open]:bg-foreground/[0.06]',
                        collapsed
                          ? 'grid place-items-center py-1.5'
                          : 'flex items-center justify-between gap-2 px-2.5 py-2',
                      )}
                    >
                      {collapsed ? (
                        <span className="inline-flex size-8 shrink-0 items-center justify-center rounded-full bg-foreground text-xs font-semibold text-background">
                          {signedIn ? accountName.slice(0, 1).toUpperCase() : 'H'}
                        </span>
                      ) : (
                        <>
                          <div className="flex min-w-0 items-center gap-2.5">
                            <span className="inline-flex size-8 shrink-0 items-center justify-center rounded-full bg-foreground text-xs font-semibold text-background">
                              {signedIn ? accountName.slice(0, 1).toUpperCase() : 'H'}
                            </span>
                            <div className="min-w-0">
                              <div className="truncate text-sm font-medium text-foreground">
                                {signedIn
                                  ? accountName
                                  : locale === 'en-US'
                                    ? 'Sign in'
                                    : '未登录'}
                              </div>
                              <div className="inline-flex items-center gap-1 truncate text-xs text-muted-foreground">
                                <Crown className="size-3 shrink-0 text-amber-600 dark:text-amber-400" />
                                <span className="truncate">
                                  {tierBadgeText(locale, planCode)}
                                </span>
                              </div>
                            </div>
                          </div>
                          <span className="inline-flex shrink-0 items-center gap-1 rounded-md border border-border bg-background px-2 py-0.5 text-xs font-medium tabular-nums text-foreground">
                            {billingDisplay.mode === 'credits' ? (
                              <Zap className="size-3 text-amber-600 dark:text-amber-400" />
                            ) : null}
                            {compactBalanceText}
                          </span>
                        </>
                      )}
                    </button>
                  </DropdownMenu.Trigger>

                  <DropdownMenu.Portal>
                    <DropdownMenu.Content
                      side={collapsed ? 'right' : 'top'}
                      align={collapsed ? 'end' : 'start'}
                      sideOffset={10}
                      className="workbench-dialog z-[1150] w-52 rounded-2xl border border-border/70 bg-(--workbench-elevated-panel) p-2 text-(--workbench-elevated-text) shadow-[0_8px_30px_rgb(0,0,0,0.12)] outline-none dark:shadow-[0_12px_36px_rgb(0,0,0,0.45)]"
                    >
                      <DropdownMenu.Item
                        onSelect={() => setModalOpen(true, 'plans')}
                        className="flex cursor-pointer items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm outline-none transition-colors data-highlighted:bg-foreground/[0.06]"
                      >
                        <Crown className="size-[18px] text-muted-foreground" />
                        <span>{locale === 'en-US' ? 'Membership' : '会员与算力充值'}</span>
                      </DropdownMenu.Item>

                      <DropdownMenu.Item
                        onSelect={() => openConfigDialog(false)}
                        className="flex cursor-pointer items-center justify-between gap-3 rounded-xl px-3.5 py-2.5 text-sm outline-none transition-colors data-highlighted:bg-foreground/[0.06]"
                      >
                        <span className="inline-flex items-center gap-3">
                          <Settings className="size-[18px] text-muted-foreground" />
                          <span>{locale === 'en-US' ? 'Settings' : '设置'}</span>
                        </span>
                        <span className="text-xs text-muted-foreground">Ctrl+,</span>
                      </DropdownMenu.Item>

                      <DropdownMenu.Item
                        onSelect={() => {
                          setUpdateOpen(true);
                          if (!updateStatus || updateStatus.state === 'idle' || updateStatus.state === 'error') {
                            void haloLocalApi<HaloRendererUpdateStatus>('/api/halo/update/status?check=1')
                              .then((next) => setUpdateStatus(next))
                              .catch(() => {});
                          }
                        }}
                        className="flex cursor-pointer items-center justify-between gap-3 rounded-xl px-3.5 py-2.5 text-sm outline-none transition-colors data-highlighted:bg-foreground/[0.06]"
                      >
                        <span className="inline-flex items-center gap-3">
                          <RefreshCw className="size-[18px] text-muted-foreground" />
                          <span>{locale === 'en-US' ? 'Check Updates' : '检查版本更新'}</span>
                        </span>
                        {updateStatus?.hasUpdate ? (
                          <span className="inline-flex items-center rounded-full bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:text-amber-300">
                            v{updateStatus.latestRelease?.version}
                          </span>
                        ) : null}
                      </DropdownMenu.Item>

                      <DropdownMenu.Item
                        onSelect={() => void toggleLocale()}
                        className="flex cursor-pointer items-center justify-between gap-3 rounded-xl px-3.5 py-2.5 text-sm outline-none transition-colors data-highlighted:bg-foreground/[0.06]"
                      >
                        <span className="inline-flex items-center gap-3">
                          <Globe className="size-[18px] text-muted-foreground" />
                          <span>{locale === 'en-US' ? 'Language' : '语言切换'}</span>
                        </span>
                        <span className="text-xs text-muted-foreground">
                          {locale === 'zh-CN' ? '中文' : 'EN'}
                        </span>
                      </DropdownMenu.Item>

                      {signedIn ? (
                        <DropdownMenu.Item
                          onSelect={() => {
                            void logout().then(() => toast.success('已退出登录'));
                          }}
                          className="flex cursor-pointer items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm outline-none transition-colors data-highlighted:bg-foreground/[0.06]"
                        >
                          <LogOut className="size-[18px] text-muted-foreground" />
                          <span>{locale === 'en-US' ? 'Sign Out' : '退出登录'}</span>
                        </DropdownMenu.Item>
                      ) : (
                        <DropdownMenu.Item
                          onSelect={() => setModalOpen(true, 'account')}
                          className="flex cursor-pointer items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm outline-none transition-colors data-highlighted:bg-foreground/[0.06]"
                        >
                          <LogIn className="size-[18px] text-muted-foreground" />
                          <span>{locale === 'en-US' ? 'Sign In' : '登录账号'}</span>
                        </DropdownMenu.Item>
                      )}
                    </DropdownMenu.Content>
                  </DropdownMenu.Portal>
                </DropdownMenu.Root>
              </div>
            </aside>
          ) : null}

          {/* Main Workspace Column — Borderless Top Utility Strip matching upstream AppTopBar */}
          <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
            {!inCanvas ? (
              <header
                style={DRAG_REGION_STYLE}
                className="flex h-10 shrink-0 select-none items-center justify-end pl-4 pr-0"
              >
                <div className="flex shrink-0 items-center" style={NO_DRAG_REGION_STYLE}>
                  <div className="flex items-center gap-1 pr-2">
                    {updateStatus?.hasUpdate ? (
                      <button
                        type="button"
                        onClick={() => setUpdateOpen(true)}
                        className="mr-1 inline-flex h-7 cursor-pointer items-center gap-1 rounded-full border border-border bg-foreground/[0.04] px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-foreground/[0.08]"
                      >
                        <ArrowUpCircle className="size-3.5 text-amber-600 dark:text-amber-400" />
                        <span>
                          {locale === 'en-US'
                            ? `Update v${updateStatus.latestRelease?.version}`
                            : `发现新版本 v${updateStatus.latestRelease?.version}`}
                        </span>
                      </button>
                    ) : null}

                    <button
                      type="button"
                      aria-label={locale === 'en-US' ? 'Toggle appearance' : '切换明暗主题'}
                      title={locale === 'en-US' ? 'Toggle appearance' : '切换明暗主题'}
                      onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
                      className="grid size-7 cursor-pointer place-items-center rounded-md text-stone-600 transition-colors hover:bg-black/5 hover:text-stone-950 dark:text-stone-300 dark:hover:bg-white/10 dark:hover:text-white"
                    >
                      {theme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}
                    </button>

                    <button
                      type="button"
                      aria-label={locale === 'en-US' ? 'Settings' : '打开设置'}
                      title={locale === 'en-US' ? 'Settings (Ctrl+,)' : '设置 (Ctrl+,)'}
                      onClick={() => openConfigDialog(false)}
                      className="grid size-7 cursor-pointer place-items-center rounded-md text-stone-600 transition-colors hover:bg-black/5 hover:text-stone-950 dark:text-stone-300 dark:hover:bg-white/10 dark:hover:text-white"
                    >
                      <Settings className="size-4" />
                    </button>

                    <UserStatusActions showConfig={false} />
                  </div>
                  {hasDesktopWindowControls && !winState.isFullScreen ? (
                    <HaloWindowControls
                      borderless
                      isMaximized={winState.isMaximized}
                      onStateChange={setWinState}
                    />
                  ) : null}
                </div>
              </header>
            ) : null}

            <div className="min-h-0 min-w-0 flex-1 overflow-hidden">{children}</div>
          </div>

          <AgentPanel />
        </div>

        <StorageNotice>{(noticeOpen) => <AppConfigModal noticeOpen={noticeOpen} />}</StorageNotice>
        <HaloExportShareGlobalModal />
        <HaloQuickJumpModal open={quickJumpOpen} onOpenChange={setQuickJumpOpen} />
        <HaloUpdateModal
          open={updateOpen}
          locale={locale}
          status={updateStatus}
          onStatusChange={setUpdateStatus}
          onOpenChange={setUpdateOpen}
        />
        <CanvasMcpBridge />
      </div>
    </NavigationCatalogContext.Provider>
  );
}
