import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  Check,
  Cloud,
  CloudDownload,
  CloudUpload,
  Download,
  FileUp,
  HardDriveDownload,
  LoaderCircle,
  Pencil,
  Plus,
  Search,
  Share2,
  Trash2,
  X,
} from 'lucide-react';
import { Dialog } from 'radix-ui';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Input } from '@infinite-canvas/plugin-sdk/ui/input';
import type { ScopeBinding } from '@infinite-canvas/plugin-sdk/runtime';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { CanvasDeleteProjectsDialog } from '@workbench/components/canvas/canvas-delete-projects-dialog';
import { workbenchMessageOptions } from '@workbench/components/ui/sonner';
import { useCanvasProjectActions } from '@workbench/hooks/use-canvas-project-actions';
import { useProjectExport } from '@workbench/hooks/use-project-export';
import { ArchivePublishError, importProjectArchive } from '@workbench/lib/canvas/work-archive';
import { useCanvasStore, type CanvasProject } from '@workbench/stores/canvas/use-canvas-store';
import { useCanvasUiStore } from '@workbench/stores/canvas/use-canvas-ui-store';
import '@workbench/pages/canvas/canvas-library.css';
import { haloLocalApi } from '../api/client';
import { openHaloExportShareModal } from '../commercial/HaloExportPublishModal';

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

