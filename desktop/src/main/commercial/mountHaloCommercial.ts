import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type { Express } from 'express';
import {
  deriveDeviceFingerprint,
  FREE_DEFAULT_ENTITLEMENTS,
  verifyEntitlementJwt,
  type HaloEntitlementClaims,
} from './EntitlementGuard';
import type { SqliteCommercialStore } from './SqliteCommercialStore';

const FALLBACK_PLANS = [
  { code: 'monthly', tier_level: 20, name: 'Pro 月付版', duration_unit: 'day', duration_value: 30, price_fen: 4900, promo_price_fen: null, promo_limit: 0, promo_sold: 0, initial_grant_credits: 0, cycle_grant_credits: 1000, grant_cycles_limit: 1 },
  { code: 'quarterly', tier_level: 30, name: 'Pro 季付版', duration_unit: 'day', duration_value: 90, price_fen: 12900, promo_price_fen: null, promo_limit: 0, promo_sold: 0, initial_grant_credits: 0, cycle_grant_credits: 1500, grant_cycles_limit: 3 },
  { code: 'yearly', tier_level: 40, name: 'Studio 年付版', duration_unit: 'day', duration_value: 365, price_fen: 49900, promo_price_fen: null, promo_limit: 0, promo_sold: 0, initial_grant_credits: 0, cycle_grant_credits: 2500, grant_cycles_limit: 12 },
  { code: 'lifetime', tier_level: 99, name: '永久权益授权版', duration_unit: 'lifetime', duration_value: 0, price_fen: 128800, promo_price_fen: 88800, promo_limit: 10, promo_sold: 3, initial_grant_credits: 5000, cycle_grant_credits: 0, grant_cycles_limit: 0 },
];

const FALLBACK_PACKS = [
  { code: 'pack_1000', name: '1,000 算力积分包', credits: 1000, bonus_credits: 0, price_fen: 2900, min_tier_level: 0 },
  { code: 'pack_5000', name: '5,000 算力积分包', credits: 5000, bonus_credits: 500, price_fen: 12900, min_tier_level: 0 },
  { code: 'pack_20000_vip', name: '20,000 会员专享巨量包', credits: 20000, bonus_credits: 3000, price_fen: 45900, min_tier_level: 20 },
];

function resolveVerifiedClaims(sqliteStore: SqliteCommercialStore): HaloEntitlementClaims {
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

async function cloudFetchJson(
  baseUrl: string,
  endpoint: string,
  options: { method?: string; token?: string; locale?: string; body?: unknown } = {},
) {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    'X-Locale': options.locale || 'zh-CN',
  };
  if (options.token) headers.Authorization = `Bearer ${options.token}`;
  const resp = await fetch(`${baseUrl.replace(/\/+$/, '')}${endpoint}`, {
    method: options.method ?? 'GET',
    headers,
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
  });
  const json = (await resp.json()) as { ok: boolean; code: string; message: string; data?: unknown };
  if (!resp.ok || !json.ok) {
    throw new Error(json.message || json.code || `Cloud API HTTP ${resp.status}`);
  }
  return json.data;
}

