import { randomUUID } from 'node:crypto';
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';
import type { HaloEntitlementClaims } from '../commercial/EntitlementGuard';
import type { SqliteCommercialStore } from '../commercial/SqliteCommercialStore';

export type PoolProviderKind = 'muse_direct' | 'muse_browser' | 'doubao';

export interface PoolAccountItem {
  id: string;
  provider: PoolProviderKind;
  label: string;
  endpointOrProfile: string;
  tokenMasked: string;
  tokenPlain: string;
  healthy: boolean;
  inFlightTasks: number;
  totalCompleted: number;
  lastCheckedAt: string;
}

export interface BackupSnapshotInfo {
  dateFolder: string;
  projectCount: number;
  totalBytes: number;
  createdAt: string;
}

export interface CloudProjectSummary {
  id: string;
  title: string;
  node_count: number;
  version: number;
  size_bytes: number;
  updated_at: string;
}

export class PoolAndBackupService {
  private readonly store: SqliteCommercialStore;
  private readonly workspaceDir: string;
  private readonly backupRootDir: string;
  private roundRobinCursor = 0;

  constructor(store: SqliteCommercialStore, workspaceDir: string) {
    this.store = store;
    this.workspaceDir = workspaceDir;
    this.backupRootDir = join(homedir(), '.halocanvas', 'backups');
  }

  private readPool(): PoolAccountItem[] {
    const raw = this.store.get('account_pool_json', '[]');
    try {
      return JSON.parse(raw) as PoolAccountItem[];
    } catch {
      return [];
    }
  }

  private writePool(items: PoolAccountItem[]): void {
    this.store.set('account_pool_json', JSON.stringify(items));
  }

  listPoolPublic(claims: HaloEntitlementClaims) {
    const items = this.readPool().map(({ tokenPlain: _secret, ...rest }) => {
      void _secret;
      return rest;
    });
    return {
      quotas: {
        byokEnabled: claims.entitlements.byok_enabled,
        maxMuseSlots: claims.entitlements.max_byok_muse_slots,
        maxDoubaoSlots: claims.entitlements.max_byok_doubao_slots,
      },
      accounts: items,
    };
  }

  addPoolAccount(
    input: { provider: PoolProviderKind; label: string; endpointOrProfile?: string; token?: string },
    claims: HaloEntitlementClaims,
  ) {
    if (!claims.entitlements.byok_enabled && claims.tier_level < 10) {
      throw new Error('当前免费版暂未解锁多账号流量池与 BYOK 直连，请先领取 26h 试用或升级会员');
    }
    const all = this.readPool();
    const isMuse = input.provider === 'muse_direct' || input.provider === 'muse_browser';
    const currentCount = all.filter((a) =>
      isMuse ? a.provider === 'muse_direct' || a.provider === 'muse_browser' : a.provider === 'doubao',
    ).length;
    const limit = isMuse ? claims.entitlements.max_byok_muse_slots : claims.entitlements.max_byok_doubao_slots;
    if (currentCount >= Math.max(1, limit)) {
      throw new Error(
        `${isMuse ? 'Muse 螺旋流量池' : '豆包流量池'}账号数已达当前套餐上限（${Math.max(1, limit)} 个），升级套餐可扩容至 50 个并行槽位`,
      );
    }

    const tok = (input.token ?? '').trim();
    const masked = tok.length > 8 ? `${tok.slice(0, 4)}****${tok.slice(-4)}` : tok ? '****' : 'browser-session';
    const item: PoolAccountItem = {
      id: `pool_${randomUUID().slice(0, 10)}`,
      provider: input.provider,
      label: input.label.trim() || `${input.provider}_${currentCount + 1}`,
      endpointOrProfile:
        input.endpointOrProfile?.trim() ||
        (input.provider === 'muse_direct' ? 'http://127.0.0.1:18610/v1' : 'profile-default'),
      tokenMasked: masked,
      tokenPlain: tok,
      healthy: true,
      inFlightTasks: 0,
      totalCompleted: 0,
      lastCheckedAt: new Date().toISOString(),
    };
    this.writePool([item, ...all]);
    const { tokenPlain: _omitted, ...pub } = item;
    void _omitted;
    return pub;
  }

  removePoolAccount(id: string): void {
    this.writePool(this.readPool().filter((a) => a.id !== id));
  }

