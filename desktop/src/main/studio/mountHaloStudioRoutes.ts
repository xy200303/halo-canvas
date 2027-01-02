import { shell } from 'electron';
import express, { type Express } from 'express';
import type { ServerModelChannel } from '@infinite-canvas/server';
import type { SqliteCommercialStore } from '../commercial/SqliteCommercialStore';
import {
  FfmpegStudioService,
  type ComposeSpeechLedRequest,
  type MediaLocator,
} from '../media/FfmpegStudioService';
import { ReplicaService } from '../media/ReplicaService';
import { PoolAndBackupService } from './PoolAndBackupService';
import { PublisherService } from './PublisherService';
import { VoiceCloneService } from './VoiceCloneService';

function sanitizeHttpLocator(raw: unknown, ffmpegSvc: FfmpegStudioService): MediaLocator {
  if (!raw || typeof raw !== 'object') return {};
  const rec = raw as Record<string, unknown>;
  const filePath =
    typeof rec.filePath === 'string' && rec.filePath.trim() ? rec.filePath.trim() : undefined;
  if (filePath && !ffmpegSvc.isPathConfinedToWorkspace(filePath)) {
    throw new Error('拒绝访问工作区目录之外的本地文件路径');
  }
  return {
    storageKey: typeof rec.storageKey === 'string' ? rec.storageKey : undefined,
    collection:
      rec.collection === 'images' ? 'images' : rec.collection === 'media' ? 'media' : undefined,
    filePath,
    url: typeof rec.url === 'string' ? rec.url : undefined,
  };
}

