import { Share2 } from 'lucide-react';
import { applicationActions, menus, themes } from '@infinite-canvas/plugin-sdk/builtin';
import { builtinPlugin } from '@workbench/lib/plugins/registry';
import { registerHaloAgentTools } from '../studio/haloAgentTools';
import { buildHaloPluginAppearances } from '../theme/shiseTheme';
import { HaloCanvasExportAction, openHaloExportShareModal } from './HaloExportPublishModal';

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

const HIDDEN_UPSTREAM_ACTION_IDS = new Set([
  'builtin:docs',
  'builtin:version',
  'builtin:github',
  'builtin:theme',
]);

export function registerHaloCommercialExtension(): void {
  if (contributed) return;
  contributed = true;

  // 1. Register LeiBox Paper & Ink + Oriental accent presets via official `themes` extension point
  for (const entry of buildHaloPluginAppearances()) {
    builtinPlugin.extensions.contribute(themes, {
      id: entry.id,
      value: entry.value,
    });
  }

  // 2. Prune external doc/github links; inject unified Export & Share action into Canvas Topbar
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
            title: '导出与分享',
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

  // 3. Inject "分享到社区…" into native top-left Canvas Project Menu (☰)
  builtinPlugin.extensions.contribute(menus, {
    id: 'builtin:halo-canvas-share-menu',
    value: {
      id: 'builtin:halo-canvas-share-menu',
      locations: ['canvas.projectMenu'],
      transform: ({ canvas, target, items }) => {
        if (target.location !== 'canvas.projectMenu') return items;
        const next = [...items];
        const idx = next.findIndex((item) => item.id === 'builtin:export');
        const shareEntry = {
          id: 'builtin:halo-share-community',
          type: 'action' as const,
          title: '分享到社区…',
          icon: <Share2 />,
          run: () => {
            openHaloExportShareModal(canvas.projectId, 'community');
          },
        };
        if (idx >= 0) {
          next.splice(idx, 0, shareEntry);
        } else {
          next.push(shareEntry);
        }
        return next;
      },
    },
  });

  // 4. Full HaloCanvas workflow MCP & Canvas Agent tools
  registerHaloAgentTools();
}
