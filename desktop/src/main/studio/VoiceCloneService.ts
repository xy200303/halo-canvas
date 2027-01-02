import { randomUUID } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { builtinCallScripts } from '@infinite-canvas/model-runtime/call-scripts/builtin';
import type { ServerModelChannel } from '@infinite-canvas/server';
import type { SqliteCommercialStore } from '../commercial/SqliteCommercialStore';
import type { FfmpegStudioService } from '../media/FfmpegStudioService';

export interface SavedVoiceProfile {
  id: string;
  name: string;
  voiceParam?: string;
  sampleStorageKey?: string;
  consentConfirmed: boolean;
  createdAt: string;
}

export interface AvailableChannelModelOption {
  value: string; // `${groupId}::${model}`
  groupId: string;
  channelId: string;
  channelName: string;
  groupName: string;
  model: string;
  capability: 'audio' | 'text' | 'image' | 'video';
  scriptId: string;
  isOfficial: boolean;
}

export interface VoiceSynthesisResult {
  storageKey: string;
  durationMs: number;
  actualModel: string;
  actualChannel: string;
  actualVoice: string;
  mimeType: string;
}

interface PublicChannelsPayload {
  channels?: Array<{
    id: string;
    name: string;
    baseUrl: string;
    groups: Array<{
      id: string;
      name: string;
      apiKey?: string;
      hasApiKey?: boolean;
      models: Array<{
        name: string;
        capability: 'image' | 'video' | 'text' | 'audio';
        scriptId?: string;
      }>;
    }>;
  }>;
}

function estimateSpeechDurationMs(text: string, speed = 1.0): number {
  const cleanChars = text.replace(/\s+/g, '').length || 1;
  const clampedSpeed = Math.max(0.5, Math.min(2.0, speed));
  const rawSeconds = Math.max(1.2, Math.min(25, cleanChars / (4.2 * clampedSpeed)));
  return Math.round(rawSeconds * 1000);
}

function isMusicGenerationModel(modelName: string, scriptId?: string): boolean {
  const sid = (scriptId || '').toLowerCase();
  const m = (modelName || '').toLowerCase();
  if (sid === 'openai-chat-audio' || sid.includes('music') || sid.includes('suno') || sid.includes('sfx')) {
    return true;
  }
  return /^(suno|chirp-|minimax-music|music-|stable-audio|elevenlabs-sfx|udio)/i.test(m);
}

function isAsrTranscriptionModel(modelName: string, scriptId?: string): boolean {
  const sid = (scriptId || '').toLowerCase();
  const m = (modelName || '').toLowerCase();
  if (sid.includes('asr') || sid.includes('transcri') || sid.includes('whisper')) {
    return true;
  }
  return /(asr|whisper|paraformer|transcribe|sensevoice)/i.test(m);
}

function buildLocalGatewayHeaders(extra: Record<string, string> = {}): Record<string, string> {
  const localToken = process.env.HALO_LOCAL_TOKEN?.trim();
  return {
    ...extra,
    ...(localToken ? { 'x-halo-local-token': localToken } : {}),
  };
}

export async function listGatewayModelsByCapability(
  gatewayUrl: string,
  capability: 'audio' | 'text' | 'image' | 'video',
  options?: { audioRole?: 'tts' | 'music' | 'all' },
): Promise<AvailableChannelModelOption[]> {
  try {
    const resp = await fetch(`${gatewayUrl.replace(/\/+$/, '')}/api/channels`, {
      headers: buildLocalGatewayHeaders({ 'x-canvas-client-id': 'halo-studio' }),
      signal: AbortSignal.timeout(5000),
    });
    if (!resp.ok) return [];
    const payload = (await resp.json().catch(() => ({}))) as PublicChannelsPayload;
    const channels = Array.isArray(payload?.channels) ? payload.channels : [];
    const out: AvailableChannelModelOption[] = [];
    const audioRole = options?.audioRole ?? 'all';
    for (const ch of channels) {
      const isOfficial = ch.id === 'halo-official';
      if (!isOfficial && !ch.baseUrl?.trim()) continue;
      for (const grp of ch.groups ?? []) {
        if (!isOfficial && !grp.hasApiKey && !grp.apiKey) continue;
        for (const m of grp.models ?? []) {
          if (m.capability !== capability) continue;
          if (capability === 'audio') {
            if (isAsrTranscriptionModel(m.name, m.scriptId)) continue;
            const isMusic = isMusicGenerationModel(m.name, m.scriptId);
            if (audioRole === 'tts' && isMusic) continue;
            if (audioRole === 'music' && !isMusic) continue;
          }
          const fallbackScript = capability === 'audio' ? 'openai-audio' : 'openai-chat-text';
          out.push({
            value: `${grp.id}::${m.name}`,
            groupId: grp.id,
            channelId: ch.id,
            channelName: ch.name,
            groupName: grp.name,
            model: m.name,
            capability,
            scriptId: m.scriptId || fallbackScript,
            isOfficial,
          });
        }
      }
    }
    return out;
  } catch {
    return [];
  }
}

