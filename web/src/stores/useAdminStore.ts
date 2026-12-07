import { create } from 'zustand';
import i18n from '../i18n';

interface AdminUiState {
  token: string | null;
  username: string;
  locale: 'zh-CN' | 'en-US';
  sidebarCollapsed: boolean;
  setAuth: (token: string, username: string) => void;
  clearAuth: () => void;
  toggleLocale: () => void;
  setSidebarCollapsed: (collapsed: boolean) => void;
}

export const useAdminStore = create<AdminUiState>((set, get) => ({
  token: window.localStorage.getItem('halo_admin_token'),
  username: window.localStorage.getItem('halo_admin_user') || 'admin',
  locale: (window.localStorage.getItem('halo_admin_locale') as 'zh-CN' | 'en-US') || 'zh-CN',
  sidebarCollapsed: window.localStorage.getItem('halo_admin_collapsed') === 'true',

  setAuth: (token, username) => {
    window.localStorage.setItem('halo_admin_token', token);
    window.localStorage.setItem('halo_admin_user', username);
    set({ token, username });
  },

  clearAuth: () => {
    window.localStorage.removeItem('halo_admin_token');
    set({ token: null });
  },

  toggleLocale: () => {
    const next = get().locale === 'zh-CN' ? 'en-US' : 'zh-CN';
    window.localStorage.setItem('halo_admin_locale', next);
    void i18n.changeLanguage(next);
    set({ locale: next });
  },

  setSidebarCollapsed: (collapsed) => {
    window.localStorage.setItem('halo_admin_collapsed', String(collapsed));
    set({ sidebarCollapsed: collapsed });
  },
}));
