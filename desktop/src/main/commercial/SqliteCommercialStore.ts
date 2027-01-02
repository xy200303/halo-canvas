import { mkdirSync } from 'node:fs';
import { dirname } from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import Decimal from 'decimal.js';

declare const __HALO_CLOUD_API_BASE__: string | undefined;

export interface StoredCommercialState {
  locale: 'zh-CN' | 'en-US';
  cloudApiBase: string;
  accessToken: string;
  userJson: string;
  entitlementJwt: string;
  entitlementPublicKeyHex: string;
  walletJson: string;
  spendConfirmThresholdYuan: string;
  billingDisplayMode: 'credits' | 'cny';
  creditsPerYuan: string;
  fullscreenPref: boolean;
}

export function resolveCloudApiBase(): string {
  const fromRuntimeEnv =
    process.env.HALO_CLOUD_API_BASE?.trim() || process.env.CLOUD_API_BASE?.trim();
  if (fromRuntimeEnv) return fromRuntimeEnv.replace(/\/+$/, '');
  if (typeof __HALO_CLOUD_API_BASE__ === 'string' && __HALO_CLOUD_API_BASE__.trim()) {
    return __HALO_CLOUD_API_BASE__.trim().replace(/\/+$/, '');
  }
  return 'https://halo.etvec.cn';
}

export class SqliteCommercialStore {
  private readonly db: DatabaseSync;

  constructor(dbFilePath: string) {
    mkdirSync(dirname(dbFilePath), { recursive: true });
    this.db = new DatabaseSync(dbFilePath);
    this.db.exec('PRAGMA journal_mode = WAL;');
    this.db.exec(`
      CREATE TABLE IF NOT EXISTS halo_kv (
        key TEXT PRIMARY KEY,
        value TEXT NOT NULL
      );
    `);
    const activeCloudBase = resolveCloudApiBase();
    const prevCloudBase = this.get('last_cloud_api_base', '');
    if (prevCloudBase !== activeCloudBase) {
      if (prevCloudBase !== '') {
        this.clearAuthSession();
      }
      this.set('last_cloud_api_base', activeCloudBase);
    }
  }

  get(key: string, fallback = ''): string {
    const row = this.db.prepare('SELECT value FROM halo_kv WHERE key = ?').get(key) as
      | { value: string }
      | undefined;
    return row ? row.value : fallback;
  }

  set(key: string, value: string): void {
    this.db
      .prepare(
        'INSERT INTO halo_kv (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value',
      )
      .run(key, value);
  }

  clearAuthSession(): void {
    this.set('access_token', '');
    this.set('user_json', '');
    this.set('entitlement_jwt', '');
    this.set('entitlement_pubkey_hex', '');
    this.set('wallet_json', '');
    this.set('official_models_cache_json', '');
  }

  readState(): StoredCommercialState {
    const rawLocale = this.get('locale', 'zh-CN');
    const rawDisplayMode = this.get('billing_display_mode', 'credits');
    const rawRatio = this.get('credits_per_yuan', '100');
    let thresholdYuan = this.get('spend_confirm_threshold_yuan', '');
    if (!thresholdYuan) {
      const legacyCredits = this.get('spend_confirm_threshold', '');
      if (legacyCredits) {
        try {
          thresholdYuan = Decimal.max(0, new Decimal(legacyCredits).div(100)).toString();
        } catch {
          thresholdYuan = '1.00';
        }
      } else {
        thresholdYuan = '1.00';
      }
    }

    return {
      locale: rawLocale === 'en-US' ? 'en-US' : 'zh-CN',
      cloudApiBase: resolveCloudApiBase(),
      accessToken: this.get('access_token', ''),
      userJson: this.get('user_json', ''),
      entitlementJwt: this.get('entitlement_jwt', ''),
      entitlementPublicKeyHex: this.get('entitlement_pubkey_hex', ''),
      walletJson: this.get('wallet_json', ''),
      spendConfirmThresholdYuan: thresholdYuan,
      billingDisplayMode: rawDisplayMode === 'cny' ? 'cny' : 'credits',
      creditsPerYuan: rawRatio || '100',
      fullscreenPref: this.get('fullscreen_pref', 'false') === 'true',
    };
  }

  close(): void {
    this.db.close();
  }
}
