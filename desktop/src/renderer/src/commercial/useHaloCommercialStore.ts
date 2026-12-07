import { create } from 'zustand';
import type { HaloLocale } from '../../../shared/i18n';
import { haloLocalApi } from '../api/client';

export interface HaloPlanItem {
  code: string;
  tier_level: number;
  name: string;
  duration_unit: string;
  duration_value: number;
  price_fen: number;
  promo_price_fen: number | null;
  promo_limit: number;
  promo_sold: number;
  initial_grant_credits: number;
  cycle_grant_credits: number;
  grant_cycles_limit: number;
}

export interface HaloPackItem {
  code: string;
  name: string;
  credits: number;
  bonus_credits: number;
  price_fen: number;
  min_tier_level: number;
}

export interface HaloUpgradeQuote {
  from_plan_code: string;
  to_plan_code: string;
  original_fen: number;
  prorated_credit_fen: number;
  payable_fen: number;
  unissued_full_cycles: number;
  current_cycle_ratio: string;
  new_expires_at: string | null;
  immediate_grant_credits: number;
}

interface StatePayload {
  locale: string;
  signedIn: boolean;
  user?: { nickname?: string; email?: string; phone?: string } | null;
  claims?: {
    plan_code?: 'free' | 'trial_26h' | 'monthly' | 'quarterly' | 'yearly' | 'lifetime';
    tier_level?: number;
    subscription_expires_at?: string | null;
  };
  wallet?: { grant_available?: number; topup_available?: number };
  mcpEndpoint?: string;
  deviceFingerprint?: string;
}

interface CatalogPayload {
  plans?: HaloPlanItem[];
  credit_packs?: HaloPackItem[];
}

interface HaloCommercialStore {
  hydrated: boolean;
  modalOpen: boolean;
  locale: HaloLocale;
  signedIn: boolean;
  accountName: string;
  planCode: 'free' | 'trial_26h' | 'monthly' | 'quarterly' | 'yearly' | 'lifetime';
  tierLevel: number;
  grantAvailable: number;
  topupAvailable: number;
  mcpEndpoint: string;
  deviceFingerprint: string;
  plans: HaloPlanItem[];
  packs: HaloPackItem[];
  activeQuote: HaloUpgradeQuote | null;
  hydrate: () => Promise<void>;
  setModalOpen: (open: boolean) => void;
  toggleLocale: () => Promise<void>;
  login: (phone: string, password: string) => Promise<void>;
  sendSmsCode: (phone: string) => Promise<number>;
  loginBySms: (phone: string, code: string) => Promise<void>;
  fetchWeChatQrUrl: () => Promise<string>;
  fetchQuote: (targetPlanCode: string) => Promise<void>;
  purchase: (orderType: 'subscription' | 'subscription_upgrade' | 'credit_pack', targetCode: string) => Promise<void>;
  redeem: (code: string) => Promise<void>;
  installIntegration: (target: 'cursor_mcp' | 'claude_mcp' | 'halo_skill') => Promise<string>;
}

export const useHaloCommercialStore = create<HaloCommercialStore>((set, get) => ({
  hydrated: false,
  modalOpen: false,
  locale: 'zh-CN',
  signedIn: false,
  accountName: 'Guest',
  planCode: 'free',
  tierLevel: 0,
  grantAvailable: 0,
  topupAvailable: 0,
  mcpEndpoint: 'http://127.0.0.1:19527/mcp',
  deviceFingerprint: '',
  plans: [],
  packs: [],
  activeQuote: null,

  hydrate: async () => {
    try {
      const [st, cat] = await Promise.all([
        haloLocalApi<StatePayload>('/api/halo/state'),
        haloLocalApi<CatalogPayload>('/api/halo/catalog'),
      ]);
      set({
        hydrated: true,
        locale: st.locale === 'en-US' ? 'en-US' : 'zh-CN',
        signedIn: Boolean(st.signedIn),
        accountName: st.user?.phone || st.user?.nickname || 'Guest',
        planCode: st.claims?.plan_code ?? 'free',
        tierLevel: Number(st.claims?.tier_level ?? 0),
        grantAvailable: Number(st.wallet?.grant_available ?? 0),
        topupAvailable: Number(st.wallet?.topup_available ?? 0),
        mcpEndpoint: st.mcpEndpoint || 'http://127.0.0.1:19527/mcp',
        deviceFingerprint: st.deviceFingerprint || '',
        plans: cat.plans ?? [],
        packs: cat.credit_packs ?? [],
      });
    } catch {
      set({ hydrated: true });
    }
  },

  setModalOpen: (open) => set({ modalOpen: open, activeQuote: open ? get().activeQuote : null }),

  toggleLocale: async () => {
    const next: HaloLocale = get().locale === 'zh-CN' ? 'en-US' : 'zh-CN';
    set({ locale: next });
    try {
      await haloLocalApi('/api/halo/preferences', { method: 'POST', body: { locale: next } });
      await get().hydrate();
    } catch {
      // UI language already updated cleanly
    }
  },

  login: async (phone, password) => {
    await haloLocalApi('/api/halo/auth/login', { method: 'POST', body: { phone, password } });
    await get().hydrate();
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
  },

  fetchWeChatQrUrl: async () => {
    const res = await haloLocalApi<{ authorize_url: string }>('/api/halo/auth/wechat/qrcode');
    return res.authorize_url;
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
  },

  redeem: async (code) => {
    await haloLocalApi('/api/halo/redeem', { method: 'POST', body: { code } });
    await get().hydrate();
  },

  installIntegration: async (target) => {
    const res = await haloLocalApi<{ targetPath: string }>('/api/halo/integrations/install', {
      method: 'POST',
      body: { target },
    });
    return res.targetPath;
  },
}));
