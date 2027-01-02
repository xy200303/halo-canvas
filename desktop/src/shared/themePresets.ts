/**
 * 桌面客户端全局主题色板唯一真源（Single Source of Truth）。
 *
 * 采用 LeiBox 纸墨无框视觉基座（亮色 `--paper: #f9f9f9` / 暗色 `--paper: #111111`），
 * 所有背景、卡片与胶囊块保持纯粹中性纸墨灰阶；修改或新增主色只需在此处增改一条 `sample` 种子色。
 */
export const HALO_PALETTE_STORAGE_KEY = 'halocanvas_palette';

export const HALO_COLOR_PRESETS = [
  {
    id: 'ink',
    labelKey: 'palette.ink',
    zhName: '曜石纯墨',
    enName: 'Obsidian Ink',
    description: '纯粹无框纸墨对比主色（默认）。',
    sample: '#1a1a1a',
  },
  {
    id: 'blue',
    labelKey: 'palette.blue',
    zhName: '中国蓝',
    enName: 'China Blue',
    description: '沉稳理性的线性工程主色。',
    sample: '#2e59a7',
  },
  {
    id: 'pine',
    labelKey: 'palette.pine',
    zhName: '松花绿',
    enName: 'Pine Green',
    description: '温润低饱和松针青绿，适合长时审片。',
    sample: '#057748',
  },
  {
    id: 'amber',
    labelKey: 'palette.amber',
    zhName: '琥珀',
    enName: 'Amber',
    description: '暖调胶片琥珀色，凸显创作重点操作。',
    sample: '#ca6924',
  },
  {
    id: 'rouge',
    labelKey: 'palette.rouge',
    zhName: '胭脂紫',
    enName: 'Rouge Plum',
    description: '东方传统胭脂绛紫，兼具辨识度与克制感。',
    sample: '#b0436f',
  },
  {
    id: 'violet',
    labelKey: 'palette.violet',
    zhName: '雪青',
    enName: 'Snow Violet',
    description: '清透雪青紫调，轻盈柔和的视觉焦点。',
    sample: '#6b5fc7',
  },
] as const;

export type HaloPalettePreset = (typeof HALO_COLOR_PRESETS)[number];
export type HaloPaletteId = HaloPalettePreset['id'];
export const HALO_DEFAULT_PALETTE = HALO_COLOR_PRESETS[0];