export async function invokeGatewayModelSse<T>(
  gatewayUrl: string,
  body: Record<string, unknown>,
  timeoutMs = 120000,
): Promise<T> {
  const normalizedBody: Record<string, unknown> = { ...body };
  if (normalizedBody.call && typeof normalizedBody.call === 'object') {
    const rawCall = normalizedBody.call as Record<string, unknown>;
    const scriptId = typeof rawCall.scriptId === 'string' ? rawCall.scriptId : '';
    const resolvedScript =
      typeof rawCall.script === 'string' && rawCall.script
        ? rawCall.script
        : (builtinCallScripts.find((s) => s.id === scriptId)?.source ?? '');
    normalizedBody.call = {
      systemPrompt: '',
      reasoningEffort: 'auto',
      ...rawCall,
      script: resolvedScript,
    };
  }
  const resp = await fetch(`${gatewayUrl.replace(/\/+$/, '')}/api/models/execute`, {
    method: 'POST',
    headers: buildLocalGatewayHeaders({
      'Content-Type': 'application/json',
      'x-canvas-client-id': 'halo-studio',
    }),
    body: JSON.stringify(normalizedBody),
    signal: AbortSignal.timeout(timeoutMs),
  });
  if (!resp.ok) {
    const errJson = (await resp.json().catch(() => ({}))) as { error?: { message?: string }; message?: string };
    throw new Error(errJson?.error?.message || errJson?.message || `模型调用失败 (HTTP ${resp.status})`);
  }
  const rawSse = await resp.text();
  let finalResult: T | undefined;
  let hasResult = false;
  for (const line of rawSse.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed.startsWith('data:')) continue;
    const dataStr = trimmed.slice(5).trim();
    if (!dataStr) continue;
    let evt: { type?: string; result?: T; message?: string; code?: string };
    try {
      evt = JSON.parse(dataStr) as { type?: string; result?: T; message?: string; code?: string };
    } catch {
      continue;
    }
    if (evt.type === 'error') {
      throw new Error(evt.message || evt.code || '模型执行失败');
    }
    if (evt.type === 'result') {
      finalResult = evt.result;
      hasResult = true;
    }
  }
  if (!hasResult) {
    throw new Error('模型未返回有效结果，请检查模型渠道与密钥配置');
  }
  return finalResult as T;
}

export class VoiceCloneService {
  private readonly store: SqliteCommercialStore;
  private readonly getGatewayUrl: () => string;
  private readonly ffmpegSvc?: FfmpegStudioService;
  private readonly readUnmaskedChannels?: () => Promise<ServerModelChannel[]>;
  private readonly workspaceDir?: string;

  constructor(
    store: SqliteCommercialStore,
    getGatewayUrl: () => string,
    ffmpegSvc?: FfmpegStudioService,
    readUnmaskedChannels?: () => Promise<ServerModelChannel[]>,
    workspaceDir?: string,
  ) {
    this.store = store;
    this.getGatewayUrl = getGatewayUrl;
    this.ffmpegSvc = ffmpegSvc;
    this.readUnmaskedChannels = readUnmaskedChannels;
    this.workspaceDir = workspaceDir;
  }

