import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { app, BrowserWindow, dialog, shell } from 'electron';
import { startLocalServer, type LocalWeb } from '@infinite-canvas/server';
import { DEFAULT_PORT, saveConfig } from '@infinite-canvas/server/config';
import { mountHaloCommercial } from './commercial/mountHaloCommercial';
import { SqliteCommercialStore } from './commercial/SqliteCommercialStore';
import { registerMainIpcHandlers } from './ipc';
import { mountHaloStudioRoutes } from './studio/mountHaloStudioRoutes';
import { buildWindowChromeOptions } from './window-chrome';

let mainWindow: BrowserWindow | null = null;
let sqliteStore: SqliteCommercialStore | null = null;
let closeServer: (() => Promise<void>) | null = null;
let serverUrl = `http://127.0.0.1:${DEFAULT_PORT}`;

function resolvePreloadPath(): string {
  for (const name of ['index.cjs', 'index.js', 'index.mjs']) {
    const candidate = join(import.meta.dirname, '../preload', name);
    if (existsSync(candidate)) return candidate;
  }
  return join(import.meta.dirname, '../preload/index.cjs');
}

function writeHaloRuntimeFile(gatewayUrl: string): void {
  const haloHome = join(homedir(), '.halocanvas');
  mkdirSync(haloHome, { recursive: true });
  const parsedPort = Number(new URL(gatewayUrl).port) || DEFAULT_PORT;
  writeFileSync(
    join(haloHome, 'runtime.json'),
    JSON.stringify({ url: gatewayUrl, port: parsedPort }, null, 2),
    'utf8',
  );
}

async function startGatewayWithPortFallback(options: {
  dataDirectory: string;
  preferredPort: number;
  web: LocalWeb;
  storeRef: SqliteCommercialStore;
}) {
  const launch = (port: number) =>
    startLocalServer({
      dataDirectory: options.dataDirectory,
      port,
      web: options.web,
      extendApp: (expressApp, getUrl) => {
        mountHaloCommercial(expressApp, getUrl, options.storeRef);
        mountHaloStudioRoutes(expressApp, options.dataDirectory, getUrl, options.storeRef);
      },
    });

  try {
    return await launch(options.preferredPort);
  } catch (error) {
    if ((error as NodeJS.ErrnoException)?.code === 'EADDRINUSE' && options.preferredPort !== 0) {
      return await launch(0);
    }
    throw error;
  }
}

function createWindow(originUrl: string, defaultFullscreen: boolean): void {
  const preloadPath = resolvePreloadPath();
  const win = new BrowserWindow(buildWindowChromeOptions(preloadPath, defaultFullscreen));
  mainWindow = win;

  win.webContents.on('before-input-event', (event, input) => {
    if (input.type === 'keyDown' && input.key === 'F11') {
      event.preventDefault();
      const next = !win.isFullScreen();
      win.setFullScreen(next);
      sqliteStore?.set('fullscreen_pref', next ? 'true' : 'false');
    }
  });

  const allowedOrigin = new URL(originUrl).origin;
  const isLocal = (targetUrl: string) => URL.canParse(targetUrl) && new URL(targetUrl).origin === allowedOrigin;

  win.webContents.setWindowOpenHandler(({ url }) => {
    if (URL.canParse(url) && ['https:', 'http:'].includes(new URL(url).protocol) && !isLocal(url)) {
      void shell.openExternal(url);
    }
    return { action: 'deny' };
  });

  win.webContents.on('will-navigate', (details) => {
    if (details.isMainFrame && !isLocal(details.url)) {
      details.preventDefault();
    }
  });

  const emitWindowState = () => {
    if (win.isDestroyed()) return;
    win.webContents.send('halo:window:state-changed', {
      isMaximized: win.isMaximized(),
      isFullScreen: win.isFullScreen(),
    });
  };

  win.on('maximize', emitWindowState);
  win.on('unmaximize', emitWindowState);
  win.on('enter-full-screen', emitWindowState);
  win.on('leave-full-screen', emitWindowState);

  win.once('ready-to-show', () => {
    win.maximize();
    win.show();
    emitWindowState();
  });

  win.once('closed', () => {
    mainWindow = null;
  });

  void win.loadURL(originUrl);
}

void app
  .whenReady()
  .then(async () => {
    const dataDirectory = join(homedir(), '.halocanvas', 'workspace');
    sqliteStore = new SqliteCommercialStore(join(dataDirectory, 'halocanvas.sqlite'));
    const storeRef = sqliteStore;

    const devRendererUrl = process.env.ELECTRON_RENDERER_URL;
    const rendererDistDir = join(import.meta.dirname, '../renderer');
    const web: LocalWeb = devRendererUrl
      ? {
          create: async () => ({
            middleware: (_req, _res, next) => next(),
            close: async () => {},
          }),
        }
      : { directory: rendererDistDir };

    const service = await startGatewayWithPortFallback({
      dataDirectory,
      preferredPort: Number(process.env.GATEWAY_PORT || DEFAULT_PORT),
      web,
      storeRef,
    });

    serverUrl = service.url;
    closeServer = service.close;
    saveConfig({ url: service.url });
    writeHaloRuntimeFile(service.url);

    registerMainIpcHandlers(() => mainWindow, storeRef, () => serverUrl);
    createWindow(devRendererUrl || service.url, false);

    app.on('activate', () => {
      if (BrowserWindow.getAllWindows().length === 0) {
        createWindow(devRendererUrl || serverUrl, false);
      }
    });
  })
  .catch((error) => {
    dialog.showErrorBox('无法启动哈喽画布', error instanceof Error ? error.message : String(error));
    app.quit();
  });

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') {
    void (async () => {
      try {
        await closeServer?.();
      } finally {
        sqliteStore?.close();
        app.quit();
      }
    })();
  }
});
