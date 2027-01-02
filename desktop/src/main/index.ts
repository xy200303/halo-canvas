import { randomBytes } from 'node:crypto';
import { chmodSync, cpSync, existsSync, mkdirSync, rmSync, unlinkSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { app, BrowserWindow, dialog, session, shell } from 'electron';
import { readChannels, startLocalServer, type LocalWeb } from '@infinite-canvas/server';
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
let shuttingDown = false;
const localAuthToken = process.env.HALO_LOCAL_TOKEN?.trim() || randomBytes(32).toString('hex');
process.env.HALO_LOCAL_TOKEN = localAuthToken;

function resolvePreloadPath(): string {
  for (const name of ['index.cjs', 'index.js', 'index.mjs']) {
    const candidate = join(import.meta.dirname, '../preload', name);
    if (existsSync(candidate)) return candidate;
  }
  return join(import.meta.dirname, '../preload/index.cjs');
}

function resolveAppIconPath(): string | undefined {
  const fileName = process.platform === 'win32' ? 'icon.ico' : 'icon.png';
  const candidates = [
    join(import.meta.dirname, '../../resources', fileName),
    join(process.cwd(), 'resources', fileName),
  ];
  for (const p of candidates) {
    if (existsSync(p)) return p;
  }
  return undefined;
}

function isDirectoryWritable(dirPath: string): boolean {
  try {
    mkdirSync(dirPath, { recursive: true });
    const probeFile = join(dirPath, `.write_probe_${process.pid}`);
    writeFileSync(probeFile, 'ok', 'utf8');
    unlinkSync(probeFile);
    return true;
  } catch {
    return false;
  }
}

function resolveWritableHaloHome(): string {
  const preferred = process.env.HALO_HOME?.trim() || join(homedir(), '.halocanvas');
  if (isDirectoryWritable(join(preferred, 'workspace'))) {
    return preferred;
  }
  const localFallback = join(process.cwd(), '.halocanvas');
  const localWorkspace = join(localFallback, 'workspace');
  const firstSeed = !existsSync(join(localWorkspace, 'halocanvas.sqlite'));
  mkdirSync(localWorkspace, { recursive: true });
  if (firstSeed && existsSync(join(preferred, 'workspace'))) {
    try {
      cpSync(join(preferred, 'workspace'), localWorkspace, { recursive: true, force: false });
      rmSync(join(localWorkspace, '.canvas.lock'), { force: true });
    } catch {
      // Best-effort seed from read-only ~/.halocanvas/workspace
    }
  }
  return localFallback;
}

function writeHaloRuntimeFile(haloHome: string, gatewayUrl: string, token: string): void {
  mkdirSync(haloHome, { recursive: true, mode: 0o700 });
  const parsedPort = Number(new URL(gatewayUrl).port) || DEFAULT_PORT;
  const runtimePath = join(haloHome, 'runtime.json');
  writeFileSync(
    runtimePath,
    JSON.stringify({ url: gatewayUrl, port: parsedPort, token }, null, 2),
    { encoding: 'utf8', mode: 0o600 },
  );
  try {
    chmodSync(runtimePath, 0o600);
  } catch {
    // Ignore chmod failure on platforms without POSIX permissions
  }
}

function registerLocalGatewayTokenInterceptor(gatewayUrl: string, token: string, devRendererUrl?: string): void {
  const parsedPort = Number(new URL(gatewayUrl).port) || DEFAULT_PORT;
  const urls = [
    `http://127.0.0.1:${parsedPort}/*`,
    `http://localhost:${parsedPort}/*`,
    `ws://127.0.0.1:${parsedPort}/*`,
    `ws://localhost:${parsedPort}/*`,
  ];
  if (devRendererUrl && URL.canParse(devRendererUrl)) {
    const devParsed = new URL(devRendererUrl);
    urls.push(`${devParsed.origin}/*`, `ws://${devParsed.host}/*`);
  }
  session.defaultSession.webRequest.onBeforeSendHeaders({ urls }, (details, callback) => {
    details.requestHeaders['X-Halo-Local-Token'] = token;
    callback({ requestHeaders: details.requestHeaders });
  });
}

async function shutdownResources(): Promise<void> {
  if (shuttingDown) return;
  shuttingDown = true;
  const stopServer = closeServer;
  closeServer = null;
  const store = sqliteStore;
  sqliteStore = null;
  try {
    await stopServer?.();
  } catch {
    // Ignore server shutdown error on exit
  } finally {
    try {
      store?.close();
    } catch {
      // Ignore already-closed SQLite store
    }
  }
}

async function startGatewayWithPortFallback(options: {
  dataDirectory: string;
  preferredPort: number;
  web: LocalWeb;
  storeRef: SqliteCommercialStore;
  localAuthToken: string;
}) {
  const launch = (port: number) =>
    startLocalServer({
      dataDirectory: options.dataDirectory,
      port,
      localAuthToken: options.localAuthToken,
      web: options.web,
      extendApp: (expressApp, getUrl, storage) => {
        mountHaloCommercial(expressApp, getUrl, options.storeRef);
        mountHaloStudioRoutes(
          expressApp,
          options.dataDirectory,
          getUrl,
          options.storeRef,
          () => readChannels(storage),
        );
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
  const iconPath = resolveAppIconPath();
  const win = new BrowserWindow({
    ...buildWindowChromeOptions(preloadPath, defaultFullscreen),
    ...(iconPath ? { icon: iconPath } : {}),
  });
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
    if (!win.isFullScreen()) {
      win.maximize();
    }
    win.show();
    emitWindowState();
  });

  win.once('closed', () => {
    mainWindow = null;
  });

  void win.loadURL(originUrl);
}

const gotSingleInstanceLock = !app.isPackaged || app.requestSingleInstanceLock();
if (!gotSingleInstanceLock) {
  app.quit();
} else {
  app.on('second-instance', () => {
    if (mainWindow && !mainWindow.isDestroyed()) {
      if (mainWindow.isMinimized()) mainWindow.restore();
      mainWindow.focus();
    }
  });

  void app
    .whenReady()
    .then(async () => {
      const haloHome = resolveWritableHaloHome();
      const dataDirectory = join(haloHome, 'workspace');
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
        localAuthToken,
      });

      serverUrl = service.url;
      closeServer = service.close;
      const parsedPort = Number(new URL(service.url).port) || DEFAULT_PORT;
      try {
        saveConfig({ url: service.url, port: parsedPort, token: localAuthToken });
      } catch {
        // Global ~/.halocanvas may be write-protected in sandboxed environments
      }
      writeHaloRuntimeFile(haloHome, service.url, localAuthToken);
      registerLocalGatewayTokenInterceptor(service.url, localAuthToken, devRendererUrl);

      registerMainIpcHandlers(() => mainWindow, storeRef, () => serverUrl);
      createWindow(devRendererUrl || service.url, storeRef.readState().fullscreenPref);

      app.on('activate', () => {
        if (BrowserWindow.getAllWindows().length === 0) {
          createWindow(devRendererUrl || serverUrl, storeRef.readState().fullscreenPref);
        }
      });
    })
    .catch((error) => {
      dialog.showErrorBox('无法启动哈喽画布', error instanceof Error ? error.message : String(error));
      app.quit();
    });
}

app.on('before-quit', () => {
  void shutdownResources();
});

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') {
    void shutdownResources().finally(() => {
      app.quit();
    });
  }
});
