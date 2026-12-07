import { mkdirSync } from 'node:fs';
import { dirname } from 'node:path';
import { DatabaseSync } from 'node:sqlite';

export interface StoredCommercialState {
  locale: 'zh-CN' | 'en-US';
  cloudApiBase: string;
  accessToken: string;
  userJson: string;
  entitlementJwt: string;
  entitlementPublicKeyHex: string;
  walletJson: string;
  spendConfirmThreshold: number;
  fullscreenPref: boolean;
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
  }

  get(key: string, fallback = ''): string {
    const row = this.db.prepare('SELECT value FROM halo_kv WHERE key = ?').get(key) as { value: string } | undefined;
    return row ? row.value : fallback;
  }

  set(key: string, value: string): void {
    this.db
      .prepare('INSERT INTO halo_kv (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value')
      .run(key, value);
  }

  readState(): StoredCommercialState {
    const rawLocale = this.get('locale', 'zh-CN');
    return {
      locale: rawLocale === 'en-US' ? 'en-US' : 'zh-CN',
      cloudApiBase: this.get('cloud_api_base', process.env.CLOUD_API_BASE || 'http://127.0.0.1:8080'),
      accessToken: this.get('access_token', ''),
      userJson: this.get('user_json', ''),
      entitlementJwt: this.get('entitlement_jwt', ''),
      entitlementPublicKeyHex: this.get('entitlement_pubkey_hex', ''),
      walletJson: this.get('wallet_json', ''),
      spendConfirmThreshold: Number(this.get('spend_confirm_threshold', '100')) || 100,
      fullscreenPref: this.get('fullscreen_pref', 'true') !== 'false',
    };
  }

  close(): void {
    this.db.close();
  }
}
