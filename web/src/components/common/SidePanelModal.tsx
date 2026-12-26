import { X } from 'lucide-react';
import { motion } from 'motion/react';
import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

interface SidePanelProps<Key extends string> {
  title: string;
  sections: readonly { key: Key; icon: ReactNode; label: string }[];
  active: Key;
  onSelect: (key: Key) => void;
  onClose: () => void;
  compact?: boolean;
  children: ReactNode;
}

export function SidePanelModal<Key extends string>({
  title,
  sections,
  active,
  onSelect,
  onClose,
  compact,
  children,
}: SidePanelProps<Key>) {
  const { t } = useTranslation();
  const navPillId = useId();
  const [open, setOpen] = useState(true);
  const closedRef = useRef(false);
  const fallbackTimerRef = useRef<number | null>(null);
  const [origin] = useState(() => (typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null));

  const finalizeClose = useCallback(() => {
    if (closedRef.current) return;
    closedRef.current = true;
    if (fallbackTimerRef.current !== null) {
      window.clearTimeout(fallbackTimerRef.current);
      fallbackTimerRef.current = null;
    }
    onClose();
  }, [onClose]);

  const requestClose = useCallback(() => {
    setOpen(false);
    if (fallbackTimerRef.current === null && typeof window !== 'undefined') {
      fallbackTimerRef.current = window.setTimeout(finalizeClose, 200);
    }
  }, [finalizeClose]);

  useEffect(
    () => () => {
      if (fallbackTimerRef.current !== null) window.clearTimeout(fallbackTimerRef.current);
    },
    [],
  );

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) requestClose();
      }}
      onOpenChangeComplete={(next) => {
        if (!next) finalizeClose();
      }}
    >
      <DialogContent
        finalFocus={() => {
          if (origin?.isConnected && origin !== document.body) return origin;
          return document.querySelector<HTMLElement>('[data-account-trigger],main');
        }}
        className={cn(
          'grid-cols-1 grid-rows-[auto_minmax(0,1fr)] gap-0 overflow-clip p-0',
          compact ? 'h-[min(29rem,90dvh)] w-[min(48rem,95vw)]' : 'h-[min(45rem,90dvh)] w-[min(68rem,95vw)]',
        )}
      >
        <header className="flex items-center justify-between border-0 border-b border-solid border-border px-5 py-3">
          <DialogTitle>{title}</DialogTitle>
          <Button size="icon" variant="ghost" onClick={requestClose} aria-label={t('common.close')}>
            <X />
          </Button>
        </header>
        <div className="flex min-h-0 flex-col md:flex-row">
          <nav
            className="flex shrink-0 flex-wrap gap-1 border-0 border-b border-solid border-border/70 bg-muted/55 p-2 md:w-48 md:flex-col md:border-e md:border-b-0 md:p-3"
            aria-label={title}
          >
            {sections.map(({ key, icon, label }) => {
              const isCurrent = active === key;
              return (
                <Button
                  key={key}
                  aria-pressed={isCurrent}
                  variant="ghost"
                  className={cn(
                    'relative flex-auto justify-start gap-2 px-2.5 hover:bg-transparent md:flex-none',
                    isCurrent ? 'text-foreground' : 'text-muted-foreground hover:text-foreground',
                  )}
                  onClick={() => onSelect(key)}
                >
                  {isCurrent && (
                    <motion.span
                      layoutId={navPillId}
                      transition={{ type: 'spring', stiffness: 500, damping: 38 }}
                      className="pointer-events-none absolute inset-0 rounded-lg bg-background shadow-sm dark:bg-[color-mix(in_srgb,var(--foreground)_11%,var(--muted))] dark:ring-1 dark:ring-white/10"
                    />
                  )}
                  <span className="relative z-1 inline-flex items-center gap-2">
                    {icon}
                    {label}
                  </span>
                </Button>
              );
            })}
          </nav>
          <motion.div
            key={active}
            initial={{ opacity: 0, y: 4 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.16, ease: [0.16, 1, 0.3, 1] }}
            className="relative min-w-0 flex-1 overflow-auto overscroll-contain p-4 md:p-6"
          >
            {children}
          </motion.div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
