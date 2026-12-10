import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  Cloud,
  CloudDownload,
  CloudUpload,
  Download,
  FileUp,
  HardDriveDownload,
  LoaderCircle,
  Plus,
  Search,
  Trash2,
  X,
} from 'lucide-react';
import { Dialog } from 'radix-ui';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import type { ScopeBinding } from '@infinite-canvas/plugin-sdk/runtime';
import { CanvasDeleteProjectsDialog } from '@workbench/components/canvas/canvas-delete-projects-dialog';
import { CanvasProjectCard } from '@workbench/components/canvas/canvas-project-card';
import { workbenchMessageOptions } from '@workbench/components/ui/sonner';
import { useCanvasProjectActions } from '@workbench/hooks/use-canvas-project-actions';
import { useProjectExport } from '@workbench/hooks/use-project-export';
import { ArchivePublishError, importProjectArchive } from '@workbench/lib/canvas/work-archive';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useCanvasUiStore } from '@workbench/stores/canvas/use-canvas-ui-store';
import '@workbench/pages/canvas/canvas-library.css';
import { haloLocalApi } from '../api/client';

interface LocalSnapshotItem {
  dateFolder: string;
  projectCount: number;
  totalBytes: number;
}

interface CloudSnapshotItem {
  id: string;
  title: string;
  node_count: number;
  version: number;
  size_bytes: number;
  updated_at: string;
}

