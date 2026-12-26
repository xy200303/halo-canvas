import { create } from 'zustand';
import { adminRequest, queryClient, registerUnauthorizedHandler } from '@/api/client';
import i18n from '@/i18n';
import type { ColorScheme } from '@/theme/chartPalette';

export interface AdminProfileDTO {
  id?: string;
  user_id?: string;
  phone: string;
  name: string;
  nickname?: string;
  signature?: string;
  avatar_url?: string;
  phone_change_enabled?: boolean;
  is_super_admin?: boolean;
  role: string;
  permissions: string[];
  is_active: boolean;
}

export interface AdminLoginResultDTO {
  access_token: string;
  expires_at: number;
  admin: AdminProfileDTO;
}

function applyDomTheme(scheme: ColorScheme) {
  if (typeof document === 'undefined') return;
  document.documentElement.dataset.theme = scheme;
  document.documentElement.style.colorScheme = scheme;
}

function readInitialTheme(): ColorScheme {
  if (typeof window === 'undefined') return 'light';
  const saved = window.localStorage.getItem('halo_admin_theme');
  const scheme: ColorScheme = saved === 'dark' ? 'dark' : 'light';
  applyDomTheme(scheme);
  return scheme;
}

function readInitialLocale(): 'zh-CN' | 'en-US' {
  if (typeof window === 'undefined') return 'zh-CN';
  const saved = window.localStorage.getItem('halo_admin_locale');
  return saved === 'en-US' ? 'en-US' : 'zh-CN';
}

interface AdminUiState {
  ready: boolean;
  sessionKey: number;
  token: string | null;
  userId: string;
  phone: string;
  name: string;
  signature: string;
  avatarUrl: string;
  phoneChangeEnabled: boolean;
  role: string;
  permissions: string[];
  locale: 'zh-CN' | 'en-US';
  colorScheme: ColorScheme;
  bootstrapAuth: () => Promise<void>;
  setSession: (token: string, admin: AdminProfileDTO) => void;
  refreshProfile: () => Promise<void>;
  applyProfile: (
    expectedSessionKey: number,
    patch: { name: string; signature: string; avatar_url: string },
  ) => boolean;
  clearAuth: () => void;
  setLocale: (locale: 'zh-CN' | 'en-US') => void;
  toggleLocale: () => void;
  setColorScheme: (scheme: ColorScheme) => void;
  toggleColorScheme: () => void;
  hasPerm: (perm: string) => boolean;
}

