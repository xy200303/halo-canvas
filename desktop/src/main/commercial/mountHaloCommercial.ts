import os from 'node:os';
import express, { type Express } from 'express';
import {
  registerChannelProviderHooks,
  registerPluginRegistryHook,
  registerPublicMediaUploadHook,
  type ServerModelChannel,
} from '@infinite-canvas/server';
import {
  deriveDeviceFingerprint,
  FREE_DEFAULT_ENTITLEMENTS,
  verifyEntitlementJwt,
  type HaloEntitlementClaims,
} from './EntitlementGuard';
import Decimal from 'decimal.js';
import type { OfficialModelPricingRule } from '../../shared/billingDisplay';
import { HaloUpdateService } from '../updater/HaloUpdateService';
import { mountHaloCommunityRoutes } from './mountHaloCommunity';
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

const FALLBACK_PLANS = [
  { code: 'monthly', tier_level: 20, name: 'Pro 月付版', duration_unit: 'day', duration_value: 30, price_yuan: '49.00', promo_price_yuan: null, promo_limit: 0, promo_sold: 0, initial_grant_yuan: '0.00', cycle_grant_yuan: '10.00', grant_cycles_limit: 1 },
  { code: 'quarterly', tier_level: 30, name: 'Pro 季付版', duration_unit: 'day', duration_value: 90, price_yuan: '129.00', promo_price_yuan: null, promo_limit: 0, promo_sold: 0, initial_grant_yuan: '0.00', cycle_grant_yuan: '15.00', grant_cycles_limit: 3 },
  { code: 'yearly', tier_level: 40, name: 'Studio 年付版', duration_unit: 'day', duration_value: 365, price_yuan: '499.00', promo_price_yuan: null, promo_limit: 0, promo_sold: 0, initial_grant_yuan: '0.00', cycle_grant_yuan: '25.00', grant_cycles_limit: 12 },
  { code: 'lifetime', tier_level: 99, name: '永久权益授权版', duration_unit: 'lifetime', duration_value: 0, price_yuan: '1288.00', promo_price_yuan: '888.00', promo_limit: 10, promo_sold: 3, initial_grant_yuan: '50.00', cycle_grant_yuan: '0.00', grant_cycles_limit: 0 },
];

const FALLBACK_PACKS = [
  { code: 'pack_1000', name: '标准算力充值包', amount_yuan: '10.00', bonus_yuan: '0.00', price_yuan: '29.00', min_tier_level: 0 },
  { code: 'pack_5000', name: '进阶算力充值包', amount_yuan: '50.00', bonus_yuan: '5.00', price_yuan: '129.00', min_tier_level: 0 },
  { code: 'pack_20000_vip', name: '会员专享巨量充值包', amount_yuan: '200.00', bonus_yuan: '30.00', price_yuan: '459.00', min_tier_level: 20 },
];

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
    return Array.isArray(list) ? list : [];
  } catch {
    return [];
  }
}