export function mountHaloCommercial(
  app: Express,
  localServerUrl: () => string,
  sqliteStore: SqliteCommercialStore,
): void {
  const deviceFp = deriveDeviceFingerprint();

  app.get('/api/halo/state', (_req, res) => {
    const st = sqliteStore.readState();
    const claims = resolveVerifiedClaims(sqliteStore);
    const wallet = st.walletJson
      ? JSON.parse(st.walletJson)
      : { grant_available: 0, topup_available: 0, grant_frozen: 0, topup_frozen: 0, debt_credits: 0 };
    const user = st.userJson ? JSON.parse(st.userJson) : null;

    res.json({
      ok: true,
      data: {
        locale: st.locale,
        cloudApiBase: st.cloudApiBase,
        localGatewayUrl: localServerUrl(),
        mcpEndpoint: `${localServerUrl()}/mcp`,
        deviceFingerprint: deviceFp,
        signedIn: Boolean(st.accessToken && user),
        user,
        claims,
        wallet,
        spendConfirmThreshold: st.spendConfirmThreshold,
      },
    });
  });

  app.post('/api/halo/preferences', (req, res) => {
    if (req.body?.locale) sqliteStore.set('locale', req.body.locale === 'en-US' ? 'en-US' : 'zh-CN');
    if (req.body?.cloudApiBase) sqliteStore.set('cloud_api_base', String(req.body.cloudApiBase));
    if (req.body?.spendConfirmThreshold !== undefined) {
      sqliteStore.set('spend_confirm_threshold', String(Math.max(0, Number(req.body.spendConfirmThreshold))));
    }
    res.json({ ok: true });
  });

  app.get('/api/halo/catalog', async (_req, res) => {
    const st = sqliteStore.readState();
    try {
      const data = await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/catalog', { locale: st.locale });
      res.json({ ok: true, data });
    } catch {
      res.json({ ok: true, data: { plans: FALLBACK_PLANS, credit_packs: FALLBACK_PACKS } });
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

      const ent = (await cloudFetchJson(st.cloudApiBase, '/api/v1/me/entitlement', {
        method: 'POST',
        token: auth.access_token,
        locale: st.locale,
        body: { device_fingerprint: deviceFp, device_name: os.hostname(), platform: os.platform() },
      })) as { entitlement_jwt: string; public_key_hex: string; wallet: unknown };

      const verified = verifyEntitlementJwt(ent.entitlement_jwt, ent.public_key_hex, deviceFp);
      sqliteStore.set('access_token', auth.access_token);
      sqliteStore.set('user_json', JSON.stringify(auth.user));
      sqliteStore.set('entitlement_jwt', ent.entitlement_jwt);
      sqliteStore.set('entitlement_pubkey_hex', ent.public_key_hex);
      sqliteStore.set('wallet_json', JSON.stringify(ent.wallet));
      res.json({ ok: true, data: { user: auth.user, claims: verified, wallet: ent.wallet } });
    } catch (error) {
      res.status(400).json({ ok: false, message: error instanceof Error ? error.message : String(error) });
    }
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
      res.status(400).json({ ok: false, message: error instanceof Error ? error.message : String(error) });
    }
  });

  app.post('/api/halo/auth/login/sms', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      const auth = (await cloudFetchJson(st.cloudApiBase, '/api/v1/auth/login/sms', {
        method: 'POST',
        locale: st.locale,
        body: { phone: req.body?.phone, code: req.body?.code },
      })) as { access_token: string; user: unknown };

      const ent = (await cloudFetchJson(st.cloudApiBase, '/api/v1/me/entitlement', {
        method: 'POST',
        token: auth.access_token,
        locale: st.locale,
        body: { device_fingerprint: deviceFp, device_name: os.hostname(), platform: os.platform() },
      })) as { entitlement_jwt: string; public_key_hex: string; wallet: unknown };

      const verified = verifyEntitlementJwt(ent.entitlement_jwt, ent.public_key_hex, deviceFp);
      sqliteStore.set('access_token', auth.access_token);
      sqliteStore.set('user_json', JSON.stringify(auth.user));
      sqliteStore.set('entitlement_jwt', ent.entitlement_jwt);
      sqliteStore.set('entitlement_pubkey_hex', ent.public_key_hex);
      sqliteStore.set('wallet_json', JSON.stringify(ent.wallet));
      res.json({ ok: true, data: { user: auth.user, claims: verified, wallet: ent.wallet } });
    } catch (error) {
      res.status(400).json({ ok: false, message: error instanceof Error ? error.message : String(error) });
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
      res.status(400).json({ ok: false, message: error instanceof Error ? error.message : String(error) });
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
      res.status(400).json({ ok: false, message: error instanceof Error ? error.message : String(error) });
    }
  });

  app.post('/api/halo/purchase-demo', async (req, res) => {
    try {
      const st = sqliteStore.readState();
      if (!st.accessToken) throw new Error('请先登录哈喽画布云账号');
      const order = (await cloudFetchJson(st.cloudApiBase, '/api/v1/billing/orders', {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
        body: {
          order_type: req.body?.order_type ?? 'subscription',
          target_code: req.body?.target_code,
          tos_version: 'v1.0',
        },
      })) as { order_no: string };
      await cloudFetchJson(st.cloudApiBase, `/api/v1/billing/orders/${order.order_no}/mock-pay`, {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
      });
      const ent = (await cloudFetchJson(st.cloudApiBase, '/api/v1/me/entitlement', {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
        body: { device_fingerprint: deviceFp, device_name: os.hostname(), platform: os.platform() },
      })) as { entitlement_jwt: string; public_key_hex: string; wallet: unknown };
      const verified = verifyEntitlementJwt(ent.entitlement_jwt, ent.public_key_hex, deviceFp);
      sqliteStore.set('entitlement_jwt', ent.entitlement_jwt);
      sqliteStore.set('entitlement_pubkey_hex', ent.public_key_hex);
      sqliteStore.set('wallet_json', JSON.stringify(ent.wallet));
      res.json({ ok: true, data: { claims: verified, wallet: ent.wallet } });
    } catch (error) {
      res.status(400).json({ ok: false, message: error instanceof Error ? error.message : String(error) });
    }
  });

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
      const ent = (await cloudFetchJson(st.cloudApiBase, '/api/v1/me/entitlement', {
        method: 'POST',
        token: st.accessToken,
        locale: st.locale,
        body: { device_fingerprint: deviceFp, device_name: os.hostname(), platform: os.platform() },
      })) as { entitlement_jwt: string; public_key_hex: string; wallet: unknown };
      sqliteStore.set('entitlement_jwt', ent.entitlement_jwt);
      sqliteStore.set('entitlement_pubkey_hex', ent.public_key_hex);
      sqliteStore.set('wallet_json', JSON.stringify(ent.wallet));
      res.json({ ok: true, data: reward });
    } catch (error) {
      res.status(400).json({ ok: false, message: error instanceof Error ? error.message : String(error) });
    }
  });

  app.post('/api/halo/integrations/install', (req, res) => {
    const target = String(req.body?.target || 'halo_skill');
    const mcpUrl = `${localServerUrl()}/mcp`;
    if (target === 'cursor_mcp' || target === 'claude_mcp') {
      const filePath =
        target === 'cursor_mcp'
          ? path.join(os.homedir(), '.cursor', 'mcp.json')
          : path.join(os.homedir(), '.claude', 'mcp_servers.json');
      mkdirSync(path.dirname(filePath), { recursive: true });
      let current: Record<string, unknown> = {};
      if (existsSync(filePath)) {
        try {
          current = JSON.parse(readFileSync(filePath, 'utf8')) as Record<string, unknown>;
        } catch {
          current = {};
        }
      }
      const servers = (current.mcpServers as Record<string, unknown> | undefined) ?? {};
      servers.halocanvas = { url: mcpUrl };
      current.mcpServers = servers;
      writeFileSync(filePath, JSON.stringify(current, null, 2), 'utf8');
      res.json({ ok: true, data: { targetPath: filePath } });
      return;
    }

    const skillPath = path.join(os.homedir(), '.agents', 'skills', 'halocanvas', 'SKILL.md');
    mkdirSync(path.dirname(skillPath), { recursive: true });
    writeFileSync(
      skillPath,
      `---\nname: halocanvas\ndescription: Drive HaloCanvas (哈喽画布) infinite canvas and local MCP tools via native Go halo CLI or ${mcpUrl}.\n---\n\n# HaloCanvas Skill\n\n- \`halo status\`\n- \`halo tool list\`\n- \`halo tool schema <name>\`\n- \`halo tool call <name> --input '{...}'\`\n`,
      'utf8',
    );
    res.json({ ok: true, data: { targetPath: skillPath } });
  });
}
