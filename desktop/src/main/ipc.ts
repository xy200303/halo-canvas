import { BrowserWindow, ipcMain } from 'electron';
import { IPC_CHANNELS } from '../shared/ipc-channels';
import { deriveDeviceFingerprint } from './commercial/EntitlementGuard';
import type { SqliteCommercialStore } from './commercial/SqliteCommercialStore';

export function registerMainIpcHandlers(
  getWin: () => BrowserWindow | null,
  sqliteStore: SqliteCommercialStore,
  getServerUrl: () => string,
): void {
  ipcMain.handle(IPC_CHANNELS.WINDOW_TOGGLE_FULLSCREEN, () => {
    const win = getWin();
    if (!win) return { isFullScreen: false };
    const next = !win.isFullScreen();
    win.setFullScreen(next);
    sqliteStore.set('fullscreen_pref', next ? 'true' : 'false');
    return { isFullScreen: next };
  });

  ipcMain.handle(IPC_CHANNELS.WINDOW_GET_STATE, () => {
    const win = getWin();
    return {
      isFullScreen: win?.isFullScreen() ?? true,
      isMaximized: win?.isMaximized() ?? false,
    };
  });

  ipcMain.handle(IPC_CHANNELS.RUNTIME_GET_INFO, () => ({
    gatewayUrl: getServerUrl(),
    mcpUrl: `${getServerUrl()}/mcp`,
    deviceFingerprint: deriveDeviceFingerprint(),
    isFullScreen: getWin()?.isFullScreen() ?? true,
  }));
}
