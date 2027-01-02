import type { FfmpegStudioService, MediaLocator } from './FfmpegStudioService';
import {
  invokeGatewayModelSse,
  listGatewayModelsByCapability,
  type VoiceCloneService,
} from '../studio/VoiceCloneService';

export interface ShotFramingSpec {
  shotScale: 'close_up' | 'medium_close' | 'medium' | 'wide';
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
  framing: ShotFramingSpec;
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
  videoResolved: boolean;
  mediaStorageKey?: string;
  posterStorageKey?: string;
  durationMs?: number;
  width?: number;
  height?: number;
  guidanceMessage?: string;
  summaryText: string;
}

export interface AnalyzedReplicaShot {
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
  private readonly voiceSvc?: VoiceCloneService;

  constructor(
    ffmpegSvc: FfmpegStudioService,
    getGatewayUrl: () => string,
    voiceSvc?: VoiceCloneService,
  ) {
    this.ffmpegSvc = ffmpegSvc;
    this.getGatewayUrl = getGatewayUrl;
    this.voiceSvc = voiceSvc;
  }

  /**
   * Parses pasted social share copy / direct media URL (`canvas_import_from_link`).
   * Downloads direct video streams or resolves social video links via local `yt-dlp` when available;
   * otherwise returns `videoResolved: false` with transparent guidance to drag & drop the local MP4 file.
   */
  async importFromLink(shareTextOrUrl: string): Promise<ImportedLinkResult> {
    const urlMatch = shareTextOrUrl.match(/https?:\/\/[^\s"'<>]+/i);
    if (!urlMatch) {
      throw new Error('未在输入内容中识别到有效的 http/https 链接');
    }
    const extractedUrl = urlMatch[0].replace(/[，。！？、）】]+$/, '');
    const platform = detectPlatform(extractedUrl);
    const hashtags = Array.from(shareTextOrUrl.matchAll(/#([^\s#]{1,24})/g)).map((m) => m[1]);

    let title =
      shareTextOrUrl.replace(extractedUrl, '').trim().slice(0, 60) ||
      `${platform.toUpperCase()} 参考视频`;
    let mediaKind: ImportedLinkResult['mediaKind'] = 'webpage';
    let mediaStorageKey: string | undefined;

    try {
      const resp = await fetch(extractedUrl, {
        method: 'GET',
        headers: { 'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) HaloCanvas/1.0' },
        signal: AbortSignal.timeout(15000),
      });
      const ct = (resp.headers.get('content-type') || '').toLowerCase();

      if (ct.startsWith('video/') || /\.(mp4|mov|webm)(\?|$)/i.test(extractedUrl)) {
        mediaKind = 'video';
        const buf = Buffer.from(await resp.arrayBuffer());
        if (buf.byteLength > 0 && buf.byteLength <= 150 * 1024 * 1024) {
          const key = `import_vid_${Date.now()}`;
          const localToken = process.env.HALO_LOCAL_TOKEN?.trim();
          await fetch(`${this.getGatewayUrl()}/api/assets/media/${key}`, {
            method: 'PUT',
            headers: {
              'Content-Type': ct.startsWith('video/') ? ct : 'video/mp4',
              'x-canvas-client-id': 'halo-replica',
              ...(localToken ? { 'x-halo-local-token': localToken } : {}),
            },
            body: new Uint8Array(buf),
          });
          mediaStorageKey = key;
        }
      } else if (ct.startsWith('image/') || /\.(png|jpe?g|webp)(\?|$)/i.test(extractedUrl)) {
        mediaKind = 'image';
        const buf = Buffer.from(await resp.arrayBuffer());
        if (buf.byteLength > 0 && buf.byteLength <= 25 * 1024 * 1024) {
          const key = `import_img_${Date.now()}`;
          const localToken = process.env.HALO_LOCAL_TOKEN?.trim();
          await fetch(`${this.getGatewayUrl()}/api/assets/images/${key}`, {
            method: 'PUT',
            headers: {
              'Content-Type': ct.startsWith('image/') ? ct : 'image/png',
              'x-canvas-client-id': 'halo-replica',
              ...(localToken ? { 'x-halo-local-token': localToken } : {}),
            },
            body: new Uint8Array(buf),
          });
          mediaStorageKey = key;
        }
      } else if (ct.includes('text/html')) {
        const html = (await resp.text()).slice(0, 120000);
        const ogTitle =
          html.match(/<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']+)["']/i)?.[1] ??
          html.match(/<title[^>]*>([^<]+)<\/title>/i)?.[1];
        if (ogTitle) title = ogTitle.trim().slice(0, 80);
      }
    } catch {
      // Fall through to optional yt-dlp extraction
    }

    // If direct HTTP fetch returned an HTML page instead of raw video bytes, try optional local yt-dlp resolver
    if (mediaKind === 'webpage' && !mediaStorageKey) {
      const ytdlpVideo = await this.ffmpegSvc.downloadVideoViaYtDlp(extractedUrl);
      if (ytdlpVideo?.storageKey) {
        mediaKind = 'video';
        mediaStorageKey = ytdlpVideo.storageKey;
      }
    }

    if (mediaKind === 'video' && mediaStorageKey) {
      const probe = await this.ffmpegSvc.probeMedia(
        { storageKey: mediaStorageKey, collection: 'media' },
        15000,
      );
      const poster = await this.ffmpegSvc.extractVideoFrame(
        { storageKey: mediaStorageKey, collection: 'media' },
        { mode: 'timestamp', timestampSec: Math.min(1.0, Math.max(0.1, probe.durationMs / 4000)) },
      );
      return {
        platform,
        extractedUrl,
        title,
        hashtags,
        mediaKind: 'video',
        videoResolved: true,
        mediaStorageKey,
        posterStorageKey: poster.storageKey,
        durationMs: probe.durationMs,
        width: probe.width,
        height: probe.height,
        summaryText: `已成功拉取原片视频流（${(probe.durationMs / 1000).toFixed(1)}s · ${probe.width}×${probe.height}），可直接运行 FFmpeg 切镜与 AI 拆镜。`,
      };
    }

    const guidanceMessage =
      '该分享链接受平台反爬保护无法直接拉取视频流（本机未安装 yt-dlp 解析插件）。请先将对标视频保存至本地电脑，直接拖入下方视频框即可 100% 稳定拆镜。';

    return {
      platform,
      extractedUrl,
      title,
      hashtags,
      mediaKind,
      videoResolved: false,
      mediaStorageKey,
      guidanceMessage,
      summaryText: guidanceMessage,
    };
  }

  /**
   * Full 4-Stage Video Replica Analyzer:
   * 1) FFmpeg visual scene-cut detection + keyframe extraction;
   * 2) FFmpeg 16kHz audio extraction + real ASR transcription (Official Cloud or BYOK Whisper/SenseVoice);
   * 3) Multimodal Vision / Text LLM shot breakdown & adaptation rewrite;
   * 4) Returns editable shot specs ready for 1-click Infinite Canvas materialization.
   */
  async analyzeReferenceVideo(options: {
    videoStorageKey: string;
    adaptationGoal: string;
    manualTranscript?: string;
    textModelValue?: string;
    maxShots?: number;
  }): Promise<{
    durationMs: number;
    width: number;
    height: number;
    aspectRatio: '9:16' | '16:9' | '1:1';
    transcript: string;
    asrEngine: string;
    usedModel: string;
    shots: AnalyzedReplicaShot[];
  }> {
    if (!options.videoStorageKey?.trim()) {
      throw new Error('请先上传或导入对标参考视频');
    }

    const locator: MediaLocator = {
      storageKey: options.videoStorageKey.trim(),
      collection: 'media',
    };
    const probe = await this.ffmpegSvc.probeMedia(locator, 15000);
    const aspectRatio: '9:16' | '16:9' | '1:1' =
      probe.height > probe.width * 1.15
        ? '9:16'
        : probe.width > probe.height * 1.15
          ? '16:9'
          : '1:1';

    const [sceneShots, asrRes, textModels] = await Promise.all([
      this.ffmpegSvc.detectSceneShots(locator, Math.min(8, Math.max(2, options.maxShots ?? 5))),
      this.voiceSvc
        ? this.voiceSvc.transcribeAudio({
            storageKey: options.videoStorageKey.trim(),
            hintText: options.manualTranscript,
          })
        : Promise.resolve({
            text: options.manualTranscript?.trim() || '',
            engine: options.manualTranscript?.trim() ? 'manual' : 'none',
            transcribed: Boolean(options.manualTranscript?.trim()),
            segments: [],
          }),
      listGatewayModelsByCapability(this.getGatewayUrl(), 'text'),
    ]);

    if (textModels.length === 0) {
      throw new Error('当前未配置可用的文本/多模态大模型，请先前往「设置 → 模型渠道」配置后再执行 AI 拆镜改写');
    }

    const targetModel =
      (options.textModelValue
        ? textModels.find(
            (m) => m.value === options.textModelValue || m.model === options.textModelValue,
          )
        : undefined) ?? textModels[0];

    const goal =
      options.adaptationGoal?.trim() ||
      '保留原片的镜头景别切换节奏与视觉构图张力，改写为全新原创的高质感商业分镜方案';
    const transcriptNote = asrRes.text
      ? `原片识别口播台词：「${asrRes.text}」`
      : '原片无明显人声口播（或为纯配乐镜头），请按改编主题创作贴合各镜头时长的自然旁白。';

    const schemaInstruction = [
      '你是资深影视拆镜导演与 AI 视频提示词专家。我已通过 FFmpeg 对参考视频完成了真实场景切镜抽帧。',
      `原片参数：总时长 ${(probe.durationMs / 1000).toFixed(1)} 秒，画幅 ${aspectRatio}，共切出 ${sceneShots.length} 个镜头：`,
      sceneShots
        .map(
          (s) =>
            `- 镜头 ${s.shotIndex}：${s.startSec}s ~ ${s.endSec}s（时长 ${s.durationSec}s）`,
        )
        .join('\n'),
      transcriptNote,
      `用户的二创复刻目标：${goal}`,
      '',
      `请严格输出长度为 ${sceneShots.length} 的 JSON 数组（不要包裹任何额外说明文字），每个元素包含以下字段：`,
      '[{"shotIndex":1,"shotScale":"景别(如微距特写/中近景/全景)","cameraMove":"运镜(如缓慢推镜/环绕/固定机位)","adaptedImagePrompt":"用于生成该镜首帧图的详细画面提示词(无文字水印)","adaptedVideoPrompt":"用于图生视频的动态运镜与主体动作提示词","adaptedVoiceover":"匹配该镜头秒数的精炼改编口播词(每秒约4字)"}]',
    ].join('\n');

    const visionImages = sceneShots
      .map((s) => s.visionDataUrl)
      .filter((u): u is string => Boolean(u));

    let rawReply = '';
    if (visionImages.length > 0) {
      try {
        rawReply = await invokeGatewayModelSse<string>(
          this.getGatewayUrl(),
          {
            action: 'text',
            call: {
              groupId: targetModel.groupId,
              model: targetModel.model,
              scriptId: targetModel.scriptId,
            },
            messages: [
              {
                role: 'user',
                content: [
                  { type: 'text', text: schemaInstruction },
                  ...visionImages.map((url) => ({
                    type: 'image_url',
                    image_url: { url },
                  })),
                ],
              },
            ],
          },
          60000,
        );
      } catch {
        // Selected LLM may be text-only (e.g. DeepSeek Chat); retry cleanly without image_url blocks
        rawReply = '';
      }
    }

    if (!rawReply) {
      rawReply = await invokeGatewayModelSse<string>(
        this.getGatewayUrl(),
        {
          action: 'text',
          call: {
            groupId: targetModel.groupId,
            model: targetModel.model,
            scriptId: targetModel.scriptId,
          },
          messages: [{ role: 'user', content: schemaInstruction }],
        },
        60000,
      );
    }

    const jsonMatch = String(rawReply || '').match(/\[[\s\S]*\]/);
    if (!jsonMatch) {
      throw new Error('大模型返回的分镜格式无法解析，请重试或更换编剧模型');
    }

    const parsedArr = JSON.parse(jsonMatch[0]) as Array<Partial<AnalyzedReplicaShot>>;
    const shots: AnalyzedReplicaShot[] = sceneShots.map((scene, idx) => {
      const item = parsedArr[idx] ?? {};
      return {
        shotIndex: scene.shotIndex,
        startSec: scene.startSec,
        endSec: scene.endSec,
        durationSec: scene.durationSec,
        keyframeStorageKey: scene.keyframeStorageKey,
        shotScale: String(item.shotScale || '中近景').trim(),
        cameraMove: String(item.cameraMove || '平稳推镜').trim(),
        adaptedImagePrompt: String(
          item.adaptedImagePrompt || `${goal}，第 ${scene.shotIndex} 镜高清电影感首帧画面，无水印`,
        ).trim(),
        adaptedVideoPrompt: String(
          item.adaptedVideoPrompt || `${goal}，自然流畅镜头推进，光影细腻真实`,
        ).trim(),
        adaptedVoiceover: String(item.adaptedVoiceover || '').trim(),
      };
    });

    return {
      durationMs: probe.durationMs,
      width: probe.width,
      height: probe.height,
      aspectRatio,
      transcript: asrRes.text,
      asrEngine: asrRes.engine,
      usedModel: `${targetModel.model} (${targetModel.isOfficial ? '哈喽官方云端' : targetModel.channelName})`,
      shots,
    };
  }

  /**
   * Splits a reference video into row-aligned storyboard shots (`canvas_split_replica`)
   * with real FFmpeg extracted keyframes and shot framing guidance.
   */
  async splitReplicaStoryboard(options: {
    video?: MediaLocator;
    transcriptLines?: string[];
    styleHint?: string;
    shotCount?: number;
    textModelValue?: string;
  }): Promise<{ totalDurationMs: number; shots: ReplicaShotPlan[]; usedModel?: string }> {
    let resolvedVideo = options.video;
    if (resolvedVideo && !resolvedVideo.storageKey && !resolvedVideo.filePath && resolvedVideo.url?.trim()) {
      const imported = await this.importFromLink(resolvedVideo.url.trim());
      if (imported.mediaStorageKey) {
        resolvedVideo = { storageKey: imported.mediaStorageKey, collection: 'media' };
      }
    }
    if (!resolvedVideo || (!resolvedVideo.storageKey && !resolvedVideo.filePath)) {
      throw new Error('请先选择或导入参考视频节点后再执行拆镜');
    }
    const probe = await this.ffmpegSvc.probeMedia(resolvedVideo, 18000);

    const lines = (options.transcriptLines ?? []).map((l) => l.trim()).filter(Boolean);
    const count = Math.min(
      12,
      Math.max(1, options.shotCount ?? (lines.length > 0 ? lines.length : Math.ceil(probe.durationMs / 6000))),
    );
    const segSec = Math.max(3, Number((probe.durationMs / 1000 / count).toFixed(2)));
    const scales: Array<ShotFramingSpec['shotScale']> = ['medium_close', 'close_up', 'medium', 'wide'];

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
      const frame = await this.ffmpegSvc.extractVideoFrame(resolvedVideo, {
        mode: 'timestamp',
        timestampSec: midSec,
      });

      const shotScale = scales[i % scales.length];
      const framing: ShotFramingSpec = {
        shotScale,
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
          `${stylePrefix}景别：${shotScale}，构图指导：${framing.framingAdvice}；对应画面：${narration}；画面干净无任何文字水印、无人物张嘴说话口型。`,
        keyframeStorageKey: frame.storageKey,
        framing,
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
