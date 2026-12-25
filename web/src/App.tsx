import { useEffect } from 'react';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { LoaderCircle } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Toaster } from 'sonner';
import { queryClient } from '@/api/client';
import { router } from '@/router/router';
import { useAdminStore } from '@/stores/useAdminStore';

export function App() {
  const { t } = useTranslation();
  const ready = useAdminStore((s) => s.ready);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const bootstrapAuth = useAdminStore((s) => s.bootstrapAuth);

  useEffect(() => {
    void bootstrapAuth();
  }, [bootstrapAuth]);

  return (
    <QueryClientProvider client={queryClient}>
      {ready ? (
        <RouterProvider router={router} />
      ) : (
        <div className="entry-state" role="status">
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <LoaderCircle className="size-4 text-primary motion-safe:animate-spin" />
            <span>{t('common.loading')}</span>
          </div>
        </div>
      )}
      <Toaster position="top-center" theme={colorScheme} />
    </QueryClientProvider>
  );
}

export default App;
