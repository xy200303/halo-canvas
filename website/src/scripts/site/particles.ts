import { reducedMotion } from './motion';

interface Point {
  x: number;
  y: number;
  vx: number;
  vy: number;
  r: number;
}

const LINK_DISTANCE_SQ = 15000;
const MOUSE_RANGE_SQ = 26000;

function mount(canvas: HTMLCanvasElement): void {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;

  const density = Number(canvas.dataset.density ?? 0.000085);
  const isStatic = reducedMotion() || window.matchMedia('(max-width: 768px)').matches;
  let width = 0;
  let height = 0;
  let raf = 0;
  let running = false;
  let points: Point[] = [];
  const mouse = { x: -9999, y: -9999 };

  const build = () => {
    const rect = canvas.getBoundingClientRect();
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    width = rect.width;
    height = rect.height;
    canvas.width = width * dpr;
    canvas.height = height * dpr;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const count = Math.min(Math.round(width * height * density), isStatic ? 42 : 100);
    points = Array.from({ length: count }, () => ({
      x: Math.random() * width,
      y: Math.random() * height,
      vx: (Math.random() - 0.5) * 0.22,
      vy: (Math.random() - 0.5) * 0.22,
      r: Math.random() * 1.5 + 0.6,
    }));
  };

  const drawDots = (alpha: number) => {
    for (const p of points) {
      ctx.beginPath();
      ctx.arc(p.x, p.y, p.r, 0, Math.PI * 2);
      ctx.fillStyle = `rgba(228, 234, 248, ${alpha})`;
      ctx.fill();
    }
  };

  const frame = () => {
    ctx.clearRect(0, 0, width, height);
    for (const p of points) {
      p.x += p.vx;
      p.y += p.vy;
      if (p.x < 0 || p.x > width) p.vx *= -1;
      if (p.y < 0 || p.y > height) p.vy *= -1;
      const dx = mouse.x - p.x;
      const dy = mouse.y - p.y;
      const d2 = dx * dx + dy * dy;
      if (d2 < MOUSE_RANGE_SQ && d2 > 1) {
        p.vx = Math.max(-0.85, Math.min(0.85, p.vx + dx * 0.00016));
        p.vy = Math.max(-0.85, Math.min(0.85, p.vy + dy * 0.00016));
      }
    }
    drawDots(0.55);
    points.forEach((a, i) => {
      for (const b of points.slice(i + 1)) {
        const dx = a.x - b.x;
        const dy = a.y - b.y;
        const d2 = dx * dx + dy * dy;
        if (d2 >= LINK_DISTANCE_SQ) continue;
        ctx.beginPath();
        ctx.moveTo(a.x, a.y);
        ctx.lineTo(b.x, b.y);
        ctx.strokeStyle = `rgba(148, 176, 230, ${(1 - d2 / LINK_DISTANCE_SQ) * 0.18})`;
        ctx.lineWidth = 0.7;
        ctx.stroke();
      }
    });
    if (running) raf = requestAnimationFrame(frame);
  };

  const start = () => {
    if (running || isStatic) return;
    running = true;
    raf = requestAnimationFrame(frame);
  };

  const stop = () => {
    running = false;
    cancelAnimationFrame(raf);
  };

  build();
  if (isStatic) {
    drawDots(0.45);
  } else {
    window.addEventListener(
      'pointermove',
      (event) => {
        const rect = canvas.getBoundingClientRect();
        mouse.x = event.clientX - rect.left;
        mouse.y = event.clientY - rect.top;
      },
      { passive: true },
    );
    let visible = false;
    const io = new IntersectionObserver(([entry]) => {
      visible = entry?.isIntersecting ?? false;
      if (visible) start();
      else stop();
    });
    io.observe(canvas);
    document.addEventListener('visibilitychange', () => {
      if (document.hidden) stop();
      else if (visible) start();
    });
  }

  let resizeTimer = 0;
  window.addEventListener('resize', () => {
    window.clearTimeout(resizeTimer);
    resizeTimer = window.setTimeout(() => {
      build();
      if (isStatic) drawDots(0.45);
    }, 180);
  });
}

export function initParticles(): void {
  document.querySelectorAll<HTMLCanvasElement>('[data-particles]').forEach(mount);
}
