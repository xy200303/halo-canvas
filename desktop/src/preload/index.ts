import { contextBridge, ipcRenderer } from 'electron';
import { IPC_CHANNELS } from '../shared/ipc-channels';

export interface HaloWindowState {
  isFullScreen: boolean;
  isMaximized: boolean;
}

const haloApi = {
  minimizeWindow: (): Promise<void> =>
    ipcRenderer.invoke(IPC_CHANNELS.WINDOW_MINIMIZE),
  toggleMaximizeWindow: (): Promise<HaloWindowState> =>
    ipcRenderer.invoke(IPC_CHANNELS.WINDOW_TOGGLE_MAXIMIZE),
  closeWindow: (): Promise<void> =>
    ipcRenderer.invoke(IPC_CHANNELS.WINDOW_CLOSE),
  toggleFullscreen: (): Promise<{ isFullScreen: boolean }> =>
    ipcRenderer.invoke(IPC_CHANNELS.WINDOW_TOGGLE_FULLSCREEN),
  getWindowState: (): Promise<HaloWindowState> =>
    ipcRenderer.invoke(IPC_CHANNELS.WINDOW_GET_STATE),
  onWindowStateChange: (listener: (state: HaloWindowState) => void): (() => void) => {
    const handler = (_event: unknown, state: HaloWindowState) => listener(state);
    ipcRenderer.on(IPC_CHANNELS.WINDOW_STATE_CHANGED, handler);
    return () => {
      ipcRenderer.removeListener(IPC_CHANNELS.WINDOW_STATE_CHANGED, handler);
    };
  },
  getRuntimeInfo: (): Promise<{
    gatewayUrl: string;
    mcpUrl: string;
    deviceFingerprint: string;
    isFullScreen: boolean;
  }> => ipcRenderer.invoke(IPC_CHANNELS.RUNTIME_GET_INFO),
};

contextBridge.exposeInMainWorld('halo', haloApi);

export type HaloWindowApi = typeof haloApi;
