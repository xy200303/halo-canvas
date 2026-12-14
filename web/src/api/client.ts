// Sole HTTP transport exit for Web Admin (enforced by ESLint no-restricted-globals)

export interface ApiEnvelope<T> {
  ok: boolean;
  code: string;
  message: string;
  data: T;
}

export interface PagePayload<T> {
  list: T[];
  total: number;
  page: number;
  page_size: number;
}

export class AdminApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

type UnauthorizedListener = () => void;
let onUnauthorizedHandler: UnauthorizedListener | null = null;

export function registerUnauthorizedHandler(fn: UnauthorizedListener) {
  onUnauthorizedHandler = fn;
}

export async function adminRequest<T>(
  path: string,
  options: {
    method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
    body?: unknown;
    token?: string | null;
    locale?: string;
    signal?: AbortSignal;
    skipUnauthorizedHook?: boolean;
  } = {},
): Promise<T> {
  const locale = options.locale || window.localStorage.getItem('halo_admin_locale') || 'zh-CN';
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    'X-Locale': locale,
  };
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`;
  }

  let resp: Response;
  try {
    resp = await fetch(path, {
      method: options.method ?? 'GET',
      headers,
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
      signal: options.signal,
    });
  } catch {
    throw new AdminApiError(
      503,
      'NETWORK_ERROR',
      locale === 'en-US'
        ? 'Unable to connect to backend service; please check your network'
        : '无法连接后端服务，请检查网络或确认后端服务已启动',
    );
  }

  let json: ApiEnvelope<T> | null;
  try {
    json = (await resp.json()) as ApiEnvelope<T>;
  } catch {
    json = null;
  }

  if (resp.status === 401 && !options.skipUnauthorizedHook && onUnauthorizedHandler) {
    onUnauthorizedHandler();
  }

  if (!resp.ok || !json || !json.ok) {
    throw new AdminApiError(
      resp.status,
      json?.code || `HTTP_${resp.status}`,
      json?.message || json?.code || `HTTP ${resp.status}`,
    );
  }
  return json.data;
}
