import { useEffect, useMemo, useState } from 'react';
import { useMatch } from 'react-router-dom';
import {
  Check,
  Clapperboard,
  Copy,
  Download,
  ExternalLink,
  FolderOpen,
  LoaderCircle,
  Sparkles,
  X,
} from 'lucide-react';
import { Dialog } from 'radix-ui';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { canvasThemes } from '@workbench/lib/canvas-theme';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import { useConfigStore } from '@workbench/stores/use-config-store';
import { useThemeStore } from '@workbench/stores/use-theme-store';
import { haloLocalApi } from '../api/client';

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
  const [open, setOpen] = useState(false);

  if (!projectId) return null;

  return (
    <>
      <Button
        type="button"
        variant="ghost"
        onClick={() => setOpen(true)}
        title="本机 FFmpeg 口播主导合成导出与四平台宣发文案包"
        className="h-10 rounded-xl px-3 font-medium"
        style={{
          background: open ? theme.toolbar.activeBg : theme.toolbar.panel,
          color: theme.node.text,
          boxShadow: '0 10px 30px rgba(28,25,23,.10)',
        }}
      >
        <Clapperboard className="size-4" />
        <span>合成与宣发</span>
      </Button>

      {open ? (
        <HaloExportPublishDialog
          projectId={projectId}
          open={open}
          onOpenChange={setOpen}
        />
      ) : null}
    </>
  );
}

