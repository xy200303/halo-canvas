import { createBrowserRouter, Outlet } from 'react-router-dom';
import { PluginPageView } from '@infinite-canvas/workbench/components/plugins/plugin-contributions';
import CanvasProjectPage from '@infinite-canvas/workbench/pages/canvas/project';
import CreatePage from '@infinite-canvas/workbench/pages/create';
import CreateHistoryPage from '@infinite-canvas/workbench/pages/create/history';
import NotFound from '@infinite-canvas/workbench/pages/not-found';
import PromptsPage from '@infinite-canvas/workbench/pages/prompts';
import { HaloCommercialModal } from './commercial/HaloCommercialModal';
import { HaloLayout } from './layout/HaloLayout';
import { HaloAssetsHubPage } from './pages/HaloAssetsHubPage';
import { HaloCanvasLibraryPage } from './pages/HaloCanvasLibraryPage';
import { HaloHomePage } from './pages/HaloHomePage';
import { HaloStudioPage } from './studio/HaloStudioPage';

export const router = createBrowserRouter([
  {
    element: (
      <HaloLayout>
        <Outlet />
        <HaloCommercialModal />
      </HaloLayout>
    ),
    children: [
      { path: '/extensions/:pageId', element: <PluginPageView /> },
      { path: '/', element: <HaloHomePage /> },
      { path: '/studio', element: <HaloStudioPage /> },
      { path: '/create/history', element: <CreateHistoryPage /> },
      { path: '/create', element: <CreatePage /> },
      { path: '/assets', element: <HaloAssetsHubPage /> },
      { path: '/prompts', element: <PromptsPage /> },
      { path: '/canvas', element: <HaloCanvasLibraryPage /> },
      { path: '/canvas/:id', element: <CanvasProjectPage /> },
      { path: '*', element: <NotFound /> },
    ],
  },
]);
