// Adapted from shadcn-admin src/components/layout/nav-group.tsx (MIT, commit de00d9aecf83d50a2aba9770fdf25c4811b39281). See THIRD_PARTY_NOTICES.md.
import {
  BellIcon,
  BookIcon,
  BookOpenIcon,
  BotIcon,
  ChevronDown,
  CircleDollarSignIcon,
  ClipboardCheckIcon,
  CloudUploadIcon,
  CrownIcon,
  FileTextIcon,
  GaugeIcon,
  GiftIcon,
  IdCardIcon,
  KeyRoundIcon,
  LayoutGridIcon,
  LockKeyholeIcon,
  MonitorIcon,
  SettingsIcon,
  ShieldCheckIcon,
  SlidersHorizontalIcon,
  SparklesIcon,
  UsersRoundIcon,
  WalletIcon,
  ZapIcon,
} from 'lucide-react';
import { type ReactNode, useEffect, useState } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { cn } from '@/lib/utils';
import { normalizeAppPathname } from '@/router/router';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from '@/components/ui/sidebar';
import type { AdminIconKey, AdminMenuItem } from '@/router/adminMenus';

const ADMIN_ICON_REGISTRY: Record<AdminIconKey, ReactNode> = {
  dashboard: <GaugeIcon />,
  billing: <CircleDollarSignIcon />,
  crown: <CrownIcon />,
  thunderbolt: <ZapIcon />,
  idcard: <IdCardIcon />,
  wallet: <WalletIcon />,
  gift: <GiftIcon />,
  'account-book': <BookOpenIcon />,
  models: <BotIcon />,
  appstore: <LayoutGridIcon />,
  key: <KeyRoundIcon />,
  monitor: <MonitorIcon />,
  content: <SparklesIcon />,
  'file-text': <FileTextIcon />,
  safety: <ShieldCheckIcon />,
  notification: <BellIcon />,
  'cloud-upload': <CloudUploadIcon />,
  system: <SettingsIcon />,
  team: <UsersRoundIcon />,
  lock: <LockKeyholeIcon />,
  book: <BookIcon />,
  audit: <ClipboardCheckIcon />,
  sliders: <SlidersHorizontalIcon />,
};

export function renderAdminMenuIcon(iconKey: AdminIconKey): ReactNode {
  return ADMIN_ICON_REGISTRY[iconKey] ?? <GaugeIcon />;
}

export function SidebarMenuTree({
  nodes,
  title,
}: {
  nodes: readonly AdminMenuItem[];
  title?: string;
}) {
  const { t } = useTranslation();
  const { state, isMobile } = useSidebar();
  const rawPathname = useLocation({ select: (location) => location.pathname });
  const pathname = normalizeAppPathname(rawPathname);
  const activeGroup = nodes.find((node) => node.children?.length && checkIsActive(pathname, node))?.key ?? '';
  const [openGroup, setOpenGroup] = useState<string>(activeGroup);

  useEffect(() => {
    if (activeGroup) setOpenGroup(activeGroup);
  }, [activeGroup]);

  return (
    <SidebarGroup className="pt-4">
      {title && <SidebarGroupLabel>{title}</SidebarGroupLabel>}
      <nav aria-label={t('brand.name')} className="px-1 group-data-[collapsible=icon]:px-0">
        <SidebarMenu className="gap-1">
          {nodes.map((node) => {
            if (!node.children?.length) {
              return <SidebarMenuLink key={node.key} node={node} pathname={pathname} />;
            }
            if (state === 'collapsed' && !isMobile) {
              return <SidebarMenuCollapsedDropdown key={node.key} node={node} pathname={pathname} />;
            }
            return (
              <SidebarMenuCollapsible
                key={node.key}
                node={node}
                pathname={pathname}
                open={openGroup === node.key}
                onOpenChange={(nextOpen) => setOpenGroup(nextOpen ? node.key : '')}
              />
            );
          })}
        </SidebarMenu>
      </nav>
    </SidebarGroup>
  );
}