export function mountHaloStudioRoutes(
  app: Express,
  workspaceDir: string,
  getGatewayUrl: () => string,
  sqliteStore: SqliteCommercialStore,
  readUserChannels?: () => Promise<ServerModelChannel[]>,
): void {
  const ffmpegSvc = new FfmpegStudioService(workspaceDir, getGatewayUrl);
  const voiceSvc = new VoiceCloneService(
    sqliteStore,
    getGatewayUrl,
    ffmpegSvc,
    readUserChannels,
    workspaceDir,
  );
  const replicaSvc = new ReplicaService(ffmpegSvc, getGatewayUrl, voiceSvc);
  const publisherSvc = new PublisherService(getGatewayUrl);
  const localBackupSvc = new PoolAndBackupService(sqliteStore, workspaceDir);

  // Trigger daily automatic canvas backup on startup (non-blocking)
  try {
    localBackupSvc.runDailyAutoBackup(false);
  } catch {
    // Non-fatal if workspace projects dir does not exist yet
  }

  // ---- 1. FFmpeg Speech-Led Composition, Trim, Volume & Frame Extraction ----
  app.get('/api/halo/media/capabilities', async (_req, res) => {
    const bins = await ffmpegSvc.detectBinaries();
    res.json({ ok: true, data: { ffmpegAvailable: Boolean(bins.ffmpeg), ffprobeAvailable: Boolean(bins.ffprobe), ...bins } });
  });

  app.post('/api/halo/media/probe', async (req, res) => {
    try {
      const data = await ffmpegSvc.probeMedia(sanitizeHttpLocator(req.body, ffmpegSvc));
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/media/compose-video', async (req, res) => {
    try {
      const rawBody = (req.body ?? {}) as ComposeSpeechLedRequest;
      const sanitizedReq: ComposeSpeechLedRequest = {
        ...rawBody,
        segments: Array.isArray(rawBody.segments)
          ? rawBody.segments.map((seg) => ({
              ...seg,
              video: sanitizeHttpLocator(seg?.video, ffmpegSvc),
              voice: seg?.voice ? sanitizeHttpLocator(seg.voice, ffmpegSvc) : undefined,
            }))
          : [],
        music: rawBody.music ? sanitizeHttpLocator(rawBody.music, ffmpegSvc) : undefined,
      };
      const data = await ffmpegSvc.composeSpeechLedVideo(sanitizedReq);
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/media/trim-video', async (req, res) => {
    try {
      const data = await ffmpegSvc.trimVideo(
        sanitizeHttpLocator(req.body, ffmpegSvc),
        Number(req.body?.startSec ?? 0),
        Number(req.body?.endSec ?? 5),
      );
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/media/video-volume', async (req, res) => {
    try {
      const data = await ffmpegSvc.setVideoVolume(
        sanitizeHttpLocator(req.body, ffmpegSvc),
        Number(req.body?.volume ?? 1),
      );
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/media/extract-frame', async (req, res) => {
    try {
      const data = await ffmpegSvc.extractVideoFrame(
        sanitizeHttpLocator(req.body, ffmpegSvc),
        { mode: req.body?.mode === 'timestamp' ? 'timestamp' : 'tail', timestampSec: Number(req.body?.timestampSec ?? 0) },
      );
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/media/reveal-file', (req, res) => {
    try {
      const resolved = ffmpegSvc.resolveWorkspaceAssetPath({
        storageKey: String(req.body?.storageKey ?? ''),
        collection: req.body?.collection === 'images' ? 'images' : 'media',
      });
      if (!resolved) {
        res.status(404).json({ ok: false, message: '未在本地工作区找到该媒体文件' });
        return;
      }
      shell.showItemInFolder(resolved);
      res.json({ ok: true, data: { resolvedPath: resolved } });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/media/open-external', async (req, res) => {
    try {
      const targetUrl = String(req.body?.url ?? '').trim();
      if (!/^https?:\/\//i.test(targetUrl)) {
        res.status(400).json({ ok: false, message: '仅支持打开 http/https 链接' });
        return;
      }
      await shell.openExternal(targetUrl);
      res.json({ ok: true });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  // ---- 2. Video Replica (Local Upload + Optional yt-dlp + FFmpeg Scene Cut + ASR + Vision LLM) ----
  app.post(
    '/api/halo/replica/upload-video',
    express.raw({ type: '*/*', limit: '160mb' }),
    async (req, res) => {
      try {
        const buf = Buffer.isBuffer(req.body) ? req.body : Buffer.alloc(0);
        const mime = String(
          req.headers['x-media-content-type'] || req.headers['content-type'] || 'video/mp4',
        );
        const data = await ffmpegSvc.saveUploadedVideo(new Uint8Array(buf), mime);
        res.json({ ok: true, data });
      } catch (err) {
        res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
      }
    },
  );

  app.post('/api/halo/replica/analyze-video', async (req, res) => {
    try {
      const data = await replicaSvc.analyzeReferenceVideo({
        videoStorageKey: String(req.body?.videoStorageKey ?? ''),
        adaptationGoal: String(req.body?.adaptationGoal ?? ''),
        manualTranscript:
          typeof req.body?.manualTranscript === 'string' ? req.body.manualTranscript : undefined,
        textModelValue:
          typeof req.body?.textModelValue === 'string' ? req.body.textModelValue : undefined,
        maxShots: Number.isFinite(Number(req.body?.maxShots)) ? Number(req.body.maxShots) : 5,
      });
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/replica/import-link', async (req, res) => {
    try {
      const data = await replicaSvc.importFromLink(String(req.body?.url || req.body?.text || ''));
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post(['/api/halo/replica/split-shots', '/api/halo/replica/split'], async (req, res) => {
    try {
      const body = req.body ?? {};
      const videoArg =
        body.video !== undefined
          ? sanitizeHttpLocator(body.video, ffmpegSvc)
          : body.storageKey || body.url || body.filePath
            ? sanitizeHttpLocator(body, ffmpegSvc)
            : undefined;
      const data = await replicaSvc.splitReplicaStoryboard({
        ...body,
        video: videoArg,
      });
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/replica/tail-continue', async (req, res) => {
    try {
      const data = await replicaSvc.buildTailContinuePlan({
        sourceVideo: sanitizeHttpLocator(req.body, ffmpegSvc),
        nextPlotPrompt: String(req.body?.nextPlotPrompt ?? ''),
        taggedReferences: Array.isArray(req.body?.taggedReferences) ? req.body.taggedReferences : [],
      });
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  // ---- 3. Multi-Platform Creator Specs & LLM Publish Copy Kit ----
  app.get('/api/halo/publisher/platforms', (_req, res) => {
    res.json({ ok: true, data: publisherSvc.getPlatforms() });
  });

  app.post('/api/halo/publisher/validate', (req, res) => {
    try {
      const data = publisherSvc.validatePlatformCopy(req.body ?? {});
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/publisher/generate-copy', async (req, res) => {
    try {
      const data = await publisherSvc.generatePlatformPublishKit({
        projectTitle: String(req.body?.projectTitle ?? ''),
        scriptSummary: String(req.body?.scriptSummary ?? ''),
        textModelValue:
          typeof req.body?.textModelValue === 'string' ? req.body.textModelValue : undefined,
      });
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  // ---- 4. Voice Cloning ("我的声音") & Unified Channel TTS / ASR ----
  app.get('/api/halo/voice/status', async (_req, res) => {
    try {
      res.json({ ok: true, data: await voiceSvc.getStatus() });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/voice/profiles', (req, res) => {
    try {
      const created = voiceSvc.saveVoiceProfile(req.body);
      res.json({ ok: true, data: created });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post(
    '/api/halo/voice/upload-sample',
    express.raw({ type: '*/*', limit: '26mb' }),
    async (req, res) => {
      try {
        const buf = Buffer.isBuffer(req.body) ? req.body : Buffer.alloc(0);
        const mime = String(req.headers['x-media-content-type'] || req.headers['content-type'] || 'audio/wav');
        const data = await voiceSvc.uploadReferenceSample(new Uint8Array(buf), mime);
        res.json({ ok: true, data });
      } catch (err) {
        res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
      }
    },
  );

  app.post('/api/halo/voice/select', async (req, res) => {
    try {
      voiceSvc.selectVoice(String(req.body?.voiceId ?? ''));
      res.json({ ok: true, data: await voiceSvc.getStatus() });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/voice/select-model', async (req, res) => {
    try {
      voiceSvc.selectAudioModel(String(req.body?.modelValue ?? ''));
      res.json({ ok: true, data: await voiceSvc.getStatus() });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.delete('/api/halo/voice/profiles/:id', async (req, res) => {
    voiceSvc.deleteVoice(req.params.id);
    res.json({ ok: true, data: await voiceSvc.getStatus() });
  });

  app.post('/api/halo/voice/synthesize', async (req, res) => {
    try {
      const data = await voiceSvc.synthesizeSpeech(req.body ?? {});
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/voice/transcribe', async (req, res) => {
    try {
      const data = await voiceSvc.transcribeAudio(req.body ?? {});
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  // ---- 5. Local Daily Canvas Backup Snapshots ----
  app.get('/api/halo/backups', (_req, res) => {
    res.json({ ok: true, data: localBackupSvc.listBackups() });
  });

  app.post('/api/halo/backups/run', (_req, res) => {
    const data = localBackupSvc.runDailyAutoBackup(true);
    res.json({ ok: true, data });
  });

  app.post('/api/halo/backups/restore', (req, res) => {
    try {
      const data = localBackupSvc.restoreBackup(String(req.body?.dateFolder ?? ''));
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/backups/cloud-sync', async (_req, res) => {
    try {
      const data = await localBackupSvc.syncProjectsToCloud();
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });
}
