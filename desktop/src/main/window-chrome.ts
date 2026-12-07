import type { BrowserWindowConstructorOptions } from 'electron';

export function buildWindowChromeOptions(preloadPath: string, defaultFullscreen = true): BrowserWindowConstructorOptions {
  return {
    title: '哈喽画布 · HaloCanvas',
    width: 1440,
    height: 900,
    minWidth: 1080,
    minHeight: 700,
    fullscreen: defaultFullscreen,
    autoHideMenuBar: true,
    show: false,
    backgroundColor: '#0B0D12',
    webPreferences: {
      preload: preloadPath,
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false,
      webSecurity: true,
    },
  };
}
