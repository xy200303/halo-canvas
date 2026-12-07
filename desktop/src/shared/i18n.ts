import enUS from './locales/en-US.json';
import zhCN from './locales/zh-CN.json';

export type HaloLocale = 'zh-CN' | 'en-US';

const dicts: Record<HaloLocale, Record<string, unknown>> = {
  'zh-CN': zhCN,
  'en-US': enUS,
};

export function haloT(locale: HaloLocale, key: string): string {
  const parts = key.split('.');
  let cursor: unknown = dicts[locale] ?? dicts['zh-CN'];
  for (const part of parts) {
    if (!cursor || typeof cursor !== 'object') return key;
    cursor = (cursor as Record<string, unknown>)[part];
  }
  return typeof cursor === 'string' ? cursor : key;
}
