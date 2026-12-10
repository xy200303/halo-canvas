import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlertCircle,
  Clapperboard,
  Film,
  Link2,
  LoaderCircle,
  Sparkles,
  Upload,
  Wand2,
} from 'lucide-react';
function uid(len = 10): string {
  return crypto.randomUUID().replace(/-/g, '').slice(0, len);
}
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Input } from '@infinite-canvas/plugin-sdk/ui/input';
import type { CanvasAgentOp } from '@infinite-canvas/shared/canvas/tools/types';
import { ModelPicker } from '@workbench/components/model-picker';
import { prepareCanvasAgentOps } from '@workbench/lib/canvas/canvas-agent-ops';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useConfigStore, type AiConfig } from '@workbench/stores/use-config-store';
import { haloLocalApi, haloLocalUploadBinary } from '../api/client';

export interface AnalyzedShotItem {
  shotIndex: number;
  startSec: number;
  endSec: number;
  durationSec: number;
  keyframeStorageKey: string;
  shotScale: string;
  cameraMove: string;
  adaptedImagePrompt: string;
  adaptedVideoPrompt: string;
  adaptedVoiceover: string;
}

interface UploadedReferenceVideo {
  storageKey: string;
  posterStorageKey?: string;
  fileName: string;
  durationMs: number;
  width: number;
  height: number;
  hasAudio: boolean;
}

function materializeReplicaToCanvas(options: {
  title: string;
  aspectRatio: '9:16' | '16:9' | '1:1';
  adaptationGoal: string;
  transcript: string;
  shots: AnalyzedShotItem[];
  config: AiConfig;
}): string {
  const projectId = uid(12);
  const imageSize =
    options.aspectRatio === '9:16'
      ? '864x1536'
      : options.aspectRatio === '16:9'
        ? '1536x864'
        : '1024x1024';
  const refNatW = options.aspectRatio === '9:16' ? 720 : 1280;
  const refNatH = options.aspectRatio === '9:16' ? 1280 : 720;

  const imageModel = options.config.imageModel || options.config.model || '';
  const videoModel = options.config.videoModel || '';
  const audioModel = options.config.audioModel || '';

  const ops: CanvasAgentOp[] = [
    {
      type: 'add_node',
      id: `text-${uid(8)}`,
      nodeType: 'text',
      title: '拆镜复刻总纲与原片识别摘要',
      position: { x: 80, y: 60 },
      width: 380,
      height: 240,
      metadata: {
        content: [
          `【AI 视频拆镜复刻工程】共 ${options.shots.length} 镜 · 画幅 ${options.aspectRatio}`,
          `• 二创改编方向：${options.adaptationGoal || '保留原片镜头节奏与构图，生成全新原创视觉内容'}`,
          options.transcript ? `• 原片识别台词：${options.transcript}` : '• 原片类型：纯画面节奏拆解',
          '• 操作说明：第 1 列为原片各镜真实抽帧参考，已连线驱动第 2 列新首帧生图与第 3 列动态视频及口播配音。',
        ].join('\n'),
        status: 'success',
        fontSize: 14,
      },
    },
  ];

  options.shots.forEach((shot, idx) => {
    const rowY = 350 + idx * 390;
    const refNodeId = `image-ref-${uid(7)}`;
    const genImgId = `image-gen-${uid(7)}`;
    const genVidId = `video-gen-${uid(7)}`;
    const clampedSec = shot.durationSec >= 8 ? '10' : '5';

    ops.push(
      {
        type: 'add_node',
        id: refNodeId,
        nodeType: 'image',
        title: `原片镜${shot.shotIndex} 抽帧 (${shot.startSec}s~${shot.endSec}s)`,
        position: { x: 80, y: rowY },
        metadata: {
          storageKey: shot.keyframeStorageKey,
          status: 'success',
          naturalWidth: refNatW,
          naturalHeight: refNatH,
          mimeType: 'image/png',
          bytes: 0,
        },
      },
      {
        type: 'add_node',
        id: genImgId,
        nodeType: 'image',
        title: `镜${shot.shotIndex} 新首帧（${shot.shotScale}）`,
        position: { x: 560, y: rowY },
        metadata: {
          prompt: shot.adaptedImagePrompt,
          composerContent: shot.adaptedImagePrompt,
          size: imageSize,
          ...(imageModel ? { model: imageModel } : {}),
        },
      },
      {
        type: 'connect_nodes',
        fromNodeId: refNodeId,
        toNodeId: genImgId,
      },
      {
        type: 'add_node',
        id: genVidId,
        nodeType: 'video',
        title: `镜${shot.shotIndex} 视频（${shot.cameraMove}）`,
        position: { x: 1040, y: rowY },
        metadata: {
          prompt: shot.adaptedVideoPrompt,
          composerContent: shot.adaptedVideoPrompt,
          seconds: clampedSec,
          ...(videoModel ? { model: videoModel } : {}),
        },
      },
      {
        type: 'connect_nodes',
        fromNodeId: genImgId,
        toNodeId: genVidId,
      },
    );

    if (shot.adaptedVoiceover.trim()) {
      ops.push({
        type: 'add_node',
        id: `audio-gen-${uid(7)}`,
        nodeType: 'audio',
        title: `镜${shot.shotIndex} 口播配音`,
        position: { x: 1520, y: rowY },
        metadata: {
          prompt: shot.adaptedVoiceover.trim(),
          composerContent: shot.adaptedVoiceover.trim(),
          audioVoice: options.config.audioVoice || 'alloy',
          audioSpeed: options.config.audioSpeed || '1',
          ...(audioModel ? { model: audioModel } : {}),
        },
      });
    }
  });

  const prepared = prepareCanvasAgentOps(
    {
      projectId,
      title: options.title,
      nodes: [],
      connections: [],
      selectedNodeIds: [],
      viewport: { x: 36, y: 32, k: 0.64 },
    },
    ops,
  );

  return useCanvasStore.getState().importProject({
    id: projectId,
    title: options.title,
    nodes: prepared.snapshot.nodes,
    connections: prepared.snapshot.connections,
    viewport: { x: 36, y: 32, k: 0.64 },
  });
}

