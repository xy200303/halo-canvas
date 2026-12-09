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
  Clapperboard,
  Crown,
  FileText,
  Globe,
  Home,
  Images,
  LayoutGrid,
  LoaderCircle,
  LogIn,
  LogOut,
  MessageSquare,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  Puzzle,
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
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useConfigStore } from '@workbench/stores/use-config-store';
import { useCreateSessionStore } from '@workbench/stores/use-create-session-store';
import { usePluginStore } from '@workbench/stores/use-plugin-store';
import { useThemeStore } from '@workbench/stores/use-theme-store';
import {
  formatCompactBadgeBalance,
  formatComputeAmount,
} from '../../../shared/billingDisplay';
import { haloT, type HaloLocale } from '../../../shared/i18n';
import { HaloAuthGate } from '../auth/HaloAuthGate';
import type { HaloWindowBridgeState } from '../commercial/registerHaloCommercial';
import { useHaloCommercialStore } from '../commercial/useHaloCommercialStore';

const SIDEBAR_STORAGE_KEY = 'halocanvas-sidebar-collapsed';
const RECENT_LIMIT = 5;

const DRAG_REGION_STYLE = { WebkitAppRegion: 'drag' } as CSSProperties;
const NO_DRAG_REGION_STYLE = { WebkitAppRegion: 'no-drag' } as CSSProperties;

/**
 * HaloCanvas (哈喽画布) Signature Brand Mark:
 * A tapered Solar Eclipse Halo (Halo + C) orbiting a floating rounded Spatial Canvas prism.
 * Pure solid fill geometry adapts cleanly across dark/light themes, 15px–48px scales, and CSS masks.
 */
export function HaloLogoMark({ size = 22 }: { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className="shrink-0"
      aria-hidden="true"
    >
      <path
        d="M51.25 19.11A23 23 0 1 0 51.25 44.89A18.2 18.2 0 1 1 51.25 19.11Z"
        fill="currentColor"
      />
      <path
        d="M37.3 21.3Q39.8 18.8 42.3 21.3L50.5 29.5Q53 32 50.5 34.5L42.3 42.7Q39.8 45.2 37.3 42.7L29.1 34.5Q26.6 32 29.1 29.5Z"
        fill="currentColor"
      />
    </svg>
  );
}