function HaloExportPublishDialog({
  projectId,
  open,
  onOpenChange,
}: {
  projectId: string;
  open: boolean;
  onOpenChange: (next: boolean) => void;
}) {
  const project = useCanvasStore((s) => s.projects.find((p) => p.id === projectId));
  const textModel = useConfigStore((s) => s.config.textModel);

  const [fitMode, setFitMode] = useState<'audio' | 'video'>('audio');
  const [composing, setComposing] = useState(false);
  const [composedResult, setComposedResult] = useState<{
    storageKey: string;
    durationMs: number;
    ffmpegUsed: boolean;
    warnings: string[];
  } | null>(null);

  const [generatingCopy, setGeneratingCopy] = useState(false);
  const [copyItems, setCopyItems] = useState<PlatformCopyItem[]>([]);
  const [activePlatform, setActivePlatform] = useState('douyin');
  const [copiedId, setCopiedId] = useState('');

  // Collect completed video & audio nodes sorted top-to-bottom (row order) then left-to-right
  const { readyVideos, readyAudios, scriptSummary } = useMemo(() => {
    const nodes = [...(project?.nodes ?? [])].sort(
      (a, b) => a.position.y - b.position.y || a.position.x - b.position.x,
    );
    const videos = nodes.filter(
      (n) => n.type === 'video' && Boolean(n.metadata?.storageKey),
    );
    const audios = nodes.filter(
      (n) => n.type === 'audio' && Boolean(n.metadata?.storageKey),
    );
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
      scriptSummary: textSnippets || project?.title || 'AI 无限画布原创短片',
    };
  }, [project]);

  useEffect(() => {
    if (!open) {
      setCopiedId('');
    }
  }, [open]);

  const handleComposeMp4 = async () => {
    if (readyVideos.length === 0) {
      toast.error('当前画布尚无已生成完毕的视频节点，请先运行至少 1 个视频节点后再合成成片');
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
        body: {
          segments,
          fit: fitMode,
        },
      });
      setComposedResult(res);
      toast.success(
        res.ffmpegUsed
          ? `FFmpeg 成片合成完成（共 ${(res.durationMs / 1000).toFixed(1)}s）`
          : '成片导出完成',
      );
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '成片合成失败');
    } finally {
      setComposing(false);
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
      toast.success(`已通过 ${res.usedModel} 生成四平台定制宣发文案`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '宣发文案生成失败');
    } finally {
      setGeneratingCopy(false);
    }
  };

  const copyToClipboard = async (id: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      toast.success('已复制到剪贴板');
      window.setTimeout(() => setCopiedId(''), 1800);
    } catch {
      toast.info(text);
    }
  };

  const currentCopy = copyItems.find((i) => i.platform === activePlatform) ?? copyItems[0];

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-[1150] bg-black/55 p-4 backdrop-blur-[2px]" />
        <Dialog.Content className="workbench-dialog fixed left-1/2 top-1/2 z-[1151] flex max-h-[min(88dvh,780px)] w-[min(980px,calc(100vw-32px))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-2xl border border-border/80 bg-(--workbench-elevated-panel) text-(--workbench-elevated-text) shadow-2xl outline-none">
          <header className="flex items-center justify-between border-b border-border/70 px-6 py-4">
            <div>
              <Dialog.Title className="text-base font-semibold">
                导演合成导出与多平台宣发包 · {project?.title || '当前画布'}
              </Dialog.Title>
              <Dialog.Description className="mt-0.5 text-xs text-muted-foreground">
                本机 FFmpeg 口播主导拼接无损 MP4 + AI 生成抖音/小红书/B站/视频号合规宣发文案与官方后台直达。
              </Dialog.Description>
            </div>
            <Dialog.Close asChild>
              <button
                type="button"
                aria-label="关闭"
                className="grid size-8 cursor-pointer place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            </Dialog.Close>
          </header>

          <div className="thin-scrollbar grid min-h-0 flex-1 gap-5 overflow-y-auto p-6 md:grid-cols-2">
            {/* Left: Real Local FFmpeg Speech-Led Video Composition */}
            <section className="flex flex-col justify-between gap-4 rounded-xl border border-border/80 bg-background/50 p-5">
              <div className="space-y-3.5">
                <div>
                  <h3 className="text-sm font-semibold">1. 本机 FFmpeg 分镜成片合成</h3>
                  <p className="mt-1 text-xs leading-5 text-muted-foreground">
                    自动按画布从上到下顺序读取已生成的视频节点（当前就绪{' '}
                    <strong className="text-foreground">{readyVideos.length}</strong> 段视频、
                    <strong className="text-foreground">{readyAudios.length}</strong> 段配音）。
                  </p>
                </div>

                <div className="grid grid-cols-2 gap-2">
                  <button
                    type="button"
                    onClick={() => setFitMode('audio')}
                    className={cn(
                      'cursor-pointer rounded-xl border p-3 text-left text-xs transition-colors',
                      fitMode === 'audio'
                        ? 'border-foreground bg-foreground/[0.05] font-medium text-foreground'
                        : 'border-border text-muted-foreground hover:border-foreground/25',
                    )}
                  >
                    <div>口播时长主导</div>
                    <div className="mt-0.5 text-[11px] font-normal opacity-75">
                      按配音长度+0.4s气口裁切对齐
                    </div>
                  </button>
                  <button
                    type="button"
                    onClick={() => setFitMode('video')}
                    className={cn(
                      'cursor-pointer rounded-xl border p-3 text-left text-xs transition-colors',
                      fitMode === 'video'
                        ? 'border-foreground bg-foreground/[0.05] font-medium text-foreground'
                        : 'border-border text-muted-foreground hover:border-foreground/25',
                    )}
                  >
                    <div>画面原长完整拼接</div>
                    <div className="mt-0.5 text-[11px] font-normal opacity-75">
                      保留每段视频完整秒数无裁切
                    </div>
                  </button>
                </div>

                {composedResult ? (
                  <div className="space-y-3 rounded-xl border border-border bg-background p-3">
                    <video
                      src={`/api/assets/media/${encodeURIComponent(composedResult.storageKey)}`}
                      controls
                      className="max-h-48 w-full rounded-lg bg-black object-contain"
                    />
                    {composedResult.warnings.map((w, i) => (
                      <p key={i} className="text-[11px] text-amber-600 dark:text-amber-400">
                        {w}
                      </p>
                    ))}
                    <div className="flex flex-wrap items-center gap-2">
                      <a
                        href={`/api/assets/media/${encodeURIComponent(composedResult.storageKey)}`}
                        download={`${project?.title || 'halocanvas'}.mp4`}
                        className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-foreground px-3 text-xs font-medium text-background transition-opacity hover:opacity-90"
                      >
                        <Download className="size-3.5" />
                        <span>保存成片 MP4</span>
                      </a>
                      <Button
                        type="button"
                        variant="outline"
                        size="xs"
                        onClick={async () => {
                          try {
                            await haloLocalApi('/api/halo/media/reveal-file', {
                              method: 'POST',
                              body: {
                                storageKey: composedResult.storageKey,
                                collection: 'media',
                              },
                            });
                          } catch (err) {
                            toast.error(err instanceof Error ? err.message : '无法打开所在目录');
                          }
                        }}
                      >
                        <FolderOpen className="size-3.5" />
                        <span>在文件夹中定位</span>
                      </Button>
                    </div>
                  </div>
                ) : (
                  <div className="rounded-xl border border-dashed border-border px-4 py-8 text-center text-xs text-muted-foreground">
                    {readyVideos.length > 0
                      ? `已就绪 ${readyVideos.length} 个分镜视频片段，点击下方按钮立即在本地渲染合成 MP4`
                      : '当前画布暂无已生成的视频节点；你仍可先在右侧使用 AI 生成四平台宣发文案包'}
                  </div>
                )}
              </div>

              <Button
                type="button"
                disabled={composing || readyVideos.length === 0}
                onClick={() => void handleComposeMp4()}
                className="w-full"
              >
                {composing ? (
                  <LoaderCircle className="size-4 animate-spin" />
                ) : (
                  <Clapperboard className="size-4" />
                )}
                <span>{composing ? '正在通过 FFmpeg 合成成片…' : '立即合成导出 MP4'}</span>
              </Button>
            </section>

            {/* Right: Real LLM 4-Platform Publish Copy & Official Creator Center Upload Launcher */}
            <section className="flex flex-col justify-between gap-4 rounded-xl border border-border/80 bg-background/50 p-5">
              <div className="space-y-3.5">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-semibold">2. AI 四平台定制宣发文案包</h3>
                    <p className="mt-1 text-xs leading-5 text-muted-foreground">
                      基于当前画布剧本自动生成符合各平台字数上限的标题、简介与话题标签。
                    </p>
                  </div>
                  <Button
                    type="button"
                    size="xs"
                    variant={copyItems.length ? 'outline' : 'default'}
                    disabled={generatingCopy}
                    onClick={() => void handleGenerateCopy()}
                  >
                    {generatingCopy ? (
                      <LoaderCircle className="size-3.5 animate-spin" />
                    ) : (
                      <Sparkles className="size-3.5" />
                    )}
                    <span>{copyItems.length ? '重新生成' : 'AI 生成文案包'}</span>
                  </Button>
                </div>

                {copyItems.length > 0 && currentCopy ? (
                  <div className="space-y-3">
                    <div className="flex flex-wrap gap-1.5">
                      {copyItems.map((item) => (
                        <button
                          key={item.platform}
                          type="button"
                          onClick={() => setActivePlatform(item.platform)}
                          className={cn(
                            'cursor-pointer rounded-lg px-2.5 py-1 text-xs transition-colors',
                            currentCopy.platform === item.platform
                              ? 'bg-foreground font-medium text-background'
                              : 'bg-foreground/[0.05] text-muted-foreground hover:text-foreground',
                          )}
                        >
                          {item.platformName.replace(/\s*Creator|创作服务|创作中心|助手/g, '')}
                        </button>
                      ))}
                    </div>

                    <div className="space-y-2.5 rounded-xl border border-border bg-background p-3.5 text-xs">
                      <div>
                        <div className="flex items-center justify-between text-[11px] text-muted-foreground">
                          <span>{`推荐标题（${currentCopy.title.length}/${currentCopy.titleMax} 字）`}</span>
                          <button
                            type="button"
                            onClick={() =>
                              void copyToClipboard(`title-${currentCopy.platform}`, currentCopy.title)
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
                        <div className="mt-1 font-medium text-foreground">{currentCopy.title}</div>
                      </div>

                      <div className="border-t border-border/60 pt-2.5">
                        <div className="flex items-center justify-between text-[11px] text-muted-foreground">
                          <span>正文简介与话题标签</span>
                          <button
                            type="button"
                            onClick={() =>
                              void copyToClipboard(
                                `full-${currentCopy.platform}`,
                                `${currentCopy.title}\n\n${currentCopy.description}\n${currentCopy.hashtags.map((h) => `#${h}`).join(' ')}`,
                              )
                            }
                            className="inline-flex cursor-pointer items-center gap-1 text-foreground hover:underline"
                          >
                            {copiedId === `full-${currentCopy.platform}` ? (
                              <Check className="size-3" />
                            ) : (
                              <Copy className="size-3" />
                            )}
                            <span>一键复制全文</span>
                          </button>
                        </div>
                        <p className="mt-1 whitespace-pre-wrap leading-5 text-foreground/90">
                          {currentCopy.description}
                        </p>
                        <div className="mt-2 flex flex-wrap gap-1.5">
                          {currentCopy.hashtags.map((tag) => (
                            <span
                              key={tag}
                              className="rounded-md bg-foreground/[0.06] px-2 py-0.5 text-[11px] text-muted-foreground"
                            >
                              #{tag}
                            </span>
                          ))}
                        </div>
                      </div>
                    </div>
                  </div>
                ) : (
                  <div className="rounded-xl border border-dashed border-border px-4 py-10 text-center text-xs leading-5 text-muted-foreground">
                    点击右上角「AI 生成文案包」，大模型将读取本画布分镜脚本，一次性生成抖音、小红书、B站与微信视频号专属标题与标签。
                  </div>
                )}
              </div>

              <Button
                type="button"
                variant="outline"
                onClick={async () => {
                  const targetUrl = currentCopy?.creatorUrl || 'https://creator.douyin.com';
                  await haloLocalApi('/api/halo/media/open-external', {
                    method: 'POST',
                    body: { url: targetUrl },
                  });
                }}
                className="w-full"
              >
                <ExternalLink className="size-3.5" />
                <span>
                  {currentCopy
                    ? `在默认浏览器打开 ${currentCopy.platformName} 上传页`
                    : '打开创作者中心上传后台'}
                </span>
              </Button>
            </section>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
