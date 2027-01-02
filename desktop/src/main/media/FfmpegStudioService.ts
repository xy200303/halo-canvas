import { execFile } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, realpathSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve, sep } from 'node:path';
import { promisify } from 'node:util';

const execFileAsync = promisify(execFile);

export interface MediaLocator {
  storageKey?: string;
  collection?: 'media' | 'images';
  filePath?: string;
  url?: string;
}

export interface MediaProbeResult {
  ffmpegAvailable: boolean;
  durationMs: number;
  width: number;
  height: number;
  hasAudio: boolean;
  videoCodec: string;
  audioCodec: string;
  resolvedPath: string;
}

export interface ComposeSegmentInput {
  video: MediaLocator;
  voice?: MediaLocator;
  trimStartSec?: number;
  trimEndSec?: number;
  mirror?: boolean;
  fallbackVideoDurationMs?: number;
  fallbackVoiceDurationMs?: number;
}

export interface ComposeSpeechLedRequest {
  segments: ComposeSegmentInput[];
  fit?: 'audio' | 'video';
  music?: MediaLocator;
  musicVolume?: number;
}

export interface ComposeSpeechLedResult {
  storageKey: string;
  durationMs: number;
  fit: 'audio' | 'video';
  musicVolume: number;
  segmentCount: number;
  warnings: string[];
  ffmpegUsed: boolean;
}

function safeAssetFilenameBase(key: string): string {
  return /^[a-z0-9_-]{1,100}$/.test(key)
    ? key
    : createHash('sha256').update(key).digest('hex');
}

export class FfmpegStudioService {
  private readonly workspaceDir: string;
  private readonly getGatewayUrl: () => string;
  private cachedBins: { ffmpeg: string | null; ffprobe: string | null; ytdlp: string | null } | null = null;

  constructor(workspaceDir: string, getGatewayUrl: () => string) {
    this.workspaceDir = workspaceDir;
    this.getGatewayUrl = getGatewayUrl;
  }

  async detectBinaries(): Promise<{ ffmpeg: string | null; ffprobe: string | null; ytdlp: string | null }> {
    if (this.cachedBins) return this.cachedBins;
    const ext = process.platform === 'win32' ? '.exe' : '';
    const resBin = process.resourcesPath ? join(process.resourcesPath, 'bin') : '';
    const homeBin = join(process.env.USERPROFILE || process.env.HOME || '', '.halocanvas', 'bin');

    const findBin = async (envVar: string | undefined, name: string, versionFlag = '-version'): Promise<string | null> => {
      const candidates = [
        envVar,
        homeBin ? join(homeBin, `${name}${ext}`) : '',
        resBin ? join(resBin, `${name}${ext}`) : '',
        `${name}${ext}`,
      ].filter((v): v is string => Boolean(v && v.trim()));

      for (const candidate of candidates) {
        try {
          await execFileAsync(candidate, [versionFlag], { timeout: 4000, windowsHide: true });
          return candidate;
        } catch {
          // try next candidate
        }
      }
      return null;
    };

    const [ffmpeg, ffprobe, ytdlp] = await Promise.all([
      findBin(process.env.FFMPEG_PATH, 'ffmpeg', '-version'),
      findBin(process.env.FFPROBE_PATH, 'ffprobe', '-version'),
      findBin(process.env.YTDLP_PATH, 'yt-dlp', '--version'),
    ]);
    this.cachedBins = { ffmpeg, ffprobe, ytdlp };
    return this.cachedBins;
  }

