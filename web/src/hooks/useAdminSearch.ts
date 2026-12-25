import { useNavigate, useSearch } from '@tanstack/react-router';

export function useAdminSearch() {
  const search = useSearch({ from: '/_authenticated' });
  const navigate = useNavigate();

  function updateSearch(next: Record<string, string>) {
    void navigate({ to: '.', search: next });
  }

  return { search, updateSearch };
}
