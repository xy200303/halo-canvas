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
  provider_code?: string;
  protocol?: string;
  script_id?: string;
  min_tier_level: number;
  locked_by_tier: boolean;
  has_live_channel?: boolean;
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
  max_devices: 1,
  max_device_rebinds: 0,
  max_concurrency: 1,
  cloud_sync_mb: 128,
  model_discount_rate: '1.00',
};

interface StatePayload {
  locale: string;
  cloudApiBase?: string;
  cloudReachable?: boolean;
  authConfig?: Partial<HaloPublicAuthConfig>;
  docsUrl?: string;
  supportContact?: string;
  billingDisplay?: Partial<BillingDisplayConfig>;
  paymentChannels?: string[];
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
  payment_channels?: string[];
}

export type HaloCommercialTab = 'plans' | 'packs' | 'benefits' | 'orders' | 'account';

export interface HaloCheckoutOrder {
  id?: string;
  order_no: string;
  order_type: string;
  target_id: string;
  subject_label?: string;
  original_yuan: string;
  discount_yuan: string;
  payable_yuan: string;
  pay_channel: 'wechat_native' | 'alipay_qr' | string;
  code_url: string;
  qr_svg_data_url?: string;
  available_channels?: string[];
  status: 'pending' | 'paid' | 'cancelled' | 'expired' | 'refunded' | string;
  expires_at: string;
  paid_at?: string;
  created_at: string;
}

export interface HaloInvoiceItem {
  id: string;
  order_no: string;
  title_type: 'personal' | 'company' | string;
  title_name: string;
  tax_no: string;
  amount_yuan: string;
  email: string;
  status: 'pending' | 'issued' | string;
  pdf_file_id: string;
  download_url?: string;
  pdf_url?: string;
  pdf_download_url?: string;
  email_sent?: boolean;
  issued_at?: string;
  created_at: string;
}

interface HaloCommercialStore {
  hydrated: boolean;
  cloudApiBase: string;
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
  paymentChannels: string[];
  activeQuote: HaloUpgradeQuote | null;
  checkoutOrder: HaloCheckoutOrder | null;
  orders: HaloCheckoutOrder[];
  invoices: HaloInvoiceItem[];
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
  fetchQuote: (targetPlanCode: string) => Promise<void>;
  purchase: (
    orderType: 'subscription' | 'subscription_upgrade' | 'upgrade' | 'credit_pack',
    targetCode: string,
    subjectLabel?: string,
  ) => Promise<HaloCheckoutOrder>;
  switchCheckoutChannel: (orderNo: string, payChannel: 'wechat_native' | 'alipay_qr') => Promise<HaloCheckoutOrder>;
  pollCheckoutOrder: (orderNo: string) => Promise<HaloCheckoutOrder>;
  cancelCheckoutOrder: (orderNo: string) => Promise<void>;
  closeCheckoutModal: () => void;
  openExistingOrderCheckout: (order: HaloCheckoutOrder) => Promise<void>;
  loadOrdersAndInvoices: () => Promise<void>;
  requestInvoice: (input: {
    order_no: string;
    title_type: 'personal' | 'company';
    title_name: string;
    tax_no?: string;
    email: string;
  }) => Promise<HaloInvoiceItem>;
  redeem: (code: string) => Promise<void>;
}

let lastOfficialChannelSignature = '';

function buildOfficialChannelSignature(
  signedIn: boolean,
  tierLevel: number,
  models: HaloOfficialModelSummary[],
): string {
  if (!signedIn) return 'guest';
  const modelDigest = models
    .map(
      (m) =>
        `${m.model_key}:${m.media_type}:${m.script_id ?? m.protocol ?? m.provider_code ?? ''}:${m.locked_by_tier ? '1' : '0'}:${m.has_live_channel === false ? '0' : '1'}`,
    )
    .join(',');
  return `${tierLevel}|${modelDigest}`;
}

function notifyAuthAndChannelsChanged(): void {
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent('halocanvas:channels-reload'));
  }
}

