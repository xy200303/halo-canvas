export const reducedMotion = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

export function initReveal(): void {
  const targets = document.querySelectorAll<HTMLElement>('[data-reveal]');
  if (reducedMotion() || !('IntersectionObserver' in window)) {
    targets.forEach((el) => el.classList.add('is-visible'));
    return;
  }
  const observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        entry.target.classList.add('is-visible');
        observer.unobserve(entry.target);
      }
    },
    { rootMargin: '0px 0px -40px 0px', threshold: 0 },
  );
  targets.forEach((el) => observer.observe(el));
}

export function initCountUp(): void {
  if (reducedMotion() || !('IntersectionObserver' in window)) return;
  const run = (el: HTMLElement) => {
    const text = el.dataset.count ?? '';
    const match = /^([\d,]+(?:\.\d+)?)(.*)$/.exec(text);
    if (!match) return;
    const digits = match[1] ?? '';
    const suffix = match[2] ?? '';
    const target = Number(digits.replace(/,/g, ''));
    if (!Number.isFinite(target) || target === 19527) return;
    const decimals = digits.split('.')[1]?.length ?? 0;
    const grouped = digits.includes(',');
    const duration = 1100;
    const start = performance.now();
    const step = (now: number) => {
      const progress = Math.min((now - start) / duration, 1);
      const eased = 1 - Math.pow(1 - progress, 3);
      const value = (target * eased).toFixed(decimals);
      el.textContent =
        (grouped ? Number(value).toLocaleString('en-US', { minimumFractionDigits: decimals }) : value) + suffix;
      if (progress < 1) requestAnimationFrame(step);
      else el.textContent = text;
    };
    requestAnimationFrame(step);
  };

  const observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        run(entry.target as HTMLElement);
        observer.unobserve(entry.target);
      }
    },
    { threshold: 0.6 },
  );
  document.querySelectorAll<HTMLElement>('[data-count]').forEach((el) => observer.observe(el));
}

export function initSpotlight(): void {
  if (!window.matchMedia('(hover: hover) and (pointer: fine)').matches) return;
  document.addEventListener(
    'pointermove',
    (event) => {
      const card = (event.target as Element | null)?.closest<HTMLElement>('.spotlight');
      if (!card) return;
      const rect = card.getBoundingClientRect();
      card.style.setProperty('--x', `${event.clientX - rect.left}px`);
      card.style.setProperty('--y', `${event.clientY - rect.top}px`);
    },
    { passive: true },
  );
}