  isPathConfinedToWorkspace(candidatePath: string): boolean {
    const resolvedWorkspace = resolve(this.workspaceDir);
    const workspacePrefix = resolvedWorkspace.endsWith(sep)
      ? resolvedWorkspace
      : `${resolvedWorkspace}${sep}`;
    const resolvedCandidate = resolve(candidatePath);
    const matchesPrefix = (target: string, prefix: string) =>
      process.platform === 'win32'
        ? target.toLowerCase().startsWith(prefix.toLowerCase())
        : target.startsWith(prefix);

    if (!matchesPrefix(resolvedCandidate, workspacePrefix)) {
      return false;
    }
    if (existsSync(resolvedCandidate)) {
      try {
        const realCandidate = realpathSync(resolvedCandidate);
        const realWorkspace = existsSync(resolvedWorkspace)
          ? realpathSync(resolvedWorkspace)
          : resolvedWorkspace;
        const realPrefix = realWorkspace.endsWith(sep) ? realWorkspace : `${realWorkspace}${sep}`;
        return matchesPrefix(realCandidate, realPrefix);
      } catch {
        return false;
      }
    }
    return true;
  }

  resolveWorkspaceAssetPath(locator: MediaLocator): string | null {
    if (locator.filePath && locator.filePath.trim()) {
      if (!this.isPathConfinedToWorkspace(locator.filePath)) {
        throw new Error('拒绝访问工作区目录之外的本地文件路径');
      }
      const resolved = resolve(locator.filePath);
      if (existsSync(resolved)) {
        return resolved;
      }
    }
    if (!locator.storageKey) return null;
    const base = safeAssetFilenameBase(locator.storageKey);
    const collections = locator.collection ? [locator.collection] : ['media', 'images'];
    const exts = ['mp4', 'webm', 'mov', 'mp3', 'wav', 'm4a', 'ogg', 'png', 'jpg', 'webp'];
    for (const col of collections) {
      for (const ext of exts) {
        const candidate = join(this.workspaceDir, 'assets', col, `${base}.${ext}`);
        if (existsSync(candidate)) return candidate;
      }
    }
    return null;
  }

  private async saveBufferToWorkspace(
    collection: 'media' | 'images',
    mimeType: string,
    bytes: Buffer,
  ): Promise<string> {
    const key = `halo_${collection}_${Date.now()}_${randomUUID().slice(0, 8)}`;
    const localToken = process.env.HALO_LOCAL_TOKEN?.trim();
    const resp = await fetch(`${this.getGatewayUrl()}/api/assets/${collection}/${key}`, {
      method: 'PUT',
      headers: {
        'Content-Type': mimeType,
        'x-canvas-client-id': 'halo-media-engine',
        ...(localToken ? { 'x-halo-local-token': localToken } : {}),
      },
      body: new Uint8Array(bytes),
    });
    if (!resp.ok) {
      throw new Error(`写入工作区媒体存储失败 (HTTP ${resp.status})`);
    }
    return key;
  }

  async probeMedia(locator: MediaLocator, fallbackDurationMs = 5000): Promise<MediaProbeResult> {
    const resolvedPath = this.resolveWorkspaceAssetPath(locator) ?? '';
    const bins = await this.detectBinaries();
    if (!bins.ffprobe || !resolvedPath) {
      return {
        ffmpegAvailable: Boolean(bins.ffmpeg),
        durationMs: fallbackDurationMs,
        width: 1280,
        height: 720,
        hasAudio: true,
        videoCodec: 'h264',
        audioCodec: 'aac',
        resolvedPath,
      };
    }

    try {
      const { stdout } = await execFileAsync(
        bins.ffprobe,
        ['-v', 'quiet', '-print_format', 'json', '-show_format', '-show_streams', resolvedPath],
        { timeout: 10000, windowsHide: true },
      );
      const parsed = JSON.parse(stdout) as {
        format?: { duration?: string };
        streams?: Array<{ codec_type?: string; codec_name?: string; width?: number; height?: number; duration?: string }>;
      };
      const vStream = parsed.streams?.find((s) => s.codec_type === 'video');
      const aStream = parsed.streams?.find((s) => s.codec_type === 'audio');
      const durSec = Number(parsed.format?.duration || vStream?.duration || aStream?.duration || 0);
      return {
        ffmpegAvailable: Boolean(bins.ffmpeg),
        durationMs: durSec > 0 ? Math.round(durSec * 1000) : fallbackDurationMs,
        width: vStream?.width ?? 1280,
        height: vStream?.height ?? 720,
        hasAudio: Boolean(aStream),
        videoCodec: vStream?.codec_name ?? '',
        audioCodec: aStream?.codec_name ?? '',
        resolvedPath,
      };
    } catch {
      return {
        ffmpegAvailable: Boolean(bins.ffmpeg),
        durationMs: fallbackDurationMs,
        width: 1280,
        height: 720,
        hasAudio: true,
        videoCodec: 'h264',
        audioCodec: 'aac',
        resolvedPath,
      };
    }
  }

