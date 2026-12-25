import { toast } from 'sonner';
import { CameraIcon, PencilLineIcon, XIcon } from 'lucide-react';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { adminRequest } from '@/api/client';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import { cn } from '@/lib/utils';
import { useAdminStore } from '@/stores/useAdminStore';
import { useTagsViewStore } from '@/stores/useTagsViewStore';
import { Field, FormDialog, PasswordInput } from './FormDialog';

interface UpdatedProfileDTO {
  name: string;
  nickname?: string;
  signature: string;
  avatar_url: string;
}

async function prepareAvatar(file: File) {
  if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) || file.size > 5 * 1024 * 1024) {
    throw new Error('invalid image');
  }
  const bitmap = await createImageBitmap(file);
  try {
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 384;
    const context = canvas.getContext('2d');
    if (!context) throw new Error('missing canvas');
    const size = Math.min(bitmap.width, bitmap.height);
    context.fillStyle = 'white';
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.drawImage(
      bitmap,
      (bitmap.width - size) / 2,
      (bitmap.height - size) / 2,
      size,
      size,
      0,
      0,
      canvas.width,
      canvas.height,
    );
    return canvas.toDataURL('image/jpeg', 0.92);
  } finally {
    bitmap.close();
  }
}

export function UserAvatar({ name, src, className }: { name: string; src?: string | null; className?: string }) {
  const initial = Array.from((name || 'Admin').trim())[0] ?? '?';
  return (
    <span
      className={cn(
        'relative grid size-15 shrink-0 place-items-center overflow-hidden rounded-full bg-primary text-lg font-semibold text-primary-foreground select-none',
        className,
      )}
    >
      {initial}
      {src ? (
        <img
          key={src}
          src={src}
          alt=""
          referrerPolicy="no-referrer"
          className="absolute inset-0 size-full bg-muted object-cover"
          onError={(event) => {
            event.currentTarget.hidden = true;
          }}
        />
      ) : null}
    </span>
  );
}

export function PersonalDetails({ onCredentialsChanged }: { onCredentialsChanged: () => void }) {
  const token = useAdminStore((state) => state.token);
  const name = useAdminStore((state) => state.name);
  const phone = useAdminStore((state) => state.phone);
  const signature = useAdminStore((state) => state.signature);
  const avatarUrl = useAdminStore((state) => state.avatarUrl);
  const phoneChangeEnabled = useAdminStore((state) => state.phoneChangeEnabled);
  if (!token) return null;
  return (
    <ProfileEditor
      token={token}
      userName={name || phone || 'Admin'}
      userPhone={phone}
      userSignature={signature}
      userAvatarUrl={avatarUrl}
      phoneChangeEnabled={phoneChangeEnabled}
      onCredentialsChanged={onCredentialsChanged}
    />
  );
}

