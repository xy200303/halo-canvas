import { Navigate, useSearchParams } from 'react-router-dom';

/**
 * Legacy `/studio` route redirector:
 * Consolidates scattered studio tabs into their single-purpose homes:
 * - `?tab=voice` -> `/assets?tab=voices` (Assets & Voice Library)
 * - `?tab=backup` | `?tab=pool` -> `/canvas?sync=1` (My Canvases Cloud Sync)
 * - default (`replica` / `publisher`) -> `/?mode=replica` (Home AI Video Replica)
 */
export function HaloStudioPage() {
  const [searchParams] = useSearchParams();
  const tab = searchParams.get('tab');
  if (tab === 'voice') {
    return <Navigate to="/assets?tab=voices" replace />;
  }
  if (tab === 'backup' || tab === 'pool') {
    return <Navigate to="/canvas?sync=1" replace />;
  }
  return <Navigate to="/?mode=replica" replace />;
}
