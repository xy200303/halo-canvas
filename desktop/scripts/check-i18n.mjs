import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

function flattenKeys(obj, prefix = '') {
  const out = new Map();
  for (const [k, v] of Object.entries(obj)) {
    const next = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      for (const [ck, cv] of flattenKeys(v, next)) out.set(ck, cv);
    } else {
      out.set(next, String(v ?? ''));
    }
  }
  return out;
}

const zh = flattenKeys(JSON.parse(readFileSync(resolve(import.meta.dirname, '../src/shared/locales/zh-CN.json'), 'utf8')));
const en = flattenKeys(JSON.parse(readFileSync(resolve(import.meta.dirname, '../src/shared/locales/en-US.json'), 'utf8')));

const errors = [];
for (const [k, val] of zh) {
  if (!en.has(k)) errors.push(`Missing in en-US.json: ${k}`);
  if (!val.trim()) errors.push(`Empty in zh-CN.json: ${k}`);
}
for (const [k, val] of en) {
  if (!zh.has(k)) errors.push(`Extra in en-US.json: ${k}`);
  if (!val.trim()) errors.push(`Empty in en-US.json: ${k}`);
}

if (errors.length > 0) {
  console.error('Desktop i18n check FAILED:\n' + errors.join('\n'));
  process.exit(1);
}
console.log(`Desktop i18n check PASSED (${zh.size} keys matched across zh-CN & en-US).`);
