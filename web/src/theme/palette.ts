import { create } from 'zustand';
import { colorPresets } from './colors';

export const palettes = colorPresets;
export type Palette = (typeof palettes)[number];

const storageKey = 'halo_admin_palette';
const resolvePalette = (id: string | null): Palette => palettes.find((item) => item.id === id) ?? palettes[0];

const initialSaved = typeof window !== 'undefined' ? window.localStorage.getItem(storageKey) : null;

export const usePalette = create<{ palette: Palette; select: (value: string) => void }>((set) => ({
  palette: resolvePalette(initialSaved),
  select(value) {
    const palette = resolvePalette(value);
    set({ palette });
    try {
      window.localStorage.setItem(storageKey, palette.id);
    } catch {
      // ignore storage quota errors
    }
  },
}));

if (typeof window !== 'undefined') {
  window.addEventListener('storage', (event) => {
    if (event.storageArea === window.localStorage && (event.key === storageKey || event.key === null)) {
      usePalette.setState({ palette: resolvePalette(event.newValue) });
    }
  });
}
