import { useCallback, useEffect, useState, type CSSProperties, type FormEvent } from 'react';
import {
  ArrowUpCircle,
  CircleAlert,
  ExternalLink,
  Eye,
  EyeOff,
  Globe,
  LoaderCircle,
  Moon,
  RefreshCw,
  Sun,
} from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { useThemeStore } from '@workbench/stores/use-theme-store';
import { formatComputeAmount, toDecimal } from '../../../shared/billingDisplay';
import type { HaloWindowBridgeState } from '../commercial/registerHaloCommercial';
import {
  type HaloWeChatQrPayload,
  useHaloCommercialStore,
} from '../commercial/useHaloCommercialStore';
import { HaloLogoMark, HaloWindowControls } from '../layout/HaloLayout';
import type { HaloRendererUpdateStatus } from '../layout/HaloUpdateModal';
import { HaloQrCornerSwitch } from './HaloQrCornerSwitch';

const DRAG_REGION_STYLE = { WebkitAppRegion: 'drag' } as CSSProperties;
const NO_DRAG_REGION_STYLE = { WebkitAppRegion: 'no-drag' } as CSSProperties;

const PREFERRED_AUTH_VIEW_KEY = 'halocanvas_preferred_auth_view';

type AuthPage = 'login' | 'register';
type LoginMethod = 'password' | 'sms';

const VALID_PHONE_PATTERN = /^(1\d{10}|\+[1-9]\d{6,14})$/;

const FIELD_SHELL_CLASS =
  'flex h-11 w-full items-center gap-2.5 rounded-xl border border-border/80 bg-foreground/[0.025] px-3.5 text-sm transition-colors focus-within:border-foreground/40 focus-within:bg-foreground/[0.045] dark:border-white/[0.09] dark:bg-white/[0.025] dark:focus-within:border-white/[0.24] dark:focus-within:bg-white/[0.045]';

