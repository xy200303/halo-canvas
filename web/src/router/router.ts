import { createRouter, parseSearchWith, stringifySearchWith } from '@tanstack/react-router';
import { routeTree } from '@/routeTree.gen';

export const routerBasepath = import.meta.env.BASE_URL.replace(/\/+$/, '') || '/';

export function normalizeAppPathname(pathname: string): string {
  if (routerBasepath !== '/' && pathname === routerBasepath) {
    return '/';
  }
  if (routerBasepath !== '/' && pathname.startsWith(routerBasepath + '/')) {
    return pathname.slice(routerBasepath.length) || '/';
  }
  return pathname || '/';
}

export const router = createRouter({
  routeTree,
  basepath: routerBasepath,
  parseSearch: parseSearchWith((value) => value),
  stringifySearch: stringifySearchWith(JSON.stringify),
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 15_000,
  defaultPendingMs: 180,
  defaultPendingMinMs: 220,
  defaultViewTransition: {
    types: ({ fromLocation, toLocation }) =>
      fromLocation && fromLocation.pathname !== toLocation.pathname ? ['route-fade'] : false,
  },
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
