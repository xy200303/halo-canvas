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
  const stripped = basepath && target.startsWith(basepath + '/') ? target.slice(basepath.length) : target;
  const { pathname } = new URL(stripped, 'https://app.invalid');
  if (pathname === '/' || pathname.startsWith('//') || /^\/(login)(?:\/|$)/i.test(pathname)) {
    return fallback;
  }
  return pathname;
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
