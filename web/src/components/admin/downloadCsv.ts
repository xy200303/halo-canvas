import { normalizeIsoToBeijingIfMatch } from '@/shared/beijingTime';

export function triggerCsvDownload(fileName: string, rows: Array<Record<string, string | number>>) {
  if (rows.length === 0) return;
  const headers = [...new Set(rows.flatMap((row) => Object.keys(row)))];
  const escapeCell = (val: string | number) => {
    const raw = String(val ?? '');
    const str = normalizeIsoToBeijingIfMatch(raw);
    if (str.includes(',') || str.includes('"') || str.includes('\n')) {
      return `"${str.replace(/"/g, '""')}"`;
    }
    return str;
  };
  const csvBody = [
    headers.map(escapeCell).join(','),
    ...rows.map((r) => headers.map((h) => escapeCell(r[h] ?? '')).join(',')),
  ].join('\r\n');
  const blob = new Blob([`\uFEFF${csvBody}`], { type: 'text/csv;charset=utf-8;' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName.endsWith('.csv') ? fileName : `${fileName}.csv`;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

export function exportFields(row: object) {
  const fields: Record<string, string> = {};
  for (const [key, value] of Object.entries(row)) {
    if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') {
      fields[key] = normalizeIsoToBeijingIfMatch(String(value));
    } else if (Array.isArray(value)) {
      fields[key] = value.map((item) => String(item)).join('; ');
    } else if (value && typeof value === 'object') {
      fields[key] = JSON.stringify(value);
    }
  }
  return fields;
}
