import { useEffect, useLayoutEffect } from 'react';
import { useThemeStore } from '@workbench/stores/use-theme-store';
import { buildHaloShiseCss, useHaloPaletteStore } from './shiseTheme';

const SHISE_STYLE_ID = 'halo-shise-theme-tokens';

export function HaloThemeBridge() {
  const theme = useThemeStore((s) => s.theme);
  const selection = useThemeStore((s) => s.selection);
  const appearance = useThemeStore((s) => s.appearance);
  const palette = useHaloPaletteStore((s) => s.palette);
  const selectPalette = useHaloPaletteStore((s) => s.selectPalette);

  // Sync palette store if user clicked one of our contributed `builtin:halo-<palette>-<mode>` cards in Settings -> Appearance
  useEffect(() => {
    if (!selection || !selection.startsWith('builtin:halo-')) return;
    const match = /^builtin:halo-([a-z]+)-(light|dark)$/.exec(selection);
    if (match && match[1] !== palette.id) {
      selectPalette(match[1]);
    }
  }, [palette.id, selectPalette, selection]);

  useLayoutEffect(() => {
    const root = document.documentElement;
    root.dataset.theme = theme;
    root.classList.toggle('dark', theme === 'dark');
    root.style.colorScheme = theme;

    const isThirdPartyPluginTheme = Boolean(
      appearance &&
        !appearance.useDefaultColors &&
        !appearance.id.startsWith('builtin:halo-'),
    );
    let styleEl = document.getElementById(SHISE_STYLE_ID) as HTMLStyleElement | null;

    if (isThirdPartyPluginTheme) {
      styleEl?.remove();
      return;
    }

    if (!styleEl) {
      styleEl = document.createElement('style');
      styleEl.id = SHISE_STYLE_ID;
      document.head.appendChild(styleEl);
    }
    styleEl.textContent = buildHaloShiseCss(palette.sample);
    root.dataset.workbenchPalette = `leibox-${palette.id}`;
  }, [appearance, palette.id, palette.sample, theme]);

  return null;
}