  /**
   * HaloCanvas `speech-led` natural narration video composition:
   * - `fit: 'audio'` (default): trims each shot to `voiceDuration + 0.4s` breathing padding;
   * - Replaces shot original audio with voiceover (played once), concatenates all shots,
   *   and ducks optional BGM underneath at `musicVolume` (default 0.2).
   */
  async composeSpeechLedVideo(req: ComposeSpeechLedRequest): Promise<ComposeSpeechLedResult> {
    if (!Array.isArray(req.segments) || req.segments.length === 0) {
      throw new Error('至少需要提供 1 个分镜片段进行合成');
    }
    const fit = req.fit === 'video' ? 'video' : 'audio';
    const musicVolume = typeof req.musicVolume === 'number' ? Math.min(1, Math.max(0, req.musicVolume)) : 0.2;
    const warnings: string[] = [];
    const bins = await this.detectBinaries();

    const prepared: Array<{
      videoPath: string;
      voicePath: string;
      clipDurationSec: number;
      trimStartSec: number;
      mirror: boolean;
      hasAudio: boolean;
    }> = [];

    let totalDurationMs = 0;

    for (let i = 0; i < req.segments.length; i++) {
      const seg = req.segments[i];
      const vProbe = await this.probeMedia(seg.video, seg.fallbackVideoDurationMs ?? 10000);
      const startSec = Math.max(0, seg.trimStartSec ?? 0);
      const rawEndSec = seg.trimEndSec && seg.trimEndSec > startSec ? seg.trimEndSec : vProbe.durationMs / 1000;
      const availableVideoSec = Math.max(0.5, rawEndSec - startSec);

      let voicePath = '';
      let targetClipSec = availableVideoSec;

      if (seg.voice && (seg.voice.storageKey || seg.voice.filePath)) {
        const aProbe = await this.probeMedia(seg.voice, seg.fallbackVoiceDurationMs ?? 4500);
        voicePath = aProbe.resolvedPath;
        const voiceSec = aProbe.durationMs / 1000;
        if (voiceSec > availableVideoSec + 0.05) {
          warnings.push(
            `镜头 #${i + 1} 配音时长 (${voiceSec.toFixed(1)}s) 超过可用视频时长 (${availableVideoSec.toFixed(1)}s)，建议精简旁白或拆分为两个 10 秒镜头`,
          );
        }
        if (fit === 'audio') {
          targetClipSec = Math.min(availableVideoSec, voiceSec + 0.4);
        }
      }

      totalDurationMs += Math.round(targetClipSec * 1000);
      prepared.push({
        videoPath: vProbe.resolvedPath,
        voicePath,
        clipDurationSec: Number(targetClipSec.toFixed(3)),
        trimStartSec: startSec,
        mirror: Boolean(seg.mirror),
        hasAudio: vProbe.hasAudio,
      });
    }

    const allFilesExist = prepared.every((p) => p.videoPath && existsSync(p.videoPath));
    if (!allFilesExist) {
      throw new Error('部分分镜源视频未在本地工作区找到，请确认视频节点已生成完成后重试');
    }
    if (!bins.ffmpeg) {
      throw new Error('本机未检测到 FFmpeg 可执行文件，请先安装 FFmpeg 后再执行多镜头口播合成');
    }

    const workTmp = join(tmpdir(), `halocanvas-compose-${randomUUID()}`);
    mkdirSync(workTmp, { recursive: true });

    try {
      const normalizedSegmentFiles: string[] = [];
      for (let i = 0; i < prepared.length; i++) {
        const seg = prepared[i];
        const segOut = join(workTmp, `seg_${i}.mp4`);
        const vfChain = [
          seg.mirror ? 'hflip' : '',
          'scale=1280:720:force_original_aspect_ratio=decrease',
          'pad=1280:720:(ow-iw)/2:(oh-ih)/2',
          'setsar=1',
          'fps=30',
        ]
          .filter(Boolean)
          .join(',');

        const args: string[] = ['-y', '-ss', String(seg.trimStartSec), '-t', String(seg.clipDurationSec), '-i', seg.videoPath];
        if (seg.voicePath && existsSync(seg.voicePath)) {
          args.push(
            '-i',
            seg.voicePath,
            '-filter_complex',
            `[0:v]${vfChain}[v];[1:a]apad,atrim=0:${seg.clipDurationSec},asetpts=PTS-STARTPTS[a]`,
            '-map',
            '[v]',
            '-map',
            '[a]',
          );
        } else if (seg.hasAudio) {
          args.push('-vf', vfChain, '-map', '0:v:0', '-map', '0:a:0');
        } else {
          args.push(
            '-f',
            'lavfi',
            '-t',
            String(seg.clipDurationSec),
            '-i',
            'anullsrc=channel_layout=stereo:sample_rate=44100',
            '-vf',
            vfChain,
            '-map',
            '0:v:0',
            '-map',
            '1:a:0',
          );
        }
        args.push('-c:v', 'libx264', '-preset', 'veryfast', '-pix_fmt', 'yuv420p', '-c:a', 'aac', '-ar', '44100', '-ac', '2', segOut);
        await execFileAsync(bins.ffmpeg, args, { timeout: 120000, windowsHide: true });
        normalizedSegmentFiles.push(segOut);
      }

      const concatOut = join(workTmp, 'concat.mp4');
      if (normalizedSegmentFiles.length === 1) {
        await execFileAsync(bins.ffmpeg, ['-y', '-i', normalizedSegmentFiles[0], '-c', 'copy', concatOut], {
          timeout: 60000,
          windowsHide: true,
        });
      } else {
        const inputs: string[] = ['-y'];
        const filterInputs: string[] = [];
        normalizedSegmentFiles.forEach((f, idx) => {
          inputs.push('-i', f);
          filterInputs.push(`[${idx}:v][${idx}:a]`);
        });
        inputs.push(
          '-filter_complex',
          `${filterInputs.join('')}concat=n=${normalizedSegmentFiles.length}:v=1:a=1[v][a]`,
          '-map',
          '[v]',
          '-map',
          '[a]',
          '-c:v',
          'libx264',
          '-preset',
          'veryfast',
          '-c:a',
          'aac',
          concatOut,
        );
        await execFileAsync(bins.ffmpeg, inputs, { timeout: 180000, windowsHide: true });
      }

      let finalFile = concatOut;
      const musicPath = req.music ? this.resolveWorkspaceAssetPath(req.music) : null;
      if (musicPath && existsSync(musicPath) && musicVolume > 0) {
        const mixedOut = join(workTmp, 'final_bgm.mp4');
        await execFileAsync(
          bins.ffmpeg,
          [
            '-y',
            '-i',
            concatOut,
            '-stream_loop',
            '-1',
            '-i',
            musicPath,
            '-filter_complex',
            `[1:a]volume=${musicVolume.toFixed(3)}[bgm];[0:a][bgm]amix=inputs=2:duration=first:dropout_transition=2[aout]`,
            '-map',
            '0:v:0',
            '-map',
            '[aout]',
            '-c:v',
            'copy',
            '-c:a',
            'aac',
            '-shortest',
            mixedOut,
          ],
          { timeout: 120000, windowsHide: true },
        );
        finalFile = mixedOut;
      }

      const storageKey = await this.saveBufferToWorkspace('media', 'video/mp4', readFileSync(finalFile));
      return {
        storageKey,
        durationMs: totalDurationMs,
        fit,
        musicVolume,
        segmentCount: req.segments.length,
        warnings,
        ffmpegUsed: true,
      };
    } finally {
      rmSync(workTmp, { recursive: true, force: true });
    }
  }

