import { useEffect } from 'react';
import { Clapperboard, Crown, Globe, Maximize } from 'lucide-react';
import { applicationActions, callScripts, pages } from '@infinite-canvas/plugin-sdk/builtin';
import { builtinPlugin } from '@workbench/lib/plugins/registry';
import { haloT, type HaloLocale } from '../../../shared/i18n';
import { registerHaloAgentTools } from '../studio/haloAgentTools';
import { HALO_MODEL_PRESETS } from '../studio/haloModelPresets';
import { HaloStudioPage } from '../studio/HaloStudioPage';
import { useHaloCommercialStore } from './useHaloCommercialStore';

declare global {
  interface Window {
    halo?: {
      toggleFullscreen: () => Promise<{ isFullScreen: boolean }>;
    };
  }
}

function planLabel(locale: HaloLocale, code: string): string {
  switch (code) {
    case 'trial_26h':
      return haloT(locale, 'status.trialTier');
    case 'monthly':
      return haloT(locale, 'status.monthlyTier');
    case 'quarterly':
      return haloT(locale, 'status.quarterlyTier');
    case 'yearly':
      return haloT(locale, 'status.yearlyTier');
    case 'lifetime':
      return haloT(locale, 'status.lifetimeTier');
    default:
      return haloT(locale, 'status.freeTier');
  }
}

function HaloTopbarStatusCapsule() {
  const hydrated = useHaloCommercialStore((s) => s.hydrated);
  const hydrate = useHaloCommercialStore((s) => s.hydrate);
  const locale = useHaloCommercialStore((s) => s.locale);
  const planCode = useHaloCommercialStore((s) => s.planCode);
  const grantAvailable = useHaloCommercialStore((s) => s.grantAvailable);
  const topupAvailable = useHaloCommercialStore((s) => s.topupAvailable);
  const setModalOpen = useHaloCommercialStore((s) => s.setModalOpen);
  const toggleLocale = useHaloCommercialStore((s) => s.toggleLocale);

  useEffect(() => {
    if (!hydrated) void hydrate();
  }, [hydrated, hydrate]);

  const handleFullscreen = () => {
    if (window.halo?.toggleFullscreen) {
      void window.halo.toggleFullscreen();
      return;
    }
    if (document.fullscreenElement) {
      void document.exitFullscreen().catch(() => {});
    } else {
      void document.documentElement.requestFullscreen().catch(() => {});
    }
  };

  return (
    <div className="inline-flex items-center gap-1">
      <button
        type="button"
        onClick={() => setModalOpen(true)}
        className="inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-md border border-amber-500/30 bg-amber-500/10 px-2 text-xs font-medium text-amber-500 transition hover:bg-amber-500/20"
        title={haloT(locale, 'modal.title')}
      >
        <Crown className="size-3.5" />
        <span>{planLabel(locale, planCode)}</span>
        <span className="tabular-nums">⚡{grantAvailable + topupAvailable}</span>
      </button>
      <button
        type="button"
        onClick={() => void toggleLocale()}
        className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md px-1.5 text-xs text-muted-foreground transition hover:bg-foreground/10 hover:text-foreground"
      >
        <Globe className="size-3.5" />
        <span>{haloT(locale, 'status.switchLang')}</span>
      </button>
      <button
        type="button"
        onClick={handleFullscreen}
        className="inline-flex size-7 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition hover:bg-foreground/10 hover:text-foreground"
        title={haloT(locale, 'status.fullscreen')}
      >
        <Maximize className="size-3.5" />
      </button>
    </div>
  );
}

let contributed = false;

/**
 * Registers HaloCanvas membership/credits/i18n/fullscreen capsule into `infinite-canvas`
 * strictly through `@infinite-canvas/plugin-sdk`'s official `applicationActions` extension point,
 * keeping `vendor/infinite-canvas/` 100% unmodified.
 */
export function registerHaloCommercialExtension(): void {
  if (contributed) return;
  contributed = true;

  // 1. Topbar membership, dual-bucket credits, language & fullscreen status capsule
  builtinPlugin.extensions.contribute(applicationActions, {
    id: 'halo:commercial-extension',
    value: {
      transform: ({ target, items }) => {
        if (target.region !== 'status') return [...items];
        return [
          {
            id: 'halo:status-capsule',
            type: 'content' as const,
            title: 'HaloCanvas Membership & Credits',
            content: <HaloTopbarStatusCapsule />,
          },
          ...items,
        ];
      },
    },
  });

  // 2. Left sidebar MuseCanvas Studio Workbench page (Replica / Voice Clone / Spiral Pool / Publisher)
  builtinPlugin.extensions.contribute(pages, {
    id: 'halo-studio',
    value: {
      id: 'halo-studio',
      title: '工坊',
      icon: <Clapperboard className="size-4" />,
      navigation: true,
      Content: HaloStudioPage,
    },
  });

  // 3. 16 built-in one-click BYOK & Pool call-script presets (Muse / Doubao / Seedance / Kling / Vidu / Flux / Qwen3-TTS...)
  for (const preset of HALO_MODEL_PRESETS) {
    builtinPlugin.extensions.contribute(callScripts, {
      id: preset.id,
      value: preset.script,
    });
  }

  // 4. Full MuseCanvas workflow MCP & Canvas Agent tools
  registerHaloAgentTools();
}
