import {
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react';
import { useTranslation } from 'react-i18next';
import {
  Check,
  ChevronDown,
  ChevronRight,
  ChevronsDownUp,
  ChevronsUpDown,
  Folder,
  FolderOpen,
  Inbox,
  LoaderCircle,
  Search,
  X,
} from 'lucide-react';
import { cn } from '@/lib/utils';
import { Button } from './button';
import { Input } from './input';
import { Popover, PopoverContent, PopoverTrigger } from './popover';
import {
  collectBranchIds,
  countTreeNodes,
  filterTree,
  findAncestorIds,
  findNodePathLabels,
  findTreeNode,
  flattenVisibleTree,
  type TreeItemBase,
} from './tree-utils';

export interface TreeNode<T = unknown> extends TreeItemBase<T> {
  icon?: ReactNode;
  badge?: ReactNode;
  children?: TreeNode<T>[];
}

export interface TreeAllOption {
  label: string;
  icon?: ReactNode;
  badge?: ReactNode;
}

export interface TreeViewProps<T = unknown> {
  nodes: readonly TreeNode<T>[];
  value: string;
  onValueChange: (id: string, node?: TreeNode<T>) => void;
  ariaLabel: string;
  searchable?: boolean;
  searchPlaceholder?: string;
  allowDeselect?: boolean;
  allOption?: TreeAllOption;
  defaultExpandDepth?: number;
  loading?: boolean;
  emptyText?: string;
  emptySearchText?: string;
  renderIcon?: (node: TreeNode<T>, state: { expanded: boolean; selected: boolean; hasChildren: boolean }) => ReactNode;
  showDefaultIcons?: boolean;
  showExpandAllToggle?: boolean;
  maxHeightClassName?: string;
  className?: string;
}

function highlightMatch(text: string, rawKeyword: string): ReactNode {
  const keyword = rawKeyword.trim();
  if (!keyword) return text;
  const lower = text.toLowerCase();
  const target = keyword.toLowerCase();
  const idx = lower.indexOf(target);
  if (idx < 0) return text;
  return (
    <>
      {text.slice(0, idx)}
      <mark className="rounded-xs bg-primary/15 px-0.5 font-medium text-primary not-italic">
        {text.slice(idx, idx + keyword.length)}
      </mark>
      {text.slice(idx + keyword.length)}
    </>
  );
}

function collectInitialCollapsed<T>(nodes: readonly TreeNode<T>[], defaultExpandDepth: number): Set<string> {
  const collapsed = new Set<string>();
  function walk(list: readonly TreeNode<T>[], depth: number) {
    for (const node of list) {
      if (node.children && node.children.length > 0) {
        if (depth >= defaultExpandDepth) collapsed.add(node.id);
        walk(node.children, depth + 1);
      }
    }
  }
  walk(nodes, 0);
  return collapsed;
}

export function TreeView<T = unknown>({
  nodes,
  value,
  onValueChange,
  ariaLabel,
  searchable = true,
  searchPlaceholder,
  allowDeselect = false,
  allOption,
  defaultExpandDepth = 1,
  loading = false,
  emptyText,
  emptySearchText,
  renderIcon,
  showDefaultIcons = true,
  showExpandAllToggle = true,
  maxHeightClassName = 'max-h-72 xl:max-h-[65vh]',
  className,
}: TreeViewProps<T>) {
  const { t } = useTranslation();
  const baseId = useId();
  const treeRef = useRef<HTMLUListElement | null>(null);
  const [search, setSearch] = useState('');
  const [hasInitNodes, setHasInitNodes] = useState(() => nodes.length > 0);
  const [collapsed, setCollapsed] = useState<Set<string>>(() => collectInitialCollapsed(nodes, defaultExpandDepth));
  const [userCollapsed, setUserCollapsed] = useState<Set<string>>(() => new Set());
  const [focusedId, setFocusedId] = useState<string>(value || (allOption ? '__all__' : nodes[0]?.id ?? ''));

  if (!hasInitNodes && nodes.length > 0) {
    setHasInitNodes(true);
    setCollapsed(collectInitialCollapsed(nodes, defaultExpandDepth));
    if (!focusedId) {
      setFocusedId(value || (allOption ? '__all__' : nodes[0]?.id ?? ''));
    }
  }

  const keyword = search.trim();
  const allBranchIds = useMemo(() => collectBranchIds(nodes), [nodes]);
  const treeHasBranches = allBranchIds.length > 0;

  const selectedAncestors = useMemo(
    () => new Set(value ? findAncestorIds(nodes, value) : []),
    [nodes, value],
  );

  const filteredNodes = useMemo(
    () => (keyword ? (filterTree(nodes, keyword) as TreeNode<T>[]) : nodes),
    [nodes, keyword],
  );

  const isExpanded = (id: string) =>
    Boolean(keyword) || !collapsed.has(id) || (selectedAncestors.has(id) && !userCollapsed.has(id));
  const allExpanded =
    treeHasBranches &&
    allBranchIds.every((id) => !collapsed.has(id) || (selectedAncestors.has(id) && !userCollapsed.has(id)));

  const visibleEntries = useMemo(
    () =>
      flattenVisibleTree(
        filteredNodes,
        (id) => Boolean(keyword) || !collapsed.has(id) || (selectedAncestors.has(id) && !userCollapsed.has(id)),
      ),
    [filteredNodes, collapsed, keyword, selectedAncestors, userCollapsed],
  );

  const showAllRow = Boolean(allOption && !keyword && nodes.length > 0);

  const focusOrder = useMemo(() => {
    const ids = visibleEntries.map((entry) => entry.node.id);
    return showAllRow ? ['__all__', ...ids] : ids;
  }, [visibleEntries, showAllRow]);

  const activeFocusId = focusOrder.includes(focusedId)
    ? focusedId
    : value && focusOrder.includes(value)
      ? value
      : focusOrder[0] ?? '';

  function focusTreeItem(targetId: string) {
    setFocusedId(targetId);
    requestAnimationFrame(() => {
      const el = treeRef.current?.querySelector<HTMLElement>(`[data-tree-id="${CSS.escape(targetId)}"]`);
      el?.focus();
    });
  }

  function toggleBranch(id: string) {
    if (keyword) return;
    const willCollapse = isExpanded(id);
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (willCollapse) next.add(id);
      else next.delete(id);
      return next;
    });
    setUserCollapsed((prev) => {
      const next = new Set(prev);
      if (willCollapse) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  function toggleExpandAll() {
    if (allExpanded) {
      setCollapsed(new Set(allBranchIds));
      setUserCollapsed(new Set(allBranchIds));
    } else {
      setCollapsed(new Set());
      setUserCollapsed(new Set());
    }
  }

  function selectItem(node: TreeNode<T>) {
    if (node.disabled) return;
    setFocusedId(node.id);
    if (allowDeselect && value === node.id) {
      onValueChange('', undefined);
      return;
    }
    setUserCollapsed(new Set());
    if (node.children?.length && collapsed.has(node.id) && !keyword) {
      setCollapsed((prev) => {
        const next = new Set(prev);
        next.delete(node.id);
        return next;
      });
    }
    onValueChange(node.id, node);
  }

  function handleTreeKeyDown(event: KeyboardEvent<HTMLUListElement>) {
    if (!focusOrder.length) return;
    const idx = Math.max(0, focusOrder.indexOf(activeFocusId));
    const currentId = focusOrder[idx];
    const currentEntry = visibleEntries.find((entry) => entry.node.id === currentId);

    if (event.key === 'ArrowDown') {
      event.preventDefault();
      const next = focusOrder[Math.min(focusOrder.length - 1, idx + 1)];
      if (next) focusTreeItem(next);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      const prev = focusOrder[Math.max(0, idx - 1)];
      if (prev) focusTreeItem(prev);
    } else if (event.key === 'Home') {
      event.preventDefault();
      if (focusOrder[0]) focusTreeItem(focusOrder[0]);
    } else if (event.key === 'End') {
      event.preventDefault();
      const last = focusOrder[focusOrder.length - 1];
      if (last) focusTreeItem(last);
    } else if (event.key === 'ArrowRight' && currentEntry) {
      event.preventDefault();
      if (currentEntry.hasChildren && !isExpanded(currentEntry.node.id)) {
        toggleBranch(currentEntry.node.id);
      } else if (currentEntry.hasChildren && currentEntry.node.children?.[0]) {
        focusTreeItem(currentEntry.node.children[0].id);
      }
    } else if (event.key === 'ArrowLeft' && currentEntry) {
      event.preventDefault();
      if (currentEntry.hasChildren && isExpanded(currentEntry.node.id) && !keyword) {
        toggleBranch(currentEntry.node.id);
      } else if (currentEntry.parentId) {
        focusTreeItem(currentEntry.parentId);
      }
    } else if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      if (currentId === '__all__') {
        onValueChange('', undefined);
      } else if (currentEntry && !currentEntry.node.disabled) {
        selectItem(currentEntry.node as TreeNode<T>);
      }
    }
  }

  function resolveNodeIcon(node: TreeNode<T>, expanded: boolean, selected: boolean, hasChildren: boolean): ReactNode {
    if (node.icon !== undefined) return node.icon;
    if (renderIcon) return renderIcon(node, { expanded, selected, hasChildren });
    if (!showDefaultIcons) return null;
    if (hasChildren) {
      return expanded ? <FolderOpen className="size-4" /> : <Folder className="size-4" />;
    }
    return <span className="size-1.5 rounded-full bg-current opacity-55" />;
  }

  function renderBranch(list: readonly TreeNode<T>[], depth: number): ReactNode {
    return list.map((node) => {
      const hasChildren = Boolean(node.children && node.children.length > 0);
      const open = hasChildren && isExpanded(node.id);
      const selected = value === node.id;
      const focused = activeFocusId === node.id;
      const icon = resolveNodeIcon(node, open, selected, hasChildren);
      const badgeContent =
        node.badge !== undefined
          ? node.badge
          : node.code
            ? highlightMatch(node.code, keyword)
            : null;

      return (
        <li key={node.id} role="none" className="m-0 list-none p-0">
          <div
            role="treeitem"
            data-slot="tree-item"
            data-tree-id={node.id}
            tabIndex={focused ? 0 : -1}
            aria-level={depth + 1}
            aria-selected={selected}
            aria-expanded={hasChildren ? open : undefined}
            aria-disabled={node.disabled || undefined}
            title={node.code ? `${node.label} (${node.code})` : node.label}
            onFocus={() => setFocusedId(node.id)}
            onClick={() => selectItem(node)}
            className={cn(
              'group/treeitem flex min-h-10 w-full cursor-pointer items-center gap-1.5 rounded-lg px-2 py-1 text-[0.84375rem] leading-5 transition-colors duration-150 outline-none select-none motion-reduce:transition-none pointer-fine:min-h-8.5',
              selected
                ? 'bg-accent font-medium text-primary'
                : 'font-normal text-foreground/90 hover:bg-muted/70 hover:text-foreground',
              node.disabled && 'pointer-events-none cursor-not-allowed opacity-45',
              'focus-visible:ring-2 focus-visible:ring-ring/35',
            )}
          >
            {treeHasBranches &&
              (hasChildren ? (
                <span
                  role="presentation"
                  onClick={(event) => {
                    event.stopPropagation();
                    toggleBranch(node.id);
                  }}
                  className={cn(
                    'inline-flex size-5 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors',
                    !keyword && 'hover:bg-foreground/8 hover:text-foreground',
                    selected && 'text-primary/80 hover:text-primary',
                  )}
                >
                  <ChevronRight
                    className={cn(
                      'size-3.5 transition-transform duration-200 ease-out motion-reduce:transition-none',
                      open && 'rotate-90',
                    )}
                  />
                </span>
              ) : (
                <span aria-hidden="true" className="size-5 shrink-0" />
              ))}

            {icon && (
              <span
                aria-hidden="true"
                className={cn(
                  'inline-flex size-4 shrink-0 items-center justify-center [&_svg]:size-4',
                  selected ? 'text-primary' : 'text-muted-foreground group-hover/treeitem:text-foreground/80',
                )}
              >
                {icon}
              </span>
            )}

            <span className="min-w-0 flex-1 truncate">{highlightMatch(node.label, keyword)}</span>

            {badgeContent !== null && (
              <span
                className={cn(
                  'shrink-0 rounded px-1.5 py-0.5 font-mono text-xs leading-none',
                  selected ? 'bg-primary/12 text-primary' : 'bg-muted/85 text-muted-foreground',
                )}
              >
                {badgeContent}
              </span>
            )}
          </div>

          {hasChildren && (
            <div
              className={cn(
                'grid transition-[grid-template-rows] duration-200 ease-out motion-reduce:transition-none',
                open ? 'grid-rows-[1fr]' : 'grid-rows-[0fr]',
              )}
            >
              <div className="min-h-0 overflow-hidden">
                <ul
                  role="group"
                  className="m-0 ms-3.5 list-none border-0 border-s border-solid border-border/75 py-0.5 ps-1.5"
                >
                  {renderBranch(node.children!, depth + 1)}
                </ul>
              </div>
            </div>
          )}
        </li>
      );
    });
  }

  return (
    <div data-slot="tree-view" className={cn('grid min-w-0 grid-cols-1 gap-2.5', className)}>
      {searchable && (
        <div className="flex items-center gap-1.5">
          <div className="relative min-w-0 flex-1">
            <Search
              aria-hidden="true"
              className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              id={`${baseId}-search`}
              type="search"
              value={search}
              aria-label={`${ariaLabel} · ${t('common.search')}`}
              placeholder={searchPlaceholder ?? t('common.search')}
              onChange={(event) => setSearch(event.target.value)}
              className="ps-8 pe-8 text-[0.8125rem] pointer-fine:h-8.5 [&::-webkit-search-cancel-button]:hidden"
            />
            {search && (
              <button
                type="button"
                aria-label={t('common.clearDate')}
                onClick={() => setSearch('')}
                className="absolute end-1 top-1/2 inline-flex size-6 -translate-y-1/2 cursor-pointer items-center justify-center rounded border-0 bg-transparent p-0 text-muted-foreground hover:bg-muted hover:text-foreground"
              >
                <X className="size-3.5" />
              </button>
            )}
          </div>
          {showExpandAllToggle && treeHasBranches && !keyword && (
            <Button
              variant="outline"
              size="icon"
              aria-label={t(allExpanded ? 'common.collapseAll' : 'common.expandAll')}
              title={t(allExpanded ? 'common.collapseAll' : 'common.expandAll')}
              onClick={toggleExpandAll}
              className="size-9 shrink-0 pointer-fine:size-8.5"
            >
              {allExpanded ? <ChevronsDownUp className="size-3.5" /> : <ChevronsUpDown className="size-3.5" />}
            </Button>
          )}
        </div>
      )}

      {loading && !nodes.length ? (
        <div
          role="status"
          className="flex items-center justify-center gap-2 rounded-xl bg-muted/35 px-3 py-6 text-xs text-muted-foreground"
        >
          <LoaderCircle className="size-4 motion-safe:animate-spin" />
          <span>{t('common.loading')}</span>
        </div>
      ) : !filteredNodes.length ? (
        <div
          role="status"
          className="flex flex-col items-center justify-center gap-1.5 rounded-xl bg-muted/30 px-3 py-6 text-center text-xs text-muted-foreground"
        >
          <Inbox className="size-4 opacity-70" />
          <span>{keyword ? emptySearchText ?? t('common.emptySearch') : emptyText ?? t('common.emptyData')}</span>
        </div>
      ) : (
        <ul
          ref={treeRef}
          role="tree"
          aria-label={ariaLabel}
          onKeyDown={handleTreeKeyDown}
          className={cn('m-0 grid list-none gap-0.5 overflow-y-auto p-0.5', maxHeightClassName)}
        >
          {showAllRow && allOption && (
            <li role="none" className="m-0 mb-0.5 list-none border-0 border-b border-solid border-border/60 pb-1">
              <div
                role="treeitem"
                data-slot="tree-item-all"
                data-tree-id="__all__"
                tabIndex={activeFocusId === '__all__' ? 0 : -1}
                aria-level={1}
                aria-selected={value === ''}
                onFocus={() => setFocusedId('__all__')}
                onClick={() => {
                  setFocusedId('__all__');
                  onValueChange('', undefined);
                }}
                className={cn(
                  'group/treeitem flex min-h-10 w-full cursor-pointer items-center gap-2 rounded-lg px-2.5 py-1 text-[0.84375rem] leading-5 transition-colors duration-150 outline-none select-none motion-reduce:transition-none pointer-fine:min-h-8.5',
                  value === ''
                    ? 'bg-accent font-medium text-primary'
                    : 'font-normal text-foreground/90 hover:bg-muted/70 hover:text-foreground',
                  'focus-visible:ring-2 focus-visible:ring-ring/35',
                )}
              >
                {allOption.icon && (
                  <span
                    aria-hidden="true"
                    className={cn(
                      'inline-flex size-4 shrink-0 items-center justify-center [&_svg]:size-4',
                      value === '' ? 'text-primary' : 'text-muted-foreground',
                    )}
                  >
                    {allOption.icon}
                  </span>
                )}
                <span className="min-w-0 flex-1 truncate">{allOption.label}</span>
                {allOption.badge !== undefined && (
                  <span
                    className={cn(
                      'shrink-0 rounded px-1.5 py-0.5 font-mono text-xs leading-none tabular-nums',
                      value === '' ? 'bg-primary/12 text-primary' : 'bg-muted/85 text-muted-foreground',
                    )}
                  >
                    {allOption.badge}
                  </span>
                )}
              </div>
            </li>
          )}
          {renderBranch(filteredNodes, 0)}
        </ul>
      )}
    </div>
  );
}

export interface TreeSelectProps<T = unknown> {
  id?: string;
  nodes: readonly TreeNode<T>[];
  value: string;
  onValueChange: (id: string, node?: TreeNode<T>) => void;
  placeholder?: string;
  allowEmpty?: boolean;
  emptyLabel?: string;
  fallbackLabel?: string;
  showPathInTrigger?: boolean;
  searchable?: boolean;
  disabled?: boolean;
  align?: 'start' | 'center' | 'end';
  'aria-label'?: string;
  'aria-invalid'?: boolean;
  renderIcon?: TreeViewProps<T>['renderIcon'];
  className?: string;
}

export function TreeSelect<T = unknown>({
  id,
  nodes,
  value,
  onValueChange,
  placeholder,
  allowEmpty = false,
  emptyLabel = '—',
  fallbackLabel,
  showPathInTrigger = false,
  searchable,
  disabled = false,
  align = 'start',
  'aria-label': ariaLabel,
  'aria-invalid': ariaInvalid,
  renderIcon,
  className,
}: TreeSelectProps<T>) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);

  const totalCount = useMemo(() => countTreeNodes(nodes), [nodes]);
  const enableSearch = searchable ?? totalCount > 5;
  const selectedNode = useMemo(() => (value ? (findTreeNode(nodes, value) as TreeNode<T> | undefined) : undefined), [nodes, value]);
  const pathLabels = useMemo(() => (value && showPathInTrigger ? findNodePathLabels(nodes, value) : []), [nodes, value, showPathInTrigger]);

  const displayText = useMemo(() => {
    if (!value) return allowEmpty ? emptyLabel : placeholder ?? '';
    if (selectedNode) {
      if (showPathInTrigger && pathLabels.length > 0) return pathLabels.join(' / ');
      return selectedNode.code ? `${selectedNode.label} (${selectedNode.code})` : selectedNode.label;
    }
    if (fallbackLabel) return fallbackLabel;
    return placeholder ?? '';
  }, [value, allowEmpty, emptyLabel, placeholder, selectedNode, showPathInTrigger, pathLabels, fallbackLabel]);

  const isPlaceholder = !value && !allowEmpty;

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        if (disabled && next) return;
        setOpen(next);
      }}
    >
      <PopoverTrigger
        id={id}
        data-slot="tree-select-trigger"
        data-state={open ? 'open' : 'closed'}
        role="combobox"
        aria-expanded={open}
        aria-haspopup="tree"
        aria-label={ariaLabel}
        aria-invalid={ariaInvalid}
        disabled={disabled}
        className={cn(
          'group/select inline-flex h-11 w-full min-w-0 cursor-pointer items-center justify-between gap-2 rounded-lg border border-solid border-[color-mix(in_srgb,var(--input)_48%,var(--border))] bg-background px-3 py-1 font-sans text-sm font-normal text-foreground shadow-[0_1px_2px_rgb(15_23_42/0.03)] outline-none transition-[border-color,box-shadow,background-color] duration-150 motion-reduce:transition-none pointer-fine:h-9',
          'hover:border-input hover:bg-muted/25',
          'focus-visible:border-ring',
          'data-[popup-open]:border-ring',
          'aria-invalid:border-destructive',
          'disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50',
          className,
        )}
      >
        <span className={cn('min-w-0 flex-1 truncate text-start', isPlaceholder && 'text-muted-foreground')}>
          {displayText}
        </span>
        <ChevronDown className="size-4 shrink-0 text-muted-foreground transition-transform duration-150 motion-reduce:transition-none group-data-[popup-open]/select:rotate-180" />
      </PopoverTrigger>
      <PopoverContent
        align={align}
        className="w-[var(--anchor-width)] min-w-64 p-2"
      >
        <div className="grid gap-1">
          {allowEmpty && (
            <button
              type="button"
              onClick={() => {
                onValueChange('', undefined);
                setOpen(false);
              }}
              className={cn(
                'flex min-h-9 w-full cursor-pointer items-center justify-between rounded-lg border-0 bg-transparent px-2.5 py-1 font-sans text-[0.84375rem] text-start transition-colors pointer-fine:min-h-8',
                value === ''
                  ? 'bg-accent font-medium text-primary'
                  : 'text-muted-foreground hover:bg-muted/70 hover:text-foreground',
              )}
            >
              <span>{emptyLabel}</span>
              {value === '' && <Check className="size-3.5 text-primary" />}
            </button>
          )}
          {value && !selectedNode && fallbackLabel && (
            <div className="flex min-h-8 items-center justify-between rounded-lg bg-accent/60 px-2.5 py-1 text-[0.8125rem] font-medium text-primary opacity-75">
              <span className="truncate">{fallbackLabel}</span>
              <Check className="size-3.5 shrink-0" />
            </div>
          )}
          <TreeView
            nodes={nodes}
            value={value}
            ariaLabel={ariaLabel ?? placeholder ?? t('common.search')}
            searchable={enableSearch}
            defaultExpandDepth={2}
            renderIcon={renderIcon}
            maxHeightClassName="max-h-64"
            onValueChange={(nextId, nextNode) => {
              onValueChange(nextId, nextNode);
              setOpen(false);
            }}
          />
        </div>
      </PopoverContent>
    </Popover>
  );
}
