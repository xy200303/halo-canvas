import os from 'node:os';
import express, { type Express } from 'express';
import {
  registerChannelProviderHooks,
  registerPluginRegistryHook,
  registerPublicMediaUploadHook,
  type ServerModelChannel,
} from '@infinite-canvas/server';
import Decimal from 'decimal.js';
import type { OfficialModelPricingRule } from '../../shared/billingDisplay';
import { HaloUpdateService } from '../updater/HaloUpdateService';
import {
  deriveDeviceFingerprint,
  FREE_DEFAULT_ENTITLEMENTS,
  verifyEntitlementJwt,
  type HaloEntitlementClaims,
} from './EntitlementGuard';
import type { SqliteCommercialStore } from './SqliteCommercialStore';

export interface CloudOfficialModelItem {
  model_key: string;
  display_name: string;
  media_type: 'video' | 'image' | 'audio' | 'tts' | 'music' | 'asr' | 'text';
  provider_code: string;
  protocol?: string;
  script_id?: string;
  min_tier_level: number;
  locked_by_tier: boolean;
  has_live_channel?: boolean;
  pricing_rule?: OfficialModelPricingRule;
}

export function resolveNativeScriptId(
  protocolRaw: string | undefined,
  capability: 'image' | 'video' | 'audio' | 'text',
  mediaType: string,
): string {
  switch ((protocolRaw ?? '').trim().toLowerCase()) {
    case 'openai_responses':
      return 'openai-text';
    case 'anthropic_messages':
      return 'anthropic-text';
    case 'gemini_generate':
      return 'gemini-text';
    case 'gemini_image':
      return 'gemini-image';
    case 'grok_image':
      return 'grok-image';
    case 'openai_chat_image':
      return 'openai-chat-image';
    case 'openai_responses_image':
      return 'openai-responses-image';
    case 'volc_seedance':
      return 'seedance-video';
    case 'aliyun_wan_video':
      return 'wan-video';
    case 'kling_video':
      return 'kling-video';
    case 'vidu_video':
      return 'vidu-video';
    case 'minimax_hailuo_video':
      return 'hailuo-video';
    case 'gemini_veo_video':
      return 'gemini-video';
    case 'openai_multimodal_video':
      return 'openai-multimodal-video';
    case 'grok_video':
      return 'grok-video-generations';
    case 'grok2api_video':
      return 'grok2api-video';
    case 'openai_chat_audio':
      return 'openai-chat-audio';
  }
  if (capability === 'image') return 'openai-image';
  if (capability === 'video') return 'openai-video';
  if (capability === 'audio') return mediaType === 'music' ? 'openai-chat-audio' : 'openai-audio';
  return 'openai-chat-text';
}

class CloudHttpError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export function resolveVerifiedClaims(sqliteStore: SqliteCommercialStore): HaloEntitlementClaims {
  const fp = deriveDeviceFingerprint();
  const st = sqliteStore.readState();
  if (st.entitlementJwt && st.entitlementPublicKeyHex) {
    try {
      return verifyEntitlementJwt(st.entitlementJwt, st.entitlementPublicKeyHex, fp);
    } catch {
      // Fall back safely to free baseline if token expired or mismatched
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

export async function cloudFetchJson(
  baseUrl: string,
  endpoint: string,
  options: { method?: string; token?: string; locale?: string; body?: unknown; timeoutMs?: number } = {},
) {
  const locale = options.locale === 'en-US' ? 'en-US' : 'zh-CN';
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    'X-Locale': locale,
  };
  if (options.token) headers.Authorization = `Bearer ${options.token}`;
  let resp: Response;
  try {
    resp = await fetch(`${baseUrl.replace(/\/+$/, '')}${endpoint}`, {
      method: options.method ?? 'GET',
      headers,
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
      signal: AbortSignal.timeout(options.timeoutMs ?? 10000),
    });
  } catch {
    throw new CloudHttpError(
      503,
      locale === 'en-US'
        ? 'Unable to reach HaloCanvas cloud service; please check your network connection'
        : '无法连接哈喽画布云端服务，请检查网络或确认后端服务已启动',
    );
  }
  const json = (await resp.json().catch(() => ({ ok: false, code: '', message: '' }))) as {
    ok: boolean;
    code: string;
    message: string;
    data?: unknown;
  };
  if (!resp.ok || !json.ok) {
    throw new CloudHttpError(resp.status, json.message || json.code || `Cloud API HTTP ${resp.status}`);
  }
  return json.data;
}

function sendCommercialError(
  res: { status: (code: number) => { json: (payload: unknown) => void } },
  error: unknown,
  sqliteStore: SqliteCommercialStore,
  clearSessionOn401 = false,
): void {
  if (error instanceof CloudHttpError) {
    if (clearSessionOn401 && error.status === 401) {
      sqliteStore.clearAuthSession();
      res.status(401).json({ ok: false, code: 'UNAUTHORIZED', message: error.message });
      return;
    }
    res.status(error.status >= 400 && error.status < 600 ? error.status : 400).json({
      ok: false,
      message: error.message,
    });
    return;
  }
  res.status(400).json({ ok: false, message: error instanceof Error ? error.message : String(error) });
}

function readCachedOfficialModels(sqliteStore: SqliteCommercialStore): CloudOfficialModelItem[] {
  const raw = sqliteStore.get('official_models_cache_json', '');
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw) as unknown;
    return Array.isArray(parsed) ? (parsed as CloudOfficialModelItem[]) : [];
  } catch {
    return [];
  }
}

