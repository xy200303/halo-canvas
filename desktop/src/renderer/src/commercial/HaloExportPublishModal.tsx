import { useEffect, useMemo, useState } from 'react';
import { useMatch } from 'react-router-dom';
import {
  Archive,
  Check,
  Copy,
  Download,
  ExternalLink,
  FileText,
  Film,
  FolderOpen,
  Globe,
  LoaderCircle,
  Lock,
  Share2,
  Sparkles,
  Upload,
  X,
} from 'lucide-react';
import { Dialog, Tabs } from 'radix-ui';
import { toast } from 'sonner';
import { create } from 'zustand';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Input } from '@infinite-canvas/plugin-sdk/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@infinite-canvas/plugin-sdk/ui/select';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { ImageThumbnail } from '@workbench/components/image-thumbnail';
import { useProjectExport } from '@workbench/hooks/use-project-export';
import { canvasThemes } from '@workbench/lib/canvas-theme';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useConfigStore } from '@workbench/stores/use-config-store';
import { useThemeStore } from '@workbench/stores/use-theme-store';
import { haloLocalApi } from '../api/client';
import {
  buildCommunityShareCopyText,
  COMMUNITY_CATEGORIES,
  publishCommunityCanvas,
  type CommunityCanvasItem,
  type CommunityCategory,
} from '../community/communityApi';

export type ExportShareTab = 'video' | 'community' | 'copy' | 'archive';

interface ExportShareModalStore {
  open: boolean;
  projectId: string;
  tab: ExportShareTab;
  openModal: (projectId: string, tab?: ExportShareTab) => void;
  closeModal: () => void;
  setTab: (tab: ExportShareTab) => void;
}

export const useHaloExportShareStore = create<ExportShareModalStore>((set) => ({
  open: false,
  projectId: '',
  tab: 'video',
  openModal: (projectId, tab = 'video') => set({ open: true, projectId, tab }),
  closeModal: () => set({ open: false }),
  setTab: (tab) => set({ tab }),
}));

export function openHaloExportShareModal(projectId: string, tab: ExportShareTab = 'video'): void {
  useHaloExportShareStore.getState().openModal(projectId, tab);
}

interface PlatformCopyItem {
  platform: string;
  platformName: string;
  creatorUrl: string;
  titleMax: number;
  title: string;
  description: string;
  hashtags: string[];
}

export function HaloCanvasExportAction() {
  const projectId = useMatch('/canvas/:id')?.params.id ?? '';
  const theme = canvasThemes[useThemeStore((s) => s.theme)];
  const open = useHaloExportShareStore((s) => s.open && s.projectId === projectId);
  const openModal = useHaloExportShareStore((s) => s.openModal);

  if (!projectId) return null;

  return (
    <Button
      type="button"
      variant="ghost"
      onClick={() => openModal(projectId, 'video')}
      title="导出成片、分享到社区或打包画布工程"
      className="h-10 rounded-xl px-3 font-medium"
      style={{
        background: open ? theme.toolbar.activeBg : theme.toolbar.panel,
        color: theme.node.text,
        boxShadow: '0 10px 30px rgba(28,25,23,.10)',
      }}
    >
      <Upload className="size-4" />
      <span>导出与分享</span>
    </Button>
  );
}

export function HaloExportShareGlobalModal() {
  const open = useHaloExportShareStore((s) => s.open);
  const projectId = useHaloExportShareStore((s) => s.projectId);
  const tab = useHaloExportShareStore((s) => s.tab);
  const closeModal = useHaloExportShareStore((s) => s.closeModal);
  const setTab = useHaloExportShareStore((s) => s.setTab);

  if (!open || !projectId) return null;

  return (
    <HaloExportShareDialogInner
      projectId={projectId}
      open={open}
      tab={tab}
      onTabChange={setTab}
      onOpenChange={(next) => {
        if (!next) closeModal();
      }}
    />
  );
}

