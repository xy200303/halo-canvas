// @ts-check
import { defineConfig } from 'astro/config';
import react from '@astrojs/react';
import tailwindcss from '@tailwindcss/vite';

try {
  process.loadEnvFile();
} catch {
  // Use environment variable or default production origin when .env is absent
}

const siteOrigin = (process.env.SITE_URL || 'https://halo.etvec.cn').replace(/\/+$/, '');

export default defineConfig({
  site: siteOrigin,
  output: 'static',
  trailingSlash: 'ignore',
  integrations: [react()],
  vite: {
    plugins: [tailwindcss()],
    server: {
      proxy: {
        '/api': 'http://127.0.0.1:8080',
      },
    },
  },
  devToolbar: { enabled: false },
});
