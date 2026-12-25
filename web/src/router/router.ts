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
  defaultPreloadStaleTime: 0,
  defaultPendingMs: 150,
  defaultPendingMinMs: 0,
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
