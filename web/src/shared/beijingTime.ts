const BEIJING_DATETIME_PARTS = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
});

const ISO_TIMESTAMP_PATTERN =
  /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/;

function extractBeijingParts(value?: string | number | Date | null): Record<string, string> | null {
  if (value === null || value === undefined || value === '') return null;
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return null;
  const map: Record<string, string> = {};
  for (const part of BEIJING_DATETIME_PARTS.formatToParts(date)) {
    if (part.type !== 'literal') {
      map[part.type] = part.type === 'hour' && part.value === '24' ? '00' : part.value;
    }
  }
  return map;
}

/**
 * Formats any timestamp (ISO-8601 / RFC3339Nano / epoch ms / Date) into Beijing Standard Time (UTC+8):
 * `YYYY-MM-DD HH:mm:ss`
 */
export function formatBeijingDateTime(
  value?: string | number | Date | null,
  fallback = '-',
): string {
  const p = extractBeijingParts(value);
  if (!p) {
    return typeof value === 'string' && value.trim() ? value.trim() : fallback;
  }
  return `${p.year}-${p.month}-${p.day} ${p.hour}:${p.minute}:${p.second}`;
}

/**
 * Formats any timestamp into Beijing Standard Date (UTC+8): `YYYY-MM-DD`
 */
export function formatBeijingDate(
  value?: string | number | Date | null,
  fallback = '-',
): string {
  const p = extractBeijingParts(value);
  if (!p) {
    return typeof value === 'string' && value.trim() ? value.trim() : fallback;
  }
  return `${p.year}-${p.month}-${p.day}`;
}

/**
 * Normalizes ISO-8601 / RFC3339 strings to Beijing Standard Time (`YYYY-MM-DD HH:mm:ss`) when exporting CSV rows.
 */
export function normalizeIsoToBeijingIfMatch(raw: string): string {
  if (!ISO_TIMESTAMP_PATTERN.test(raw)) return raw;
  return formatBeijingDateTime(raw, raw);
}
