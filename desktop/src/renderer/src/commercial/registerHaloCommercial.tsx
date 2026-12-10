import { applicationActions, callScripts } from '@infinite-canvas/plugin-sdk/builtin';
import { builtinPlugin } from '@workbench/lib/plugins/registry';
import { registerHaloAgentTools } from '../studio/haloAgentTools';
import { HALO_MODEL_PRESETS } from '../studio/haloModelPresets';
import { HaloCanvasExportAction } from './HaloExportPublishModal';

export interface HaloWindowBridgeState {
  isFullScreen: boolean;
  isMaximized: boolean;
}

declare global {
  interface Window {
    halo?: {
      minimizeWindow?: () => Promise<void>;
      toggleMaximizeWindow?: () => Promise<HaloWindowBridgeState>;
      closeWindow?: () => Promise<void>;
      toggleFullscreen: () => Promise<{ isFullScreen: boolean }>;
      getWindowState?: () => Promise<HaloWindowBridgeState>;
      onWindowStateChange?: (listener: (state: HaloWindowBridgeState) => void) => () => void;
    };
  }
}

let contributed = false;

/**
 * Keeps the top-right bar clean (only Window controls on non-canvas pages),
 * while theme switching lives inside Settings -> Appearance (`Ctrl + ,`).
 */
const HIDDEN_UPSTREAM_ACTION_IDS = new Set([
  'builtin:docs',
  'builtin:version',
  'builtin:github',
  'builtin:theme',
]);

export function registerHaloCommercialExtension(): void {
  if (contributed) return;
  contributed = true;

  // 1. Prune external doc/github links; inject FFmpeg Compose & Publish Kit into Canvas Topbar
  builtinPlugin.extensions.contribute(applicationActions, {
    id: 'builtin:halo-commercial-extension',
    value: {
      transform: ({ target, items }) => {
        if (target.region !== 'status') return [...items];
        const filtered = items.filter((item) => !HIDDEN_UPSTREAM_ACTION_IDS.has(item.id));
        if (target.variant === 'canvas' && target.canvasScope) {
          const agentIdx = filtered.findIndex((item) => item.id === 'builtin:agent');
          const exportAction = {
            id: 'builtin:halo-export-publish',
            type: 'content' as const,
            title: '合成与宣发',
            content: <HaloCanvasExportAction />,
          };
          if (agentIdx >= 0) {
            const copy = [...filtered];
            copy.splice(agentIdx, 0, exportAction);
            return copy;
          }
          return [...filtered, exportAction];
        }
        return filtered;
      },
    },
  });

  // 2. 16 built-in one-click BYOK & Pool call-script presets (Muse / Doubao / Seedance / Kling / Vidu / Flux / Qwen3-TTS...)
  for (const preset of HALO_MODEL_PRESETS) {
    builtinPlugin.extensions.contribute(callScripts, {
      id: preset.id,
      value: preset.script,
    });
  }

  // 3. Full MuseCanvas workflow MCP & Canvas Agent tools
  registerHaloAgentTools();
}
