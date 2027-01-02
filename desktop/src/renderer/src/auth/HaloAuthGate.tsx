import { useCallback, useEffect, useState, type CSSProperties, type FormEvent } from 'react';
import {
  ArrowRight,
  ArrowUpCircle,
  CircleAlert,
  ExternalLink,
  Eye,
  EyeOff,
  Globe,
  LoaderCircle,
  Lock,
  Moon,
  QrCode,
  RefreshCw,
  Smartphone,
  Sun,
  UserRound,
} from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { AnimatedThemeToggler } from '@workbench/components/ui/animated-theme-toggler';
import {
  FadeContent,
  OptionHighlightGroup,
  OptionHighlightItem,
} from '@workbench/components/ui/react-bits';
import { useThemeStore } from '@workbench/stores/use-theme-store';
import { formatComputeAmount, toDecimal } from '../../../shared/billingDisplay';
import type { HaloWindowBridgeState } from '../commercial/registerHaloCommercial';
import {
  type HaloWeChatQrPayload,
  useHaloCommercialStore,
} from '../commercial/useHaloCommercialStore';
import { OtpCapsuleInput } from '../components/ui/OtpCapsuleInput';
import { HaloLogoMark, HaloWindowControls } from '../layout/HaloLayout';
import type { HaloRendererUpdateStatus } from '../layout/HaloUpdateModal';
import { HaloPaletteMenu } from '../theme/HaloPaletteMenu';
import { HaloQrCornerSwitch } from './HaloQrCornerSwitch';

const DRAG_REGION_STYLE = { WebkitAppRegion: 'drag' } as CSSProperties;
const NO_DRAG_REGION_STYLE = { WebkitAppRegion: 'no-drag' } as CSSProperties;

const PREFERRED_AUTH_VIEW_KEY = 'halocanvas_preferred_auth_view';

type AuthPage = 'login' | 'register';
type LoginMethod = 'password' | 'sms';

const VALID_PHONE_PATTERN = /^(1\d{10}|\+[1-9]\d{6,14})$/;