  async trimVideo(locator: MediaLocator, startSec: number, endSec: number): Promise<{ storageKey: string; durationMs: number; ffmpegUsed: boolean }> {
    const src = this.resolveWorkspaceAssetPath(locator);
    const bins = await this.detectBinaries();
    const safeStart = Math.max(0, startSec);
    const clipSec = Math.max(0.5, endSec - safeStart);
    if (!src || !existsSync(src)) {
      throw new Error('未在本地工作区找到待裁剪的源视频文件');
    }
    if (!bins.ffmpeg) {
      throw new Error('本机未检测到 FFmpeg 可执行文件，无法裁剪视频');
    }

    const tmpOut = join(tmpdir(), `halocanvas-trim-${randomUUID()}.mp4`);
    try {
      await execFileAsync(
        bins.ffmpeg,
        ['-y', '-ss', String(safeStart), '-t', String(clipSec), '-i', src, '-c:v', 'libx264', '-preset', 'veryfast', '-c:a', 'aac', tmpOut],
        { timeout: 90000, windowsHide: true },
      );
      const storageKey = await this.saveBufferToWorkspace('media', 'video/mp4', readFileSync(tmpOut));
      return { storageKey, durationMs: Math.round(clipSec * 1000), ffmpegUsed: true };
    } finally {
      rmSync(tmpOut, { force: true });
    }
  }

