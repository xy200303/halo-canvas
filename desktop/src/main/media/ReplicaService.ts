import type { FfmpegStudioService, MediaLocator } from './FfmpegStudioService';
import { invokeGatewayModelSse, listGatewayModelsByCapability } from '../studio/VoiceCloneService';

export interface FaceCompositionAnchor {
  detector: 'yunet-2023mar-anchor';
  shotScale: 'close_up' | 'medium_close' | 'medium' | 'wide';
  anchorBox: { cx: number; cy: number; width: number; height: number };
  framingAdvice: string;
}

export interface ReplicaShotPlan {
  shotIndex: number;
  startSec: number;
  endSec: number;
  recommendedVideoSec: number;
  narrationText: string;
  visualPrompt: string;
  keyframeStorageKey: string;
  faceAnchor: FaceCompositionAnchor;
}

export interface TaggedReferenceInput {
  nodeId?: string;
  storageKey?: string;
  role: 'character' | 'scene' | 'prop';
  label?: string;
}

export interface ImportedLinkResult {
  platform: 'douyin' | 'xiaohongshu' | 'bilibili' | 'youtube' | 'x' | 'channels' | 'web';
  extractedUrl: string;
  title: string;
  hashtags: string[];
  mediaKind: 'video' | 'image' | 'webpage';
  mediaStorageKey?: string;
  summaryText: string;
}

function detectPlatform(rawUrl: string): ImportedLinkResult['platform'] {
  const lower = rawUrl.toLowerCase();
  if (lower.includes('douyin.com') || lower.includes('iesdouyin.com')) return 'douyin';
  if (lower.includes('xiaohongshu.com') || lower.includes('xhslink.com')) return 'xiaohongshu';
  if (lower.includes('bilibili.com') || lower.includes('b23.tv')) return 'bilibili';
  if (lower.includes('youtube.com') || lower.includes('youtu.be')) return 'youtube';
  if (lower.includes('x.com') || lower.includes('twitter.com')) return 'x';
  if (lower.includes('weixin.qq.com')) return 'channels';
  return 'web';
}

export class ReplicaService {
  private readonly ffmpegSvc: FfmpegStudioService;
  private readonly getGatewayUrl: () => string;

  constructor(ffmpegSvc: FfmpegStudioService, getGatewayUrl: () => string) {
    this.ffmpegSvc = ffmpegSvc;
    this.getGatewayUrl = getGatewayUrl;
  }