export function HaloCanvasLibraryPage() {
  const exportProjects = useProjectExport();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const { scope, createProject, creating } = useCanvasProjectActions(
    `canvas-library:${searchParams.toString()}`,
  );
  const inputRef = useRef<HTMLInputElement>(null);
  const autoOpenRef = useRef<ScopeBinding | null>(null);
  const [failedAutoScope, setFailedAutoScope] = useState<ScopeBinding | null>(null);

  const hydrated = useCanvasStore((state) => state.hydrated);
  const projects = useCanvasStore((state) => state.projects);
  const selectedIds = useCanvasUiStore((state) => state.selectedProjectIds);
  const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);

  const [keyword, setKeyword] = useState('');
  const [syncOpen, setSyncOpen] = useState(() => searchParams.get('sync') === '1');
  const [syncBusy, setSyncBusy] = useState(false);
  const [localSnapshots, setLocalSnapshots] = useState<LocalSnapshotItem[]>([]);
  const [cloudSnapshots, setCloudSnapshots] = useState<CloudSnapshotItem[]>([]);

  const mode = searchParams.get('mode');
  const agentMode = mode === 'new' || mode === 'recent' || mode === 'choose';
  const agentQuery = agentMode ? `?${searchParams.toString()}` : '';

  const loadSyncSnapshots = useCallback(async () => {
    try {
      const [localList, cloudList] = await Promise.all([
        haloLocalApi<LocalSnapshotItem[]>('/api/halo/backups'),
        haloLocalApi<CloudSnapshotItem[]>('/api/halo/backups/cloud-projects').catch(
          () => [] as CloudSnapshotItem[],
        ),
      ]);
      setLocalSnapshots(localList);
      setCloudSnapshots(cloudList);
    } catch {
      // Best-effort snapshot query
    }
  }, []);

  useEffect(() => {
    if (searchParams.get('sync') === '1') {
      setSyncOpen(true);
      const next = new URLSearchParams(searchParams);
      next.delete('sync');
      setSearchParams(next, { replace: true });
    }
  }, [searchParams, setSearchParams]);

  useEffect(() => {
    if (syncOpen) {
      void loadSyncSnapshots();
    }
  }, [loadSyncSnapshots, syncOpen]);

  const createAndEnter = useCallback(async () => {
    if (!scope || scope.signal.aborted) return;
    const query = agentQuery;
    const id = await createProject(`无限画布 ${useCanvasStore.getState().projects.length + 1}`);
    if (id && !scope.signal.aborted) navigate(`/canvas/${id}${query}`);
  }, [agentQuery, createProject, navigate, scope]);

  const importCanvas = async (file?: File) => {
    if (!file || !scope || scope.signal.aborted) return;
    try {
      const ids = await importProjectArchive(file, scope.signal);
      if (!scope.signal.aborted) {
        toast.success(`已导入 ${ids.length} 个画布`, workbenchMessageOptions.success);
      }
    } catch (error) {
      if (!scope.signal.aborted) {
        toast.error(
          error instanceof ArchivePublishError
            ? error.message
            : '导入失败，请选择包含完整文件的画布作品包。',
          workbenchMessageOptions.error,
        );
      }
    } finally {
      if (inputRef.current) inputRef.current.value = '';
    }
  };

  useEffect(() => {
    if (
      !hydrated ||
      !scope ||
      autoOpenRef.current === scope ||
      (mode !== 'new' && mode !== 'recent')
    ) {
      return;
    }
    autoOpenRef.current = scope;
    const recent = mode === 'recent' ? projects[0]?.id : undefined;
    const query = agentQuery;
    void Promise.resolve().then(async () => {
      if (scope.signal.aborted) return;
      const id =
        recent ??
        (await createProject(`无限画布 ${useCanvasStore.getState().projects.length + 1}`));
      if (scope.signal.aborted) return;
      if (id) navigate(`/canvas/${id}${query}`);
      else setFailedAutoScope(scope);
    });
  }, [agentQuery, createProject, hydrated, mode, navigate, projects, scope]);

  const filteredProjects = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    if (!kw) return projects;
    return projects.filter((p) => (p.title || '未命名画布').toLowerCase().includes(kw));
  }, [keyword, projects]);

  if (hydrated && (mode === 'new' || mode === 'recent') && (!scope || failedAutoScope !== scope)) {
    return (
      <main className="flex h-full items-center justify-center bg-background text-sm text-muted-foreground">
        正在打开画布...
      </main>
    );
  }

  return (
    <main className="canvas-library generation-workspace-controls thin-scrollbar h-full overflow-y-auto bg-background text-foreground">
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-7 px-6 py-9">
        <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border/70 pb-6">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight sm:text-[28px]">我的画布</h1>
            <p className="mt-1.5 text-xs text-muted-foreground">
              管理本地无限画布工程、导入导出作品包，并通过轻量云端快照跨设备同步拓扑。
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {projects.length > 3 ? (
              <div className="flex h-9 w-48 items-center gap-2 rounded-lg border border-border bg-background px-3">
                <Search className="size-3.5 shrink-0 text-muted-foreground" />
                <input
                  type="search"
                  value={keyword}
                  onChange={(e) => setKeyword(e.target.value)}
                  placeholder="搜索画布名称…"
                  aria-label="搜索画布名称"
                  className="h-full min-w-0 flex-1 bg-transparent text-xs text-foreground placeholder:text-muted-foreground focus:outline-none"
                />
              </div>
            ) : null}

            {selectedIds.length > 0 ? (
              <>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!hydrated}
                  onClick={() =>
                    void exportProjects(
                      projects.filter((project) => selectedIds.includes(project.id)),
                      `无限画布-${selectedIds.length}`,
                    )
                  }
                >
                  <Download className="size-3.5" />
                  <span>导出选中 ({selectedIds.length})</span>
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!hydrated}
                  onClick={() => setDeleteIds(selectedIds)}
                >
                  <Trash2 className="size-3.5" />
                  <span>删除选中</span>
                </Button>
              </>
            ) : null}

            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setSyncOpen(true)}
            >
              <Cloud className="size-3.5" />
              <span>云同步与快照</span>
            </Button>

            <Button
              variant="outline"
              size="sm"
              disabled={!hydrated}
              onClick={() => inputRef.current?.click()}
            >
              <FileUp className="size-3.5" />
              <span>导入作品包</span>
            </Button>

            <Button
              size="sm"
              disabled={!hydrated || creating}
              aria-busy={creating}
              onClick={createAndEnter}
            >
              {creating ? <LoaderCircle className="size-3.5 animate-spin" /> : <Plus className="size-3.5" />}
              <span>新建空白画布</span>
            </Button>
          </div>
        </header>

        {!hydrated ? (
          <section className="flex min-h-[340px] items-center justify-center rounded-2xl border border-border/60 text-sm text-muted-foreground">
            正在加载画布工程...
          </section>
        ) : filteredProjects.length > 0 ? (
          <div className="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
            {filteredProjects.map((project) => (
              <CanvasProjectCard key={project.id} project={project} />
            ))}
          </div>
        ) : projects.length > 0 ? (
          <section className="flex min-h-[280px] flex-col items-center justify-center rounded-2xl border border-dashed border-border text-center">
            <p className="text-sm text-muted-foreground">没有找到匹配「{keyword}」的画布工程</p>
            <Button variant="outline" size="sm" className="mt-4" onClick={() => setKeyword('')}>
              清除搜索条件
            </Button>
          </section>
        ) : (
          <section className="flex min-h-[340px] flex-col items-center justify-center rounded-2xl border border-dashed border-border text-center">
            <h2 className="text-lg font-medium">还没有画布工程</h2>
            <p className="mt-2 max-w-md text-xs leading-5 text-muted-foreground">
              你可以直接新建空白画布手动编排节点，也可以前往「创作首页」让 AI 导演自动规划分镜或一键复刻同款工作流。
            </p>
            <div className="mt-5 flex items-center gap-2.5">
              <Button variant="outline" size="sm" onClick={() => navigate('/')}>
                去创作首页用 AI 生成
              </Button>
              <Button size="sm" disabled={creating} aria-busy={creating} onClick={createAndEnter}>
                {creating ? <LoaderCircle className="size-3.5 animate-spin" /> : <Plus className="size-3.5" />}
                <span>新建空白画布</span>
              </Button>
            </div>
          </section>
        )}
      </div>

      <input
        ref={inputRef}
        type="file"
        accept="application/zip,.zip"
        className="hidden"
        onChange={(event) => void importCanvas(event.target.files?.[0])}
      />
      <CanvasDeleteProjectsDialog />

      {/* Built-in Cloud Topology Sync & Local Rolling Snapshot Modal */}
      <Dialog.Root open={syncOpen} onOpenChange={setSyncOpen}>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-[1150] bg-black/55 p-4 backdrop-blur-[2px]" />
          <Dialog.Content className="workbench-dialog fixed left-1/2 top-1/2 z-[1151] flex max-h-[min(86dvh,760px)] w-[min(880px,calc(100vw-32px))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl border border-border/80 bg-(--workbench-elevated-panel) text-(--workbench-elevated-text) shadow-2xl outline-none">
            <header className="flex items-center justify-between border-b border-border/70 px-6 py-4">
              <div>
                <Dialog.Title className="text-base font-semibold">画布云同步与本机快照</Dialog.Title>
                <Dialog.Description className="mt-0.5 text-xs text-muted-foreground">
                  云同步仅传输轻量节点与连线拓扑 JSON；本机自动保留最近 14 天快照。
                </Dialog.Description>
              </div>
              <Dialog.Close asChild>
                <button
                  type="button"
                  aria-label="关闭弹窗"
                  className="grid size-8 cursor-pointer place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
                >
                  <X className="size-4" />
                </button>
              </Dialog.Close>
            </header>

            <div className="thin-scrollbar grid min-h-0 flex-1 gap-5 overflow-y-auto p-6 md:grid-cols-2">
              {/* Cloud Sync */}
              <section className="flex flex-col gap-3.5 rounded-xl border border-border/80 bg-background/50 p-4">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-semibold">云端跨设备同步</h3>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                      更换设备登录后可一键拉取云端画布拓扑。
                    </p>
                  </div>
                  <Button
                    type="button"
                    size="xs"
                    disabled={syncBusy}
                    onClick={async () => {
                      setSyncBusy(true);
                      try {
                        const res = await haloLocalApi<{ syncedCount: number }>(
                          '/api/halo/backups/cloud-sync',
                          { method: 'POST' },
                        );
                        await loadSyncSnapshots();
                        toast.success(`已同步 ${res.syncedCount} 个画布至云端`);
                      } catch (err) {
                        toast.error(err instanceof Error ? err.message : String(err));
                      } finally {
                        setSyncBusy(false);
                      }
                    }}
                  >
                    <CloudUpload className="size-3.5" />
                    <span>上传同步</span>
                  </Button>
                </div>

                <div className="space-y-2">
                  {cloudSnapshots.length > 0 ? (
                    cloudSnapshots.map((cp) => (
                      <div
                        key={cp.id}
                        className="flex items-center justify-between gap-2 rounded-lg border border-border/70 bg-background px-3 py-2 text-xs"
                      >
                        <div className="min-w-0">
                          <div className="truncate font-medium text-foreground">{cp.title || cp.id}</div>
                          <div className="mt-0.5 tabular-nums text-muted-foreground">
                            {`v${cp.version} · ${cp.node_count} 节点 · ${(cp.size_bytes / 1024).toFixed(1)} KB`}
                          </div>
                        </div>
                        <div className="flex shrink-0 items-center gap-1">
                          <Button
                            type="button"
                            size="xs"
                            variant="outline"
                            disabled={syncBusy}
                            onClick={async () => {
                              setSyncBusy(true);
                              try {
                                const pulled = await haloLocalApi<{ id: string; title: string }>(
                                  '/api/halo/backups/cloud-pull',
                                  { method: 'POST', body: { projectId: cp.id } },
                                );
                                await useCanvasStore.getState().load();
                                toast.success(`已拉取云端画布：${pulled.title}`);
                              } catch (err) {
                                toast.error(err instanceof Error ? err.message : String(err));
                              } finally {
                                setSyncBusy(false);
                              }
                            }}
                          >
                            <CloudDownload className="size-3" />
                            <span>拉取</span>
                          </Button>
                          <Button
                            type="button"
                            size="xs"
                            variant="ghost"
                            aria-label="删除云端快照"
                            disabled={syncBusy}
                            onClick={async () => {
                              setSyncBusy(true);
                              try {
                                await haloLocalApi(
                                  `/api/halo/backups/cloud-projects/${encodeURIComponent(cp.id)}`,
                                  { method: 'DELETE' },
                                );
                                await loadSyncSnapshots();
                                toast.success('已删除云端快照');
                              } catch (err) {
                                toast.error(err instanceof Error ? err.message : String(err));
                              } finally {
                                setSyncBusy(false);
                              }
                            }}
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </div>
                      </div>
                    ))
                  ) : (
                    <div className="rounded-lg border border-dashed border-border p-6 text-center text-xs text-muted-foreground">
                      云端暂无同步记录，点击右上角「上传同步」即可备份当前本地画布。
                    </div>
                  )}
                </div>
              </section>

              {/* Local Snapshots */}
              <section className="flex flex-col gap-3.5 rounded-xl border border-border/80 bg-background/50 p-4">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-semibold">本机历史快照</h3>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                      每日自动落盘快照，防止误删节点或工程。
                    </p>
                  </div>
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    disabled={syncBusy}
                    onClick={async () => {
                      setSyncBusy(true);
                      try {
                        await haloLocalApi('/api/halo/backups/run', { method: 'POST' });
                        await loadSyncSnapshots();
                        toast.success('已创建今日画布快照');
                      } catch (err) {
                        toast.error(err instanceof Error ? err.message : String(err));
                      } finally {
                        setSyncBusy(false);
                      }
                    }}
                  >
                    <HardDriveDownload className="size-3.5" />
                    <span>立即备份</span>
                  </Button>
                </div>

                <div className="space-y-2">
                  {localSnapshots.length > 0 ? (
                    localSnapshots.map((snap) => (
                      <div
                        key={snap.dateFolder}
                        className="flex items-center justify-between gap-2 rounded-lg border border-border/70 bg-background px-3 py-2 text-xs"
                      >
                        <div className="tabular-nums text-foreground">
                          <span className="font-medium">{snap.dateFolder}</span>
                          <span className="ml-2 text-muted-foreground">
                            {`${snap.projectCount} 个工程 · ${(snap.totalBytes / 1024).toFixed(1)} KB`}
                          </span>
                        </div>
                        <Button
                          type="button"
                          size="xs"
                          variant="outline"
                          disabled={syncBusy}
                          onClick={async () => {
                            setSyncBusy(true);
                            try {
                              const res = await haloLocalApi<{ restoredProjects: number }>(
                                '/api/halo/backups/restore',
                                { method: 'POST', body: { dateFolder: snap.dateFolder } },
                              );
                              await useCanvasStore.getState().load();
                              toast.success(`已恢复 ${res.restoredProjects} 个画布工程`);
                            } catch (err) {
                              toast.error(err instanceof Error ? err.message : String(err));
                            } finally {
                              setSyncBusy(false);
                            }
                          }}
                        >
                          恢复
                        </Button>
                      </div>
                    ))
                  ) : (
                    <div className="rounded-lg border border-dashed border-border p-6 text-center text-xs text-muted-foreground">
                      暂无本机历史快照，点击「立即备份」即可生成快照。
                    </div>
                  )}
                </div>
              </section>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </main>
  );
}
