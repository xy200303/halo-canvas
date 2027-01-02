import { useEffect, useRef } from 'react';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';

/**
 * LeiBox `ai-generating` (Dot Grid Loader / 点阵加载) inspired restrained dot-field pulse.
 * Renders a crisp N×N dot matrix pulsing around two orbiting focal points using current CSS `color`,
 * automatically falling back to a calm static grid when `prefers-reduced-motion: reduce` is enabled.
 */
export function DotPulseLoader({
  grid = 12,
  size = 44,
  className,
}: {
  grid?: number;
  size?: number;
  className?: string;
}) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(size * dpr);
    canvas.height = Math.round(size * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

    const reduced =
      typeof window !== 'undefined' &&
      Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches);

    let raf = 0;
    const start = performance.now();

    const renderFrame = (now: number) => {
      const t = (now - start) * 0.0018;
      const inkColor = getComputedStyle(canvas).color;
      ctx.clearRect(0, 0, size, size);

      const pad = 4;
      const span = size - pad * 2;
      const step = grid > 1 ? span / (grid - 1) : 0;

      const f1x = 0.5 + 0.28 * Math.cos(t * 1.3);
      const f1y = 0.5 + 0.28 * Math.sin(t * 1.1);
      const f2x = 0.5 + 0.26 * Math.cos(-t * 0.95 + 2.1);
      const f2y = 0.5 + 0.26 * Math.sin(-t * 1.25 + 2.1);

      for (let row = 0; row < grid; row += 1) {
        const ny = grid > 1 ? row / (grid - 1) : 0.5;
        const y = pad + row * step;
        for (let col = 0; col < grid; col += 1) {
          const nx = grid > 1 ? col / (grid - 1) : 0.5;
          const x = pad + col * step;

          let intensity = 0.24;
          if (!reduced) {
            const d1 = Math.hypot(nx - f1x, ny - f1y);
            const d2 = Math.hypot(nx - f2x, ny - f2y);
            const w1 = Math.max(0, 1 - d1 * 2.5);
            const w2 = Math.max(0, 1 - d2 * 2.5);
            const ripple = 0.5 + 0.5 * Math.sin((d1 + d2) * 9 - t * 3.4);
            intensity = Math.min(1, 0.14 + (w1 * 0.55 + w2 * 0.5) * (0.65 + 0.35 * ripple));
          }

          const radius = 0.8 + intensity * 0.85;
          ctx.fillStyle = inkColor;
          ctx.globalAlpha = 0.16 + intensity * 0.78;
          ctx.beginPath();
          ctx.arc(x, y, radius, 0, Math.PI * 2);
          ctx.fill();
        }
      }
      ctx.globalAlpha = 1;

      if (!reduced) {
        raf = window.requestAnimationFrame(renderFrame);
      }
    };

    renderFrame(start);
    return () => {
      if (raf) window.cancelAnimationFrame(raf);
    };
  }, [grid, size]);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      style={{ width: size, height: size }}
      className={cn('shrink-0 text-foreground', className)}
    />
  );
}