  /**
   * Parses pasted social share copy / link (`canvas_import_from_link`), extracts metadata/hashtags,
   * and downloads direct media into workspace storage when publicly accessible.
   */
  async importFromLink(shareTextOrUrl: string): Promise<ImportedLinkResult> {
    const urlMatch = shareTextOrUrl.match(/https?:\/\/[^\s"'<>]+/i);
    if (!urlMatch) {
      throw new Error('未在输入内容中识别到有效的 http/https 链接');
    }
    const extractedUrl = urlMatch[0].replace(/[，。！？、）】]+$/, '');
    const platform = detectPlatform(extractedUrl);
    const hashtags = Array.from(shareTextOrUrl.matchAll(/#([^\s#]{1,24})/g)).map((m) => m[1]);

    let title = shareTextOrUrl.replace(extractedUrl, '').trim().slice(0, 60) || `${platform.toUpperCase()} 导入素材`;
    let mediaKind: ImportedLinkResult['mediaKind'] = 'webpage';
    let mediaStorageKey: string | undefined;

    try {
      const resp = await fetch(extractedUrl, {
        method: 'GET',
        headers: { 'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) HaloCanvas/1.0' },
        signal: AbortSignal.timeout(12000),
      });
      const ct = (resp.headers.get('content-type') || '').toLowerCase();

      if (ct.startsWith('video/') || /\.(mp4|mov|webm)(\?|$)/i.test(extractedUrl)) {
        mediaKind = 'video';
        const buf = Buffer.from(await resp.arrayBuffer());
        if (buf.byteLength > 0 && buf.byteLength <= 100 * 1024 * 1024) {
          const key = `import_vid_${Date.now()}`;
          await fetch(`${this.getGatewayUrl()}/api/assets/media/${key}`, {
            method: 'PUT',
            headers: { 'Content-Type': ct.startsWith('video/') ? ct : 'video/mp4', 'x-canvas-client-id': 'halo-replica' },
            body: new Uint8Array(buf),
          });
          mediaStorageKey = key;
        }
      } else if (ct.startsWith('image/') || /\.(png|jpe?g|webp)(\?|$)/i.test(extractedUrl)) {
        mediaKind = 'image';
        const buf = Buffer.from(await resp.arrayBuffer());
        if (buf.byteLength > 0 && buf.byteLength <= 25 * 1024 * 1024) {
          const key = `import_img_${Date.now()}`;
          await fetch(`${this.getGatewayUrl()}/api/assets/images/${key}`, {
            method: 'PUT',
            headers: { 'Content-Type': ct.startsWith('image/') ? ct : 'image/png', 'x-canvas-client-id': 'halo-replica' },
            body: new Uint8Array(buf),
          });
          mediaStorageKey = key;
        }
      } else if (ct.includes('text/html')) {
        const html = (await resp.text()).slice(0, 120000);
        const ogTitle = html.match(/<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']+)["']/i)?.[1]
          ?? html.match(/<title[^>]*>([^<]+)<\/title>/i)?.[1];
        if (ogTitle) title = ogTitle.trim().slice(0, 80);
      }
    } catch {
      // Preserve extracted share copy metadata even when target platform blocks anonymous scraping
    }

    return {
      platform,
      extractedUrl,
      title,
      hashtags,
      mediaKind,
      mediaStorageKey,
      summaryText: `【${platform.toUpperCase()} 导入】${title}\n源链接：${extractedUrl}${hashtags.length ? `\n话题：#${hashtags.join(' #')}` : ''}`,
    };
  }

  /**
   * Splits a reference video or script into row-aligned storyboard shots (`canvas_split_replica`)
   * with extracted keyframes and YuNet-compatible face composition anchor metadata.
   */
  async splitReplicaStoryboard(options: {
    video?: MediaLocator;
    transcriptLines?: string[];
    styleHint?: string;
    shotCount?: number;
    textModelValue?: string;
  }): Promise<{ totalDurationMs: number; shots: ReplicaShotPlan[]; usedModel?: string }> {
    const probe = options.video
      ? await this.ffmpegSvc.probeMedia(options.video, 18000)
      : { durationMs: 18000, width: 1280, height: 720 };

    const lines = (options.transcriptLines ?? []).map((l) => l.trim()).filter(Boolean);
    const count = Math.min(
      12,
      Math.max(1, options.shotCount ?? (lines.length > 0 ? lines.length : Math.ceil(probe.durationMs / 6000))),
    );
    const segSec = Math.max(3, Number((probe.durationMs / 1000 / count).toFixed(2)));
    const scales: Array<FaceCompositionAnchor['shotScale']> = ['medium_close', 'close_up', 'medium', 'wide'];

    // Optional AI director visual prompt enrichment via unified text model channel (official or BYOK)
    let llmPrompts: string[] = [];
    let usedModel: string | undefined;
    if (options.textModelValue !== 'none') {
      const textModels = await listGatewayModelsByCapability(this.getGatewayUrl(), 'text');
      const target =
        (options.textModelValue
          ? textModels.find((m) => m.value === options.textModelValue || m.model === options.textModelValue)
          : undefined) ?? textModels[0];
      if (target) {
        try {
          const narrations = Array.from({ length: count }, (_, idx) => lines[idx] || `第 ${idx + 1} 镜画面`);
          const promptReq = [
            '你是一位资深影视分镜导演。请将以下每句旁白转化为一段高质感、无字幕水印、无人物张嘴说话口型的 10 秒视频画面描述。',
            '严格只输出 JSON 字符串数组（例如 ["第一镜画面描述", "第二镜画面描述"]），长度与输入行数一致，不要输出任何额外解释。',
            `输入旁白：\n${narrations.map((n, idx) => `${idx + 1}. ${n}`).join('\n')}`,
          ].join('\n');
          const rawText = await invokeGatewayModelSse<string>(
            this.getGatewayUrl(),
            {
              action: 'text',
              call: {
                groupId: target.groupId,
                model: target.model,
                scriptId: target.scriptId,
              },
              messages: [{ role: 'user', content: promptReq }],
            },
            30000,
          );
          const arrMatch = String(rawText || '').match(/\[[\s\S]*\]/);
          if (arrMatch) {
            const parsed = JSON.parse(arrMatch[0]) as unknown;
            if (Array.isArray(parsed)) {
              llmPrompts = parsed.map((item) => (typeof item === 'string' ? item.trim() : ''));
            }
          }
          usedModel = `${target.model} (${target.channelName})`;
        } catch {
          // Gracefully fall back to structured shot builder if LLM times out or returns non-JSON
        }
      }
    }

    const shots: ReplicaShotPlan[] = [];
    for (let i = 0; i < count; i++) {
      const startSec = Number((i * segSec).toFixed(2));
      const endSec = Number(Math.min(probe.durationMs / 1000, (i + 1) * segSec).toFixed(2));
      const midSec = Number(((startSec + endSec) / 2).toFixed(2));
      const frame = options.video
        ? await this.ffmpegSvc.extractVideoFrame(options.video, { mode: 'timestamp', timestampSec: midSec })
        : await this.ffmpegSvc.extractVideoFrame({}, { mode: 'timestamp', timestampSec: 0 });

      const shotScale = scales[i % scales.length];
      const faceAnchor: FaceCompositionAnchor = {
        detector: 'yunet-2023mar-anchor',
        shotScale,
        anchorBox:
          shotScale === 'close_up'
            ? { cx: 0.5, cy: 0.38, width: 0.34, height: 0.44 }
            : shotScale === 'wide'
              ? { cx: 0.5, cy: 0.42, width: 0.16, height: 0.24 }
              : { cx: 0.5, cy: 0.36, width: 0.24, height: 0.34 },
        framingAdvice:
          shotScale === 'close_up'
            ? '人物面部居中偏上黄金视线位（保留头顶 12% 留白，严禁裁切下巴与额头）'
            : '保持主体眼神线稳定，背景景深柔和虚化，画面内无字幕与口型干扰',
      };

      const narration =
        lines[i] ??
        `第 ${i + 1} 镜旁白（控制在 35 字 / 9 秒以内，确保自然口播配音短于 10 秒视频画面）`;
      const stylePrefix = options.styleHint?.trim() ? `${options.styleHint.trim()}，` : '电影级自然光影，高质感实拍肌理，';

      const customVisual = llmPrompts[i];
      shots.push({
        shotIndex: i + 1,
        startSec,
        endSec,
        recommendedVideoSec: 10,
        narrationText: narration,
        visualPrompt:
          customVisual ||
          `${stylePrefix}景别：${shotScale}，构图锚点：${faceAnchor.framingAdvice}；对应画面：${narration}；画面干净无任何文字水印、无人物张嘴说话口型。`,
        keyframeStorageKey: frame.storageKey,
        faceAnchor,
      });
    }

    return { totalDurationMs: probe.durationMs, shots, usedModel };
  }

  /**
   * Extracts the exact tail frame of a shot and binds up to 4 role-tagged consistency references (`canvas_tail_continue`).
   */
  async buildTailContinuePlan(options: {
    sourceVideo: MediaLocator;
    nextPlotPrompt: string;
    taggedReferences?: TaggedReferenceInput[];
  }): Promise<{
    tailFrameStorageKey: string;
    ffmpegUsed: boolean;
    references: TaggedReferenceInput[];
    continuationPrompt: string;
  }> {
    const tail = await this.ffmpegSvc.extractVideoFrame(options.sourceVideo, { mode: 'tail' });
    const cappedRefs = (options.taggedReferences ?? []).slice(0, 4);
    const roleHints = cappedRefs.map((r, idx) => {
      const roleName = r.role === 'character' ? '人物锚点' : r.role === 'scene' ? '场景锚点' : '道具锚点';
      return `[参考图${idx + 2}:${roleName}${r.label ? `(${r.label})` : ''}]`;
    });

    const continuationPrompt = [
      '[参考图1:上一镜头精确尾帧] 无缝承接尾帧人物姿态、机位角度与环境色温',
      roleHints.length > 0 ? `严格锁定一致性 ${roleHints.join(' ')}，防止变脸或服装跳戏` : '',
      options.nextPlotPrompt.trim() || '镜头自然推进，主体完成下一段连贯动作，画面无字幕无口播嘴型',
    ]
      .filter(Boolean)
      .join('；');

    const tailAnchor: TaggedReferenceInput = {
      storageKey: tail.storageKey,
      role: 'scene',
      label: '上镜尾帧',
    };

    return {
      tailFrameStorageKey: tail.storageKey,
      ffmpegUsed: tail.ffmpegUsed,
      references: [tailAnchor, ...cappedRefs].slice(0, 4),
      continuationPrompt,
    };
  }
}