  private async resolveUnmaskedUserChannels(): Promise<ServerModelChannel[]> {
    if (this.readUnmaskedChannels) {
      return this.readUnmaskedChannels();
    }
    if (this.workspaceDir) {
      const diskFile = join(this.workspaceDir, 'private', 'channels', 'channels.json');
      if (existsSync(diskFile)) {
        try {
          const parsed = JSON.parse(readFileSync(diskFile, 'utf8')) as {
            value?: ServerModelChannel[];
          };
          return Array.isArray(parsed?.value) ? parsed.value : [];
        } catch {
          return [];
        }
      }
    }
    return [];
  }

  private readVoices(): SavedVoiceProfile[] {
    const raw = this.store.get('voice_profiles_json', '');
    if (!raw) {
      const defaults: SavedVoiceProfile[] = [
        {
          id: 'voice_default_narrator',
          name: '沉稳纪录片旁白（默认）',
          voiceParam: 'alloy',
          consentConfirmed: true,
          createdAt: new Date().toISOString(),
        },
      ];
      this.store.set('voice_profiles_json', JSON.stringify(defaults));
      return defaults;
    }
    try {
      return JSON.parse(raw) as SavedVoiceProfile[];
    } catch {
      return [];
    }
  }

  private writeVoices(list: SavedVoiceProfile[]): void {
    this.store.set('voice_profiles_json', JSON.stringify(list));
  }

  async getStatus() {
    const voices = this.readVoices();
    const selectedVoiceId = this.store.get('selected_voice_id', voices[0]?.id || 'voice_default_narrator');
    const [availableAudioModels, availableMusicModels, availableTextModels] = await Promise.all([
      listGatewayModelsByCapability(this.getGatewayUrl(), 'audio', { audioRole: 'tts' }),
      listGatewayModelsByCapability(this.getGatewayUrl(), 'audio', { audioRole: 'music' }),
      listGatewayModelsByCapability(this.getGatewayUrl(), 'text'),
    ]);

    const savedAudioModel = this.store.get('selected_audio_model', '');
    const selectedAudioModel =
      availableAudioModels.find((m) => m.value === savedAudioModel)?.value ??
      availableAudioModels[0]?.value ??
      '';

    return {
      voices,
      selectedVoiceId,
      selectedAudioModel,
      availableAudioModels,
      availableMusicModels,
      availableTextModels,
    };
  }

  saveVoiceProfile(input: {
    name: string;
    voiceParam?: string;
    sampleStorageKey?: string;
    consentConfirmed: boolean;
  }): SavedVoiceProfile {
    if (!input.name?.trim()) throw new Error('请输入「我的声音」名称');
    if (!input.consentConfirmed) {
      throw new Error('请先勾选确认该参考录音为您本人或已获声音权利人明确授权');
    }
    const created: SavedVoiceProfile = {
      id: `voice_${randomUUID().slice(0, 10)}`,
      name: input.name.trim(),
      voiceParam: input.voiceParam?.trim() || undefined,
      sampleStorageKey: input.sampleStorageKey?.trim() || undefined,
      consentConfirmed: true,
      createdAt: new Date().toISOString(),
    };
    const next = [created, ...this.readVoices()];
    this.writeVoices(next);
    this.store.set('selected_voice_id', created.id);
    return created;
  }

  async uploadReferenceSample(rawBytes: Uint8Array, rawMimeType: string): Promise<{ storageKey: string }> {
    if (rawBytes.byteLength === 0) {
      throw new Error('参考录音文件不能为空');
    }
    if (rawBytes.byteLength > 25 * 1024 * 1024) {
      throw new Error('参考录音文件大小不能超过 25 MB');
    }
    const mime = (rawMimeType || 'audio/wav').split(';')[0].trim().toLowerCase() || 'audio/wav';
    const key = `voice_ref_${Date.now()}_${randomUUID().slice(0, 6)}`;
    const resp = await fetch(`${this.getGatewayUrl().replace(/\/+$/, '')}/api/assets/media/${key}`, {
      method: 'PUT',
      headers: buildLocalGatewayHeaders({
        'Content-Type': mime,
        'x-canvas-client-id': 'halo-voice-clone',
      }),
      body: new Uint8Array(rawBytes),
    });
    if (!resp.ok) {
      throw new Error('保存参考录音样本失败');
    }
    return { storageKey: key };
  }