async function uploadReferenceMediaViaBackend(
  sqliteStore: SqliteCommercialStore,
  rawBytes: Uint8Array,
  rawContentType: string,
  signal?: AbortSignal,
): Promise<string> {
  const st = sqliteStore.readState();
  if (!st.accessToken) {
    throw new Error('请先登录哈喽画布账号后再上传参考素材');
  }
  const contentType = (rawContentType || 'image/png').split(';')[0].trim().toLowerCase() || 'image/png';
  const presigned = (await cloudFetchJson(st.cloudApiBase, '/api/v1/storage/presign', {
    method: 'POST',
    token: st.accessToken,
    locale: st.locale,
    timeoutMs: 12000,
    body: {
      content_type: contentType,
      size_bytes: rawBytes.byteLength,
    },
  })) as {
    storage_driver: string;
    upload_url: string;
    public_read_url?: string;
    headers?: Record<string, string>;
    object_key: string;
  };

  const putHeaders: Record<string, string> = {
    'Content-Type': contentType,
    ...(presigned.headers ?? {}),
  };
  const putResp = await fetch(presigned.upload_url, {
    method: 'PUT',
    headers: putHeaders,
    body: Buffer.from(rawBytes),
    signal: signal ?? AbortSignal.timeout(60000),
  });
  if (!putResp.ok) {
    throw new Error(`参考素材上传失败 (${putResp.status})`);
  }

  const ext = contentType.split('/')[1]?.replace(/[^a-z0-9]/g, '') || 'bin';
  const registered = (await cloudFetchJson(st.cloudApiBase, '/api/v1/me/files', {
    method: 'POST',
    token: st.accessToken,
    locale: st.locale,
    timeoutMs: 10000,
    body: {
      scene: 'temp30d',
      folder_path: '/references',
      storage: presigned.storage_driver,
      object_key: presigned.object_key,
      file_name: `ref_${Date.now()}.${ext}`,
      content_type: contentType,
      size_bytes: rawBytes.byteLength,
    },
  })) as { public_url?: string; signed_url?: string };

  if (registered.public_url) return registered.public_url;
  if (presigned.public_read_url) return presigned.public_read_url;
  return `${st.cloudApiBase.replace(/\/+$/, '')}${registered.signed_url ?? ''}`;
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
      // If backend disabled official channel or configured 0 active models, expose NO official channel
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

      // If backend disabled official channel or configured 0 unlocked models, expose NO official channel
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

    // Strict online session validation: every startup/hydration verifies token live against Go backend
    let signedIn = false;
    let user = st.userJson ? JSON.parse(st.userJson) : null;
    let claims = resolveVerifiedClaims(sqliteStore);
    let wallet = { available_yuan: '0.00', frozen_yuan: '0.00', debt_yuan: '0.00' };
    let officialModels: CloudOfficialModelItem[] = [];

    if (cloudReachable && st.accessToken && user) {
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
        }
        signedIn = false;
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

  app.get('/api/halo/catalog', async (_req, res) => {
    const st = sqliteStore.readState();
    try {
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/catalog', { locale: st.locale });
      res.json({ ok: true, data });
    } catch {
      res.json({
        ok: true,
        data: {
          plans: FALLBACK_PLANS,
          credit_packs: FALLBACK_PACKS,
          billing_display_mode: st.billingDisplayMode,
          credits_per_yuan: st.creditsPerYuan,
        },
      });
    }
  });

  app.get('/api/halo/check-update', async (_req, res) => {
    const st = sqliteStore.readState();
    try {
      const data = await cloudFetchJson(
        st.cloudApiBase,
        `/api/v1/app/check-update?platform=${encodeURIComponent(os.platform())}`,
        { locale: st.locale, timeoutMs: 6000 },
      );
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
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

  app.get('/api/halo/prompts/feed', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) {
        res.status(401).json({ ok: false, message: '请先登录哈喽画布账号' });
        return;
      }
      const qs = new URLSearchParams();
      if (typeof req.query.category === 'string' && req.query.category) qs.set('category', req.query.category);
      if (typeof req.query.q === 'string' && req.query.q) qs.set('q', req.query.q);
      const suffix = qs.size ? `?${qs.toString()}` : '';
      const data = await cloudFetchJson(st.cloudApiBase, `/api/v1/prompts/feed${suffix}`, {
        token: st.accessToken,
        locale: st.locale,
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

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

  app.post('/api/halo/auth/sms/send', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/sms/send', {
        method: 'POST',
        locale: st.locale,
        body: { phone: req.body?.phone },
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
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

  app.get('/api/halo/auth/wechat/qrcode', async (_req, res) => {
    try {
      const st = sqliteStore.readState();
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/wechat/qrcode', {
        locale: st.locale,
      });
      res.json({ ok: true, data });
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

  app.post('/api/halo/auth/wechat/dev-simulate', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/wechat/dev-simulate', {
        method: 'POST',
        locale: st.locale,
        body: { state: req.body?.state, mode: req.body?.mode ?? 'bound' },
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, false);
    }
  });

  app.post('/api/halo/upgrade-quote', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/upgrade-quote', {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
        body: { target_plan_code: req.body?.target_plan_code },
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  app.get('/api/halo/orders', async (_req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/orders', {
        token: st.accessToken,
        locale: st.locale,
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  app.post('/api/halo/orders', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/orders', {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
        body: {
          order_type: req.body?.order_type ?? 'subscription',
          target_code: req.body?.target_code,
          pay_channel: req.body?.pay_channel ?? 'alipay_qr',
          tos_version: 'v1.0',
        },
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  app.post('/api/halo/orders/:orderNo/pay', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const orderNo = encodeURIComponent(String(req.params.orderNo || '').trim());
      const data = await cloudFetchJson(st.cloudApiBase, `/api/v1/billing/orders/${orderNo}/pay`, {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
        body: { pay_channel: req.body?.pay_channel ?? 'alipay_qr' },
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  app.get('/api/halo/orders/:orderNo', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const orderNo = encodeURIComponent(String(req.params.orderNo || '').trim());
      const data = (await cloudFetchJson(st.cloudApiBase, `/api/v1/billing/orders/${orderNo}`, {
        token: st.accessToken,
        locale: st.locale,
      })) as { status?: string };
      if (data?.status === 'paid') {
        await issueAndPersistEntitlement(st.accessToken);
      }
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  app.post('/api/halo/orders/:orderNo/cancel', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const orderNo = encodeURIComponent(String(req.params.orderNo || '').trim());
      const data = await cloudFetchJson(st.cloudApiBase, `/api/v1/billing/orders/${orderNo}/cancel`, {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  app.get('/api/halo/invoices', async (_req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const list = (await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/invoices', {
        token: st.accessToken,
        locale: st.locale,
      })) as Array<Record<string, unknown>>;
      const enriched = (Array.isArray(list) ? list : []).map((inv) => ({
        ...inv,
        pdf_download_url:
          typeof inv.pdf_file_id === 'string' && inv.pdf_file_id.startsWith('/api/')
            ? `${st.cloudApiBase}${inv.pdf_file_id}`
            : typeof inv.pdf_url === 'string' && inv.pdf_url
              ? inv.pdf_url
              : '',
      }));
      res.json({ ok: true, data: enriched });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  app.post('/api/halo/invoices', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/invoices', {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
        body: {
          order_no: req.body?.order_no,
          title_type: req.body?.title_type,
          title_name: req.body?.title_name,
          tax_no: req.body?.tax_no,
          email: req.body?.email,
        },
      });
      res.json({ ok: true, data });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  app.post(
    '/api/halo/media/upload-public',
    express.raw({ type: '*/*', limit: '105mb' }),
    async (req, res) => {
      try {
        const bodyBuf = Buffer.isBuffer(req.body) ? req.body : Buffer.alloc(0);
        if (bodyBuf.byteLength === 0) {
          res.status(400).json({ ok: false, message: '上传素材内容不能为空' });
          return;
        }
        const ct = String(req.headers['x-media-content-type'] || req.headers['content-type'] || 'image/png');
        const url = await uploadReferenceMediaViaBackend(sqliteStore, new Uint8Array(bodyBuf), ct);
        res.json({ ok: true, data: { url } });
      } catch (error) {
        sendCommercialError(res, error, sqliteStore, true);
      }
    },
  );

  app.post('/api/halo/redeem', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const reward = await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/redeem', {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
        body: { code: req.body?.code },
      });
      await issueAndPersistEntitlement(st.accessToken);
      res.json({ ok: true, data: reward });
    } catch (error) {
      sendCommercialError(res, error, sqliteStore, true);
    }
  });

  mountHaloCommunityRoutes(app, {
    sqliteStore,
    getLocalGatewayUrl: localServerUrl,
    cloudFetchJson,
    uploadMediaViaBackend: uploadReferenceMediaViaBackend,
    sendError: sendCommercialError,
  });
}