/**
 * Custom Frameless Window Controls (Minimize / Maximize-Restore / Close):
 * Crisp 10x10 geometric strokes matching Windows 11 & infinite-canvas monochrome tokens.
 */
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
  const btnSizeClass = compact ? 'h-8 w-10' : 'h-11 w-11';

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
  const { pathname, search } = useLocation();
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

  const sessions = useCreateSessionStore((s) => s.sessions);
  const sessionsHydrated = useCreateSessionStore((s) => s.hydrated);
  const activeSession = new URLSearchParams(search).get('session');

  const hasDesktopWindowControls =
    typeof window !== 'undefined' && typeof window.halo?.closeWindow === 'function';

  const [winState, setWinState] = useState<HaloWindowBridgeState>({
    isFullScreen: false,
    isMaximized: true,
  });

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
    const onPreferencesUpdated = () => {
      void hydrate();
    };
    const onOpenCommercial = (event: Event) => {
      const targetTab = (event as CustomEvent<string>).detail === 'packs' ? 'packs' : 'plans';
      setConfigDialogOpen?.(false);
      setModalOpen(true, targetTab);
    };
    const onSessionExpired = () => {
      setConfigDialogOpen?.(false);
      setModalOpen(false);
      void hydrate();
    };
    window.addEventListener('halocanvas:preferences-updated', onPreferencesUpdated);
    window.addEventListener('halocanvas:open-commercial', onOpenCommercial);
    window.addEventListener('halocanvas:session-expired', onSessionExpired);
    window.addEventListener('focus', onPreferencesUpdated);
    return () => {
      window.removeEventListener('halocanvas:preferences-updated', onPreferencesUpdated);
      window.removeEventListener('halocanvas:open-commercial', onOpenCommercial);
      window.removeEventListener('halocanvas:session-expired', onSessionExpired);
      window.removeEventListener('focus', onPreferencesUpdated);
    };
  }, [hydrate, setConfigDialogOpen, setModalOpen]);

  useEffect(() => {
    void useCreateSessionStore.getState().load();
  }, []);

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
        title: locale === 'en-US' ? 'Home' : '创作首页',
        icon: Home,
        active: pathname === '/',
      },
      {
        id: 'create',
        to: '/create',
        title: locale === 'en-US' ? 'Create' : '对话创作',
        icon: Sparkles,
        active: pathname.startsWith('/create'),
      },
      {
        id: 'canvas',
        to: '/canvas',
        title: locale === 'en-US' ? 'Canvas' : '无限画布',
        icon: LayoutGrid,
        active: pathname === '/canvas',
      },
      {
        id: 'studio',
        to: '/studio',
        title: locale === 'en-US' ? 'Studio' : '创作工坊',
        icon: Clapperboard,
        active: pathname.startsWith('/studio'),
      },
      {
        id: 'assets',
        to: '/assets',
        title: locale === 'en-US' ? 'Assets' : '我的资产',
        icon: Images,
        active: pathname.startsWith('/assets'),
      },
      {
        id: 'prompts',
        to: '/prompts',
        title: locale === 'en-US' ? 'Prompts' : '提示词库',
        icon: FileText,
        active: pathname.startsWith('/prompts'),
      },
    ],
    [locale, pathname],
  );

  const pluginPages = useMemo(() => {
    if (!binding) return [];
    return getPluginContributions(pages, binding)
      .filter(({ item, entry }) => Boolean(item.navigation) && item.id !== 'halo-studio' && entry.id !== 'builtin:halo-studio')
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

  const activeTitle = useMemo(() => {
    const matchedCore = coreNav.find((item) => item.active);
    if (matchedCore) return matchedCore.title;
    const matchedPlugin = pluginPages.find((item) => item.active);
    if (matchedPlugin) return matchedPlugin.title;
    return locale === 'en-US' ? 'HaloCanvas' : '哈喽画布';
  }, [coreNav, locale, pluginPages]);

  const activeCanvasTitle = useMemo(() => {
    const id = canvasMatch?.params.id;
    if (!id) return '';
    return projects.find((p) => p.id === id)?.title || (locale === 'en-US' ? 'Untitled Canvas' : '未命名画布');
  }, [canvasMatch?.params.id, locale, projects]);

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
          className="flex h-11 shrink-0 select-none items-center justify-between border-b border-border pl-4 pr-0"
        >
          <div className="inline-flex items-center gap-2 text-sm font-semibold tracking-tight">
            <HaloLogoMark size={20} />
            <span>{locale === 'en-US' ? 'HaloCanvas' : '哈喽画布'}</span>
          </div>
          {hasDesktopWindowControls && !winState.isFullScreen ? (
            <HaloWindowControls isMaximized={winState.isMaximized} onStateChange={setWinState} />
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
      <HaloAuthGate
        hasDesktopWindowControls={hasDesktopWindowControls}
        winState={winState}
        onWindowStateChange={setWinState}
      />
    );
  }

  return (
    <NavigationCatalogContext.Provider value={catalogEntries}>
      <div className="flex h-dvh overflow-hidden bg-background text-foreground">
        {!inCanvas && (
          <aside
            className={cn(
              'flex h-full shrink-0 flex-col overflow-hidden border-r border-border bg-foreground/[0.025] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
              collapsed ? 'w-16' : 'w-[220px]',
            )}
          >
            {/* Brand Header — aligned to h-11 fused titlebar; shows expand icon when collapsed */}
            <div
              style={DRAG_REGION_STYLE}
              className={cn(
                'flex h-11 shrink-0 select-none items-center gap-2 border-b border-border',
                collapsed ? 'justify-center' : 'justify-between px-3.5',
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
                    className="inline-flex min-w-0 items-center gap-2 whitespace-nowrap text-sm font-semibold tracking-tight text-foreground"
                  >
                    <HaloLogoMark size={20} />
                    <span className="truncate">{locale === 'en-US' ? 'HaloCanvas' : '哈喽画布'}</span>
                  </Link>
                  <button
                    type="button"
                    style={NO_DRAG_REGION_STYLE}
                    onClick={toggleSidebar}
                    aria-label="收起侧栏"
                    title="收起侧栏 (Ctrl+B)"
                    className="grid size-8 shrink-0 cursor-pointer place-items-center rounded-md text-muted-foreground transition hover:bg-foreground/[0.06] hover:text-foreground"
                  >
                    <PanelLeftClose className="size-4" />
                  </button>
                </>
              )}
            </div>

            {/* Quick Create Canvas Action + Main Navigation */}
            <div className="shrink-0 px-2 pt-2.5">
              <button
                type="button"
                onClick={handleCreateCanvas}
                aria-label={locale === 'en-US' ? 'New Canvas' : '新建画布'}
                title={locale === 'en-US' ? 'New Canvas' : '新建画布'}
                className={cn(
                  'flex h-9 w-full cursor-pointer items-center justify-center rounded-lg border border-border/80 bg-background text-sm font-medium text-foreground shadow-2xs transition-colors hover:border-foreground/25 hover:bg-foreground/[0.03]',
                  collapsed ? 'px-0' : 'gap-2 px-3',
                )}
              >
                <Plus className="size-4 shrink-0" />
                {!collapsed && <span className="truncate">{locale === 'en-US' ? 'New Canvas' : '新建画布'}</span>}
              </button>
            </div>

            <nav aria-label="主导航" className="shrink-0 space-y-1 px-2 pt-2">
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
                      collapsed ? 'justify-center px-0' : 'gap-2.5 px-3',
                      item.active && 'bg-foreground/[0.07] font-medium text-foreground',
                    )}
                  >
                    <Icon className="size-4 shrink-0" />
                    {!collapsed && <span className="truncate">{item.title}</span>}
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
                  {!collapsed && <span className="truncate">{p.title}</span>}
                </Link>
              ))}
            </nav>

            {/* Native History Sections (创作对话 + 画布历史) */}
            {!collapsed ? (
              <div className="thin-scrollbar mt-1 min-h-0 flex-1 overflow-y-auto px-2 pb-3">
                <section className="mt-4">
                  <div className="flex h-8 items-center justify-between px-2">
                    <h2 className="text-xs font-medium text-muted-foreground">
                      {locale === 'en-US' ? 'Conversations' : '创作对话'}
                    </h2>
                    <div className="flex items-center gap-1">
                      <Link
                        to="/create/history"
                        className="rounded px-1.5 py-0.5 text-xs text-muted-foreground transition hover:bg-foreground/[0.06] hover:text-foreground"
                      >
                        {locale === 'en-US' ? 'All' : '全部'}
                      </Link>
                      <Link
                        to="/create"
                        aria-label="进入创作"
                        title="进入创作"
                        className="grid size-6 place-items-center rounded text-muted-foreground transition hover:bg-foreground/[0.06] hover:text-foreground"
                      >
                        <Plus className="size-3.5" />
                      </Link>
                    </div>
                  </div>
                  <div className="space-y-0.5">
                    {!sessionsHydrated ? (
                      <p className="px-2 py-1.5 text-xs text-muted-foreground/60">加载中…</p>
                    ) : sessions.length > 0 ? (
                      sessions.slice(0, RECENT_LIMIT).map((session) => (
                        <Link
                          key={session.id}
                          to={`/create?session=${encodeURIComponent(session.id)}`}
                          className={cn(
                            'flex h-8 items-center gap-2 rounded-md px-2 text-sm text-muted-foreground transition hover:bg-foreground/[0.045] hover:text-foreground',
                            session.id === activeSession && 'bg-foreground/[0.07] font-medium text-foreground',
                          )}
                        >
                          <MessageSquare className="size-3.5 shrink-0 opacity-55" />
                          <span className="min-w-0 flex-1 truncate">{session.title || '新对话'}</span>
                        </Link>
                      ))
                    ) : (
                      <p className="px-2 py-1.5 text-xs text-muted-foreground/60">
                        {locale === 'en-US' ? 'No conversations' : '暂无对话'}
                      </p>
                    )}
                  </div>
                </section>

                <section className="mt-4">
                  <div className="flex h-8 items-center justify-between px-2">
                    <h2 className="text-xs font-medium text-muted-foreground">
                      {locale === 'en-US' ? 'Recent Canvases' : '画布历史'}
                    </h2>
                    <div className="flex items-center gap-1">
                      <Link
                        to="/canvas"
                        className="rounded px-1.5 py-0.5 text-xs text-muted-foreground transition hover:bg-foreground/[0.06] hover:text-foreground"
                      >
                        {locale === 'en-US' ? 'All' : '全部'}
                      </Link>
                      <button
                        type="button"
                        onClick={handleCreateCanvas}
                        aria-label="新建画布"
                        title="新建画布"
                        className="grid size-6 cursor-pointer place-items-center rounded text-muted-foreground transition hover:bg-foreground/[0.06] hover:text-foreground"
                      >
                        <Plus className="size-3.5" />
                      </button>
                    </div>
                  </div>
                  <div className="space-y-0.5">
                    {!projectsHydrated ? (
                      <p className="px-2 py-1.5 text-xs text-muted-foreground/60">加载中…</p>
                    ) : projects.length > 0 ? (
                      projects.slice(0, RECENT_LIMIT).map((project) => (
                        <Link
                          key={project.id}
                          to={`/canvas/${encodeURIComponent(project.id)}`}
                          className="flex h-8 items-center gap-2 rounded-md px-2 text-sm text-muted-foreground transition hover:bg-foreground/[0.045] hover:text-foreground"
                        >
                          <LayoutGrid className="size-3.5 shrink-0 opacity-55" />
                          <span className="min-w-0 flex-1 truncate">{project.title || '未命名画布'}</span>
                        </Link>
                      ))
                    ) : (
                      <p className="px-2 py-1.5 text-xs text-muted-foreground/60">
                        {locale === 'en-US' ? 'No canvases' : '暂无画布'}
                      </p>
                    )}
                  </div>
                </section>
              </div>
            ) : (
              <div className="flex-1" />
            )}

            {/* Bottom-Left Avatar, Membership Tier & Credits Popover Menu */}
            <div className="shrink-0 border-t border-border p-2">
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
                              <span className="truncate">{tierBadgeText(locale, planCode)}</span>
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
                      onSelect={() => openConfigDialog(false)}
                      className="flex cursor-pointer items-center justify-between gap-3 rounded-xl px-3.5 py-2.5 text-sm outline-none transition-colors data-highlighted:bg-foreground/[0.06]"
                    >
                      <span className="inline-flex items-center gap-3">
                        <Settings className="size-[18px] text-muted-foreground" />
                        <span>{locale === 'en-US' ? 'Settings' : '设置'}</span>
                      </span>
                      <span className="text-xs text-muted-foreground">Ctrl + ,</span>
                    </DropdownMenu.Item>

                    <DropdownMenu.Item
                      onSelect={() => setModalOpen(true, 'plans')}
                      className="flex cursor-pointer items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm outline-none transition-colors data-highlighted:bg-foreground/[0.06]"
                    >
                      <Crown className="size-[18px] text-muted-foreground" />
                      <span>{locale === 'en-US' ? 'Membership' : '会员中心'}</span>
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
        )}

        {/* Main Workspace Column — Fused Frameless Titlebar + Minimal Top-Right Actions + Window Controls */}
        <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
          {!inCanvas ? (
            <header
              style={DRAG_REGION_STYLE}
              className="flex h-11 shrink-0 select-none items-center justify-between gap-3 border-b border-border bg-background/90 pl-4 pr-0 backdrop-blur-xl"
            >
              <div className="min-w-0 flex-1 truncate text-xs font-medium text-muted-foreground">
                {activeTitle}
              </div>
              <div className="flex shrink-0 items-center" style={NO_DRAG_REGION_STYLE}>
                <div className="flex items-center gap-1 pr-2">
                  <button
                    type="button"
                    onClick={() => setModalOpen(true, 'packs')}
                    title={locale === 'en-US' ? 'Compute balance & membership' : '算力余额与会员中心'}
                    className="inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-full border border-border/80 bg-foreground/[0.03] px-2.5 text-xs font-medium tabular-nums text-foreground transition-colors hover:border-foreground/25 hover:bg-foreground/[0.06]"
                  >
                    {billingDisplay.mode === 'credits' ? (
                      <Zap className="size-3 text-amber-600 dark:text-amber-400" />
                    ) : null}
                    <span>{compactBalanceText}</span>
                    <span className="text-muted-foreground/50">·</span>
                    <span className="text-muted-foreground">{tierBadgeText(locale, planCode)}</span>
                  </button>

                  <button
                    type="button"
                    aria-label={locale === 'en-US' ? 'Toggle appearance' : '切换明暗主题'}
                    title={locale === 'en-US' ? 'Toggle appearance' : '切换明暗主题'}
                    onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
                    className="grid size-8 cursor-pointer place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
                  >
                    {theme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}
                  </button>

                  <button
                    type="button"
                    aria-label={locale === 'en-US' ? 'Settings' : '打开设置'}
                    title={locale === 'en-US' ? 'Settings (Ctrl+,)' : '设置 (Ctrl+,)'}
                    onClick={() => openConfigDialog(false)}
                    className="grid size-8 cursor-pointer place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
                  >
                    <Settings className="size-4" />
                  </button>

                  <UserStatusActions showConfig={false} />
                </div>
                {hasDesktopWindowControls && !winState.isFullScreen ? (
                  <HaloWindowControls
                    isMaximized={winState.isMaximized}
                    onStateChange={setWinState}
                  />
                ) : null}
              </div>
            </header>
          ) : hasDesktopWindowControls && !winState.isFullScreen ? (
            <header
              style={DRAG_REGION_STYLE}
              className="flex h-8 shrink-0 select-none items-center justify-between border-b border-border bg-background/95 pl-3.5 pr-0 text-xs text-muted-foreground"
            >
              <div className="flex min-w-0 items-center gap-2">
                <HaloLogoMark size={15} />
                <span className="font-medium text-foreground">
                  {locale === 'en-US' ? 'HaloCanvas' : '哈喽画布'}
                </span>
                <span className="opacity-40">/</span>
                <span className="truncate">{activeCanvasTitle}</span>
              </div>
              <HaloWindowControls
                compact
                isMaximized={winState.isMaximized}
                onStateChange={setWinState}
              />
            </header>
          ) : null}

          <div className="min-h-0 min-w-0 flex-1 overflow-hidden">{children}</div>
        </div>

        <StorageNotice>{(noticeOpen) => <AppConfigModal noticeOpen={noticeOpen} />}</StorageNotice>
        <CanvasMcpBridge />
        <AgentPanel />
      </div>
    </NavigationCatalogContext.Provider>
  );
}