export function HaloVideoReplicaPanel({
  initialVideoFile,
  onConsumedInitialVideo,
}: {
  initialVideoFile?: File | null;
  onConsumedInitialVideo?: () => void;
}) {
  const navigate = useNavigate();
  const config = useConfigStore((s) => s.config);
  const updateConfig = useConfigStore((s) => s.updateConfig);
  const openConfigDialog = useConfigStore((s) => s.openConfigDialog);

  const videoInputRef = useRef<HTMLInputElement>(null);

  const [uploading, setUploading] = useState(false);
  const [resolvingLink, setResolvingLink] = useState(false);
  const [analyzing, setAnalyzing] = useState(false);

  const [linkInput, setLinkInput] = useState('');
  const [linkGuidance, setLinkGuidance] = useState('');
  const [videoSource, setVideoSource] = useState<UploadedReferenceVideo | null>(null);

  const [adaptationGoal, setAdaptationGoal] = useState('');
  const [manualTranscript, setManualTranscript] = useState('');
  const [detectedRatio, setDetectedRatio] = useState<'9:16' | '16:9' | '1:1'>('9:16');
  const [detectedTranscript, setDetectedTranscript] = useState('');
  const [asrEngineLabel, setAsrEngineLabel] = useState('');
  const [shots, setShots] = useState<AnalyzedShotItem[]>([]);

  const handleUploadLocalVideo = async (file?: File | null) => {
    if (!file) return;
    if (!file.type.startsWith('video/') && !/\.(mp4|mov|webm|mkv)$/i.test(file.name)) {
      toast.error('请选择 MP4 / MOV / WebM 格式的参考视频文件');
      return;
    }
    setUploading(true);
    setLinkGuidance('');
    setShots([]);
    try {
      const res = await haloLocalUploadBinary<{
        storageKey: string;
        posterStorageKey: string;
        durationMs: number;
        width: number;
        height: number;
        hasAudio: boolean;
      }>('/api/halo/replica/upload-video', file);
      setVideoSource({
        storageKey: res.storageKey,
        posterStorageKey: res.posterStorageKey,
        fileName: file.name,
        durationMs: res.durationMs,
        width: res.width,
        height: res.height,
        hasAudio: res.hasAudio,
      });
      toast.success(`参考视频已载入（${(res.durationMs / 1000).toFixed(1)}s · ${res.width}×${res.height}）`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '视频读取失败');
    } finally {
      setUploading(false);
    }
  };

  useEffect(() => {
    if (initialVideoFile) {
      void handleUploadLocalVideo(initialVideoFile);
      onConsumedInitialVideo?.();
    }
  }, [initialVideoFile]);

  const handleResolveLink = async () => {
    const trimmed = linkInput.trim();
    if (!trimmed) return;
    setResolvingLink(true);
    setLinkGuidance('');
    try {
      const res = await haloLocalApi<{
        title: string;
        videoResolved: boolean;
        mediaStorageKey?: string;
        posterStorageKey?: string;
        durationMs?: number;
        width?: number;
        height?: number;
        guidanceMessage?: string;
      }>('/api/halo/replica/import-link', {
        method: 'POST',
        body: { url: trimmed },
      });
      if (res.videoResolved && res.mediaStorageKey) {
        setVideoSource({
          storageKey: res.mediaStorageKey,
          posterStorageKey: res.posterStorageKey,
          fileName: res.title || '链接解析视频.mp4',
          durationMs: res.durationMs ?? 15000,
          width: res.width ?? 720,
          height: res.height ?? 1280,
          hasAudio: true,
        });
        setShots([]);
        toast.success('已成功提取原片视频流');
      } else {
        setLinkGuidance(
          res.guidanceMessage ||
            '该平台分享链接受反爬保护无法直接拉取原片流，请先下载视频到本地后直接拖入下方区域。',
        );
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '链接解析失败');
    } finally {
      setResolvingLink(false);
    }
  };

  const handleAnalyze = async () => {
    if (!videoSource) {
      toast.error('请先拖入本地对标视频文件');
      return;
    }
    setAnalyzing(true);
    try {
      const res = await haloLocalApi<{
        aspectRatio: '9:16' | '16:9' | '1:1';
        transcript: string;
        asrEngine: string;
        usedModel: string;
        shots: AnalyzedShotItem[];
      }>('/api/halo/replica/analyze-video', {
        method: 'POST',
        body: {
          videoStorageKey: videoSource.storageKey,
          adaptationGoal,
          manualTranscript: manualTranscript.trim() || undefined,
          textModelValue: config.textModel || undefined,
          maxShots: 5,
        },
      });
      setDetectedRatio(res.aspectRatio);
      setDetectedTranscript(res.transcript);
      setAsrEngineLabel(res.asrEngine);
      setShots(res.shots);
      toast.success(`已完成 FFmpeg 场景切镜与 AI 洗稿（共 ${res.shots.length} 镜）`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '拆镜分析失败');
    } finally {
      setAnalyzing(false);
    }
  };

  const updateShotField = (
    shotIndex: number,
    field: 'adaptedImagePrompt' | 'adaptedVideoPrompt' | 'adaptedVoiceover',
    val: string,
  ) => {
    setShots((prev) =>
      prev.map((s) => (s.shotIndex === shotIndex ? { ...s, [field]: val } : s)),
    );
  };

  const handleMaterialize = () => {
    if (!shots.length) return;
    const baseName =
      adaptationGoal.trim().slice(0, 16) ||
      videoSource?.fileName.replace(/\.[^.]+$/, '').slice(0, 16) ||
      '对标拆镜复刻';
    const newId = materializeReplicaToCanvas({
      title: `复刻 · ${baseName}`,
      aspectRatio: detectedRatio,
      adaptationGoal,
      transcript: detectedTranscript,
      shots,
      config,
    });
    toast.success('已生成四列拆镜复刻工作流画布');
    navigate(`/canvas/${newId}`);
  };

  return (
    <div className="mx-auto w-full max-w-[960px] space-y-4">
      <div className="rounded-[24px] border border-border/90 bg-card p-5 shadow-[0_14px_40px_rgba(0,0,0,0.08)]">
        {/* Step 1: Drop Local Video or Optional Link */}
        <div className="grid gap-4 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
          <div className="space-y-3">
            <div
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                e.preventDefault();
                void handleUploadLocalVideo(e.dataTransfer.files?.[0]);
              }}
              onClick={() => !videoSource && videoInputRef.current?.click()}
              className="flex min-h-[168px] cursor-pointer flex-col items-center justify-center rounded-2xl border border-dashed border-border bg-foreground/[0.02] p-4 text-center transition-colors hover:border-foreground/30 hover:bg-foreground/[0.035]"
            >
              <input
                ref={videoInputRef}
                type="file"
                accept="video/*,.mp4,.mov,.webm"
                className="hidden"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  e.target.value = '';
                  void handleUploadLocalVideo(f);
                }}
              />

              {uploading ? (
                <div className="flex flex-col items-center gap-2 text-xs text-muted-foreground">
                  <LoaderCircle className="size-6 animate-spin text-foreground" />
                  <span>正在通过 FFmpeg 探测视频流与截取首帧…</span>
                </div>
              ) : videoSource ? (
                <div
                  className="flex w-full items-center gap-3.5 text-left"
                  onClick={(e) => e.stopPropagation()}
                >
                  <video
                    src={`/api/assets/media/${encodeURIComponent(videoSource.storageKey)}`}
                    controls
                    className="h-28 w-24 shrink-0 rounded-xl border border-border bg-black object-cover"
                  />
                  <div className="min-w-0 flex-1 space-y-1.5">
                    <div className="truncate text-sm font-semibold text-foreground">
                      {videoSource.fileName}
                    </div>
                    <div className="text-xs tabular-nums text-muted-foreground">
                      {`时长 ${(videoSource.durationMs / 1000).toFixed(1)}s · 分辨率 ${videoSource.width}×${videoSource.height} · ${videoSource.hasAudio ? '含音轨' : '无音轨'}`}
                    </div>
                    <Button
                      type="button"
                      variant="outline"
                      size="xs"
                      onClick={() => videoInputRef.current?.click()}
                    >
                      <Upload className="size-3" />
                      <span>更换本地视频</span>
                    </Button>
                  </div>
                </div>
              ) : (
                <>
                  <div className="grid size-10 place-items-center rounded-xl bg-foreground/[0.06] text-foreground">
                    <Film className="size-5" />
                  </div>
                  <div className="mt-2.5 text-sm font-medium text-foreground">
                    拖入或点击上传对标参考视频（推荐主力方式）
                  </div>
                  <p className="mt-1 max-w-xs text-xs leading-5 text-muted-foreground">
                    支持本地 MP4 / MOV / WebM（建议 60 秒内），本机 FFmpeg 直接抽帧切镜，不受平台反爬限制
                  </p>
                </>
              )}
            </div>

            {/* Optional Direct URL / yt-dlp bar */}
            <div className="flex items-center gap-2">
              <div className="relative min-w-0 flex-1">
                <Link2 className="pointer-events-none absolute left-3 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
                <Input
                  value={linkInput}
                  onChange={(e) => setLinkInput(e.target.value)}
                  placeholder="或粘贴视频直链 / 分享链接（自动探测本机 yt-dlp）…"
                  className="h-8 pl-8 text-xs"
                />
              </div>
              <Button
                type="button"
                variant="outline"
                size="xs"
                disabled={resolvingLink || !linkInput.trim()}
                onClick={() => void handleResolveLink()}
              >
                {resolvingLink ? <LoaderCircle className="size-3 animate-spin" /> : null}
                <span>解析链接</span>
              </Button>
            </div>

            {linkGuidance ? (
              <div className="flex items-start gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs leading-5 text-amber-700 dark:text-amber-300">
                <AlertCircle className="mt-0.5 size-3.5 shrink-0" />
                <span>{linkGuidance}</span>
              </div>
            ) : null}
          </div>

          {/* Step 2: Adaptation Prompt & Model Picker */}
          <div className="flex flex-col justify-between gap-3">
            <div className="space-y-2.5">
              <div>
                <label className="mb-1 block text-xs font-medium text-muted-foreground">
                  二创复刻与洗稿目标
                </label>
                <textarea
                  value={adaptationGoal}
                  onChange={(e) => setAdaptationGoal(e.target.value)}
                  placeholder="例如：保留原片的快节奏特写钩子与运镜规律，把产品替换成「国风青瓷冷萃茶瓶」，口播改成职场下午茶清爽解腻卖点…"
                  className="min-h-[88px] w-full resize-none rounded-xl border border-border bg-background p-3 text-xs leading-5 text-foreground outline-none focus:border-foreground/40"
                />
              </div>

              <div>
                <label className="mb-1 block text-xs font-medium text-muted-foreground">
                  补充原片台词 / 指定旁白方向（选填，留空则自动调用 ASR 识别音轨）
                </label>
                <Input
                  value={manualTranscript}
                  onChange={(e) => setManualTranscript(e.target.value)}
                  placeholder="选填：如已配置语音识别模型将自动转写视频原声…"
                  className="h-8 text-xs"
                />
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
              <ModelPicker
                config={config}
                value={config.textModel}
                capability="text"
                onChange={(m) => updateConfig('textModel', m)}
                className="max-w-[220px] min-w-[9rem]"
                onMissingConfig={() => openConfigDialog(false, 'builtin:channels')}
              />

              <Button
                type="button"
                disabled={analyzing || uploading || !videoSource}
                onClick={() => void handleAnalyze()}
              >
                {analyzing ? (
                  <LoaderCircle className="size-4 animate-spin" />
                ) : (
                  <Wand2 className="size-4" />
                )}
                <span>{analyzing ? 'FFmpeg 抽帧与 AI 拆镜中…' : '开始拆镜与洗稿'}</span>
              </Button>
            </div>
          </div>
        </div>
      </div>

      {/* Step 3 & 4: Interactive Shot Cards + One-Click Materialize onto Infinite Canvas */}
      {shots.length > 0 ? (
        <section className="space-y-3.5 rounded-[24px] border border-border bg-card p-5">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/70 pb-3.5">
            <div>
              <div className="flex items-center gap-2">
                <h3 className="text-sm font-semibold">
                  拆镜洗稿结果（共 {shots.length} 镜 · {detectedRatio}）
                </h3>
                {asrEngineLabel && asrEngineLabel !== 'none' && asrEngineLabel !== 'unconfigured' ? (
                  <span className="rounded-md bg-emerald-500/10 px-2 py-0.5 text-[11px] font-medium text-emerald-600 dark:text-emerald-400">
                    {`音轨转写: ${asrEngineLabel}`}
                  </span>
                ) : null}
              </div>
              <p className="mt-0.5 text-xs text-muted-foreground">
                可直接微调任意镜头的画面提示词或口播词，确认后点击右侧按钮一键铺入无限画布生成完整节点连线。
              </p>
            </div>

            <Button type="button" onClick={handleMaterialize}>
              <Clapperboard className="size-4" />
              <span>一键铺入无限画布（{shots.length * 3 + 1} 个节点）</span>
            </Button>
          </div>

          <div className="space-y-3">
            {shots.map((shot) => (
              <div
                key={shot.shotIndex}
                className="grid gap-3.5 rounded-2xl border border-border/80 bg-background/60 p-3.5 sm:grid-cols-[128px_minmax(0,1fr)]"
              >
                <div className="space-y-1.5">
                  <img
                    src={`/api/assets/images/${encodeURIComponent(shot.keyframeStorageKey)}`}
                    alt={`镜 ${shot.shotIndex} 关键帧`}
                    className="aspect-[4/3] w-full rounded-xl border border-border object-cover"
                  />
                  <div className="text-[11px] font-medium tabular-nums text-foreground">
                    {`镜 ${shot.shotIndex} · ${shot.startSec}s–${shot.endSec}s`}
                  </div>
                  <div className="rounded-md bg-foreground/[0.05] px-1.5 py-0.5 text-[11px] text-muted-foreground">
                    {`${shot.shotScale} · ${shot.cameraMove}`}
                  </div>
                </div>

                <div className="grid gap-2.5 sm:grid-cols-2">
                  <label className="grid gap-1 text-[11px] font-medium text-muted-foreground">
                    <span>新首帧生图 Prompt</span>
                    <textarea
                      value={shot.adaptedImagePrompt}
                      onChange={(e) =>
                        updateShotField(shot.shotIndex, 'adaptedImagePrompt', e.target.value)
                      }
                      className="min-h-[68px] w-full rounded-lg border border-border bg-background p-2 text-xs leading-5 text-foreground outline-none focus:border-foreground/40"
                    />
                  </label>

                  <label className="grid gap-1 text-[11px] font-medium text-muted-foreground">
                    <span>图生视频动态运镜 Prompt</span>
                    <textarea
                      value={shot.adaptedVideoPrompt}
                      onChange={(e) =>
                        updateShotField(shot.shotIndex, 'adaptedVideoPrompt', e.target.value)
                      }
                      className="min-h-[68px] w-full rounded-lg border border-border bg-background p-2 text-xs leading-5 text-foreground outline-none focus:border-foreground/40"
                    />
                  </label>

                  <label className="grid gap-1 text-[11px] font-medium text-muted-foreground sm:col-span-2">
                    <span className="inline-flex items-center gap-1">
                      <Sparkles className="size-3" />
                      <span>改编口播配音台词（留空则不创建该镜配音节点）</span>
                    </span>
                    <Input
                      value={shot.adaptedVoiceover}
                      onChange={(e) =>
                        updateShotField(shot.shotIndex, 'adaptedVoiceover', e.target.value)
                      }
                      className="h-8 text-xs"
                    />
                  </label>
                </div>
              </div>
            ))}
          </div>
        </section>
      ) : null}
    </div>
  );
}
