import { type ReactNode, useEffect, useState } from 'react';
import {
  ChevronRight,
  ExternalLink,
  Languages,
  LogOut,
  Maximize,
  Minimize,
  Moon,
  Settings,
  Sun,
  UserRound,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from '@tanstack/react-router';
import { toast } from 'sonner';
import { adminRequest } from '@/api/client';
import { PaletteMenu } from '@/components/common/PaletteMenu';
import { useAdminStore } from '@/stores/useAdminStore';
import { useTagsViewStore } from '@/stores/useTagsViewStore';
import type { AdminMenuItem } from '@/router/adminMenus';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { SidebarTrigger, useSidebar } from '@/components/ui/sidebar';

interface AdminHeaderProps {
  chain: AdminMenuItem[];
  tabs?: ReactNode;
  onPersonal: () => void;
  onSettings: () => void;
  onPreloadModals?: () => void;
}

const itemClass = 'gap-3 pointer-fine:min-h-9 [&_svg]:text-muted-foreground';

export function AdminHeader({ chain, tabs, onPersonal, onSettings, onPreloadModals }: AdminHeaderProps) {
  const { t } = useTranslation();
  const { isMobile } = useSidebar();
  const navigate = useNavigate();
  const rawName = useAdminStore((s) => s.name);
  const phone = useAdminStore((s) => s.phone);
  const avatar = useAdminStore((s) => s.avatarUrl);
  const signature = useAdminStore((s) => s.signature);
  const role = useAdminStore((s) => s.role);
  const name = rawName || phone || 'Admin';
  const locale = useAdminStore((s) => s.locale);
  const setLocale = useAdminStore((s) => s.setLocale);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const toggleColorScheme = useAdminStore((s) => s.toggleColorScheme);
  const clearAuth = useAdminStore((s) => s.clearAuth);
  const resetTags = useTagsViewStore((s) => s.resetTags);
  const [fullscreen, setFullscreen] = useState(() => typeof document !== 'undefined' && !!document.fullscreenElement);

  useEffect(() => {
    const update = () => setFullscreen(!!document.fullscreenElement);
    document.addEventListener('fullscreenchange', update);
    return () => document.removeEventListener('fullscreenchange', update);
  }, []);

  async function toggleFullscreen() {
    try {
      if (document.fullscreenElement) await document.exitFullscreen();
      else await document.documentElement.requestFullscreen();
    } catch {
      toast.error(t('common.actionFailed'));
    }
  }

  async function handleLogout() {
    try {
      await adminRequest('/admin/api/v1/auth/logout', { method: 'POST', skipUnauthorizedHook: true });
    } catch {
      // ignore network/session logout failure
    } finally {
      clearAuth();
      resetTags();
      void navigate({ to: '/login', replace: true });
    }
  }

  const maskedPhone = phone?.replace(/^(\d{3})\d{4}(\d{4})$/, '$1****$2');
  const metaLine = [maskedPhone, role].filter(Boolean).join(' · ');
  const initial = Array.from(name)[0] ?? '?';

  return (
    <header className="flex min-h-14 shrink-0 items-center gap-1 border-0 border-b border-solid border-border bg-card px-2 max-[360px]:gap-0 max-[360px]:px-1 md:min-h-16 md:gap-4 md:px-5">
      {isMobile && <SidebarTrigger />}
      <nav
        aria-label={t('brand.consoleTitle')}
        className={tabs ? 'sr-only' : 'flex min-w-0 flex-1 items-center gap-2'}
      >
        {chain.map((item, i) => (
          <span
            key={item.key}
            className="flex min-w-0 items-center gap-2 text-[0.8125rem] text-muted-foreground last:font-medium last:text-foreground"
          >
            {i > 0 && <ChevronRight className="size-3.5 shrink-0 text-muted-foreground" />}
            <span className="truncate" aria-current={i === chain.length - 1 ? 'page' : undefined}>
              {t(item.labelKey)}
            </span>
          </span>
        ))}
      </nav>
      {tabs}
      <div className="ml-auto flex shrink-0 items-center md:gap-0.5 md:border-0 md:border-l md:border-solid md:border-border md:pl-3">
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                size="icon"
                variant="ghost"
                className="pointer-fine:size-9"
                aria-label={t('common.switchLang')}
                title={t('common.switchLang')}
              />
            }
          >
            <Languages />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="min-w-36">
            <DropdownMenuRadioGroup
              value={locale}
              onValueChange={(value) => setLocale(value === 'zh-CN' ? 'zh-CN' : 'en-US')}
            >
              <DropdownMenuRadioItem value="zh-CN">{t('common.langZh')}</DropdownMenuRadioItem>
              <DropdownMenuRadioItem value="en-US">{t('common.langEn')}</DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenu>
        <PaletteMenu />
        <Button
          variant="ghost"
          size="icon"
          className="pointer-fine:size-9"
          onClick={toggleColorScheme}
          aria-label={t('common.switchTheme')}
          title={t(colorScheme === 'light' ? 'common.darkMode' : 'common.lightMode')}
        >
          {colorScheme === 'light' ? <Moon /> : <Sun />}
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="hidden md:inline-flex pointer-fine:size-9"
          onClick={() => void toggleFullscreen()}
          aria-label={t('common.fullscreen')}
          title={t('common.fullscreen')}
        >
          {fullscreen ? <Minimize /> : <Maximize />}
        </Button>
        <DropdownMenu
          onOpenChange={(open) => {
            if (open) onPreloadModals?.();
          }}
        >
          <DropdownMenuTrigger
            render={
              <Button
                variant="ghost"
                size="icon"
                data-account-trigger=""
                className="ml-0.5 rounded-lg lg:ml-2 lg:w-auto lg:gap-2 lg:px-1.5 pointer-fine:h-10 lg:pointer-fine:w-auto"
                aria-label={name}
                onPointerEnter={onPreloadModals}
              />
            }
          >
            <span className="relative grid size-8 shrink-0 place-items-center overflow-hidden rounded-full bg-accent text-[0.8125rem] font-semibold text-primary ring-1 ring-primary/15">
              {initial}
              {avatar && (
                <img
                  key={avatar}
                  src={avatar}
                  alt=""
                  referrerPolicy="no-referrer"
                  className="absolute inset-0 size-full bg-muted object-cover"
                  onError={(event) => {
                    event.currentTarget.hidden = true;
                  }}
                />
              )}
            </span>
            <span className="hidden max-w-36 shrink-0 text-start leading-tight lg:grid">
              <span className="truncate text-[0.8125rem] font-semibold text-foreground">{name}</span>
              {role && <span className="mt-0.5 truncate text-xs text-muted-foreground">{role}</span>}
            </span>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="min-w-56 max-w-72 rounded-2xl p-1.5">
            <div className="flex items-center gap-2.5 px-2.5 py-2">
              <span className="relative grid size-9 shrink-0 place-items-center overflow-hidden rounded-full bg-accent text-sm font-semibold text-primary ring-1 ring-primary/15">
                {initial}
                {avatar && (
                  <img
                    key={avatar}
                    src={avatar}
                    alt=""
                    referrerPolicy="no-referrer"
                    className="absolute inset-0 size-full bg-muted object-cover"
                    onError={(event) => {
                      event.currentTarget.hidden = true;
                    }}
                  />
                )}
              </span>
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-semibold text-foreground" title={name}>
                  {name}
                </div>
                {metaLine && (
                  <div className="mt-0.5 truncate text-xs text-muted-foreground tabular-nums" title={metaLine}>
                    {metaLine}
                  </div>
                )}
                {signature && (
                  <div className="mt-0.5 truncate text-xs text-muted-foreground" title={signature}>
                    {signature}
                  </div>
                )}
              </div>
            </div>
            <DropdownMenuSeparator className="mx-1.5" />
            <DropdownMenuItem className={itemClass} onClick={onPersonal}>
              <UserRound aria-hidden="true" />
              {t('personalCenter.title')}
            </DropdownMenuItem>
            <DropdownMenuItem className={itemClass} onClick={onSettings}>
              <Settings aria-hidden="true" />
              {t('settingsModal.title')}
            </DropdownMenuItem>
            <DropdownMenuItem
              className={itemClass}
              onClick={() => window.open('/', '_blank', 'noopener,noreferrer')}
            >
              <ExternalLink aria-hidden="true" />
              {t('common.openOfficialSite')}
            </DropdownMenuItem>
            <DropdownMenuSeparator className="mx-1.5" />
            <DropdownMenuItem
              className="gap-3 text-destructive data-[highlighted]:bg-destructive/10 pointer-fine:min-h-9"
              onClick={() => void handleLogout()}
            >
              <LogOut aria-hidden="true" />
              {t('common.logout')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </header>
  );
}