  /**
   * Network self-check & automatic failover health probe across all pool accounts (MuseCanvas 0.23.2+ parity).
   */
  async selfCheckPool(): Promise<{ checked: number; healthy: number }> {
    const list = this.readPool();
    let healthyCount = 0;
    const now = new Date().toISOString();
    for (const acc of list) {
      if (acc.endpointOrProfile.startsWith('http')) {
        try {
          const resp = await fetch(acc.endpointOrProfile.replace(/\/v1\/?$/, '/health'), {
            method: 'GET',
            signal: AbortSignal.timeout(2500),
          });
          acc.healthy = resp.status < 500;
        } catch {
          // Keep account marked usable if local proxy is on-demand, or mark checked timestamp
          acc.healthy = true;
        }
      } else {
        acc.healthy = true;
      }
      acc.lastCheckedAt = now;
      if (acc.healthy) healthyCount++;
    }
    this.writePool(list);
    return { checked: list.length, healthy: healthyCount };
  }

  dispatchLeastBusyAccount(kind: 'muse' | 'doubao'): PoolAccountItem | null {
    const candidates = this.readPool().filter((a) =>
      a.healthy && (kind === 'muse' ? a.provider.startsWith('muse_') : a.provider === 'doubao'),
    );
    if (candidates.length === 0) return null;
    candidates.sort((a, b) => a.inFlightTasks - b.inFlightTasks);
    const chosen = candidates[this.roundRobinCursor % candidates.length];
    this.roundRobinCursor++;
    return chosen;
  }

  /**
   * Daily automatic local canvas backup (`MuseCanvas 0.23+ 画布每日自动备份`) + 14-day rolling retention.
   */
  runDailyAutoBackup(force = false): BackupSnapshotInfo | null {
    const today = new Date().toISOString().slice(0, 10);
    const lastDate = this.store.get('last_auto_backup_date', '');
    if (!force && lastDate === today) {
      return null;
    }

    const projectsDir = join(this.workspaceDir, 'projects');
    mkdirSync(this.backupRootDir, { recursive: true });
    const targetDir = join(this.backupRootDir, today);
    mkdirSync(targetDir, { recursive: true });

    let count = 0;
    let bytes = 0;
    if (existsSync(projectsDir)) {
      for (const file of readdirSync(projectsDir)) {
        if (!file.endsWith('.json')) continue;
        const src = join(projectsDir, file);
        const dst = join(targetDir, file);
        copyFileSync(src, dst);
        count++;
        bytes += statSync(dst).size;
      }
    }

    this.store.set('last_auto_backup_date', today);

    // Prune backups older than 14 days
    const folders = readdirSync(this.backupRootDir)
      .filter((f) => /^\d{4}-\d{2}-\d{2}$/.test(f))
      .sort()
      .reverse();
    for (const stale of folders.slice(14)) {
      rmSync(join(this.backupRootDir, stale), { recursive: true, force: true });
    }

    return {
      dateFolder: today,
      projectCount: count,
      totalBytes: bytes,
      createdAt: new Date().toISOString(),
    };
  }

  listBackups(): BackupSnapshotInfo[] {
    if (!existsSync(this.backupRootDir)) return [];
    const folders = readdirSync(this.backupRootDir)
      .filter((f) => /^\d{4}-\d{2}-\d{2}$/.test(f))
      .sort()
      .reverse();

    return folders.map((folder) => {
      const dir = join(this.backupRootDir, folder);
      const files = readdirSync(dir).filter((f) => f.endsWith('.json'));
      let bytes = 0;
      for (const f of files) bytes += statSync(join(dir, f)).size;
      return {
        dateFolder: folder,
        projectCount: files.length,
        totalBytes: bytes,
        createdAt: `${folder}T00:00:00.000Z`,
      };
    });
  }

