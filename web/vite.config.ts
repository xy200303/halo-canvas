import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig({
  base: process.env.VITE_BASE_PATH || '/console/',
  plugins: [react()],
  server: {
    port: 5174,
    proxy: {
      '/admin/api': 'http://127.0.0.1:8080',
      '/api': 'http://127.0.0.1:8080',
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined;
          if (id.includes('@ant-design/pro-components')) return 'pro-components';
          if (id.includes('echarts')) return 'echarts';
          if (id.includes('antd') || id.includes('@ant-design/icons')) return 'antd';
          return undefined;
        },
      },
    },
  },
});
