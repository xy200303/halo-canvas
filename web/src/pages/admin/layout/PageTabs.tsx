import { useEffect, useRef } from 'react';
import { useNavigate, useRouter, useSearch } from '@tanstack/react-router';
import { ContextMenu } from '@base-ui/react/context-menu';
import { useTranslation } from 'react-i18next';
import { Check, ChevronDown, X } from 'lucide-react';
import { useSidebar } from '@/components/ui/sidebar';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useTagsViewStore, type VisitedTag } from '@/stores/useTagsViewStore';
import { type AdminMenuItem, findBreadcrumbChain } from '@/router/adminMenus';
import { renderAdminMenuIcon } from '@/components/admin/SidebarMenuTree';

const actionClass =
  'flex cursor-pointer items-center rounded-md px-3 py-2 outline-none select-none data-[highlighted]:bg-muted';

export function PageTabs({
  nodes,
  paths,
  active,
}: {
  nodes: AdminMenuItem[];
  paths: string[];
  active: AdminMenuItem;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const router = useRouter();
  const search = useSearch({ from: '/_authenticated' });
  const { isMobile } = useSidebar();
  const ref = useRef<HTMLButtonElement>(null);
  const { tags, visitTag, closeTag, closeOthers } = useTagsViewStore();
  const focusOnClose = useRef(false);
  const home = paths[0] ?? '/dashboard';
  const currentTag = tags.find((tag) => tag.path === active.key);
  const pages = tags.flatMap((tag) => {
    const chain = findBreadcrumbChain(nodes, tag.path);
    const page = chain.at(-1);
    return page ? [{ tag, page, chain }] : [];
  });

  useEffect(() => {
    visitTag({ path: active.key, search }, paths);
    document.title = `${t(active.labelKey)} - ${t('brand.name')}`;
  }, [active, paths, search, t, visitTag]);

  useEffect(() => {
    if (focusOnClose.current && ref.current) {
      ref.current.focus({ preventScroll: true });
      focusOnClose.current = false;
    }
    if (!isMobile) {
      ref.current?.parentElement?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
  }, [tags, active.key, isMobile]);

  function open(tag: VisitedTag) {
    if (active.key !== tag.path) {
      void navigate({ to: tag.path, search: tag.search });
    }
  }

  function close(tag: VisitedTag) {
    focusOnClose.current = true;
    const next = closeTag(tag.path);
    if (active.key === tag.path) {
      if (next) {
        void navigate({ to: next.path, search: next.search });
      } else {
        void navigate({ to: home });
      }
    }
  }

  function keep(path: string) {
    closeOthers(path);
    const tab = tags.find((tag) => tag.path === path);
    if (tab) open(tab);
  }

  function reset() {
    closeOthers(home);
    void navigate({ to: home });
  }

  return (
    <nav className="flex min-w-0 flex-1 items-center gap-1 bg-card py-1" aria-label={t('common.openTabs')}>
      <div
        className={
          isMobile
            ? 'hidden'
            : 'flex min-w-0 flex-1 items-center gap-1 overflow-x-auto py-0.5 [scrollbar-width:thin]'
        }
      >
        {!isMobile &&
          pages.map(({ tag, page, chain }) => {
            const current = tag.path === active.key;
            const title = t(page.labelKey);
            return (
              <ContextMenu.Root key={tag.path}>
                <ContextMenu.Trigger
                  render={
                    <div
                      data-active={current}
                      title={chain.map((node) => t(node.labelKey)).join(' / ')}
                      className="flex max-w-full shrink-0 items-center rounded-lg text-muted-foreground transition-colors hover:bg-muted/70 hover:text-foreground data-[active=true]:bg-muted data-[active=true]:font-medium data-[active=true]:text-foreground"
                    />
                  }
                >
                  <Button
                    variant="ghost"
                    ref={current ? ref : undefined}
                    className="min-w-0 max-w-52 shrink gap-2 px-2.5 text-sm [font-weight:inherit] text-inherit hover:bg-transparent hover:text-inherit focus-visible:ring-inset active:scale-100 pointer-fine:min-h-9 [&_svg]:size-4"
                    aria-current={current ? 'page' : undefined}
                    onPointerEnter={() => {
                      if (!current) {
                        void router.preloadRoute({ to: tag.path, search: tag.search }).catch(() => undefined);
                      }
                    }}
                    onClick={() => open(tag)}
                    onKeyDown={(event) => {
                      if (tag.path !== home && (event.key === 'Delete' || event.key === 'Backspace')) {
                        event.preventDefault();
                        close(tag);
                      }
                    }}
                  >
                    {renderAdminMenuIcon(page.icon)}
                    <span className="truncate">{title}</span>
                  </Button>
                  {tag.path !== home && (
                    <Button
                      size="icon"
                      variant="ghost"
                      aria-label={`${t('common.closeTab')} ${title}`}
                      className="rounded-md text-muted-foreground hover:bg-background hover:text-foreground focus-visible:ring-inset pointer-fine:mr-1 pointer-fine:size-6"
                      onClick={() => close(tag)}
                    >
                      <X className="size-3.5" />
                    </Button>
                  )}
                </ContextMenu.Trigger>
                <ContextMenu.Portal>
                  <ContextMenu.Positioner className="outline-none">
                    <ContextMenu.Popup
                      data-slot="floating-content"
                      className="max-h-[var(--available-height)] min-w-36 overflow-y-auto overscroll-contain rounded-xl border border-solid border-border/90 bg-popover p-1 font-sans text-sm text-popover-foreground shadow-floating outline-none"
                    >
                      <ContextMenu.Item className={actionClass} onClick={() => keep(tag.path)}>
                        {t('tabs.closeOthers')}
                      </ContextMenu.Item>
                      <ContextMenu.Item className={actionClass} onClick={reset}>
                        {t('tabs.closeAll')}
                      </ContextMenu.Item>
                    </ContextMenu.Popup>
                  </ContextMenu.Positioner>
                </ContextMenu.Portal>
              </ContextMenu.Root>
            );
          })}
      </div>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size={isMobile ? 'default' : 'icon'}
              ref={isMobile ? ref : undefined}
              className={isMobile ? 'min-w-0 max-w-full gap-1 px-1.5 text-foreground' : 'pointer-fine:size-8'}
              aria-label={isMobile ? `${t(active.labelKey)} · ${t('common.openTabs')}` : t('common.openTabs')}
              title={t('common.openTabs')}
            />
          }
        >
          {isMobile && <span className="truncate font-semibold">{t(active.labelKey)}</span>}
          <ChevronDown />
        </DropdownMenuTrigger>
        <DropdownMenuContent align={isMobile ? 'start' : 'end'} className="min-w-48 max-w-72">
          {pages.map(({ tag, page }) => (
            <DropdownMenuItem
              key={tag.path}
              onClick={() => open(tag)}
              aria-current={tag.path === active.key ? 'page' : undefined}
            >
              {renderAdminMenuIcon(page.icon)}
              <span className="min-w-0 flex-1 truncate">{t(page.labelKey)}</span>
              {tag.path === active.key && <Check className="text-primary" />}
            </DropdownMenuItem>
          ))}
          <DropdownMenuSeparator />
          {isMobile && currentTag && currentTag.path !== home && (
            <DropdownMenuItem onClick={() => close(currentTag)}>
              <X />
              {t('common.closeTab')}
            </DropdownMenuItem>
          )}
          <DropdownMenuItem onClick={() => keep(active.key)}>{t('tabs.closeOthers')}</DropdownMenuItem>
          <DropdownMenuItem onClick={reset}>{t('tabs.closeAll')}</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </nav>
  );
}
