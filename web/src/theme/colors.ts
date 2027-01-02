import { bestTextOn, contrastRatio, generateTheme, tokensToCss } from 'shise-engine';

export const colorPresets = [
  { id: 'blue', label: 'palette.blue', sample: '#2e59a7' },
  { id: 'pine', label: 'palette.pine', sample: '#057748' },
  { id: 'amber', label: 'palette.amber', sample: '#ca6924' },
  { id: 'rouge', label: 'palette.rouge', sample: '#b0436f' },
  { id: 'violet', label: 'palette.violet', sample: '#b0a4e3' },
] as const;

const defaultBrand = colorPresets[0].sample;

function fromSeed(seed: string) {
  const theme = generateTheme(seed);

  function map(mode: 'light' | 'dark') {
    const dark = mode === 'dark';
    const t = theme.tokens[mode];
    const steps = dark ? theme.darkColors : theme.colors;
    const background = t['--td-bg-color-container'];
    const canvas = t['--td-bg-color-page'];
    const accent = t['--td-brand-color-light'];
    const popover = dark ? t['--td-bg-color-secondarycontainer'] : background;

    // 主色用于主操作、侧栏当前项与选中行文字。以引擎推荐品牌文字色为起点并在实际底色复核 4.5:1 对比度。
    const start = steps.indexOf(t['--td-text-color-brand']);
    const primary =
      steps.slice(Math.max(0, start)).find((color) =>
        [background, canvas, accent].every((bg) => contrastRatio(color, bg) >= 4.5),
      ) ?? steps[steps.length - 1];

    // 输入框焦点边线满足 3:1 非文本对比度即可，优先选用柔和色阶。
    const fieldFocus =
      steps.find((color) => [background, canvas, popover].every((bg) => contrastRatio(color, bg) >= 3)) ?? primary;

    // 图表次要对照曲线沿用同色相且满足 3:1 图形对比度的色阶。
    const secondary = steps.find((color) => color !== primary && contrastRatio(color, background) >= 3);

    return {
      '--canvas': canvas,
      '--shade': t[dark ? '--td-gray-color-1' : '--td-gray-color-13'],
      '--background': background,
      '--popover': popover,
      '--foreground': t[dark ? '--td-gray-color-14' : '--td-gray-color-12'],
      '--muted': t['--td-bg-color-secondarycontainer'],
      '--muted-foreground': t[dark ? '--td-gray-color-10' : '--td-gray-color-9'],
      '--border': t[dark ? '--td-component-border' : '--td-component-stroke'],
      '--control-border': t[dark ? '--td-gray-color-5' : '--td-component-border'],
      '--input': t[dark ? '--td-gray-color-8' : '--td-gray-color-7'],
      '--button-edge': steps[dark ? 3 : 1],
      '--button-edge-hover': steps[dark ? 5 : 3],
      '--primary': primary,
      '--primary-foreground': bestTextOn(primary),
      '--accent': accent,
      '--ring': primary,
      '--field-focus': fieldFocus,
      '--success': t['--td-success-color-8'],
      '--warning': t['--td-warning-color-8'],
      '--destructive': t['--td-error-color-8'],
      '--table-heading': t['--td-bg-color-secondarycontainer'],
      '--row-hover': t['--td-bg-color-container-hover'],
      '--chart-secondary': secondary ?? t['--td-success-color-8'],
      '--overlay': t['--td-mask-active'],
      '--floating-shadow': t['--td-shadow-1'],
      '--dialog-shadow': t['--td-shadow-2'],
    };
  }
  return { light: map('light'), dark: map('dark') };
}

export function themeColors(seed: string = defaultBrand) {
  try {
    return fromSeed(seed);
  } catch {
    return fromSeed(defaultBrand);
  }
}

export function themeCss(seed?: string, darkSeed?: string) {
  const theme = themeColors(seed);
  const dark = darkSeed ? themeColors(darkSeed).dark : theme.dark;
  return tokensToCss(theme.light, ':root') + tokensToCss(dark, ':root[data-theme="dark"]');
}
