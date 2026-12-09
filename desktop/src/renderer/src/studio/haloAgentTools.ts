import { z } from 'zod';
import { defineCommand, type PluginCommandExecutionContext } from '@infinite-canvas/plugin-sdk';
import { agentTools, canvasSession, commands } from '@infinite-canvas/plugin-sdk/builtin';
import { builtinPlugin } from '@workbench/lib/plugins/registry';
import { haloLocalApi } from '../api/client';

function uid(prefix: string): string {
  return `${prefix}_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 8)}`;
}

function nextFreePosition(ctx: PluginCommandExecutionContext): { x: number; y: number } {
  const snap = ctx.capabilities.use(canvasSession).snapshot();
  if (snap.nodes.length === 0) return { x: 80, y: 80 };
  const maxRight = Math.max(...snap.nodes.map((n) => n.position.x + n.width));
  const minTop = Math.min(...snap.nodes.map((n) => n.position.y));
  return { x: Math.round(maxRight + 100), y: Math.round(minTop) };
}

function extractStorageKey(metadata?: Record<string, unknown>): string {
  if (!metadata) return '';
  if (typeof metadata.storageKey === 'string' && metadata.storageKey) return metadata.storageKey;
  if (Array.isArray(metadata.images) && metadata.images[0] && typeof metadata.images[0].storageKey === 'string') {
    return metadata.images[0].storageKey;
  }
  return '';
}

