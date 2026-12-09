import { create } from 'zustand';
import { setDocsUrl } from '@workbench/constant/env';
import { usePluginStore } from '@workbench/stores/use-plugin-store';
import {
  DEFAULT_BILLING_DISPLAY,
  type BillingDisplayConfig,
  type OfficialModelPricingRule,
} from '../../../shared/billingDisplay';
import type { HaloLocale } from '../../../shared/i18n';
import { haloLocalApi } from '../api/client';

export interface HaloPlanItem {
  code: string;
  tier_level: number;
  name: string;
  duration_unit: string;
  duration_value: number;
  price_yuan: string;
  promo_price_yuan: string | null;
  promo_limit: number;
  promo_sold: number;
  initial_grant_yuan: string;
  cycle_grant_yuan: string;
  grant_cycles_limit: number;
}

export interface HaloPackItem {
  code: string;
  name: string;
  amount_yuan: string;
  bonus_yuan: string;
  price_yuan: string;
  min_tier_level: number;
}

export interface HaloUpgradeQuote {
  from_plan_code: string;
  to_plan_code: string;
  original_yuan: string;
  prorated_credit_yuan: string;
  payable_yuan: string;
  unissued_full_cycles: number;
  current_cycle_ratio: string;
  new_expires_at: string | null;
  immediate_grant_yuan: string;
}

export interface HaloEntitlementSnapshot {
  byok_enabled: boolean;
  mcp_enabled: boolean;
  cli_enabled: boolean;
  watermark_free: boolean;
  max_byok_muse_slots: number;
  max_byok_doubao_slots: number;
  max_publish_per_platform: number;
  max_devices: number;
  max_device_rebinds: number;
  max_concurrency: number;
  cloud_sync_mb: number;
  model_discount_rate: string;
}

export interface HaloOfficialModelSummary {
  model_key: string;
  display_name: string;
  media_type: string;
  min_tier_level: number;
  locked_by_tier: boolean;
  pricing_rule?: OfficialModelPricingRule;
}

export interface HaloPublicAuthConfig {
  register_enabled: boolean;
  sms_login_enabled: boolean;
  wechat_login_enabled: boolean;
}

export interface HaloWeChatQrPayload {
  state: string;
  authorize_url: string;
  configured?: boolean;
  is_sandbox?: boolean;
}

export interface HaloWeChatPollPayload {
  status: 'pending' | 'authenticated' | 'bind_required' | 'expired';
  bind_ticket?: string;
  nickname?: string;
}

const DEFAULT_ENTITLEMENTS: HaloEntitlementSnapshot = {
  byok_enabled: false,
  mcp_enabled: true,
  cli_enabled: true,
  watermark_free: false,
  max_byok_muse_slots: 0,
  max_byok_doubao_slots: 0,
  max_publish_per_platform: 1,
  max_devices: 1,
  max_device_rebinds: 0,
  max_concurrency: 1,
  cloud_sync_mb: 128,
  model_discount_rate: '1.00',
};

interface StatePayload {
  locale: string;
  cloudReachable?: boolean;
  authConfig?: Partial<HaloPublicAuthConfig>;
  docsUrl?: string;
  supportContact?: string;
  billingDisplay?: Partial<BillingDisplayConfig>;
  signedIn: boolean;
  user?: { nickname?: string; email?: string; phone?: string } | null;
  claims?: {
    plan_code?: 'free' | 'trial_26h' | 'monthly' | 'quarterly' | 'yearly' | 'lifetime';
    tier_level?: number;
    subscription_expires_at?: string | null;
    entitlements?: Partial<HaloEntitlementSnapshot>;
  };
  wallet?: { available_yuan?: string; frozen_yuan?: string; debt_yuan?: string };
  officialModels?: HaloOfficialModelSummary[];
  officialChannelActive?: boolean;
  mcpEndpoint?: string;
  deviceFingerprint?: string;
  spendConfirmThresholdYuan?: string;
}

interface CatalogPayload {
  plans?: HaloPlanItem[];
  credit_packs?: HaloPackItem[];
  billing_display_mode?: string;
  credits_per_yuan?: string;
}

export type HaloCommercialTab = 'plans' | 'packs' | 'benefits' | 'account';

