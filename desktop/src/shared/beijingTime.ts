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
 * Formats any timestamp into Beijing Standard Time (UTC+8): `YYYY-MM-DD HH:mm:ss`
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
 * Formats any timestamp into Beijing Standard Date & Minute (UTC+8): `YYYY-MM-DD HH:mm`
 */
export function formatBeijingDateMinute(
  value?: string | number | Date | null,
  fallback = '',
): string {
  const p = extractBeijingParts(value);
  if (!p) {
    return typeof value === 'string' && value.trim() ? value.trim() : fallback;
  }
  return `${p.year}-${p.month}-${p.day} ${p.hour}:${p.minute}`;
}

/**
 * Formats any timestamp into Beijing Standard Date (UTC+8): `YYYY-MM-DD`
 */
export function formatBeijingDate(
  value?: string | number | Date | null,
  fallback = '',
): string {
  const p = extractBeijingParts(value);
  if (!p) {
    return typeof value === 'string' && value.trim() ? value.trim() : fallback;
  }
  return `${p.year}-${p.month}-${p.day}`;
}
