import { useState, type ReactNode } from 'react';
import { Copy, Eye, Maximize2, Minimize2, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { Sheet, SheetClose, SheetContent, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { cn } from '@/lib/utils';

export function RecordId({ label, value, full }: { label: string; value?: string | number | null; full?: boolean }) {
  const { t } = useTranslation();
  if (value === undefined || value === null || value === '') return <span>—</span>;
  const text = String(value);

  async function copy(raw: string) {
    try {
      await navigator.clipboard.writeText(raw);
      toast.success(t('common.copied'));
    } catch {
      toast.error(t('common.copyFailed'));
    }
  }

  return (
    <span className="inline-flex max-w-full items-center gap-1">
      <code title={text} className={cn('min-w-0 font-mono text-[0.8125rem]', !full && 'truncate')}>
        {full || text.length <= 16 ? text : `${text.slice(0, 8)}…${text.slice(-4)}`}
      </code>
      <Button
        size="icon"
        variant="ghost"
        className="pointer-fine:size-6.5"
        aria-label={t('common.copyValue', { label })}
        onClick={(e) => {
          e.stopPropagation();
          void copy(text);
        }}
      >
        <Copy className="size-3.5" />
      </Button>
    </span>
  );
}

export function RecordDetails({
  title,
  fields,
  children,
  triggerLabel,
  onOpenChange,
}: {
  title: string;
  fields: [string, ReactNode][];
  children?: ReactNode;
  triggerLabel?: ReactNode;
  onOpenChange?: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const [wide, setWide] = useState(false);
  return (
    <Sheet onOpenChange={onOpenChange}>
      <SheetTrigger render={<Button variant="link" size="link" className="gap-1 pointer-fine:min-h-8" />}>
        <Eye />
        {triggerLabel ?? t('common.detail')}
      </SheetTrigger>
      <SheetContent
        dir="rtl"
        className={cn(
          'max-w-full min-w-[min(22rem,100vw)] resize-x gap-0',
          wide ? 'w-[min(52rem,100vw)]' : 'w-[min(34rem,100vw)]',
        )}
      >
        <div dir="ltr" className="flex items-center gap-2 border-0 border-b border-solid border-border p-4 pl-6">
          <SheetTitle className="m-0 flex-1 text-lg font-semibold [overflow-wrap:anywhere]">{title}</SheetTitle>
          <Button
            variant="ghost"
            size="icon"
            className="hidden md:inline-flex pointer-fine:size-8"
            aria-label={t('common.resizeDetails')}
            aria-pressed={wide}
            onClick={() => setWide((v) => !v)}
          >
            {wide ? <Minimize2 /> : <Maximize2 />}
          </Button>
          <SheetClose render={<Button size="icon" variant="ghost" className="pointer-fine:size-8" aria-label={t('common.close')} />}>
            <X />
          </SheetClose>
        </div>
        <div dir="ltr" className="flex-1 overflow-y-auto px-6 pb-6">
          <dl className="m-0 grid gap-0 tabular-nums">
            {fields.map(([name, value]) => (
              <div
                key={name}
                className="grid gap-2 border-0 border-b border-solid border-border py-3.5 sm:grid-cols-[34%_1fr] sm:items-start"
              >
                <dt className="text-[0.8125rem] text-muted-foreground">{name}</dt>
                <dd className="m-0 min-w-0 [overflow-wrap:anywhere]">{value ?? '—'}</dd>
              </div>
            ))}
          </dl>
          {children && <div className="mt-5">{children}</div>}
        </div>
      </SheetContent>
    </Sheet>
  );
}
