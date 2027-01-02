import { QueryClient } from '@tanstack/react-query';

export interface ApiEnvelope<T> {
  ok?: boolean;
  code?: number | string;
  message?: string;
  request_id?: string;
  data: T;
}

export interface PageResult<T> {
  items: T[];
  list: T[];
  total: number;
  page: number;
  page_size: number;
}

export class AdminApiError extends Error {
  public readonly status: number;
  public readonly code: string;
  public readonly requestId?: string;

  constructor(status: number, code: string, message: string, requestId?: string) {
    super(message);
    this.name = 'AdminApiError';
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      refetchOnWindowFocus: false,
      retry: (failureCount, error) => {
        if (error instanceof AdminApiError && (error.status === 401 || error.status === 403 || error.status === 404)) {
          return false;
        }
        return failureCount < 1;
      },
    },
    mutations: {
      retry: false,
    },
  },
});

let onUnauthorizedCallback: (() => void) | null = null;

export function registerUnauthorizedHandler(cb: () => void): void {
  onUnauthorizedCallback = cb;
}

/**
 * Generates an unprefixed standard 36-char RFC 9562 UUIDv7 (`xxxxxxxx-xxxx-7xxx-yxxx-xxxxxxxxxxxx`).
 */
export function generateUuidV7(): string {
  const bytes = new Uint8Array(16);
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < 16; i += 1) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }

  const now = BigInt(Date.now());
  bytes[0] = Number((now >> 40n) & 0xffn);
  bytes[1] = Number((now >> 32n) & 0xffn);
  bytes[2] = Number((now >> 24n) & 0xffn);
  bytes[3] = Number((now >> 16n) & 0xffn);
  bytes[4] = Number((now >> 8n) & 0xffn);
  bytes[5] = Number(now & 0xffn);

  // version 7 (0111)
  bytes[6] = (bytes[6] & 0x0f) | 0x70;
  // variant RFC 9562 (10xx)
  bytes[8] = (bytes[8] & 0x3f) | 0x80;

  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20, 32)}`;
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined | null>;
  token?: string | null;
  headers?: Record<string, string>;
  skipUnauthorizedHook?: boolean;
  signal?: AbortSignal;
}

export function buildQueryString(query?: RequestOptions['query']): string {
  if (!query) return '';
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && v !== '') {
      params.set(k, String(v));
    }
  }
  const qs = params.toString();
  return qs ? `?${qs}` : '';
}

function isEnvelopeSuccess<T>(json: ApiEnvelope<T> | null): json is ApiEnvelope<T> {
  if (!json || typeof json !== 'object') return false;
  if (json.ok === true) return true;
  if (json.ok === false) return false;
  if (json.code === 0 || json.code === '0' || json.code === 'OK') return true;
  return 'data' in json && json.code === undefined;
}

export function normalizePage<T>(raw: unknown, fallbackPage = 1, fallbackPageSize = 20): PageResult<T> {
  if (Array.isArray(raw)) {
    return {
      items: raw as T[],
      list: raw as T[],
      total: raw.length,
      page: fallbackPage,
      page_size: fallbackPageSize,
    };
  }
  if (raw && typeof raw === 'object') {
    const obj = raw as Record<string, unknown>;
    const arr = Array.isArray(obj.items)
      ? (obj.items as T[])
      : Array.isArray(obj.list)
        ? (obj.list as T[])
        : [];
    const total = typeof obj.total === 'number' && Number.isFinite(obj.total) ? obj.total : arr.length;
    const page = typeof obj.page === 'number' && obj.page > 0 ? obj.page : fallbackPage;
    const pageSize = typeof obj.page_size === 'number' && obj.page_size > 0 ? obj.page_size : fallbackPageSize;
    return {
      items: arr,
      list: arr,
      total,
      page,
      page_size: pageSize,
    };
  }
  return {
    items: [],
    list: [],
    total: 0,
    page: fallbackPage,
    page_size: fallbackPageSize,
  };
}

export async function adminRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { method = 'GET', body, query, token, headers = {}, skipUnauthorizedHook = false, signal } = options;
  const activeToken =
    token !== undefined ? token : typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_token') : null;
  const locale = (typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_locale') : null) || 'zh-CN';
  const requestId = headers['X-Request-Id'] || generateUuidV7();

  const finalHeaders: Record<string, string> = {
    Accept: 'application/json',
    'X-Locale': locale,
    'X-Request-Id': requestId,
    ...headers,
  };
  if (body !== undefined) {
    finalHeaders['Content-Type'] = 'application/json';
  }
  if (activeToken) {
    finalHeaders.Authorization = `Bearer ${activeToken}`;
  }

  const resp = await fetch(`${path}${buildQueryString(query)}`, {
    method,
    headers: finalHeaders,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    signal,
  });

  const text = await resp.text();
  let json: ApiEnvelope<T> | null = null;
  if (text) {
    try {
      json = JSON.parse(text) as ApiEnvelope<T>;
    } catch {
      throw new AdminApiError(resp.status, 'INVALID_JSON', `Non-JSON response (${resp.status})`, requestId);
    }
  }

  if (resp.status === 401 && !skipUnauthorizedHook && onUnauthorizedCallback) {
    const currentStored = typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_token') : null;
    if (!activeToken || activeToken === currentStored) {
      onUnauthorizedCallback();
    }
  }

  if (!resp.ok || !isEnvelopeSuccess(json)) {
    throw new AdminApiError(
      resp.status,
      String(json?.code ?? `HTTP_${resp.status}`),
      json?.message || `HTTP ${resp.status}`,
      json?.request_id || requestId,
    );
  }

  return json.data;
}

export async function fetchAllAdminPages<T>(
  path: string,
  query?: RequestOptions['query'],
  maxPages = 10,
): Promise<T[]> {
  const pageSize = 200;
  const all: T[] = [];
  for (let page = 1; page <= maxPages; page += 1) {
    const raw = await adminRequest<unknown>(path, {
      query: {
        ...query,
        page,
        page_size: pageSize,
      },
    });
    const res = normalizePage<T>(raw, page, pageSize);
    all.push(...res.items);
    if (res.items.length < pageSize || all.length >= res.total) {
      break;
    }
  }
  return all;
}
