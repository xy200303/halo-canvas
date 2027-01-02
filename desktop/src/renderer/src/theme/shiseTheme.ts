import { bestTextOn, contrastRatio, generateTheme, tokensToCss } from 'shise-engine';
import { create } from 'zustand';
import {
  HALO_COLOR_PRESETS,
  HALO_DEFAULT_PALETTE,
  HALO_PALETTE_STORAGE_KEY,
  type HaloPaletteId,
  type HaloPalettePreset,
} from '../../../shared/themePresets';

export {
  HALO_COLOR_PRESETS,
  HALO_DEFAULT_PALETTE,
  HALO_PALETTE_STORAGE_KEY,
  type HaloPaletteId,
  type HaloPalettePreset,
};

const NEUTRAL_FAMILIES = ['stone', 'neutral', 'zinc', 'gray', 'slate'] as const;
const TAILWIND_SHADE_STEPS = [50, 100, 200, 300, 400, 500, 600, 700, 800, 900, 950] as const;
const PURE_ACHROMATIC_RAMP = [
  '#f9f9f9',
  '#f2f2f2',
  '#e6e6e6',
  '#d4d4d4',
  '#a3a3a3',
  '#737373',
  '#525252',
  '#383838',
  '#242424',
  '#171717',
  '#111111',
] as const;

export function resolveHaloPalette(id: string | null | undefined): HaloPalettePreset {
  return HALO_COLOR_PRESETS.find((item) => item.id === id) ?? HALO_DEFAULT_PALETTE;
}

function readInitialPalette(): HaloPalettePreset {
  if (typeof window === 'undefined') return HALO_DEFAULT_PALETTE;
  try {
    return resolveHaloPalette(window.localStorage.getItem(HALO_PALETTE_STORAGE_KEY));
  } catch {
    return HALO_DEFAULT_PALETTE;
  }
}

export const useHaloPaletteStore = create<{
  palette: HaloPalettePreset;
  selectPalette: (id: string) => void;
}>((set) => ({
  palette: readInitialPalette(),
  selectPalette(id) {
    const next = resolveHaloPalette(id);
    set({ palette: next });
    try {
      window.localStorage.setItem(HALO_PALETTE_STORAGE_KEY, next.id);
    } catch {
      // ignore storage quota restrictions
    }
    if (typeof window !== 'undefined') {
      window.dispatchEvent(new CustomEvent('halocanvas:palette-changed', { detail: next.id }));
    }
  },
}));

if (typeof window !== 'undefined') {
  window.addEventListener('storage', (event) => {
    if (
      event.storageArea === window.localStorage &&
      (event.key === HALO_PALETTE_STORAGE_KEY || event.key === null)
    ) {
      useHaloPaletteStore.setState({ palette: resolveHaloPalette(event.newValue) });
    }
  });
  window.addEventListener('halocanvas:palette-select', (event) => {
    const targetId = (event as CustomEvent<string>).detail;
    if (targetId) {
      useHaloPaletteStore.getState().selectPalette(targetId);
    }
  });
}

function isPureInkSeed(seed: string): boolean {
  const normalized = seed.trim().toLowerCase();
  return normalized === '#1a1a1a' || normalized === '#111111' || normalized === '#000000';
}

export function resolvePaperInkPrimary(seed: string, mode: 'light' | 'dark'): {
  primary: string;
  primaryForeground: string;
  fieldFocus: string;
} {
  const dark = mode === 'dark';
  if (isPureInkSeed(seed)) {
    return dark
      ? { primary: '#f4f4f4', primaryForeground: '#111111', fieldFocus: '#f4f4f4' }
      : { primary: '#1a1a1a', primaryForeground: '#ffffff', fieldFocus: '#1a1a1a' };
  }

  const theme = generateTheme(seed);
  const t = theme.tokens[mode];
  const steps = dark ? theme.darkColors : theme.colors;
  const surfaces = dark ? ['#111111', '#171717', '#222222'] : ['#f9f9f9', '#ffffff', '#eeeeee'];
  const start = Math.max(0, steps.indexOf(t['--td-text-color-brand']));
  const primary =
    steps
      .slice(start)
      .find((color) => surfaces.every((surface) => contrastRatio(color, surface) >= 4.5)) ??
    steps.find((color) => surfaces.every((surface) => contrastRatio(color, surface) >= 4.5)) ??
    steps[steps.length - 1];

  const fieldFocus =
    steps.find((color) => surfaces.every((surface) => contrastRatio(color, surface) >= 3)) ??
    primary;

  const rawTextOnPrimary = bestTextOn(primary);
  const primaryForeground =
    rawTextOnPrimary === '#000000' ? (dark ? '#111111' : '#1a1a1a') : '#ffffff';

  return { primary, primaryForeground, fieldFocus };
}

