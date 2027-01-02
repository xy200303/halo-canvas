// Adapted from shadcn-admin src/components/layout/app-sidebar.tsx & app-title.tsx (MIT, commit de00d9aecf83d50a2aba9770fdf25c4811b39281). See THIRD_PARTY_NOTICES.md.
import { Link } from '@tanstack/react-router';
import { ExternalLink } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@/lib/utils';
import { SidebarMenuTree } from '@/components/admin/SidebarMenuTree';
import { HaloAdminLogo } from '@/components/HaloAdminLogo';
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  SidebarSeparator,
  SidebarTrigger,
  useSidebar,
} from '@/components/ui/sidebar';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import type { AdminMenuItem } from '@/router/adminMenus';

export function AppSidebar({ nodes, home }: { nodes: AdminMenuItem[]; home: string }) {
  const { t } = useTranslation();
  const { isMobile, state, setOpenMobile } = useSidebar();
  const collapsed = !isMobile && state === 'collapsed';

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        {collapsed ? (
          <div className="flex h-12 items-center justify-center">
            <Tooltip>
              <TooltipTrigger
                render={<SidebarTrigger className="size-8 text-sidebar-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground" />}
              />
              <TooltipContent side="right" align="center">
                {t('common.toggleSidebar')}
              </TooltipContent>
            </Tooltip>
          </div>
        ) : (
          <div className="flex h-12 items-center justify-between gap-1">
            <Link
              to={home}
              aria-label={t('brand.name')}
              onClick={() => setOpenMobile(false)}
              className={cn(
                'flex min-w-0 flex-1 items-center gap-2.5 rounded-lg px-2 py-1.5 text-sidebar-foreground no-underline outline-hidden ring-sidebar-ring transition-colors hover:bg-sidebar-accent focus-visible:ring-2',
                isMobile && 'me-9',
              )}
            >
              <div className="flex size-7 shrink-0 items-center justify-center">
                <HaloAdminLogo size={26} />
              </div>
              <span className="truncate text-base font-semibold tracking-tight text-foreground">{t('brand.name')}</span>
            </Link>
            {!isMobile && (
              <Tooltip>
                <TooltipTrigger
                  render={<SidebarTrigger className="shrink-0 text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground" />}
                />
                <TooltipContent side="right" align="center">
                  {t('common.toggleSidebar')}
                </TooltipContent>
              </Tooltip>
            )}
          </div>
        )}
      </SidebarHeader>
      <SidebarContent>
        <SidebarMenuTree nodes={nodes} />
      </SidebarContent>
      <SidebarSeparator />
      <SidebarFooter className="p-3 group-data-[collapsible=icon]:p-2">
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              render={<a href="/" target="_blank" rel="noreferrer" />}
              tooltip={t('common.openOfficialSite')}
            >
              <ExternalLink />
              <span>{t('common.openOfficialSite')}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  );
}
