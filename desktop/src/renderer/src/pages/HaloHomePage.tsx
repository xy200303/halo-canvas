import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowRight,
  Clapperboard,
  CopyPlus,
  Film,
  ImagePlus,
  LayoutGrid,
  LoaderCircle,
  Sparkles,
  UserRoundCheck,
  Wand2,
  X,
} from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from '@infinite-canvas/plugin-sdk/ui/popover';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { ImageThumbnail } from '@workbench/components/image-thumbnail';
import { ModelPicker } from '@workbench/components/model-picker';
import { greeting } from '@workbench/lib/greeting';
import { imageBlobDimensions, saveImageBlob } from '@workbench/services/image-storage';
import type { CreateMode } from '@workbench/services/create/logs';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useAgentStore } from '@workbench/stores/use-agent-store';
import type { AgentChatImage } from '@workbench/stores/use-agent-chat-store';
import { useAssetStore } from '@workbench/stores/use-asset-store';
import { useConfigStore } from '@workbench/stores/use-config-store';
import { toast } from 'sonner';
import {
  cloneWorkflowTemplateToCanvas,
  HALO_WORKFLOW_TEMPLATES,
  type HaloWorkflowTemplate,
} from './haloWorkflowTemplates';
import { HaloVideoReplicaPanel } from './HaloVideoReplicaPanel';

type HomeCreationMode = 'director' | 'quick' | 'replica';
type DirectorRatio = '9:16' | '16:9' | '1:1';
type TemplateCategoryFilter = '全部' | HaloWorkflowTemplate['category'];

const DIRECTOR_RATIOS: ReadonlyArray<{
  key: DirectorRatio;
  label: string;
  imageSize: string;
}> = [
  { key: '9:16', label: '9:16 竖屏', imageSize: '864x1536' },
  { key: '16:9', label: '16:9 横屏', imageSize: '1536x864' },
  { key: '1:1', label: '1:1 方图', imageSize: '1024x1024' },
];

const QUICK_MODES: ReadonlyArray<{
  key: CreateMode;
  label: string;
  capability: 'image' | 'video' | 'audio' | 'text';
  configKey: 'imageModel' | 'videoModel' | 'audioModel' | 'textModel';
  placeholder: string;
}> = [
  {
    key: 'image',
    label: '单张生图',
    capability: 'image',
    configKey: 'imageModel',
    placeholder: '描述画面主体、构图、光影与材质细节，支持拖入参考图…',
  },
  {
    key: 'video',
    label: '单段视频',
    capability: 'video',
    configKey: 'videoModel',
    placeholder: '描述镜头运动、人物动作与环境氛围，支持拖入首帧参考图…',
  },
  {
    key: 'audio',
    label: '配音与配乐',
    capability: 'audio',
    configKey: 'audioModel',
    placeholder: '输入需要合成朗读的口播文案，或描述背景音乐氛围…',
  },
  {
    key: 'agent',
    label: '多轮对话',
    capability: 'text',
    configKey: 'textModel',
    placeholder: '输入创作问题或生成任务，Agent 将生成可确认卡片…',
  },
];

