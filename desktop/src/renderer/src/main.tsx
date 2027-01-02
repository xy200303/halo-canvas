import { startLocal } from '@infinite-canvas/workbench/startup/local';

try {
  const stored = JSON.parse(
    localStorage.getItem('infinite-canvas-v1:theme_store') || '{}',
  ) as {
    state?: { baseTheme?: string; selection?: string | null };
  };
  const sel = stored.state?.selection ?? '';
  const theme = sel.endsWith('-light')
    ? 'light'
    : sel.endsWith('-dark')
      ? 'dark'
      : stored.state?.baseTheme === 'light'
        ? 'light'
        : 'dark';
  document.documentElement.classList.toggle('dark', theme === 'dark');
  document.documentElement.style.colorScheme = theme;
} catch {
  document.documentElement.classList.add('dark');
  document.documentElement.style.colorScheme = 'dark';
}

void startLocal()
  .then(() => import('./bootstrap'))
  .catch((error) => {
    console.error('[halocanvas] startup failed', error);
    const root = document.getElementById('root')!;
    const detail = error instanceof Error ? error.message : String(error);
    root.textContent = `暂时无法打开哈喽画布工作台（${detail}），请确认本地网关仍在运行后重试。 `;
    const button = document.createElement('button');
    button.textContent = '重试';
    button.onclick = () => location.reload();
    root.append(button);
  });
