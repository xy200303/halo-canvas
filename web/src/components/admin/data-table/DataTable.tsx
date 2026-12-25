import { useMemo, useRef, useState, type ReactNode } from 'react';
import {
  flexRender,
  getCoreRowModel,
  getPaginationRowModel,
  useReactTable,
  type ColumnDef,
  type RowData,
  type RowSelectionState,
  type VisibilityState,
} from '@tanstack/react-table';
import { CircleAlert, Inbox, LoaderCircle } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { useAdminSearch } from '@/hooks/useAdminSearch';
import { cn } from '@/lib/utils';
import { Checkbox } from '@/components/ui/checkbox';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { applyFilters, tablePage } from '../tablePage';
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
  actions?: ReactNode;
  topSlot?: ReactNode;
  emptyText?: string;
  cursorPager?: ReactNode;
  selectable?: boolean;
  bulkActions?: (selected: T[], clear: () => void) => ReactNode;
  canSelect?: (item: T) => boolean;
  selectionLabel?: (item: T) => string;
  description?: ReactNode;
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
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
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
  const maxSize = remotePage ? remotePage.maxSize ?? 100 : 200;
  const { page, pageSize } = tablePage(search, urlPrefix, 20, maxSize);
  const pagination = { pageIndex: page - 1, pageSize };

  const apply = (next: Record<string, string>) => {
    const params = applyFilters(search, urlPrefix, next);
    if (remotePage && matchFilter) params[prefix + 'page'] = String(page);
    updateSearch(params);
  };

  const strictRowGuard = Boolean(bulkActions && canSelect && !exportFileName);

  const selection = useMemo<ColumnDef<T>>(
    () => ({
      id: 'selection',
      size: 52,
      enableHiding: false,
      header: ({ table }) => (
        <Checkbox
          aria-label={t('common.selectPage')}
          disabled={loading || !table.getRowModel().rows.some((row) => row.getCanSelect())}
          checked={table.getIsAllPageRowsSelected()}
          indeterminate={!table.getIsAllPageRowsSelected() && table.getIsSomePageRowsSelected()}
          onCheckedChange={(value) => table.toggleAllPageRowsSelected(value)}
        />
      ),
      cell: ({ row, table }) => (
        <Checkbox
          aria-label={t('common.selectRecord', { record: selectionLabel?.(row.original) ?? row.id })}
          disabled={loading || !row.getCanSelect()}
          checked={row.getCanSelect() && row.getIsSelected()}
          onClick={(event) => {
            const currentRows = table.getRowModel().rows;
            const currentIndex = currentRows.findIndex((item) => item.id === row.id);
            if (event.shiftKey && lastClickedIndexRef.current !== null && currentIndex !== -1) {
              event.preventDefault();
              const targetChecked = !row.getIsSelected();
              const [start, end] =
                currentIndex > lastClickedIndexRef.current
                  ? [lastClickedIndexRef.current, currentIndex]
                  : [currentIndex, lastClickedIndexRef.current];
              setRowSelection((prev) => {
                const patch: RowSelectionState = { ...prev };
                for (let idx = start; idx <= end; idx += 1) {
                  const item = currentRows[idx];
                  if (item?.getCanSelect()) {
                    if (targetChecked) patch[item.id] = true;
                    else delete patch[item.id];
                  }
                }
                return patch;
              });
            }
            lastClickedIndexRef.current = currentIndex;
          }}
          onCheckedChange={(value) => row.toggleSelected(value === true)}
        />
      ),
    }),
    [loading, selectionLabel, t],
  );

  const tableColumns = useMemo(
    () => (selectable ? [selection, ...columns] : columns),
    [columns, selectable, selection],
  );

  const table = useReactTable({
    data: rows,
    columns: tableColumns,
    state: { columnVisibility, pagination, rowSelection },
    enableRowSelection: (row) => selectable && (!strictRowGuard || (canSelect?.(row.original) ?? true)),
    onRowSelectionChange: setRowSelection,
    getRowId: (item) => String(item[rowKey]),
    getCoreRowModel: getCoreRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    manualPagination: !!remotePage || cursorPager !== undefined,
    rowCount: remotePage?.total,
    autoResetPageIndex: false,
    onColumnVisibilityChange: setColumnVisibility,
    onPaginationChange: (updater) => {
      const next = typeof updater === 'function' ? updater(pagination) : updater;
      updateSearch({
        ...search,
        [prefix + 'page']: String(pageSize === next.pageSize ? next.pageIndex + 1 : 1),
        [prefix + 'page_size']: String(next.pageSize),
      });
    },
  });

  const selected = table.getSelectedRowModel().rows.filter((row) => row.getCanSelect()).map((row) => row.original);
  const actionable = canSelect ? selected.filter(canSelect) : selected;
  const clear = () => table.resetRowSelection();

  async function download() {
    if (!exportFileName || error) return;
    const result = selected.length ? selected : remotePage?.exportRows ? await remotePage.exportRows() : rows;
    if (!result.length) return;
    triggerCsvDownload(
      exportFileName,
      result.map((row) => (exportRow ? exportRow(row) : exportFields(row))),
    );
    toast.success(t('common.actionSuccess'));
  }

  const visible = table.getVisibleLeafColumns();
  const width = visible.reduce((sum, column) => sum + column.getSize(), 0);
  const pageRows = table.getRowModel().rows;
  const cellPadding = density === 'large' ? 'py-4' : density === 'small' ? 'py-1' : 'py-2.5';
  const HeadingTag = headingLevel;

  return (
    <section
      aria-label={title}
      className="grid min-w-0 grid-cols-1 gap-4.5 rounded-2xl border border-solid border-border/85 bg-card p-4 text-card-foreground shadow-[0_1px_3px_rgb(15_23_42/0.03),0_1px_2px_rgb(15_23_42/0.02)] md:p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <HeadingTag className="m-0 text-lg font-semibold tracking-tight">{title}</HeadingTag>
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          {actions}
          <TableToolbar
            table={table}
            density={density}
            hasSelection={!!selected.length}
            onDensity={setDensity}
            loading={loading}
            onRefresh={onRefresh}
            onExport={exportFileName && !error ? download : undefined}
          />
        </div>
      </div>
      {description && <div className="-mt-3 text-[0.8125rem] leading-relaxed text-muted-foreground">{description}</div>}
      {topSlot}
      {!!filters.length && <TableFilters fields={filters} values={values} onApply={apply} />}
      {!error && selectable && (
        <div
          className={cn(
            'flex flex-wrap items-center justify-between gap-3 rounded-xl border border-solid border-primary/20 bg-accent/45 px-3.5 py-2 text-sm',
            !selected.length && '@2xl/content:hidden border-border bg-muted/35',
          )}
        >
          <div className="flex flex-wrap items-center gap-3">
            <label className="flex items-center gap-1.5 @2xl/content:hidden">
              <Checkbox
                aria-label={t('common.selectPage')}
                disabled={loading || !pageRows.some((row) => row.getCanSelect())}
                checked={table.getIsAllPageRowsSelected()}
                indeterminate={!table.getIsAllPageRowsSelected() && table.getIsSomePageRowsSelected()}
                onCheckedChange={(value) => table.toggleAllPageRowsSelected(value)}
              />
              {t('common.selectPage')}
            </label>
            {!!selected.length && (
              <span className="font-medium text-primary">{t('common.selectedCount', { count: selected.length })}</span>
            )}
          </div>
          {!!selected.length && (
            <div className="flex flex-wrap items-center gap-2">
              {bulkActions && actionable.length > 0 && bulkActions(actionable, clear)}
              <Button variant="link" size="link" className="px-2 pointer-fine:min-h-8" disabled={loading} onClick={clear}>
                {t('common.clearSelection')}
              </Button>
            </div>
          )}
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
          <div className="min-w-0 overflow-hidden rounded-xl border border-solid border-border/85" aria-busy={loading}>
            <Table
              aria-label={title}
              className="@max-2xl/content:block @2xl/content:table-fixed @2xl/content:min-w-(--table-width)"
              style={{ '--table-width': width + 'px' } as React.CSSProperties}
            >
              <TableHeader className="@max-2xl/content:hidden">
                {table.getHeaderGroups().map((group) => (
                  <TableRow key={group.id}>
                    {group.headers.map((header) => (
                      <TableHead
                        key={header.id}
                        scope="col"
                        style={{ width: header.getSize() }}
                        className={cn(
                          'px-3 py-2.5 leading-snug text-balance [overflow-wrap:anywhere]',
                          header.id === 'selection' && 'px-2 text-center',
                          header.column.columnDef.meta?.align === 'right' && 'text-right',
                          header.column.columnDef.meta?.align === 'center' && 'text-center',
                          header.id === 'actions' &&
                            'sticky right-0 bg-[color-mix(in_srgb,var(--muted)_65%,var(--card))] text-center shadow-[-4px_0_8px_-4px_rgb(15_23_42/0.08)]',
                        )}
                      >
                        {flexRender(header.column.columnDef.header, header.getContext())}
                      </TableHead>
                    ))}
                  </TableRow>
                ))}
              </TableHeader>
              <TableBody className="@max-2xl/content:block">
                {pageRows.map((row) => (
                  <TableRow
                    key={row.id}
                    data-state={row.getIsSelected() ? 'selected' : undefined}
                    className="group/row data-[state=selected]:bg-accent/45 @max-2xl/content:block @max-2xl/content:py-2"
                  >
                    {row.getVisibleCells().map((cell) => (
                      <TableCell
                        key={cell.id}
                        className={cn(
                          'px-3',
                          cellPadding,
                          cell.column.id === 'selection' && '@2xl/content:px-2 @2xl/content:text-center',
                          cell.column.columnDef.meta?.align === 'right' && 'text-right tabular-nums',
                          cell.column.columnDef.meta?.align === 'center' && '@2xl/content:text-center',
                          cell.column.id === 'actions'
                            ? 'text-center @max-2xl/content:block @2xl/content:sticky @2xl/content:right-0 @2xl/content:bg-card @2xl/content:shadow-[-4px_0_8px_-4px_rgb(15_23_42/0.08)] @2xl/content:group-hover/row:bg-[color-mix(in_srgb,var(--muted)_50%,var(--card))] @2xl/content:group-data-[state=selected]/row:bg-[color-mix(in_srgb,var(--accent)_45%,var(--card))]'
                            : '@max-2xl/content:grid @max-2xl/content:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] @max-2xl/content:items-center @max-2xl/content:gap-2 @max-2xl/content:text-right',
                        )}
                      >
                        {cell.column.id !== 'actions' && cell.column.id !== 'selection' && (
                          <span aria-hidden="true" className="text-left text-[0.8125rem] text-muted-foreground @2xl/content:hidden">
                            {String(cell.column.columnDef.header)}
                          </span>
                        )}
                        <div className="min-w-0">{flexRender(cell.column.columnDef.cell, cell.getContext())}</div>
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {!pageRows.length && (
              <div role="status" className="flex min-h-48 flex-col items-center justify-center gap-3 py-8 text-sm text-muted-foreground">
                <span className="grid size-11 place-items-center rounded-full bg-muted/75 text-muted-foreground">
                  {loading ? <LoaderCircle className="size-5 text-primary motion-safe:animate-spin" /> : <Inbox className="size-5" />}
                </span>
                <span>
                  {!loading && emptyText ? emptyText : t(loading ? 'common.loading' : filtered ? 'common.emptySearch' : 'common.emptyData')}
                </span>
                {!loading && filtered && (
                  <Button variant="outline" onClick={() => apply(Object.fromEntries(filters.map((f) => [f.name, ''])))}>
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
