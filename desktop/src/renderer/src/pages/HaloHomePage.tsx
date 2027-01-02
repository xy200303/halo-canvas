import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  BookOpen,
  Clapperboard,
  CopyPlus,
  FolderPlus,
  Heart,
  ImagePlus,
  LoaderCircle,
  MessageCircle,
  Plus,
  Scissors,
  Search,
  Send,
  Share2,
  Sparkles,
  X,
} from 'lucide-react';
import { nanoid } from 'nanoid';
import { toast } from 'sonner';
import type { CanvasAssetInput } from '@infinite-canvas/plugin-sdk';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@infinite-canvas/plugin-sdk/ui/tooltip';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { AssetPickerModal } from '@workbench/components/canvas/asset-picker-modal';
import { ImageThumbnail } from '@workbench/components/image-thumbnail';
import { ModelPicker } from '@workbench/components/model-picker';
import { PromptSelectDialog } from '@workbench/components/prompts/prompt-select-dialog';
import {
  OptionHighlightGroup,
  OptionHighlightItem,
  Skeleton,
} from '@workbench/components/ui/react-bits';
import { workbenchMessageOptions } from '@workbench/components/ui/sonner';
import { useReferenceImages } from '@workbench/hooks/use-reference-images';
import { useReferencePaste } from '@workbench/hooks/use-reference-paste';
import { greeting } from '@workbench/lib/greeting';
import { CreateComposer } from '@workbench/pages/create/components/create-composer';
import { stageCreateDraft } from '@workbench/services/create/draft';
import type { CreateMode } from '@workbench/services/create/logs';
import { imageBlobDimensions, saveImageBlob } from '@workbench/services/image-storage';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useAgentStore } from '@workbench/stores/use-agent-store';
import type { AgentChatImage } from '@workbench/stores/use-agent-chat-store';
import { useAssetStore } from '@workbench/stores/use-asset-store';
import { useConfigStore, useEffectiveConfig } from '@workbench/stores/use-config-store';
import {
  buildCommunityShareCopyText,
  cloneCommunitySnapshotToLocalProject,
  COMMUNITY_CATEGORIES,
  fetchCommunityCanvases,
  recordAndFetchCommunityRemix,
  toggleCommunityCanvasLike,
  type CommunityCanvasItem,
  type CommunitySort,
} from '../community/communityApi';
import { CommunityCanvasDetailDialog } from '../community/CommunityCanvasDetailDialog';
import { CommunityTopologyPreview } from '../community/CommunityTopologyPreview';
import { HaloVideoReplicaPanel } from './HaloVideoReplicaPanel';

type HomeMode = 'canvas' | 'create' | 'replica';
type DirectorRatio = '9:16' | '16:9' | '1:1';

const DIRECTOR_RATIOS: ReadonlyArray<{
  key: DirectorRatio;
  label: string;
  imageSize: string;
}> = [
  { key: '9:16', label: '9:16', imageSize: '864x1536' },
  { key: '16:9', label: '16:9', imageSize: '1536x864' },
  { key: '1:1', label: '1:1', imageSize: '1024x1024' },
];

const SORT_TABS: ReadonlyArray<{ key: CommunitySort; label: string }> = [
  { key: 'featured', label: '精选' },
  { key: 'latest', label: '最新' },
  { key: 'popular', label: '热门' },
  { key: 'mine', label: '我的分享' },
];

function deriveConciseProjectTitle(prompt: string): string {
  const firstClause = prompt
    .replace(/https?:\/\/\S+/g, '')
    .split(/[\n，。！？；：,.!?;:]/)[0]
    ?.trim();
  const base = firstClause || prompt.trim();
  if (!base) return 'AI 分镜画布';
  return Array.from(base).slice(0, 18).join('');
}