function SidebarMenuLink({ node, pathname }: { node: AdminMenuItem; pathname: string }) {
  const { t } = useTranslation();
  const { setOpenMobile } = useSidebar();
  const title = t(node.labelKey);

  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        render={
          <Link
            to={node.key}
            activeOptions={{ exact: true, includeSearch: false }}
            onClick={() => setOpenMobile(false)}
          />
        }
        isActive={checkIsActive(pathname, node)}
        tooltip={title}
      >
        {renderAdminMenuIcon(node.icon)}
        <span>{title}</span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}

function SidebarMenuCollapsible({
  node,
  pathname,
  open,
  onOpenChange,
}: {
  node: AdminMenuItem;
  pathname: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const { setOpenMobile } = useSidebar();
  const title = t(node.labelKey);
  const childActive = checkIsActive(pathname, node);

  return (
    <Collapsible
      render={<SidebarMenuItem />}
      open={open}
      onOpenChange={onOpenChange}
      className="group/collapsible"
    >
      <CollapsibleTrigger
        render={
          <SidebarMenuButton
            tooltip={title}
            className={cn(childActive && 'font-semibold text-primary [&>svg]:text-primary hover:text-primary')}
          />
        }
      >
        {renderAdminMenuIcon(node.icon)}
        <span className="min-w-0 truncate">{title}</span>
        <ChevronDown className="ms-auto size-4 transition-transform duration-200 ease-out motion-reduce:transition-none group-data-[collapsible=icon]:hidden group-data-[open]/collapsible:rotate-180" />
      </CollapsibleTrigger>
      <CollapsibleContent>
        <SidebarMenuSub className="ml-5 gap-0.5 border-0 border-l border-solid border-sidebar-border py-0.5 pr-0 pl-2">
          {node.children?.map((subItem) => {
            const subTitle = t(subItem.labelKey);
            return (
              <SidebarMenuSubItem key={subItem.key}>
                <SidebarMenuSubButton
                  className="gap-2.5 data-[active=true]:font-medium"
                  render={
                    <Link
                      to={subItem.key}
                      activeOptions={{ exact: true, includeSearch: false }}
                      onClick={() => setOpenMobile(false)}
                    />
                  }
                  isActive={checkIsActive(pathname, subItem)}
                >
                  {renderAdminMenuIcon(subItem.icon)}
                  <span>{subTitle}</span>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            );
          })}
        </SidebarMenuSub>
      </CollapsibleContent>
    </Collapsible>
  );
}

function SidebarMenuCollapsedDropdown({ node, pathname }: { node: AdminMenuItem; pathname: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const title = t(node.labelKey);

  return (
    <SidebarMenuItem>
      <DropdownMenu open={open} onOpenChange={setOpen}>
        <DropdownMenuTrigger
          render={
            <SidebarMenuButton
              tooltip={open ? undefined : title}
              isActive={checkIsActive(pathname, node)}
            />
          }
        >
          {renderAdminMenuIcon(node.icon)}
          <span>{title}</span>
        </DropdownMenuTrigger>
        <DropdownMenuContent side="right" align="start" sideOffset={4}>
          <DropdownMenuLabel>{title}</DropdownMenuLabel>
          <DropdownMenuSeparator />
          {node.children?.map((sub) => {
            const subTitle = t(sub.labelKey);
            const subActive = checkIsActive(pathname, sub);
            return (
              <DropdownMenuItem
                key={sub.key}
                render={
                  <Link
                    to={sub.key}
                    activeOptions={{ exact: true, includeSearch: false }}
                  />
                }
                className={cn(
                  'text-inherit no-underline pointer-fine:min-h-9',
                  subActive && 'bg-accent font-medium text-accent-foreground',
                )}
              >
                {renderAdminMenuIcon(sub.icon)}
                <span className="max-w-52 text-wrap">{subTitle}</span>
              </DropdownMenuItem>
            );
          })}
        </DropdownMenuContent>
      </DropdownMenu>
    </SidebarMenuItem>
  );
}

function checkIsActive(pathname: string, node: AdminMenuItem): boolean {
  if (pathname === node.key) return true;
  if (node.children?.length) {
    return node.children.some((child) => checkIsActive(pathname, child));
  }
  return pathname.startsWith(node.key + '/');
}
