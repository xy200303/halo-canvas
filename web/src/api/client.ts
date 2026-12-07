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

export async function adminRequest<T>(
  path: string,
  options: {
    method?: 'GET' | 'POST' | 'PUT' | 'DELETE';
    body?: unknown;
    token?: string | null;
    locale?: string;
    signal?: AbortSignal;
  } = {},
): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    'X-Locale': options.locale || 'zh-CN',
  };
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`;
  }
  const resp = await fetch(path, {
    method: options.method ?? 'GET',
    headers,
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    signal: options.signal,
  });
  const json = (await resp.json()) as ApiEnvelope<T>;
  if (!resp.ok || !json.ok) {
    throw new Error(json.message || json.code || `HTTP ${resp.status}`);
  }
  return json.data;
}