  async setVideoVolume(locator: MediaLocator, volume: number): Promise<{ storageKey: string; ffmpegUsed: boolean }> {
    const src = this.resolveWorkspaceAssetPath(locator);
    const bins = await this.detectBinaries();
    const safeVol = Math.max(0, Math.min(3, volume));
    if (!src || !existsSync(src)) {
      throw new Error('未在本地工作区找到待调音的源视频文件');
    }
    if (!bins.ffmpeg) {
      throw new Error('本机未检测到 FFmpeg 可执行文件，无法调节视频音量');
    }
    const tmpOut = join(tmpdir(), `halocanvas-vol-${randomUUID()}.mp4`);
    try {
      await execFileAsync(
        bins.ffmpeg,
        ['-y', '-i', src, '-af', `volume=${safeVol.toFixed(3)}`, '-c:v', 'copy', '-c:a', 'aac', tmpOut],
        { timeout: 60000, windowsHide: true },
      );
      const storageKey = await this.saveBufferToWorkspace('media', 'video/mp4', readFileSync(tmpOut));
      return { storageKey, ffmpegUsed: true };
    } finally {
      rmSync(tmpOut, { force: true });
    }
  }

  async extractVideoFrame(
    locator: MediaLocator,
    options: { mode: 'tail' | 'timestamp'; timestampSec?: number } = { mode: 'tail' },
  ): Promise<{ storageKey: string; ffmpegUsed: boolean }> {
    const src = this.resolveWorkspaceAssetPath(locator);
    const bins = await this.detectBinaries();
    if (!src || !existsSync(src)) {
      throw new Error('未在本地工作区找到源视频文件，无法抽取视频帧');
    }
    if (!bins.ffmpeg) {
      throw new Error('本机未检测到 FFmpeg 可执行文件，无法抽取视频帧');
    }

    const tmpPng = join(tmpdir(), `halocanvas-frame-${randomUUID()}.png`);
    try {
      const seekArgs =
        options.mode === 'tail'
          ? ['-sseof', '-0.15', '-i', src]
          : ['-ss', String(Math.max(0, options.timestampSec ?? 0)), '-i', src];
      await execFileAsync(bins.ffmpeg, ['-y', ...seekArgs, '-frames:v', '1', tmpPng], {
        timeout: 30000,
        windowsHide: true,
      });
      const storageKey = await this.saveBufferToWorkspace('images', 'image/png', readFileSync(tmpPng));
      return { storageKey, ffmpegUsed: true };
    } finally {
      rmSync(tmpPng, { force: true });
    }
  }

