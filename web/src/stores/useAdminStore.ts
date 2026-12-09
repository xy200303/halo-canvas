import { create } from 'zustand';
import { adminRequest, registerUnauthorizedHandler } from '../api/client';
import i18n from '../i18n';
import type { ColorScheme } from '../theme/antdTheme';

export interface AdminProfileDTO {
  phone: string;
  name: string;
  role: string;
  permissions: string[];
  is_active: boolean;
}

export interface AdminLoginResultDTO {
  access_token: string;
  expires_at: number;
  admin: AdminProfileDTO;
}

interface AdminUiState {
  ready: boolean;
  token: string | null;
  phone: string;
  name: string;
  role: string;
  permissions: string[];
  locale: 'zh-CN' | 'en-US';
  colorScheme: ColorScheme;
  sidebarCollapsed: boolean;
  bootstrapAuth: () => Promise<void>;
  setSession: (token: string, admin: AdminProfileDTO) => void;
  refreshProfile: () => Promise<void>;
  clearAuth: () => void;
  setLocale: (locale: 'zh-CN' | 'en-US') => void;
  toggleLocale: () => void;
  toggleColorScheme: () => void;
  setSidebarCollapsed: (collapsed: boolean) => void;
}

export const useAdminStore = create<AdminUiState>((set, get) => ({
  ready: false,
  token: window.localStorage.getItem('halo_admin_token'),
  phone: window.localStorage.getItem('halo_admin_phone') || '',
  name: window.localStorage.getItem('halo_admin_name') || '',
  role: window.localStorage.getItem('halo_admin_role') || '',
  permissions: [],
  locale: (window.localStorage.getItem('halo_admin_locale') as 'zh-CN' | 'en-US') || 'zh-CN',
  colorScheme: (window.localStorage.getItem('halo_admin_theme') as ColorScheme) || 'light',
  sidebarCollapsed: window.localStorage.getItem('halo_admin_collapsed') === 'true',

  bootstrapAuth: async () => {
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
      window.localStorage.setItem('halo_admin_phone', profile.phone);
      window.localStorage.setItem('halo_admin_name', profile.name);
      window.localStorage.setItem('halo_admin_role', profile.role);
      set({
        ready: true,
        token: savedToken,
        phone: profile.phone,
        name: profile.name,
        role: profile.role,
        permissions: profile.permissions ?? [],
      });
    } catch {
      window.localStorage.removeItem('halo_admin_token');
      window.localStorage.removeItem('halo_admin_phone');
      window.localStorage.removeItem('halo_admin_name');
      window.localStorage.removeItem('halo_admin_role');
      set({
        ready: true,
        token: null,
        phone: '',
        name: '',
        role: '',
        permissions: [],
      });
    }
  },

  setSession: (token, admin) => {
    window.localStorage.setItem('halo_admin_token', token);
    window.localStorage.setItem('halo_admin_phone', admin.phone);
    window.localStorage.setItem('halo_admin_name', admin.name);
    window.localStorage.setItem('halo_admin_role', admin.role);
    set({
      ready: true,
      token,
      phone: admin.phone,
      name: admin.name,
      role: admin.role,
      permissions: admin.permissions ?? [],
    });
  },

  refreshProfile: async () => {
    const curToken = get().token;
    if (!curToken) return;
    try {
      const profile = await adminRequest<AdminProfileDTO>('/admin/api/v1/auth/me', { token: curToken });
      set({
        phone: profile.phone,
        name: profile.name,
        role: profile.role,
        permissions: profile.permissions ?? [],
      });
    } catch {
      // Handled by 401 listener if token expired
    }
  },

  clearAuth: () => {
    window.localStorage.removeItem('halo_admin_token');
    window.localStorage.removeItem('halo_admin_phone');
    window.localStorage.removeItem('halo_admin_name');
    window.localStorage.removeItem('halo_admin_role');
    set({
      token: null,
      phone: '',
      name: '',
      role: '',
      permissions: [],
    });
  },

  setLocale: (next) => {
    window.localStorage.setItem('halo_admin_locale', next);
    void i18n.changeLanguage(next);
    set({ locale: next });
  },

  toggleLocale: () => {
    const next = get().locale === 'zh-CN' ? 'en-US' : 'zh-CN';
    get().setLocale(next);
  },

  toggleColorScheme: () => {
    const next: ColorScheme = get().colorScheme === 'light' ? 'dark' : 'light';
    window.localStorage.setItem('halo_admin_theme', next);
    set({ colorScheme: next });
  },

  setSidebarCollapsed: (collapsed) => {
    window.localStorage.setItem('halo_admin_collapsed', String(collapsed));
    set({ sidebarCollapsed: collapsed });
  },
}));

registerUnauthorizedHandler(() => {
  useAdminStore.getState().clearAuth();
});
