import React from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider } from 'react-router-dom';
import './theme/paper-ink.css';
import { AppProviders } from '@infinite-canvas/workbench/components/layout/app-providers';
import { NavigationContext } from '@infinite-canvas/workbench/constant/navigation-tools';
import { registerHaloCommercialExtension } from './commercial/registerHaloCommercial';
import { navigationTools } from './navigation';
import { router } from './router';
import { HaloThemeBridge } from './theme/HaloThemeBridge';

registerHaloCommercialExtension();

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <NavigationContext.Provider value={navigationTools}>
      <AppProviders>
        <HaloThemeBridge />
        <RouterProvider router={router} />
      </AppProviders>
    </NavigationContext.Provider>
  </React.StrictMode>,
);
