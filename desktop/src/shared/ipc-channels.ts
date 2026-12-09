export const IPC_CHANNELS = {
  WINDOW_MINIMIZE: 'halo:window:minimize',
  WINDOW_TOGGLE_MAXIMIZE: 'halo:window:toggle-maximize',
  WINDOW_CLOSE: 'halo:window:close',
  WINDOW_TOGGLE_FULLSCREEN: 'halo:window:toggle-fullscreen',
  WINDOW_GET_STATE: 'halo:window:get-state',
  WINDOW_STATE_CHANGED: 'halo:window:state-changed',
  RUNTIME_GET_INFO: 'halo:runtime:get-info',
} as const;