function HaloExportShareDialogInner({
  projectId,
  open,
  tab,
  onTabChange,
  onOpenChange,
}: {
  projectId: string;
  open: boolean;
  tab: ExportShareTab;
  onTabChange: (next: ExportShareTab) => void;
  onOpenChange: (next: boolean) => void;
}) {
  const exportProjects = useProjectExport();
  const project = useCanvasStore((s) => s.projects.find((p) => p.id === projectId));
  const textModel = useConfigStore((s) => s.config.textModel);

  // Tab 1: Video composition
  const [fitMode, setFitMode] = useState<'audio' | 'video'>('audio');
  const [composing, setComposing] = useState(false);
  const [composedResult, setComposedResult] = useState<{
    storageKey: string;
    durationMs: number;
    ffmpegUsed: boolean;
    warnings: string[];
  } | null>(null);

  // Tab 2: Share to community
  const [shareTitle, setShareTitle] = useState(project?.title || '未命名画布');
  const [shareSummary, setShareSummary] = useState('');
  const [shareCategory, setShareCategory] = useState<CommunityCategory>('电商广告');
  const [shareRatio, setShareRatio] = useState<'9:16' | '16:9' | '1:1'>('9:16');
  const [shareVisibility, setShareVisibility] = useState<'public' | 'unlisted'>('public');
  const [publishingShare, setPublishingShare] = useState(false);
  const [publishedItem, setPublishedItem] = useState<CommunityCanvasItem | null>(null);

  // Tab 3: Social copy
  const [generatingCopy, setGeneratingCopy] = useState(false);
  const [copyItems, setCopyItems] = useState<PlatformCopyItem[]>([]);
  const [activePlatform, setActivePlatform] = useState('douyin');
  const [copiedId, setCopiedId] = useState('');

  useEffect(() => {
    setShareTitle(project?.title || '未命名画布');
  }, [project?.id, project?.title]);

  const { readyVideos, readyAudios, firstImageStorageKey, scriptSummary } = useMemo(() => {
    const nodes = [...(project?.nodes ?? [])].sort(
      (a, b) => a.position.y - b.position.y || a.position.x - b.position.x,
    );
    const videos = nodes.filter((n) => n.type === 'video' && Boolean(n.metadata?.storageKey));
    const audios = nodes.filter((n) => n.type === 'audio' && Boolean(n.metadata?.storageKey));
    let coverKey = '';
    for (const n of nodes) {
      if (n.type === 'image') {
        const directKey = typeof n.metadata?.storageKey === 'string' ? n.metadata.storageKey : '';
        const slotKey = n.metadata?.images?.find((img) => Boolean(img.storageKey))?.storageKey ?? '';
        if (directKey || slotKey) {
          coverKey = directKey || slotKey;
          break;
        }
      }
    }
    const textSnippets = nodes
      .map((n) => {
        if (n.type === 'text') return String(n.metadata?.content || '').trim();
        return String(n.metadata?.prompt || n.metadata?.composerContent || '').trim();
      })
      .filter(Boolean)
      .slice(0, 10)
      .join('\n');

    return {
      readyVideos: videos,
      readyAudios: audios,
      firstImageStorageKey: coverKey,
      scriptSummary: textSnippets || project?.title || '无限画布原创作品',
    };
  }, [project]);

  const copyToClipboard = async (id: string, text: string, notice = '已复制到剪贴板') => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      toast.success(notice);
      window.setTimeout(() => setCopiedId(''), 1800);
    } catch {
      toast.info(text);
    }
  };

  const handleComposeMp4 = async () => {
    if (readyVideos.length === 0) {
      toast.error('当前画布暂无已生成的视频节点，请先生成视频片段后再导出 MP4');
      return;
    }
    setComposing(true);
    try {
      const segments = readyVideos.map((vNode, idx) => {
        const pairedAudio =
          readyAudios[idx] ?? (idx === 0 && readyAudios.length === 1 ? readyAudios[0] : undefined);
        return {
          video: { storageKey: String(vNode.metadata?.storageKey), collection: 'media' as const },
          ...(pairedAudio?.metadata?.storageKey
            ? {
                voice: {
                  storageKey: String(pairedAudio.metadata.storageKey),
                  collection: 'media' as const,
                },
              }
            : {}),
        };
      });

      const res = await haloLocalApi<{
        storageKey: string;
        durationMs: number;
        ffmpegUsed: boolean;
        warnings: string[];
      }>('/api/halo/media/compose-video', {
        method: 'POST',
        body: { segments, fit: fitMode },
      });
      setComposedResult(res);
      toast.success(
        res.ffmpegUsed
          ? `视频合成完成（${(res.durationMs / 1000).toFixed(1)}s）`
          : '视频导出完成',
      );
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '视频合成失败');
    } finally {
      setComposing(false);
    }
  };

  const handlePublishCommunity = async () => {
    if (!project) return;
    const cleanTitle = shareTitle.trim();
    if (!cleanTitle) {
      toast.error('请填写画布标题');
      return;
    }
    if ((project.nodes?.length ?? 0) === 0) {
      toast.error('空白画布暂不支持发布，请至少添加 1 个节点后再分享');
      return;
    }
    setPublishingShare(true);
    try {
      const item = await publishCommunityCanvas({
        source_project_id: project.id,
        title: cleanTitle,
        summary: shareSummary.trim(),
        category: shareCategory,
        aspect_ratio: shareRatio,
        visibility: shareVisibility,
        cover_storage_key: firstImageStorageKey || undefined,
        canvas_snapshot: {
          id: project.id,
          title: cleanTitle,
          schemaVersion: project.schemaVersion ?? 1,
          nodes: project.nodes,
          connections: project.connections,
        },
      });
      setPublishedItem(item);
      window.dispatchEvent(new CustomEvent('halocanvas:community-updated'));
      await copyToClipboard(
        'share-code',
        buildCommunityShareCopyText(item),
        item.visibility === 'public'
          ? `已发布到首页社区，分享口令 ${item.share_code} 已复制`
          : `私密分享口令 ${item.share_code} 已复制`,
      );
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '分享失败，请重试');
    } finally {
      setPublishingShare(false);
    }
  };

  const handleGenerateCopy = async () => {
    setGeneratingCopy(true);
    try {
      const res = await haloLocalApi<{
        usedModel: string;
        items: PlatformCopyItem[];
      }>('/api/halo/publisher/generate-copy', {
        method: 'POST',
        body: {
          projectTitle: project?.title || '原创短片',
          scriptSummary,
          textModelValue: textModel || undefined,
        },
      });
      setCopyItems(res.items);
      if (res.items[0]) setActivePlatform(res.items[0].platform);
      toast.success('已生成四平台宣发文案');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '文案生成失败');
    } finally {
      setGeneratingCopy(false);
    }
  };

  const currentCopy = copyItems.find((i) => i.platform === activePlatform) ?? copyItems[0];

  const navItems: ReadonlyArray<{
    id: ExportShareTab;
    title: string;
    icon: typeof Film;
  }> = [
    { id: 'video', title: '导出视频', icon: Film },
    { id: 'community', title: '分享到社区', icon: Share2 },
    { id: 'copy', title: '社交文案', icon: FileText },
    { id: 'archive', title: '导出作品包', icon: Archive },
  ];

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-[1050] flex items-center justify-center overflow-y-auto bg-black/55 p-4 backdrop-blur-[2px]">
          <Dialog.Content
            aria-describedby={undefined}
            data-canvas-shortcuts-ignore
            className="workbench-dialog relative w-full max-w-[820px] overflow-hidden rounded-2xl bg-(--workbench-elevated-panel) text-(--workbench-elevated-text) shadow-2xl outline-none"
          >
            <header className="flex items-center justify-between border-b border-stone-200/80 py-[18px] pr-3 pl-6 dark:border-white/10">
              <div className="flex min-w-0 items-baseline gap-2.5 pr-8">
                <Dialog.Title className="m-0 shrink-0 text-base leading-6 font-semibold">
                  导出与分享
                </Dialog.Title>
                <span className="truncate text-xs text-muted-foreground">
                  {project?.title || '未命名画布'}
                </span>
              </div>
              <Dialog.Close
                aria-label="关闭"
                className="absolute top-3.5 right-3.5 grid size-8 cursor-pointer place-items-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
              >
                <X aria-hidden className="size-4" />
              </Dialog.Close>
            </header>

            <Tabs.Root
              orientation="vertical"
              value={tab}
              onValueChange={(next) => onTabChange(next as ExportShareTab)}
              className="flex h-[min(560px,calc(100dvh-128px))] min-h-0"
            >
              <div className="flex w-16 shrink-0 flex-col border-r border-stone-200/80 px-2 py-4 sm:w-44 sm:px-3 sm:py-5 dark:border-white/10">
                <Tabs.List aria-label="导出与分享选项" className="flex flex-col gap-1">
                  {navItems.map((item) => {
                    const Icon = item.icon;
                    return (
                      <Tabs.Trigger
                        key={item.id}
                        value={item.id}
                        title={item.title}
                        className="flex h-9 cursor-pointer items-center justify-center gap-2.5 rounded-lg px-3 text-sm text-muted-foreground transition-colors outline-none hover:bg-foreground/[0.045] hover:text-foreground data-[state=active]:bg-foreground/[0.08] data-[state=active]:font-medium data-[state=active]:text-foreground sm:justify-start"
                      >
                        <Icon className="size-4 shrink-0" />
                        <span className="sr-only sm:not-sr-only">{item.title}</span>
                      </Tabs.Trigger>
                    );
                  })}
                </Tabs.List>
              </div>

              {/* 1. Export MP4 Video */}
              <Tabs.Content
                value="video"
                className="thin-scrollbar flex min-h-0 min-w-0 flex-1 flex-col justify-between overflow-y-auto p-5 sm:p-6 lg:px-8"
              >
                <div className="space-y-5">
                  <div>
                    <h2 className="text-base font-semibold">导出分镜成片 (MP4)</h2>
                    <p className="mt-1 text-xs leading-5 text-muted-foreground">
                      按画布从上到下顺序拼接已生成的视频与配音节点（当前已就绪 {readyVideos.length}{' '}
                      段视频、{readyAudios.length} 段配音）。
                    </p>
                  </div>

                  <div className="space-y-2">
                    <div className="text-xs font-medium text-muted-foreground">时长对齐方式</div>
                    <div className="inline-flex rounded-xl bg-foreground/[0.05] p-1">
                      <button
                        type="button"
                        onClick={() => setFitMode('audio')}
                        className={cn(
                          'cursor-pointer rounded-lg px-3.5 py-1.5 text-xs transition-colors',
                          fitMode === 'audio'
                            ? 'bg-background font-medium text-foreground shadow-2xs'
                            : 'text-muted-foreground hover:text-foreground',
                        )}
                      >
                        配音时长主导（推荐口播）
                      </button>
                      <button
                        type="button"
                        onClick={() => setFitMode('video')}
                        className={cn(
                          'cursor-pointer rounded-lg px-3.5 py-1.5 text-xs transition-colors',
                          fitMode === 'video'
                            ? 'bg-background font-medium text-foreground shadow-2xs'
                            : 'text-muted-foreground hover:text-foreground',
                        )}
                      >
                        保留每段视频完整时长
                      </button>
                    </div>
                  </div>

                  {composedResult ? (
                    <div className="space-y-2.5">
                      <video
                        src={`/api/assets/media/${encodeURIComponent(composedResult.storageKey)}`}
                        controls
                        className="max-h-56 w-full rounded-xl bg-black object-contain"
                      />
                      {composedResult.warnings.map((w, i) => (
                        <p key={i} className="text-xs text-amber-600 dark:text-amber-400">
                          {w}
                        </p>
                      ))}
                    </div>
                  ) : readyVideos.length > 0 ? (
                    <div className="space-y-1.5 rounded-xl bg-[#f1eee8] p-3.5 dark:bg-white/[0.04]">
                      <div className="text-xs font-medium text-stone-700 dark:text-stone-300">
                        待拼接片段顺序
                      </div>
                      <div className="space-y-1">
                        {readyVideos.slice(0, 5).map((v, index) => (
                          <div
                            key={v.id}
                            className="flex items-center justify-between text-xs text-stone-600 dark:text-stone-400"
                          >
                            <span className="truncate">{`${index + 1}. ${v.title || '视频片段'}`}</span>
                            <span className="shrink-0 text-[11px] opacity-75">
                              {readyAudios[index] ? '已配对配音' : '原声'}
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  ) : (
                    <div className="rounded-xl bg-[#f1eee8] px-4 py-8 text-center text-xs text-stone-500 dark:bg-white/[0.04] dark:text-stone-400">
                      画布内尚无已生成完成的视频节点。你也可以在左侧切换至「分享到社区」或「导出作品包」。
                    </div>
                  )}
                </div>

                <footer className="mt-6 flex flex-wrap items-center justify-end gap-2 border-t border-stone-200/80 pt-4 dark:border-white/10">
                  {composedResult ? (
                    <>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={async () => {
                          try {
                            await haloLocalApi('/api/halo/media/reveal-file', {
                              method: 'POST',
                              body: { storageKey: composedResult.storageKey, collection: 'media' },
                            });
                          } catch (err) {
                            toast.error(err instanceof Error ? err.message : '无法打开所在目录');
                          }
                        }}
                      >
                        <FolderOpen className="size-3.5" />
                        <span>在文件夹中显示</span>
                      </Button>
                      <a
                        href={`/api/assets/media/${encodeURIComponent(composedResult.storageKey)}`}
                        download={`${project?.title || 'halocanvas'}.mp4`}
                        className="inline-flex h-8 items-center gap-1.5 rounded-md border border-input bg-background px-3 text-xs font-medium text-foreground transition-colors hover:bg-accent"
                      >
                        <Download className="size-3.5" />
                        <span>另存为 MP4</span>
                      </a>
                    </>
                  ) : null}
                  <Button
                    type="button"
                    size="sm"
                    disabled={composing || readyVideos.length === 0}
                    onClick={() => void handleComposeMp4()}
                  >
                    {composing ? (
                      <LoaderCircle className="size-3.5 animate-spin" />
                    ) : (
                      <Film className="size-3.5" />
                    )}
                    <span>
                      {composing
                        ? '正在合成…'
                        : composedResult
                          ? '重新合成 MP4'
                          : '合成 MP4'}
                    </span>
                  </Button>
                </footer>
              </Tabs.Content>

              {/* 2. Share to Community Square / Private Share Code */}
              <Tabs.Content
                value="community"
                className="thin-scrollbar flex min-h-0 min-w-0 flex-1 flex-col justify-between overflow-y-auto p-5 sm:p-6 lg:px-8"
              >
                <div className="space-y-4">
                  <div>
                    <h2 className="text-base font-semibold">分享画布</h2>
                    <p className="mt-1 text-xs leading-5 text-muted-foreground">
                      仅上传节点连线结构与首帧缩略图，自动剥离本地文件路径与任何私有密钥。
                    </p>
                  </div>

                  <div className="flex items-start gap-3.5">
                    {firstImageStorageKey ? (
                      <div className="size-16 shrink-0 overflow-hidden rounded-xl bg-stone-100 dark:bg-stone-800">
                        <ImageThumbnail
                          storageKey={firstImageStorageKey}
                          alt={shareTitle}
                          className="size-full object-cover"
                        />
                      </div>
                    ) : null}
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <label htmlFor="halo-share-title" className="text-xs font-medium">
                        作品标题
                      </label>
                      <Input
                        id="halo-share-title"
                        value={shareTitle}
                        maxLength={80}
                        onChange={(e) => setShareTitle(e.target.value)}
                        placeholder="输入分享展示的画布标题"
                      />
                    </div>
                  </div>

                  <div className="grid grid-cols-2 gap-3">
                    <div className="space-y-1.5">
                      <span className="text-xs font-medium">场景分类</span>
                      <Select
                        value={shareCategory}
                        onValueChange={(v) => setShareCategory(v as CommunityCategory)}
                      >
                        <SelectTrigger className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {COMMUNITY_CATEGORIES.map((cat) => (
                            <SelectItem key={cat} value={cat}>
                              {cat}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>

                    <div className="space-y-1.5">
                      <span className="text-xs font-medium">推荐画幅</span>
                      <Select
                        value={shareRatio}
                        onValueChange={(v) => setShareRatio(v as '9:16' | '16:9' | '1:1')}
                      >
                        <SelectTrigger className="w-full">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="9:16">9:16 竖屏</SelectItem>
                          <SelectItem value="16:9">16:9 横屏</SelectItem>
                          <SelectItem value="1:1">1:1 方形</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                  </div>

                  <div className="space-y-1.5">
                    <label htmlFor="halo-share-summary" className="text-xs font-medium">
                      创作说明与替换提示（选填）
                    </label>
                    <textarea
                      id="halo-share-summary"
                      rows={3}
                      maxLength={500}
                      value={shareSummary}
                      onChange={(e) => setShareSummary(e.target.value)}
                      placeholder="说明画布的镜头思路，或提示他人做同款时替换哪张锚点图…"
                      className="w-full resize-none rounded-md border border-input bg-transparent px-3 py-2 text-xs leading-5 outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"
                    />
                  </div>

                  <div className="space-y-1.5">
                    <span className="text-xs font-medium">可见范围</span>
                    <div className="inline-flex rounded-xl bg-foreground/[0.05] p-1">
                      <button
                        type="button"
                        onClick={() => setShareVisibility('public')}
                        className={cn(
                          'inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs transition-colors',
                          shareVisibility === 'public'
                            ? 'bg-background font-medium text-foreground shadow-2xs'
                            : 'text-muted-foreground hover:text-foreground',
                        )}
                      >
                        <Globe className="size-3.5" />
                        <span>公开到首页社区（支持点赞与评论）</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => setShareVisibility('unlisted')}
                        className={cn(
                          'inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs transition-colors',
                          shareVisibility === 'unlisted'
                            ? 'bg-background font-medium text-foreground shadow-2xs'
                            : 'text-muted-foreground hover:text-foreground',
                        )}
                      >
                        <Lock className="size-3.5" />
                        <span>仅私密分享口令</span>
                      </button>
                    </div>
                  </div>

                  {publishedItem ? (
                    <div className="flex items-center justify-between gap-3 rounded-xl bg-[#f1eee8] px-3.5 py-2.5 text-xs dark:bg-white/[0.05]">
                      <div className="min-w-0">
                        <span className="text-muted-foreground">分享口令：</span>
                        <code className="font-semibold text-foreground">
                          {publishedItem.share_code}
                        </code>
                      </div>
                      <Button
                        type="button"
                        variant="ghost"
                        size="xs"
                        onClick={() =>
                          void copyToClipboard(
                            'share-code-pill',
                            buildCommunityShareCopyText(publishedItem),
                            '分享口令已复制',
                          )
                        }
                      >
                        {copiedId === 'share-code-pill' ? (
                          <Check className="size-3.5" />
                        ) : (
                          <Copy className="size-3.5" />
                        )}
                        <span>复制口令</span>
                      </Button>
                    </div>
                  ) : null}
                </div>

                <footer className="mt-6 flex items-center justify-between gap-3 border-t border-stone-200/80 pt-4 dark:border-white/10">
                  <span className="text-xs text-muted-foreground">
                    {`共 ${project?.nodes.length ?? 0} 个节点 · ${project?.connections.length ?? 0} 条连线`}
                  </span>
                  <Button
                    type="button"
                    size="sm"
                    disabled={publishingShare || (project?.nodes.length ?? 0) === 0}
                    onClick={() => void handlePublishCommunity()}
                  >
                    {publishingShare ? (
                      <LoaderCircle className="size-3.5 animate-spin" />
                    ) : (
                      <Share2 className="size-3.5" />
                    )}
                    <span>
                      {publishingShare
                        ? '正在发布…'
                        : publishedItem
                          ? '更新分享并复制口令'
                          : shareVisibility === 'public'
                            ? '发布到首页社区'
                            : '生成私密分享口令'}
                    </span>
                  </Button>
                </footer>
              </Tabs.Content>

              {/* 3. Social Platform Copywriting */}
              <Tabs.Content
                value="copy"
                className="thin-scrollbar flex min-h-0 min-w-0 flex-1 flex-col justify-between overflow-y-auto p-5 sm:p-6 lg:px-8"
              >
                <div className="space-y-4">
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <h2 className="text-base font-semibold">多平台宣发文案</h2>
                      <p className="mt-1 text-xs leading-5 text-muted-foreground">
                        根据当前画布脚本自动生成适配抖音、小红书、B站与视频号的标题与话题标签。
                      </p>
                    </div>
                    <Button
                      type="button"
                      size="sm"
                      variant={copyItems.length ? 'outline' : 'default'}
                      disabled={generatingCopy}
                      onClick={() => void handleGenerateCopy()}
                    >
                      {generatingCopy ? (
                        <LoaderCircle className="size-3.5 animate-spin" />
                      ) : (
                        <Sparkles className="size-3.5" />
                      )}
                      <span>{copyItems.length ? '重新生成' : 'AI 生成文案'}</span>
                    </Button>
                  </div>

                  {copyItems.length > 0 && currentCopy ? (
                    <div className="space-y-3.5">
                      <div className="inline-flex flex-wrap gap-1 rounded-xl bg-foreground/[0.05] p-1">
                        {copyItems.map((item) => (
                          <button
                            key={item.platform}
                            type="button"
                            onClick={() => setActivePlatform(item.platform)}
                            className={cn(
                              'cursor-pointer rounded-lg px-3 py-1 text-xs transition-colors',
                              currentCopy.platform === item.platform
                                ? 'bg-background font-medium text-foreground shadow-2xs'
                                : 'text-muted-foreground hover:text-foreground',
                            )}
                          >
                            {item.platformName.replace(/\s*Creator|创作服务|创作中心|助手/g, '')}
                          </button>
                        ))}
                      </div>

                      <div className="space-y-3 rounded-xl bg-[#f1eee8] p-4 text-xs dark:bg-white/[0.04]">
                        <div>
                          <div className="flex items-center justify-between text-muted-foreground">
                            <span>{`标题（${currentCopy.title.length}/${currentCopy.titleMax}）`}</span>
                            <button
                              type="button"
                              onClick={() =>
                                void copyToClipboard(
                                  `title-${currentCopy.platform}`,
                                  currentCopy.title,
                                )
                              }
                              className="inline-flex cursor-pointer items-center gap-1 text-foreground hover:underline"
                            >
                              {copiedId === `title-${currentCopy.platform}` ? (
                                <Check className="size-3" />
                              ) : (
                                <Copy className="size-3" />
                              )}
                              <span>复制标题</span>
                            </button>
                          </div>
                          <div className="mt-1 text-sm font-medium text-foreground">
                            {currentCopy.title}
                          </div>
                        </div>

                        <div className="border-t border-stone-200/80 pt-3 dark:border-white/10">
                          <p className="whitespace-pre-wrap leading-5 text-foreground/90">
                            {currentCopy.description}
                          </p>
                          <div className="mt-2.5 flex flex-wrap gap-1.5">
                            {currentCopy.hashtags.map((tag) => (
                              <span
                                key={tag}
                                className="rounded bg-background/80 px-2 py-0.5 text-[11px] text-muted-foreground"
                              >
                                #{tag}
                              </span>
                            ))}
                          </div>
                        </div>
                      </div>
                    </div>
                  ) : (
                    <div className="rounded-xl bg-[#f1eee8] px-4 py-10 text-center text-xs text-stone-500 dark:bg-white/[0.04] dark:text-stone-400">
                      点击右上角「AI 生成文案」，自动读取当前画布脚本生成四平台发布标题与标签。
                    </div>
                  )}
                </div>

                <footer className="mt-6 flex flex-wrap items-center justify-end gap-2 border-t border-stone-200/80 pt-4 dark:border-white/10">
                  {currentCopy ? (
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        void copyToClipboard(
                          `full-${currentCopy.platform}`,
                          `${currentCopy.title}\n\n${currentCopy.description}\n${currentCopy.hashtags.map((h) => `#${h}`).join(' ')}`,
                        )
                      }
                    >
                      <Copy className="size-3.5" />
                      <span>复制完整文案</span>
                    </Button>
                  ) : null}
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={async () => {
                      const targetUrl = currentCopy?.creatorUrl || 'https://creator.douyin.com';
                      await haloLocalApi('/api/halo/media/open-external', {
                        method: 'POST',
                        body: { url: targetUrl },
                      });
                    }}
                  >
                    <ExternalLink className="size-3.5" />
                    <span>打开平台上传后台</span>
                  </Button>
                </footer>
              </Tabs.Content>

              {/* 4. Offline .zip Project Archive */}
              <Tabs.Content
                value="archive"
                className="thin-scrollbar flex min-h-0 min-w-0 flex-1 flex-col justify-between overflow-y-auto p-5 sm:p-6 lg:px-8"
              >
                <div className="space-y-4">
                  <div>
                    <h2 className="text-base font-semibold">导出本地作品包 (.zip)</h2>
                    <p className="mt-1 text-xs leading-5 text-muted-foreground">
                      将当前画布的全部节点、连线、对话记录以及本地生成的原图、视频和音频完整打包为一个离线压缩包，可在「画布 ➔ 导入画布」中无损还原。
                    </p>
                  </div>

                  <div className="rounded-xl bg-[#f1eee8] p-4 text-xs leading-6 text-stone-600 dark:bg-white/[0.04] dark:text-stone-300">
                    <div>画布名称：{project?.title || '未命名画布'}</div>
                    <div>
                      包含结构：{project?.nodes.length ?? 0} 个节点 ·{' '}
                      {project?.connections.length ?? 0} 条连线
                    </div>
                  </div>
                </div>

                <footer className="mt-6 flex items-center justify-end border-t border-stone-200/80 pt-4 dark:border-white/10">
                  <Button
                    type="button"
                    size="sm"
                    disabled={!project}
                    onClick={() => {
                      if (!project) return;
                      void exportProjects([project], project.title || '无限画布');
                    }}
                  >
                    <Download className="size-3.5" />
                    <span>导出 .zip 作品包</span>
                  </Button>
                </footer>
              </Tabs.Content>
            </Tabs.Root>
          </Dialog.Content>
        </Dialog.Overlay>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