function buildPaperInkTokenMap(seed: string) {
  const pureInk = isPureInkSeed(seed);
  const neutralRampVars: Record<string, string> = {};
  for (const family of NEUTRAL_FAMILIES) {
    TAILWIND_SHADE_STEPS.forEach((step, idx) => {
      neutralRampVars[`--color-${family}-${step}`] = PURE_ACHROMATIC_RAMP[idx];
    });
  }

  function mapMode(mode: 'light' | 'dark'): Record<string, string> {
    const dark = mode === 'dark';
    const paper = dark ? '#111111' : '#f9f9f9';
    const card = dark ? '#171717' : '#ffffff';
    const popover = dark ? '#1c1c1c' : '#ffffff';
    const tile = dark ? '#222222' : '#eeeeee';
    const tileHover = dark ? '#2b2b2b' : '#e5e5e5';
    const ink = dark ? '#f4f4f4' : '#1a1a1a';
    const inkMuted = dark ? '#a3a3a3' : '#666666';
    const siteLine = dark ? 'rgb(255 255 255 / 0.09)' : 'rgb(26 26 26 / 0.08)';
    const controlBorder = dark ? 'rgb(255 255 255 / 0.12)' : 'rgb(26 26 26 / 0.11)';

    const { primary, primaryForeground, fieldFocus } = resolvePaperInkPrimary(seed, mode);
    const selection = pureInk
      ? dark
        ? '#2a2a2a'
        : '#e4e4e4'
      : `color-mix(in srgb, ${primary} ${dark ? '18%' : '12%'}, ${tile})`;

    const success = dark ? '#34d399' : '#147a44';
    const warning = dark ? '#fbbf24' : '#b45309';
    const destructive = dark ? '#f87171' : '#c81e32';

    return {
      ...(dark ? {} : neutralRampVars),
      '--paper': paper,
      '--ink': ink,
      '--ink-muted': inkMuted,
      '--tile': tile,
      '--tile-hover': tileHover,
      '--site-line': siteLine,
      '--canvas': paper,
      '--shade': dark ? '#000000' : '#1a1a1a',
      '--background': card,
      '--card': card,
      '--card-foreground': ink,
      '--popover': popover,
      '--popover-foreground': ink,
      '--foreground': ink,
      '--secondary': tile,
      '--secondary-foreground': ink,
      '--muted': tile,
      '--muted-foreground': inkMuted,
      '--border': siteLine,
      '--control-border': controlBorder,
      '--input': tile,
      '--button-edge': 'transparent',
      '--button-edge-hover': 'transparent',
      '--primary': primary,
      '--primary-foreground': primaryForeground,
      '--accent': tile,
      '--accent-foreground': ink,
      '--selection': selection,
      '--ring': primary,
      '--field-focus': fieldFocus,
      '--success': success,
      '--warning': warning,
      '--destructive': destructive,
      '--table-heading': tile,
      '--row-hover': tile,
      '--overlay': dark ? 'rgb(0 0 0 / 0.62)' : 'rgb(17 17 17 / 0.34)',
      '--qr-surface': '#ffffff',
      '--qr-foreground': '#1a1a1a',
      '--qr-muted': '#666666',
      '--window-close-hover': '#e81123',
      '--window-close-fg': '#ffffff',
      '--sidebar': paper,
      '--sidebar-foreground': ink,
      '--sidebar-muted': inkMuted,
      '--sidebar-primary': primary,
      '--sidebar-primary-foreground': primaryForeground,
      '--sidebar-accent': tile,
      '--sidebar-accent-foreground': ink,
      '--sidebar-border': 'transparent',
      '--sidebar-ring': primary,
      '--workbench-elevated-panel': popover,
      '--workbench-elevated-text': ink,
      '--workbench-button-hover': `color-mix(in srgb, ${primary} 86%, ${card})`,
      '--workbench-button-focus': primary,
      '--workbench-button-disabled-border': 'transparent',
      '--workbench-message-success': success,
      '--workbench-message-error': destructive,
      '--canvas-canvas-background': paper,
      '--canvas-canvas-dot': `color-mix(in srgb, ${ink} 14%, transparent)`,
      '--canvas-canvas-line': `color-mix(in srgb, ${ink} 7%, transparent)`,
      '--canvas-canvas-selectionStroke': primary,
      '--canvas-canvas-selectionFill': `color-mix(in srgb, ${primary} 10%, transparent)`,
      '--canvas-node-label': inkMuted,
      '--canvas-node-fill': tile,
      '--canvas-node-panel': card,
      '--canvas-node-stroke': siteLine,
      '--canvas-node-activeStroke': primary,
      '--canvas-node-placeholder': inkMuted,
      '--canvas-node-text': ink,
      '--canvas-node-muted': inkMuted,
      '--canvas-node-faint': `color-mix(in srgb, ${inkMuted} 72%, transparent)`,
      '--canvas-toolbar-panel': `color-mix(in srgb, ${card} 92%, transparent)`,
      '--canvas-toolbar-border': siteLine,
      '--canvas-toolbar-item': inkMuted,
      '--canvas-toolbar-itemHover': tile,
      '--canvas-toolbar-activeBg': selection,
      '--canvas-toolbar-activeText': pureInk ? ink : primary,
    };
  }

  return {
    light: mapMode('light'),
    dark: mapMode('dark'),
  };
}