export const useHaloCommercialStore = create<HaloCommercialStore>((set, get) => ({
  hydrated: false,
  cloudApiBase: '',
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
  paymentChannels: [],
  activeQuote: null,
  checkoutOrder: null,
  orders: [],
  invoices: [],

  hydrate: async () => {
    try {
      const [st, cat] = await Promise.all([
        haloLocalApi<StatePayload>('/api/halo/state'),
        haloLocalApi<CatalogPayload>('/api/cloud/v1/billing/catalog').catch(
          () => ({}) as CatalogPayload,
        ),
      ]);
      const officialModels = st.officialModels ?? [];
      const nextDocsUrl = (st.docsUrl ?? '').trim();
      if (setDocsUrl(nextDocsUrl)) {
        usePluginStore.setState((prev) => ({ revision: prev.revision + 1 }));
      }
      const modeRaw = cat.billing_display_mode || st.billingDisplay?.mode || 'credits';
      const ratioRaw = cat.credits_per_yuan || st.billingDisplay?.creditsPerYuan || '100';

      const nextSignedIn = Boolean(st.signedIn);
      const nextTierLevel = Number(st.claims?.tier_level ?? 0);
      const nextSig = buildOfficialChannelSignature(nextSignedIn, nextTierLevel, officialModels);
      const channelsChanged = nextSig !== lastOfficialChannelSignature;
      lastOfficialChannelSignature = nextSig;

      set({
        hydrated: true,
        cloudApiBase: (st.cloudApiBase ?? '').replace(/\/+$/, ''),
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
        signedIn: nextSignedIn,
        accountName: st.user?.nickname || st.user?.phone || 'Guest',
        planCode: st.claims?.plan_code ?? 'free',
        tierLevel: nextTierLevel,
        subscriptionExpiresAt: st.claims?.subscription_expires_at ?? null,
        entitlements: {
          ...DEFAULT_ENTITLEMENTS,
          ...(st.claims?.entitlements ?? {}),
        },
        officialModels,
        officialChannelActive: Boolean(
          officialModels.some(
            (m) => m.media_type !== 'asr' && !m.locked_by_tier && m.has_live_channel !== false,
          ),
        ),
        availableYuan: String(st.wallet?.available_yuan ?? '0.00'),
        frozenYuan: String(st.wallet?.frozen_yuan ?? '0.00'),
        debtYuan: String(st.wallet?.debt_yuan ?? '0.00'),
        mcpEndpoint: st.mcpEndpoint || 'http://127.0.0.1:19527/mcp',
        deviceFingerprint: st.deviceFingerprint || '',
        spendConfirmThresholdYuan: String(st.spendConfirmThresholdYuan ?? '1.00'),
        plans: cat.plans ?? [],
        packs: cat.credit_packs ?? [],
        paymentChannels: Array.isArray(cat.payment_channels)
          ? cat.payment_channels
          : Array.isArray(st.paymentChannels)
            ? st.paymentChannels
            : [],
      });
      if (channelsChanged) {
        notifyAuthAndChannelsChanged();
      }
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
    const res = await haloLocalApi<{ cooldown_seconds: number }>('/api/cloud/v1/auth/sms/send', {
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
    const res = await haloLocalApi<HaloWeChatQrPayload>('/api/cloud/v1/auth/wechat/qrcode');
    return res.authorize_url;
  },

  fetchWeChatQrPayload: async () => {
    return haloLocalApi<HaloWeChatQrPayload>('/api/cloud/v1/auth/wechat/qrcode');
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

  fetchQuote: async (targetPlanCode) => {
    const q = await haloLocalApi<HaloUpgradeQuote>('/api/cloud/v1/billing/upgrade-quote', {
      method: 'POST',
      body: { target_plan_code: targetPlanCode },
    });
    set({ activeQuote: q });
  },

  purchase: async (orderType, targetCode, subjectLabel) => {
    const preferredChannel = get().paymentChannels[0] || 'alipay_qr';
    const normalizedOrderType = orderType === 'subscription_upgrade' ? 'upgrade' : orderType;
    const ord = await haloLocalApi<HaloCheckoutOrder>('/api/cloud/v1/billing/orders', {
      method: 'POST',
      body: {
        order_type: normalizedOrderType,
        target_code: targetCode,
        pay_channel: preferredChannel,
        tos_version: 'v1.0',
      },
    });
    const nextOrder: HaloCheckoutOrder = {
      ...ord,
      subject_label: subjectLabel || ord.target_id,
    };
    set({ checkoutOrder: nextOrder });
    return nextOrder;
  },

  switchCheckoutChannel: async (orderNo, payChannel) => {
    const prev = get().checkoutOrder;
    const ord = await haloLocalApi<HaloCheckoutOrder>(
      `/api/cloud/v1/billing/orders/${encodeURIComponent(orderNo)}/pay`,
      {
        method: 'POST',
        body: { pay_channel: payChannel },
      },
    );
    const nextOrder: HaloCheckoutOrder = {
      ...ord,
      subject_label: prev?.subject_label || ord.target_id,
    };
    set({ checkoutOrder: nextOrder });
    return nextOrder;
  },

  pollCheckoutOrder: async (orderNo) => {
    const prev = get().checkoutOrder;
    const ord = await haloLocalApi<HaloCheckoutOrder>(
      `/api/cloud/v1/billing/orders/${encodeURIComponent(orderNo)}`,
    );
    if (ord.status === 'paid') {
      set({ checkoutOrder: null, activeQuote: null });
      await get().hydrate();
      await get().loadOrdersAndInvoices().catch(() => undefined);
      notifyAuthAndChannelsChanged();
      return ord;
    }
    const nextOrder: HaloCheckoutOrder = {
      ...ord,
      subject_label: prev?.subject_label || ord.target_id,
    };
    set({ checkoutOrder: nextOrder });
    return nextOrder;
  },

  cancelCheckoutOrder: async (orderNo) => {
    await haloLocalApi(`/api/cloud/v1/billing/orders/${encodeURIComponent(orderNo)}/cancel`, {
      method: 'POST',
      body: {},
    });
    if (get().checkoutOrder?.order_no === orderNo) {
      set({ checkoutOrder: null });
    }
    await get().loadOrdersAndInvoices().catch(() => undefined);
  },

  closeCheckoutModal: () => set({ checkoutOrder: null }),

  openExistingOrderCheckout: async (order) => {
    const preferred = order.pay_channel || get().paymentChannels[0] || 'alipay_qr';
    const refreshed = await haloLocalApi<HaloCheckoutOrder>(
      `/api/cloud/v1/billing/orders/${encodeURIComponent(order.order_no)}/pay`,
      {
        method: 'POST',
        body: { pay_channel: preferred },
      },
    );
    set({ checkoutOrder: { ...refreshed, subject_label: order.subject_label || order.target_id } });
  },

  loadOrdersAndInvoices: async () => {
    if (!get().signedIn) {
      set({ orders: [], invoices: [] });
      return;
    }
    const cloudBase = get().cloudApiBase;
    const [orders, rawInvoices] = await Promise.all([
      haloLocalApi<HaloCheckoutOrder[]>('/api/cloud/v1/billing/orders').catch(() => []),
      haloLocalApi<HaloInvoiceItem[]>('/api/cloud/v1/billing/invoices').catch(() => []),
    ]);
    const invoices = (Array.isArray(rawInvoices) ? rawInvoices : []).map((inv) => {
      const rawUrl =
        inv.download_url ||
        inv.pdf_url ||
        (typeof inv.pdf_file_id === 'string' && inv.pdf_file_id.startsWith('/api/')
          ? inv.pdf_file_id
          : '');
      const pdfDownloadUrl = rawUrl.startsWith('/') ? `${cloudBase}${rawUrl}` : rawUrl;
      return {
        ...inv,
        pdf_download_url: pdfDownloadUrl,
      };
    });
    set({
      orders: Array.isArray(orders) ? orders : [],
      invoices,
    });
  },

  requestInvoice: async (input) => {
    const created = await haloLocalApi<HaloInvoiceItem>('/api/cloud/v1/billing/invoices', {
      method: 'POST',
      body: input,
    });
    await get().loadOrdersAndInvoices();
    return created;
  },

  redeem: async (code) => {
    await haloLocalApi('/api/cloud/v1/billing/redeem', { method: 'POST', body: { code } });
    await get().hydrate();
    notifyAuthAndChannelsChanged();
  },
}));