export function HaloHomePage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  const createProject = useCanvasStore((s) => s.createProject);
  const config = useEffectiveConfig();
  const updateConfig = useConfigStore((s) => s.updateConfig);
  const openConfigDialog = useConfigStore((s) => s.openConfigDialog);
  const assets = useAssetStore((s) => s.assets);

  const [mode, setMode] = useState<HomeMode>(() =>
    searchParams.get('mode') === 'replica' ? 'replica' : 'canvas',
  );
  const [createType, setCreateType] = useState<CreateMode>('agent');
  const [ratio, setRatio] = useState<DirectorRatio>('9:16');
  const [prompt, setPrompt] = useState('');
  const [attachedImages, setAttachedImages] = useState<AgentChatImage[]>([]);
  const [addingImage, setAddingImage] = useState(false);
  const [preparingCreate, setPreparingCreate] = useState(false);
  const [droppedVideo, setDroppedVideo] = useState<File | null>(null);
  const [promptDialogOpen, setPromptDialogOpen] = useState(false);
  const [assetPickerOpen, setAssetPickerOpen] = useState(false);

  // Community Square State
  const [sortBy, setSortBy] = useState<CommunitySort>('featured');
  const [categoryFilter, setCategoryFilter] = useState<string>('全部');
  const [communityItems, setCommunityItems] = useState<CommunityCanvasItem[]>([]);
  const [loadingCommunity, setLoadingCommunity] = useState(true);
  const [selectedCanvas, setSelectedCanvas] = useState<CommunityCanvasItem | null>(null);
  const [remixingId, setRemixingId] = useState('');

  const directorFileRef = useRef<HTMLInputElement>(null);
  const pageSignal = useRef(new AbortController());
  const pageAbort = () => pageSignal.current.signal;
  const {
    references,
    setReferences,
    acceptReferences,
    addReferenceFiles,
    pasteReferenceImages,
    readReference,
  } = useReferenceImages(undefined, { registerAssets: true });

  useReferencePaste(
    (files) => {
      if (mode === 'create') void addReferenceFiles(files, pageAbort());
      else void handleDirectorFilesAdded(files);
    },
    () => {
      if (mode === 'create') void pasteReferenceImages(pageAbort());
    },
  );

  useEffect(() => {
    const controller = new AbortController();
    pageSignal.current = controller;
    return () => controller.abort();
  }, []);

  useEffect(() => {
    if (searchParams.get('mode') === 'replica') {
      setMode('replica');
    }
    const anchorId = searchParams.get('anchor');
    if (anchorId) {
      const found = assets.find((a) => a.id === anchorId && a.kind === 'image');
      if (found && found.kind === 'image') {
        setMode('canvas');
        setAttachedImages((prev) =>
          prev.some((img) => img.storageKey === found.data.storageKey)
            ? prev
            : [
                ...prev,
                {
                  storageKey: found.data.storageKey,
                  name: found.title || '视觉锚点',
                  width: found.data.width || 1024,
                  height: found.data.height || 1024,
                  bytes: found.data.bytes || 0,
                  mimeType: found.data.mimeType || 'image/png',
                },
              ],
        );
        const next = new URLSearchParams(searchParams);
        next.delete('anchor');
        setSearchParams(next, { replace: true });
      }
    }
  }, [assets, searchParams, setSearchParams]);

  const loadCommunityFeed = useCallback(async () => {
    setLoadingCommunity(true);
    try {
      const res = await fetchCommunityCanvases({
        sort: sortBy,
        category: categoryFilter,
        page: 1,
        pageSize: 30,
      });
      setCommunityItems(res.list ?? []);
    } catch {
      setCommunityItems([]);
    } finally {
      setLoadingCommunity(false);
    }
  }, [categoryFilter, sortBy]);

  useEffect(() => {
    void loadCommunityFeed();
  }, [loadCommunityFeed]);

  useEffect(() => {
    const onUpdated = () => {
      void loadCommunityFeed();
    };
    window.addEventListener('halocanvas:community-updated', onUpdated);
    return () => window.removeEventListener('halocanvas:community-updated', onUpdated);
  }, [loadCommunityFeed]);

  const handleDirectorFilesAdded = async (files: File[]) => {
    if (!files.length) return;
    const videoFile = files.find(
      (f) => f.type.startsWith('video/') || /\.(mp4|mov|webm|mkv)$/i.test(f.name),
    );
    if (videoFile) {
      setDroppedVideo(videoFile);
      setMode('replica');
      return;
    }
    const imageFiles = files.filter((f) => f.type.startsWith('image/'));
    if (!imageFiles.length) return;
    setAddingImage(true);
    try {
      const nextImgs: AgentChatImage[] = [];
      for (const file of imageFiles.slice(0, 4)) {
        const dims = await imageBlobDimensions(file);
        const storageKey = await saveImageBlob(file);
        nextImgs.push({
          storageKey,
          name: file.name,
          width: dims.width,
          height: dims.height,
          bytes: file.size,
          mimeType: file.type || 'image/png',
        });
      }
      setAttachedImages((prev) => [...prev, ...nextImgs].slice(0, 4));
    } catch {
      toast.error('参考图读取失败，请重试');
    } finally {
      setAddingImage(false);
    }
  };

  const handleInsertPickedAsset = async (payload: CanvasAssetInput) => {
    if (payload.kind === 'text') {
      setPrompt(payload.content);
      return;
    }
    if (payload.kind === 'image') {
      if (mode === 'create') {
        await acceptReferences(
          [
            {
              id: nanoid(),
              name: payload.title,
              type: payload.mimeType,
              dataUrl: payload.url,
              storageKey: payload.storageKey,
            },
          ],
          pageAbort(),
          'append',
        );
      } else if (payload.storageKey) {
        setAttachedImages((prev) =>
          prev.some((img) => img.storageKey === payload.storageKey)
            ? prev
            : [
                ...prev,
                {
                  storageKey: payload.storageKey!,
                  name: payload.title || '参考图',
                  width: 1024,
                  height: 1024,
                  bytes: 0,
                  mimeType: payload.mimeType || 'image/png',
                },
              ].slice(0, 4),
        );
      }
      return;
    }
    toast.warning('当前输入框支持插入文本或图片资产', workbenchMessageOptions.warning);
  };

  const handleStartSingleCreate = async () => {
    const text = prompt.trim();
    if (!text || preparingCreate) return;
    setPreparingCreate(true);
    try {
      const files: File[] = [];
      for (const item of references) {
        const blob = await readReference(item, pageAbort());
        files.push(new File([blob], item.name, { type: item.type || 'image/png' }));
      }
      stageCreateDraft({ type: createType, files });
      navigate(`/create?prompt=${encodeURIComponent(text)}&type=${createType}&run=1`);
    } catch {
      if (!pageAbort().aborted) {
        toast.error('参考图暂时无法带入创作页，请重试。', workbenchMessageOptions.error);
      }
    } finally {
      if (!pageAbort().aborted) setPreparingCreate(false);
    }
  };

  const handleStartDirectorCanvas = () => {
    const cleanPrompt = prompt.trim();
    if (!cleanPrompt && attachedImages.length === 0) return;

    if (/^https?:\/\/\S+/i.test(cleanPrompt) && cleanPrompt.split(/\s+/).length === 1) {
      setMode('replica');
      toast.info('已识别到视频链接，可在拆镜面板直接导入还原画布');
      return;
    }

    if (!config.textModel) {
      openConfigDialog(false, 'builtin:channels');
      toast.info('请先在模型渠道中选择可用的文本编剧模型');
      return;
    }

    const ratioSpec = DIRECTOR_RATIOS.find((r) => r.key === ratio) ?? DIRECTOR_RATIOS[0];
    const projectTitle = deriveConciseProjectTitle(cleanPrompt || '视觉锚点分镜');
    const projectId = createProject(projectTitle);

    const anchorHint =
      attachedImages.length > 0
        ? `已附带 ${attachedImages.length} 张角色/商品参考图，请先将其放置为左侧基准一致性锚点节点，并从该锚点连线扇出后续各镜头节点。`
        : '请先在画布左侧建立核心角色或商品一致性锚点图节点（并触发图像生成），再连线扇出各分镜首帧与动态视频节点。';

    const directorPrompt = [
      `请作为无限画布分镜导演，围绕以下需求自动在画布中搭建并生成分镜工作流（画幅比例 ${ratioSpec.key}，推荐尺寸 ${ratioSpec.imageSize}）：`,
      cleanPrompt || '基于所附参考图延展 3 个连续叙事分镜与配音',
      anchorHint,
    ].join('\n\n');

    useAgentStore.getState().setPendingTask({
      projectId,
      prompt: directorPrompt,
      images: attachedImages.length > 0 ? attachedImages : undefined,
      autoRun: true,
    });

    navigate(`/canvas/${encodeURIComponent(projectId)}`);
  };

  const handleToggleLike = async (target: CommunityCanvasItem) => {
    const optimisticLiked = !target.liked_by_me;
    const optimisticCount = Math.max(0, target.like_count + (optimisticLiked ? 1 : -1));
    const applyPatch = (list: CommunityCanvasItem[]) =>
      list.map((it) =>
        it.id === target.id
          ? { ...it, liked_by_me: optimisticLiked, like_count: optimisticCount }
          : it,
      );
    setCommunityItems(applyPatch);
    setSelectedCanvas((curr) =>
      curr && curr.id === target.id
        ? { ...curr, liked_by_me: optimisticLiked, like_count: optimisticCount }
        : curr,
    );

    try {
      const res = await toggleCommunityCanvasLike(target.id);
      setCommunityItems((list) =>
        list.map((it) =>
          it.id === target.id ? { ...it, liked_by_me: res.liked, like_count: res.like_count } : it,
        ),
      );
      setSelectedCanvas((curr) =>
        curr && curr.id === target.id
          ? { ...curr, liked_by_me: res.liked, like_count: res.like_count }
          : curr,
      );
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '点赞失败');
      void loadCommunityFeed();
    }
  };

  const handleRemix = async (target: CommunityCanvasItem) => {
    if (remixingId) return;
    setRemixingId(target.id);
    try {
      const full = await recordAndFetchCommunityRemix(target.id);
      const newProjectId = cloneCommunitySnapshotToLocalProject(full);
      setSelectedCanvas(null);
      toast.success(`已复刻《${full.title}》到本地画布`);
      navigate(`/canvas/${encodeURIComponent(newProjectId)}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '复刻画布失败');
    } finally {
      setRemixingId('');
    }
  };

  const handleQuickCopyShare = async (target: CommunityCanvasItem) => {
    try {
      await navigator.clipboard.writeText(buildCommunityShareCopyText(target));
      toast.success(`分享口令 ${target.share_code} 已复制`);
    } catch {
      toast.info(target.share_code);
    }
  };

  return (
    <main className="thin-scrollbar h-full overflow-y-auto bg-paper text-foreground">
      <div className="mx-auto w-full max-w-6xl px-6 pt-9 pb-16 sm:pt-11">
        {/* Paper & Ink Editorial Greeting + Spring Capsule Mode Switcher */}
        <header className="text-center">
          <h1 className="text-balance text-[26px] font-semibold tracking-[-0.025em] text-foreground sm:text-[28px]">
            {greeting()}，今天想创作什么？
          </h1>

          <div className="mt-5 inline-flex" role="tablist" aria-label="创作方式">
            <OptionHighlightGroup className="inline-flex items-center gap-1 rounded-full bg-tile p-1">
              {(
                [
                  ['canvas', '分镜画布', Clapperboard],
                  ['create', '单品创作', Sparkles],
                  ['replica', '视频拆镜', Scissors],
                ] as const
              ).map(([key, label, Icon]) => {
                const active = mode === key;
                return (
                  <OptionHighlightItem
                    key={key}
                    value={key}
                    selected={active}
                    roundedClassName="rounded-full"
                    onClick={() => setMode(key)}
                    className={cn(
                      'inline-flex h-8 min-w-27 items-center justify-center rounded-full px-4 text-[13px] transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring',
                      active
                        ? 'font-semibold text-foreground'
                        : 'font-medium text-muted-foreground hover:text-foreground',
                    )}
                  >
                    <span className="inline-flex items-center gap-1.5">
                      <Icon className="size-3.5 shrink-0" />
                      <span>{label}</span>
                    </span>
                  </OptionHighlightItem>
                );
              })}
            </OptionHighlightGroup>
          </div>
        </header>

        {/* Unified Borderless Paper-Card Composer */}
        <section className="mt-6" aria-label="开始创作">
          {mode === 'replica' ? (
            <div className="mx-auto max-w-[960px]">
              <HaloVideoReplicaPanel initialVideoFile={droppedVideo} />
            </div>
          ) : mode === 'create' ? (
            <CreateComposer
              inline
              type={createType}
              onTypeChange={setCreateType}
              prompt={prompt}
              onPromptChange={setPrompt}
              references={references}
              running={preparingCreate}
              config={config}
              updateConfig={updateConfig}
              onGenerate={() => void handleStartSingleCreate()}
              onAddFiles={(files) => void addReferenceFiles(files, pageAbort())}
              onRemoveReference={(id) =>
                setReferences((items) => items.filter((item) => item.id !== id))
              }
              onPreviewReference={() => {}}
              onOpenPrompts={() => setPromptDialogOpen(true)}
              onOpenAssets={() => setAssetPickerOpen(true)}
              openConfigDialog={openConfigDialog}
            />
          ) : (
            <div
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                e.preventDefault();
                void handleDirectorFilesAdded(Array.from(e.dataTransfer.files));
              }}
              className="ui-panel mx-auto max-w-[960px] px-4 pt-3.5 pb-3 transition-shadow focus-within:ring-3 focus-within:ring-ring/14 sm:px-5"
            >
              {attachedImages.length > 0 ? (
                <div className="mb-2 flex items-center gap-2.5 overflow-x-auto pb-1">
                  {attachedImages.map((img) => (
                    <div
                      key={img.storageKey}
                      className="group relative size-14 shrink-0 overflow-hidden rounded-[10px] bg-tile"
                    >
                      <ImageThumbnail
                        storageKey={img.storageKey}
                        alt={img.name}
                        className="size-full object-cover"
                      />
                      <button
                        type="button"
                        aria-label="移除参考图"
                        onClick={() =>
                          setAttachedImages((prev) =>
                            prev.filter((item) => item.storageKey !== img.storageKey),
                          )
                        }
                        className="absolute top-1 right-1 cursor-pointer rounded-full bg-card/92 p-1 text-foreground opacity-0 shadow-xs transition group-hover:opacity-100 focus-visible:opacity-100"
                      >
                        <X className="size-3" />
                      </button>
                    </div>
                  ))}

                  {attachedImages.length < 4 ? (
                    <button
                      type="button"
                      disabled={addingImage}
                      onClick={() => directorFileRef.current?.click()}
                      aria-label="继续添加参考锚点图"
                      className="grid size-14 shrink-0 cursor-pointer place-items-center rounded-[10px] bg-tile text-muted-foreground transition-colors hover:bg-tile-hover hover:text-foreground"
                    >
                      {addingImage ? (
                        <LoaderCircle className="size-4 animate-spin" />
                      ) : (
                        <Plus className="size-4" />
                      )}
                    </button>
                  ) : null}
                </div>
              ) : null}

              <textarea
                rows={3}
                value={prompt}
                onChange={(e) => setPrompt(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    handleStartDirectorCanvas();
                  }
                }}
                placeholder="描述你的短片主题、角色与镜头节奏，或拖入参考图 / 视频，AI 导演将自动在无限画布中建立一致性锚点与分镜连线…"
                className="w-full resize-none bg-transparent px-1 py-1 text-sm leading-6 text-foreground placeholder:text-muted-foreground/75 outline-none"
              />

              <div className="mt-2 flex flex-wrap items-center gap-2 border-t border-site-line pt-2.5">
                <ModelPicker
                  config={config}
                  value={config.textModel}
                  capability="text"
                  onChange={(model) => updateConfig('textModel', model)}
                  className="min-w-[9.5rem] max-w-[230px]"
                  onMissingConfig={() => openConfigDialog(false)}
                />

                <OptionHighlightGroup className="inline-flex items-center gap-0.5 rounded-full bg-tile p-0.5">
                  {DIRECTOR_RATIOS.map((r) => (
                    <OptionHighlightItem
                      key={r.key}
                      value={r.key}
                      selected={ratio === r.key}
                      roundedClassName="rounded-full"
                      onClick={() => setRatio(r.key)}
                      className={cn(
                        'h-7 rounded-full px-3 text-xs tabular-nums transition-colors',
                        ratio === r.key
                          ? 'font-semibold text-foreground'
                          : 'text-muted-foreground hover:text-foreground',
                      )}
                    >
                      {r.label}
                    </OptionHighlightItem>
                  ))}
                </OptionHighlightGroup>

                <Button
                  type="button"
                  variant="secondary"
                  size="xs"
                  disabled={addingImage}
                  onClick={() => directorFileRef.current?.click()}
                  title="上传角色/商品锚点图，或拖入本地视频自动拆镜"
                >
                  {addingImage ? (
                    <LoaderCircle className="size-3.5 animate-spin" />
                  ) : (
                    <ImagePlus className="size-3.5" />
                  )}
                  <span>参考锚点</span>
                </Button>

                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        className="rounded-full text-muted-foreground hover:text-foreground"
                        aria-label="提示词库"
                        onClick={() => setPromptDialogOpen(true)}
                      >
                        <BookOpen className="size-4" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>提示词库</TooltipContent>
                  </Tooltip>

                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        className="rounded-full text-muted-foreground hover:text-foreground"
                        aria-label="选择资产或角色锚点"
                        onClick={() => setAssetPickerOpen(true)}
                      >
                        <FolderPlus className="size-4" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>我的资产与锚点</TooltipContent>
                  </Tooltip>
                </TooltipProvider>

                <Button
                  type="button"
                  size="sm"
                  className="ml-auto shrink-0 gap-1.5"
                  disabled={!prompt.trim() && attachedImages.length === 0}
                  onClick={handleStartDirectorCanvas}
                  aria-label="生成分镜画布"
                >
                  <Send className="size-3.5" />
                  <span>生成画布</span>
                </Button>
              </div>

              <input
                ref={directorFileRef}
                type="file"
                accept="image/*,video/*"
                multiple
                className="hidden"
                onChange={(e) => {
                  if (e.target.files) void handleDirectorFilesAdded(Array.from(e.target.files));
                  e.target.value = '';
                }}
              />
            </div>
          )}
        </section>

        {/* Interactive Community Canvas Square */}
        <section className="mt-12 space-y-5" aria-labelledby="community-square-heading">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-site-line pb-3.5">
            <div className="flex flex-wrap items-center gap-3.5">
              <h2
                id="community-square-heading"
                className="text-base font-semibold tracking-tight text-foreground"
              >
                画布社区
              </h2>

              <OptionHighlightGroup className="inline-flex items-center gap-0.5 rounded-full bg-tile p-0.5">
                {SORT_TABS.map((tab) => {
                  const active = sortBy === tab.key;
                  return (
                    <OptionHighlightItem
                      key={tab.key}
                      value={tab.key}
                      selected={active}
                      roundedClassName="rounded-full"
                      onClick={() => setSortBy(tab.key)}
                      className={cn(
                        'rounded-full px-3 py-1 text-xs transition-colors',
                        active
                          ? 'font-semibold text-foreground'
                          : 'text-muted-foreground hover:text-foreground',
                      )}
                    >
                      {tab.label}
                    </OptionHighlightItem>
                  );
                })}
              </OptionHighlightGroup>
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              {(['全部', ...COMMUNITY_CATEGORIES] as const).map((cat) => {
                const active = categoryFilter === cat;
                return (
                  <button
                    key={cat}
                    type="button"
                    onClick={() => setCategoryFilter(cat)}
                    className={cn(
                      'cursor-pointer rounded-full px-3 py-1 text-xs transition-colors',
                      active
                        ? 'bg-primary font-medium text-primary-foreground'
                        : 'bg-tile text-muted-foreground hover:bg-tile-hover hover:text-foreground',
                    )}
                  >
                    {cat}
                  </button>
                );
              })}

              <button
                type="button"
                onClick={() => window.dispatchEvent(new CustomEvent('halocanvas:open-quick-jump'))}
                className="inline-flex cursor-pointer items-center gap-1 rounded-full bg-tile px-3 py-1 text-xs text-muted-foreground transition-colors hover:bg-tile-hover hover:text-foreground"
              >
                <Search className="size-3" />
                <span>口令打开</span>
              </button>
            </div>
          </div>

          {loadingCommunity ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {Array.from({ length: 6 }, (_, idx) => (
                <Skeleton key={idx} className="aspect-[4/3] rounded-[15px] bg-tile" />
              ))}
            </div>
          ) : communityItems.length > 0 ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {communityItems.map((item) => (
                <article
                  key={item.id}
                  className="group ui-panel flex flex-col justify-between overflow-hidden transition-transform duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] hover:-translate-y-0.5 motion-reduce:transition-none motion-reduce:hover:translate-y-0"
                >
                  <div>
                    <button
                      type="button"
                      onClick={() => setSelectedCanvas(item)}
                      className="relative block aspect-[16/10] w-full cursor-pointer overflow-hidden bg-tile text-left"
                    >
                      {item.cover_url ? (
                        <img
                          src={item.cover_url}
                          alt={item.title}
                          loading="lazy"
                          className="size-full object-cover transition-transform duration-300 group-hover:scale-[1.018]"
                        />
                      ) : (
                        <CommunityTopologyPreview
                          nodes={item.preview_nodes ?? []}
                          edges={item.preview_edges ?? []}
                          className="size-full"
                        />
                      )}
                      <span className="absolute right-2.5 bottom-2.5 rounded-full bg-card/90 px-2.5 py-0.5 text-[11px] tabular-nums text-foreground backdrop-blur-[6px]">
                        {`${item.aspect_ratio} · ${item.node_count} 节点`}
                      </span>
                    </button>

                    <div className="px-4 pt-3.5">
                      <button
                        type="button"
                        onClick={() => setSelectedCanvas(item)}
                        className="block w-full cursor-pointer text-left"
                      >
                        <h3 className="truncate text-sm font-semibold text-foreground">
                          {item.title}
                        </h3>
                        <p className="mt-1 line-clamp-1 text-xs text-muted-foreground">
                          {item.summary || `${item.category} · ${item.connection_count} 条连线`}
                        </p>
                      </button>
                    </div>
                  </div>

                  <div className="mt-3 flex items-center justify-between gap-2 px-4 pb-3.5 pt-1">
                    <span className="min-w-0 truncate text-xs text-muted-foreground">
                      @{item.author_name}
                    </span>

                    <div className="flex shrink-0 items-center gap-1">
                      <button
                        type="button"
                        aria-label="点赞"
                        onClick={() => void handleToggleLike(item)}
                        className={cn(
                          'inline-flex h-7 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs transition-colors',
                          item.liked_by_me
                            ? 'bg-destructive/10 text-destructive'
                            : 'text-muted-foreground hover:bg-tile hover:text-foreground',
                        )}
                      >
                        <Heart className={cn('size-3.5', item.liked_by_me && 'fill-current')} />
                        <span className="tabular-nums">{item.like_count}</span>
                      </button>

                      <button
                        type="button"
                        aria-label="查看评论"
                        onClick={() => setSelectedCanvas(item)}
                        className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                      >
                        <MessageCircle className="size-3.5" />
                        <span className="tabular-nums">{item.comment_count}</span>
                      </button>

                      <button
                        type="button"
                        aria-label="复制分享口令"
                        title={`复制分享口令 (${item.share_code})`}
                        onClick={() => void handleQuickCopyShare(item)}
                        className="inline-flex size-7 cursor-pointer items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                      >
                        <Share2 className="size-3.5" />
                      </button>

                      <button
                        type="button"
                        disabled={remixingId === item.id}
                        onClick={() => void handleRemix(item)}
                        className="ml-0.5 inline-flex h-7 cursor-pointer items-center gap-1 rounded-full bg-tile px-3 text-xs font-medium text-foreground transition-colors hover:bg-primary hover:text-primary-foreground disabled:opacity-50"
                      >
                        {remixingId === item.id ? (
                          <LoaderCircle className="size-3 animate-spin" />
                        ) : (
                          <CopyPlus className="size-3" />
                        )}
                        <span>做同款</span>
                      </button>
                    </div>
                  </div>
                </article>
              ))}
            </div>
          ) : (
            <div className="ui-tile py-14 text-center">
              <p className="text-sm text-muted-foreground">
                {sortBy === 'mine'
                  ? '你还没有分享过画布。在任意画布右上角点击「导出与分享 → 分享到社区」即可发布。'
                  : '当前筛选下暂无共享画布'}
              </p>
              {sortBy === 'mine' ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="mt-4 bg-card hover:bg-card/85"
                  onClick={() => navigate('/canvas')}
                >
                  去我的画布选择分享
                </Button>
              ) : null}
            </div>
          )}
        </section>
      </div>

      <CommunityCanvasDetailDialog
        item={selectedCanvas}
        onClose={() => setSelectedCanvas(null)}
        onToggleLike={(target) => void handleToggleLike(target)}
        onRemix={(target) => void handleRemix(target)}
        onCommentCountChange={(canvasId, count) => {
          setCommunityItems((list) =>
            list.map((it) => (it.id === canvasId ? { ...it, comment_count: count } : it)),
          );
          setSelectedCanvas((curr) =>
            curr && curr.id === canvasId ? { ...curr, comment_count: count } : curr,
          );
        }}
        onDeleted={(canvasId) => {
          setCommunityItems((list) => list.filter((it) => it.id !== canvasId));
        }}
        remixingId={remixingId}
      />

      <PromptSelectDialog
        open={promptDialogOpen}
        onOpenChange={setPromptDialogOpen}
        onSelect={setPrompt}
      />
      <AssetPickerModal
        open={assetPickerOpen}
        parentSignal={pageSignal.current.signal}
        onInsert={(asset) => void handleInsertPickedAsset(asset)}
        onClose={() => setAssetPickerOpen(false)}
      />
    </main>
  );
}
