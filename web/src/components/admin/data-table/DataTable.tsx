import { useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import {
  flexRender,
  getCoreRowModel,
  getPaginationRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type RowData,
  type RowSelectionState,
  type VisibilityState,
} from '@tanstack/react-table';
import { ArrowDown, ArrowUp, ArrowUpDown, CircleAlert, Inbox, LoaderCircle } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { cn } from '@/lib/utils';
import { Checkbox } from '@/components/ui/checkbox';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { applyFilters, selectedRecords, tablePage, tableSorting } from '../tablePage';
import { exportFields, triggerCsvDownload } from '../downloadCsv';
import { DataTablePagination } from './DataTablePagination';
import { TableFilters, type FilterField } from './TableFilters';
import { TableToolbar } from './TableToolbar';

declare module '@tanstack/react-table' {
  // eslint-disable-next-line @typescript-eslint/no-unused-vars -- Matches TanStack Table generic signature.
  interface ColumnMeta<TData extends RowData, TValue> {
    align?: 'right' | 'center';
  }
}

interface Props<T extends object> {
  title: string;
  headingLevel?: 'h1' | 'h2';
  data: T[];
  rowKey: keyof T & string;
  columns: ColumnDef<T>[];
  urlPrefix: string;
  filters?: FilterField[];
  matchFilter?: (row: T, filters: Record<string, string>) => boolean;
  actions?: ReactNode | ((rows: T[], selected: T[], clear: () => void) => ReactNode);
  topSlot?: ReactNode;
  emptyText?: string;
  cursorPager?: ReactNode;
  selectable?: boolean;
  bulkActions?: (selected: T[], clear: () => void) => ReactNode;
  canSelect?: (item: T) => boolean;
  selectionLabel?: (item: T) => string;
  description?: ReactNode;
  notice?: ReactNode;
  remotePage?: { total: number; maxSize?: number; exportRows?: () => Promise<T[]> };
  exportFileName?: string;
  exportRow?: (row: T) => Record<string, string | number>;
  loading?: boolean;
  error?: string | null;
  onRefresh?: () => void | Promise<void>;
}

const EMPTY_FILTERS: FilterField[] = [];

export function DataTable<T extends object>({
  title,
  headingLevel = 'h1',
  data,
  rowKey,
  columns,
  urlPrefix,
  filters = EMPTY_FILTERS,
  matchFilter,
  remotePage,
  actions,
  topSlot,
  description,
  notice,
  emptyText,
  cursorPager,
  selectable = true,
  bulkActions,
  canSelect,
  selectionLabel,
  exportFileName,
  exportRow,
  loading = false,
  error,
  onRefresh,
}: Props<T>) {
  const { t } = useTranslation();
  const { search, updateSearch } = useAdminSearch();
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({});
  const [picked, setPicked] = useState(() => new Map<string, T>());
  const rowSelection = useMemo<RowSelectionState>(
    () => Object.fromEntries(Array.from(picked.keys(), (id) => [id, true])),
    [picked],
  );
  const [density, setDensity] = useState('middle');
  const lastClickedIndexRef = useRef<number | null>(null);
  const prefix = urlPrefix ? urlPrefix + '_' : '';
  const values = useMemo(
    () => Object.fromEntries(filters.map(({ name }) => [name, search[prefix + name] ?? ''])),
    [filters, prefix, search],
  );
  const filtered = Object.values(values).some((value) => value.trim());
  const rows = useMemo(
    () => (matchFilter && filtered ? data.filter((row) => matchFilter(row, values)) : data),
    [data, filtered, matchFilter, values],
  );
  const section = useRef<HTMLElement>(null);
  const maxSize = remotePage ? remotePage.maxSize ?? 100 : 200;
  const { page, pageSize } = tablePage(search, urlPrefix, 20, maxSize);
  const pagination = { pageIndex: page - 1, pageSize };

  const apply = (next: Record<string, string>) => {
    const params = applyFilters(search, urlPrefix, next);
    if (remotePage && matchFilter) params[prefix + 'page'] = String(page);
    updateSearch(params);
  };

  const strictRowGuard = Boolean((bulkActions || typeof actions === 'function') && canSelect && !exportFileName);

  const selection = useMemo<ColumnDef<T>>(
    () => ({
      id: 'selection',
      size: 44,
      enableHiding: false,
      header: ({ table }) => (
        <Checkbox
          aria-label={t('common.selectPage')}
          disabled={loading || !table.getRowModel().rows.some((row) => row.getCanSelect())}
          checked={table.getIsAllPageRowsSelected()}
          indeterminate={!table.getIsAllPageRowsSelected() && table.getIsSomePageRowsSelected()}
          onCheckedChange={(value) => {
            lastClickedIndexRef.current = null;
            table.toggleAllPageRowsSelected(value);
          }}
        />
      ),
      cell: ({ row, table }) => (
        <Checkbox
          aria-label={t('common.selectRecord', { record: selectionLabel?.(row.original) ?? row.id })}
          disabled={loading || !row.getCanSelect()}
          checked={row.getCanSelect() && row.getIsSelected()}
          onMouseDown={(event) => {
            if (event.shiftKey) {
              event.preventDefault();
              event.currentTarget.focus({ preventScroll: true });
            }
          }}
          onCheckedChange={(checked, { event }) => {
            const currentRows = table.getRowModel().rows;
            const index = currentRows.findIndex((item) => item.id === row.id);
            const anchor = lastClickedIndexRef.current;
            lastClickedIndexRef.current = index;
            if (anchor === null || !('shiftKey' in event && event.shiftKey)) {
              row.toggleSelected(checked);
              return;
            }
            const range = currentRows.slice(Math.min(anchor, index), Math.max(anchor, index) + 1);
            table.setRowSelection((prev) => {
              const next = { ...prev };
              for (const item of range) {
                if (!item.getCanSelect()) continue;
                if (checked) next[item.id] = true;
                else delete next[item.id];
              }
              return next;
            });
          }}
        />
      ),
    }),
    [loading, selectionLabel, t],
  );

  const tableColumns = useMemo(
    () => (selectable ? [selection, ...columns] : columns),
    [columns, selectable, selection],
  );

  const manualPagination = !!remotePage || cursorPager !== undefined;
  const sortKey = search[prefix + 'sort'];
  const sorting = useMemo(
    () => (manualPagination ? [] : tableSorting(sortKey, columns)),
    [manualPagination, sortKey, columns],
  );

  const table = useReactTable({
    data: rows,
    columns: tableColumns,
    state: { columnVisibility, pagination, rowSelection, sorting },
    defaultColumn: { enableSorting: false },
    enableSorting: !manualPagination,
    enableMultiSort: false,
    sortDescFirst: false,
    getSortedRowModel: getSortedRowModel(),
    onSortingChange: (updater) => {
      const [next] = typeof updater === 'function' ? updater(sorting) : updater;
      apply({ sort: next ? (next.desc ? '-' : '') + next.id : '' });
    },
    enableRowSelection: (row) => selectable && (!strictRowGuard || (canSelect?.(row.original) ?? true)),
    onRowSelectionChange: (updater) => {
      const next = typeof updater === 'function' ? updater(rowSelection) : updater;
      setPicked(selectedRecords(rows, rowKey, next, manualPagination ? picked : undefined));
    },
    getRowId: (item) => String(item[rowKey]),
    getCoreRowModel: getCoreRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    manualPagination,
    rowCount: remotePage?.total,
    autoResetPageIndex: false,
    onColumnVisibilityChange: setColumnVisibility,
    onPaginationChange: (updater) => {
      const next = typeof updater === 'function' ? updater(pagination) : updater;
      section.current?.scrollIntoView({ block: 'start', inline: 'nearest' });
      updateSearch({
        ...search,
        [prefix + 'page']: String(pageSize === next.pageSize ? next.pageIndex + 1 : 1),
        [prefix + 'page_size']: String(next.pageSize),
      });
    },
  });

  const pageRows = table.getRowModel().rows;
  const selectionScope = JSON.stringify([urlPrefix, values]);
  const pageIds = JSON.stringify(pageRows.map((row) => row.id));
  useLayoutEffect(() => {
    setPicked((current) => (current.size ? new Map() : current));
  }, [selectionScope]);
  useLayoutEffect(() => {
    lastClickedIndexRef.current = null;
  }, [selectionScope, page, pageSize, sortKey, pageIds]);

  const selected = manualPagination
    ? Array.from(selectedRecords(rows, rowKey, rowSelection, picked).values())
    : table
        .getSelectedRowModel()
        .rows.filter((row) => row.getCanSelect())
        .map((row) => row.original);
  const selectedOnPage = pageRows.filter((row) => row.getCanSelect() && row.getIsSelected()).length;
  const actionable = canSelect ? selected.filter(canSelect) : selected;
  const clear = () => {
    lastClickedIndexRef.current = null;
    table.resetRowSelection();
  };

  async function download() {
    if (!exportFileName || error) return;
    const result = selected.length
      ? selected
      : remotePage?.exportRows
        ? await remotePage.exportRows()
        : table.getSortedRowModel().rows.map((row) => row.original);
    if (!result.length) return;
    triggerCsvDownload(
      exportFileName,
      result.map((row) => (exportRow ? exportRow(row) : exportFields(row))),
    );
    toast.success(t('common.actionSuccess'));
  }

  const visible = table.getVisibleLeafColumns();
  const width = visible.reduce((sum, column) => sum + column.getSize(), 0);
  const cellPadding = density === 'large' ? 'py-3' : density === 'small' ? 'py-0.5' : 'py-1.5 pointer-coarse:py-0.5';

  return (
    <section
      ref={section}
      aria-label={title}
      className="grid min-w-0 scroll-mt-4 grid-cols-1 gap-3 text-card-foreground md:gap-4"
    >
      {headingLevel === 'h2' && <h2 className="m-0 text-base font-semibold tracking-tight">{title}</h2>}
      {topSlot}
      <div className="@container/toolbar flex min-w-0 flex-wrap items-end gap-3 @max-2xl/content:gap-1.5">
        {filters.length > 0 && <TableFilters fields={filters} values={values} onApply={apply} />}
        <div className="ml-auto flex min-w-0 flex-wrap items-center gap-2 @max-2xl/toolbar:contents @max-2xl/toolbar:[&>button]:px-2.5">
          {typeof actions === 'function' ? actions(rows, actionable, clear) : actions}
          <TableToolbar
            table={table}
            density={density}
            hasSelection={!!selected.length}
            onDensity={setDensity}
            loading={loading}
            description={description}
            onRefresh={onRefresh}
            onExport={exportFileName && !error ? download : undefined}
          />
        </div>
      </div>
      {notice && <div className="text-sm text-muted-foreground">{notice}</div>}
      {!error && selectable && selected.length > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-solid border-button-edge bg-selection px-3 py-1.5 text-sm">
          <span role="status" className="font-medium text-primary">
            {t('common.selectedAcrossPages', { count: selected.length, pageCount: selectedOnPage })}
          </span>
          <div className="flex flex-wrap items-center gap-2">
            {bulkActions && actionable.length > 0 && bulkActions(actionable, clear)}
            {!exportFileName && !bulkActions && typeof actions !== 'function' && (
              <Button
                variant="link"
                size="link"
                className="px-2 pointer-fine:min-h-8"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(selected.map((row) => String(row[rowKey])).join('\n'));
                    toast.success(t('common.copied'));
                  } catch {
                    toast.error(t('common.copyFailed'));
                  }
                }}
              >
                {t('common.copySelectedIds')}
              </Button>
            )}
            <Button variant="link" size="link" className="px-2 pointer-fine:min-h-8" disabled={loading} onClick={clear}>
              {t('common.clearAllSelection')}
            </Button>
          </div>
        </div>
      )}
      {error ? (
        <div role="alert" className="flex flex-wrap items-center gap-3 rounded-xl bg-destructive/5 p-4 text-destructive">
          <CircleAlert className="size-4 shrink-0" />
          <span className="flex-1 [overflow-wrap:anywhere]">{error}</span>
          {onRefresh && (
            <Button variant="outline" onClick={() => void onRefresh()} disabled={loading}>
              {t('common.retry')}
            </Button>
          )}
        </div>
      ) : (
        <>
          <div className="min-w-0 overflow-hidden border-0 border-b border-solid border-border" aria-busy={loading}>
            <Table
              key={selectionScope}
              aria-label={title}
              className="table-fixed min-w-(--table-width)"
              style={{ '--table-width': width + 'px' } as React.CSSProperties}
            >
              <TableHeader>
                {table.getHeaderGroups().map((group) => (
                  <TableRow key={group.id}>
                    {group.headers.map((header) => {
                      const order = header.column.getIsSorted();
                      const SortIcon = order === 'asc' ? ArrowUp : order === 'desc' ? ArrowDown : ArrowUpDown;
                      const label = flexRender(header.column.columnDef.header, header.getContext());
                      return (
                        <TableHead
                          key={header.id}
                          scope="col"
                          style={{ width: header.getSize() }}
                          aria-sort={order === 'asc' ? 'ascending' : order === 'desc' ? 'descending' : undefined}
                          className={cn(
                            'h-10 bg-(--table-heading) px-3 py-1 text-[0.8125rem] leading-snug font-medium text-balance [overflow-wrap:anywhere] first:rounded-l-md last:rounded-r-md pointer-coarse:py-0 @max-6xl/content:px-2',
                            header.id === 'selection' && 'px-0 text-center @max-6xl/content:px-0',
                            header.column.columnDef.meta?.align === 'right' && 'text-right',
                            header.column.columnDef.meta?.align === 'center' && 'text-center',
                            header.id === 'actions' &&
                              'text-center @2xl/content:sticky @2xl/content:right-0 @2xl/content:shadow-[inset_1px_0_var(--border)]',
                          )}
                        >
                          {header.column.getCanSort() ? (
                            <Button
                              variant="ghost"
                              size="link"
                              className={cn(
                                '-mx-1 max-w-full gap-1 px-1 text-start text-[inherit] font-medium',
                                order && 'text-primary',
                              )}
                              onClick={header.column.getToggleSortingHandler()}
                            >
                              <span className="min-w-0 [overflow-wrap:anywhere]">{label}</span>
                              <SortIcon aria-hidden className="size-3.5" />
                            </Button>
                          ) : (
                            label
                          )}
                        </TableHead>
                      );
                    })}
                  </TableRow>
                ))}
              </TableHeader>
              <TableBody>
                {pageRows.map((row) => (
                  <TableRow
                    key={row.id}
                    data-state={row.getIsSelected() ? 'selected' : undefined}
                    className="group/row hover:bg-(--row-hover) data-[state=selected]:bg-selection motion-reduce:transition-none"
                  >
                    {row.getVisibleCells().map((cell) => (
                      <TableCell
                        key={cell.id}
                        className={cn(
                          'px-3 @max-6xl/content:px-2',
                          cellPadding,
                          cell.column.id === 'selection' && 'px-0 text-center @max-6xl/content:px-0',
                          cell.column.columnDef.meta?.align === 'right' && 'text-right tabular-nums',
                          cell.column.columnDef.meta?.align === 'center' && 'text-center',
                          cell.column.id === 'actions' &&
                            'text-center pointer-fine:[&_[data-slot=button]]:min-h-8 pointer-fine:[&_[data-slot=button]]:py-1 @2xl/content:sticky @2xl/content:right-0 @2xl/content:bg-card @2xl/content:shadow-[inset_1px_0_var(--border)] @2xl/content:group-hover/row:bg-(--row-hover) @2xl/content:group-data-[state=selected]/row:bg-selection',
                        )}
                      >
                        <div className="min-w-0">{flexRender(cell.column.columnDef.cell, cell.getContext())}</div>
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {!pageRows.length && (
              <div
                role="status"
                className="flex min-h-48 flex-col items-center justify-center gap-3 py-8 text-sm text-muted-foreground"
              >
                <span className="grid size-11 place-items-center rounded-full bg-muted/75 text-muted-foreground">
                  {loading ? <LoaderCircle className="size-5 text-primary motion-safe:animate-spin" /> : <Inbox className="size-5" />}
                </span>
                <span>
                  {!loading && emptyText
                    ? emptyText
                    : t(loading ? 'common.loading' : filtered ? 'common.emptySearch' : 'common.emptyData')}
                </span>
                {!loading && filtered && (
                  <Button
                    variant="outline"
                    onClick={() => apply(Object.fromEntries(filters.map((f) => [f.name, ''])))}
                  >
                    {t('common.reset')}
                  </Button>
                )}
              </div>
            )}
          </div>
          {cursorPager !== undefined
            ? cursorPager
            : (table.getRowCount() > 0 || page > 1) && <DataTablePagination table={table} maxSize={maxSize} />}
        </>
      )}
    </section>
  );
}
