import { X } from 'lucide-react';
import { useState, type ReactNode } from 'react';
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
  const [origin] = useState(() => (typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null));
  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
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
          <Button size="icon" variant="ghost" onClick={onClose} aria-label={t('common.close')}>
            <X />
          </Button>
        </header>
        <div className="flex min-h-0 flex-col md:flex-row">
          <nav
            className="flex shrink-0 flex-wrap gap-1 border-0 border-b border-solid border-border/70 bg-muted/55 p-2 md:w-48 md:flex-col md:border-e md:border-b-0 md:p-3"
            aria-label={title}
          >
            {sections.map(({ key, icon, label }) => (
              <Button
                key={key}
                aria-pressed={active === key}
                variant="ghost"
                className="flex-auto justify-start gap-2 px-2.5 text-muted-foreground aria-pressed:bg-background aria-pressed:text-foreground aria-pressed:shadow-sm dark:aria-pressed:bg-[color-mix(in_srgb,var(--foreground)_11%,var(--muted))] dark:aria-pressed:ring-1 dark:aria-pressed:ring-white/10 md:flex-none"
                onClick={() => onSelect(key)}
              >
                {icon}
                {label}
              </Button>
            ))}
          </nav>
          <div key={active} className="relative min-w-0 flex-1 overflow-auto overscroll-contain p-4 md:p-6">
            {children}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
