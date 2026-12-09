import { create } from 'zustand';

export interface VisitedTag {
  path: string;
  labelKey: string;
  affix?: boolean;
}

interface TagsViewState {
  tags: VisitedTag[];
  visitTag: (tag: VisitedTag) => void;
  closeTag: (path: string) => string;
  closeOthers: (path: string) => void;
  closeAll: () => void;
  resetTags: () => void;
}

const DEFAULT_AFFIX: VisitedTag = {
  path: '/dashboard',
  labelKey: 'menu.dashboard',
  affix: true,
};

export const useTagsViewStore = create<TagsViewState>((set, get) => ({
  tags: [DEFAULT_AFFIX],
  visitTag: (tag) =>
    set((s) => {
      if (s.tags.some((t) => t.path === tag.path)) return s;
      return { tags: [...s.tags, tag] };
    }),
  closeTag: (path) => {
    const current = get().tags;
    const idx = current.findIndex((t) => t.path === path);
    if (idx === -1 || current[idx].affix) return '/dashboard';
    const next = current.filter((t) => t.path !== path);
    set({ tags: next });
    return next[Math.max(0, idx - 1)]?.path ?? '/dashboard';
  },
  closeOthers: (path) =>
    set((s) => ({
      tags: s.tags.filter((t) => t.affix || t.path === path),
    })),
  closeAll: () => set({ tags: [DEFAULT_AFFIX] }),
  resetTags: () => set({ tags: [DEFAULT_AFFIX] }),
}));
