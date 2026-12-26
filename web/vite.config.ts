import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import tailwindcss from '@tailwindcss/vite';
import { tanstackRouter } from '@tanstack/router-plugin/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

// 锁定生成的路由树文件始终为 LF 行尾，避免 Windows 下 vite build 改写成 CRLF 导致下游校验脏改。
function lockRouteTreeLf(): Plugin {
  const routeTreePath = resolve(import.meta.dirname, 'src/routeTree.gen.ts');
  const normalize = () => {
    try {
      const raw = readFileSync(routeTreePath, 'utf8');
      if (raw.includes('\r')) {
        writeFileSync(routeTreePath, raw.replace(/\r\n?/g, '\n'), 'utf8');
      }
    } catch {
      // ignore before initial generation
    }
  };
  return {
    name: 'halocanvas:route-tree-lf',
    buildStart: normalize,
    buildEnd: normalize,
    closeBundle: normalize,
    handleHotUpdate({ file }) {
      if (resolve(file) === routeTreePath) normalize();
    },
  };
}

const proxyTarget = process.env.HALO_PROXY_TARGET || 'http://127.0.0.1:8080';
const apiProxy = {
  '/admin/api': {
    target: proxyTarget,
    changeOrigin: true,
  },
  '/api': {
    target: proxyTarget,
    changeOrigin: true,
  },
};

export default defineConfig({
  base: process.env.VITE_BASE_PATH || '/console/',
  plugins: [
    tanstackRouter({ target: 'react', autoCodeSplitting: true, quoteStyle: 'single', semicolons: true }),
    lockRouteTreeLf(),
    react(),
    tailwindcss(),
  ],
  resolve: {
    alias: {
      '@': resolve(import.meta.dirname, 'src'),
    },
  },
  server: {
    port: 5174,
    proxy: apiProxy,
  },
  preview: {
    port: 4174,
    proxy: apiProxy,
  },
  build: {
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'runtime', test: /node_modules[\\/](react|react-dom|i18next|react-i18next)[\\/]/ },
            { name: 'motion', test: /node_modules[\\/](motion|framer-motion|motion-dom|motion-utils)[\\/]/ },
            { name: 'chart-renderer', test: /node_modules[\\/]zrender[\\/]/ },
            { name: 'charts', test: /node_modules[\\/]echarts[\\/]/ },
            { name: 'table-query', test: /node_modules[\\/]@tanstack[\\/]/ },
          ],
        },
      },
    },
  },
});
