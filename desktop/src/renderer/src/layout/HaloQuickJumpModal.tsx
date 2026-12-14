import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowRight,
  Compass,
  LayoutGrid,
  LoaderCircle,
  Plus,
  Search,
  Sparkles,
  X,
} from 'lucide-react';
import { Dialog } from 'radix-ui';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import {
  cloneCommunitySnapshotToLocalProject,
  recordAndFetchCommunityRemix,
} from '../community/communityApi';

function extractShareCode(input: string): string | null {
  const matched = input.toUpperCase().match(/\bHC-[A-Z0-9]{4,12}\b/);
  return matched ? matched[0] : null;
}

export function HaloQuickJumpModal({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (next: boolean) => void;
}) {
  const navigate = useNavigate();
  const projects = useCanvasStore((s) => s.projects);
  const createProject = useCanvasStore((s) => s.createProject);

  const [query, setQuery] = useState('');
  const [importingCode, setImportingCode] = useState(false);

  useEffect(() => {
    if (!open) {
      setQuery('');
      setImportingCode(false);
    }
  }, [open]);

  const detectedCode = useMemo(() => extractShareCode(query), [query]);

  const matchedProjects = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return projects.slice(0, 8);
    return projects
      .filter((p) => (p.title || '未命名画布').toLowerCase().includes(q))
      .slice(0, 8);
  }, [projects, query]);

  const handleImportShareCode = async (code: string) => {
    setImportingCode(true);
    try {
      const detail = await recordAndFetchCommunityRemix(code);
      const newProjectId = cloneCommunitySnapshotToLocalProject(detail);
      onOpenChange(false);
      toast.success(`已导入共享画布《${detail.title}》`);
      navigate(`/canvas/${encodeURIComponent(newProjectId)}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '未找到对应的分享口令');
    } finally {
      setImportingCode(false);
    }
  };

  const handleCreateBlank = () => {
    const nextIdx = projects.length + 1;
    const id = createProject(`无限画布 ${nextIdx}`);
    onOpenChange(false);
    navigate(`/canvas/${encodeURIComponent(id)}`);
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-[1100] bg-black/45 backdrop-blur-[1px]" />
        <Dialog.Content
          aria-describedby={undefined}
          data-canvas-shortcuts-ignore
          className="workbench-dialog fixed top-[14dvh] left-1/2 z-[1101] flex max-h-[72dvh] w-[min(540px,calc(100vw-24px))] -translate-x-1/2 flex-col overflow-hidden rounded-2xl bg-(--workbench-elevated-panel) text-(--workbench-elevated-text) shadow-2xl outline-none"
        >
          <Dialog.Title className="sr-only">快速搜索画布或输入分享口令</Dialog.Title>

          <div className="flex items-center gap-2.5 border-b border-stone-200/80 px-4 py-3 dark:border-white/10">
            <Search className="size-4 shrink-0 text-muted-foreground" />
            <input
              type="text"
              autoFocus
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                  if (detectedCode) {
                    e.preventDefault();
                    void handleImportShareCode(detectedCode);
                  } else if (matchedProjects[0]) {
                    e.preventDefault();
                    onOpenChange(false);
                    navigate(`/canvas/${encodeURIComponent(matchedProjects[0].id)}`);
                  }
                }
              }}
              placeholder="搜索本地画布，或直接粘贴 HC-xxxxxx 分享口令…"
              className="h-7 min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground outline-none"
            />
            {query ? (
              <button
                type="button"
                aria-label="清空输入"
                onClick={() => setQuery('')}
                className="grid size-6 cursor-pointer place-items-center rounded text-muted-foreground hover:bg-muted hover:text-foreground"
              >
                <X className="size-3.5" />
              </button>
            ) : (
              <kbd className="rounded border border-border px-1.5 py-0.5 text-[10px] text-muted-foreground">
                ESC
              </kbd>
            )}
          </div>

          <div className="thin-scrollbar min-h-0 flex-1 overflow-y-auto p-2">
            {detectedCode ? (
              <div className="mb-2 flex items-center justify-between gap-3 rounded-xl bg-[#f1eee8] px-3.5 py-3 dark:bg-white/[0.06]">
                <div className="min-w-0">
                  <div className="text-xs font-medium text-foreground">
                    检测到画布分享口令 <code>{detectedCode}</code>
                  </div>
                  <div className="mt-0.5 text-[11px] text-muted-foreground">
                    按回车或点击右侧按钮即可导入到本地画布并立即打开
                  </div>
                </div>
                <Button
                  type="button"
                  size="sm"
                  disabled={importingCode}
                  onClick={() => void handleImportShareCode(detectedCode)}
                >
                  {importingCode ? (
                    <LoaderCircle className="size-3.5 animate-spin" />
                  ) : (
                    <ArrowRight className="size-3.5" />
                  )}
                  <span>导入同款</span>
                </Button>
              </div>
            ) : null}

            {matchedProjects.length > 0 ? (
              <div className="space-y-0.5">
                <div className="px-2.5 py-1.5 text-[11px] font-medium text-muted-foreground">
                  {query.trim() ? '匹配的本地画布' : '最近编辑的画布'}
                </div>
                {matchedProjects.map((project) => (
                  <button
                    key={project.id}
                    type="button"
                    onClick={() => {
                      onOpenChange(false);
                      navigate(`/canvas/${encodeURIComponent(project.id)}`);
                    }}
                    className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-xl px-2.5 py-2 text-left text-sm transition-colors hover:bg-foreground/[0.05]"
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <LayoutGrid className="size-4 shrink-0 text-muted-foreground" />
                      <span className="truncate font-medium text-foreground">
                        {project.title || '未命名画布'}
                      </span>
                    </span>
                    <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
                      {`${project.nodes.length} 节点`}
                    </span>
                  </button>
                ))}
              </div>
            ) : !detectedCode ? (
              <div className="px-4 py-8 text-center text-xs text-muted-foreground">
                未找到匹配的本地画布。如果持有他人的画布分享口令（如 HC-TEA916），直接粘贴到上方即可导入。
              </div>
            ) : null}

            <div className="mt-2 border-t border-stone-200/70 pt-2 dark:border-white/10">
              <div className="px-2.5 py-1 text-[11px] font-medium text-muted-foreground">
                快捷动作
              </div>
              <button
                type="button"
                onClick={handleCreateBlank}
                className="flex w-full cursor-pointer items-center gap-2.5 rounded-xl px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-foreground/[0.05] hover:text-foreground"
              >
                <Plus className="size-4 shrink-0" />
                <span>新建空白画布</span>
              </button>
              <button
                type="button"
                onClick={() => {
                  onOpenChange(false);
                  navigate('/');
                }}
                className="flex w-full cursor-pointer items-center gap-2.5 rounded-xl px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-foreground/[0.05] hover:text-foreground"
              >
                <Compass className="size-4 shrink-0" />
                <span>浏览首页画布社区</span>
              </button>
              <button
                type="button"
                onClick={() => {
                  onOpenChange(false);
                  navigate('/create');
                }}
                className="flex w-full cursor-pointer items-center gap-2.5 rounded-xl px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-foreground/[0.05] hover:text-foreground"
              >
                <Sparkles className="size-4 shrink-0" />
                <span>打开单品创作台</span>
              </button>
            </div>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
