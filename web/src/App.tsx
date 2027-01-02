import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { MotionConfig } from 'motion/react';
import { useTranslation } from 'react-i18next';
import { Toaster } from 'sonner';
import { queryClient } from '@/api/client';
import { TooltipProvider } from '@/components/ui/tooltip';
import { useVisualViewport } from '@/hooks/useVisualViewport';
import { router } from '@/router/router';
import { useAdminStore } from '@/stores/useAdminStore';

export function App() {
  useVisualViewport();
  const { t } = useTranslation();
  const ready = useAdminStore((s) => s.ready);
  const locale = useAdminStore((s) => s.locale);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const bootstrapAuth = useAdminStore((s) => s.bootstrapAuth);

  useEffect(() => {
    document.documentElement.dataset.theme = colorScheme;
    document.documentElement.style.colorScheme = colorScheme;
    document.documentElement.lang = locale;
  }, [colorScheme, locale]);

  useEffect(() => {
    void bootstrapAuth();
  }, [bootstrapAuth]);

  if (!ready) {
    return (
      <div className="entry-state" role="status">
        {t('common.loading')}
      </div>
    );
  }

  return (
    <QueryClientProvider client={queryClient}>
      <MotionConfig reducedMotion="user">
        <TooltipProvider delay={320} closeDelay={140}>
          {/* 弹窗挂在 body，全局通知同样渲染到 #root 层叠上下文之外，确保嵌套弹窗不会遮挡错误提示。 */}
          {createPortal(<Toaster theme={colorScheme} position="top-center" />, document.body)}
          <RouterProvider router={router} />
        </TooltipProvider>
      </MotionConfig>
    </QueryClientProvider>
  );
}
