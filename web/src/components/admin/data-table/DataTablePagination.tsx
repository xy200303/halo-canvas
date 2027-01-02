import { useId } from 'react';
import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from 'lucide-react';
import type { Table } from '@tanstack/react-table';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { Select } from '@/components/ui/select';

export function DataTablePagination<T>({ table, maxSize }: { table: Table<T>; maxSize: number }) {
  const { t } = useTranslation();
  const pageSizeId = useId();
  const { pageIndex, pageSize } = table.getState().pagination;
  const total = Math.max(1, table.getPageCount());
  const start = Math.max(0, Math.min(pageIndex - 2, total - 5));
  const sizes = [...new Set([10, 20, 50, 100, maxSize, pageSize])]
    .filter((s) => s <= maxSize || s === pageSize)
    .sort((a, b) => a - b);
  const button = 'pointer-fine:size-8';

  return (
    <div className="flex flex-wrap items-center justify-between gap-3 text-[0.8125rem] text-muted-foreground">
      <div className="flex flex-wrap items-center gap-3">
        <span>{t('common.totalRecords', { total: table.getRowCount() })}</span>
        <div className="flex items-center gap-2">
          <label htmlFor={pageSizeId}>{t('common.pageSize')}</label>
          <Select
            id={pageSizeId}
            aria-label={t('common.pageSize')}
            value={String(pageSize)}
            className="w-20 tabular-nums pointer-fine:h-8"
            contentClassName="min-w-20"
            options={sizes.map((size) => ({ value: String(size), label: String(size) }))}
            onValueChange={(val) => table.setPageSize(Number(val))}
          />
        </div>
      </div>
      {(total > 1 || pageIndex > 0) && (
        <div className="flex items-center gap-1 tabular-nums">
          <Button
            variant="outline"
            size="icon"
            className={'hidden @2xl/content:inline-flex ' + button}
            aria-label={t('common.firstPage')}
            disabled={!table.getCanPreviousPage()}
            onClick={() => table.setPageIndex(0)}
          >
            <ChevronsLeft />
          </Button>
          <Button
            variant="outline"
            size="icon"
            className={button}
            aria-label={t('common.prevPage')}
            disabled={!table.getCanPreviousPage()}
            onClick={() => table.previousPage()}
          >
            <ChevronLeft />
          </Button>
          <span className="px-2 @2xl/content:hidden">{t('common.pageOf', { page: pageIndex + 1, total })}</span>
          {Array.from({ length: Math.min(total, 5) }, (_, i) => start + i).map((index) => (
            <Button
              key={index}
              size="icon"
              variant={pageIndex === index ? 'default' : 'ghost'}
              className={'hidden @2xl/content:inline-flex ' + button}
              aria-current={pageIndex === index ? 'page' : undefined}
              onClick={() => table.setPageIndex(index)}
            >
              {index + 1}
            </Button>
          ))}
          <Button
            variant="outline"
            size="icon"
            className={button}
            aria-label={t('common.nextPage')}
            disabled={!table.getCanNextPage()}
            onClick={() => table.nextPage()}
          >
            <ChevronRight />
          </Button>
          <Button
            variant="outline"
            size="icon"
            className={'hidden @2xl/content:inline-flex ' + button}
            aria-label={t('common.lastPage')}
            disabled={!table.getCanNextPage()}
            onClick={() => table.setPageIndex(total - 1)}
          >
            <ChevronsRight />
          </Button>
        </div>
      )}
    </div>
  );
}