export function HaloAuthGate({
  hasDesktopWindowControls,
  winState,
  onWindowStateChange,
  updateStatus,
  onOpenUpdate,
}: {
  hasDesktopWindowControls: boolean;
  winState: HaloWindowBridgeState;
  onWindowStateChange: (next: HaloWindowBridgeState) => void;
  updateStatus?: HaloRendererUpdateStatus | null;
  onOpenUpdate?: () => void;
}) {
  const locale = useHaloCommercialStore((s) => s.locale);
  const cloudReachable = useHaloCommercialStore((s) => s.cloudReachable);
  const authConfig = useHaloCommercialStore((s) => s.authConfig);
  const hydrate = useHaloCommercialStore((s) => s.hydrate);
  const toggleLocale = useHaloCommercialStore((s) => s.toggleLocale);
  const login = useHaloCommercialStore((s) => s.login);
  const register = useHaloCommercialStore((s) => s.register);
  const sendSmsCode = useHaloCommercialStore((s) => s.sendSmsCode);
  const loginBySms = useHaloCommercialStore((s) => s.loginBySms);
  const fetchWeChatQrPayload = useHaloCommercialStore((s) => s.fetchWeChatQrPayload);
  const pollWeChatStatus = useHaloCommercialStore((s) => s.pollWeChatStatus);
  const bindWeChatPhone = useHaloCommercialStore((s) => s.bindWeChatPhone);

  const theme = useThemeStore((s) => s.theme);
  const setTheme = useThemeStore((s) => s.setTheme);

  const [authPage, setAuthPage] = useState<AuthPage>('login');
  const [loginMethod, setLoginMethod] = useState<LoginMethod>('password');
  const [wechatQrMode, setWechatQrMode] = useState(() => {
    try {
      return localStorage.getItem(PREFERRED_AUTH_VIEW_KEY) === 'qr';
    } catch {
      return false;
    }
  });
  const [qrPayload, setQrPayload] = useState<HaloWeChatQrPayload | null>(null);
  const [qrExpired, setQrExpired] = useState(false);
  const [loadingQr, setLoadingQr] = useState(false);
  const [qrError, setQrError] = useState('');
  const [pendingBindTicket, setPendingBindTicket] = useState<string | null>(null);
  const [pendingWechatNick, setPendingWechatNick] = useState('');

  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [nickname, setNickname] = useState('');
  const [smsCode, setSmsCode] = useState('');
  const [smsCooldown, setSmsCooldown] = useState(0);
  const [busy, setBusy] = useState(false);
  const [retrying, setRetrying] = useState(false);

  useEffect(() => {
    if (smsCooldown <= 0) return;
    const timer = window.setTimeout(() => setSmsCooldown((prev) => Math.max(0, prev - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [smsCooldown]);

  const wechatEnabled = Boolean(authConfig.wechat_login_enabled);
  const registerEnabled = Boolean(authConfig.register_enabled);
  const smsEnabled = Boolean(authConfig.sms_login_enabled);
  const activePage: AuthPage = authPage === 'register' && registerEnabled ? 'register' : 'login';
  const showWeChatView = activePage === 'login' && wechatEnabled && wechatQrMode;

  const switchToPage = (nextPage: AuthPage) => {
    setAuthPage(nextPage);
    setWechatQrMode(false);
    setPendingBindTicket(null);
    setPassword('');
    setConfirmPassword('');
    setSmsCode('');
  };

  const toggleWeChatCorner = () => {
    const next = !showWeChatView;
    setWechatQrMode(next);
    setPendingBindTicket(null);
    try {
      localStorage.setItem(PREFERRED_AUTH_VIEW_KEY, next ? 'qr' : 'account');
    } catch {
      // ignore storage errors
    }
  };

  const availableLoginMethods: Array<{ id: LoginMethod; label: string }> = [
    { id: 'password', label: locale === 'en-US' ? 'Password' : '密码登录' },
    ...(smsEnabled
      ? [{ id: 'sms' as const, label: locale === 'en-US' ? 'SMS Code' : '短信登录' }]
      : []),
  ];

  const activeLoginMethod: LoginMethod =
    loginMethod === 'sms' && smsEnabled ? 'sms' : 'password';

  const loadWeChatQr = useCallback(async () => {
    setLoadingQr(true);
    setQrError('');
    setQrExpired(false);
    setPendingBindTicket(null);
    try {
      const payload = await fetchWeChatQrPayload();
      setQrPayload(payload);
    } catch (err) {
      setQrError(err instanceof Error ? err.message : '获取微信登录二维码失败');
    } finally {
      setLoadingQr(false);
    }
  }, [fetchWeChatQrPayload]);

  useEffect(() => {
    if (showWeChatView && !qrPayload && !loadingQr && !pendingBindTicket) {
      void loadWeChatQr();
    }
  }, [loadWeChatQr, loadingQr, pendingBindTicket, qrPayload, showWeChatView]);

  // Poll WeChat QR `state` every 2s while QR stage is active (cleaned up strictly on unmount/switch)
  useEffect(() => {
    if (!showWeChatView || !qrPayload?.state || qrExpired || pendingBindTicket) return;
    const stateToken = qrPayload.state;
    const timer = window.setInterval(() => {
      void pollWeChatStatus(stateToken)
        .then((res) => {
          if (res.status === 'authenticated') {
            toast.success(locale === 'en-US' ? 'Signed in via WeChat' : '微信扫码登录成功');
          } else if (res.status === 'bind_required' && res.bind_ticket) {
            setPendingBindTicket(res.bind_ticket);
            setPendingWechatNick(res.nickname || '');
            toast.info(
              locale === 'en-US'
                ? 'First-time WeChat login: please bind your phone number'
                : '首次微信登录，请绑定手机号完成开通',
            );
          } else if (res.status === 'expired') {
            setQrExpired(true);
          }
        })
        .catch(() => undefined);
    }, 2000);
    return () => window.clearInterval(timer);
  }, [locale, pendingBindTicket, pollWeChatStatus, qrExpired, qrPayload?.state, showWeChatView]);

  const headingText = showWeChatView
    ? pendingBindTicket
      ? locale === 'en-US'
        ? 'Bind Phone Number'
        : '绑定手机账号'
      : locale === 'en-US'
        ? 'WeChat QR Login'
        : '微信扫码登录'
    : activePage === 'register'
      ? locale === 'en-US'
        ? 'Create HaloCanvas Account'
        : '注册哈喽画布账号'
      : locale === 'en-US'
        ? 'Sign in to HaloCanvas'
        : '登录哈喽画布';

  const handleWeChatBindSubmit = async (event: FormEvent) => {
    event.preventDefault();
    if (!pendingBindTicket) return;
    const trimmedPhone = phone.trim();
    if (!VALID_PHONE_PATTERN.test(trimmedPhone)) {
      toast.error(
        locale === 'en-US'
          ? 'Please enter a valid mobile phone number'
          : '请输入有效的手机号码（如 11 位中国大陆手机号）',
      );
      return;
    }
    if (password.length < 6) {
      toast.error(
        locale === 'en-US' ? 'Password must be at least 6 characters' : '登录密码至少需要 6 位',
      );
      return;
    }
    setBusy(true);
    try {
      await bindWeChatPhone({
        bind_ticket: pendingBindTicket,
        phone: trimmedPhone,
        password,
        nickname: pendingWechatNick || undefined,
      });
      toast.success(locale === 'en-US' ? 'WeChat bound & signed in' : '微信绑定成功，已登录');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleSendSmsCode = async () => {
    const trimmedPhone = phone.trim();
    if (!VALID_PHONE_PATTERN.test(trimmedPhone)) {
      toast.error(
        locale === 'en-US'
          ? 'Please enter a valid mobile phone number'
          : '请输入有效的手机号码（如 11 位中国大陆手机号）',
      );
      return;
    }
    setBusy(true);
    try {
      const sec = await sendSmsCode(trimmedPhone);
      setSmsCooldown(sec || 60);
      toast.success(
        locale === 'en-US'
          ? 'Verification code sent'
          : `验证码已发送（${sec || 60} 秒后可重发）`,
      );
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    const trimmedPhone = phone.trim();
    if (!trimmedPhone) {
      toast.error(locale === 'en-US' ? 'Please enter your phone number' : '请输入 11 位手机号');
      return;
    }
    if (!VALID_PHONE_PATTERN.test(trimmedPhone)) {
      toast.error(
        locale === 'en-US'
          ? 'Please enter a valid mobile phone number'
          : '请输入有效的手机号码（如 11 位中国大陆手机号）',
      );
      return;
    }

    if (activePage === 'register') {
      if (smsEnabled && !smsCode.trim()) {
        toast.error(
          locale === 'en-US' ? 'Please enter the SMS verification code' : '请输入短信验证码',
        );
        return;
      }
      if (password.length < 6) {
        toast.error(
          locale === 'en-US' ? 'Password must be at least 6 characters' : '登录密码至少需要 6 位',
        );
        return;
      }
      if (password !== confirmPassword) {
        toast.error(locale === 'en-US' ? 'Passwords do not match' : '两次输入的密码不一致');
        return;
      }
    } else if (activeLoginMethod === 'password' && !password) {
      toast.error(locale === 'en-US' ? 'Please enter your password' : '请输入登录密码');
      return;
    } else if (activeLoginMethod === 'sms' && !smsCode.trim()) {
      toast.error(
        locale === 'en-US' ? 'Please enter the SMS verification code' : '请输入短信验证码',
      );
      return;
    }

    setBusy(true);
    try {
      if (activePage === 'register') {
        await register({
          phone: trimmedPhone,
          password,
          nickname: nickname.trim() || undefined,
          sms_code: smsEnabled ? smsCode.trim() : undefined,
        });
        const afterSt = useHaloCommercialStore.getState();
        const hasWelcome = toDecimal(afterSt.availableYuan).gt(0);
        const welcomeLabel = formatComputeAmount(afterSt.availableYuan, afterSt.billingDisplay, locale);
        toast.success(
          hasWelcome
            ? locale === 'en-US'
              ? `Account created with ${welcomeLabel} welcome balance`
              : `注册成功，已赠送 ${welcomeLabel} 体验算力`
            : locale === 'en-US'
              ? 'Account created'
              : '注册成功',
        );
      } else if (activeLoginMethod === 'password') {
        await login(trimmedPhone, password);
        toast.success(locale === 'en-US' ? 'Signed in' : '登录成功');
      } else {
        await loginBySms(trimmedPhone, smsCode.trim());
        toast.success(locale === 'en-US' ? 'Signed in' : '登录成功');
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="relative flex h-dvh flex-col overflow-hidden bg-background text-foreground select-none">
      {/* Radial-Vignetted Infinite Canvas Dot Stage + Subtle Monochrome Overhead Spotlight */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 bg-[radial-gradient(#d6d3d1_1px,transparent_1px)] [background-size:18px_18px] [mask-image:radial-gradient(ellipse_64%_58%_at_50%_48%,#000_25%,transparent_100%)] dark:bg-[radial-gradient(rgba(250,250,249,0.13)_1px,transparent_1px)]"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 bg-[radial-gradient(560px_circle_at_50%_18%,rgba(0,0,0,0.025),transparent_70%)] dark:bg-[radial-gradient(560px_circle_at_50%_14%,rgba(255,255,255,0.045),transparent_70%)]"
      />

      {/* Seamless Frameless Top Bar */}
      <header
        style={DRAG_REGION_STYLE}
        className="relative z-10 flex h-11 shrink-0 items-center justify-between pl-4 pr-0"
      >
        <div className="inline-flex items-center gap-2 text-sm font-semibold tracking-tight text-foreground/85">
          <HaloLogoMark size={19} />
          <span>{locale === 'en-US' ? 'HaloCanvas' : '哈喽画布'}</span>
        </div>

        <div className="flex items-center" style={NO_DRAG_REGION_STYLE}>
          <div className="flex items-center gap-0.5 pr-1.5">
            {onOpenUpdate ? (
              updateStatus?.hasUpdate ? (
                <button
                  type="button"
                  onClick={onOpenUpdate}
                  className="mr-1 inline-flex h-7 cursor-pointer items-center gap-1 rounded-full border border-border bg-foreground/[0.04] px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-foreground/[0.08]"
                >
                  <ArrowUpCircle className="size-3.5 text-amber-600 dark:text-amber-400" />
                  <span>
                    {locale === 'en-US'
                      ? `Update v${updateStatus.latestRelease?.version}`
                      : `发现新版本 v${updateStatus.latestRelease?.version}`}
                  </span>
                </button>
              ) : (
                <button
                  type="button"
                  onClick={onOpenUpdate}
                  aria-label={locale === 'en-US' ? 'Check Updates' : '检查版本更新'}
                  title={locale === 'en-US' ? 'Check Updates' : '检查版本更新'}
                  className="grid size-8 cursor-pointer place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
                >
                  <RefreshCw className="size-3.5" />
                </button>
              )
            ) : null}
            <button
              type="button"
              onClick={() => void toggleLocale()}
              aria-label="切换语言"
              title="切换语言"
              className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-xs text-muted-foreground transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
            >
              <Globe className="size-3.5" />
              <span>{locale === 'zh-CN' ? 'EN' : '中'}</span>
            </button>
            <button
              type="button"
              onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
              aria-label="切换明暗外观"
              title="切换明暗外观"
              className="grid size-8 cursor-pointer place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
            >
              {theme === 'dark' ? <Sun className="size-3.5" /> : <Moon className="size-3.5" />}
            </button>
          </div>
          {hasDesktopWindowControls && !winState.isFullScreen ? (
            <HaloWindowControls
              borderless
              isMaximized={winState.isMaximized}
              onStateChange={onWindowStateChange}
            />
          ) : null}
        </div>
      </header>

      {/* Main Centered Studio Auth Card */}
      <main className="relative z-10 flex min-h-0 flex-1 items-center justify-center overflow-y-auto px-6 pb-8">
        <div className="relative w-full max-w-[404px] overflow-hidden rounded-[24px] border border-border/80 bg-card/95 px-8 py-9 shadow-[0_20px_50px_-16px_rgba(0,0,0,0.08)] backdrop-blur-xl dark:border-white/[0.08] dark:bg-[#161618]/95 dark:shadow-[0_1px_0_0_rgba(255,255,255,0.06)_inset,0_28px_70px_-16px_rgba(0,0,0,0.65)]">
          {/* Tier-1 SaaS Top-Right Half-QR + Dog-Ear Page-Curl Switcher (only shown on Login page when WeChat Login is enabled) */}
          {wechatEnabled && activePage === 'login' ? (
            <HaloQrCornerSwitch
              qrActive={showWeChatView}
              label={
                showWeChatView
                  ? locale === 'en-US'
                    ? 'Password'
                    : '密码登录'
                  : locale === 'en-US'
                    ? 'WeChat QR'
                    : '微信扫码'
              }
              ariaLabel={showWeChatView ? '切换为账号密码登录' : '切换为微信扫码登录'}
              onToggle={toggleWeChatCorner}
            />
          ) : null}

          {/* External Brand Emblem & Page Title */}
          <div className="flex flex-col items-center text-center">
            <HaloLogoMark size={46} />
            <h1 className="mt-3.5 text-[20px] font-semibold tracking-[-0.02em]">{headingText}</h1>
            {activePage === 'register' ? (
              <p className="mt-1 text-xs text-muted-foreground">
                {locale === 'en-US'
                  ? 'Set up your phone account to enter the workspace'
                  : '使用手机号创建你的独立创作账号'}
              </p>
            ) : null}
          </div>

          {!cloudReachable ? (
            <div
              role="alert"
              className="mt-6 flex items-center justify-between gap-2 rounded-xl border border-red-500/25 bg-red-500/[0.06] px-3.5 py-2.5 text-xs text-red-600 dark:text-red-400"
            >
              <span className="inline-flex items-center gap-2">
                <CircleAlert className="size-3.5 shrink-0" />
                <span>无法连接后端服务</span>
              </span>
              <button
                type="button"
                disabled={retrying}
                onClick={async () => {
                  setRetrying(true);
                  try {
                    await hydrate();
                  } finally {
                    setRetrying(false);
                  }
                }}
                className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-2 py-0.5 font-medium hover:bg-red-500/10"
              >
                <RefreshCw className={cn('size-3', retrying && 'animate-spin')} />
                <span>重试</span>
              </button>
            </div>
          ) : null}

          {showWeChatView ? (
            pendingBindTicket ? (
              /* First-time WeChat scan -> Bind Phone PK */
              <form className="mt-6 space-y-4" onSubmit={(e) => void handleWeChatBindSubmit(e)}>
                <div className="rounded-xl border border-border/70 bg-foreground/[0.03] px-3.5 py-2.5 text-xs text-muted-foreground">
                  {pendingWechatNick
                    ? `微信「${pendingWechatNick}」已确认授权，输入手机号即可关联已有账号或自动完成注册。`
                    : '微信扫码已确认，输入手机号即可关联已有账号或自动完成注册。'}
                </div>

                <div className="space-y-1.5">
                  <label htmlFor="halo-bind-phone" className="block text-[13px] font-medium text-foreground/90">
                    {locale === 'en-US' ? 'Phone Number' : '手机号码'}
                  </label>
                  <div className={FIELD_SHELL_CLASS}>
                    <input
                      id="halo-bind-phone"
                      type="tel"
                      placeholder={locale === 'en-US' ? '11-digit phone number' : '请输入 11 位手机号'}
                      value={phone}
                      onChange={(e) => setPhone(e.target.value)}
                      className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                    />
                  </div>
                </div>

                <div className="space-y-1.5">
                  <label htmlFor="halo-bind-pwd" className="block text-[13px] font-medium text-foreground/90">
                    {locale === 'en-US' ? 'Account Password' : '验证或设置密码'}
                  </label>
                  <div className={FIELD_SHELL_CLASS}>
                    <input
                      id="halo-bind-pwd"
                      type={showPassword ? 'text' : 'password'}
                      placeholder={locale === 'en-US' ? 'At least 6 characters' : '已有账号填原密码，新号设 6 位以上密码'}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      onClick={() => setShowPassword((prev) => !prev)}
                      className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-lg text-muted-foreground/70 hover:bg-foreground/[0.06] hover:text-foreground"
                    >
                      {showPassword ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                    </button>
                  </div>
                </div>

                <div className="flex gap-2.5 pt-1">
                  <Button
                    type="button"
                    variant="outline"
                    className="h-11 rounded-xl px-4 text-sm"
                    onClick={() => {
                      setPendingBindTicket(null);
                      void loadWeChatQr();
                    }}
                  >
                    返回重扫
                  </Button>
                  <Button
                    type="submit"
                    disabled={busy || !cloudReachable}
                    className="h-11 flex-1 rounded-xl text-sm font-medium"
                  >
                    {busy ? '正在绑定…' : '绑定并进入画布'}
                  </Button>
                </div>
              </form>
            ) : (
              /* WeChat QR Scan Stage */
              <div className="mt-7 flex flex-col items-center">
                <div className="relative grid size-[204px] place-items-center overflow-hidden rounded-2xl border border-border/80 bg-white p-3 text-zinc-900 shadow-xs">
                  {loadingQr ? (
                    <div className="flex flex-col items-center gap-2 text-xs text-zinc-500">
                      <LoaderCircle className="size-5 animate-spin" />
                      <span>正在生成安全二维码…</span>
                    </div>
                  ) : qrError ? (
                    <div className="flex flex-col items-center gap-2.5 px-4 text-center text-xs text-zinc-600">
                      <span>{qrError}</span>
                      <Button type="button" size="xs" variant="outline" onClick={() => void loadWeChatQr()}>
                        <RefreshCw className="size-3" />
                        重试
                      </Button>
                    </div>
                  ) : qrPayload ? (
                    <iframe
                      src={qrPayload.authorize_url}
                      title="微信扫码登录"
                      scrolling="no"
                      className="size-[184px] overflow-hidden rounded-lg border-0"
                    />
                  ) : null}

                  {qrExpired ? (
                    <div className="absolute inset-0 flex flex-col items-center justify-center gap-2.5 bg-white/92 backdrop-blur-[2px]">
                      <span className="text-xs font-medium text-zinc-700">二维码已过期</span>
                      <Button type="button" size="xs" onClick={() => void loadWeChatQr()}>
                        <RefreshCw className="size-3" />
                        点击刷新
                      </Button>
                    </div>
                  ) : null}
                </div>

                <p className="mt-3.5 text-xs text-muted-foreground">
                  {locale === 'en-US'
                    ? 'Open WeChat on your phone and scan to sign in'
                    : '请使用手机微信扫一扫安全登录'}
                </p>

                <div className="mt-2.5 flex items-center gap-3 text-xs text-muted-foreground">
                  <button
                    type="button"
                    onClick={() => void loadWeChatQr()}
                    className="inline-flex cursor-pointer items-center gap-1 transition-colors hover:text-foreground"
                  >
                    <RefreshCw className="size-3" />
                    <span>{locale === 'en-US' ? 'Refresh QR' : '刷新二维码'}</span>
                  </button>
                  {qrPayload?.authorize_url ? (
                    <>
                      <span className="opacity-35">·</span>
                      <button
                        type="button"
                        onClick={() =>
                          window.open(qrPayload.authorize_url, '_blank', 'noopener,noreferrer')
                        }
                        className="inline-flex cursor-pointer items-center gap-1 transition-colors hover:text-foreground"
                      >
                        <ExternalLink className="size-3" />
                        <span>浏览器打开</span>
                      </button>
                    </>
                  ) : null}
                </div>
              </div>
            )
          ) : activePage === 'register' ? (
            /* Dedicated Standalone Account Registration View */
            <>
              <form className="mt-6 space-y-3.5" onSubmit={(e) => void handleSubmit(e)}>
                <div className="space-y-1.5">
                  <label htmlFor="halo-reg-phone" className="block text-[13px] font-medium text-foreground/90">
                    {locale === 'en-US' ? 'Phone Number' : '手机号码'}
                  </label>
                  <div className={FIELD_SHELL_CLASS}>
                    <input
                      id="halo-reg-phone"
                      type="tel"
                      autoComplete="tel"
                      placeholder={locale === 'en-US' ? '11-digit phone number' : '请输入 11 位手机号'}
                      value={phone}
                      onChange={(e) => setPhone(e.target.value)}
                      className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                    />
                  </div>
                </div>

                {smsEnabled ? (
                  <div className="space-y-1.5">
                    <label htmlFor="halo-reg-sms" className="block text-[13px] font-medium text-foreground/90">
                      {locale === 'en-US' ? 'SMS Verification Code' : '短信验证码'}
                    </label>
                    <div className="flex gap-2">
                      <div className={cn(FIELD_SHELL_CLASS, 'flex-1')}>
                        <input
                          id="halo-reg-sms"
                          type="text"
                          inputMode="numeric"
                          placeholder={locale === 'en-US' ? '6-digit code' : '请输入 6 位验证码'}
                          value={smsCode}
                          onChange={(e) => setSmsCode(e.target.value)}
                          className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                        />
                      </div>
                      <Button
                        type="button"
                        variant="outline"
                        className="h-11 shrink-0 rounded-xl px-3.5 text-xs tabular-nums"
                        disabled={busy || smsCooldown > 0 || !phone.trim() || !cloudReachable}
                        onClick={() => void handleSendSmsCode()}
                      >
                        {smsCooldown > 0
                          ? `${smsCooldown}s`
                          : locale === 'en-US'
                            ? 'Send Code'
                            : '获取验证码'}
                      </Button>
                    </div>
                  </div>
                ) : null}

                <div className="space-y-1.5">
                  <label htmlFor="halo-reg-nickname" className="block text-[13px] font-medium text-foreground/90">
                    {locale === 'en-US' ? 'Nickname (Optional)' : '创作者昵称（选填）'}
                  </label>
                  <div className={FIELD_SHELL_CLASS}>
                    <input
                      id="halo-reg-nickname"
                      type="text"
                      placeholder={locale === 'en-US' ? 'Studio nickname' : '请输入创作者昵称'}
                      value={nickname}
                      onChange={(e) => setNickname(e.target.value)}
                      className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                    />
                  </div>
                </div>

                <div className="space-y-1.5">
                  <label htmlFor="halo-reg-password" className="block text-[13px] font-medium text-foreground/90">
                    {locale === 'en-US' ? 'Set Password' : '设置密码'}
                  </label>
                  <div className={FIELD_SHELL_CLASS}>
                    <input
                      id="halo-reg-password"
                      type={showPassword ? 'text' : 'password'}
                      autoComplete="new-password"
                      placeholder={locale === 'en-US' ? 'At least 6 characters' : '请设置至少 6 位登录密码'}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      aria-label={showPassword ? '隐藏密码' : '显示密码'}
                      onClick={() => setShowPassword((prev) => !prev)}
                      className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-lg text-muted-foreground/70 transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
                    >
                      {showPassword ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                    </button>
                  </div>
                </div>

                <div className="space-y-1.5">
                  <label
                    htmlFor="halo-reg-confirm-password"
                    className="block text-[13px] font-medium text-foreground/90"
                  >
                    {locale === 'en-US' ? 'Confirm Password' : '确认密码'}
                  </label>
                  <div className={FIELD_SHELL_CLASS}>
                    <input
                      id="halo-reg-confirm-password"
                      type={showConfirmPassword ? 'text' : 'password'}
                      autoComplete="new-password"
                      placeholder={locale === 'en-US' ? 'Re-enter your password' : '请再次输入登录密码'}
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                    />
                    <button
                      type="button"
                      tabIndex={-1}
                      aria-label={showConfirmPassword ? '隐藏确认密码' : '显示确认密码'}
                      onClick={() => setShowConfirmPassword((prev) => !prev)}
                      className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-lg text-muted-foreground/70 transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
                    >
                      {showConfirmPassword ? (
                        <EyeOff className="size-3.5" />
                      ) : (
                        <Eye className="size-3.5" />
                      )}
                    </button>
                  </div>
                </div>

                <div className="pt-1.5">
                  <Button
                    type="submit"
                    className="h-11 w-full rounded-xl text-sm font-medium tracking-tight transition-transform active:scale-[0.99]"
                    disabled={busy || !cloudReachable}
                  >
                    {busy
                      ? locale === 'en-US'
                        ? 'Creating account…'
                        : '正在注册账号…'
                      : locale === 'en-US'
                        ? 'Create Account & Enter'
                        : '注册并进入画布'}
                  </Button>
                </div>
              </form>

              <div className="mt-5 text-center text-xs text-muted-foreground">
                <span>{locale === 'en-US' ? 'Already have an account?' : '已有账号？'}</span>{' '}
                <button
                  type="button"
                  onClick={() => switchToPage('login')}
                  className="cursor-pointer font-medium text-foreground underline-offset-4 transition-colors hover:underline"
                >
                  {locale === 'en-US' ? 'Back to sign in' : '返回登录'}
                </button>
              </div>
            </>
          ) : (
            /* Dedicated Sign-In View (only switches login methods: Password | SMS) */
            <>
              {availableLoginMethods.length > 1 ? (
                <div className="mt-7 flex h-10 items-center rounded-xl border border-border/70 bg-foreground/[0.03] p-1 dark:border-white/[0.06] dark:bg-black/25">
                  {availableLoginMethods.map((item) => {
                    const active = activeLoginMethod === item.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => setLoginMethod(item.id)}
                        className={cn(
                          'h-full flex-1 cursor-pointer rounded-[9px] text-[13px] transition-all',
                          active
                            ? 'bg-background font-medium text-foreground shadow-2xs dark:bg-white/[0.11] dark:shadow-[0_1px_0_0_rgba(255,255,255,0.08)_inset]'
                            : 'text-muted-foreground hover:text-foreground',
                        )}
                      >
                        {item.label}
                      </button>
                    );
                  })}
                </div>
              ) : null}

              <form className="mt-6 space-y-4" onSubmit={(e) => void handleSubmit(e)}>
                <div className="space-y-1.5">
                  <label htmlFor="halo-auth-phone" className="block text-[13px] font-medium text-foreground/90">
                    {locale === 'en-US' ? 'Phone Number' : '手机号码'}
                  </label>
                  <div className={FIELD_SHELL_CLASS}>
                    <input
                      id="halo-auth-phone"
                      type="tel"
                      autoComplete="tel"
                      placeholder={locale === 'en-US' ? '11-digit phone number' : '请输入 11 位手机号'}
                      value={phone}
                      onChange={(e) => setPhone(e.target.value)}
                      className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                    />
                  </div>
                </div>

                {activeLoginMethod === 'sms' ? (
                  <div className="space-y-1.5">
                    <label htmlFor="halo-auth-sms" className="block text-[13px] font-medium text-foreground/90">
                      {locale === 'en-US' ? 'SMS Verification Code' : '短信验证码'}
                    </label>
                    <div className="flex gap-2">
                      <div className={cn(FIELD_SHELL_CLASS, 'flex-1')}>
                        <input
                          id="halo-auth-sms"
                          type="text"
                          inputMode="numeric"
                          placeholder={locale === 'en-US' ? '6-digit code' : '请输入 6 位验证码'}
                          value={smsCode}
                          onChange={(e) => setSmsCode(e.target.value)}
                          className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                        />
                      </div>
                      <Button
                        type="button"
                        variant="outline"
                        className="h-11 shrink-0 rounded-xl px-3.5 text-xs tabular-nums"
                        disabled={busy || smsCooldown > 0 || !phone.trim() || !cloudReachable}
                        onClick={() => void handleSendSmsCode()}
                      >
                        {smsCooldown > 0
                          ? `${smsCooldown}s`
                          : locale === 'en-US'
                            ? 'Send Code'
                            : '获取验证码'}
                      </Button>
                    </div>
                  </div>
                ) : (
                  <div className="space-y-1.5">
                    <label htmlFor="halo-auth-password" className="block text-[13px] font-medium text-foreground/90">
                      {locale === 'en-US' ? 'Password' : '登录密码'}
                    </label>
                    <div className={FIELD_SHELL_CLASS}>
                      <input
                        id="halo-auth-password"
                        type={showPassword ? 'text' : 'password'}
                        autoComplete="current-password"
                        placeholder={locale === 'en-US' ? 'Enter your password' : '请输入登录密码'}
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground/60 focus:outline-none"
                      />
                      <button
                        type="button"
                        tabIndex={-1}
                        aria-label={showPassword ? '隐藏密码' : '显示密码'}
                        onClick={() => setShowPassword((prev) => !prev)}
                        className="grid size-7 shrink-0 cursor-pointer place-items-center rounded-lg text-muted-foreground/70 transition-colors hover:bg-foreground/[0.06] hover:text-foreground"
                      >
                        {showPassword ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                      </button>
                    </div>
                  </div>
                )}

                <div className="pt-1.5">
                  <Button
                    type="submit"
                    className="h-11 w-full rounded-xl text-sm font-medium tracking-tight transition-transform active:scale-[0.99]"
                    disabled={busy || !cloudReachable}
                  >
                    {busy
                      ? locale === 'en-US'
                        ? 'Signing in…'
                        : '正在联网验证…'
                      : locale === 'en-US'
                        ? 'Sign In & Enter'
                        : '登录并进入画布'}
                  </Button>
                </div>
              </form>

              {registerEnabled ? (
                <div className="mt-5 text-center text-xs text-muted-foreground">
                  <span>{locale === 'en-US' ? "Don't have an account?" : '还没有账号？'}</span>{' '}
                  <button
                    type="button"
                    onClick={() => switchToPage('register')}
                    className="cursor-pointer font-medium text-foreground underline-offset-4 transition-colors hover:underline"
                  >
                    {locale === 'en-US' ? 'Create account' : '立即注册'}
                  </button>
                </div>
              ) : null}
            </>
          )}
        </div>
      </main>
    </div>
  );
}
