import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Globe, LoaderCircle, Moon, QrCode, RefreshCw, Sun } from 'lucide-react';
import { motion } from 'motion/react';
import { QRCodeSVG } from 'qrcode.react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { toast } from 'sonner';
import { AdminApiError, adminRequest } from '@/api/client';
import { PaletteMenu } from '@/components/common/PaletteMenu';
import { Button } from '@/components/ui/button';
import { signedInNavigateOptions } from '@/router/search';
import {
  type AdminLoginResultDTO,
  type AdminProfileDTO,
  useAdminStore,
} from '@/stores/useAdminStore';
import { AuthField, PhoneField, SmsCodeField } from './AuthFields';
import { AuthLayout } from './AuthLayout';

interface PublicAuthConfigDTO {
  register_enabled: boolean;
  sms_login_enabled: boolean;
  wechat_login_enabled: boolean;
  wechat_web_configured?: boolean;
}

interface WeChatQrDTO {
  state: string;
  authorize_url: string;
  qr_text?: string;
  configured: boolean;
}

interface WeChatScanStatusDTO {
  state: string;
  status: 'pending' | 'authenticated' | 'bind_required' | 'expired';
  result?: {
    bound: boolean;
    login?: { access_token: string };
  };
}

export function LoginPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const search = useSearch({ from: '/login' });

  const token = useAdminStore((s) => s.token);
  const locale = useAdminStore((s) => s.locale);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const setLocale = useAdminStore((s) => s.setLocale);
  const toggleColorScheme = useAdminStore((s) => s.toggleColorScheme);
  const setSession = useAdminStore((s) => s.setSession);

  const [phoneTab, setPhoneTab] = useState<'password' | 'sms'>('password');
  const [wechatScanMode, setWechatScanMode] = useState(false);
  const [qrData, setQrData] = useState<WeChatQrDTO | null>(null);
  const [qrLoading, setQrLoading] = useState(false);
  const [qrExpired, setQrExpired] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [sendingSms, setSendingSms] = useState(false);
  const [smsCooldown, setSmsCooldown] = useState(0);
  const pendingRef = useRef(false);
  const [authConfig, setAuthConfig] = useState<PublicAuthConfigDTO>({
    register_enabled: true,
    sms_login_enabled: false,
    wechat_login_enabled: false,
    wechat_web_configured: false,
  });

  const redirectNav = useMemo(
    () => signedInNavigateOptions(search.redirect, '/dashboard'),
    [search.redirect],
  );

  useEffect(() => {
    void adminRequest<PublicAuthConfigDTO>('/api/v1/auth/public-config', {
      skipUnauthorizedHook: true,
    })
      .then((cfg) => setAuthConfig(cfg))
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    if (smsCooldown <= 0) return;
    const timer = window.setTimeout(() => setSmsCooldown((c) => Math.max(0, c - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [smsCooldown]);

  const wechatAvailable =
    authConfig.wechat_web_configured !== undefined
      ? Boolean(authConfig.wechat_web_configured)
      : Boolean(authConfig.wechat_login_enabled);
  const showWeChatView = wechatAvailable && wechatScanMode;

  const loadWeChatQr = useCallback(async () => {
    setQrLoading(true);
    setQrExpired(false);
    try {
      const qr = await adminRequest<WeChatQrDTO>('/api/v1/auth/wechat/qrcode', {
        skipUnauthorizedHook: true,
      });
      setQrData(qr);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('auth.qrUnavailable'));
    } finally {
      setQrLoading(false);
    }
  }, [t]);

  useEffect(() => {
    if (showWeChatView && !qrData && !qrLoading) {
      void loadWeChatQr();
    }
  }, [loadWeChatQr, qrData, qrLoading, showWeChatView]);

  useEffect(() => {
    if (!showWeChatView || !qrData?.state || qrExpired) return;
    const stateToken = qrData.state;
    const timer = window.setInterval(() => {
      void adminRequest<WeChatScanStatusDTO>(
        `/api/v1/auth/wechat/status?state=${encodeURIComponent(stateToken)}`,
        { skipUnauthorizedHook: true },
      )
        .then(async (st) => {
          if (st.status === 'authenticated' && st.result?.login?.access_token) {
            try {
              const profile = await adminRequest<AdminProfileDTO>('/admin/api/v1/auth/me', {
                token: st.result.login.access_token,
                skipUnauthorizedHook: true,
              });
              setSession(st.result.login.access_token, profile);
              toast.success(t('auth.loginSuccess', { name: profile.name }));
              void navigate({ ...redirectNav, replace: true });
            } catch (err) {
              toast.error(err instanceof Error ? err.message : t('auth.roleBlocked'));
              setWechatScanMode(false);
            }
          } else if (st.status === 'bind_required') {
            toast.error(t('auth.wechatUnbound'));
            setWechatScanMode(false);
          } else if (st.status === 'expired') {
            setQrExpired(true);
          }
        })
        .catch(() => undefined);
    }, 2000);
    return () => window.clearInterval(timer);
  }, [navigate, qrData?.state, qrExpired, redirectNav, setSession, showWeChatView, t]);

  useEffect(() => {
    if (token) {
      void navigate({ ...redirectNav, replace: true });
    }
  }, [navigate, redirectNav, token]);

  if (token) {
    return null;
  }

  const controls = (
    <div className="flex items-center gap-0.5">
      <Button
        variant="ghost"
        className="rounded-lg px-2.5"
        aria-label={t('common.switchLang')}
        onClick={() => setLocale(locale === 'zh-CN' ? 'en-US' : 'zh-CN')}
      >
        <Globe aria-hidden="true" />
        {locale === 'zh-CN' ? 'EN' : '中文'}
      </Button>
      <PaletteMenu />
      <Button
        variant="ghost"
        size="icon"
        className="rounded-lg"
        aria-label={t('common.switchTheme')}
        onClick={toggleColorScheme}
      >
        {colorScheme === 'light' ? <Moon aria-hidden="true" /> : <Sun aria-hidden="true" />}
      </Button>
    </div>
  );

  async function sendSms(form: HTMLFormElement | null) {
    const field = form?.elements.namedItem('phone');
    if (!(field instanceof HTMLInputElement) || !field.reportValidity() || sendingSms || smsCooldown > 0) return;
    const phone = field.value.trim();
    setSendingSms(true);
    try {
      const res = await adminRequest<{ cooldown_seconds: number }>('/api/v1/auth/sms/send', {
        method: 'POST',
        body: { phone },
        skipUnauthorizedHook: true,
      });
      setSmsCooldown(res.cooldown_seconds || 60);
      toast.success(t('auth.smsSent'));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
    } finally {
      setSendingSms(false);
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pendingRef.current) return;
    const data = new FormData(event.currentTarget);
    const phone = String(data.get('phone') ?? '').trim();
    const isSms = phoneTab === 'sms' && authConfig.sms_login_enabled;

    pendingRef.current = true;
    setSubmitting(true);
    try {
      if (isSms) {
        const code = String(data.get('smsCode') ?? '').trim();
        const res = await adminRequest<{ access_token: string }>('/api/v1/auth/login/sms', {
          method: 'POST',
          body: { phone, code, locale },
          skipUnauthorizedHook: true,
        });
        const profile = await adminRequest<AdminProfileDTO>('/admin/api/v1/auth/me', {
          token: res.access_token,
          skipUnauthorizedHook: true,
        });
        setSession(res.access_token, profile);
        toast.success(t('auth.loginSuccess', { name: profile.name }));
        void navigate({ ...redirectNav, replace: true });
      } else {
        const password = String(data.get('password') ?? '');
        const res = await adminRequest<AdminLoginResultDTO>('/admin/api/v1/auth/login', {
          method: 'POST',
          body: { phone, password },
          skipUnauthorizedHook: true,
        });
        setSession(res.access_token, res.admin);
        toast.success(t('auth.loginSuccess', { name: res.admin.name }));
        void navigate({ ...redirectNav, replace: true });
      }
    } catch (err) {
      if (
        err instanceof AdminApiError &&
        err.status === 403 &&
        (err.code === 'ADMIN_ACCESS_DENIED' || err.code === 'FORBIDDEN')
      ) {
        toast.error(t('auth.roleBlocked'));
      } else {
        toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
      }
    } finally {
      pendingRef.current = false;
      setSubmitting(false);
    }
  }

  if (showWeChatView) {
    return (
      <AuthLayout controls={controls}>
        <section className="grid justify-items-center gap-4 text-center">
          <h1 className="m-0 text-2xl font-semibold">{t('auth.wechatTitle')}</h1>
          <span className="text-sm text-muted-foreground">{t('auth.wechatSub')}</span>
          <div className="grid size-56 place-items-center rounded-2xl border border-solid border-border bg-muted p-3 text-muted-foreground">
            {qrLoading ? (
              <LoaderCircle className="size-6 text-primary motion-safe:animate-spin" />
            ) : qrData?.qr_text && !qrExpired ? (
              <QRCodeSVG value={qrData.qr_text} size={184} marginSize={2} className="rounded-lg bg-white p-1" />
            ) : qrData?.authorize_url && !qrExpired ? (
              <iframe
                title={t('auth.wechatTitle')}
                src={qrData.authorize_url}
                scrolling="no"
                className="size-[184px] overflow-hidden rounded-lg border-0 bg-white"
              />
            ) : (
              <span className="px-3 text-xs text-muted-foreground">
                {qrExpired ? t('auth.qrExpired') : t('auth.qrUnavailable')}
              </span>
            )}
          </div>
          <Button variant="outline" className="h-11 w-full rounded-xl pointer-fine:h-10.5" onClick={() => void loadWeChatQr()}>
            <RefreshCw aria-hidden="true" />
            {t('auth.refreshQr')}
          </Button>
          <Button
            variant="ghost"
            className="h-11 w-full rounded-xl pointer-fine:h-10.5"
            onClick={() => setWechatScanMode(false)}
          >
            {t('auth.tabPassword')}
          </Button>
        </section>
      </AuthLayout>
    );
  }

  const isSms = phoneTab === 'sms' && authConfig.sms_login_enabled;

  return (
    <AuthLayout controls={controls}>
      <div className="mb-6">
        <h1 className="m-0 text-[1.625rem] leading-[1.24] font-semibold tracking-[-0.025em] sm:text-[1.75rem]">
          {t('auth.welcomeTitle')}
        </h1>
        <p className="mt-2 mb-0 text-sm leading-relaxed text-muted-foreground">{t('auth.welcomeSub')}</p>
      </div>

      {authConfig.sms_login_enabled && (
        <div className="auth-tabs" role="group" aria-label={t('auth.welcomeTitle')}>
          {(['password', 'sms'] as const).map((tab) => {
            const activeTab = phoneTab === tab;
            return (
              <button
                key={tab}
                type="button"
                className="auth-tab"
                disabled={submitting || sendingSms}
                aria-pressed={activeTab}
                onClick={() => setPhoneTab(tab)}
              >
                {activeTab && (
                  <motion.span
                    layoutId="halo-auth-tab-pill"
                    transition={{ type: 'spring', stiffness: 520, damping: 40 }}
                    className="auth-tab-pill"
                  />
                )}
                <span className="relative z-1">{t(tab === 'password' ? 'auth.tabPassword' : 'auth.tabSms')}</span>
              </button>
            );
          })}
        </div>
      )}

      <form className="grid w-full gap-4.5" onSubmit={(e) => void handleSubmit(e)}>
        <PhoneField />
        {isSms ? (
          <SmsCodeField
            countdown={smsCooldown}
            sending={sendingSms}
            disabled={submitting}
            onSend={(form) => void sendSms(form)}
          />
        ) : (
          <AuthField
            name="password"
            type="password"
            label={t('auth.passwordLabel')}
            placeholder={t('auth.passwordPlaceholder')}
            autoComplete="current-password"
          />
        )}

        <Button
          type="submit"
          className="mt-1.5 h-11 w-full rounded-xl text-[0.90625rem] font-medium pointer-fine:h-10.5 pointer-fine:min-h-10.5"
          disabled={submitting || sendingSms}
          aria-busy={submitting}
        >
          {submitting && <LoaderCircle className="motion-safe:animate-spin" aria-hidden="true" />}
          {t('auth.loginBtn')}
        </Button>
      </form>

      {wechatAvailable && (
        <Button
          variant="outline"
          className="mt-3 h-11 w-full rounded-xl text-sm pointer-fine:h-10.5 pointer-fine:min-h-10.5"
          disabled={submitting || sendingSms}
          onClick={() => setWechatScanMode(true)}
        >
          <QrCode aria-hidden="true" />
          {t('auth.tabWechat')}
        </Button>
      )}
    </AuthLayout>
  );
}