export function buildHaloPluginAppearances() {
  return HALO_COLOR_PRESETS.flatMap((preset) => {
    return (['light', 'dark'] as const).map((mode) => {
      const dark = mode === 'dark';
      const { primary, primaryForeground } = resolvePaperInkPrimary(preset.sample, mode);
      const background = dark ? '#111111' : '#f9f9f9';
      const panel = dark ? '#171717' : '#ffffff';
      const surface = dark ? '#222222' : '#eeeeee';
      const text = dark ? '#f4f4f4' : '#1a1a1a';
      const muted = dark ? '#a3a3a3' : '#666666';
      const border = dark ? '#2a2a2a' : '#e6e6e6';
      const id = `builtin:halo-${preset.id}-${mode}`;
      return {
        id,
        paletteId: preset.id,
        value: {
          id,
          name: `${preset.zhName} · ${dark ? '暗色' : '浅色'}`,
          description: preset.description,
          mode,
          background,
          panel,
          surface,
          text,
          muted,
          border,
          accent: primary,
          accentText: primaryForeground,
          canvasTheme: {
            canvas: {
              background,
              dot: dark ? 'rgb(244 244 244 / 0.14)' : 'rgb(26 26 26 / 0.14)',
              line: dark ? 'rgb(244 244 244 / 0.07)' : 'rgb(26 26 26 / 0.07)',
              selectionStroke: primary,
              selectionFill: `color-mix(in srgb, ${primary} 10%, transparent)`,
            },
            node: {
              label: muted,
              fill: surface,
              panel,
              stroke: dark ? 'rgb(255 255 255 / 0.09)' : 'rgb(26 26 26 / 0.08)',
              activeStroke: primary,
              placeholder: muted,
              text,
              muted,
              faint: muted,
            },
            toolbar: {
              panel,
              border: dark ? 'rgb(255 255 255 / 0.09)' : 'rgb(26 26 26 / 0.08)',
              item: muted,
              itemHover: surface,
              activeBg: surface,
              activeText: text,
            },
          },
        },
      };
    });
  });
}

export function buildHaloShiseCss(seed: string = HALO_DEFAULT_PALETTE.sample): string {
  let mapped: ReturnType<typeof buildPaperInkTokenMap>;
  try {
    mapped = buildPaperInkTokenMap(seed);
  } catch {
    mapped = buildPaperInkTokenMap(HALO_DEFAULT_PALETTE.sample);
  }
  return (
    tokensToCss(mapped.light, ':root') +
    tokensToCss(mapped.dark, ':root.dark, :root[data-theme="dark"]')
  );
}
