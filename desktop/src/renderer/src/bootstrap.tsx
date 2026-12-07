import React from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider } from 'react-router-dom';
import '@infinite-canvas/workbench/styles/app.css';
import { AppProviders } from '@infinite-canvas/workbench/components/layout/app-providers';
import { NavigationContext } from '@infinite-canvas/workbench/constant/navigation-tools';
import { registerHaloCommercialExtension } from './commercial/registerHaloCommercial';
import { navigationTools } from './navigation';
import { router } from './router';

registerHaloCommercialExtension();

document.body.style.fontFamily =
  '"SF Pro Display","SF Pro Text","PingFang SC","Microsoft YaHei","Helvetica Neue",sans-serif';

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <NavigationContext.Provider value={navigationTools}>
      <AppProviders>
        <RouterProvider router={router} />
      </AppProviders>
    </NavigationContext.Provider>
  </React.StrictMode>,
);
