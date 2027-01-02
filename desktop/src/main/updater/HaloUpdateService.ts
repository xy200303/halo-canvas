import { createHash } from 'node:crypto';
import { createReadStream, createWriteStream, existsSync, mkdirSync, readFileSync, renameSync, rmSync } from 'node:fs';
import os from 'node:os';
import { basename, extname, join } from 'node:path';
import { app, shell } from 'electron';
import type { SqliteCommercialStore } from '../commercial/SqliteCommercialStore';

export interface HaloAppRelease {
  id: string;
  platform: string;
  version: string;
  min_version: string;
  download_url: string;
  sha256?: string;
  is_active?: boolean;
  release_notes: string;
  is_mandatory: boolean;
  published_at: string;
}

export function assertSafeHttpUrl(rawUrl: string): string {
  const trimmed = rawUrl.trim();
  if (!URL.canParse(trimmed)) {
    throw new Error('更新下载地址格式无效');
  }
  const parsed = new URL(trimmed);
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    throw new Error('仅支持通过 http/https 协议下载或打开更新地址');
  }
  return parsed.toString();
}

export function filterCompatibleReleases(
  rawReleases: HaloAppRelease[],
  currentPlatform: string,
): HaloAppRelease[] {
  const normalizedCurrent = currentPlatform.trim().toLowerCase();
  return rawReleases.filter((r) => {
    if (!r || !r.version || r.is_active === false) return false;
    const relPlatform = typeof r.platform === 'string' ? r.platform.trim().toLowerCase() : '';
    return !relPlatform || relPlatform === normalizedCurrent || relPlatform === 'all';
  });
}

export function computeFileSha256(filePath: string): Promise<string> {
  return new Promise<string>((resolve, reject) => {
    const hash = createHash('sha256');
    const stream = createReadStream(filePath);
    stream.on('error', reject);
    stream.on('data', (chunk) => hash.update(chunk));
    stream.on('end', () => resolve(hash.digest('hex').toLowerCase()));
  });
}

export interface HaloAnnouncementItem {
  id: string;
  title: string;
  content: string;
  created_at?: string;
}

export type HaloUpdateLifecycleState =
  | 'idle'
  | 'checking'
  | 'up_to_date'
  | 'available'
  | 'downloading'
  | 'downloaded'
  | 'error';

export interface HaloUpdateStatus {
  state: HaloUpdateLifecycleState;
  currentVersion: string;
  platform: string;
  hasUpdate: boolean;
  isMandatory: boolean;
  latestRelease: HaloAppRelease | null;
  announcements: HaloAnnouncementItem[];
  progressPct: number;
  downloadedBytes: number;
  totalBytes: number;
  downloadedPath: string;
  checkedAt: string;
  error: string;
}

type CloudFetchFn = (
  baseUrl: string,
  endpoint: string,
  options?: { method?: string; token?: string; locale?: string; body?: unknown; timeoutMs?: number },
) => Promise<unknown>;

export function compareSemver(aRaw: string, bRaw: string): number {
  const normalize = (v: string) => v.trim().replace(/^[vV]/, '');
  const [aMain = '0.0.0', aPre = ''] = normalize(aRaw).split('-', 2);
  const [bMain = '0.0.0', bPre = ''] = normalize(bRaw).split('-', 2);
  const aNums = aMain.split('.').map((n) => Number.parseInt(n, 10) || 0);
  const bNums = bMain.split('.').map((n) => Number.parseInt(n, 10) || 0);
  const len = Math.max(aNums.length, bNums.length, 3);

  for (let i = 0; i < len; i += 1) {
    const av = aNums[i] ?? 0;
    const bv = bNums[i] ?? 0;
    if (av > bv) return 1;
    if (av < bv) return -1;
  }

  // Stable release outranks pre-release of the same numeric version
  if (!aPre && bPre) return 1;
  if (aPre && !bPre) return -1;
  if (aPre === bPre) return 0;
  return aPre.localeCompare(bPre);
}

function resolveCurrentAppVersion(): string {
  const candidates = [
    join(import.meta.dirname, '../../package.json'),
    join(process.cwd(), 'package.json'),
  ];
  try {
    candidates.unshift(join(app.getAppPath(), 'package.json'));
  } catch {
    // Ignore when app path is unavailable prior to ready
  }
  for (const pkgPath of candidates) {
    try {
      if (!existsSync(pkgPath)) continue;
      const pkg = JSON.parse(readFileSync(pkgPath, 'utf8')) as { name?: string; version?: string };
      if (pkg?.name === '@halocanvas/desktop' && typeof pkg.version === 'string' && pkg.version.trim()) {
        return pkg.version.trim();
      }
    } catch {
      // Try next candidate
    }
  }
  try {
    return app.getVersion() || '0.1.0';
  } catch {
    return '0.1.0';
  }
}

