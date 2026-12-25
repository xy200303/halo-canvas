import { useState } from 'react';
import type { Table } from '@tanstack/react-table';
import { Columns3, Download, ListFilter, LoaderCircle, RefreshCw } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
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
  onExport?: () => Promise<void>;
}

export function TableToolbar<T>({ table, density, onDensity, loading, onRefresh, onExport, hasSelection }: Props<T>) {
  const { t } = useTranslation();
  const [exporting, setExporting] = useState(false);
  const columns = table.getAllLeafColumns().filter((column) => column.getCanHide());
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
    <div className="flex flex-wrap items-center gap-1">
      {onExport && (
        <Button
          variant="outline"
          className="mr-1 px-3 pointer-fine:min-h-9"
          onClick={() => void download()}
          disabled={loading || exporting || table.getRowCount() === 0}
        >
          {exporting ? <LoaderCircle className="motion-safe:animate-spin" /> : <Download />}
          {t(hasSelection ? 'common.exportSelected' : 'common.export')}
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
      <DropdownMenu>
        <DropdownMenuTrigger
          render={<Button size="icon" variant="ghost" className="pointer-fine:size-9" title={t('common.density')} aria-label={t('common.density')} />}
        >
          <ListFilter />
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
          render={<Button size="icon" variant="ghost" className="pointer-fine:size-9" title={t('common.columnSetting')} aria-label={t('common.columnSetting')} />}
        >
          <Columns3 />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {columns.map((column) => (
            <DropdownMenuCheckboxItem
              key={column.id}
              checked={column.getIsVisible()}
              disabled={onlyOne && column.getIsVisible()}
              onCheckedChange={(show) => column.toggleVisibility(show)}
            >
              {String(column.columnDef.header)}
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