interface HaloCommercialStore {
  hydrated: boolean;
  cloudReachable: boolean;
  authConfig: HaloPublicAuthConfig;
  docsUrl: string;
  supportContact: string;
  billingDisplay: BillingDisplayConfig;
  modalOpen: boolean;
  modalTab: HaloCommercialTab;
  locale: HaloLocale;
  signedIn: boolean;
  accountName: string;
  planCode: 'free' | 'trial_26h' | 'monthly' | 'quarterly' | 'yearly' | 'lifetime';
  tierLevel: number;
  subscriptionExpiresAt: string | null;
  entitlements: HaloEntitlementSnapshot;
  officialModels: HaloOfficialModelSummary[];
  officialChannelActive: boolean;
  availableYuan: string;
  frozenYuan: string;
  debtYuan: string;
  mcpEndpoint: string;
  deviceFingerprint: string;
  spendConfirmThresholdYuan: string;
  plans: HaloPlanItem[];
  packs: HaloPackItem[];
  activeQuote: HaloUpgradeQuote | null;
  hydrate: () => Promise<void>;
  setModalOpen: (open: boolean, tab?: HaloCommercialTab) => void;
  setModalTab: (tab: HaloCommercialTab) => void;
  setLocale: (next: HaloLocale) => Promise<void>;
  toggleLocale: () => Promise<void>;
  login: (phone: string, password: string) => Promise<void>;
  register: (input: { phone: string; password: string; nickname?: string; sms_code?: string }) => Promise<void>;
  logout: () => Promise<void>;
  sendSmsCode: (phone: string) => Promise<number>;
  loginBySms: (phone: string, code: string) => Promise<void>;
  fetchWeChatQrUrl: () => Promise<string>;
  fetchWeChatQrPayload: () => Promise<HaloWeChatQrPayload>;
  pollWeChatStatus: (state: string) => Promise<HaloWeChatPollPayload>;
  bindWeChatPhone: (input: {
    bind_ticket: string;
    phone: string;
    password: string;
    nickname?: string;
  }) => Promise<void>;
  simulateWeChatScanDev: (state: string, mode: 'bound' | 'unbound') => Promise<void>;
  fetchQuote: (targetPlanCode: string) => Promise<void>;
  purchase: (orderType: 'subscription' | 'subscription_upgrade' | 'credit_pack', targetCode: string) => Promise<void>;
  redeem: (code: string) => Promise<void>;
}

function notifyAuthAndChannelsChanged(): void {
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent('halocanvas:channels-reload'));
  }
}

