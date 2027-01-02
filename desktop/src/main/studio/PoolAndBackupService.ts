import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { formatBeijingDate } from '../../shared/beijingTime';
import type { SqliteCommercialStore } from '../commercial/SqliteCommercialStore';

export interface BackupSnapshotInfo {
  dateFolder: string;
  projectCount: number;
  totalBytes: number;
  createdAt: string;
}

export class PoolAndBackupService {
  private readonly store: SqliteCommercialStore;
  private readonly workspaceDir: string;
  private readonly backupRootDir: string;

  constructor(store: SqliteCommercialStore, workspaceDir: string) {
    this.store = store;
    this.workspaceDir = workspaceDir;
    this.backupRootDir = join(dirname(workspaceDir), 'backups');
  }

  /**
   * Daily automatic local canvas backup + 14-day rolling retention.
   */
  runDailyAutoBackup(force = false): BackupSnapshotInfo | null {
    const today = formatBeijingDate(new Date());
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

  async syncProjectsToCloud(): Promise<{
    localSnapshot: BackupSnapshotInfo | null;
    cloudSyncedCount: number;
    cloudSkipped: boolean;
  }> {
    const localSnapshot = this.runDailyAutoBackup(true);
    const st = this.store.readState();
    if (!st.accessToken || !st.cloudApiBase) {
      return { localSnapshot, cloudSyncedCount: 0, cloudSkipped: true };
    }
    const projectsDir = join(this.workspaceDir, 'projects');
    if (!existsSync(projectsDir)) {
      return { localSnapshot, cloudSyncedCount: 0, cloudSkipped: false };
    }
    const base = st.cloudApiBase.replace(/\/+$/, '');
    let cloudSyncedCount = 0;
    for (const file of readdirSync(projectsDir)) {
      if (!file.endsWith('.json')) continue;
      try {
        const rawText = readFileSync(join(projectsDir, file), 'utf8');
        const parsed = JSON.parse(rawText) as {
          value?: { id?: string; title?: string; nodes?: unknown[] };
          id?: string;
          title?: string;
          nodes?: unknown[];
        };
        const doc = parsed?.value && typeof parsed.value === 'object' ? parsed.value : parsed;
        const projId = String(doc?.id || file.slice(0, -5)).trim();
        if (!projId) continue;
        const graphText = JSON.stringify(doc);
        const resp = await fetch(`${base}/api/v1/projects/sync`, {
          method: 'PUT',
          headers: {
            'Content-Type': 'application/json',
            'X-Locale': st.locale === 'en-US' ? 'en-US' : 'zh-CN',
            Authorization: `Bearer ${st.accessToken}`,
          },
          body: JSON.stringify({
            id: projId,
            title: doc?.title || projId,
            node_count: Array.isArray(doc?.nodes) ? doc.nodes.length : 0,
            size_bytes: Buffer.byteLength(graphText, 'utf8'),
            graph_json: doc,
          }),
          signal: AbortSignal.timeout(15000),
        });
        if (resp.ok) {
          cloudSyncedCount += 1;
        }
      } catch {
        // Best-effort per-project sync
      }
    }
    return { localSnapshot, cloudSyncedCount, cloudSkipped: false };
  }
}
