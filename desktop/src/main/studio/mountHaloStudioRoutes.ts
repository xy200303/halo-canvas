import { shell } from 'electron';
import express, { type Express } from 'express';
import {
  deriveDeviceFingerprint,
  FREE_DEFAULT_ENTITLEMENTS,
  verifyEntitlementJwt,
  type HaloEntitlementClaims,
} from '../commercial/EntitlementGuard';
import type { SqliteCommercialStore } from '../commercial/SqliteCommercialStore';
import { FfmpegStudioService } from '../media/FfmpegStudioService';
import { ReplicaService } from '../media/ReplicaService';
import { PoolAndBackupService } from './PoolAndBackupService';
import { PublisherService } from './PublisherService';
import { VoiceCloneService } from './VoiceCloneService';

function readClaims(store: SqliteCommercialStore): HaloEntitlementClaims {
  const fp = deriveDeviceFingerprint();
  const st = store.readState();
  if (st.entitlementJwt && st.entitlementPublicKeyHex) {
    try {
      return verifyEntitlementJwt(st.entitlementJwt, st.entitlementPublicKeyHex, fp);
    } catch {
      // fall back to free entitlements
    }
  }
  return {
    sub: 'local_guest',
    plan_code: 'free',
    tier_level: 0,
    device_fingerprint: fp,
    issued_at: Math.floor(Date.now() / 1000),
    token_expires_at: Math.floor(Date.now() / 1000) + 86400,
    subscription_expires_at: null,
    entitlements: FREE_DEFAULT_ENTITLEMENTS,
  };
}

export function mountHaloStudioRoutes(
  app: Express,
  workspaceDir: string,
  getGatewayUrl: () => string,
  sqliteStore: SqliteCommercialStore,
): void {
  const ffmpegSvc = new FfmpegStudioService(workspaceDir, getGatewayUrl);
  const voiceSvc = new VoiceCloneService(sqliteStore, getGatewayUrl, ffmpegSvc);
  const replicaSvc = new ReplicaService(ffmpegSvc, getGatewayUrl, voiceSvc);
  const publisherSvc = new PublisherService(sqliteStore, getGatewayUrl);
  const poolBackupSvc = new PoolAndBackupService(sqliteStore, workspaceDir);

  // Trigger daily automatic canvas backup on startup (non-blocking)
  try {
    poolBackupSvc.runDailyAutoBackup(false);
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
      const data = await ffmpegSvc.probeMedia(req.body ?? {});
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/media/compose-video', async (req, res) => {
    try {
      const data = await ffmpegSvc.composeSpeechLedVideo(req.body);
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/media/trim-video', async (req, res) => {
    try {
      const data = await ffmpegSvc.trimVideo(
        { storageKey: req.body?.storageKey, filePath: req.body?.filePath },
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
        { storageKey: req.body?.storageKey, filePath: req.body?.filePath },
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
        { storageKey: req.body?.storageKey, filePath: req.body?.filePath },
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

  app.post('/api/halo/replica/split-shots', async (req, res) => {
    try {
      const data = await replicaSvc.splitReplicaStoryboard(req.body ?? {});
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/replica/tail-continue', async (req, res) => {
    try {
      const data = await replicaSvc.buildTailContinuePlan({
        sourceVideo: { storageKey: req.body?.storageKey, filePath: req.body?.filePath },
        nextPlotPrompt: String(req.body?.nextPlotPrompt ?? ''),
        taggedReferences: Array.isArray(req.body?.taggedReferences) ? req.body.taggedReferences : [],
      });
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  // ---- 3. Multi-Platform CreatorHub Publisher ----
  app.get('/api/halo/publisher/status', (_req, res) => {
    const claims = readClaims(sqliteStore);
    res.json({ ok: true, data: publisherSvc.getStatus(claims.entitlements.max_publish_per_platform) });
  });

  app.post('/api/halo/publisher/settings', (req, res) => {
    publisherSvc.setDirectPublishAllowed(Boolean(req.body?.allowDirectPublish));
    const claims = readClaims(sqliteStore);
    res.json({ ok: true, data: publisherSvc.getStatus(claims.entitlements.max_publish_per_platform) });
  });

  app.post('/api/halo/publisher/accounts', (req, res) => {
    try {
      const claims = readClaims(sqliteStore);
      const created = publisherSvc.addAccount(req.body, claims.entitlements.max_publish_per_platform);
      res.json({ ok: true, data: created });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.delete('/api/halo/publisher/accounts/:id', (req, res) => {
    publisherSvc.removeAccount(req.params.id);
    res.json({ ok: true });
  });

  app.post('/api/halo/publisher/publish', (req, res) => {
    try {
      const task = publisherSvc.stageOrPublish(req.body);
      res.json({ ok: true, data: task });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/publisher/confirm/:id', (req, res) => {
    try {
      const task = publisherSvc.confirmPendingTask(req.params.id);
      res.json({ ok: true, data: task });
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

  // ---- 5. Muse / Doubao Account Traffic Pool & Daily Canvas Backup / Cloud Sync ----
  app.get('/api/halo/pool/status', (_req, res) => {
    res.json({ ok: true, data: poolBackupSvc.listPoolPublic(readClaims(sqliteStore)) });
  });

  app.post('/api/halo/pool/accounts', (req, res) => {
    try {
      const created = poolBackupSvc.addPoolAccount(req.body, readClaims(sqliteStore));
      res.json({ ok: true, data: created });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.delete('/api/halo/pool/accounts/:id', (req, res) => {
    poolBackupSvc.removePoolAccount(req.params.id);
    res.json({ ok: true });
  });

  app.post('/api/halo/pool/self-check', async (_req, res) => {
    const data = await poolBackupSvc.selfCheckPool();
    res.json({ ok: true, data });
  });

  app.get('/api/halo/backups', (_req, res) => {
    res.json({ ok: true, data: poolBackupSvc.listBackups() });
  });

  app.post('/api/halo/backups/run', (_req, res) => {
    const data = poolBackupSvc.runDailyAutoBackup(true);
    res.json({ ok: true, data });
  });

  app.post('/api/halo/backups/restore', (req, res) => {
    try {
      const data = poolBackupSvc.restoreBackup(String(req.body?.dateFolder ?? ''));
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/backups/cloud-sync', async (_req, res) => {
    try {
      const data = await poolBackupSvc.syncProjectsToCloud();
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.get('/api/halo/backups/cloud-projects', async (_req, res) => {
    try {
      const data = await poolBackupSvc.listCloudProjects();
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.post('/api/halo/backups/cloud-pull', async (req, res) => {
    try {
      const data = await poolBackupSvc.pullCloudProject(String(req.body?.projectId ?? ''));
      res.json({ ok: true, data });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });

  app.delete('/api/halo/backups/cloud-projects/:id', async (req, res) => {
    try {
      await poolBackupSvc.deleteCloudProject(String(req.params.id ?? ''));
      res.json({ ok: true });
    } catch (err) {
      res.status(400).json({ ok: false, message: err instanceof Error ? err.message : String(err) });
    }
  });
}
