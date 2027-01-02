import { type ComponentProps, type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Eye, EyeOff, X } from 'lucide-react';
import { useDialogClose } from '@/hooks/useDialogClose';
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
  footerStart?: ReactNode;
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
  footerStart,
  wide,
  extraWide,
}: Props) {
  const { t } = useTranslation();
  const [origin] = useState(() =>
    typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null,
  );
  const { requestClose, dialogProps } = useDialogClose(() => {
    onClose();
    if (triggerId) {
      requestAnimationFrame(() => {
        if (document.activeElement === document.body) {
          document.getElementById(triggerId)?.focus({ preventScroll: true });
        }
      });
    }
  }, busy);

  return (
    <Dialog {...dialogProps} disablePointerDismissal>
      <DialogContent
        className={cn(
          'flex max-h-[88dvh] flex-col gap-0 overflow-clip p-0',
          extraWide ? 'w-[min(64rem,95vw)]' : wide ? 'w-[min(48rem,94vw)]' : 'w-[min(34rem,94vw)]',
        )}
        finalFocus={() => {
          const id = triggerId ?? origin?.id;
          const main = document.getElementById('halo-admin-main-content');
          const target = id ? document.getElementById(id) : origin;
          return target?.isConnected && !target.matches(':disabled') ? target : main;
        }}
      >
        <div className="flex shrink-0 items-center justify-between gap-3 border-0 border-b border-solid border-border/70 px-5 py-3.5">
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
          className="@container/form flex min-h-0 flex-1 flex-col"
          autoComplete="off"
          onSubmit={(event) => {
            if (!onSubmit || busy || disabled) event.preventDefault();
            else onSubmit(event);
          }}
        >
          <div
            data-slot="form-dialog-body"
            className="relative grid min-h-0 min-w-0 flex-1 grid-cols-1 content-start gap-4 overflow-y-auto overscroll-contain px-5 py-4"
          >
            {children}
          </div>
          <div className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-0 border-t border-solid border-border/70 bg-popover px-3 py-3 @md/form:px-5">
            {footerStart && <div className="mr-auto">{footerStart}</div>}
            <Button variant="ghost" className="min-w-20" disabled={busy} onClick={requestClose}>
              {t('common.cancel')}
            </Button>
            {onSubmit && (
              <Button type="submit" className="min-w-20" disabled={busy || disabled}>
                {busy ? t('common.loading') : submitLabel ?? t('common.save')}
              </Button>
            )}
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function FieldPair({ children }: { children: ReactNode }) {
  return (
    <div className="grid min-w-0 grid-cols-1 items-start gap-4 @md/form:grid-cols-2 [&>:only-child]:col-span-full">
      {children}
    </div>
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
    <div
      data-field-invalid={invalid ? true : undefined}
      className="relative grid min-w-0 grid-cols-1 content-start gap-1.5 [overflow-wrap:anywhere]"
    >
      <label htmlFor={id} className="font-medium">
        {label}
        {required && (
          <span className="ms-1 text-destructive" aria-hidden="true">
            *
          </span>
        )}
      </label>
      {children}
      {hint && <div className="text-[0.8125rem] leading-5 text-muted-foreground">{hint}</div>}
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
        className={'ui-password pr-11 ' + (className ?? '')}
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