export function registerHaloAgentTools(): void {
  // 1. canvas_tidy_layout — Row-by-row storyboard topological auto-layout
  const tidyCmd = defineCommand({
    id: 'builtin:halo_canvas_tidy_layout',
    scope: 'project',
    input: z.object({ xGap: z.number().optional(), yGap: z.number().optional() }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: tidyCmd.id,
    value: {
      command: tidyCmd,
      title: '自动整理分镜行布局',
      locations: ['canvas.toolbar', 'canvas.extensions'],
      run: (input, ctx) => {
        const session = ctx.capabilities.use(canvasSession);
        const snap = session.snapshot();
        const xGap = typeof input.xGap === 'number' ? input.xGap : 90;
        const yGap = typeof input.yGap === 'number' ? input.yGap : 110;

        const nonGroups = snap.nodes.filter((n) => n.type !== 'group');
        if (nonGroups.length === 0) return { tidiedCount: 0 };

        const incomingCount = new Map<string, number>();
        const outgoing = new Map<string, string[]>();
        for (const n of nonGroups) {
          incomingCount.set(n.id, 0);
          outgoing.set(n.id, []);
        }
        for (const edge of snap.connections) {
          if (outgoing.has(edge.fromNodeId) && incomingCount.has(edge.toNodeId)) {
            outgoing.get(edge.fromNodeId)!.push(edge.toNodeId);
            incomingCount.set(edge.toNodeId, (incomingCount.get(edge.toNodeId) ?? 0) + 1);
          }
        }

        const roots = nonGroups
          .filter((n) => (incomingCount.get(n.id) ?? 0) === 0)
          .sort((a, b) => a.position.y - b.position.y || a.position.x - b.position.x);

        const visited = new Set<string>();
        const moves: Array<{ id: string; x: number; y: number }> = [];
        const nodeById = new Map(nonGroups.map((n) => [n.id, n]));
        let currentY = 80;

        const placeRowFrom = (startId: string) => {
          const rowIds: string[] = [];
          const queue = [startId];
          while (queue.length > 0) {
            const cur = queue.shift()!;
            if (visited.has(cur)) continue;
            visited.add(cur);
            rowIds.push(cur);
            for (const nxt of outgoing.get(cur) ?? []) {
              if (!visited.has(nxt)) queue.push(nxt);
            }
          }
          if (rowIds.length === 0) return;
          let currentX = 80;
          let rowHeight = 220;
          for (const id of rowIds) {
            const n = nodeById.get(id)!;
            moves.push({ id, x: currentX, y: currentY });
            currentX += n.width + xGap;
            rowHeight = Math.max(rowHeight, n.height);
          }
          currentY += rowHeight + yGap;
        };

        for (const r of roots) placeRowFrom(r.id);
        for (const n of nonGroups) {
          if (!visited.has(n.id)) placeRowFrom(n.id);
        }

        session.transact({ ops: [{ type: 'move_nodes', items: moves }] });
        return { tidiedCount: moves.length };
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_tidy_layout',
    value: {
      command: tidyCmd,
      description: '按分镜行整齐排版当前画布（每条分镜占一行：剧本 → 提示词/配音 → 参考图 → 视频从左到右排开，多段分镜上下排开，消除重叠）。',
    },
  });

  // 2. canvas_compose_video — MuseCanvas speech-led natural narration FFmpeg composition
  const composeCmd = defineCommand({
    id: 'builtin:halo_canvas_compose_video',
    scope: 'project',
    input: z.object({
      segments: z
        .array(
          z.object({
            videoNodeId: z.string(),
            voiceNodeId: z.string().optional(),
            trimStartSec: z.number().optional(),
            trimEndSec: z.number().optional(),
            mirror: z.boolean().optional(),
          }),
        )
        .min(1),
      fit: z.enum(['audio', 'video']).optional(),
      musicNodeId: z.string().optional(),
      musicVolume: z.number().min(0).max(1).optional(),
      title: z.string().optional(),
    }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: composeCmd.id,
    value: {
      command: composeCmd,
      title: '自然口播选段合成成片',
      run: async (input, ctx) => {
        const session = ctx.capabilities.use(canvasSession);
        const snap = session.snapshot();
        const byId = new Map(snap.nodes.map((n) => [n.id, n]));
        const rawSegments = input.segments as Array<{
          videoNodeId: string;
          voiceNodeId?: string;
          trimStartSec?: number;
          trimEndSec?: number;
          mirror?: boolean;
        }>;

        const segments = rawSegments.map((seg) => {
          const vNode = byId.get(seg.videoNodeId);
          if (!vNode) throw new Error(`未找到视频节点：${seg.videoNodeId}`);
          const aNode = seg.voiceNodeId ? byId.get(seg.voiceNodeId) : undefined;
          return {
            video: { storageKey: extractStorageKey(vNode.metadata), collection: 'media' as const },
            voice: aNode ? { storageKey: extractStorageKey(aNode.metadata), collection: 'media' as const } : undefined,
            trimStartSec: seg.trimStartSec,
            trimEndSec: seg.trimEndSec,
            mirror: seg.mirror,
            fallbackVideoDurationMs: Number(vNode.metadata?.durationMs || 10000),
            fallbackVoiceDurationMs: Number(aNode?.metadata?.durationMs || 4500),
          };
        });

        const musicNode = typeof input.musicNodeId === 'string' ? byId.get(input.musicNodeId) : undefined;
        const composed = await haloLocalApi<{
          storageKey: string;
          durationMs: number;
          fit: string;
          musicVolume: number;
          warnings: string[];
          ffmpegUsed: boolean;
        }>('/api/halo/media/compose-video', {
          method: 'POST',
          body: {
            segments,
            fit: input.fit ?? 'audio',
            music: musicNode ? { storageKey: extractStorageKey(musicNode.metadata), collection: 'media' } : undefined,
            musicVolume: typeof input.musicVolume === 'number' ? input.musicVolume : 0.2,
          },
        });

        const outId = uid('video_composed');
        const pos = nextFreePosition(ctx);
        const ops: Array<Record<string, unknown>> = [
          {
            type: 'add_node',
            node: {
              id: outId,
              type: 'video',
              title: typeof input.title === 'string' && input.title ? input.title : '口播合成成片',
              width: 380,
              height: 240,
              position: pos,
              metadata: {
                status: 'success',
                storageKey: composed.storageKey,
                mimeType: 'video/mp4',
                durationMs: composed.durationMs,
              },
            },
          },
          ...rawSegments.map((seg) => ({
            type: 'connect_nodes',
            connection: { id: uid('edge'), fromNodeId: seg.videoNodeId, toNodeId: outId },
          })),
        ];
        session.transact({ ops });
        return { composedNodeId: outId, ...composed };
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_compose_video',
    value: {
      command: composeCmd,
      description:
        '使用本地 FFmpeg 一次合成多镜头口播成片：fit 默认 "audio"（每段配音结束后 +0.4 秒自动裁掉多余视频画面，视频原声被配音替换），支持垫入 musicNodeId 背景音乐（musicVolume 默认 0.2），在画布生成新成片节点并返回 warnings。',
    },
  });

  // 3. canvas_trim_video & canvas_set_video_volume & canvas_save_video_frame
  const trimCmd = defineCommand({
    id: 'builtin:halo_canvas_trim_video',
    scope: 'project',
    input: z.object({ videoNodeId: z.string(), startSec: z.number().min(0), endSec: z.number().positive() }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: trimCmd.id,
    value: {
      command: trimCmd,
      title: '无损裁剪视频节点时长',
      run: async (input, ctx) => {
        const session = ctx.capabilities.use(canvasSession);
        const vNode = session.snapshot().nodes.find((n) => n.id === input.videoNodeId);
        if (!vNode) throw new Error(`未找到视频节点：${String(input.videoNodeId)}`);
        const res = await haloLocalApi<{ storageKey: string; durationMs: number }>('/api/halo/media/trim-video', {
          method: 'POST',
          body: { storageKey: extractStorageKey(vNode.metadata), startSec: input.startSec, endSec: input.endSec },
        });
        const newId = uid('video_trim');
        session.transact({
          ops: [
            {
              type: 'add_node',
              node: {
                id: newId,
                type: 'video',
                title: `${vNode.title} (裁剪)`,
                width: vNode.width,
                height: vNode.height,
                position: { x: vNode.position.x + vNode.width + 80, y: vNode.position.y },
                metadata: { status: 'success', storageKey: res.storageKey, mimeType: 'video/mp4', durationMs: res.durationMs },
              },
            },
            { type: 'connect_nodes', connection: { id: uid('edge'), fromNodeId: vNode.id, toNodeId: newId } },
          ],
        });
        return { trimmedNodeId: newId, ...res };
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_trim_video',
    value: { command: trimCmd, description: '无损裁剪单个视频节点的起止秒数，输出为新视频节点，绝不修改原视频文件。' },
  });

  // 4. canvas_import_from_link & canvas_split_replica & canvas_tail_continue
  const importLinkCmd = defineCommand({
    id: 'builtin:halo_canvas_import_from_link',
    scope: 'project',
    input: z.object({ url: z.string().min(4) }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: importLinkCmd.id,
    value: {
      command: importLinkCmd,
      title: '从分享链接导入素材至画布',
      run: async (input, ctx) => {
        const imported = await haloLocalApi<{
          platform: string;
          title: string;
          summaryText: string;
          mediaKind: 'video' | 'image' | 'webpage';
          mediaStorageKey?: string;
        }>('/api/halo/replica/import-link', { method: 'POST', body: { url: input.url } });

        const session = ctx.capabilities.use(canvasSession);
        const pos = nextFreePosition(ctx);
        const textId = uid('link_note');
        const ops: Array<Record<string, unknown>> = [
          {
            type: 'add_node',
            node: {
              id: textId,
              type: 'text',
              title: imported.title,
              width: 320,
              height: 180,
              position: pos,
              metadata: { status: 'idle', content: imported.summaryText },
            },
          },
        ];
        let mediaNodeId: string | undefined;
        if (imported.mediaStorageKey && (imported.mediaKind === 'video' || imported.mediaKind === 'image')) {
          mediaNodeId = uid('link_media');
          ops.push(
            {
              type: 'add_node',
              node: {
                id: mediaNodeId,
                type: imported.mediaKind,
                title: `${imported.title} (${imported.mediaKind})`,
                width: 340,
                height: 220,
                position: { x: pos.x + 380, y: pos.y },
                metadata:
                  imported.mediaKind === 'video'
                    ? { status: 'success', storageKey: imported.mediaStorageKey, mimeType: 'video/mp4' }
                    : {
                        status: 'success',
                        images: [{ id: uid('img'), status: 'success', content: '', storageKey: imported.mediaStorageKey, mimeType: 'image/png', naturalWidth: 1024, naturalHeight: 1024, bytes: 0 }],
                      },
              },
            },
            { type: 'connect_nodes', connection: { id: uid('edge'), fromNodeId: textId, toNodeId: mediaNodeId } },
          );
        }
        session.transact({ ops });
        return { textNodeId: textId, mediaNodeId, ...imported };
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_import_from_link',
    value: { command: importLinkCmd, description: '解析抖音/小红书/B站/YouTube/X 分享文案或媒体直链并导入当前画布节点。' },
  });

  const splitReplicaCmd = defineCommand({
    id: 'builtin:halo_canvas_split_replica',
    scope: 'project',
    input: z.object({
      videoNodeId: z.string().optional(),
      transcriptLines: z.array(z.string()).optional(),
      styleHint: z.string().optional(),
      shotCount: z.number().int().min(1).max(12).optional(),
    }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: splitReplicaCmd.id,
    value: {
      command: splitReplicaCmd,
      title: '一键拆段复刻（含人脸构图锚点）',
      run: async (input, ctx) => {
        const session = ctx.capabilities.use(canvasSession);
        const snap = session.snapshot();
        const srcNode = typeof input.videoNodeId === 'string' ? snap.nodes.find((n) => n.id === input.videoNodeId) : undefined;
        const plan = await haloLocalApi<{
          totalDurationMs: number;
          shots: Array<{
            shotIndex: number;
            narrationText: string;
            visualPrompt: string;
            keyframeStorageKey: string;
            recommendedVideoSec: number;
          }>;
        }>('/api/halo/replica/split-shots', {
          method: 'POST',
          body: {
            video: srcNode ? { storageKey: extractStorageKey(srcNode.metadata) } : undefined,
            transcriptLines: input.transcriptLines,
            styleHint: input.styleHint,
            shotCount: input.shotCount,
          },
        });

        const basePos = nextFreePosition(ctx);
        const ops: Array<Record<string, unknown>> = [];
        const createdRows: Array<{ shotIndex: number; scriptNodeId: string; frameNodeId: string; videoNodeId: string }> = [];

        plan.shots.forEach((shot, idx) => {
          const rowY = basePos.y + idx * 290;
          const scriptId = uid(`shot${shot.shotIndex}_script`);
          const frameId = uid(`shot${shot.shotIndex}_frame`);
          const videoId = uid(`shot${shot.shotIndex}_video`);

          ops.push(
            {
              type: 'add_node',
              node: {
                id: scriptId,
                type: 'text',
                title: `镜头 ${shot.shotIndex} 旁白`,
                width: 280,
                height: 180,
                position: { x: basePos.x, y: rowY },
                metadata: { status: 'idle', content: shot.narrationText },
              },
            },
            {
              type: 'add_node',
              node: {
                id: frameId,
                type: 'image',
                title: `镜头 ${shot.shotIndex} 构图锚点参考`,
                width: 280,
                height: 180,
                position: { x: basePos.x + 360, y: rowY },
                metadata: {
                  status: 'success',
                  images: [{ id: uid('img'), status: 'success', content: '', storageKey: shot.keyframeStorageKey, mimeType: 'image/png', naturalWidth: 1280, naturalHeight: 720, bytes: 0 }],
                },
              },
            },
            {
              type: 'add_node',
              node: {
                id: videoId,
                type: 'video',
                title: `镜头 ${shot.shotIndex} 复刻视频 (${shot.recommendedVideoSec}s)`,
                width: 320,
                height: 180,
                position: { x: basePos.x + 720, y: rowY },
                metadata: { status: 'idle', prompt: shot.visualPrompt, composerContent: shot.visualPrompt, seconds: String(shot.recommendedVideoSec) },
              },
            },
            { type: 'connect_nodes', connection: { id: uid('edge'), fromNodeId: scriptId, toNodeId: frameId } },
            { type: 'connect_nodes', connection: { id: uid('edge'), fromNodeId: frameId, toNodeId: videoId } },
          );
          createdRows.push({ shotIndex: shot.shotIndex, scriptNodeId: scriptId, frameNodeId: frameId, videoNodeId: videoId });
        });

        session.transact({ ops });
        return { shotCount: createdRows.length, rows: createdRows };
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_split_replica',
    value: {
      command: splitReplicaCmd,
      description: '一键拆段复刻：按参考视频或台词拆分为多行分镜（旁白 → YuNet 人脸构图锚点抽帧 → 10 秒无字幕复刻视频配置节点），自动按行整齐排布并连线。',
    },
  });

  const tailContinueCmd = defineCommand({
    id: 'builtin:halo_canvas_tail_continue',
    scope: 'project',
    input: z.object({
      videoNodeId: z.string(),
      nextPlotPrompt: z.string(),
      referenceNodeIds: z.array(z.string()).max(4).optional(),
    }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: tailContinueCmd.id,
    value: {
      command: tailContinueCmd,
      title: '抽取尾帧续接下一镜头',
      run: async (input, ctx) => {
        const session = ctx.capabilities.use(canvasSession);
        const snap = session.snapshot();
        const vNode = snap.nodes.find((n) => n.id === input.videoNodeId);
        if (!vNode) throw new Error(`未找到源视频节点：${String(input.videoNodeId)}`);

        const refIds = (input.referenceNodeIds as string[] | undefined) ?? [];
        const taggedReferences = refIds.map((rid, idx) => ({
          nodeId: rid,
          role: idx === 0 ? 'character' : idx === 1 ? 'scene' : 'prop',
          label: snap.nodes.find((n) => n.id === rid)?.title,
        }));

        const res = await haloLocalApi<{ tailFrameStorageKey: string; continuationPrompt: string }>(
          '/api/halo/replica/tail-continue',
          {
            method: 'POST',
            body: {
              storageKey: extractStorageKey(vNode.metadata),
              nextPlotPrompt: input.nextPlotPrompt,
              taggedReferences,
            },
          },
        );

        const frameId = uid('tail_frame');
        const nextVidId = uid('tail_next_video');
        const ops: Array<Record<string, unknown>> = [
          {
            type: 'add_node',
            node: {
              id: frameId,
              type: 'image',
              title: `${vNode.title} · 精确尾帧`,
              width: 280,
              height: 180,
              position: { x: vNode.position.x + vNode.width + 80, y: vNode.position.y },
              metadata: {
                status: 'success',
                images: [{ id: uid('img'), status: 'success', content: '', storageKey: res.tailFrameStorageKey, mimeType: 'image/png', naturalWidth: 1280, naturalHeight: 720, bytes: 0 }],
              },
            },
          },
          {
            type: 'add_node',
            node: {
              id: nextVidId,
              type: 'video',
              title: '尾帧续接镜头 (10s)',
              width: 320,
              height: 180,
              position: { x: vNode.position.x + vNode.width + 440, y: vNode.position.y },
              metadata: { status: 'idle', prompt: res.continuationPrompt, composerContent: res.continuationPrompt, seconds: '10' },
            },
          },
          { type: 'connect_nodes', connection: { id: uid('edge'), fromNodeId: vNode.id, toNodeId: frameId } },
          { type: 'connect_nodes', connection: { id: uid('edge'), fromNodeId: frameId, toNodeId: nextVidId } },
          ...refIds.map((rid) => ({
            type: 'connect_nodes',
            connection: { id: uid('edge'), fromNodeId: rid, toNodeId: nextVidId },
          })),
        ];
        session.transact({ ops });
        return { tailFrameNodeId: frameId, continuationVideoNodeId: nextVidId, continuationPrompt: res.continuationPrompt };
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_tail_continue',
    value: {
      command: tailContinueCmd,
      description: '自动抽取上一视频节点的精确尾帧，并关联最多 4 张角色/场景/道具一致性参考图生成续接视频配置节点，防止人物变脸跳戏。',
    },
  });

  // 5. Voice Clone Audio Generation (`canvas_generate_audio`) & Outputs Inspection (`canvas_get_outputs`)
  const genAudioCmd = defineCommand({
    id: 'builtin:halo_canvas_generate_audio',
    scope: 'project',
    input: z.object({
      prompt: z.string().min(1),
      audioVoice: z.string().optional(),
      sourceNodeId: z.string().optional(),
      speed: z.number().optional(),
    }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: genAudioCmd.id,
    value: {
      command: genAudioCmd,
      title: '生成旁白配音（支持我的声音复刻）',
      run: async (input, ctx) => {
        const synth = await haloLocalApi<{
          storageKey: string;
          durationMs: number;
          actualModel: string;
          actualVoice: string;
          mimeType: string;
        }>('/api/halo/voice/synthesize', {
          method: 'POST',
          body: {
            text: input.prompt,
            requestedVoice: input.audioVoice,
            speed: input.speed,
          },
        });
        const session = ctx.capabilities.use(canvasSession);
        const snap = session.snapshot();
        const srcNode = typeof input.sourceNodeId === 'string' ? snap.nodes.find((n) => n.id === input.sourceNodeId) : undefined;
        const pos = srcNode
          ? { x: srcNode.position.x + srcNode.width + 80, y: srcNode.position.y }
          : nextFreePosition(ctx);
        const audioId = uid('voice_node');
        const ops: Array<Record<string, unknown>> = [
          {
            type: 'add_node',
            node: {
              id: audioId,
              type: 'audio',
              title: `配音 · ${synth.actualVoice}`,
              width: 300,
              height: 150,
              position: pos,
              metadata: {
                status: 'success',
                storageKey: synth.storageKey,
                mimeType: synth.mimeType,
                durationMs: synth.durationMs,
                actualModel: synth.actualModel,
                actualVoice: synth.actualVoice,
              },
            },
          },
        ];
        if (srcNode) {
          ops.push({ type: 'connect_nodes', connection: { id: uid('edge'), fromNodeId: srcNode.id, toNodeId: audioId } });
        }
        session.transact({ ops });
        return { audioNodeId: audioId, ...synth };
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_generate_audio',
    value: {
      command: genAudioCmd,
      description: '为单句旁白生成配音音频节点（不传 audioVoice 时自动使用用户在音频设置里选定的「我的声音」参考音色），返回精确 durationMs、actualModel 与 actualVoice。',
    },
  });

  const getOutputsCmd = defineCommand({
    id: 'builtin:halo_canvas_get_outputs',
    scope: 'project',
    input: z.object({ nodeId: z.string() }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: getOutputsCmd.id,
    value: {
      command: getOutputsCmd,
      title: '读取节点下游产出结果',
      run: (input, ctx) => {
        const snap = ctx.capabilities.use(canvasSession).snapshot();
        const outIds = snap.connections.filter((c) => c.fromNodeId === input.nodeId).map((c) => c.toNodeId);
        const outputs = snap.nodes
          .filter((n) => outIds.includes(n.id))
          .map((n) => ({
            id: n.id,
            type: n.type,
            title: n.title,
            status: n.metadata?.status,
            durationMs: n.metadata?.durationMs,
            actualModel: n.metadata?.actualModel,
            actualVoice: n.metadata?.actualVoice,
            storageKey: extractStorageKey(n.metadata),
          }));
        return { sourceNodeId: input.nodeId, outputs };
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_get_outputs',
    value: { command: getOutputsCmd, readOnly: true, description: '按源节点或配置节点编号读取下游产出的配音、图片或视频节点编号及真实 durationMs。' },
  });

  // 6. Multi-Platform Publisher Tools (`publisher_status` & `canvas_publish`)
  const pubStatusCmd = defineCommand({
    id: 'builtin:halo_publisher_status',
    scope: 'workspace',
    input: z.object({}),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: pubStatusCmd.id,
    value: {
      command: pubStatusCmd,
      title: '查询多平台发布账号与字数限制',
      run: () => haloLocalApi('/api/halo/publisher/status'),
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:publisher_status',
    value: {
      command: pubStatusCmd,
      readOnly: true,
      description: '查询已绑定的抖音/小红书/B站/视频号/快手/YouTube/X 创作者账号、各平台 titleMax/descMax 字数上限、是否支持封面图及 allowDirectPublish 状态。',
    },
  });

  const publishCmd = defineCommand({
    id: 'builtin:halo_canvas_publish',
    scope: 'project',
    input: z.object({
      platform: z.enum(['douyin', 'xiaohongshu', 'bilibili', 'channels', 'kuaishou', 'youtube', 'x']),
      accountId: z.string().optional(),
      videoNodeId: z.string(),
      coverNodeId: z.string().optional(),
      title: z.string().optional(),
      description: z.string(),
      topics: z.array(z.string()).optional(),
    }),
    output: z.unknown(),
  });
  builtinPlugin.extensions.contribute(commands, {
    id: publishCmd.id,
    value: {
      command: publishCmd,
      title: '发布画布成片至社交平台',
      run: async (input, ctx) => {
        const snap = ctx.capabilities.use(canvasSession).snapshot();
        const vNode = snap.nodes.find((n) => n.id === input.videoNodeId);
        if (!vNode) throw new Error(`未找到成片视频节点：${String(input.videoNodeId)}`);
        const cNode = typeof input.coverNodeId === 'string' ? snap.nodes.find((n) => n.id === input.coverNodeId) : undefined;
        return haloLocalApi('/api/halo/publisher/publish', {
          method: 'POST',
          body: {
            ...input,
            videoStorageKey: extractStorageKey(vNode.metadata),
            coverStorageKey: cNode ? extractStorageKey(cNode.metadata) : undefined,
          },
        });
      },
    },
  });
  builtinPlugin.extensions.contribute(agentTools, {
    id: 'builtin:canvas_publish',
    value: {
      command: publishCmd,
      description:
        '将画布成片节点提交至多平台发布中心：严格校验平台 titleMax/descMax 字数上限（X 不支持自选封面 coverNodeId）；默认填入发布窗口等待用户确认，仅当用户开启 allowDirectPublish 时直接发布。',
    },
  });
}