function ProfileEditor({
  token,
  userName,
  userPhone,
  userSignature,
  userAvatarUrl,
  phoneChangeEnabled,
  onCredentialsChanged,
}: {
  token: string;
  userName: string;
  userPhone: string;
  userSignature: string;
  userAvatarUrl: string;
  phoneChangeEnabled: boolean;
  onCredentialsChanged: () => void;
}) {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const picker = useRef<HTMLInputElement>(null);
  const dialogPicker = useRef<HTMLInputElement>(null);
  const [editing, setEditing] = useState(false);
  const [security, setSecurity] = useState<'phone' | 'password' | null>(null);
  const [name, setName] = useState(userName);
  const [signature, setSignature] = useState(userSignature);
  const [avatar, setAvatar] = useState<string>();
  const [busy, setBusy] = useState(false);

  function openEdit() {
    setName(userName);
    setSignature(userSignature);
    setAvatar(undefined);
    setEditing(true);
  }

  function cancelEdit() {
    if (busy) return;
    setName(userName);
    setSignature(userSignature);
    setAvatar(undefined);
    setEditing(false);
  }

  async function selectAvatar(file: File) {
    setBusy(true);
    try {
      const dataUrl = await prepareAvatar(file);
      if (!editing) {
        setName(userName);
        setSignature(userSignature);
      }
      setAvatar(dataUrl);
      setEditing(true);
    } catch {
      void toast.error(t('personalCenter.badAvatar'));
    } finally {
      setBusy(false);
    }
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    if (busy || !name.trim()) return;
    setBusy(true);
    try {
      const saved = await adminRequest<UpdatedProfileDTO>('/api/v1/me/profile', {
        method: 'PUT',
        token,
        body: {
          name: name.trim(),
          signature: signature.trim(),
          ...(avatar !== undefined ? { avatar: avatar.replace(/^data:image\/jpeg;base64,/, '') } : {}),
        },
      });
      if (
        !useAdminStore.getState().applyProfile(sessionKey, {
          name: saved.name || saved.nickname || name.trim(),
          signature: saved.signature ?? '',
          avatar_url: saved.avatar_url ?? '',
        })
      ) {
        return;
      }
      setName(saved.name || name.trim());
      setSignature(saved.signature ?? '');
      setAvatar(undefined);
      setEditing(false);
      void toast.success(t('personalCenter.saved'));
    } catch (error) {
      if (useAdminStore.getState().sessionKey !== sessionKey) return;
      void toast.error(error instanceof Error ? error.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  const previewAvatar = avatar !== undefined ? avatar : userAvatarUrl;

  return (
    <>
      <header className="flex flex-wrap items-center gap-4 border-0 border-b border-solid border-border pb-5">
        <input
          hidden
          type="file"
          ref={picker}
          accept="image/jpeg,image/png,image/webp"
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = '';
            if (file) void selectAvatar(file);
          }}
        />
        <button
          type="button"
          aria-label={t('personalCenter.changeAvatar')}
          disabled={busy || !!security}
          onClick={() => picker.current?.click()}
          className="group relative cursor-pointer rounded-full border-0 bg-transparent p-0 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:opacity-55"
        >
          <UserAvatar name={userName} src={userAvatarUrl} />
          <span className="absolute -right-0.5 -bottom-0.5 grid size-6 place-items-center rounded-full border border-solid border-border bg-background text-foreground shadow-xs transition-colors group-hover:bg-muted">
            <CameraIcon className="size-3.5" />
          </span>
        </button>
        <div className="min-w-0 flex-1">
          <h2 className="m-0 text-lg font-semibold text-foreground">{userName}</h2>
          <p className="m-0 mt-1 text-sm whitespace-pre-wrap text-muted-foreground">
            {userSignature || t('personalCenter.noSignature')}
          </p>
        </div>
        <Button
          id="personal-edit-profile"
          variant="outline"
          className="pointer-fine:min-h-9"
          disabled={!!security || busy}
          onClick={openEdit}
        >
          <PencilLineIcon />
          {t('personalCenter.edit')}
        </Button>
      </header>

      {editing && (
        <FormDialog
          title={t('personalCenter.edit')}
          triggerId="personal-edit-profile"
          onClose={cancelEdit}
          onSubmit={save}
          busy={busy}
          disabled={!name.trim()}
          submitLabel={t('personalCenter.save')}
        >
          <div className="flex flex-wrap items-center gap-3">
            <input
              hidden
              type="file"
              ref={dialogPicker}
              accept="image/jpeg,image/png,image/webp"
              onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = '';
                if (file) void selectAvatar(file);
              }}
            />
            <UserAvatar name={name || userName} src={previewAvatar} className="size-14 text-base" />
            <Button variant="outline" className="pointer-fine:min-h-9" disabled={busy} onClick={() => dialogPicker.current?.click()}>
              {t('personalCenter.changeAvatar')}
            </Button>
            {previewAvatar ? (
              <Button variant="ghost" className="pointer-fine:min-h-9" disabled={busy} onClick={() => setAvatar('')}>
                {t('personalCenter.remove')}
              </Button>
            ) : null}
          </div>
          <Field id="personal-name" label={t('personalCenter.name')}>
            <Input
              id="personal-name"
              required
              maxLength={64}
              disabled={busy}
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
          </Field>
          <Field
            id="personal-signature"
            label={t('personalCenter.signature')}
            hint={<span className="tabular-nums">{Array.from(signature).length} / 120</span>}
          >
            <Textarea
              id="personal-signature"
              maxLength={120}
              rows={3}
              disabled={busy}
              value={signature}
              onChange={(event) => setSignature(event.target.value)}
            />
          </Field>
        </FormDialog>
      )}

      <dl>
        <div>
          <dt>{t('personalCenter.phone')}</dt>
          <dd>
            <span className="tabular-nums">{userPhone?.replace(/^(\d{3})\d{4}(\d{4})$/, '$1****$2') || '—'}</span>
            <Button
              id="personal-change-phone"
              variant="link"
              size="link"
              className="pointer-fine:min-h-8"
              disabled={editing || busy || !!security}
              onClick={() => setSecurity('phone')}
            >
              {t('personalCenter.changePhone')}
            </Button>
          </dd>
        </div>
      </dl>
      {security === 'phone' && (
        <PhoneForm
          enabled={phoneChangeEnabled}
          token={token}
          cancel={() => setSecurity(null)}
          onChanged={onCredentialsChanged}
        />
      )}

      <dl>
        <div>
          <dt>{t('personalCenter.loginPassword')}</dt>
          <dd>
            <Button
              id="personal-change-password"
              variant="link"
              size="link"
              className="pointer-fine:min-h-8"
              disabled={editing || busy || !!security}
              onClick={() => setSecurity('password')}
            >
              {t('personalCenter.changePassword')}
            </Button>
          </dd>
        </div>
      </dl>
      {security === 'password' && (
        <PasswordForm token={token} cancel={() => setSecurity(null)} onChanged={onCredentialsChanged} />
      )}
    </>
  );
}

