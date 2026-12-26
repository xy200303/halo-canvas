import { useEffect, useRef } from 'react';
import { useNavigate, useRouter, useSearch } from '@tanstack/react-router';
import { ContextMenu } from '@base-ui/react/context-menu';
import { useTranslation } from 'react-i18next';
import { ChevronDown, X } from 'lucide-react';
import { motion } from 'motion/react';
import { Button } from '@/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { useTagsViewStore, type VisitedTag } from '@/stores/useTagsViewStore';
import { type AdminMenuItem, findBreadcrumbChain } from '@/router/adminMenus';
import { renderAdminMenuIcon } from '@/components/admin/SidebarMenuTree';

const actionClass = 'flex cursor-pointer items-center rounded-md px-3 py-2 outline-none select-none data-[highlighted]:bg-muted';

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
  const ref = useRef<HTMLButtonElement>(null);
  const { tags, visitTag, closeTag, closeOthers } = useTagsViewStore();
  const focusOnClose = useRef(false);
  const home = paths[0] ?? '/dashboard';

  useEffect(() => {
    visitTag({ path: active.key, search }, paths);
    document.title = `${t(active.labelKey)} - ${t('brand.name')}`;
  }, [active, paths, search, t, visitTag]);

  useEffect(() => {
    if (focusOnClose.current && ref.current) {
      ref.current.focus({ preventScroll: true });
      focusOnClose.current = false;
    }
    ref.current?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }, [tags, active.key]);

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
    <nav
      className="flex min-w-0 shrink-0 items-center border-0 border-b border-solid border-border/80 bg-muted/25 px-2 md:px-5"
      aria-label={t('common.openTabs')}
    >
      <div className="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto [scrollbar-width:thin]">
        {tags.map((tag) => {
          const page = findBreadcrumbChain(nodes, tag.path).at(-1);
          if (!page) return null;
          const current = tag.path === active.key;
          const title = t(page.labelKey);
          return (
            <ContextMenu.Root key={tag.path}>
              <ContextMenu.Trigger
                render={
                  <div
                    data-active={current}
                    className="relative flex shrink-0 items-center text-muted-foreground transition-colors hover:text-foreground data-[active=true]:font-medium data-[active=true]:text-primary"
                  />
                }
              >
                <Button
                  variant="ghost"
                  ref={current ? ref : undefined}
                  className="gap-2 rounded-none px-2.5 text-[0.8125rem] font-[inherit] text-inherit hover:bg-transparent focus-visible:ring-inset active:scale-100 pointer-fine:min-h-9.5 [&_svg]:size-3.5"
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
                  {title}
                </Button>
                {tag.path !== home && (
                  <Button
                    size="icon"
                    variant="ghost"
                    aria-label={`${t('common.closeTab')} ${title}`}
                    className="rounded-md text-muted-foreground/75 hover:bg-muted hover:text-foreground pointer-fine:mr-1 pointer-fine:size-5.5"
                    onClick={() => close(tag)}
                  >
                    <X className="size-3" />
                  </Button>
                )}
                {current && (
                  <motion.span
                    layoutId="admin-page-tabs-indicator"
                    transition={{ type: 'spring', stiffness: 520, damping: 40 }}
                    className="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 rounded-full bg-primary"
                  />
                )}
              </ContextMenu.Trigger>
              <ContextMenu.Portal>
                <ContextMenu.Positioner className="z-[1150] outline-none">
                  <ContextMenu.Popup
                    data-slot="floating-content"
                    className="min-w-36 rounded-xl border border-solid border-border/90 bg-popover p-1 font-sans text-sm text-popover-foreground shadow-lg outline-none"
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
          render={<Button variant="ghost" size="icon" className="pointer-fine:size-8" aria-label={t('common.openTabs')} />}
        >
          <ChevronDown />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-36">
          <DropdownMenuItem onClick={() => keep(active.key)}>{t('tabs.closeOthers')}</DropdownMenuItem>
          <DropdownMenuItem onClick={reset}>{t('tabs.closeAll')}</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </nav>
  );
}