export const useHaloCommercialStore = create<HaloCommercialStore>((set, get) => ({
  hydrated: false,
  cloudReachable: true,
  authConfig: {
    register_enabled: true,
    sms_login_enabled: false,
    wechat_login_enabled: false,
  },
  docsUrl: '',
  supportContact: '',
  billingDisplay: DEFAULT_BILLING_DISPLAY,
  modalOpen: false,
  modalTab: 'plans',
  locale: 'zh-CN',
  signedIn: false,
  accountName: 'Guest',
  planCode: 'free',
  tierLevel: 0,
  subscriptionExpiresAt: null,
  entitlements: DEFAULT_ENTITLEMENTS,
  officialModels: [],
  officialChannelActive: false,
  availableYuan: '0.00',
  frozenYuan: '0.00',
  debtYuan: '0.00',
  mcpEndpoint: 'http://127.0.0.1:19527/mcp',
  deviceFingerprint: '',
  spendConfirmThresholdYuan: '1.00',
  plans: [],
  packs: [],
  activeQuote: null,

  hydrate: async () => {
    try {
      const [st, cat] = await Promise.all([
        haloLocalApi<StatePayload>('/api/halo/state'),
        haloLocalApi<CatalogPayload>('/api/halo/catalog'),
      ]);
      const officialModels = st.officialModels ?? [];
      const nextDocsUrl = (st.docsUrl ?? '').trim();
      if (setDocsUrl(nextDocsUrl)) {
        usePluginStore.setState((prev) => ({ revision: prev.revision + 1 }));
      }
      const modeRaw = cat.billing_display_mode || st.billingDisplay?.mode || 'credits';
      const ratioRaw = cat.credits_per_yuan || st.billingDisplay?.creditsPerYuan || '100';

      set({
        hydrated: true,
        cloudReachable: st.cloudReachable !== false,
        authConfig: {
          register_enabled: st.authConfig?.register_enabled !== false,
          sms_login_enabled: Boolean(st.authConfig?.sms_login_enabled),
          wechat_login_enabled: Boolean(st.authConfig?.wechat_login_enabled),
        },
        docsUrl: nextDocsUrl,
        supportContact: (st.supportContact ?? '').trim(),
        billingDisplay: {
          mode: modeRaw === 'cny' ? 'cny' : 'credits',
          creditsPerYuan: String(ratioRaw),
        },
        locale: st.locale === 'en-US' ? 'en-US' : 'zh-CN',
        signedIn: Boolean(st.signedIn),
        accountName: st.user?.nickname || st.user?.phone || 'Guest',
        planCode: st.claims?.plan_code ?? 'free',
        tierLevel: Number(st.claims?.tier_level ?? 0),
        subscriptionExpiresAt: st.claims?.subscription_expires_at ?? null,
        entitlements: {
          ...DEFAULT_ENTITLEMENTS,
          ...(st.claims?.entitlements ?? {}),
        },
        officialModels,
        officialChannelActive: Boolean(st.officialChannelActive ?? officialModels.length > 0),
        availableYuan: String(st.wallet?.available_yuan ?? '0.00'),
        frozenYuan: String(st.wallet?.frozen_yuan ?? '0.00'),
        debtYuan: String(st.wallet?.debt_yuan ?? '0.00'),
        mcpEndpoint: st.mcpEndpoint || 'http://127.0.0.1:19527/mcp',
        deviceFingerprint: st.deviceFingerprint || '',
        spendConfirmThresholdYuan: String(st.spendConfirmThresholdYuan ?? '1.00'),
        plans: cat.plans ?? [],
        packs: cat.credit_packs ?? [],
      });
    } catch {
      set({ hydrated: true, cloudReachable: false, signedIn: false });
    }
  },

  setModalOpen: (open, tab) =>
    set({
      modalOpen: open,
      modalTab: tab ?? get().modalTab,
      activeQuote: open ? get().activeQuote : null,
    }),

  setModalTab: (tab) => set({ modalTab: tab }),

  setLocale: async (next) => {
    set({ locale: next });
    try {
      await haloLocalApi('/api/halo/preferences', { method: 'POST', body: { locale: next } });
      window.dispatchEvent(new CustomEvent('halocanvas:preferences-updated'));
      await get().hydrate();
    } catch {
      // UI language already updated cleanly
    }
  },

  toggleLocale: async () => {
    const next: HaloLocale = get().locale === 'zh-CN' ? 'en-US' : 'zh-CN';
    await get().setLocale(next);
  },

  login: async (phone, password) => {
    await haloLocalApi('/api/halo/auth/login', { method: 'POST', body: { phone, password } });
    await get().hydrate();
    notifyAuthAndChannelsChanged();
  },

  register: async (input) => {
    await haloLocalApi('/api/halo/auth/register', { method: 'POST', body: input });
    await get().hydrate();
    notifyAuthAndChannelsChanged();
  },

  logout: async () => {
    await haloLocalApi('/api/halo/auth/logout', { method: 'POST', body: {} });
    set({ modalOpen: false });
    await get().hydrate();
    notifyAuthAndChannelsChanged();
  },

  sendSmsCode: async (phone) => {
    const res = await haloLocalApi<{ cooldown_seconds: number }>('/api/halo/auth/sms/send', {
      method: 'POST',
      body: { phone },
    });
    return res.cooldown_seconds;
  },

  loginBySms: async (phone, code) => {
    await haloLocalApi('/api/halo/auth/login/sms', { method: 'POST', body: { phone, code } });
    await get().hydrate();
    notifyAuthAndChannelsChanged();
  },

  fetchWeChatQrUrl: async () => {
    const res = await haloLocalApi<HaloWeChatQrPayload>('/api/halo/auth/wechat/qrcode');
    return res.authorize_url;
  },

  fetchWeChatQrPayload: async () => {
    return haloLocalApi<HaloWeChatQrPayload>('/api/halo/auth/wechat/qrcode');
  },

  pollWeChatStatus: async (state) => {
    const res = await haloLocalApi<HaloWeChatPollPayload>(
      `/api/halo/auth/wechat/status?state=${encodeURIComponent(state)}`,
    );
    if (res.status === 'authenticated') {
      await get().hydrate();
      notifyAuthAndChannelsChanged();
    }
    return res;
  },

  bindWeChatPhone: async (input) => {
    await haloLocalApi('/api/halo/auth/wechat/bind', { method: 'POST', body: input });
    await get().hydrate();
    notifyAuthAndChannelsChanged();
  },

  simulateWeChatScanDev: async (state, mode) => {
    await haloLocalApi('/api/halo/auth/wechat/dev-simulate', {
      method: 'POST',
      body: { state, mode },
    });
  },

  fetchQuote: async (targetPlanCode) => {
    const q = await haloLocalApi<HaloUpgradeQuote>('/api/halo/upgrade-quote', {
      method: 'POST',
      body: { target_plan_code: targetPlanCode },
    });
    set({ activeQuote: q });
  },

  purchase: async (orderType, targetCode) => {
    await haloLocalApi('/api/halo/purchase-demo', {
      method: 'POST',
      body: { order_type: orderType, target_code: targetCode },
    });
    set({ activeQuote: null });
    await get().hydrate();
    notifyAuthAndChannelsChanged();
  },

  redeem: async (code) => {
    await haloLocalApi('/api/halo/redeem', { method: 'POST', body: { code } });
    await get().hydrate();
    notifyAuthAndChannelsChanged();
  },
}));