export async function fetchActiveOfficialModels(
  sqliteStore: SqliteCommercialStore,
): Promise<CloudOfficialModelItem[]> {
  const st = sqliteStore.readState();
  if (!st.accessToken) return [];
  try {
    const list = (await cloudFetchJson(st.cloudApiBase, '/api/v1/models', {
      token: st.accessToken,
      locale: st.locale,
      timeoutMs: 6000,
    })) as CloudOfficialModelItem[];
    const normalized = Array.isArray(list) ? list : [];
    sqliteStore.set('official_models_cache_json', JSON.stringify(normalized));
    return normalized;
  } catch (err) {
    if (err instanceof CloudHttpError && (err.status === 401 || err.status === 403)) {
      sqliteStore.clearAuthSession();
      return [];
    }
    return readCachedOfficialModels(sqliteStore);
  }
}

async function uploadReferenceMediaViaBackend(
  sqliteStore: SqliteCommercialStore,
  rawBytes: Uint8Array,
  rawContentType: string,
  signal?: AbortSignal,
  scene: 'temp30d' | 'community' = 'temp30d',
): Promise<string> {
  const st = sqliteStore.readState();
  if (!st.accessToken) {
    throw new Error('请先登录哈喽画布账号后再上传参考素材');
  }
  const contentType = (rawContentType || 'image/png').split(';')[0].trim().toLowerCase() || 'image/png';
  const base = st.cloudApiBase.replace(/\/+$/, '');
  const resp = await fetch(`${base}/api/v1/files/upload`, {
    method: 'POST',
    headers: {
      'Content-Type': contentType,
      'X-File-Scene': scene,
      'X-Locale': st.locale === 'en-US' ? 'en-US' : 'zh-CN',
      Authorization: `Bearer ${st.accessToken}`,
    },
    body: Buffer.from(rawBytes),
    signal: signal ?? AbortSignal.timeout(60000),
  });
  const json = (await resp.json().catch(() => ({ ok: false, message: '' }))) as {
    ok?: boolean;
    message?: string;
    data?: { public_url?: string; signed_url?: string };
  };
  if (!resp.ok || !json.ok || !json.data) {
    throw new Error(json.message || `参考素材上传失败 (HTTP ${resp.status})`);
  }
  if (json.data.public_url) return json.data.public_url;
  return `${base}${json.data.signed_url ?? ''}`;
}