function sanitizeInstallerFileName(downloadUrl: string, version: string, platform: string): string {
  const defaultExt = platform === 'win32' ? '.exe' : platform === 'darwin' ? '.dmg' : '.AppImage';
  try {
    const parsed = new URL(downloadUrl);
    const rawBase = basename(parsed.pathname).replace(/[^a-zA-Z0-9._-]/g, '_');
    const ext = extname(rawBase);
    if (rawBase && ext && ext.length <= 10) {
      return rawBase;
    }
  } catch {
    // Fall back to canonical filename
  }
  const cleanVer = version.replace(/[^a-zA-Z0-9._-]/g, '_') || 'latest';
  return `HaloCanvas-Setup-${cleanVer}${defaultExt}`;
}

export class HaloUpdateService {
  private readonly sqliteStore: SqliteCommercialStore;
  private readonly cloudFetch: CloudFetchFn;
  private status: HaloUpdateStatus;
  private activeDownloadTask: Promise<HaloUpdateStatus> | null = null;
  private downloadedVersion = '';

  constructor(sqliteStore: SqliteCommercialStore, cloudFetch: CloudFetchFn) {
    this.sqliteStore = sqliteStore;
    this.cloudFetch = cloudFetch;
    this.status = {
      state: 'idle',
      currentVersion: resolveCurrentAppVersion(),
      platform: os.platform(),
      hasUpdate: false,
      isMandatory: false,
      latestRelease: null,
      announcements: [],
      progressPct: 0,
      downloadedBytes: 0,
      totalBytes: 0,
      downloadedPath: '',
      checkedAt: '',
      error: '',
    };
  }

  getStatus(): HaloUpdateStatus {
    return { ...this.status };
  }

  async checkForUpdates(): Promise<HaloUpdateStatus> {
    if (this.status.state === 'downloading' && this.activeDownloadTask) {
      return this.getStatus();
    }

    const st = this.sqliteStore.readState();
    const currentVersion = resolveCurrentAppVersion();
    const platform = os.platform();
    this.status = {
      ...this.status,
      currentVersion,
      platform,
      state: 'checking',
      error: '',
    };

    try {
      const payload = (await this.cloudFetch(
        st.cloudApiBase,
        `/api/v1/app/check-update?platform=${encodeURIComponent(platform)}`,
        { locale: st.locale, timeoutMs: 7000 },
      )) as {
        announcements?: HaloAnnouncementItem[];
        releases?: HaloAppRelease[];
      };

      const announcements = Array.isArray(payload?.announcements) ? payload.announcements : [];
      const rawReleases = Array.isArray(payload?.releases) ? payload.releases : [];
      const sorted = filterCompatibleReleases(rawReleases, platform).sort((a, b) =>
        compareSemver(b.version, a.version),
      );
      const latest = sorted[0] ?? null;

      const hasUpdate = latest !== null && compareSemver(latest.version, currentVersion) > 0;
      const belowMin =
        latest !== null &&
        Boolean(latest.min_version?.trim()) &&
        compareSemver(currentVersion, latest.min_version) < 0;
      const isMandatory = Boolean((hasUpdate && latest?.is_mandatory) || belowMin);

      const alreadyDownloaded =
        hasUpdate &&
        latest !== null &&
        this.downloadedVersion === latest.version &&
        Boolean(this.status.downloadedPath) &&
        existsSync(this.status.downloadedPath);

      this.status = {
        state: alreadyDownloaded ? 'downloaded' : hasUpdate || belowMin ? 'available' : 'up_to_date',
        currentVersion,
        platform,
        hasUpdate: hasUpdate || belowMin,
        isMandatory,
        latestRelease: latest,
        announcements,
        progressPct: alreadyDownloaded ? 100 : 0,
        downloadedBytes: alreadyDownloaded ? this.status.downloadedBytes : 0,
        totalBytes: alreadyDownloaded ? this.status.totalBytes : 0,
        downloadedPath: alreadyDownloaded ? this.status.downloadedPath : '',
        checkedAt: new Date().toISOString(),
        error: '',
      };
      return this.getStatus();
    } catch (err) {
      this.status = {
        ...this.status,
        state: 'error',
        checkedAt: new Date().toISOString(),
        error: err instanceof Error ? err.message : String(err),
      };
      return this.getStatus();
    }
  }

