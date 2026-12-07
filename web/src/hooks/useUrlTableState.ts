import { useCallback } from 'react';
import { useSearchParams } from 'react-router-dom';

/**
 * Synchronizes server-side pagination (`page`, `page_size <= 200`) and search filters to URL Query
 * so refreshes, deep links, and back-navigation preserve table position.
 */
export function useUrlTableState(defaultPageSize = 20) {
  const [searchParams, setSearchParams] = useSearchParams();
  const page = Math.max(1, Number(searchParams.get('page') || '1'));
  const pageSize = Math.min(200, Math.max(1, Number(searchParams.get('page_size') || String(defaultPageSize))));
  const keyword = searchParams.get('q') || '';

  const updateQuery = useCallback(
    (patch: { page?: number; pageSize?: number; q?: string }) => {
      const next = new URLSearchParams(searchParams);
      if (patch.page !== undefined) next.set('page', String(patch.page));
      if (patch.pageSize !== undefined) next.set('page_size', String(Math.min(200, patch.pageSize)));
      if (patch.q !== undefined) {
        if (patch.q) next.set('q', patch.q);
        else next.delete('q');
      }
      setSearchParams(next, { replace: true });
    },
    [searchParams, setSearchParams],
  );

  return { page, pageSize, keyword, updateQuery };
}
