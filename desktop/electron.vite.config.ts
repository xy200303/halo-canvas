import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, resolve } from 'node:path';
import tailwindcss from '@tailwindcss/postcss';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'electron-vite';
import { parseChangelog } from './vendor/infinite-canvas/packages/workbench/src/lib/release';

const vendorRoot = resolve(import.meta.dirname, 'vendor/infinite-canvas');
const workbenchDir = resolve(vendorRoot, 'packages/workbench');
const localVersion = readFileSync(resolve(vendorRoot, 'VERSION'), 'utf8').trim() || '1.0.0';
const localChangelog = readFileSync(resolve(vendorRoot, 'CHANGELOG.md'), 'utf8');

/**
 * Skip redundant whole-chunk esbuild renderChunk pass (aligned with agent-anchor)
 * to avoid Windows %TEMP%/esbuild-* lock contention on large chunks.
 */
function skipChunkEsbuildTranspile() {
  return {
    name: 'skip-chunk-esbuild-transpile',
    enforce: 'pre' as const,
    renderChunk(_code: string, _chunk: unknown, opts: object) {
      (opts as Record<string, unknown>).__vite_skip_esbuild__ = true;
      return null;
    },
  };
}

export default defineConfig({
  main: {
    plugins: [skipChunkEsbuildTranspile()],
    build: {
      externalizeDeps: {
        exclude: [
          '@infinite-canvas/server',
          '@infinite-canvas/shared',
          '@infinite-canvas/model-runtime',
        ],
      },
      rollupOptions: {
        input: {
          index: resolve(import.meta.dirname, 'src/main/index.ts'),
        },
        external: [
          'node:sqlite',
          'fs-native-extensions',
          'express',
          'ws',
          '@modelcontextprotocol/sdk',
          /^@modelcontextprotocol\/sdk(\/|$)/,
          'winston',
          'axios',
          'npm-package-arg',
          'modern-tar',
        ],
      },
    },
  },
  preload: {
    plugins: [skipChunkEsbuildTranspile()],
    build: {
      rollupOptions: {
        input: {
          index: resolve(import.meta.dirname, 'src/preload/index.ts'),
        },
      },
    },
  },
  renderer: {
    root: resolve(import.meta.dirname, 'src/renderer'),
    publicDir: resolve(workbenchDir, 'public'),
    css: {
      postcss: {
        plugins: [tailwindcss()],
      },
    },
    resolve: {
      dedupe: ['react', 'react-dom'],
      alias: {
        '@': resolve(import.meta.dirname, 'src/renderer/src'),
        '@workbench': resolve(workbenchDir, 'src'),
        'radix-ui': dirname(createRequire(import.meta.url).resolve('radix-ui/package.json')),
      },
    },
    define: {
      __APP_VERSION__: JSON.stringify(localVersion),
      __APP_RELEASES__: JSON.stringify(parseChangelog(localChangelog)),
    },
    plugins: [skipChunkEsbuildTranspile(), react()],
    server: {
      port: 5173,
      proxy: {
        '/api': 'http://127.0.0.1:19527',
        '/mcp': 'http://127.0.0.1:19527',
        '/canvas': 'http://127.0.0.1:19527',
        '/health': 'http://127.0.0.1:19527',
        '/config': 'http://127.0.0.1:19527',
        '/events': {
          target: 'ws://127.0.0.1:19527',
          ws: true,
        },
      },
    },
    build: {
      rollupOptions: {
        output: {
          manualChunks(id) {
            if (!id.includes('node_modules')) return undefined;
            if (id.includes('shiki') || id.includes('@shikijs')) return 'shiki';
            if (id.includes('streamdown') || id.includes('marked')) return 'markdown';
            return undefined;
          },
        },
      },
    },
  },
});
