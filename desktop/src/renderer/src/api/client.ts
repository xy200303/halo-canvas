// Sole HTTP exit for Desktop renderer commercial requests (enforced by ESLint)

export interface LocalApiEnvelope<T> {
  ok: boolean;
  message?: string;
  data: T;
}

export async function haloLocalApi<T>(
  path: string,
  options: { method?: 'GET' | 'POST' | 'PUT' | 'DELETE'; body?: unknown } = {},
): Promise<T> {
  const resp = await fetch(path, {
    method: options.method ?? 'GET',
    headers: { 'Content-Type': 'application/json' },
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
  });
  const json = (await resp.json()) as LocalApiEnvelope<T>;
  if (!resp.ok || !json.ok) {
    throw new Error(json.message || `HTTP ${resp.status}`);
  }
  return json.data;
}