  async saveUploadedVideo(rawBytes: Uint8Array, mimeType = 'video/mp4'): Promise<{
    storageKey: string;
    posterStorageKey: string;
    durationMs: number;
    width: number;
    height: number;
    hasAudio: boolean;
    ffmpegAvailable: boolean;
  }> {
    if (rawBytes.byteLength === 0) {
      throw new Error('上传的视频文件为空');
    }
    const cleanMime = (mimeType || 'video/mp4').split(';')[0].trim().toLowerCase() || 'video/mp4';
    const storageKey = await this.saveBufferToWorkspace('media', cleanMime, Buffer.from(rawBytes));
    const probe = await this.probeMedia({ storageKey, collection: 'media' }, 15000);
    const poster = await this.extractVideoFrame(
      { storageKey, collection: 'media' },
      { mode: 'timestamp', timestampSec: Math.min(1.0, Math.max(0.1, probe.durationMs / 4000)) },
    );
    return {
      storageKey,
      posterStorageKey: poster.storageKey,
      durationMs: probe.durationMs,
      width: probe.width,
      height: probe.height,
      hasAudio: probe.hasAudio,
      ffmpegAvailable: probe.ffmpegAvailable,
    };
  }

  async downloadVideoViaYtDlp(targetUrl: string): Promise<{ storageKey: string } | null> {
    const bins = await this.detectBinaries();
    if (!bins.ytdlp) return null;
    const tmpDir = join(tmpdir(), `halocanvas-ytdlp-${randomUUID()}`);
    mkdirSync(tmpDir, { recursive: true });
    const outPath = join(tmpDir, 'resolved.mp4');
    try {
      await execFileAsync(
        bins.ytdlp,
        [
          '--no-playlist',
          '--max-filesize',
          '120M',
          '-f',
          'mp4/bestvideo[ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]/best',
          '--merge-output-format',
          'mp4',
          '-o',
          outPath,
          targetUrl,
        ],
        { timeout: 60000, windowsHide: true },
      );
      if (!existsSync(outPath)) return null;
      const bytes = readFileSync(outPath);
      if (bytes.byteLength < 1024) return null;
      const storageKey = await this.saveBufferToWorkspace('media', 'video/mp4', bytes);
      return { storageKey };
    } catch {
      return null;
    } finally {
      rmSync(tmpDir, { recursive: true, force: true });
    }
  }

