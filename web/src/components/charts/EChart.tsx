import { init, use } from 'echarts/core';
import type { EChartsOption } from 'echarts';
import { BarChart, LineChart, PieChart } from 'echarts/charts';
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
import { useEffect, useRef } from 'react';
import { useAdminStore } from '@/stores/useAdminStore';
import { usePalette } from '@/theme/palette';
import { type ChartCssPalette, readChartCssPalette } from '@/theme/chartPalette';

use([BarChart, LineChart, PieChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer]);

export interface EChartProps {
  buildOption: (palette: ChartCssPalette) => EChartsOption;
  height?: number;
  label: string;
}

export function EChart({ buildOption, label, height = 280 }: EChartProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const locale = useAdminStore((s) => s.locale);
  const paletteId = usePalette((s) => s.palette.id);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const instance = init(el);
    const applyOption = () => {
      const palette = readChartCssPalette(el);
      instance.setOption(
        {
          animation: !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
          ...buildOption(palette),
        },
        true,
      );
    };
    const raf = requestAnimationFrame(applyOption);

    const observer = new ResizeObserver(() => instance.resize());
    observer.observe(el);
    return () => {
      cancelAnimationFrame(raf);
      observer.disconnect();
      instance.dispose();
    };
  }, [buildOption, colorScheme, locale, paletteId]);

  return <div role="img" aria-label={label} ref={containerRef} style={{ width: '100%', height }} />;
}
