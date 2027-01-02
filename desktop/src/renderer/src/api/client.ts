// Sole HTTP exit for Desktop renderer commercial requests (enforced by ESLint)

export interface LocalApiEnvelope<T> {
  ok: boolean;
  code?: string;
  message?: string;
  data: T;
}

export async function haloLocalApi<T>(
  path: string,
  options: { method?: 'GET' | 'POST' | 'PUT' | 'DELETE'; body?: unknown } = {},
): Promise<T> {
  let resp: Response;
  try {
    resp = await fetch(path, {
      method: options.method ?? 'GET',
      headers: { 'Content-Type': 'application/json' },
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    });
  } catch {
    throw new Error('本地画布网关连接异常，请稍后重试');
  }
  const json = (await resp.json().catch(() => null)) as LocalApiEnvelope<T> | null;
  if (resp.status === 401 && !path.includes('/api/halo/auth/')) {
    if (typeof window !== 'undefined') {
      window.dispatchEvent(new CustomEvent('halocanvas:session-expired'));
    }
  }
  if (!resp.ok || !json || !json.ok) {
    throw new Error(json?.message || `请求失败 (${resp.status})`);
  }
  return json.data;
}

export async function haloLocalUploadBinary<T>(
  path: string,
  file: Blob,
  contentType?: string,
): Promise<T> {
  const mime = contentType || file.type || 'application/octet-stream';
  let resp: Response;
  try {
    resp = await fetch(path, {
      method: 'POST',
      headers: {
        'Content-Type': mime,
        'X-Media-Content-Type': mime,
      },
      body: file,
    });
  } catch {
    throw new Error('本地画布网关连接异常，请稍后重试');
  }
  const json = (await resp.json().catch(() => null)) as LocalApiEnvelope<T> | null;
  if (resp.status === 401 && !path.includes('/api/halo/auth/')) {
    if (typeof window !== 'undefined') {
      window.dispatchEvent(new CustomEvent('halocanvas:session-expired'));
    }
  }
  if (!resp.ok || !json || !json.ok) {
    throw new Error(json?.message || `上传失败 (${resp.status})`);
  }
  return json.data;
}