  selectVoice(voiceId: string): void {
    const found = this.readVoices().find((v) => v.id === voiceId);
    if (!found) throw new Error('未找到指定的声音配置');
    this.store.set('selected_voice_id', found.id);
  }

  selectAudioModel(modelValue: string): void {
    this.store.set('selected_audio_model', modelValue.trim());
  }

  deleteVoice(voiceId: string): void {
    const remaining = this.readVoices().filter((v) => v.id !== voiceId);
    this.writeVoices(remaining);
    if (this.store.get('selected_voice_id', '') === voiceId && remaining[0]) {
      this.store.set('selected_voice_id', remaining[0].id);
    }
  }

  /**
   * Synthesizes narration voiceover (`canvas_generate_audio` & Studio preview) strictly through
   * the unified Model Channels registry (official cloud TTS models + user's configured BYOK audio channels).
   */
  async synthesizeSpeech(input: {
    text: string;
    modelValue?: string;
    requestedVoice?: string;
    referenceStorageKey?: string;
    speed?: number;
  }): Promise<VoiceSynthesisResult> {
    const cleanText = (input.text ?? '').trim();
    if (!cleanText) throw new Error('配音文本不能为空');

    const status = await this.getStatus();
    if (status.availableAudioModels.length === 0) {
      throw new Error('当前暂无可用的配音模型，请先前往「设置 → 模型渠道」配置语音合成模型');
    }

    const targetModel =
      (input.modelValue
        ? status.availableAudioModels.find((m) => m.value === input.modelValue || m.model === input.modelValue)
        : undefined) ??
      status.availableAudioModels.find((m) => m.value === status.selectedAudioModel) ??
      status.availableAudioModels[0];

    if (input.modelValue && targetModel.value === input.modelValue) {
      this.store.set('selected_audio_model', targetModel.value);
    }

    const matchedVoice =
      (input.requestedVoice
        ? status.voices.find((v) => v.id === input.requestedVoice || v.name === input.requestedVoice)
        : undefined) ??
      status.voices.find((v) => v.id === status.selectedVoiceId) ??
      status.voices[0];

    const displayVoice = matchedVoice?.name || input.requestedVoice || '默认旁白';
    const upstreamVoice = matchedVoice?.voiceParam || input.requestedVoice || matchedVoice?.name || 'alloy';
    const refKey = input.referenceStorageKey || matchedVoice?.sampleStorageKey;
    const speed = Number.isFinite(Number(input.speed)) && Number(input.speed) > 0 ? Number(input.speed) : 1.0;

    const asset = await invokeGatewayModelSse<{
      collection: 'media' | 'images';
      key: string;
      mimeType?: string;
    }>(this.getGatewayUrl(), {
      action: 'audio',
      call: {
        groupId: targetModel.groupId,
        model: targetModel.model,
        scriptId: targetModel.scriptId,
      },
      prompt: cleanText,
      ...(refKey ? { audios: [{ collection: 'media', key: refKey }] } : {}),
      options: {
        voice: upstreamVoice,
        speed: String(speed),
        format: 'mp3',
      },
    });

    const fallbackMs = estimateSpeechDurationMs(cleanText, speed);
    let durationMs = fallbackMs;
    if (this.ffmpegSvc) {
      try {
        const probed = await this.ffmpegSvc.probeMedia({ storageKey: asset.key }, fallbackMs);
        if (probed.durationMs > 200) {
          durationMs = probed.durationMs;
        }
      } catch {
        durationMs = fallbackMs;
      }
    }

    return {
      storageKey: asset.key,
      durationMs,
      actualModel: targetModel.model,
      actualChannel: targetModel.channelName,
      actualVoice: displayVoice,
      mimeType: asset.mimeType || 'audio/mpeg',
    };
  }