export function mountHaloCommercial(
  app: Express,
  localServerUrl: () => string,
  sqliteStore: SqliteCommercialStore,
): void {
  const deviceFp = deriveDeviceFingerprint();
  const updateService = new HaloUpdateService(sqliteStore, cloudFetchJson);

  registerPluginRegistryHook(() => {
    const base = sqliteStore.readState().cloudApiBase.replace(/\/+$/, '');
    return `${base}/api/v1/plugins/index.json`;
  });

  registerPublicMediaUploadHook(async (blob, signal) => {
    const bytes = new Uint8Array(await blob.arrayBuffer());
    return uploadReferenceMediaViaBackend(sqliteStore, bytes, blob.type, signal);
  });

  registerChannelProviderHooks({
    isAuthenticated: () => Boolean(sqliteStore.readState().accessToken),
    resolveVirtualChannels: async (): Promise<ServerModelChannel[]> => {
      const st = sqliteStore.readState();
      if (!st.accessToken) return [];
      const officialModels = await fetchActiveOfficialModels(sqliteStore);
      const supported = officialModels.filter((m) =>
        ['image', 'video', 'audio', 'tts', 'music', 'text'].includes(m.media_type),
      );
      if (supported.length === 0) return [];

      const unlockedModels = supported
        .filter((m) => !m.locked_by_tier && m.has_live_channel !== false)
        .map((m) => {
          const capability: 'image' | 'video' | 'audio' | 'text' =
            m.media_type === 'tts' || m.media_type === 'music' || m.media_type === 'audio'
              ? 'audio'
              : (m.media_type as 'image' | 'video' | 'text');
          const scriptId =
            (m.script_id ?? '').trim() ||
            resolveNativeScriptId(m.protocol || m.provider_code, capability, m.media_type);
          return {
            name: m.model_key,
            capability,
            scriptId,
          };
        });

      if (unlockedModels.length === 0) return [];

      return [
        {
          id: 'halo-official',
          name: '哈喽官方云端',
          baseUrl: `${st.cloudApiBase.replace(/\/+$/, '')}/gw`,
          groups: [
            {
              id: 'halo-official-group',
              name: '官方托管算力',
              apiKey: st.accessToken,
              hasApiKey: true,
              models: unlockedModels,
            },
          ],
        },
      ];
    },
    resolveAllowedUserCapabilities: async (virtualChannels) => {
      if (resolveVerifiedClaims(sqliteStore).entitlements.byok_enabled) {
        return 'all';
      }
      const covered = new Set(
        virtualChannels.flatMap((ch) => ch.groups.flatMap((g) => g.models.map((m) => m.capability))),
      );
      const missing = (['image', 'video', 'audio', 'text'] as const).filter((cap) => !covered.has(cap));
      return new Set<string>(missing);
    },
    validateSaveChannels: async (userChannels, virtualChannels) => {
      const nonEmpty = userChannels.filter(
        (ch) => ch.baseUrl.trim() || ch.groups.some((g) => g.apiKey || g.hasApiKey || g.models.length > 0),
      );
      if (nonEmpty.length === 0 || virtualChannels.length === 0) return;
      if (resolveVerifiedClaims(sqliteStore).entitlements.byok_enabled) return;

      const covered = new Set(
        virtualChannels.flatMap((ch) => ch.groups.flatMap((g) => g.models.map((m) => m.capability))),
      );
      const missing = (['image', 'video', 'audio', 'text'] as const).filter((cap) => !covered.has(cap));
      if (missing.length === 0) {
        throw new Error('当前会员等级尚未解锁自定义渠道，请升级会员后再保存本地渠道');
      }
      const capLabels: Record<string, string> = { image: '图像', video: '视频', audio: '语音与音频', text: '文本' };
      const blockedCap = nonEmpty
        .flatMap((ch) => ch.groups.flatMap((g) => g.models.map((m) => m.capability)))
        .find((cap) => covered.has(cap));
      if (blockedCap) {
        const freeAllowedText = missing.map((c) => capLabels[c] || c).join(' / ');
        throw new Error(
          `「${capLabels[blockedCap] || blockedCap}」已提供官方云端模型，自定义该类 0 积分渠道需升级会员（当前可直接自定义未托管类别：${freeAllowedText}）`,
        );
      }
    },
  });

  const issueAndPersistEntitlement = async (accessToken: string, userObj?: unknown) => {
    const st = sqliteStore.readState();
    const ent = (await cloudFetchJson(st.cloudApiBase, '/api/v1/me/entitlement', {
      method: 'POST',
      token: accessToken,
      locale: st.locale,
      timeoutMs: 8000,
      body: { device_fingerprint: deviceFp, device_name: os.hostname(), platform: os.platform() },
    })) as { entitlement_jwt: string; public_key_hex: string; wallet: unknown };

    const verified = verifyEntitlementJwt(ent.entitlement_jwt, ent.public_key_hex, deviceFp);
    sqliteStore.set('access_token', accessToken);
    if (userObj !== undefined) {
      sqliteStore.set('user_json', JSON.stringify(userObj));
    }
    sqliteStore.set('entitlement_jwt', ent.entitlement_jwt);
    sqliteStore.set('entitlement_pubkey_hex', ent.public_key_hex);
    sqliteStore.set('wallet_json', JSON.stringify(ent.wallet));
    return { claims: verified, wallet: ent.wallet };
  };

  // ---- 1. Local SQLite Commercial State, Preferences & Electron Updater ----
  app.get('/api/halo/state', async (_req, res) => {
    const st = sqliteStore.readState();
    let cloudReachable = true;
    let authConfig = {
      register_enabled: true,
      sms_login_enabled: false,
      wechat_login_enabled: false,
    };
    let docsUrl = '';
    let supportContact = '';
    let billingDisplayMode: 'credits' | 'cny' = st.billingDisplayMode;
    let creditsPerYuan = st.creditsPerYuan;
    let paymentChannels: string[] = [];

    try {
      const pub = (await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/public-config', {
        locale: st.locale,
        timeoutMs: 5000,
      })) as Partial<typeof authConfig> & {
        docs_url?: string;
        support_contact?: string;
        billing_display_mode?: string;
        credits_per_yuan?: string;
        payment_channels?: string[];
      };
      authConfig = {
        register_enabled: Boolean(pub?.register_enabled ?? true),
        sms_login_enabled: Boolean(pub?.sms_login_enabled ?? false),
        wechat_login_enabled: Boolean(pub?.wechat_login_enabled ?? false),
      };
      docsUrl = typeof pub?.docs_url === 'string' ? pub.docs_url.trim() : '';
      supportContact = typeof pub?.support_contact === 'string' ? pub.support_contact.trim() : '';
      if (Array.isArray(pub?.payment_channels)) {
        paymentChannels = pub.payment_channels.filter((ch) => typeof ch === 'string');
      }
      if (pub?.billing_display_mode === 'cny' || pub?.billing_display_mode === 'credits') {
        billingDisplayMode = pub.billing_display_mode;
        sqliteStore.set('billing_display_mode', billingDisplayMode);
      }
      if (typeof pub?.credits_per_yuan === 'string' && pub.credits_per_yuan.trim()) {
        creditsPerYuan = pub.credits_per_yuan.trim();
        sqliteStore.set('credits_per_yuan', creditsPerYuan);
      }
    } catch {
      cloudReachable = false;
    }

    let signedIn = false;
    let user = st.userJson ? JSON.parse(st.userJson) : null;
    let claims = resolveVerifiedClaims(sqliteStore);
    let wallet = { available_yuan: '0.00', frozen_yuan: '0.00', debt_yuan: '0.00' };
    if (st.walletJson) {
      try {
        wallet = { ...wallet, ...(JSON.parse(st.walletJson) as Partial<typeof wallet>) };
      } catch {
        // Ignore malformed cached wallet JSON
      }
    }
    let officialModels: CloudOfficialModelItem[] = [];

    if (st.accessToken && user) {
      if (cloudReachable) {
        try {
          const refreshed = await issueAndPersistEntitlement(st.accessToken);
          claims = refreshed.claims;
          wallet = refreshed.wallet as typeof wallet;
          signedIn = true;
          officialModels = await fetchActiveOfficialModels(sqliteStore);
        } catch (err) {
          if (err instanceof CloudHttpError && (err.status === 401 || err.status === 403)) {
            sqliteStore.clearAuthSession();
            user = null;
            signedIn = false;
          } else {
            // Transient cloud timeout: preserve local Ed25519 verified session and last valid officialModels cache
            signedIn = true;
            officialModels = readCachedOfficialModels(sqliteStore);
          }
        }
      } else {
        signedIn = true;
        officialModels = readCachedOfficialModels(sqliteStore);
      }
    }

    res.json({
      ok: true,
      data: {
        locale: st.locale,
        cloudApiBase: st.cloudApiBase,
        cloudReachable,
        authConfig,
        docsUrl,
        supportContact,
        billingDisplay: {
          mode: billingDisplayMode,
          creditsPerYuan,
        },
        paymentChannels,
        localGatewayUrl: localServerUrl(),
        mcpEndpoint: `${localServerUrl()}/mcp`,
        deviceFingerprint: deviceFp,
        signedIn,
        user: signedIn ? user : null,
        claims,
        wallet,
        officialModels,
        officialChannelActive: officialModels.some(
          (m) => m.media_type !== 'asr' && !m.locked_by_tier && m.has_live_channel !== false,
        ),
        spendConfirmThresholdYuan: st.spendConfirmThresholdYuan,
      },
    });
  });

  app.post('/api/halo/preferences', (req, res) => {
    if (req.body?.locale) sqliteStore.set('locale', req.body.locale === 'en-US' ? 'en-US' : 'zh-CN');
    if (req.body?.spendConfirmThresholdYuan !== undefined) {
      try {
        const clean = Decimal.max(0, new Decimal(String(req.body.spendConfirmThresholdYuan))).toString();
        sqliteStore.set('spend_confirm_threshold_yuan', clean);
      } catch {
        // Ignore malformed decimal input
      }
    }
    res.json({ ok: true });
  });

  app.get('/api/halo/update/status', async (req, res) => {
    try {
      const status =
        req.query.check === '1'
          ? await updateService.checkForUpdates()
          : updateService.getStatus();
      res.json({ ok: true, data: status });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  app.post('/api/halo/update/download', async (_req, res) => {
    try {
      const status = await updateService.startDownload();
      res.json({ ok: true, data: status });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  app.post('/api/halo/update/install', async (req, res) => {
    try {
      const result = await updateService.installAndRestart(Boolean(req.body?.open_external));
      res.json({ ok: true, data: result });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  // ---- 2. Local Session Minting & Ed25519 Hardware Entitlement Binding ----
  app.post('/api/halo/auth/login', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const phone = req.body?.phone || req.body?.account;
      const auth = (await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/login', {
        method: 'POST',
        locale: st.locale,
        body: { phone, password: req.body?.password },
      })) as { access_token: string; user: unknown };

      const { claims, wallet } = await issueAndPersistEntitlement(auth.access_token, auth.user);
      res.json({ ok: true, data: { user: auth.user, claims, wallet } });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  app.post('/api/halo/auth/register', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const auth = (await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/register', {
        method: 'POST',
        locale: st.locale,
        body: {
          phone: req.body?.phone,
          password: req.body?.password,
          nickname: req.body?.nickname,
          sms_code: req.body?.sms_code,
          locale: st.locale,
        },
      })) as { access_token: string; user: unknown; is_new_user?: boolean };

      const { claims, wallet } = await issueAndPersistEntitlement(auth.access_token, auth.user);
      res.json({ ok: true, data: { user: auth.user, claims, wallet, is_new_user: true } });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  app.post('/api/halo/auth/logout', (_req, res) => {
    sqliteStore.clearAuthSession();
    res.json({ ok: true });
  });

  app.post('/api/halo/auth/login/sms', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const auth = (await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/login/sms', {
        method: 'POST',
        locale: st.locale,
        body: { phone: req.body?.phone, code: req.body?.code },
      })) as { access_token: string; user: unknown; is_new_user?: boolean };

      const { claims, wallet } = await issueAndPersistEntitlement(auth.access_token, auth.user);
      res.json({ ok: true, data: { user: auth.user, claims, wallet, is_new_user: auth.is_new_user } });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  app.get('/api/halo/auth/wechat/status', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const state = typeof req.query.state === 'string' ? req.query.state.trim() : '';
      const poll = (await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/auth/wechat/status?state=${encodeURIComponent(state)}`,
        { locale: st.locale },
      )) as {
        state: string;
        status: 'pending' | 'authenticated' | 'bind_required' | 'expired';
        result?: {
          bound: boolean;
          bind_ticket?: string;
          nickname?: string;
          login?: { access_token: string; user: unknown; is_new_user?: boolean };
        };
      };

      if (poll.status === 'authenticated' && poll.result?.login?.access_token) {
        const { claims, wallet } = await issueAndPersistEntitlement(
          poll.result.login.access_token,
          poll.result.login.user,
        );
        res.json({
          ok: true,
          data: {
            status: 'authenticated',
            user: poll.result.login.user,
            claims,
            wallet,
          },
        });
        return;
      }

      res.json({
        ok: true,
        data: {
          status: poll.status,
          bind_ticket: poll.result?.bind_ticket,
          nickname: poll.result?.nickname,
        },
      });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  app.post('/api/halo/auth/wechat/bind', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const auth = (await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/wechat/bind', {
        method: 'POST',
        locale: st.locale,
        body: {
          bind_ticket: req.body?.bind_ticket,
          phone: req.body?.phone,
          password: req.body?.password,
          nickname: req.body?.nickname,
          locale: st.locale,
        },
      })) as { access_token: string; user: unknown; is_new_user?: boolean };

      const { claims, wallet } = await issueAndPersistEntitlement(auth.access_token, auth.user);
      res.json({ ok: true, data: { user: auth.user, claims, wallet, is_new_user: auth.is_new_user } });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  // ---- 3. Local Workspace Asset -> 1-Hop Cloud Cover Upload Helper ----
  app.post('/api/halo/community/upload-cover', async (req, res) => {
    try {
      const key = String(req.body?.cover_storage_key ?? '').trim();
      if (!key) {
        res.json({ ok: true, data: { cover_url: '' } });
        return;
      }
      const base = localServerUrl().replace(/\/+$/, '');
      const localToken = process.env.HALO_LOCAL_TOKEN?.trim();
      for (const collection of ['previews', 'images'] as const) {
        const assetResp = await fetch(
          `${base}/api/assets/${collection}/${encodeURIComponent(key)}`,
          {
            headers: localToken ? { 'x-halo-local-token': localToken } : undefined,
            signal: AbortSignal.timeout(5000),
          },
        ).catch(() => null);
        if (!assetResp || !assetResp.ok) continue;
        const buf = new Uint8Array(await assetResp.arrayBuffer());
        if (buf.byteLength === 0 || buf.byteLength > 8 * 1024 * 1024) continue;
        const ct = assetResp.headers.get('content-type') || 'image/webp';
        const coverUrl = await uploadReferenceMediaViaBackend(sqliteStore, buf, ct, undefined, 'community');
        res.json({ ok: true, data: { cover_url: coverUrl } });
        return;
      }
      res.json({ ok: true, data: { cover_url: '' } });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  // ---- 4. Single Transparent Cloud Pass-Through Gateway (`/api/cloud/*` -> `${cloudApiBase}/api/*`) ----
  app.use('/api/cloud', express.raw({ type: '*/*', limit: '64mb' }), async (req, res) => {
    const st = sqliteStore.readState();
    const locale = st.locale === 'en-US' ? 'en-US' : 'zh-CN';
    const targetUrl = `${st.cloudApiBase.replace(/\/+$/, '')}/api${req.url}`;

    const headers: Record<string, string> = {
      'X-Locale': locale,
    };
    if (st.accessToken) {
      headers.Authorization = `Bearer ${st.accessToken}`;
    }
    const incomingCt = req.headers['content-type'];
    if (typeof incomingCt === 'string' && incomingCt) {
      headers['Content-Type'] = incomingCt;
    }
    for (const fwd of ['x-file-scene', 'x-file-name', 'x-folder-path'] as const) {
      const val = req.headers[fwd];
      if (typeof val === 'string' && val) {
        headers[fwd] = val;
      }
    }

    let upstreamBody: BodyInit | undefined;
    if (req.method !== 'GET' && req.method !== 'HEAD') {
      if (Buffer.isBuffer(req.body)) {
        if (req.body.byteLength > 0) {
          upstreamBody = new Uint8Array(req.body);
        }
      } else if (typeof req.body === 'string') {
        upstreamBody = req.body;
      } else if (req.body !== undefined && req.body !== null && typeof req.body === 'object') {
        headers['Content-Type'] = 'application/json';
        upstreamBody = JSON.stringify(req.body);
      }
    }

    let upstreamResp: Response;
    try {
      upstreamResp = await fetch(targetUrl, {
        method: req.method,
        headers,
        body: upstreamBody,
        signal: AbortSignal.timeout(30000),
      });
    } catch {
      res.status(503).json({
        ok: false,
        message:
          locale === 'en-US'
            ? 'Unable to reach HaloCanvas cloud service; please check your network connection'
            : '无法连接哈喽画布云端服务，请检查网络或确认后端服务已启动',
      });
      return;
    }

    if (upstreamResp.status === 401 && st.accessToken && !req.url.startsWith('/v1/auth/')) {
      sqliteStore.clearAuthSession();
    }

    const respCt = upstreamResp.headers.get('content-type') || '';
    if (respCt.includes('application/json')) {
      const parsed = (await upstreamResp
        .json()
        .catch(() => ({ ok: false, message: `Cloud HTTP ${upstreamResp.status}` }))) as {
        ok?: boolean;
        data?: { status?: string };
      };
      if (upstreamResp.ok && st.accessToken) {
        const isPaidOrderPoll =
          req.method === 'GET' &&
          /^\/v1\/billing\/orders\/[^/?]+/.test(req.url) &&
          parsed?.data?.status === 'paid';
        const isRedeemSuccess =
          req.method === 'POST' && req.url.startsWith('/v1/billing/redeem') && parsed?.ok === true;
        if (isPaidOrderPoll || isRedeemSuccess) {
          await issueAndPersistEntitlement(st.accessToken).catch(() => undefined);
        }
      }
      res.status(upstreamResp.status).json(parsed);
      return;
    }

    if (respCt) {
      res.setHeader('Content-Type', respCt);
    }
    const rawBuf = Buffer.from(await upstreamResp.arrayBuffer());
    res.status(upstreamResp.status).send(rawBuf);
  });
}