export const useAdminStore = create<AdminUiState>((set, get) => ({
  ready: false,
  sessionKey: 1,
  token: typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_token') : null,
  userId: typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_uid') || '' : '',
  phone: typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_phone') || '' : '',
  name: typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_name') || '' : '',
  signature: '',
  avatarUrl: '',
  phoneChangeEnabled: false,
  role: typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_role') || '' : '',
  permissions: [],
  locale: readInitialLocale(),
  colorScheme: readInitialTheme(),

  bootstrapAuth: async () => {
    applyDomTheme(get().colorScheme);
    const savedToken = window.localStorage.getItem('halo_admin_token');
    if (!savedToken) {
      set({ ready: true, token: null, permissions: [] });
      return;
    }
    try {
      const profile = await adminRequest<AdminProfileDTO>('/admin/api/v1/auth/me', {
        token: savedToken,
        skipUnauthorizedHook: true,
      });
      const uid = profile.id || profile.user_id || '';
      const displayName = profile.name || profile.nickname || '';
      window.localStorage.setItem('halo_admin_uid', uid);
      window.localStorage.setItem('halo_admin_phone', profile.phone || '');
      window.localStorage.setItem('halo_admin_name', displayName);
      window.localStorage.setItem('halo_admin_role', profile.role || '');
      set({
        ready: true,
        token: savedToken,
        userId: uid,
        phone: profile.phone || '',
        name: displayName,
        signature: profile.signature || '',
        avatarUrl: profile.avatar_url || '',
        phoneChangeEnabled: Boolean(profile.phone_change_enabled),
        role: profile.role || '',
        permissions: profile.permissions ?? [],
      });
    } catch {
      window.localStorage.removeItem('halo_admin_token');
      window.localStorage.removeItem('halo_admin_uid');
      window.localStorage.removeItem('halo_admin_phone');
      window.localStorage.removeItem('halo_admin_name');
      window.localStorage.removeItem('halo_admin_role');
      set((state) => ({
        ready: true,
        sessionKey: state.sessionKey + 1,
        token: null,
        userId: '',
        phone: '',
        name: '',
        signature: '',
        avatarUrl: '',
        phoneChangeEnabled: false,
        role: '',
        permissions: [],
      }));
    }
  },

  setSession: (token, admin) => {
    const uid = admin.id || admin.user_id || '';
    const displayName = admin.name || admin.nickname || '';
    window.localStorage.setItem('halo_admin_token', token);
    window.localStorage.setItem('halo_admin_uid', uid);
    window.localStorage.setItem('halo_admin_phone', admin.phone || '');
    window.localStorage.setItem('halo_admin_name', displayName);
    window.localStorage.setItem('halo_admin_role', admin.role || '');
    queryClient.clear();
    set((state) => ({
      ready: true,
      sessionKey: state.sessionKey + 1,
      token,
      userId: uid,
      phone: admin.phone || '',
      name: displayName,
      signature: admin.signature || '',
      avatarUrl: admin.avatar_url || '',
      phoneChangeEnabled: Boolean(admin.phone_change_enabled),
      role: admin.role || '',
      permissions: admin.permissions ?? [],
    }));
  },

  refreshProfile: async () => {
    const curToken = get().token;
    if (!curToken) return;
    try {
      const profile = await adminRequest<AdminProfileDTO>('/admin/api/v1/auth/me', { token: curToken });
      const uid = profile.id || profile.user_id || '';
      const displayName = profile.name || profile.nickname || '';
      window.localStorage.setItem('halo_admin_uid', uid);
      window.localStorage.setItem('halo_admin_phone', profile.phone || '');
      window.localStorage.setItem('halo_admin_name', displayName);
      window.localStorage.setItem('halo_admin_role', profile.role || '');
      set({
        userId: uid,
        phone: profile.phone || '',
        name: displayName,
        signature: profile.signature || '',
        avatarUrl: profile.avatar_url || '',
        phoneChangeEnabled: Boolean(profile.phone_change_enabled),
        role: profile.role || '',
        permissions: profile.permissions ?? [],
      });
    } catch {
      // Handled by 401 listener if token expired
    }
  },

  applyProfile: (expectedSessionKey, patch) => {
    if (get().sessionKey !== expectedSessionKey || !get().token) {
      return false;
    }
    window.localStorage.setItem('halo_admin_name', patch.name);
    set({
      name: patch.name,
      signature: patch.signature,
      avatarUrl: patch.avatar_url,
    });
    return true;
  },

  clearAuth: () => {
    window.localStorage.removeItem('halo_admin_token');
    window.localStorage.removeItem('halo_admin_uid');
    window.localStorage.removeItem('halo_admin_phone');
    window.localStorage.removeItem('halo_admin_name');
    window.localStorage.removeItem('halo_admin_role');
    queryClient.clear();
    set((state) => ({
      sessionKey: state.sessionKey + 1,
      token: null,
      userId: '',
      phone: '',
      name: '',
      signature: '',
      avatarUrl: '',
      phoneChangeEnabled: false,
      role: '',
      permissions: [],
    }));
  },

  setLocale: (next) => {
    window.localStorage.setItem('halo_admin_locale', next);
    void i18n.changeLanguage(next);
    if (typeof document !== 'undefined') {
      document.documentElement.lang = next;
    }
    set({ locale: next });
    const curToken = get().token;
    if (curToken) {
      void adminRequest('/api/v1/me/locale', {
        method: 'PUT',
        token: curToken,
        body: { locale: next },
        skipUnauthorizedHook: true,
      }).catch(() => undefined);
    }
  },

  toggleLocale: () => {
    const next = get().locale === 'zh-CN' ? 'en-US' : 'zh-CN';
    get().setLocale(next);
  },

  setColorScheme: (scheme) => {
    window.localStorage.setItem('halo_admin_theme', scheme);
    const doc =
      typeof document !== 'undefined'
        ? (document as Document & { startViewTransition?: (cb: () => void) => { finished: Promise<void> } })
        : undefined;
    const reduce =
      typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    if (doc?.startViewTransition && !reduce && doc.documentElement.dataset.theme !== scheme) {
      doc.documentElement.dataset.themeSwitching = 'true';
      void doc
        .startViewTransition(() => {
          applyDomTheme(scheme);
          set({ colorScheme: scheme });
        })
        .finished.finally(() => {
          delete doc.documentElement.dataset.themeSwitching;
        });
      return;
    }
    applyDomTheme(scheme);
    set({ colorScheme: scheme });
  },

  toggleColorScheme: () => {
    const next: ColorScheme = get().colorScheme === 'light' ? 'dark' : 'light';
    get().setColorScheme(next);
  },

  hasPerm: (perm) => {
    const { role, permissions } = get();
    if (role === 'super_admin' || role === 'admin') return true;
    return permissions.includes(perm);
  },
}));

registerUnauthorizedHandler(() => {
  useAdminStore.getState().clearAuth();
});
