import { copyFileSync, existsSync, readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { homedir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import tailwindcss from '@tailwindcss/postcss';
import react from '@vitejs/plugin-react';
import { defineConfig, loadEnv } from 'electron-vite';
import { parseChangelog } from './vendor/infinite-canvas/packages/workbench/src/lib/release';

const vendorRoot = resolve(import.meta.dirname, 'vendor/infinite-canvas');
const workbenchDir = resolve(vendorRoot, 'packages/workbench');
const localVersion = readFileSync(resolve(vendorRoot, 'VERSION'), 'utf8').trim() || 'v0.1.0';
const localChangelog = readFileSync(resolve(vendorRoot, 'CHANGELOG.md'), 'utf8');

const req = createRequire(import.meta.url);
const routerDomDir = dirname(req.resolve('react-router-dom/package.json'));
const radixUiDir = dirname(req.resolve('radix-ui/package.json'));

/**
 * Skip redundant whole-chunk esbuild renderChunk pass (aligned with agent-anchor)
 * to avoid Windows %TEMP%/esbuild-* lock contention on large chunks.
 */
function syncResourcesBrandLogo() {
  const srcLogo = resolve(import.meta.dirname, 'resources/logo.svg');
  const pubLogo = resolve(workbenchDir, 'public/logo.svg');
  const syncOnce = () => {
    if (existsSync(srcLogo)) {
      copyFileSync(srcLogo, pubLogo);
    }
  };
  return {
    name: 'sync-resources-brand-logo',
    buildStart() {
      syncOnce();
    },
    configureServer() {
      syncOnce();
    },
  };
}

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

function relaxCspForViteDev() {
  return {
    name: 'relax-csp-for-vite-dev',
    apply: 'serve' as const,
    transformIndexHtml(html: string) {
      return html.replace(
        "script-src 'self' blob: 'wasm-unsafe-eval';",
        "script-src 'self' 'unsafe-inline' blob: 'wasm-unsafe-eval';",
      );
    },
  };
}

function resolveRuntimeLocalToken(): string {
  const fromEnv = process.env.HALO_LOCAL_TOKEN?.trim();
  if (fromEnv) return fromEnv;
  const candidates = [
    process.env.HALO_HOME?.trim() ? join(process.env.HALO_HOME.trim(), 'runtime.json') : '',
    join(homedir(), '.halocanvas', 'runtime.json'),
    join(process.cwd(), '.halocanvas', 'runtime.json'),
  ].filter(Boolean);
  for (const file of candidates) {
    try {
      if (!existsSync(file)) continue;
      const parsed = JSON.parse(readFileSync(file, 'utf8')) as { token?: string };
      if (typeof parsed.token === 'string' && parsed.token.trim()) {
        return parsed.token.trim();
      }
    } catch {
      // Ignore unreadable runtime.json during dev startup
    }
  }
  return '';
}

function createGatewayProxy(gatewayPort: string, ws = false) {
  const gatewayUrl = `http://127.0.0.1:${gatewayPort}`;
  const gatewayHost = `127.0.0.1:${gatewayPort}`;
  return {
    target: gatewayUrl,
    ws,
    configure(proxy: {
      on(
        event: string,
        listener: (
          proxyReq: { setHeader(name: string, value: string): void; getHeader(name: string): unknown },
          req?: { headers?: Record<string, string | string[] | undefined> },
        ) => void,
      ): void;
    }) {
      const rewriteHeaders = (
        proxyReq: { setHeader(name: string, value: string): void; getHeader(name: string): unknown },
        req?: { headers?: Record<string, string | string[] | undefined> },
      ) => {
        proxyReq.setHeader('host', gatewayHost);
        const secFetchSite = String(req?.headers?.['sec-fetch-site'] ?? '').toLowerCase();
        if (secFetchSite !== 'cross-site') {
          if (proxyReq.getHeader('origin')) {
            proxyReq.setHeader('origin', gatewayUrl);
          }
          if (!proxyReq.getHeader('x-halo-local-token')) {
            const tok = resolveRuntimeLocalToken();
            if (tok) proxyReq.setHeader('x-halo-local-token', tok);
          }
        }
      };
      proxy.on('proxyReq', rewriteHeaders);
      if (ws) {
        proxy.on('proxyReqWs', rewriteHeaders);
      }
    },
  };
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, import.meta.dirname, '');
  const resolvedCloudApiBase =
    env.HALO_CLOUD_API_BASE || env.CLOUD_API_BASE || 'https://halo.etvec.cn';
  const gatewayPort = String(Number(env.GATEWAY_PORT || process.env.GATEWAY_PORT || '19527') || 19527);

  return {
  main: {
    define: {
      __HALO_CLOUD_API_BASE__: JSON.stringify(resolvedCloudApiBase),
    },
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
        output: {
          format: 'cjs',
          entryFileNames: '[name].cjs',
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
      dedupe: ['react', 'react-dom', 'react-router', 'react-router-dom', 'zustand', 'sonner'],
      alias: {
        '@': resolve(import.meta.dirname, 'src/renderer/src'),
        '@workbench': resolve(workbenchDir, 'src'),
        'radix-ui': radixUiDir,
        'react-router-dom': resolve(routerDomDir, 'dist/index.mjs'),
      },
    },
    define: {
      __APP_VERSION__: JSON.stringify(localVersion),
      __APP_RELEASES__: JSON.stringify(parseChangelog(localChangelog)),
    },
    plugins: [syncResourcesBrandLogo(), relaxCspForViteDev(), skipChunkEsbuildTranspile(), react()],
    server: {
      port: 5173,
      proxy: {
        '/api': createGatewayProxy(gatewayPort, true),
        '/mcp': createGatewayProxy(gatewayPort, false),
        '/canvas': createGatewayProxy(gatewayPort, false),
        '/health': createGatewayProxy(gatewayPort, false),
        '/config': createGatewayProxy(gatewayPort, false),
        '/events': createGatewayProxy(gatewayPort, true),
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
  };
});
