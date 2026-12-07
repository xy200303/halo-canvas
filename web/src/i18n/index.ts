import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import enUS from './locales/en-US.json';
import zhCN from './locales/zh-CN.json';

const savedLocale =
  typeof window !== 'undefined' ? window.localStorage.getItem('halo_admin_locale') || 'zh-CN' : 'zh-CN';

void i18n.use(initReactI18next).init({
  resources: {
    'zh-CN': { translation: zhCN },
    'en-US': { translation: enUS },
  },
  lng: savedLocale,
  fallbackLng: 'zh-CN',
  interpolation: { escapeValue: false },
});

export default i18n;
