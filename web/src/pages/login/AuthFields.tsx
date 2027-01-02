import type { ComponentProps } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Eye, EyeOff, LoaderCircle } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';

export function AuthField({
  label,
  name,
  type,
  className,
  ...props
}: ComponentProps<'input'> & { label: string; name: string }) {
  const { t } = useTranslation();
  const [visible, setVisible] = useState(false);
  const password = type === 'password';
  return (
    <div className="grid w-full min-w-0 gap-1.5">
      <label className="text-[0.84375rem] leading-5 font-medium text-foreground/92" htmlFor={name}>
        {label}
      </label>
      <div className="relative flex w-full items-center">
        <Input
          id={name}
          name={name}
          type={password && visible ? 'text' : type}
          required
          className={cn('h-11 w-full rounded-xl px-3.5 pointer-fine:h-10.5', password && 'ui-password pr-10.5', className)}
          {...props}
        />
        {password && (
          <Button
            size="icon"
            variant="ghost"
            className="absolute inset-y-0 right-1 my-auto rounded-lg text-muted-foreground hover:text-foreground focus-visible:ring-offset-0 pointer-fine:size-8.5"
            onMouseDown={(event) => event.preventDefault()}
            onClick={() => setVisible(!visible)}
            aria-label={t(visible ? 'auth.hidePassword' : 'auth.showPassword')}
          >
            {visible ? <EyeOff aria-hidden="true" /> : <Eye aria-hidden="true" />}
          </Button>
        )}
      </div>
    </div>
  );
}

export function PhoneField() {
  const { t } = useTranslation();
  return (
    <AuthField
      label={t('auth.phoneLabel')}
      name="phone"
      type="tel"
      inputMode="tel"
      pattern="(1[0-9]{10}|\+[1-9][0-9]{6,14})"
      title={t('auth.phonePlaceholder')}
      autoComplete="username"
      spellCheck={false}
      placeholder={t('auth.phonePlaceholder')}
    />
  );
}

export function SmsCodeField({
  countdown,
  sending,
  disabled,
  onSend,
}: {
  countdown: number;
  sending: boolean;
  disabled: boolean;
  onSend: (form: HTMLFormElement | null) => void;
}) {
  const { t } = useTranslation();
  const counting = countdown > 0;
  return (
    <div className="grid w-full min-w-0 gap-1.5">
      <label className="text-[0.84375rem] leading-5 font-medium text-foreground/92" htmlFor="smsCode">
        {t('auth.smsCodeLabel')}
      </label>
      <div className="auth-sms-group">
        <Input
          id="smsCode"
          name="smsCode"
          maxLength={6}
          inputMode="numeric"
          pattern="[0-9]{4,6}"
          title={t('auth.smsCodePlaceholder')}
          autoComplete="one-time-code"
          placeholder={t('auth.smsCodePlaceholder')}
          required
          className="auth-sms-input h-11 rounded-l-xl px-3.5 pointer-fine:h-10.5"
        />
        <button
          type="button"
          className="auth-sms-btn"
          disabled={disabled || sending || counting}
          aria-busy={sending}
          onClick={(event) => onSend(event.currentTarget.form)}
        >
          {sending && <LoaderCircle className="size-3.5 motion-safe:animate-spin" aria-hidden="true" />}
          {counting ? `${countdown}s` : t('auth.sendSms')}
        </button>
      </div>
    </div>
  );
}
