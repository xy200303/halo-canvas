import { useTranslation } from 'react-i18next';
import { flexRender, getCoreRowModel, getPaginationRowModel, useReactTable, type ColumnDef } from '@tanstack/react-table';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { DataTablePagination } from './data-table/DataTablePagination';

interface Props<T> {
  data: T[];
  columns: ColumnDef<T>[];
  getId: (row: T) => string;
  label: (row: T) => string;
  selected: string[];
  onChange: (selected: string[]) => void;
  pageSize: number;
  disabled?: boolean;
  empty?: string;
}

export function SelectionTable<T>({
  data,
  columns,
  getId,
  label,
  selected,
  onChange,
  pageSize,
  disabled,
  empty,
}: Props<T>) {
  const { t } = useTranslation();
  const table = useReactTable({
    data,
    columns,
    getRowId: getId,
    initialState: { pagination: { pageIndex: 0, pageSize } },
    getCoreRowModel: getCoreRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
  });
  const ids = new Set(selected);
  return (
    <div className="@container/content grid min-w-0 grid-cols-1 gap-3">
      <div className="flex flex-wrap items-center gap-3">
        <Button
          disabled={disabled || !data.length}
          variant="link"
          size="link"
          onClick={() => onChange([...new Set([...selected, ...data.map(getId)])])}
        >
          {t('models.pullSelectAll')}
        </Button>
        <Button
          disabled={disabled || !selected.length}
          variant="link"
          size="link"
          onClick={() => onChange([])}
        >
          {t('models.pullClearSelect')}
        </Button>
      </div>
      <Table>
        <TableHeader>
          {table.getHeaderGroups().map((group) => (
            <TableRow key={group.id}>
              <TableHead className="w-10" />
              {group.headers.map((header) => (
                <TableHead key={header.id}>{flexRender(header.column.columnDef.header, header.getContext())}</TableHead>
              ))}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {table.getRowModel().rows.map((row) => (
            <TableRow key={row.id} data-state={ids.has(row.id) ? 'selected' : undefined}>
              <TableCell>
                <Checkbox
                  checked={ids.has(row.id)}
                  aria-label={label(row.original)}
                  disabled={disabled}
                  onCheckedChange={(checked) =>
                    onChange(checked ? [...selected, row.id] : selected.filter((id) => id !== row.id))
                  }
                />
              </TableCell>
              {row.getVisibleCells().map((cell) => (
                <TableCell key={cell.id} className="whitespace-normal [overflow-wrap:anywhere]">
                  {flexRender(cell.column.columnDef.cell, cell.getContext())}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {data.length ? (
        <DataTablePagination table={table} maxSize={100} />
      ) : (
        <span role="status" className="py-4 text-center text-sm text-muted-foreground">
          {empty ?? t('common.emptyData')}
        </span>
      )}
    </div>
  );
}
