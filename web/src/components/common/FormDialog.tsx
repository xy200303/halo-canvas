import { type ComponentProps, type ReactNode, useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Eye, EyeOff, X } from 'lucide-react';
import { cn } from '@/lib/utils';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';

interface Props {
  title: string;
  triggerId?: string;
  children: ReactNode;
  onClose: () => void;
  onSubmit?: ComponentProps<'form'>['onSubmit'];
  busy?: boolean;
  disabled?: boolean;
  submitLabel?: string;
  wide?: boolean;
  extraWide?: boolean;
}

export function FormDialog({
  title,
  triggerId,
  children,
  onClose,
  onSubmit,
  busy,
  disabled,
  submitLabel,
  wide,
  extraWide,
}: Props) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(true);
  const closedRef = useRef(false);
  const timerRef = useRef<number | null>(null);
  const [origin] = useState(() => (typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null));

  const finalizeClose = useCallback(() => {
    if (closedRef.current) return;
    closedRef.current = true;
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    onClose();
  }, [onClose]);

  const requestClose = useCallback(() => {
    if (busy) return;
    setOpen(false);
    if (timerRef.current === null && typeof window !== 'undefined') {
      timerRef.current = window.setTimeout(finalizeClose, 200);
    }
  }, [busy, finalizeClose]);

  useEffect(
    () => () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    },
    [],
  );

  return (
    <Dialog
      open={open}
      disablePointerDismissal
      onOpenChange={(next) => {
        if (!next && !busy) requestClose();
      }}
      onOpenChangeComplete={(next) => {
        if (!next) finalizeClose();
      }}
    >
      <DialogContent
        className={cn(
          'flex max-h-[90dvh] flex-col gap-0 overflow-clip p-0',
          extraWide ? 'w-[min(64rem,95vw)]' : wide ? 'w-[min(48rem,94vw)]' : 'w-[min(34rem,94vw)]',
        )}
        finalFocus={() => {
          const id = triggerId ?? origin?.id;
          const main = document.getElementById('halo-admin-main-content');
          const target = id ? document.getElementById(id) : origin;
          return target?.isConnected && !target.matches(':disabled') ? target : main;
        }}
      >
        <div className="flex shrink-0 items-center justify-between gap-3 border-0 border-b border-solid border-border/70 px-6 py-4">
          <DialogTitle className="[overflow-wrap:anywhere]">{title}</DialogTitle>
          <Button
            variant="ghost"
            size="icon"
            className="pointer-fine:size-8"
            disabled={busy}
            onClick={requestClose}
            aria-label={t('common.close')}
          >
            <X />
          </Button>
        </div>
        <form
          className="flex min-h-0 flex-1 flex-col"
          autoComplete="off"
          onSubmit={(event) => {
            if (!onSubmit || busy || disabled) event.preventDefault();
            else onSubmit(event);
          }}
        >
          <div
            data-slot="form-dialog-body"
            className="relative grid min-h-0 min-w-0 flex-1 grid-cols-1 content-start gap-4 overflow-y-auto overscroll-contain px-6 py-4"
          >
            {children}
          </div>
          <div className="flex shrink-0 flex-wrap justify-end gap-3 border-0 border-t border-solid border-border/70 bg-popover px-6 py-3.5">
            <Button variant="outline" className="min-w-24" disabled={busy} onClick={requestClose}>
              {t('common.cancel')}
            </Button>
            {onSubmit && (
              <Button type="submit" className="min-w-24" disabled={busy || disabled}>
                {busy ? t('common.loading') : submitLabel ?? t('common.save')}
              </Button>
            )}
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function Field({
  id,
  label,
  invalid,
  hint,
  required,
  children,
}: {
  id: string;
  label: ReactNode;
  invalid?: boolean | string;
  hint?: ReactNode;
  required?: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <div className="relative grid min-w-0 grid-cols-1 gap-1.5">
      <label htmlFor={id} className="text-[0.84375rem] font-medium text-foreground">
        {label}
        {required && <span className="ms-1 text-destructive">*</span>}
      </label>
      {children}
      {hint && <div className="text-[0.8125rem] leading-relaxed text-muted-foreground">{hint}</div>}
      {invalid && (
        <span role="alert" className="text-[0.8125rem] text-destructive">
          {typeof invalid === 'string' ? invalid : t('common.checkField')}
        </span>
      )}
    </div>
  );
}

export function PasswordInput({ className, ...props }: ComponentProps<'input'>) {
  const [shown, setShown] = useState(false);
  const { t } = useTranslation();
  return (
    <div className="relative flex items-center">
      <Input
        autoComplete="new-password"
        {...props}
        className={cn('pr-11', className)}
        type={shown ? 'text' : 'password'}
      />
      <Button
        size="icon"
        variant="ghost"
        className="absolute inset-y-0 right-1 my-auto focus-visible:ring-offset-0 pointer-fine:size-8"
        disabled={props.disabled}
        onMouseDown={(event) => event.preventDefault()}
        aria-label={t(shown ? 'auth.hidePassword' : 'auth.showPassword')}
        onClick={() => setShown(!shown)}
      >
        {shown ? <EyeOff /> : <Eye />}
      </Button>
    </div>
  );
}
