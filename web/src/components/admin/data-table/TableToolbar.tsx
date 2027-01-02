import { useState, type ReactNode } from 'react';
import type { Table } from '@tanstack/react-table';
import { ArrowUpDown, Columns3Cog, Download, ListChevronsUpDown, LoaderCircle, RefreshCw } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { AdminHelp } from '../AdminHelp';
import { tableSorting } from '../tablePage';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';

interface Props<T> {
  table: Table<T>;
  density: string;
  onDensity: (value: string) => void;
  loading: boolean;
  onRefresh?: () => void | Promise<void>;
  hasSelection?: boolean;
  description?: ReactNode;
  onExport?: () => Promise<void>;
}

function resolveColumnHeaderLabel(header: unknown, fallbackId: string): string {
  return typeof header === 'string' && header.trim() ? header : fallbackId;
}

export function TableToolbar<T>({
  table,
  density,
  onDensity,
  loading,
  onRefresh,
  onExport,
  hasSelection,
  description,
}: Props<T>) {
  const { t } = useTranslation();
  const [exporting, setExporting] = useState(false);
  const columns = table.getAllLeafColumns().filter((column) => column.getCanHide());
  const sortable = table.getAllLeafColumns().filter((column) => column.getCanSort());
  const [sort] = table.getState().sorting;
  const onlyOne = columns.filter((column) => column.getIsVisible()).length <= 1;

  async function download() {
    setExporting(true);
    try {
      await onExport?.();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'));
    } finally {
      setExporting(false);
    }
  }

  return (
    <div className="ml-auto flex flex-wrap items-center gap-0.5 text-muted-foreground @max-md/toolbar:w-full @max-md/toolbar:justify-around @max-md/toolbar:gap-0 @2xl/content:before:mr-1.5 @2xl/content:before:h-5 @2xl/content:before:w-px @2xl/content:before:bg-border @2xl/content:only:before:hidden [&_button]:pointer-fine:size-8">
      {description && <AdminHelp>{description}</AdminHelp>}
      {onExport && (
        <Button
          variant="ghost"
          size="icon"
          className={hasSelection ? 'text-primary' : ''}
          title={t(hasSelection ? 'common.exportSelected' : 'common.export')}
          onClick={() => void download()}
          disabled={loading || exporting || (!hasSelection && table.getRowCount() === 0)}
        >
          {exporting ? <LoaderCircle className="motion-safe:animate-spin" /> : <Download />}
          <span className="sr-only">{t(hasSelection ? 'common.exportSelected' : 'common.export')}</span>
        </Button>
      )}
      {onRefresh && (
        <Button
          size="icon"
          variant="ghost"
          className="pointer-fine:size-9"
          title={t('common.refresh')}
          aria-label={t('common.refresh')}
          disabled={loading}
          onClick={() => void onRefresh()}
        >
          <RefreshCw className={loading ? 'motion-safe:animate-spin' : ''} />
        </Button>
      )}
      {!!sortable.length && (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                size="icon"
                variant="ghost"
                className={
                  sortable.some((column) => column.getIsSorted() && !column.getIsVisible())
                    ? 'text-primary'
                    : '@2xl/content:hidden'
                }
                title={t('common.sort')}
                aria-label={t('common.sort')}
              />
            }
          >
            <ArrowUpDown />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuRadioGroup
              value={sort ? (sort.desc ? '-' : '') + sort.id : ''}
              onValueChange={(value) => table.setSorting(tableSorting(value, table.options.columns))}
            >
              <DropdownMenuRadioItem value="">{t('common.defaultOrder')}</DropdownMenuRadioItem>
              {sortable.flatMap((column) => {
                const colLabel = resolveColumnHeaderLabel(column.columnDef.header, column.id);
                return [
                  <DropdownMenuRadioItem key={column.id} value={column.id}>
                    {t('common.sortAscending', { column: colLabel })}
                  </DropdownMenuRadioItem>,
                  <DropdownMenuRadioItem key={'-' + column.id} value={'-' + column.id}>
                    {t('common.sortDescending', { column: colLabel })}
                  </DropdownMenuRadioItem>,
                ];
              })}
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              size="icon"
              variant="ghost"
              className="pointer-fine:size-9"
              title={t('common.density')}
              aria-label={t('common.density')}
            />
          }
        >
          <ListChevronsUpDown />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-36">
          <DropdownMenuRadioGroup value={density} onValueChange={onDensity}>
            <DropdownMenuRadioItem value="large">{t('common.densityLarge')}</DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="middle">{t('common.densityMiddle')}</DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="small">{t('common.densitySmall')}</DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              size="icon"
              variant="ghost"
              className="pointer-fine:size-9"
              title={t('common.columnSetting')}
              aria-label={t('common.columnSetting')}
            />
          }
        >
          <Columns3Cog />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {columns.map((column) => (
            <DropdownMenuCheckboxItem
              key={column.id}
              checked={column.getIsVisible()}
              disabled={onlyOne && column.getIsVisible()}
              onCheckedChange={(show) => column.toggleVisibility(show)}
            >
              {resolveColumnHeaderLabel(column.columnDef.header, column.id)}
            </DropdownMenuCheckboxItem>
          ))}
          <DropdownMenuItem className="justify-center text-primary" onClick={() => table.resetColumnVisibility()}>
            {t('common.resetColumns')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}