const DIRECTOR_QUICK_SPARKS = [
  '国风冷萃茶 15 秒竖屏广告：冰块微距撞击、琥珀茶汤晕染与晨光竹影落版',
  '赛博悬疑漫剧开场 4 镜：霓虹雨夜天台远景、银发女主回眸特写与瞳孔倒影',
  '极简钛金属降噪耳机展示片：通勤静谧切换、工业转轴滑轨微距与午后书房桌搭',
  '悬疑短剧黄金 3 秒钩子：逆时针跳动的旧怀表、男主惊醒抬头与走廊门缝强光',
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

  const projects = useCanvasStore((s) => s.projects);
  const projectsHydrated = useCanvasStore((s) => s.hydrated);
  const createProject = useCanvasStore((s) => s.createProject);

  const config = useConfigStore((s) => s.config);
  const updateConfig = useConfigStore((s) => s.updateConfig);
  const openConfigDialog = useConfigStore((s) => s.openConfigDialog);

  const assets = useAssetStore((s) => s.assets);

  const [mode, setMode] = useState<HomeCreationMode>(() =>
    searchParams.get('mode') === 'replica' ? 'replica' : 'director',
  );
  const [quickMode, setQuickMode] = useState<CreateMode>('image');
  const [ratio, setRatio] = useState<DirectorRatio>('9:16');
  const [prompt, setPrompt] = useState('');
  const [attachedImages, setAttachedImages] = useState<AgentChatImage[]>([]);
  const [addingImage, setAddingImage] = useState(false);
  const [droppedVideo, setDroppedVideo] = useState<File | null>(null);
  const [templateFilter, setTemplateFilter] = useState<TemplateCategoryFilter>('全部');

  const imageInputRef = useRef<HTMLInputElement>(null);

  // Sync URL `?mode=replica` or `?anchor=<assetId>`
  useEffect(() => {
    if (searchParams.get('mode') === 'replica') {
      setMode('replica');
    }
    const anchorId = searchParams.get('anchor');
    if (anchorId) {
      const found = assets.find((a) => a.id === anchorId && a.kind === 'image');
      if (found && found.kind === 'image') {
        setMode('director');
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

  const anchorAssets = useMemo(
    () => assets.filter((a) => a.kind === 'image' && Boolean(a.metadata?.haloAnchor)),
    [assets],
  );

  // Compact 1-row recent canvases (prioritize canvases that actually have nodes!)
  const recentCanvases = useMemo(() => {
    const nonEmpty = projects.filter((p) => (p.nodes?.length ?? 0) > 0);
    return (nonEmpty.length > 0 ? nonEmpty : projects).slice(0, 3);
  }, [projects]);

  const filteredTemplates = useMemo(
    () =>
      templateFilter === '全部'
        ? HALO_WORKFLOW_TEMPLATES
        : HALO_WORKFLOW_TEMPLATES.filter((t) => t.category === templateFilter),
    [templateFilter],
  );

  const handleFilesAdded = async (files: File[]) => {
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

  const handleAttachAnchorAsset = (assetId: string) => {
    const found = anchorAssets.find((a) => a.id === assetId);
    if (!found || found.kind !== 'image') return;
    setAttachedImages((prev) =>
      prev.some((img) => img.storageKey === found.data.storageKey)
        ? prev
        : [
            ...prev,
            {
              storageKey: found.data.storageKey,
              name: found.title,
              width: found.data.width || 1024,
              height: found.data.height || 1024,
              bytes: found.data.bytes || 0,
              mimeType: found.data.mimeType || 'image/png',
            },
          ].slice(0, 4),
    );
    toast.success(`已挂载一致性锚点：${found.title}`);
  };

  const activeQuickSpec = QUICK_MODES.find((m) => m.key === quickMode) ?? QUICK_MODES[0];
  const looksLikeVideoUrl = /^https?:\/\/\S+/i.test(prompt.trim());

  const handleSubmit = () => {
    const cleanPrompt = prompt.trim();
    if (!cleanPrompt && attachedImages.length === 0) {
      toast.info('请先输入你的短片创意、画面描述，或点击下方同款工作流一键复刻');
      return;
    }

    if (mode === 'quick') {
      if (!config[activeQuickSpec.configKey]) {
        openConfigDialog(false, 'builtin:channels');
        toast.info('请先在模型渠道中配置并选择可用模型');
        return;
      }
      const params = new URLSearchParams({
        type: quickMode,
        prompt: cleanPrompt,
        run: '1',
      });
      navigate(`/create?${params.toString()}`);
      return;
    }

    // Flagship Mode: ChatCanvas AI Director -> Create Canvas + Auto-Open AgentPanel + Auto-Run Tool Calling
    if (!config.textModel) {
      openConfigDialog(false, 'builtin:channels');
      toast.info('请先配置或选择可用的导演文本大模型，AI 导演才能自动为你规划分镜节点');
      return;
    }

    const ratioSpec = DIRECTOR_RATIOS.find((r) => r.key === ratio) ?? DIRECTOR_RATIOS[0];
    updateConfig('size', ratioSpec.imageSize);

    const projectTitle = deriveConciseProjectTitle(cleanPrompt);
    const projectId = createProject(projectTitle);

    const directorBrief = [
      cleanPrompt || '请根据我提供的视觉锚点参考图规划一套高质感商业短片分镜画布。',
      `【画幅与制式要求】全片采用 ${ratioSpec.label}（建议生图尺寸 ${ratioSpec.imageSize}）。请立即按照「锚点先行（Anchor-First）三列工作流拓扑」在画布上铺设分镜总纲脚本卡、角色/商品视觉一致性锚点节点、3~4 个镜头的首帧生图节点与对应图生视频及旁白节点（设 autoRun=false 供我审阅微调后运行）。`,
    ].join('\n\n');

    useAgentStore.getState().setPendingTask({
      projectId,
      prompt: directorBrief,
      images: attachedImages.length > 0 ? attachedImages : undefined,
    });

    navigate(`/canvas/${projectId}`);
  };

  const handleCloneTemplate = (tpl: HaloWorkflowTemplate) => {
    const newProjectId = cloneWorkflowTemplateToCanvas(tpl, config);
    toast.success(`已复刻同款工作流画布：${tpl.title}`);
    navigate(`/canvas/${newProjectId}`);
  };

  return (
    <main className="thin-scrollbar h-full overflow-y-auto bg-background text-foreground">
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-10 px-6 pb-14 pt-10">
        {/* Hero Header + 3-Mode Segmented Switch */}
        <section className="flex flex-col items-center gap-5">
          <div className="text-center">
            <h1 className="text-2xl font-semibold tracking-tight sm:text-[32px]">
              {greeting()}，今天想拍一部什么样的作品？
            </h1>
            <p className="mt-2 text-xs text-muted-foreground sm:text-sm">
              一句话驱动 AI 导演在无限画布自动铺设一致性分镜，或一键复刻行业成熟节点工作流
            </p>
          </div>

          <div
            className="inline-flex flex-wrap items-center rounded-full border border-border bg-foreground/[0.03] p-1"
            role="tablist"
            aria-label="核心创作模式"
          >
            {(
              [
                ['director', 'AI 画布导演', Clapperboard],
                ['replica', '视频拆镜复刻', Film],
                ['quick', '单品快出', Sparkles],
              ] as const
            ).map(([key, label, Icon]) => {
              const active = mode === key;
              return (
                <button
                  key={key}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => setMode(key)}
                  className={cn(
                    'inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full px-4 text-sm transition-colors',
                    active
                      ? 'bg-foreground font-medium text-background shadow-2xs'
                      : 'text-muted-foreground hover:text-foreground',
                  )}
                >
                  <Icon className="size-3.5" />
                  <span>{label}</span>
                </button>
              );
            })}
          </div>

          {/* Super Multimodal Composer OR Inline 4-Stage Video Replica Panel */}
          {mode === 'replica' ? (
            <HaloVideoReplicaPanel
              initialVideoFile={droppedVideo}
              onConsumedInitialVideo={() => setDroppedVideo(null)}
            />
          ) : (
            <div className="w-full max-w-[920px] space-y-3">
              <div
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => {
                  e.preventDefault();
                  void handleFilesAdded(Array.from(e.dataTransfer.files));
                }}
                className="rounded-[24px] border border-border/90 bg-card p-4 shadow-[0_14px_40px_rgba(0,0,0,0.08)] transition-colors focus-within:border-foreground/35"
              >
                {/* Quick Mode Sub-Tabs when in 'quick' mode */}
                {mode === 'quick' ? (
                  <div className="mb-3 flex flex-wrap items-center gap-1.5 border-b border-border/60 pb-2.5">
                    {QUICK_MODES.map((qm) => {
                      const active = quickMode === qm.key;
                      return (
                        <button
                          key={qm.key}
                          type="button"
                          onClick={() => setQuickMode(qm.key)}
                          className={cn(
                            'cursor-pointer rounded-lg px-2.5 py-1 text-xs transition-colors',
                            active
                              ? 'bg-foreground/[0.09] font-medium text-foreground'
                              : 'text-muted-foreground hover:text-foreground',
                          )}
                        >
                          {qm.label}
                        </button>
                      );
                    })}
                  </div>
                ) : null}

                {/* Attached Visual Anchors / Reference Images Strip */}
                {attachedImages.length > 0 ? (
                  <div className="mb-3 flex flex-wrap items-center gap-2.5">
                    {attachedImages.map((img) => (
                      <div
                        key={img.storageKey}
                        className="group relative flex items-center gap-2 rounded-xl border border-border bg-background/80 py-1.5 pl-1.5 pr-2.5 text-xs"
                      >
                        <ImageThumbnail
                          storageKey={img.storageKey}
                          alt={img.name}
                          className="size-10 shrink-0 rounded-lg object-cover"
                        />
                        <div className="max-w-[140px]">
                          <div className="truncate font-medium text-foreground">{img.name}</div>
                          <div className="text-[11px] text-muted-foreground">一致性参考锚点</div>
                        </div>
                        <button
                          type="button"
                          aria-label={`移除 ${img.name}`}
                          onClick={() =>
                            setAttachedImages((prev) =>
                              prev.filter((item) => item.storageKey !== img.storageKey),
                            )
                          }
                          className="ml-1 grid size-5 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-foreground/[0.08] hover:text-foreground"
                        >
                          <X className="size-3" />
                        </button>
                      </div>
                    ))}
                  </div>
                ) : null}

                <textarea
                  value={prompt}
                  onChange={(e) => setPrompt(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                      e.preventDefault();
                      handleSubmit();
                    }
                  }}
                  placeholder={
                    mode === 'director'
                      ? '输入短片创意、广告卖点或故事梗概（可上传产品/主角参考图，或直接拖入本地视频切换拆镜复刻）…'
                      : activeQuickSpec.placeholder
                  }
                  className="min-h-[92px] w-full resize-none bg-transparent px-1 py-1 text-sm leading-6 text-foreground placeholder:text-muted-foreground/75 focus:outline-none"
                />

                {looksLikeVideoUrl && mode === 'director' ? (
                  <div className="mb-2 flex items-center justify-between rounded-xl bg-foreground/[0.04] px-3 py-1.5 text-xs text-muted-foreground">
                    <span>检测到链接内容，若需提取参考视频分镜可切换至视频拆镜模式</span>
                    <button
                      type="button"
                      onClick={() => setMode('replica')}
                      className="cursor-pointer font-medium text-foreground hover:underline"
                    >
                      切换到视频拆镜复刻 →
                    </button>
                  </div>
                ) : null}

                {/* Composer Bottom Control Bar: Reference Upload + Anchor Picker + Real ModelPicker + Ratio + Primary Submit */}
                <div className="mt-2 flex flex-wrap items-center justify-between gap-2 border-t border-border/60 pt-3">
                  <div className="flex flex-wrap items-center gap-2">
                    <input
                      ref={imageInputRef}
                      type="file"
                      accept="image/*,video/*"
                      multiple
                      className="hidden"
                      onChange={(e) => {
                        const list = Array.from(e.target.files ?? []);
                        e.target.value = '';
                        void handleFilesAdded(list);
                      }}
                    />

                    <Button
                      type="button"
                      variant="outline"
                      size="xs"
                      disabled={addingImage}
                      onClick={() => imageInputRef.current?.click()}
                      title="添加角色/商品参考图，或拖入本地对标视频"
                      className="rounded-full"
                    >
                      {addingImage ? (
                        <LoaderCircle className="size-3.5 animate-spin" />
                      ) : (
                        <ImagePlus className="size-3.5" />
                      )}
                      <span>参考图</span>
                    </Button>

                    {mode === 'director' ? (
                      <Popover>
                        <PopoverTrigger asChild>
                          <Button
                            type="button"
                            variant="outline"
                            size="xs"
                            className="rounded-full"
                          >
                            <UserRoundCheck className="size-3.5" />
                            <span>角色/商品锚点</span>
                          </Button>
                        </PopoverTrigger>
                        <PopoverContent align="start" side="bottom" className="w-72 p-3">
                          <div className="flex items-center justify-between pb-2">
                            <span className="text-xs font-semibold">选择已固化一致性锚点</span>
                            <Link
                              to="/assets?tab=anchors"
                              className="text-[11px] text-muted-foreground hover:text-foreground"
                            >
                              管理锚点 →
                            </Link>
                          </div>
                          {anchorAssets.length > 0 ? (
                            <div className="max-h-52 space-y-1.5 overflow-y-auto">
                              {anchorAssets.map((a) => (
                                <button
                                  key={a.id}
                                  type="button"
                                  onClick={() => handleAttachAnchorAsset(a.id)}
                                  className="flex w-full cursor-pointer items-center justify-between rounded-lg px-2.5 py-2 text-left text-xs transition-colors hover:bg-foreground/[0.06]"
                                >
                                  <span className="truncate font-medium">{a.title}</span>
                                  <span className="shrink-0 text-[11px] text-muted-foreground">
                                    挂载
                                  </span>
                                </button>
                              ))}
                            </div>
                          ) : (
                            <p className="py-3 text-center text-xs text-muted-foreground">
                              暂无已保存的角色或商品锚点，可在「资产与音色 → 角色与商品锚点」中创建。
                            </p>
                          )}
                        </PopoverContent>
                      </Popover>
                    ) : null}

                    {/* Real Model Selector */}
                    <ModelPicker
                      config={config}
                      value={
                        mode === 'director'
                          ? config.textModel
                          : config[activeQuickSpec.configKey] || config.model
                      }
                      capability={mode === 'director' ? 'text' : activeQuickSpec.capability}
                      onChange={(nextModel) =>
                        updateConfig(
                          mode === 'director' ? 'textModel' : activeQuickSpec.configKey,
                          nextModel,
                        )
                      }
                      className="max-w-[230px] min-w-[9.5rem]"
                      onMissingConfig={() => openConfigDialog(false, 'builtin:channels')}
                    />

                    {/* Aspect Ratio Pill in Director Mode */}
                    {mode === 'director' ? (
                      <div
                        className="inline-flex items-center rounded-full border border-border bg-foreground/[0.03] p-0.5"
                        role="group"
                        aria-label="分镜画幅比例"
                      >
                        {DIRECTOR_RATIOS.map((r) => (
                          <button
                            key={r.key}
                            type="button"
                            onClick={() => setRatio(r.key)}
                            className={cn(
                              'cursor-pointer rounded-full px-2.5 py-1 text-xs transition-colors',
                              ratio === r.key
                                ? 'bg-background font-medium text-foreground shadow-2xs'
                                : 'text-muted-foreground hover:text-foreground',
                            )}
                          >
                            {r.label}
                          </button>
                        ))}
                      </div>
                    ) : null}
                  </div>

                  <Button
                    type="button"
                    onClick={handleSubmit}
                    className="rounded-full px-4"
                  >
                    <Wand2 className="size-3.5" />
                    <span>
                      {mode === 'director' ? 'AI 规划并生成画布' : `立即开始${activeQuickSpec.label}`}
                    </span>
                  </Button>
                </div>
              </div>

              {/* Prompt Quick Sparks */}
              {mode === 'director' ? (
                <div className="flex flex-wrap items-center justify-center gap-2 pt-0.5">
                  {DIRECTOR_QUICK_SPARKS.map((spark) => (
                    <button
                      key={spark}
                      type="button"
                      onClick={() => setPrompt(spark)}
                      className="max-w-full cursor-pointer truncate rounded-full border border-border/70 bg-foreground/[0.02] px-3 py-1 text-xs text-muted-foreground transition-colors hover:border-foreground/25 hover:bg-foreground/[0.05] hover:text-foreground"
                    >
                      {spark}
                    </button>
                  ))}
                </div>
              ) : null}
            </div>
          )}

          {/* Compact 1-Row Recent Canvases Strip (Replaces Duplicate Half-Screen Project Grid) */}
          {projectsHydrated && recentCanvases.length > 0 ? (
            <div className="flex w-full max-w-[920px] flex-wrap items-center justify-between gap-2 rounded-2xl border border-border/60 bg-foreground/[0.02] px-4 py-2.5 text-xs">
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="shrink-0 font-medium text-muted-foreground">继续最近创作：</span>
                {recentCanvases.map((proj) => (
                  <Link
                    key={proj.id}
                    to={`/canvas/${encodeURIComponent(proj.id)}`}
                    className="inline-flex max-w-[200px] items-center gap-1.5 rounded-lg border border-border/80 bg-background px-2.5 py-1 text-foreground transition-colors hover:border-foreground/30"
                  >
                    <LayoutGrid className="size-3 shrink-0 text-muted-foreground" />
                    <span className="truncate font-medium">{proj.title || '未命名画布'}</span>
                    <span className="shrink-0 tabular-nums text-[11px] text-muted-foreground">
                      {`${proj.nodes?.length ?? 0} 节点`}
                    </span>
                  </Link>
                ))}
              </div>
              <Link
                to="/canvas"
                className="inline-flex shrink-0 items-center gap-1 text-muted-foreground transition-colors hover:text-foreground"
              >
                <span>全部画布 ({projects.length})</span>
                <ArrowRight className="size-3.5" />
              </Link>
            </div>
          ) : null}
        </section>

        {/* Bottom Plaza: LibTV / TapNow Style One-Click Remix Canvas Workflow Gallery */}
        <section className="space-y-5">
          <div className="flex flex-wrap items-end justify-between gap-3 border-b border-border/70 pb-4">
            <div>
              <h2 className="text-lg font-semibold tracking-tight">同款分镜工作流广场</h2>
              <p className="mt-1 text-xs text-muted-foreground">
                每套模板均内置完整「角色/商品一致性锚点 ➔ 分镜首帧生图 ➔ 图生视频与配音」连线拓扑，一键复刻进画布替换首张参考图即可出片
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-1.5" role="tablist" aria-label="工作流行业分类">
              {(['全部', '电商广告', '短剧漫剧', '真人口播', '品牌视觉'] as const).map((cat) => {
                const active = templateFilter === cat;
                return (
                  <button
                    key={cat}
                    type="button"
                    role="tab"
                    aria-selected={active}
                    onClick={() => setTemplateFilter(cat)}
                    className={cn(
                      'cursor-pointer rounded-lg px-3 py-1.5 text-xs transition-colors',
                      active
                        ? 'bg-foreground font-medium text-background'
                        : 'bg-foreground/[0.04] text-muted-foreground hover:bg-foreground/[0.08] hover:text-foreground',
                    )}
                  >
                    {cat}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {filteredTemplates.map((tpl) => (
              <article
                key={tpl.id}
                className="group flex flex-col justify-between overflow-hidden rounded-2xl border border-border bg-card transition-colors hover:border-foreground/30"
              >
                <div>
                  {/* Visual Node Topology Mini-Blueprint Header */}
                  <div
                    className={cn(
                      'relative border-b border-border/60 bg-gradient-to-br p-4',
                      tpl.accentGradient,
                    )}
                  >
                    <div className="flex items-center justify-between gap-2 text-[11px]">
                      <span className="rounded-md bg-background/85 px-2 py-0.5 font-medium text-foreground backdrop-blur-xs">
                        {tpl.category}
                      </span>
                      <span className="rounded-md bg-background/75 px-2 py-0.5 tabular-nums text-muted-foreground backdrop-blur-xs">
                        {`${tpl.ratioLabel} · ${tpl.durationBadge}`}
                      </span>
                    </div>

                    {/* Node Pipeline Diagram Preview */}
                    <div className="mt-4 flex items-center justify-between gap-1.5 rounded-xl border border-border/70 bg-background/85 px-3 py-2.5 text-[11px] backdrop-blur-xs">
                      <div className="min-w-0">
                        <div className="font-medium text-foreground">1. 一致性锚点</div>
                        <div className="truncate text-[10px] text-muted-foreground">
                          锁定主体与影调
                        </div>
                      </div>
                      <ArrowRight className="size-3 shrink-0 text-muted-foreground/70" />
                      <div className="min-w-0">
                        <div className="font-medium text-foreground">
                          {`2. ${tpl.shots.length} 镜首帧`}
                        </div>
                        <div className="truncate text-[10px] text-muted-foreground">
                          扇出连线生图
                        </div>
                      </div>
                      <ArrowRight className="size-3 shrink-0 text-muted-foreground/70" />
                      <div className="min-w-0">
                        <div className="font-medium text-foreground">3. 运镜+配音</div>
                        <div className="truncate text-[10px] text-muted-foreground">
                          口播对轨成片
                        </div>
                      </div>
                    </div>
                  </div>

                  <div className="space-y-2.5 p-4">
                    <h3 className="text-base font-semibold tracking-tight text-foreground">
                      {tpl.title}
                    </h3>
                    <p className="line-clamp-2 text-xs leading-5 text-muted-foreground">
                      {tpl.summary}
                    </p>

                    <div className="space-y-1 pt-1">
                      {tpl.shots.slice(0, 3).map((s) => (
                        <div
                          key={s.title}
                          className="flex items-center justify-between gap-2 rounded-lg bg-foreground/[0.03] px-2.5 py-1 text-[11px]"
                        >
                          <span className="truncate font-medium text-foreground/90">{s.title}</span>
                          <span className="shrink-0 text-muted-foreground">{s.scaleAndCamera}</span>
                        </div>
                      ))}
                    </div>
                  </div>
                </div>

                <div className="flex items-center gap-2 border-t border-border/60 p-4 pt-3">
                  <Button
                    type="button"
                    size="sm"
                    className="flex-1"
                    onClick={() => handleCloneTemplate(tpl)}
                  >
                    <CopyPlus className="size-3.5" />
                    <span>一键复刻画布</span>
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => {
                      setMode('director');
                      setRatio(tpl.ratioLabel.startsWith('16:9') ? '16:9' : '9:16');
                      setPrompt(`${tpl.title}：${tpl.summary}`);
                      window.scrollTo({ top: 0, behavior: 'smooth' });
                    }}
                  >
                    <span>改写剧本</span>
                  </Button>
                </div>
              </article>
            ))}
          </div>
        </section>
      </div>
    </main>
  );
}
