export function initPipelineDemo(): void {
  const root = document.querySelector<HTMLElement>('[data-pipeline-demo]');
  if (!root) return;

  const tabs = Array.from(root.querySelectorAll<HTMLButtonElement>('[data-scene-tab]'));
  const panels = Array.from(root.querySelectorAll<HTMLElement>('[data-scene-panel]'));
  if (tabs.length === 0 || panels.length === 0) return;

  const activate = (targetIndex: number) => {
    tabs.forEach((tab, idx) => {
      tab.setAttribute('aria-pressed', String(idx === targetIndex));
    });
    panels.forEach((panel, idx) => {
      panel.hidden = idx !== targetIndex;
    });
  };

  tabs.forEach((tab, idx) => {
    tab.addEventListener('click', () => activate(idx));
  });
}