  /**
   * Uses FFmpeg visual scene-change filter (`select='gt(scene,0.28)',showinfo`) to detect actual shot cuts,
   * clamping between 1.8s and 10s (max 8 shots) and extracting a representative keyframe + Vision thumbnail DataURL per shot.
   */
  async detectSceneShots(
    locator: MediaLocator,
    maxShots = 6,
  ): Promise<
    Array<{
      shotIndex: number;
      startSec: number;
      endSec: number;
      durationSec: number;
      keyframeStorageKey: string;
      visionDataUrl?: string;
    }>
  > {
    const probe = await this.probeMedia(locator, 15000);
    const totalSec = Math.max(2, Number((probe.durationMs / 1000).toFixed(2)));
    const bins = await this.detectBinaries();
    const src = probe.resolvedPath;

    let cutPoints: number[] = [0];
    if (bins.ffmpeg && src && existsSync(src)) {
      try {
        const { stderr } = await execFileAsync(
          bins.ffmpeg,
          ['-hide_banner', '-i', src, '-vf', "select='gt(scene,0.28)',showinfo", '-f', 'null', '-'],
          { timeout: 45000, windowsHide: true, maxBuffer: 4 * 1024 * 1024 },
        );
        const matches = Array.from(stderr.matchAll(/pts_time:([0-9]+(?:\.[0-9]+)?)/g));
        for (const m of matches) {
          const pt = Number(m[1]);
          const prev = cutPoints[cutPoints.length - 1] ?? 0;
          if (Number.isFinite(pt) && pt - prev >= 1.8 && totalSec - pt >= 1.5) {
            cutPoints.push(Number(pt.toFixed(2)));
          }
          if (cutPoints.length >= maxShots) break;
        }
      } catch {
        // Fall back to uniform shot slicing if scene filter exits non-zero
      }
    }

    // If video is a continuous take (0 detected cuts), slice evenly into ~4.5s shots
    if (cutPoints.length <= 1 && totalSec >= 5) {
      const targetCount = Math.min(maxShots, Math.max(2, Math.round(totalSec / 4.5)));
      const step = totalSec / targetCount;
      cutPoints = Array.from({ length: targetCount }, (_, idx) => Number((idx * step).toFixed(2)));
    }

    const ranges: Array<{ startSec: number; endSec: number }> = [];
    for (let i = 0; i < cutPoints.length; i++) {
      const s = cutPoints[i];
      const e = i + 1 < cutPoints.length ? cutPoints[i + 1] : totalSec;
      if (e - s >= 0.8) {
        ranges.push({ startSec: s, endSec: Number(e.toFixed(2)) });
      }
    }
    if (ranges.length === 0) {
      ranges.push({ startSec: 0, endSec: totalSec });
    }

    const results: Array<{
      shotIndex: number;
      startSec: number;
      endSec: number;
      durationSec: number;
      keyframeStorageKey: string;
      visionDataUrl?: string;
    }> = [];

    for (let i = 0; i < ranges.length; i++) {
      const r = ranges[i];
      const mid = Number(((r.startSec + r.endSec) / 2).toFixed(2));
      const frame = await this.extractVideoFrame(locator, { mode: 'timestamp', timestampSec: mid });
      let visionDataUrl: string | undefined;
      if (bins.ffmpeg && src && existsSync(src) && i < 4) {
        const tmpJpg = join(tmpdir(), `halocanvas-vis-${randomUUID()}.jpg`);
        try {
          await execFileAsync(
            bins.ffmpeg,
            ['-y', '-ss', String(mid), '-i', src, '-vf', "scale='min(512,iw)':-2", '-frames:v', '1', '-q:v', '6', tmpJpg],
            { timeout: 15000, windowsHide: true },
          );
          if (existsSync(tmpJpg)) {
            visionDataUrl = `data:image/jpeg;base64,${readFileSync(tmpJpg).toString('base64')}`;
          }
        } catch {
          // Optional vision thumbnail skipped
        } finally {
          rmSync(tmpJpg, { force: true });
        }
      }
      results.push({
        shotIndex: i + 1,
        startSec: r.startSec,
        endSec: r.endSec,
        durationSec: Math.max(1, Number((r.endSec - r.startSec).toFixed(1))),
        keyframeStorageKey: frame.storageKey,
        visionDataUrl,
      });
    }
    return results;
  }

  /**
   * Extracts a compact 16kHz mono MP3 audio buffer + DataURL from a video file for real ASR speech-to-text.
   */
  async extractAudioForAsr(locator: MediaLocator): Promise<{ bytes: Buffer; dataUrl: string } | null> {
    const probe = await this.probeMedia(locator);
    if (!probe.hasAudio || !probe.resolvedPath || !existsSync(probe.resolvedPath)) return null;
    const bins = await this.detectBinaries();
    if (!bins.ffmpeg) return null;
    const tmpMp3 = join(tmpdir(), `halocanvas-asr-${randomUUID()}.mp3`);
    try {
      await execFileAsync(
        bins.ffmpeg,
        ['-y', '-i', probe.resolvedPath, '-vn', '-ac', '1', '-ar', '16000', '-b:a', '48k', '-t', '180', tmpMp3],
        { timeout: 45000, windowsHide: true },
      );
      if (!existsSync(tmpMp3)) return null;
      const bytes = readFileSync(tmpMp3);
      if (bytes.byteLength < 256) return null;
      return {
        bytes,
        dataUrl: `data:audio/mpeg;base64,${bytes.toString('base64')}`,
      };
    } catch {
      return null;
    } finally {
      rmSync(tmpMp3, { force: true });
    }
  }
}