function forceRelogin(token: string, onCredentialsChanged: () => void) {
  const auth = useAdminStore.getState();
  if (auth.token !== token) return;
  useTagsViewStore.getState().resetTags();
  auth.clearAuth();
  onCredentialsChanged();
}

function PasswordForm({
  token,
  cancel,
  onChanged,
}: {
  token: string;
  cancel: () => void;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [confirm, setConfirm] = useState('');
  const [busy, setBusy] = useState(false);
  const valid = Array.from(next.trim()).length >= 8 && new TextEncoder().encode(next).length <= 72 && current !== next;
  const mismatch = confirm.length > 0 && next !== confirm;

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || !valid || !current || confirm !== next) return;
    setBusy(true);
    try {
      await adminRequest('/api/v1/me/password', {
        method: 'PUT',
        token,
        body: { current_password: current, new_password: next },
      });
      toast.success(t('personalCenter.passwordChanged'));
      forceRelogin(token, onChanged);
    } catch (error) {
      if (useAdminStore.getState().token !== token) return;
      void toast.error(error instanceof Error ? error.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <FormDialog
      title={t('personalCenter.changePassword')}
      triggerId="personal-change-password"
      onClose={cancel}
      onSubmit={submit}
      busy={busy}
      disabled={!current || !valid || confirm !== next}
      submitLabel={t('personalCenter.save')}
    >
      <Field id="personal-current-password" label={t('personalCenter.password')}>
        <PasswordInput
          id="personal-current-password"
          autoComplete="current-password"
          disabled={busy}
          value={current}
          onChange={(event) => setCurrent(event.target.value)}
        />
      </Field>
      <Field id="personal-new-password" label={t('personalCenter.newPassword')} hint={t('personalCenter.passwordRule')}>
        <PasswordInput
          id="personal-new-password"
          autoComplete="new-password"
          disabled={busy}
          value={next}
          onChange={(event) => setNext(event.target.value)}
        />
      </Field>
      <Field
        id="personal-repeat-password"
        label={t('personalCenter.repeatPassword')}
        invalid={mismatch ? t('personalCenter.mismatch') : undefined}
      >
        <PasswordInput
          id="personal-repeat-password"
          autoComplete="new-password"
          aria-invalid={mismatch || undefined}
          disabled={busy}
          value={confirm}
          onChange={(event) => setConfirm(event.target.value)}
        />
      </Field>
      <p className="m-0 text-xs text-muted-foreground">{t('personalCenter.relogin')}</p>
    </FormDialog>
  );
}

function PhoneForm({
  enabled,
  token,
  cancel,
  onChanged,
}: {
  enabled: boolean;
  token: string;
  cancel: () => void;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [cooldown, setCooldown] = useState(0);
  const [busy, setBusy] = useState(false);
  const valid = /^1[3-9]\d{9}$/.test(phone);

  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = window.setTimeout(() => setCooldown((prev) => Math.max(0, prev - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [cooldown]);

  async function submit(send: boolean) {
    if (!enabled || busy || !valid) return;
    setBusy(true);
    try {
      if (send) {
        const sent = await adminRequest<{ cooldown_seconds: number }>('/api/v1/me/phone/code', {
          method: 'POST',
          token,
          body: { phone, password },
        });
        setCooldown(sent.cooldown_seconds || 60);
        setPassword('');
        void toast.success(t('personalCenter.sent'));
      } else {
        await adminRequest('/api/v1/me/phone', {
          method: 'PUT',
          token,
          body: { phone, code },
        });
        if (useAdminStore.getState().token !== token) return;
        void toast.success(t('personalCenter.changed'));
        forceRelogin(token, onChanged);
      }
    } catch (error) {
      if (useAdminStore.getState().token !== token) return;
      void toast.error(error instanceof Error ? error.message : t('common.actionFailed'));
    } finally {
      setBusy(false);
    }
  }

  if (!enabled) {
    return (
      <Dialog open onOpenChange={(open) => { if (!open) cancel(); }}>
        <DialogContent aria-describedby={undefined} className="w-[min(28rem,94vw)]">
          <div className="flex items-center justify-between gap-3">
            <DialogTitle>{t('personalCenter.changePhone')}</DialogTitle>
            <Button variant="ghost" size="icon" onClick={cancel} aria-label={t('common.close')}>
              <XIcon />
            </Button>
          </div>
          <p className="m-0 text-sm text-muted-foreground">{t('personalCenter.smsDisabled')}</p>
          <div className="flex justify-end">
            <Button variant="outline" className="min-w-24" onClick={cancel}>
              {t('common.cancel')}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    );
  }

  return (
    <FormDialog
      title={t('personalCenter.changePhone')}
      triggerId="personal-change-phone"
      onClose={cancel}
      onSubmit={(event) => {
        event.preventDefault();
        void submit(false);
      }}
      busy={busy}
      disabled={!valid || !/^\d{6}$/.test(code)}
      submitLabel={t('personalCenter.confirm')}
    >
      <p className="m-0 text-xs text-muted-foreground">{t('personalCenter.phoneHint')}</p>
      <Field id="personal-new-phone" label={t('personalCenter.newPhone')}>
        <Input
          id="personal-new-phone"
          type="tel"
          autoComplete="tel"
          maxLength={11}
          disabled={busy}
          value={phone}
          onChange={(event) => {
            setPhone(event.target.value);
            setCode('');
          }}
        />
      </Field>
      <Field id="personal-phone-password" label={t('personalCenter.password')}>
        <PasswordInput
          id="personal-phone-password"
          autoComplete="current-password"
          disabled={busy}
          value={password}
          onChange={(event) => setPassword(event.target.value)}
        />
      </Field>
      <Field id="personal-phone-code" label={t('personalCenter.code')}>
        <div className="flex flex-wrap items-center gap-2">
          <Input
            id="personal-phone-code"
            className="min-w-36 flex-1 tabular-nums"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={6}
            placeholder={t('personalCenter.code')}
            disabled={busy}
            value={code}
            onChange={(event) => setCode(event.target.value)}
          />
          <Button
            variant="outline"
            disabled={!valid || !password || busy || cooldown > 0}
            onClick={() => void submit(true)}
          >
            {cooldown > 0 ? t('personalCenter.remaining', { count: cooldown }) : t('personalCenter.send')}
          </Button>
        </div>
      </Field>
    </FormDialog>
  );
}
