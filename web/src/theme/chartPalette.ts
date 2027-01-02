export type ColorScheme = 'light' | 'dark';

// ECharts Canvas 不继承 DOM 样式；每次渲染或切换主题色时从实际宿主实时读取语义变量。
export function readChartCssPalette(target?: Element | null) {
  const host = target ?? document.documentElement;
  const style = getComputedStyle(host);
  const isDark = document.documentElement.dataset.theme === 'dark';
  const color = (name: string, fallback: string) => style.getPropertyValue(name).trim() || fallback;
  const success = color('--success', isDark ? '#73d698' : '#14783b');
  return {
    primary: color('--primary', isDark ? '#8fb3ff' : '#2e59a7'),
    secondary: color('--chart-secondary', success),
    warning: color('--warning', isDark ? '#ffc266' : '#945000'),
    success,
    destructive: color('--destructive', isDark ? '#ff9aab' : '#b3243b'),
    text: color('--foreground', isDark ? '#f3f6fc' : '#171c2e'),
    textSecondary: color('--muted-foreground', isDark ? '#a5b1c8' : '#606a80'),
    border: color('--border', isDark ? '#2e384d' : '#e2e6ef'),
    bgElevated: color('--popover', isDark ? '#1d2432' : '#ffffff'),
  };
}

export type ChartCssPalette = ReturnType<typeof readChartCssPalette>;
