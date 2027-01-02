import { useEffect } from 'react';

// 移动设备虚拟键盘可能只缩小可见视口，保持输入区和 Portal 垂直居中对齐。
export function useVisualViewport() {
  useEffect(() => {
    const viewport = window.visualViewport;
    if (!viewport || !navigator.maxTouchPoints) return;
    const root = document.documentElement;
    function reset() {
      root.style.removeProperty('--viewport-height');
      root.style.removeProperty('--viewport-top');
    }
    const update = () => {
      if (viewport.scale !== 1 || viewport.height >= window.innerHeight - 1) {
        reset();
        return;
      }
      root.style.setProperty('--viewport-height', viewport.height + 'px');
      root.style.setProperty('--viewport-top', viewport.offsetTop + 'px');
    };
    let frame = 0;
    const resize = () => {
      update();
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const field = document.activeElement;
        if (viewport.scale === 1 && (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement)) {
          field.scrollIntoView({ block: 'nearest', inline: 'nearest' });
        }
      });
    };
    update();
    viewport.addEventListener('resize', resize);
    viewport.addEventListener('scroll', update);
    window.addEventListener('resize', resize);
    return () => {
      cancelAnimationFrame(frame);
      viewport.removeEventListener('resize', resize);
      viewport.removeEventListener('scroll', update);
      window.removeEventListener('resize', resize);
      reset();
    };
  }, []);
}