const FIELD_SHELL_CLASS =
  'ui-field flex h-10 w-full items-center gap-2.5 px-3.5 text-sm';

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
  const [otpInvalid, setOtpInvalid] = useState(false);
  const [smsCooldown, setSmsCooldown] = useState(0);
  const [busy, setBusy] = useState(false);
  const [retrying, setRetrying] = useState(false);

  const isEn = locale === 'en-US';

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
    setOtpInvalid(false);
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
    { id: 'password', label: isEn ? 'Password' : '密码登录' },
    ...(smsEnabled ? [{ id: 'sms' as const, label: isEn ? 'SMS Code' : '短信登录' }] : []),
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

  useEffect(() => {
    if (!showWeChatView || !qrPayload?.state || qrExpired || pendingBindTicket) return;
    const stateToken = qrPayload.state;
    const timer = window.setInterval(() => {
      void pollWeChatStatus(stateToken)
        .then((res) => {
          if (res.status === 'authenticated') {
            toast.success(isEn ? 'Signed in via WeChat' : '微信扫码登录成功');
          } else if (res.status === 'bind_required' && res.bind_ticket) {
            setPendingBindTicket(res.bind_ticket);
            setPendingWechatNick(res.nickname || '');
            toast.info(
              isEn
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
  }, [isEn, pendingBindTicket, pollWeChatStatus, qrExpired, qrPayload?.state, showWeChatView]);

  const headingText = showWeChatView
    ? pendingBindTicket
      ? isEn
        ? 'Bind Phone Number'
        : '绑定手机账号'
      : isEn
        ? 'WeChat QR Sign In'
        : '微信扫码登录'
    : activePage === 'register'
      ? isEn
        ? 'Create HaloCanvas Account'
        : '注册哈喽画布账号'
      : isEn
        ? 'Sign in to HaloCanvas'
        : '登录哈喽画布';

  const subHeadingText = showWeChatView
    ? pendingBindTicket
      ? isEn
        ? 'Link your phone number to activate workspace sync and balance'
        : '关联手机号以同步会员权益与单钱包余额'
      : isEn
        ? 'Scan with WeChat on your mobile device to enter workspace'
        : '使用手机微信扫一扫安全登录客户端'
    : activePage === 'register'
      ? isEn
        ? 'Standalone creator account for infinite canvas directing'
        : '创建独立创作者账号，开启无限画布多模态工作流'
      : isEn
        ? 'Sync BYOK channels, canvas snapshots, and single-wallet compute'
        : '同步会员权益、单钱包算力与无限画布创作工程';

  const triggerOtpShake = () => {
    setOtpInvalid(true);
    window.setTimeout(() => setOtpInvalid(false), 380);
  };

  const handleWeChatBindSubmit = async (event: FormEvent) => {
    event.preventDefault();
    if (!pendingBindTicket) return;
    const trimmedPhone = phone.trim();
    if (!VALID_PHONE_PATTERN.test(trimmedPhone)) {
      toast.error(
        isEn
          ? 'Please enter a valid mobile phone number'
          : '请输入有效的手机号码（如 11 位中国大陆手机号）',
      );
      return;
    }
    if (password.length < 6) {
      toast.error(isEn ? 'Password must be at least 6 characters' : '登录密码至少需要 6 位');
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
      toast.success(isEn ? 'WeChat bound & signed in' : '微信绑定成功，已登录');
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
        isEn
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
        isEn ? 'Verification code sent' : `验证码已发送（${sec || 60} 秒后可重发）`,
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
      toast.error(isEn ? 'Please enter your phone number' : '请输入 11 位手机号');
      return;
    }
    if (!VALID_PHONE_PATTERN.test(trimmedPhone)) {
      toast.error(
        isEn
          ? 'Please enter a valid mobile phone number'
          : '请输入有效的手机号码（如 11 位中国大陆手机号）',
      );
      return;
    }

    if (activePage === 'register') {
      if (smsEnabled && smsCode.trim().length < 6) {
        triggerOtpShake();
        toast.error(isEn ? 'Please enter the 6-digit SMS verification code' : '请输入完整 6 位短信验证码');
        return;
      }
      if (password.length < 6) {
        toast.error(isEn ? 'Password must be at least 6 characters' : '登录密码至少需要 6 位');
        return;
      }
      if (password !== confirmPassword) {
        toast.error(isEn ? 'Passwords do not match' : '两次输入的密码不一致');
        return;
      }
    } else if (activeLoginMethod === 'password' && !password) {
      toast.error(isEn ? 'Please enter your password' : '请输入登录密码');
      return;
    } else if (activeLoginMethod === 'sms' && smsCode.trim().length < 6) {
      triggerOtpShake();
      toast.error(isEn ? 'Please enter the 6-digit SMS verification code' : '请输入完整 6 位短信验证码');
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
        const welcomeLabel = formatComputeAmount(
          afterSt.availableYuan,
          afterSt.billingDisplay,
          locale,
        );
        toast.success(
          hasWelcome
            ? isEn
              ? `Account created with ${welcomeLabel} welcome balance`
              : `注册成功，已赠送 ${welcomeLabel} 体验算力`
            : isEn
              ? 'Account created'
              : '注册成功',
        );
      } else if (activeLoginMethod === 'password') {
        await login(trimmedPhone, password);
        toast.success(isEn ? 'Signed in' : '登录成功');
      } else {
        await loginBySms(trimmedPhone, smsCode.trim());
        toast.success(isEn ? 'Signed in' : '登录成功');
      }
    } catch (err) {
      if (activePage === 'register' || activeLoginMethod === 'sms') {
        triggerOtpShake();
      }
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-paper text-foreground select-none">
      {/* 38px Borderless Frameless Custom Titlebar */}
      <header
        style={DRAG_REGION_STYLE}
        className="flex h-[38px] shrink-0 items-center justify-between bg-paper pl-4 pr-0"
      >
        <div className="inline-flex items-center gap-2">
          <HaloLogoMark size={19} />
          <span className="text-[13.5px] font-semibold tracking-[-0.02em] text-foreground">
            {isEn ? 'HaloCanvas' : '哈喽画布'}
          </span>
        </div>

        <div className="flex items-center" style={NO_DRAG_REGION_STYLE}>
          <div className="flex items-center gap-1 pr-2">
            {onOpenUpdate ? (
              updateStatus?.hasUpdate ? (
                <button
                  type="button"
                  onClick={onOpenUpdate}
                  className="mr-0.5 inline-flex h-7 cursor-pointer items-center gap-1 rounded-full bg-tile px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-tile-hover"
                >
                  <ArrowUpCircle className="size-3.5" />
                  <span>
                    {isEn
                      ? `v${updateStatus.latestRelease?.version}`
                      : `新版本 v${updateStatus.latestRelease?.version}`}
                  </span>
                </button>
              ) : (
                <button
                  type="button"
                  onClick={onOpenUpdate}
                  aria-label={isEn ? 'Check Updates' : '检查版本更新'}
                  title={isEn ? 'Check Updates' : '检查版本更新'}
                  className="grid size-7 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                >
                  <RefreshCw className="size-3.5" />
                </button>
              )
            ) : null}

            <button
              type="button"
              onClick={() => void toggleLocale()}
              aria-label={isEn ? 'Switch language' : '切换语言'}
              title={isEn ? 'Switch language' : '切换语言'}
              className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-full px-2.5 text-xs text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
            >
              <Globe className="size-3.5" />
              <span>{locale === 'zh-CN' ? 'EN' : '中文'}</span>
            </button>

            <HaloPaletteMenu locale={locale} />

            <AnimatedThemeToggler
              theme={theme}
              onThemeChange={setTheme}
              aria-label={isEn ? 'Toggle theme' : '切换明暗主题'}
              title={isEn ? 'Toggle theme' : '切换明暗主题'}
              className="grid size-7 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
            >
              {theme === 'dark' ? <Sun className="size-3.5" /> : <Moon className="size-3.5" />}
            </AnimatedThemeToggler>
          </div>

          {hasDesktopWindowControls ? (
            <HaloWindowControls
              borderless
              locale={locale}
              isFullScreen={winState.isFullScreen}
              isMaximized={winState.isMaximized}
              onStateChange={onWindowStateChange}
            />
          ) : null}
        </div>
      </header>

      {/* LeiBox Centered Editorial Paper & Ink Auth Stage */}
      <main className="thin-scrollbar relative flex min-h-0 flex-1 flex-col items-center justify-center overflow-y-auto px-5 py-8">
        <FadeContent y={8} duration={0.22} className="w-full max-w-[412px]">
          <div className="ui-panel relative overflow-hidden p-7 sm:p-8">
            {wechatEnabled && activePage === 'login' ? (
              <HaloQrCornerSwitch
                qrActive={showWeChatView}
                label={
                  showWeChatView
                    ? isEn
                      ? 'Password'
                      : '密码登录'
                    : isEn
                      ? 'WeChat QR'
                      : '微信扫码'
                }
                ariaLabel={showWeChatView ? '切换为账号密码登录' : '切换为微信扫码登录'}
                onToggle={toggleWeChatCorner}
              />
            ) : null}

            <div className="mb-6 flex flex-col items-center text-center">
              <div className="mb-3.5 grid size-11 place-items-center rounded-[13px] bg-tile">
                <HaloLogoMark size={24} />
              </div>
              <h1 className="text-[21px] leading-[1.28] font-semibold tracking-[-0.025em] text-foreground">
                {headingText}
              </h1>
              <p className="mt-1.5 max-w-[310px] text-[13px] leading-5 text-muted-foreground">
                {subHeadingText}
              </p>
            </div>

            {!cloudReachable ? (
              <div
                role="alert"
                className="mb-5 flex items-center justify-between gap-2 rounded-[12px] bg-destructive/10 px-3.5 py-2.5 text-xs text-destructive"
              >
                <span className="inline-flex items-center gap-2">
                  <CircleAlert className="size-3.5 shrink-0" />
                  <span>{isEn ? 'Cannot reach cloud service' : '无法连接云端服务'}</span>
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
                  className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-full bg-card px-2.5 py-1 font-medium text-destructive transition-opacity hover:opacity-90"
                >
                  <RefreshCw className={cn('size-3', retrying && 'animate-spin')} />
                  <span>{isEn ? 'Retry' : '重试'}</span>
                </button>
              </div>
            ) : null}

            {showWeChatView ? (
              pendingBindTicket ? (
                <form className="space-y-4" onSubmit={(e) => void handleWeChatBindSubmit(e)}>
                  <div className="rounded-[12px] bg-tile px-3.5 py-2.5 text-xs leading-5 text-muted-foreground">
                    {pendingWechatNick
                      ? `微信「${pendingWechatNick}」已确认授权，输入手机号即可关联已有账号或自动完成注册。`
                      : '微信扫码已确认，输入手机号即可关联已有账号或自动完成注册。'}
                  </div>

                  <div className="space-y-1.5">
                    <label
                      htmlFor="halo-bind-phone"
                      className="block text-[13px] font-medium text-foreground"
                    >
                      {isEn ? 'Phone Number' : '手机号码'}
                    </label>
                    <div className={FIELD_SHELL_CLASS}>
                      <Smartphone className="size-4 shrink-0 text-muted-foreground" />
                      <input
                        id="halo-bind-phone"
                        type="tel"
                        placeholder={isEn ? '11-digit phone number' : '请输入 11 位手机号'}
                        value={phone}
                        onChange={(e) => setPhone(e.target.value)}
                        className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                      />
                    </div>
                  </div>

                  <div className="space-y-1.5">
                    <label
                      htmlFor="halo-bind-pwd"
                      className="block text-[13px] font-medium text-foreground"
                    >
                      {isEn ? 'Account Password' : '验证或设置密码'}
                    </label>
                    <div className={FIELD_SHELL_CLASS}>
                      <Lock className="size-4 shrink-0 text-muted-foreground" />
                      <input
                        id="halo-bind-pwd"
                        type={showPassword ? 'text' : 'password'}
                        placeholder={
                          isEn ? 'At least 6 characters' : '已有账号填原密码，新号设 6 位以上密码'
                        }
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        className="ui-password h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                      />
                      <button
                        type="button"
                        tabIndex={-1}
                        aria-label={showPassword ? '隐藏密码' : '显示密码'}
                        onClick={() => setShowPassword((prev) => !prev)}
                        className="grid size-6 shrink-0 cursor-pointer place-items-center rounded-full text-muted-foreground hover:bg-tile hover:text-foreground"
                      >
                        {showPassword ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                      </button>
                    </div>
                  </div>

                  <div className="flex gap-2.5 pt-1">
                    <Button
                      type="button"
                      variant="secondary"
                      className="h-10 px-4 text-sm"
                      onClick={() => {
                        setPendingBindTicket(null);
                        void loadWeChatQr();
                      }}
                    >
                      {isEn ? 'Back' : '返回重扫'}
                    </Button>
                    <Button
                      type="submit"
                      disabled={busy || !cloudReachable}
                      className="h-10 flex-1 text-sm font-medium"
                    >
                      {busy ? (isEn ? 'Binding…' : '正在绑定…') : isEn ? 'Bind & Enter' : '绑定并进入画布'}
                    </Button>
                  </div>
                </form>
              ) : (
                <div className="flex flex-col items-center rounded-[15px] bg-tile/65 p-5">
                  <div className="relative grid size-[200px] place-items-center overflow-hidden rounded-[14px] bg-(--qr-surface) p-2.5 text-(--qr-foreground) shadow-[0_2px_10px_rgb(0_0_0/0.06)]">
                    {loadingQr ? (
                      <div className="flex flex-col items-center gap-2 text-xs text-(--qr-muted)">
                        <LoaderCircle className="size-5 animate-spin text-primary" />
                        <span>{isEn ? 'Generating QR…' : '正在生成安全二维码…'}</span>
                      </div>
                    ) : qrError ? (
                      <div className="flex flex-col items-center gap-2.5 px-4 text-center text-xs text-(--qr-muted)">
                        <span>{qrError}</span>
                        <Button
                          type="button"
                          size="xs"
                          variant="secondary"
                          onClick={() => void loadWeChatQr()}
                        >
                          <RefreshCw className="size-3" />
                          {isEn ? 'Retry' : '重试'}
                        </Button>
                      </div>
                    ) : qrPayload ? (
                      <iframe
                        src={qrPayload.authorize_url}
                        title="微信扫码登录"
                        scrolling="no"
                        className="size-[180px] overflow-hidden rounded-[10px] border-0 bg-(--qr-surface)"
                      />
                    ) : null}

                    {qrExpired ? (
                      <div className="absolute inset-0 flex flex-col items-center justify-center gap-2.5 bg-(--qr-surface)/95">
                        <span className="text-xs font-medium text-(--qr-foreground)">
                          {isEn ? 'QR Code Expired' : '二维码已过期'}
                        </span>
                        <Button type="button" size="xs" onClick={() => void loadWeChatQr()}>
                          <RefreshCw className="size-3" />
                          {isEn ? 'Refresh' : '点击刷新'}
                        </Button>
                      </div>
                    ) : null}
                  </div>

                  <div className="mt-4 flex items-center gap-3 text-xs text-muted-foreground">
                    <button
                      type="button"
                      onClick={() => void loadWeChatQr()}
                      className="inline-flex cursor-pointer items-center gap-1 transition-colors hover:text-foreground"
                    >
                      <RefreshCw className="size-3" />
                      <span>{isEn ? 'Refresh QR' : '刷新二维码'}</span>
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
                          <span>{isEn ? 'Open in Browser' : '浏览器打开'}</span>
                        </button>
                      </>
                    ) : null}
                  </div>

                  <Button
                    type="button"
                    variant="ghost"
                    className="mt-3 h-8.5 w-full rounded-full text-xs"
                    onClick={toggleWeChatCorner}
                  >
                    {isEn ? 'Use Phone & Password' : '切换为手机号登录'}
                  </Button>
                </div>
              )
            ) : activePage === 'register' ? (
              /* Dedicated Standalone Account Registration View */
              <>
                <form className="space-y-3.5" onSubmit={(e) => void handleSubmit(e)}>
                  <div className="space-y-1.5">
                    <label
                      htmlFor="halo-reg-phone"
                      className="block text-[13px] font-medium text-foreground"
                    >
                      {isEn ? 'Phone Number' : '手机号码'}
                    </label>
                    <div className="flex gap-2">
                      <div className={cn(FIELD_SHELL_CLASS, 'flex-1')}>
                        <Smartphone className="size-4 shrink-0 text-muted-foreground" />
                        <input
                          id="halo-reg-phone"
                          type="tel"
                          autoComplete="tel"
                          placeholder={isEn ? '11-digit phone number' : '请输入 11 位手机号'}
                          value={phone}
                          onChange={(e) => setPhone(e.target.value)}
                          className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                        />
                      </div>
                      {smsEnabled ? (
                        <Button
                          type="button"
                          variant="secondary"
                          className="h-10 shrink-0 px-4 text-xs font-medium tabular-nums"
                          disabled={busy || smsCooldown > 0 || !phone.trim() || !cloudReachable}
                          onClick={() => void handleSendSmsCode()}
                        >
                          {smsCooldown > 0
                            ? `${smsCooldown}s`
                            : isEn
                              ? 'Send Code'
                              : '获取验证码'}
                        </Button>
                      ) : null}
                    </div>
                  </div>

                  {smsEnabled ? (
                    <div className="space-y-1.5">
                      <label
                        htmlFor="halo-reg-sms"
                        className="block text-[13px] font-medium text-foreground"
                      >
                        {isEn ? '6-Digit Verification Code' : '6 位短信验证码'}
                      </label>
                      <OtpCapsuleInput
                        id="halo-reg-sms"
                        value={smsCode}
                        disabled={busy}
                        invalid={otpInvalid}
                        onChange={setSmsCode}
                      />
                    </div>
                  ) : null}

                  <div className="space-y-1.5">
                    <label
                      htmlFor="halo-reg-nickname"
                      className="block text-[13px] font-medium text-foreground"
                    >
                      {isEn ? 'Nickname (Optional)' : '创作者昵称（选填）'}
                    </label>
                    <div className={FIELD_SHELL_CLASS}>
                      <UserRound className="size-4 shrink-0 text-muted-foreground" />
                      <input
                        id="halo-reg-nickname"
                        type="text"
                        placeholder={isEn ? 'Studio nickname' : '请输入创作者昵称'}
                        value={nickname}
                        onChange={(e) => setNickname(e.target.value)}
                        className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                      />
                    </div>
                  </div>

                  <div className="space-y-1.5">
                    <label
                      htmlFor="halo-reg-password"
                      className="block text-[13px] font-medium text-foreground"
                    >
                      {isEn ? 'Set Password' : '设置密码'}
                    </label>
                    <div className={FIELD_SHELL_CLASS}>
                      <Lock className="size-4 shrink-0 text-muted-foreground" />
                      <input
                        id="halo-reg-password"
                        type={showPassword ? 'text' : 'password'}
                        autoComplete="new-password"
                        placeholder={isEn ? 'At least 6 characters' : '请设置至少 6 位登录密码'}
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        className="ui-password h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                      />
                      <button
                        type="button"
                        tabIndex={-1}
                        aria-label={showPassword ? '隐藏密码' : '显示密码'}
                        onClick={() => setShowPassword((prev) => !prev)}
                        className="grid size-6 shrink-0 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                      >
                        {showPassword ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                      </button>
                    </div>
                  </div>

                  <div className="space-y-1.5">
                    <label
                      htmlFor="halo-reg-confirm-password"
                      className="block text-[13px] font-medium text-foreground"
                    >
                      {isEn ? 'Confirm Password' : '确认密码'}
                    </label>
                    <div className={FIELD_SHELL_CLASS}>
                      <Lock className="size-4 shrink-0 text-muted-foreground" />
                      <input
                        id="halo-reg-confirm-password"
                        type={showConfirmPassword ? 'text' : 'password'}
                        autoComplete="new-password"
                        placeholder={isEn ? 'Re-enter your password' : '请再次输入登录密码'}
                        value={confirmPassword}
                        onChange={(e) => setConfirmPassword(e.target.value)}
                        className="ui-password h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                      />
                      <button
                        type="button"
                        tabIndex={-1}
                        aria-label={showConfirmPassword ? '隐藏确认密码' : '显示确认密码'}
                        onClick={() => setShowConfirmPassword((prev) => !prev)}
                        className="grid size-6 shrink-0 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                      >
                        {showConfirmPassword ? (
                          <EyeOff className="size-3.5" />
                        ) : (
                          <Eye className="size-3.5" />
                        )}
                      </button>
                    </div>
                  </div>

                  <div className="pt-2">
                    <Button
                      type="submit"
                      className="group h-10.5 w-full rounded-full text-sm font-medium"
                      disabled={busy || !cloudReachable}
                    >
                      {busy ? <LoaderCircle className="size-4 animate-spin" /> : null}
                      <span>
                        {busy
                          ? isEn
                            ? 'Creating account…'
                            : '正在注册账号…'
                          : isEn
                            ? 'Create Account & Enter'
                            : '注册并进入画布'}
                      </span>
                      {!busy ? (
                        <ArrowRight className="size-4 transition-transform duration-150 group-hover:translate-x-0.5" />
                      ) : null}
                    </Button>
                  </div>
                </form>

                <div className="mt-5 text-center text-xs text-muted-foreground">
                  <span>{isEn ? 'Already have an account?' : '已有账号？'}</span>{' '}
                  <button
                    type="button"
                    onClick={() => switchToPage('login')}
                    className="cursor-pointer font-medium text-foreground underline-offset-4 transition-colors hover:underline"
                  >
                    {isEn ? 'Back to sign in' : '返回登录'}
                  </button>
                </div>
              </>
            ) : (
              /* Dedicated Sign-In View (Password | SMS) with Spring Capsule Switcher */
              <>
                {availableLoginMethods.length > 1 ? (
                  <OptionHighlightGroup className="mb-5 grid grid-cols-2 gap-1 rounded-full bg-tile p-1">
                    {availableLoginMethods.map((item) => (
                      <OptionHighlightItem
                        key={item.id}
                        value={item.id}
                        selected={activeLoginMethod === item.id}
                        roundedClassName="rounded-full"
                        className="h-8.5 text-[13px]"
                        onClick={() => {
                          setLoginMethod(item.id);
                          setOtpInvalid(false);
                        }}
                      >
                        {item.label}
                      </OptionHighlightItem>
                    ))}
                  </OptionHighlightGroup>
                ) : null}

                <form className="space-y-4" onSubmit={(e) => void handleSubmit(e)}>
                  <div className="space-y-1.5">
                    <label
                      htmlFor="halo-auth-phone"
                      className="block text-[13px] font-medium text-foreground"
                    >
                      {isEn ? 'Phone Number' : '手机号码'}
                    </label>
                    <div className="flex gap-2">
                      <div className={cn(FIELD_SHELL_CLASS, 'flex-1')}>
                        <Smartphone className="size-4 shrink-0 text-muted-foreground" />
                        <input
                          id="halo-auth-phone"
                          type="tel"
                          autoComplete="tel"
                          placeholder={isEn ? '11-digit phone number' : '请输入 11 位手机号'}
                          value={phone}
                          onChange={(e) => setPhone(e.target.value)}
                          className="h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                        />
                      </div>
                      {activeLoginMethod === 'sms' ? (
                        <Button
                          type="button"
                          variant="secondary"
                          className="h-10 shrink-0 px-4 text-xs font-medium tabular-nums"
                          disabled={busy || smsCooldown > 0 || !phone.trim() || !cloudReachable}
                          onClick={() => void handleSendSmsCode()}
                        >
                          {smsCooldown > 0
                            ? `${smsCooldown}s`
                            : isEn
                              ? 'Send Code'
                              : '获取验证码'}
                        </Button>
                      ) : null}
                    </div>
                  </div>

                  {activeLoginMethod === 'sms' ? (
                    <div className="space-y-1.5">
                      <label
                        htmlFor="halo-auth-sms"
                        className="block text-[13px] font-medium text-foreground"
                      >
                        {isEn ? '6-Digit Verification Code' : '6 位短信验证码'}
                      </label>
                      <OtpCapsuleInput
                        id="halo-auth-sms"
                        value={smsCode}
                        disabled={busy}
                        invalid={otpInvalid}
                        onChange={setSmsCode}
                      />
                    </div>
                  ) : (
                    <div className="space-y-1.5">
                      <label
                        htmlFor="halo-auth-password"
                        className="block text-[13px] font-medium text-foreground"
                      >
                        {isEn ? 'Password' : '登录密码'}
                      </label>
                      <div className={FIELD_SHELL_CLASS}>
                        <Lock className="size-4 shrink-0 text-muted-foreground" />
                        <input
                          id="halo-auth-password"
                          type={showPassword ? 'text' : 'password'}
                          autoComplete="current-password"
                          placeholder={isEn ? 'Enter your password' : '请输入登录密码'}
                          value={password}
                          onChange={(e) => setPassword(e.target.value)}
                          className="ui-password h-full min-w-0 flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                        />
                        <button
                          type="button"
                          tabIndex={-1}
                          aria-label={showPassword ? '隐藏密码' : '显示密码'}
                          onClick={() => setShowPassword((prev) => !prev)}
                          className="grid size-6 shrink-0 cursor-pointer place-items-center rounded-full text-muted-foreground transition-colors hover:bg-tile hover:text-foreground"
                        >
                          {showPassword ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
                        </button>
                      </div>
                    </div>
                  )}

                  <div className="pt-1.5">
                    <Button
                      type="submit"
                      className="group h-10.5 w-full rounded-full text-sm font-medium"
                      disabled={busy || !cloudReachable}
                    >
                      {busy ? <LoaderCircle className="size-4 animate-spin" /> : null}
                      <span>
                        {busy
                          ? isEn
                            ? 'Signing in…'
                            : '正在联网验证…'
                          : isEn
                            ? 'Sign In & Enter'
                            : '登录并进入画布'}
                      </span>
                      {!busy ? (
                        <ArrowRight className="size-4 transition-transform duration-150 group-hover:translate-x-0.5" />
                      ) : null}
                    </Button>
                  </div>
                </form>

                {wechatEnabled ? (
                  <Button
                    type="button"
                    variant="secondary"
                    className="mt-3 h-10 w-full rounded-full text-sm"
                    disabled={busy}
                    onClick={toggleWeChatCorner}
                  >
                    <QrCode className="size-4" />
                    <span>{isEn ? 'Sign in with WeChat QR' : '微信扫码登录'}</span>
                  </Button>
                ) : null}

                {registerEnabled ? (
                  <div className="mt-5 text-center text-xs text-muted-foreground">
                    <span>{isEn ? "Don't have an account?" : '还没有账号？'}</span>{' '}
                    <button
                      type="button"
                      onClick={() => switchToPage('register')}
                      className="cursor-pointer font-medium text-foreground underline-offset-4 transition-colors hover:underline"
                    >
                      {isEn ? 'Create account' : '立即注册'}
                    </button>
                  </div>
                ) : null}
              </>
            )}
          </div>

          <p className="mt-4 text-center text-[11px] text-muted-foreground">
            {isEn
              ? 'Local MCP & native halo CLI ready on 127.0.0.1:19527 · Non-expiring single wallet'
              : '单端口网关 127.0.0.1:19527 原生支持 MCP / halo CLI · 单钱包额度到账不过期'}
          </p>
        </FadeContent>
      </main>
    </div>
  );
}
