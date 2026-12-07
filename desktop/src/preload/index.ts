import { contextBridge, ipcRenderer } from 'electron';
import { IPC_CHANNELS } from '../shared/ipc-channels';

const haloApi = {
  toggleFullscreen: (): Promise<{ isFullScreen: boolean }> =>
    ipcRenderer.invoke(IPC_CHANNELS.WINDOW_TOGGLE_FULLSCREEN),
  getWindowState: (): Promise<{ isFullScreen: boolean; isMaximized: boolean }> =>
    ipcRenderer.invoke(IPC_CHANNELS.WINDOW_GET_STATE),
  getRuntimeInfo: (): Promise<{
    gatewayUrl: string;
    mcpUrl: string;
    deviceFingerprint: string;
    isFullScreen: boolean;
  }> => ipcRenderer.invoke(IPC_CHANNELS.RUNTIME_GET_INFO),
};

contextBridge.exposeInMainWorld('halo', haloApi);

export type HaloWindowApi = typeof haloApi;