  async startDownload(): Promise<HaloUpdateStatus> {
    if (this.activeDownloadTask) {
      return this.getStatus();
    }
    if (!this.status.latestRelease) {
      await this.checkForUpdates();
    }
    const target = this.status.latestRelease;
    if (!target || !target.download_url?.trim()) {
      throw new Error('当前版本未提供安装包下载地址');
    }
    if (
      this.status.state === 'downloaded' &&
      this.downloadedVersion === target.version &&
      this.status.downloadedPath &&
      existsSync(this.status.downloadedPath)
    ) {
      return this.getStatus();
    }

    const downloadUrl = assertSafeHttpUrl(target.download_url);
    const expectedSha256 =
      typeof target.sha256 === 'string' && /^[a-fA-F0-9]{64}$/.test(target.sha256.trim())
        ? target.sha256.trim().toLowerCase()
        : '';
    const updateDir = join(os.tmpdir(), 'halocanvas-updates');
    mkdirSync(updateDir, { recursive: true });
    const fileName = sanitizeInstallerFileName(downloadUrl, target.version, this.status.platform);
    const finalPath = join(updateDir, fileName);
    const partPath = `${finalPath}.part`;

    this.status = {
      ...this.status,
      state: 'downloading',
      progressPct: 0,
      downloadedBytes: 0,
      totalBytes: 0,
      error: '',
    };

    this.activeDownloadTask = (async () => {
      try {
        rmSync(partPath, { force: true });
        const resp = await fetch(downloadUrl, {
          redirect: 'follow',
          signal: AbortSignal.timeout(15 * 60 * 1000),
        });
        if (!resp.ok || !resp.body) {
          throw new Error(`安装包下载失败 (HTTP ${resp.status})`);
        }
        const ct = (resp.headers.get('content-type') || '').toLowerCase();
        if (ct.includes('text/html')) {
          throw new Error('发布地址为网页下载页，请点击「前往浏览器下载」获取安装包');
        }

        const totalBytes = Number.parseInt(resp.headers.get('content-length') || '0', 10) || 0;
        let downloadedBytes = 0;

        await new Promise<void>((resolve, reject) => {
          const out = createWriteStream(partPath);
          const reader = resp.body!.getReader();

          out.on('error', reject);

          const pump = (): void => {
            reader
              .read()
              .then(({ done, value }) => {
                if (done) {
                  out.end(() => resolve());
                  return;
                }
                if (value) {
                  downloadedBytes += value.byteLength;
                  const pct =
                    totalBytes > 0
                      ? Math.min(99, Math.round((downloadedBytes / totalBytes) * 100))
                      : Math.min(95, Math.round(downloadedBytes / (1024 * 512)));
                  this.status = {
                    ...this.status,
                    state: 'downloading',
                    downloadedBytes,
                    totalBytes,
                    progressPct: pct,
                  };
                  if (!out.write(Buffer.from(value))) {
                    out.once('drain', pump);
                    return;
                  }
                }
                pump();
              })
              .catch((readErr) => {
                out.destroy();
                reject(readErr);
              });
          };

          pump();
        });

        if (expectedSha256) {
          const actualSha256 = await computeFileSha256(partPath);
          if (actualSha256 !== expectedSha256) {
            rmSync(partPath, { force: true });
            throw new Error('安装包 SHA-256 完整性校验未通过，文件可能已损坏或与签名摘要不符');
          }
        }

        rmSync(finalPath, { force: true });
        renameSync(partPath, finalPath);
        this.downloadedVersion = target.version;
        this.status = {
          ...this.status,
          state: 'downloaded',
          progressPct: 100,
          downloadedBytes,
          totalBytes: totalBytes || downloadedBytes,
          downloadedPath: finalPath,
          error: '',
        };
        return this.getStatus();
      } catch (err) {
        rmSync(partPath, { force: true });
        this.status = {
          ...this.status,
          state: 'error',
          error: err instanceof Error ? err.message : String(err),
        };
        return this.getStatus();
      } finally {
        this.activeDownloadTask = null;
      }
    })();

    // Give instant failures (e.g. unreachable host / 404 / text/html) 250ms to surface synchronously
    await Promise.race([
      this.activeDownloadTask,
      new Promise<void>((resolve) => setTimeout(resolve, 250)),
    ]);
    return this.getStatus();
  }

  async installAndRestart(openExternalFallback = false): Promise<{
    action: 'installer_launched' | 'opened_external';
    target: string;
  }> {
    if (
      !openExternalFallback &&
      this.status.state === 'downloaded' &&
      this.status.downloadedPath &&
      existsSync(this.status.downloadedPath)
    ) {
      const openErr = await shell.openPath(this.status.downloadedPath);
      if (openErr) {
        throw new Error(`无法启动安装程序: ${openErr}`);
      }
      setTimeout(() => {
        app.quit();
      }, 300);
      return { action: 'installer_launched', target: this.status.downloadedPath };
    }

    const rawUrl = this.status.latestRelease?.download_url?.trim();
    if (!rawUrl) {
      throw new Error('未找到可用的安装包或下载页面地址');
    }
    const safeUrl = assertSafeHttpUrl(rawUrl);
    await shell.openExternal(safeUrl);
    return { action: 'opened_external', target: safeUrl };
  }
}
