import {
  useCallback,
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
  LogIn,
  LogOut,
  Maximize2,
  Minimize2,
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
import { LayoutGroup, motion } from 'motion/react';
import { DropdownMenu } from 'radix-ui';
import { toast } from 'sonner';
import { pages } from '@infinite-canvas/plugin-sdk/builtin';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@infinite-canvas/plugin-sdk/ui/tooltip';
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
import { AnimatedThemeToggler } from '@workbench/components/ui/animated-theme-toggler';
import { MOTION_TAB_SPRING } from '@workbench/components/ui/react-bits';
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
import { DotPulseLoader } from '../components/ui/DotPulseLoader';
import { HaloPaletteMenu } from '../theme/HaloPaletteMenu';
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
  isFullScreen = false,
  isMaximized,
  locale = 'zh-CN',
  compact = false,
  onStateChange,
}: {
  isFullScreen?: boolean;
  isMaximized: boolean;
  locale?: HaloLocale;
  compact?: boolean;
  borderless?: boolean;
  onStateChange: (next: HaloWindowBridgeState) => void;
}) {
  const btnSizeClass = compact ? 'h-7 w-9' : 'h-[38px] w-10';
  const fullscreenTitle = haloT(locale, 'status.fullscreen');

  const handleToggleFullscreen = () => {
    void window.halo?.toggleFullscreen?.().then((res) => {
      if (res) {
        onStateChange({ isFullScreen: res.isFullScreen, isMaximized });
      }
    });
  };

  return (
    <div className="inline-flex shrink-0 items-center" style={NO_DRAG_REGION_STYLE}>
      {typeof window !== 'undefined' && typeof window.halo?.toggleFullscreen === 'function' ? (
        <button
          type="button"
          aria-label={fullscreenTitle}
          title={fullscreenTitle}
          onClick={handleToggleFullscreen}
          className={cn(
            'inline-flex cursor-pointer items-center justify-center text-muted-foreground transition-colors hover:bg-tile hover:text-foreground',
            btnSizeClass,
          )}
        >
          {isFullScreen ? <Minimize2 className="size-3.5" /> : <Maximize2 className="size-3.5" />}
        </button>
      ) : null}

      {!isFullScreen ? (
        <>
          <button
            type="button"
            aria-label={locale === 'en-US' ? 'Minimize' : '最小化'}
            title={locale === 'en-US' ? 'Minimize' : '最小化'}
            onClick={() => void window.halo?.minimizeWindow?.()}
            className={cn(
              'inline-flex cursor-pointer items-center justify-center text-muted-foreground transition-colors hover:bg-tile hover:text-foreground',
              btnSizeClass,
            )}
          >
            <svg width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
              <path d="M1 5H9" stroke="currentColor" strokeWidth="1.15" strokeLinecap="round" />
            </svg>
          </button>

          <button
            type="button"
            aria-label={
              isMaximized
                ? locale === 'en-US'
                  ? 'Restore'
                  : '向下还原'
                : locale === 'en-US'
                  ? 'Maximize'
                  : '最大化'
            }
            title={
              isMaximized
                ? locale === 'en-US'
                  ? 'Restore'
                  : '向下还原'
                : locale === 'en-US'
                  ? 'Maximize'
                  : '最大化'
            }
            onClick={() => {
              void window.halo?.toggleMaximizeWindow?.().then((next) => {
                if (next) onStateChange(next);
              });
            }}
            className={cn(
              'inline-flex cursor-pointer items-center justify-center text-muted-foreground transition-colors hover:bg-tile hover:text-foreground',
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
        </>
      ) : null}

      <button
        type="button"
        aria-label={locale === 'en-US' ? 'Close' : '关闭'}
        title={locale === 'en-US' ? 'Close' : '关闭'}
        onClick={() => void window.halo?.closeWindow?.()}
        className={cn(
          'inline-flex cursor-pointer items-center justify-center text-muted-foreground transition-colors hover:bg-(--window-close-hover) hover:text-(--window-close-fg)',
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

  const toggleSidebar = useCallback(() => {
    setCollapsed((prev) => {
      const next = !prev;
      try {
        localStorage.setItem(SIDEBAR_STORAGE_KEY, next ? '1' : '0');
      } catch {
        // Ignore storage write restriction
      }
      return next;
    });
  }, []);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'F11' && window.halo?.toggleFullscreen) {
        event.preventDefault();
        void window.halo.toggleFullscreen().then((res) => {
          setWinState((prev) => ({ ...prev, isFullScreen: res.isFullScreen }));
        });
        return;
      }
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
  }, [inCanvas, openConfigDialog, signedIn, toggleSidebar]);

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
      .filter(({ item }) => Boolean(item.navigation))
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

  const activeSectionTitle = useMemo(() => {
    const matchedCore = coreNav.find((n) => n.active);
    if (matchedCore) return matchedCore.title;
    const matchedPlugin = pluginPages.find((p) => p.active);
    if (matchedPlugin) return matchedPlugin.title;
    return locale === 'en-US' ? 'Workspace' : '工作台';
  }, [coreNav, locale, pluginPages]);

  const compactBalanceText = formatCompactBadgeBalance(availableYuan, billingDisplay);
  const fullBalanceText = formatComputeAmount(availableYuan, billingDisplay, locale);

  const handleCreateCanvas = () => {
    const nextIdx = projects.length + 1;
    const id = createProject(locale === 'en-US' ? `Canvas ${nextIdx}` : `无限画布 ${nextIdx}`);
    navigate(`/canvas/${id}`);
  };

  if (!hydrated) {
    return (
      <div className="flex h-dvh flex-col overflow-hidden bg-paper text-foreground">
        <header
          style={DRAG_REGION_STYLE}
          className="flex h-[38px] shrink-0 select-none items-center justify-between pl-4 pr-0"
        >
          <div className="inline-flex items-center gap-2 text-[13px] font-semibold tracking-tight">
            <HaloLogoMark size={18} />
            <span>{locale === 'en-US' ? 'HaloCanvas' : '哈喽画布'}</span>
          </div>
          {hasDesktopWindowControls ? (
            <HaloWindowControls
              borderless
              locale={locale}
              isFullScreen={winState.isFullScreen}
              isMaximized={winState.isMaximized}
              onStateChange={setWinState}
            />
          ) : null}
        </header>
        <div className="flex flex-1 flex-col items-center justify-center gap-3 text-xs text-muted-foreground">
          <DotPulseLoader size={42} grid={10} />
          <span>{locale === 'en-US' ? 'Verifying session…' : '正在校验登录会话…'}</span>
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
      <TooltipProvider delayDuration={120}>
        <div className="flex h-dvh flex-col overflow-hidden bg-paper text-foreground">
          {/* In Canvas windowed mode, render a clean borderless frameless drag strip */}
          {inCanvas && hasDesktopWindowControls && !winState.isFullScreen ? (
            <div
              style={DRAG_REGION_STYLE}
              className="flex h-7 shrink-0 select-none items-center justify-end bg-paper pr-0"
            >
              <HaloWindowControls
                compact
                borderless
                locale={locale}
                isFullScreen={winState.isFullScreen}
                isMaximized={winState.isMaximized}
                onStateChange={setWinState}
              />
            </div>
          ) : null}

          <div className="flex min-h-0 flex-1 overflow-hidden">
            {!inCanvas ? (
              <aside
                className={cn(
                  'flex h-full shrink-0 flex-col overflow-hidden bg-paper text-sidebar-foreground transition-[width] duration-220 ease-[cubic-bezier(0.22,1,0.36,1)]',
                  collapsed ? 'w-[60px]' : 'w-[200px]',
                )}
              >
                {/* 38px Borderless Brand Row flush with 38px frameless titlebar */}
                <div
                  style={DRAG_REGION_STYLE}
                  className={cn(
                    'flex h-[38px] shrink-0 select-none items-center',
                    collapsed ? 'justify-center px-0' : 'justify-between pl-4 pr-2',
                  )}
                >
                  {collapsed ? (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <button
                          type="button"
                          style={NO_DRAG_REGION_STYLE}
                          onClick={toggleSidebar}
                          aria-label={locale === 'en-US' ? 'Expand sidebar' : '展开侧栏'}
                          className="grid size-7 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                        >
                          <PanelLeftOpen className="size-4" />
                        </button>
                      </TooltipTrigger>
                      <TooltipContent side="right">
                        {locale === 'en-US' ? 'Expand (Ctrl+B)' : '展开侧栏 (Ctrl+B)'}
                      </TooltipContent>
                    </Tooltip>
                  ) : (
                    <>
                      <Link
                        to="/"
                        style={NO_DRAG_REGION_STYLE}
                        className="inline-flex min-w-0 items-center gap-2 whitespace-nowrap text-[14px] font-semibold tracking-[-0.02em] text-foreground"
                      >
                        <HaloLogoMark size={19} />
                        <span className="truncate">
                          {locale === 'en-US' ? 'HaloCanvas' : '哈喽画布'}
                        </span>
                      </Link>
                      <button
                        type="button"
                        style={NO_DRAG_REGION_STYLE}
                        onClick={toggleSidebar}
                        aria-label={locale === 'en-US' ? 'Collapse sidebar' : '收起侧栏'}
                        title={locale === 'en-US' ? 'Collapse sidebar (Ctrl+B)' : '收起侧栏 (Ctrl+B)'}
                        className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                      >
                        <PanelLeftClose className="size-3.5" />
                      </button>
                    </>
                  )}
                </div>

                {/* Primary Tactile Capsule Action */}
                <div className={cn('shrink-0 pt-2.5 pb-2.5', collapsed ? 'px-2.5' : 'px-3')}>
                  <Button
                    type="button"
                    size="sm"
                    onClick={handleCreateCanvas}
                    aria-label={locale === 'en-US' ? 'New Canvas' : '新建画布'}
                    title={collapsed ? (locale === 'en-US' ? 'New Canvas' : '新建画布') : undefined}
                    className={cn(
                      'h-8.5 w-full rounded-full text-[13px] font-medium',
                      collapsed ? 'px-0' : 'gap-1.5 px-3.5',
                    )}
                  >
                    <Plus className="size-4 shrink-0" />
                    {!collapsed ? (
                      <span className="truncate">
                        {locale === 'en-US' ? 'New Canvas' : '新建画布'}
                      </span>
                    ) : null}
                  </Button>
                </div>

                {/* Borderless LeiBox Paper & Tile Navigation with Spring Pill */}
                <LayoutGroup id="halo-sidebar-nav">
                  <nav
                    aria-label={locale === 'en-US' ? 'Primary navigation' : '主导航'}
                    className={cn('shrink-0 space-y-0.5', collapsed ? 'px-2.5' : 'px-3')}
                  >
                    {coreNav.map((item) => {
                      const Icon = item.icon;
                      const linkEl = (
                        <Link
                          key={item.id}
                          to={item.to}
                          aria-current={item.active ? 'page' : undefined}
                          aria-label={collapsed ? item.title : undefined}
                          className={cn(
                            'relative flex h-8 min-w-0 items-center overflow-hidden rounded-[7px] text-[13.5px] transition-colors duration-150',
                            collapsed ? 'justify-center px-0' : 'justify-between gap-2 px-2.5',
                            item.active
                              ? 'font-medium text-foreground'
                              : 'text-muted-foreground hover:bg-tile/60 hover:text-foreground',
                          )}
                        >
                          {item.active ? (
                            <motion.span
                              layoutId="halo-sidebar-active-tile"
                              transition={MOTION_TAB_SPRING}
                              aria-hidden="true"
                              className="pointer-events-none absolute inset-0 rounded-[7px] bg-tile"
                            />
                          ) : null}
                          <span className="relative z-1 flex min-w-0 items-center gap-2.5">
                            <Icon className="size-4 shrink-0" />
                            {!collapsed ? <span className="truncate">{item.title}</span> : null}
                          </span>
                          {!collapsed && item.badge !== undefined ? (
                            <span className="relative z-1 shrink-0 text-[11px] tabular-nums text-muted-foreground">
                              {item.badge}
                            </span>
                          ) : null}
                        </Link>
                      );

                      if (!collapsed) return linkEl;
                      return (
                        <Tooltip key={item.id}>
                          <TooltipTrigger asChild>{linkEl}</TooltipTrigger>
                          <TooltipContent side="right">{item.title}</TooltipContent>
                        </Tooltip>
                      );
                    })}

                    {pluginPages.map((p) => {
                      const linkEl = (
                        <Link
                          key={p.id}
                          to={p.to}
                          aria-current={p.active ? 'page' : undefined}
                          aria-label={collapsed ? p.title : undefined}
                          className={cn(
                            'relative flex h-8 min-w-0 items-center overflow-hidden rounded-[7px] text-[13.5px] transition-colors duration-150',
                            collapsed ? 'justify-center px-0' : 'gap-2.5 px-2.5',
                            p.active
                              ? 'font-medium text-foreground'
                              : 'text-muted-foreground hover:bg-tile/60 hover:text-foreground',
                          )}
                        >
                          {p.active ? (
                            <motion.span
                              layoutId="halo-sidebar-active-tile"
                              transition={MOTION_TAB_SPRING}
                              aria-hidden="true"
                              className="pointer-events-none absolute inset-0 rounded-[7px] bg-tile"
                            />
                          ) : null}
                          <span className="relative z-1 shrink-0 [&_svg]:size-4">{p.icon}</span>
                          {!collapsed ? (
                            <span className="relative z-1 truncate">{p.title}</span>
                          ) : null}
                        </Link>
                      );
                      if (!collapsed) return linkEl;
                      return (
                        <Tooltip key={p.id}>
                          <TooltipTrigger asChild>{linkEl}</TooltipTrigger>
                          <TooltipContent side="right">{p.title}</TooltipContent>
                        </Tooltip>
                      );
                    })}
                  </nav>
                </LayoutGroup>

                <div className="flex-1" />

                {/* Borderless Account, Membership & Wallet Capsule */}
                <div className={cn('shrink-0 pb-3', collapsed ? 'px-2' : 'px-3')}>
                  <DropdownMenu.Root>
                    <DropdownMenu.Trigger asChild>
                      <button
                        type="button"
                        data-account-trigger
                        aria-label={locale === 'en-US' ? 'Account menu' : '账户菜单'}
                        title={
                          collapsed
                            ? `${accountName} · ${tierBadgeText(locale, planCode)} · ${fullBalanceText}`
                            : undefined
                        }
                        className={cn(
                          'w-full cursor-pointer rounded-[12px] text-left outline-none transition-colors hover:bg-tile data-[state=open]:bg-tile',
                          collapsed
                            ? 'grid place-items-center py-2'
                            : 'flex items-center justify-between gap-2 px-2.5 py-2',
                        )}
                      >
                        {collapsed ? (
                          <span className="inline-flex size-7 shrink-0 items-center justify-center rounded-full bg-tile text-xs font-semibold text-foreground">
                            {signedIn ? accountName.slice(0, 1).toUpperCase() : 'H'}
                          </span>
                        ) : (
                          <>
                            <div className="flex min-w-0 items-center gap-2">
                              <span className="inline-flex size-7 shrink-0 items-center justify-center rounded-full bg-card text-xs font-semibold text-foreground shadow-[0_1px_2px_rgb(0_0_0/0.06)]">
                                {signedIn ? accountName.slice(0, 1).toUpperCase() : 'H'}
                              </span>
                              <div className="min-w-0">
                                <div className="truncate text-[13px] font-medium text-foreground">
                                  {signedIn
                                    ? accountName
                                    : locale === 'en-US'
                                      ? 'Sign in'
                                      : '未登录'}
                                </div>
                                <div className="inline-flex items-center gap-1 truncate text-[11px] text-muted-foreground">
                                  <Crown className="size-3 shrink-0" />
                                  <span className="truncate">
                                    {tierBadgeText(locale, planCode)}
                                  </span>
                                </div>
                              </div>
                            </div>
                            <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-card px-2 py-0.5 text-[11px] font-medium tabular-nums text-foreground shadow-[0_1px_2px_rgb(0_0_0/0.05)]">
                              {billingDisplay.mode === 'credits' ? (
                                <Zap className="size-3" />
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
                        sideOffset={8}
                        className="z-[1150] w-52 origin-(--radix-dropdown-menu-content-transform-origin) rounded-[15px] bg-popover p-1.5 text-popover-foreground shadow-(--menu-shadow) outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95"
                      >
                        <DropdownMenu.Item
                          onSelect={() => setModalOpen(true, 'plans')}
                          className="flex cursor-pointer items-center gap-2.5 rounded-[9px] px-2.5 py-2 text-[13px] outline-none transition-colors data-highlighted:bg-tile"
                        >
                          <Crown className="size-4 text-foreground" />
                          <span>{locale === 'en-US' ? 'Membership & Top Up' : '会员与算力充值'}</span>
                        </DropdownMenu.Item>

                        <DropdownMenu.Item
                          onSelect={() => openConfigDialog(false)}
                          className="flex cursor-pointer items-center justify-between gap-2.5 rounded-[9px] px-2.5 py-2 text-[13px] outline-none transition-colors data-highlighted:bg-tile"
                        >
                          <span className="inline-flex items-center gap-2.5">
                            <Settings className="size-4 text-muted-foreground" />
                            <span>{locale === 'en-US' ? 'Settings' : '设置'}</span>
                          </span>
                          <span className="text-[11px] text-muted-foreground">Ctrl+,</span>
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
                          className="flex cursor-pointer items-center justify-between gap-2.5 rounded-[9px] px-2.5 py-2 text-[13px] outline-none transition-colors data-highlighted:bg-tile"
                        >
                          <span className="inline-flex items-center gap-2.5">
                            <RefreshCw className="size-4 text-muted-foreground" />
                            <span>{locale === 'en-US' ? 'Check Updates' : '检查版本更新'}</span>
                          </span>
                          {updateStatus?.hasUpdate ? (
                            <span className="inline-flex items-center rounded-full bg-tile px-2 py-0.5 text-[10px] font-medium text-foreground">
                              v{updateStatus.latestRelease?.version}
                            </span>
                          ) : null}
                        </DropdownMenu.Item>

                        <DropdownMenu.Item
                          onSelect={() => void toggleLocale()}
                          className="flex cursor-pointer items-center justify-between gap-2.5 rounded-[9px] px-2.5 py-2 text-[13px] outline-none transition-colors data-highlighted:bg-tile"
                        >
                          <span className="inline-flex items-center gap-2.5">
                            <Globe className="size-4 text-muted-foreground" />
                            <span>{locale === 'en-US' ? 'Language' : '语言切换'}</span>
                          </span>
                          <span className="text-[11px] text-muted-foreground">
                            {locale === 'zh-CN' ? '中文' : 'EN'}
                          </span>
                        </DropdownMenu.Item>

                        <DropdownMenu.Separator className="my-1 h-px bg-site-line" />

                        {signedIn ? (
                          <DropdownMenu.Item
                            onSelect={() => {
                              void logout().then(() =>
                                toast.success(locale === 'en-US' ? 'Signed out' : '已退出登录'),
                              );
                            }}
                            className="flex cursor-pointer items-center gap-2.5 rounded-[9px] px-2.5 py-2 text-[13px] text-destructive outline-none transition-colors data-highlighted:bg-destructive/10"
                          >
                            <LogOut className="size-4" />
                            <span>{locale === 'en-US' ? 'Sign Out' : '退出登录'}</span>
                          </DropdownMenu.Item>
                        ) : (
                          <DropdownMenu.Item
                            onSelect={() => setModalOpen(true, 'account')}
                            className="flex cursor-pointer items-center gap-2.5 rounded-[9px] px-2.5 py-2 text-[13px] outline-none transition-colors data-highlighted:bg-tile"
                          >
                            <LogIn className="size-4 text-muted-foreground" />
                            <span>{locale === 'en-US' ? 'Sign In' : '登录账号'}</span>
                          </DropdownMenu.Item>
                        )}
                      </DropdownMenu.Content>
                    </DropdownMenu.Portal>
                  </DropdownMenu.Root>
                </div>
              </aside>
            ) : null}

            {/* Main Workspace Column — Borderless 38px Header + Unified Paper Stage */}
            <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-paper">
              {!inCanvas ? (
                <header
                  style={DRAG_REGION_STYLE}
                  className="flex h-[38px] shrink-0 select-none items-center justify-between bg-paper pl-5 pr-0"
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="truncate text-[13px] font-medium text-muted-foreground">
                      {activeSectionTitle}
                    </span>
                  </div>

                  <div className="flex shrink-0 items-center" style={NO_DRAG_REGION_STYLE}>
                    <div className="flex items-center gap-1 pr-2">
                      {/* LeiBox-style Borderless Capsule Search Trigger */}
                      <button
                        type="button"
                        onClick={() => setQuickJumpOpen(true)}
                        aria-label={locale === 'en-US' ? 'Search canvases or paste share code' : '搜索画布或输入分享口令'}
                        title={locale === 'en-US' ? 'Search / Share Code (Ctrl+K)' : '搜索画布或输入分享口令 (Ctrl+K)'}
                        className="mr-1 inline-flex h-7 cursor-pointer items-center gap-2 rounded-full bg-tile px-3 text-xs text-muted-foreground transition-colors hover:bg-tile-hover hover:text-foreground"
                      >
                        <Search className="size-3.5 shrink-0" />
                        <span className="hidden sm:inline">
                          {locale === 'en-US' ? 'Search / Code' : '搜索画布 / 口令'}
                        </span>
                        <kbd className="rounded-full bg-card px-1.5 py-0.2 text-[10px] font-medium text-muted-foreground">
                          ⌘K
                        </kbd>
                      </button>

                      {updateStatus?.hasUpdate ? (
                        <button
                          type="button"
                          onClick={() => setUpdateOpen(true)}
                          className="mr-0.5 inline-flex h-7 cursor-pointer items-center gap-1 rounded-full bg-tile px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-tile-hover"
                        >
                          <ArrowUpCircle className="size-3.5" />
                          <span>
                            {locale === 'en-US'
                              ? `v${updateStatus.latestRelease?.version}`
                              : `更新 v${updateStatus.latestRelease?.version}`}
                          </span>
                        </button>
                      ) : null}

                      <HaloPaletteMenu locale={locale} />

                      <AnimatedThemeToggler
                        theme={theme}
                        onThemeChange={setTheme}
                        aria-label={locale === 'en-US' ? 'Toggle appearance' : '切换明暗主题'}
                        title={locale === 'en-US' ? 'Toggle appearance' : '切换明暗主题'}
                        className="grid size-7 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                      >
                        {theme === 'dark' ? <Sun className="size-3.5" /> : <Moon className="size-3.5" />}
                      </AnimatedThemeToggler>

                      <button
                        type="button"
                        aria-label={locale === 'en-US' ? 'Settings' : '打开设置'}
                        title={locale === 'en-US' ? 'Settings (Ctrl+,)' : '设置 (Ctrl+,)'}
                        onClick={() => openConfigDialog(false)}
                        className="grid size-7 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                      >
                        <Settings className="size-3.5" />
                      </button>

                      <UserStatusActions showConfig={false} />
                    </div>

                    {hasDesktopWindowControls ? (
                      <HaloWindowControls
                        borderless
                        locale={locale}
                        isFullScreen={winState.isFullScreen}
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
      </TooltipProvider>
    </NavigationCatalogContext.Provider>
  );
}