function HaloProjectCard({ project }: { project: CanvasProject }) {
  const exportProjects = useProjectExport();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { scope, renameProject } = useCanvasProjectActions(`project-card:${project.id}`);
  const selectedIds = useCanvasUiStore((state) => state.selectedProjectIds);
  const editingId = useCanvasUiStore((state) => state.editingProjectId);
  const editingTitle = useCanvasUiStore((state) => state.editingProjectTitle);
  const startEditing = useCanvasUiStore((state) => state.startEditingProject);
  const setEditingTitle = useCanvasUiStore((state) => state.setEditingProjectTitle);
  const stopEditing = useCanvasUiStore((state) => state.stopEditingProject);
  const toggleSelected = useCanvasUiStore((state) => state.toggleSelectedProjectId);
  const setDeleteIds = useCanvasUiStore((state) => state.setDeleteProjectIds);
  const deletionStatus = useCanvasStore((state) => state.projectDeletions[project.id]);
  const editing = editingId === project.id && !deletionStatus;
  const titleEdit = useRef<{ title: string; pending: boolean } | null>(
    editing ? { title: editingTitle, pending: false } : null,
  );
  const selected = selectedIds.includes(project.id);

  const open = () => {
    navigate(
      `/canvas/${project.id}${searchParams.toString() ? `?${searchParams.toString()}` : ''}`,
    );
  };

  const beginTitleEditing = () => {
    titleEdit.current = { title: project.title, pending: false };
    startEditing(project.id, project.title);
  };

  const changeTitle = (title: string) => {
    titleEdit.current = { title, pending: false };
    setEditingTitle(title);
  };

  const cancelTitleEditing = () => {
    titleEdit.current = null;
    stopEditing();
  };

  const saveTitle = async () => {
    const record = titleEdit.current;
    if (!record || record.pending || useCanvasUiStore.getState().editingProjectId !== project.id) {
      return;
    }
    record.pending = true;
    const saved = await renameProject(project.id, record.title);
    if (titleEdit.current !== record || scope?.signal.aborted) return;
    record.pending = false;
    const current = useCanvasUiStore.getState();
    if (
      saved &&
      current.editingProjectId === project.id &&
      current.editingProjectTitle === record.title
    ) {
      titleEdit.current = null;
      stopEditing();
    }
  };

  return (
    <article
      className="group flex min-h-44 cursor-pointer flex-col justify-between rounded-2xl bg-[#f1eee8] p-5 transition hover:bg-[#ebe6dc] dark:bg-white/5 dark:hover:bg-white/10"
      onClick={() => !editing && open()}
    >
      <div className="flex items-start gap-3">
        <input
          type="checkbox"
          checked={selected}
          onClick={(event) => event.stopPropagation()}
          onChange={(event) => toggleSelected(project.id, event.target.checked)}
          className="mt-1 size-4 accent-stone-950 dark:accent-stone-100"
          aria-label={`选择 ${project.title}`}
        />
        {editing ? (
          <Input
            aria-label="画布名称"
            value={editingTitle}
            onClick={(event) => event.stopPropagation()}
            onChange={(event) => changeTitle(event.target.value)}
            onKeyDown={(event) =>
              event.key === 'Enter' && !event.nativeEvent.isComposing && void saveTitle()
            }
            autoFocus
          />
        ) : (
          <button
            type="button"
            className="min-w-0 cursor-pointer text-left"
            onClick={(event) => {
              event.stopPropagation();
              open();
            }}
          >
            <h2 className="truncate text-xl font-semibold">{project.title}</h2>
            <p className="mt-3 text-sm leading-6 text-stone-600 dark:text-stone-400">
              {deletionStatus === 'pending'
                ? '正在删除画布…'
                : deletionStatus === 'error'
                  ? '删除未完成，请重试'
                  : `${project.nodes.length} 个节点 · ${project.connections.length} 条连线`}
            </p>
          </button>
        )}
      </div>

      <div className="mt-8 flex items-end justify-between gap-3">
        <p className="text-xs text-stone-500">
          {`更新于 ${new Date(project.updatedAt || Date.now()).toLocaleString('zh-CN', {
            month: '2-digit',
            day: '2-digit',
            hour: '2-digit',
            minute: '2-digit',
          })}`}
        </p>
        <div className="flex items-center gap-1" onClick={(event) => event.stopPropagation()}>
          {editing ? (
            <>
              <Button variant="ghost" size="icon-xs" onClick={() => void saveTitle()} aria-label="保存名称">
                <Check className="size-4" />
              </Button>
              <Button variant="ghost" size="icon-xs" onClick={cancelTitleEditing} aria-label="取消重命名">
                <X className="size-4" />
              </Button>
            </>
          ) : (
            <>
              <Button
                variant="ghost"
                size="icon-xs"
                disabled={Boolean(deletionStatus)}
                title="分享到社区"
                aria-label="分享到社区"
                onClick={() => openHaloExportShareModal(project.id, 'community')}
              >
                <Share2 className="size-4" />
              </Button>
              <Button
                variant="ghost"
                size="icon-xs"
                disabled={Boolean(deletionStatus)}
                title="导出作品包"
                aria-label="导出"
                onClick={() => void exportProjects([project], project.title || '无限画布')}
              >
                <Download className="size-4" />
              </Button>
              <Button
                variant="ghost"
                size="icon-xs"
                disabled={Boolean(deletionStatus)}
                title="重命名"
                aria-label="重命名"
                onClick={beginTitleEditing}
              >
                <Pencil className="size-4" />
              </Button>
              <Button
                variant="ghost"
                size="icon-xs"
                disabled={deletionStatus === 'pending'}
                aria-busy={deletionStatus === 'pending'}
                title={deletionStatus === 'error' ? '重试删除' : '删除'}
                aria-label={deletionStatus === 'error' ? '重试删除' : '删除'}
                onClick={() => setDeleteIds([project.id])}
              >
                {deletionStatus === 'pending' ? (
                  <LoaderCircle className="size-4 animate-spin" />
                ) : (
                  <Trash2 className="size-4" />
                )}
              </Button>
            </>
          )}
        </div>
      </div>
    </article>
  );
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
  const [syncTab, setSyncTab] = useState<'cloud' | 'local'>('cloud');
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
      <main className="flex h-full items-center justify-center bg-background text-sm text-stone-500">
        正在打开画布...
      </main>
    );
  }

  return (
    <main className="canvas-library generation-workspace-controls thin-scrollbar h-full overflow-y-auto bg-background text-stone-950 dark:text-stone-100">
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-8 px-6 py-8">
        <header className="flex flex-wrap items-end justify-between gap-4 border-b border-stone-200 pb-6 dark:border-stone-800">
          <div>
            <p className="text-xs text-stone-500">画布库</p>
            <h1 className="mt-2.5 text-3xl font-semibold">我的画布</h1>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {projects.length > 3 ? (
              <div className="flex h-9 w-48 items-center gap-2 rounded-lg border border-border bg-background px-3">
                <Search className="size-3.5 shrink-0 text-stone-500" />
                <input
                  type="search"
                  value={keyword}
                  onChange={(e) => setKeyword(e.target.value)}
                  placeholder="搜索画布…"
                  aria-label="搜索画布"
                  className="h-full min-w-0 flex-1 bg-transparent text-xs text-foreground placeholder:text-stone-500 focus:outline-none"
                />
              </div>
            ) : null}

            {selectedIds.length > 0 ? (
              <>
                <Button
                  variant="outline"
                  disabled={!hydrated}
                  onClick={() =>
                    void exportProjects(
                      projects.filter((project) => selectedIds.includes(project.id)),
                      `无限画布-${selectedIds.length}`,
                    )
                  }
                >
                  <Download className="size-4" />
                  导出选中
                </Button>
                <Button
                  variant="outline"
                  disabled={!hydrated}
                  onClick={() => setDeleteIds(selectedIds)}
                >
                  删除选中
                </Button>
              </>
            ) : null}

            <Button type="button" variant="outline" onClick={() => setSyncOpen(true)}>
              <Cloud className="size-4" />
              同步与备份
            </Button>

            <Button
              variant="outline"
              disabled={!hydrated}
              onClick={() => inputRef.current?.click()}
            >
              <FileUp className="size-4" />
              导入画布
            </Button>

            <Button
              disabled={!hydrated || creating}
              aria-busy={creating}
              onClick={createAndEnter}
            >
              {creating ? <LoaderCircle className="size-4 animate-spin" /> : <Plus className="size-4" />}
              新建画布
            </Button>
          </div>
        </header>

        {!hydrated ? (
          <section className="flex min-h-[360px] items-center justify-center border-y border-stone-200 text-sm text-stone-500 dark:border-stone-800">
            正在加载画布...
          </section>
        ) : filteredProjects.length > 0 ? (
          <div className="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
            {filteredProjects.map((project) => (
              <HaloProjectCard key={project.id} project={project} />
            ))}
          </div>
        ) : projects.length > 0 ? (
          <section className="flex min-h-[280px] flex-col items-center justify-center rounded-2xl bg-[#f1eee8] text-center dark:bg-white/5">
            <p className="text-sm text-stone-600 dark:text-stone-400">
              没有找到匹配「{keyword}」的画布
            </p>
            <Button variant="outline" size="sm" className="mt-4" onClick={() => setKeyword('')}>
              清除搜索
            </Button>
          </section>
        ) : (
          <section className="flex min-h-[360px] flex-col items-center justify-center border-y border-stone-200 text-center dark:border-stone-800">
            <h2 className="text-xl font-medium">还没有画布</h2>
            <p className="mt-3 text-sm text-stone-500">
              新建一个画布后，就可以独立保存节点、连线，或一键分享到首页画布社区。
            </p>
            <Button disabled={creating} aria-busy={creating} className="mt-6" onClick={createAndEnter}>
              {creating ? <LoaderCircle className="size-4 animate-spin" /> : <Plus className="size-4" />}
              新建画布
            </Button>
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

      {/* Compact Single-Column Native Sync & Snapshot Dialog */}
      <Dialog.Root open={syncOpen} onOpenChange={setSyncOpen}>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-[1100] bg-black/45" />
          <Dialog.Content
            aria-describedby={undefined}
            className="workbench-dialog fixed top-1/2 left-1/2 z-[1101] flex max-h-[min(560px,calc(100dvh-32px))] w-[min(540px,calc(100vw-24px))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl bg-(--workbench-elevated-panel) px-6 py-5 text-(--workbench-elevated-text) shadow-2xl outline-none"
          >
            <Dialog.Close
              aria-label="关闭"
              className="absolute top-3.5 right-3.5 grid size-8 cursor-pointer place-items-center rounded text-muted-foreground transition hover:bg-muted hover:text-foreground"
            >
              <X className="size-4" />
            </Dialog.Close>
            <Dialog.Title className="text-base font-semibold">同步与备份</Dialog.Title>

            <div className="mt-4 flex items-center justify-between gap-2 border-b border-stone-200/80 pb-3 dark:border-white/10">
              <div className="inline-flex rounded-xl bg-foreground/[0.05] p-1">
                <button
                  type="button"
                  onClick={() => setSyncTab('cloud')}
                  className={cn(
                    'cursor-pointer rounded-lg px-3 py-1 text-xs transition-colors',
                    syncTab === 'cloud'
                      ? 'bg-background font-medium text-foreground shadow-2xs'
                      : 'text-muted-foreground hover:text-foreground',
                  )}
                >
                  云端同步
                </button>
                <button
                  type="button"
                  onClick={() => setSyncTab('local')}
                  className={cn(
                    'cursor-pointer rounded-lg px-3 py-1 text-xs transition-colors',
                    syncTab === 'local'
                      ? 'bg-background font-medium text-foreground shadow-2xs'
                      : 'text-muted-foreground hover:text-foreground',
                  )}
                >
                  本机快照
                </button>
              </div>

              {syncTab === 'cloud' ? (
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
                  <span>同步全部上云</span>
                </Button>
              ) : (
                <Button
                  type="button"
                  size="xs"
                  variant="outline"
                  disabled={syncBusy}
                  onClick={async () => {
                    setSyncBusy(true);
                    try {
                      const snap = await haloLocalApi<{
                        dateFolder: string;
                        projectCount: number;
                      }>('/api/halo/backups/create', { method: 'POST' });
                      await loadSyncSnapshots();
                      toast.success(`已创建本机快照 ${snap.dateFolder}（${snap.projectCount} 个画布）`);
                    } catch (err) {
                      toast.error(err instanceof Error ? err.message : String(err));
                    } finally {
                      setSyncBusy(false);
                    }
                  }}
                >
                  <HardDriveDownload className="size-3.5" />
                  <span>立即新建快照</span>
                </Button>
              )}
            </div>

            <div className="thin-scrollbar mt-3 min-h-0 flex-1 space-y-2 overflow-y-auto">
              {syncTab === 'cloud' ? (
                cloudSnapshots.length > 0 ? (
                  cloudSnapshots.map((cp) => (
                    <div
                      key={cp.id}
                      className="flex items-center justify-between gap-3 rounded-xl bg-[#f1eee8] px-3.5 py-2.5 text-xs dark:bg-white/[0.05]"
                    >
                      <div className="min-w-0">
                        <div className="truncate font-medium">{cp.title || cp.id}</div>
                        <div className="text-[11px] text-muted-foreground">
                          {`${cp.node_count} 节点 · v${cp.version}`}
                        </div>
                      </div>
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        disabled={syncBusy}
                        onClick={async () => {
                          setSyncBusy(true);
                          try {
                            await haloLocalApi(
                              `/api/halo/backups/cloud-pull/${encodeURIComponent(cp.id)}`,
                              { method: 'POST' },
                            );
                            await useCanvasStore.getState().load();
                            toast.success(`已拉取画布「${cp.title}」到本地`);
                          } catch (err) {
                            toast.error(err instanceof Error ? err.message : String(err));
                          } finally {
                            setSyncBusy(false);
                          }
                        }}
                      >
                        <CloudDownload className="size-3.5" />
                        <span>拉取到本地</span>
                      </Button>
                    </div>
                  ))
                ) : (
                  <p className="py-10 text-center text-xs text-muted-foreground">
                    暂无云端画布快照，点击右上角「同步全部上云」可备份轻量拓扑结构。
                  </p>
                )
              ) : localSnapshots.length > 0 ? (
                localSnapshots.map((item) => (
                  <div
                    key={item.dateFolder}
                    className="flex items-center justify-between gap-3 rounded-xl bg-[#f1eee8] px-3.5 py-2.5 text-xs dark:bg-white/[0.05]"
                  >
                    <div>
                      <div className="font-medium">{item.dateFolder}</div>
                      <div className="text-[11px] text-muted-foreground">
                        {`${item.projectCount} 个画布 · ${(item.totalBytes / 1024).toFixed(1)} KB`}
                      </div>
                    </div>
                    <Button
                      type="button"
                      size="xs"
                      variant="outline"
                      disabled={syncBusy}
                      onClick={async () => {
                        setSyncBusy(true);
                        try {
                          const restored = await haloLocalApi<{ restoredCount: number }>(
                            '/api/halo/backups/restore',
                            { method: 'POST', body: { dateFolder: item.dateFolder } },
                          );
                          await useCanvasStore.getState().load();
                          toast.success(`已恢复 ${restored.restoredCount} 个画布`);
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
                <p className="py-10 text-center text-xs text-muted-foreground">
                  暂无本机历史快照
                </p>
              )}
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </main>
  );
}