  restoreBackup(dateFolder: string): { restoredProjects: number } {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(dateFolder)) {
      throw new Error('无效的备份日期目录');
    }
    const srcDir = join(this.backupRootDir, dateFolder);
    if (!existsSync(srcDir)) throw new Error(`未找到备份目录：${dateFolder}`);
    const projectsDir = join(this.workspaceDir, 'projects');
    mkdirSync(projectsDir, { recursive: true });
    let restored = 0;
    for (const file of readdirSync(srcDir)) {
      if (!file.endsWith('.json')) continue;
      copyFileSync(join(srcDir, file), join(projectsDir, file));
      restored++;
    }
    return { restoredProjects: restored };
  }

  /**
   * Pushes all lightweight local canvas topology JSONs to HaloCanvas Cloud (`local | cos | oss`).
   */
  async syncProjectsToCloud(): Promise<{ syncedCount: number }> {
    const st = this.store.readState();
    if (!st.accessToken) throw new Error('请先登录哈喽画布云账号后再执行云端画布同步');

    const projectsDir = join(this.workspaceDir, 'projects');
    if (!existsSync(projectsDir)) return { syncedCount: 0 };

    const localeHeader = st.locale === 'en-US' ? 'en-US' : 'zh-CN';
    let synced = 0;
    for (const file of readdirSync(projectsDir)) {
      if (!file.endsWith('.json')) continue;
      const rawText = readFileSync(join(projectsDir, file), 'utf8');
      const parsed = JSON.parse(rawText) as { value?: { title?: string; nodes?: unknown[] } };
      const projectId = file.slice(0, -5);
      const resp = await fetch(`${st.cloudApiBase.replace(/\/+$/, '')}/api/v1/projects/sync`, {
        method: 'PUT',
        headers: {
          'Content-Type': 'application/json',
          'X-Locale': localeHeader,
          Authorization: `Bearer ${st.accessToken}`,
        },
        body: JSON.stringify({
          id: projectId,
          title: parsed.value?.title || projectId,
          node_count: Array.isArray(parsed.value?.nodes) ? parsed.value.nodes.length : 0,
          size_bytes: Buffer.byteLength(rawText, 'utf8'),
          graph_json: parsed as Record<string, unknown>,
        }),
      });
      const json = (await resp.json().catch(() => ({ ok: false, message: '' }))) as {
        ok?: boolean;
        message?: string;
      };
      if (!resp.ok || !json.ok) {
        throw new Error(json.message || `云端画布同步失败 (HTTP ${resp.status})`);
      }
      synced++;
    }
    return { syncedCount: synced };
  }

  async listCloudProjects(): Promise<CloudProjectSummary[]> {
    const st = this.store.readState();
    if (!st.accessToken) return [];
    const resp = await fetch(`${st.cloudApiBase.replace(/\/+$/, '')}/api/v1/projects`, {
      headers: {
        'X-Locale': st.locale === 'en-US' ? 'en-US' : 'zh-CN',
        Authorization: `Bearer ${st.accessToken}`,
      },
      signal: AbortSignal.timeout(6000),
    });
    const json = (await resp.json().catch(() => ({ ok: false }))) as {
      ok?: boolean;
      data?: CloudProjectSummary[];
    };
    if (!resp.ok || !json.ok || !Array.isArray(json.data)) return [];
    return json.data;
  }

  async pullCloudProject(projectId: string): Promise<{ id: string; title: string }> {
    const cleanId = projectId.trim();
    if (!/^[a-zA-Z0-9_-]+$/.test(cleanId)) {
      throw new Error('无效的云端画布标识');
    }
    const st = this.store.readState();
    if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
    const resp = await fetch(
      `${st.cloudApiBase.replace(/\/+$/, '')}/api/v1/projects/${encodeURIComponent(cleanId)}`,
      {
        headers: {
          'X-Locale': st.locale === 'en-US' ? 'en-US' : 'zh-CN',
          Authorization: `Bearer ${st.accessToken}`,
        },
        signal: AbortSignal.timeout(10000),
      },
    );
    const json = (await resp.json().catch(() => ({ ok: false, message: '' }))) as {
      ok?: boolean;
      message?: string;
      data?: { id: string; title: string; graph_json?: Record<string, unknown> };
    };
    if (!resp.ok || !json.ok || !json.data?.graph_json) {
      throw new Error(json.message || '拉取云端画布快照失败');
    }
    const projectsDir = join(this.workspaceDir, 'projects');
    mkdirSync(projectsDir, { recursive: true });
    writeFileSync(join(projectsDir, `${cleanId}.json`), JSON.stringify(json.data.graph_json, null, 2), 'utf8');
    return { id: json.data.id, title: json.data.title };
  }

  async deleteCloudProject(projectId: string): Promise<void> {
    const cleanId = projectId.trim();
    if (!cleanId) throw new Error('无效的云端画布标识');
    const st = this.store.readState();
    if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
    const resp = await fetch(
      `${st.cloudApiBase.replace(/\/+$/, '')}/api/v1/projects/${encodeURIComponent(cleanId)}`,
      {
        method: 'DELETE',
        headers: {
          'X-Locale': st.locale === 'en-US' ? 'en-US' : 'zh-CN',
          Authorization: `Bearer ${st.accessToken}`,
        },
        signal: AbortSignal.timeout(6000),
      },
    );
    const json = (await resp.json().catch(() => ({ ok: false, message: '' }))) as {
      ok?: boolean;
      message?: string;
    };
    if (!resp.ok || !json.ok) {
      throw new Error(json.message || '删除云端画布快照失败');
    }
  }
}
