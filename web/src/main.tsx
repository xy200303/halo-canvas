import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@/i18n';
import '@/theme/ui.css';
import { App } from '@/App';
import { themeCss } from '@/theme/colors';
import { usePalette } from '@/theme/palette';
import { useAdminStore } from '@/stores/useAdminStore';

const themeStyleEl = document.createElement('style');
themeStyleEl.dataset.haloTheme = 'shise';

function applyPalette({ palette }: ReturnType<typeof usePalette.getState>) {
  document.documentElement.dataset.palette = palette.id;
  themeStyleEl.textContent = themeCss(palette.sample);
}

document.documentElement.dataset.theme = useAdminStore.getState().colorScheme;
applyPalette(usePalette.getState());
document.head.append(themeStyleEl);
usePalette.subscribe(applyPalette);

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
