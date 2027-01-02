import { useEffect, useState } from 'react';
import {
  AlertCircle,
  ArrowUpCircle,
  CheckCircle2,
  Download,
  ExternalLink,
  LoaderCircle,
  RefreshCw,
  X,
} from 'lucide-react';
import { Dialog } from 'radix-ui';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { formatBeijingDate } from '../../../shared/beijingTime';
import type { HaloLocale } from '../../../shared/i18n';
import { haloLocalApi } from '../api/client';

export interface HaloRendererAppRelease {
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

export interface HaloRendererAnnouncement {
  id: string;
  title: string;
  content: string;
  created_at?: string;
}

export interface HaloRendererUpdateStatus {
  state: 'idle' | 'checking' | 'up_to_date' | 'available' | 'downloading' | 'downloaded' | 'error';
  currentVersion: string;
  platform: string;
  hasUpdate: boolean;
  isMandatory: boolean;
  latestRelease: HaloRendererAppRelease | null;
  announcements: HaloRendererAnnouncement[];
  progressPct: number;
  downloadedBytes: number;
  totalBytes: number;
  downloadedPath: string;
  checkedAt: string;
  error: string;
}

function formatByteSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 MB';
  const mb = bytes / (1024 * 1024);
  if (mb < 1) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${mb.toFixed(1)} MB`;
}

export function HaloUpdateModal({
  open,
  locale,
  status,
  onStatusChange,
  onOpenChange,
}: {
  open: boolean;
  locale: HaloLocale;
  status: HaloRendererUpdateStatus | null;
  onStatusChange: (next: HaloRendererUpdateStatus) => void;
  onOpenChange: (next: boolean) => void;
}) {
  const [busyAction, setBusyAction] = useState<'check' | 'download' | 'install' | null>(null);
  const isEn = locale === 'en-US';
  const isMandatory = Boolean(status?.isMandatory && status?.hasUpdate);

  useEffect(() => {
    if (!open || status?.state !== 'downloading') return;
    const timer = window.setInterval(() => {
      void haloLocalApi<HaloRendererUpdateStatus>('/api/halo/update/status')
        .then((next) => onStatusChange(next))
        .catch(() => {});
    }, 750);
    return () => window.clearInterval(timer);
  }, [onStatusChange, open, status?.state]);

  const handleManualCheck = async () => {
    setBusyAction('check');
    try {
      const next = await haloLocalApi<HaloRendererUpdateStatus>('/api/halo/update/status?check=1');
      onStatusChange(next);
      if (!next.hasUpdate && next.state !== 'error') {
        toast.success(isEn ? 'You are on the latest version' : '当前已是最新版本');
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setBusyAction(null);
    }
  };

  const handleStartDownload = async () => {
    setBusyAction('download');
    try {
      const next = await haloLocalApi<HaloRendererUpdateStatus>('/api/halo/update/download', {
        method: 'POST',
      });
      onStatusChange(next);
      if (next.state === 'error' && next.error) {
        toast.error(next.error);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setBusyAction(null);
    }
  };

  const handleInstall = async (openExternal = false) => {
    setBusyAction('install');
    try {
      const res = await haloLocalApi<{ action: string; target: string }>('/api/halo/update/install', {
        method: 'POST',
        body: { open_external: openExternal },
      });
      if (res.action === 'installer_launched') {
        toast.success(isEn ? 'Launching installer and restarting…' : '正在启动安装程序并退出旧版本…');
      } else {
        toast.success(isEn ? 'Opened download page in browser' : '已在浏览器打开新版下载页面');
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setBusyAction(null);
    }
  };

  const latest = status?.latestRelease ?? null;

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next && isMandatory) return;
        onOpenChange(next);
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-[1350] bg-(--overlay) backdrop-blur-[4px] duration-180 motion-safe:data-[state=closed]:animate-out motion-safe:data-[state=closed]:fade-out-0 motion-safe:data-[state=open]:animate-in motion-safe:data-[state=open]:fade-in-0" />
        <Dialog.Content
          aria-describedby={undefined}
          className="workbench-dialog fixed top-1/2 left-1/2 z-[1351] w-[min(456px,calc(100vw-24px))] -translate-x-1/2 -translate-y-1/2 rounded-[15px] bg-popover p-6 text-popover-foreground outline-none duration-200 motion-safe:data-[state=closed]:animate-out motion-safe:data-[state=closed]:fade-out-0 motion-safe:data-[state=closed]:zoom-out-95 motion-safe:data-[state=open]:animate-in motion-safe:data-[state=open]:fade-in-0 motion-safe:data-[state=open]:zoom-in-95"
        >
          <div className="flex items-start justify-between gap-3">
            <div className="flex items-center gap-3">
              <span className="grid size-10 shrink-0 place-items-center rounded-[12px] bg-tile text-foreground">
                <ArrowUpCircle className="size-5" />
              </span>
              <div>
                <Dialog.Title className="m-0 text-base font-semibold tracking-tight text-foreground">
                  {status?.hasUpdate
                    ? isMandatory
                      ? isEn
                        ? 'Required Update Available'
                        : '发现重要必装更新'
                      : isEn
                        ? 'New Version Available'
                        : '发现哈喽画布新版本'
                    : isEn
                      ? 'Version & Announcements'
                      : '版本检查与官方公告'}
                </Dialog.Title>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  {isEn ? 'Current' : '当前版本'}:{' '}
                  <span className="font-mono text-foreground">v{status?.currentVersion || '0.1.0'}</span>
                  {latest ? (
                    <>
                      {' · '}
                      {isEn ? 'Latest' : '最新'}:{' '}
                      <span className="font-mono font-medium text-foreground">v{latest.version}</span>
                    </>
                  ) : null}
                </p>
              </div>
            </div>

            {!isMandatory ? (
              <Dialog.Close
                aria-label={isEn ? 'Close' : '关闭'}
                className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-full bg-tile/75 text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
              >
                <X className="size-4" />
              </Dialog.Close>
            ) : null}
          </div>

          <div className="mt-4 space-y-3">
            {status?.state === 'checking' || busyAction === 'check' ? (
              <div className="flex items-center gap-2.5 rounded-[12px] bg-tile px-3.5 py-3 text-xs text-muted-foreground">
                <LoaderCircle className="size-4 shrink-0 animate-spin text-foreground" />
                <span>{isEn ? 'Checking cloud release channel…' : '正在连接云端检查最新版本…'}</span>
              </div>
            ) : null}

            {status?.hasUpdate && latest ? (
              <div className="rounded-[12px] bg-tile p-3.5">
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="font-medium text-foreground">
                    v{latest.version} {isEn ? 'Release Notes' : '更新说明'}
                  </span>
                  {latest.published_at ? (
                    <span className="tabular-nums text-muted-foreground">
                      {formatBeijingDate(latest.published_at)}
                    </span>
                  ) : null}
                </div>
                <p className="mt-2 max-h-36 overflow-y-auto whitespace-pre-wrap text-xs leading-relaxed text-muted-foreground">
                  {latest.release_notes ||
                    (isEn
                      ? 'Performance optimizations, stability improvements, and commercial feature updates.'
                      : '包含稳定性修复、画布性能优化与最新模型通道支持。')}
                </p>

                {status.state === 'downloading' ? (
                  <div className="mt-3 space-y-1.5">
                    <div className="flex items-center justify-between text-xs tabular-nums">
                      <span className="text-foreground">
                        {isEn ? 'Downloading installer…' : '正在下载安装包…'}
                      </span>
                      <span className="text-muted-foreground">
                        {status.progressPct}%
                        {status.totalBytes > 0
                          ? ` (${formatByteSize(status.downloadedBytes)} / ${formatByteSize(status.totalBytes)})`
                          : status.downloadedBytes > 0
                            ? ` (${formatByteSize(status.downloadedBytes)})`
                            : ''}
                      </span>
                    </div>
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-card">
                      <div
                        className="h-full rounded-full bg-primary transition-[width] duration-300"
                        style={{ width: `${Math.max(4, Math.min(100, status.progressPct))}%` }}
                      />
                    </div>
                  </div>
                ) : null}

                {status.state === 'downloaded' ? (
                  <div className="mt-3 flex items-center gap-2 rounded-[10px] bg-success/12 px-2.5 py-2 text-xs text-success">
                    <CheckCircle2 className="size-4 shrink-0" />
                    <span>
                      {isEn
                        ? 'Installer downloaded and ready to launch.'
                        : '安装包已下载就绪，点击下方按钮立即安装并重启。'}
                    </span>
                  </div>
                ) : null}
              </div>
            ) : status?.state === 'up_to_date' ? (
              <div className="flex items-center gap-2.5 rounded-[12px] bg-tile px-3.5 py-3 text-xs text-foreground">
                <CheckCircle2 className="size-4 shrink-0 text-success" />
                <span>
                  {isEn
                    ? `HaloCanvas v${status.currentVersion} is up to date.`
                    : `当前哈喽画布 v${status.currentVersion} 已是最新正式版。`}
                </span>
              </div>
            ) : null}

            {status?.state === 'error' && status.error ? (
              <div className="flex items-start gap-2 rounded-[12px] bg-warning/12 px-3.5 py-2.5 text-xs text-warning">
                <AlertCircle className="mt-0.5 size-4 shrink-0" />
                <span>{status.error}</span>
              </div>
            ) : null}

            {status?.announcements && status.announcements.length > 0 ? (
              <div className="rounded-[12px] bg-tile/70 p-3.5">
                <div className="text-xs font-medium text-foreground">
                  {isEn ? 'Latest Announcement' : '官方动态公告'}
                </div>
                <div className="mt-1.5 text-xs font-medium text-foreground/90">
                  {status.announcements[0].title}
                </div>
                <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {status.announcements[0].content}
                </p>
              </div>
            ) : null}
          </div>

          <div className="mt-5 flex flex-wrap items-center justify-end gap-2">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={busyAction !== null || status?.state === 'downloading'}
              onClick={() => void handleManualCheck()}
            >
              <RefreshCw className="size-3.5" />
              <span>{isEn ? 'Check Again' : '重新检查'}</span>
            </Button>

            {status?.hasUpdate && latest?.download_url ? (
              <>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  disabled={busyAction === 'install'}
                  onClick={() => void handleInstall(true)}
                >
                  <ExternalLink className="size-3.5" />
                  <span>{isEn ? 'Browser Download' : '浏览器下载'}</span>
                </Button>

                {status.state === 'downloaded' ? (
                  <Button
                    type="button"
                    size="sm"
                    disabled={busyAction !== null}
                    onClick={() => void handleInstall(false)}
                  >
                    <Download className="size-3.5" />
                    <span>{isEn ? 'Install & Restart' : '立即安装并重启'}</span>
                  </Button>
                ) : (
                  <Button
                    type="button"
                    size="sm"
                    disabled={busyAction !== null || status.state === 'downloading'}
                    onClick={() => void handleStartDownload()}
                  >
                    {status.state === 'downloading' ? (
                      <LoaderCircle className="size-3.5 animate-spin" />
                    ) : (
                      <Download className="size-3.5" />
                    )}
                    <span>
                      {status.state === 'downloading'
                        ? isEn
                          ? 'Downloading…'
                          : '下载中…'
                        : isEn
                          ? 'Download Update'
                          : '下载新版安装包'}
                    </span>
                  </Button>
                )}
              </>
            ) : !isMandatory ? (
              <Button type="button" size="sm" onClick={() => onOpenChange(false)}>
                {isEn ? 'Done' : '好的'}
              </Button>
            ) : null}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
