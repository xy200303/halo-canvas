import { create } from 'zustand';

export interface VisitedTag {
  path: string;
  search: Record<string, string>;
}

interface TagsViewState {
  tags: VisitedTag[];
  visitTag: (tag: VisitedTag, authorizedPaths: readonly string[]) => void;
  closeTag: (path: string) => VisitedTag | undefined;
  closeOthers: (keepPath: string) => void;
  resetTags: () => void;
}

export const useTagsViewStore = create<TagsViewState>((set, get) => ({
  tags: [],

  visitTag: (incoming, authorizedPaths) => {
    const allowed = new Set(authorizedPaths);
    if (!allowed.has(incoming.path)) return;
    set((state) => {
      const valid = state.tags.filter((item) => allowed.has(item.path));
      const homePath = authorizedPaths[0];
      const withHome =
        homePath && !valid.some((item) => item.path === homePath)
          ? [{ path: homePath, search: {} }, ...valid]
          : valid;
      const idx = withHome.findIndex((item) => item.path === incoming.path);
      if (idx >= 0) {
        const prev = withHome[idx];
        const prevKeys = Object.keys(prev.search);
        const nextKeys = Object.keys(incoming.search);
        const sameSearch =
          prevKeys.length === nextKeys.length &&
          prevKeys.every((k) => prev.search[k] === incoming.search[k]);
        if (sameSearch && withHome.length === state.tags.length) {
          return state;
        }
        const next = [...withHome];
        next[idx] = incoming;
        return { tags: next };
      }
      return { tags: [...withHome, incoming] };
    });
  },

  closeTag: (targetPath) => {
    const current = get().tags;
    const idx = current.findIndex((item) => item.path === targetPath);
    const remaining = current.filter((item) => item.path !== targetPath);
    set({ tags: remaining });
    if (idx < 0 || remaining.length === 0) return undefined;
    return remaining[Math.min(idx, remaining.length - 1)];
  },

  closeOthers: (keepPath) => {
    set((state) => {
      const home = state.tags[0];
      const kept = state.tags.filter((item) => item.path === keepPath || (home && item.path === home.path));
      return { tags: kept };
    });
  },

  resetTags: () => set({ tags: [] }),
}));
