export function authSearch(input: Record<string, unknown>): { redirect?: string; code?: string; state?: string } {
  return {
    redirect: typeof input.redirect === 'string' ? input.redirect : undefined,
    code: typeof input.code === 'string' ? input.code : undefined,
    state: typeof input.state === 'string' ? input.state : undefined,
  };
}

export function signedInTarget(target?: string, fallback = '/dashboard') {
  if (!target?.startsWith('/') || target.startsWith('//') || target.includes('\\') || /[\r\n\t]/.test(target)) {
    return fallback;
  }
  const basepath = import.meta.env.BASE_URL.replace(/\/+$/, '');
  const url = new URL(target, 'https://app.invalid');
  let strippedPath = url.pathname;
  if (basepath && (strippedPath === basepath || strippedPath.startsWith(basepath + '/'))) {
    strippedPath = strippedPath.slice(basepath.length) || '/';
  }
  if (strippedPath === '/' || strippedPath.startsWith('//') || /^\/(login)(?:\/|$)/i.test(strippedPath)) {
    return fallback;
  }
  return strippedPath + url.search;
}

export function signedInNavigateOptions(target?: string, fallback = '/dashboard') {
  const resolved = signedInTarget(target, fallback);
  const url = new URL(resolved, 'https://app.invalid');
  const searchObj = adminSearch(Object.fromEntries(url.searchParams.entries()));
  return Object.keys(searchObj).length > 0
    ? { to: url.pathname, search: searchObj }
    : { to: url.pathname };
}

export function adminSearch(input: Record<string, unknown>): Record<string, string> {
  const entries = Object.entries(input).filter((entry): entry is [string, string] => {
    const [key, value] = entry;
    if (typeof value !== 'string') return false;
    if (!/(^|_)page(_size)?$/.test(key)) return true;
    return Number.isSafeInteger(Number(value)) && Number(value) > 0;
  });
  return Object.fromEntries(entries);
}
