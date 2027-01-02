import type { ColumnDef, RowSelectionState, SortingState } from '@tanstack/react-table';

export function tablePage(params: Readonly<Record<string, string>>, prefix: string, defaultSize = 20, maxSize = 200) {
  const key = prefix ? prefix + '_' : '';
  const page = Number(params[key + 'page']);
  const size = Number(params[key + 'page_size']);
  return {
    page: Number.isSafeInteger(page) && page > 0 ? page : 1,
    pageSize: Number.isSafeInteger(size) && size > 0 ? Math.min(size, maxSize) : defaultSize,
  };
}

export function applyFilters(current: Record<string, string>, prefix: string, values: Record<string, string>) {
  const key = prefix ? prefix + '_' : '';
  const next = { ...current, [key + 'page']: '1' };
  for (const [name, value] of Object.entries(values)) {
    const text = value.trim();
    if (text) next[key + name] = text;
    else delete next[key + name];
  }
  return next;
}

export function tableSorting<T>(value: string | undefined, columns: ColumnDef<T>[]): SortingState {
  if (!value) return [];
  const desc = value.startsWith('-');
  const id = desc ? value.slice(1) : value;
  const allowed = columns.some((column) => {
    const field = column.id ?? ('accessorKey' in column ? column.accessorKey : undefined);
    return column.enableSorting && field === id;
  });
  return allowed ? [{ id, desc }] : [];
}

export function selectedRecords<T>(
  rows: readonly T[],
  key: keyof T,
  ids: RowSelectionState,
  previous?: ReadonlyMap<string, T>,
): Map<string, T> {
  const selected = new Map<string, T>();
  if (previous) {
    for (const [id, row] of previous) {
      if (ids[id] === true) selected.set(id, row);
    }
  }
  for (const row of rows) {
    const id = String(row[key]);
    if (ids[id] === true) selected.set(id, row);
  }
  return selected;
}