  /**
   * Transcribes audio/video speech to text via:
   * 1) User's configured local BYOK ASR / Whisper channel (`/v1/audio/transcriptions`), or
   * 2) Live Official Cloud ASR model (`POST ${cloudApiBase}/gw/v1/audio/transcriptions`),
   * returning `transcribed: false` cleanly when no ASR channel is configured or video has no speech.
   */
  async transcribeAudio(input: { storageKey?: string; hintText?: string }): Promise<{
    text: string;
    engine: string;
    transcribed: boolean;
    segments: Array<{ startMs: number; endMs: number; text: string }>;
  }> {
    if (input.hintText?.trim()) {
      const manual = input.hintText.trim();
      return {
        text: manual,
        engine: 'manual',
        transcribed: true,
        segments: [{ startMs: 0, endMs: 4000, text: manual }],
      };
    }

    const audioTrack =
      input.storageKey && this.ffmpegSvc
        ? await this.ffmpegSvc.extractAudioForAsr({ storageKey: input.storageKey, collection: 'media' })
        : null;

    if (!audioTrack) {
      return {
        text: '',
        engine: 'none',
        transcribed: false,
        segments: [],
      };
    }

    // 1. Check user's configured BYOK ASR channels directly from storage (unmasked API keys)
    try {
      const userChannels = await this.resolveUnmaskedUserChannels();
      for (const ch of userChannels) {
        if (ch.id === 'halo-official' || !ch.baseUrl?.trim()) continue;
        for (const grp of ch.groups ?? []) {
          if (!grp.apiKey?.trim()) continue;
          const asrModel = (grp.models ?? []).find((m) => isAsrTranscriptionModel(m.name, m.scriptId));
          if (!asrModel) continue;
          const base = ch.baseUrl.replace(/\/+$/, '');
          const endpoint = `${base.toLowerCase().endsWith('/v1') ? base : `${base}/v1`}/audio/transcriptions`;
          const form = new FormData();
          form.set('model', asrModel.name);
          form.append('file', new Blob([new Uint8Array(audioTrack.bytes)], { type: 'audio/mpeg' }), 'audio.mp3');
          const upResp = await fetch(endpoint, {
            method: 'POST',
            headers: { Authorization: `Bearer ${grp.apiKey.trim()}` },
            body: form,
            signal: AbortSignal.timeout(45000),
          });
          if (upResp.ok) {
            const parsed = (await upResp.json().catch(() => ({}))) as { text?: string };
            if (parsed.text?.trim()) {
              const txt = parsed.text.trim();
              return {
                text: txt,
                engine: `${asrModel.name} (${ch.name})`,
                transcribed: true,
                segments: [{ startMs: 0, endMs: 5000, text: txt }],
              };
            }
          }
        }
      }
    } catch {
      // Fall through to Official Cloud ASR check
    }

    // 2. Check live Official Cloud ASR model (`has_live_channel !== false`)
    const st = this.store.readState();
    if (st.accessToken && st.cloudApiBase) {
      try {
        const base = st.cloudApiBase.replace(/\/+$/, '');
        const modelsResp = await fetch(`${base}/api/v1/models`, {
          headers: { Authorization: `Bearer ${st.accessToken}` },
          signal: AbortSignal.timeout(4000),
        });
        if (modelsResp.ok) {
          const mJson = (await modelsResp.json().catch(() => ({}))) as {
            data?: Array<{
              model_key: string;
              media_type: string;
              locked_by_tier?: boolean;
              has_live_channel?: boolean;
            }>;
          };
          const liveAsr = (mJson.data ?? []).find(
            (m) => m.media_type === 'asr' && !m.locked_by_tier && m.has_live_channel !== false,
          );
          if (liveAsr) {
            const form = new FormData();
            form.set('model', liveAsr.model_key);
            form.append('file', new Blob([new Uint8Array(audioTrack.bytes)], { type: 'audio/mpeg' }), 'audio.mp3');
            const asrResp = await fetch(`${base}/gw/v1/audio/transcriptions`, {
              method: 'POST',
              headers: {
                Authorization: `Bearer ${st.accessToken}`,
              },
              body: form,
              signal: AbortSignal.timeout(45000),
            });
            if (asrResp.ok) {
              const asrJson = (await asrResp.json().catch(() => ({}))) as { text?: string };
              const txt = (asrJson.text || '').trim();
              if (txt) {
                return {
                  text: txt,
                  engine: `${liveAsr.model_key} (哈喽官方云端)`,
                  transcribed: true,
                  segments: [{ startMs: 0, endMs: 5000, text: txt }],
                };
              }
            }
          }
        }
      } catch {
        // Cleanly fall through
      }
    }

    return {
      text: '',
      engine: 'unconfigured',
      transcribed: false,
      segments: [],
    };
  }
}
