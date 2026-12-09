import {
  GlobalOutlined,
  LockOutlined,
  MobileOutlined,
  MoonOutlined,
  ReloadOutlined,
  SunOutlined,
} from '@ant-design/icons';
import {
  App as AntdApp,
  Button,
  Flex,
  Form,
  Input,
  QRCode,
  Segmented,
  Space,
  Typography,
} from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { AdminApiError, adminRequest } from '../api/client';
import { HaloAdminLogo } from '../components/HaloAdminLogo';
import { HaloQrCornerSwitch } from '../components/HaloQrCornerSwitch';
import {
  type AdminLoginResultDTO,
  type AdminProfileDTO,
  useAdminStore,
} from '../stores/useAdminStore';

interface PublicAuthConfigDTO {
  register_enabled: boolean;
  sms_login_enabled: boolean;
  wechat_login_enabled: boolean;
  wechat_web_configured: boolean;
}

interface WeChatQrDTO {
  state: string;
  authorize_url: string;
  configured: boolean;
  is_sandbox?: boolean;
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
  const { message } = AntdApp.useApp();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();

  const locale = useAdminStore((s) => s.locale);
  const colorScheme = useAdminStore((s) => s.colorScheme);
  const toggleLocale = useAdminStore((s) => s.toggleLocale);
  const toggleColorScheme = useAdminStore((s) => s.toggleColorScheme);
  const setSession = useAdminStore((s) => s.setSession);

  const [form] = Form.useForm();
  const [activeMode, setActiveMode] = useState<'password' | 'sms'>('password');
  const [qrMode, setQrMode] = useState(false);
  const [qrData, setQrData] = useState<WeChatQrDTO | null>(null);
  const [qrLoading, setQrLoading] = useState(false);
  const [qrExpired, setQrExpired] = useState(false);

  const [submitting, setSubmitting] = useState(false);
  const [smsCooldown, setSmsCooldown] = useState(0);
  const [authConfig, setAuthConfig] = useState<PublicAuthConfigDTO>({
    register_enabled: true,
    sms_login_enabled: false,
    wechat_login_enabled: false,
    wechat_web_configured: false,
  });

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

  const redirectTarget = searchParams.get('redirect') || '/dashboard';
  const showWeChatView = authConfig.wechat_login_enabled && qrMode;

  const loadWeChatQr = useCallback(async () => {
    setQrLoading(true);
    setQrExpired(false);
    try {
      const qr = await adminRequest<WeChatQrDTO>('/api/v1/auth/wechat/qrcode', {
        skipUnauthorizedHook: true,
      });
      setQrData(qr);
    } catch (err) {
      void message.error(err instanceof Error ? err.message : '获取微信登录二维码失败');
    } finally {
      setQrLoading(false);
    }
  }, [message]);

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
              void message.success(t('auth.loginSuccess', { name: profile.name }));
              void navigate(redirectTarget, { replace: true });
            } catch (err) {
              void message.error(err instanceof Error ? err.message : t('auth.roleBlocked'));
              void loadWeChatQr();
            }
          } else if (st.status === 'bind_required') {
            void message.warning('该微信号尚未关联管理员手机账号，请先使用密码登录或在客户端绑定');
            setQrMode(false);
          } else if (st.status === 'expired') {
            setQrExpired(true);
          }
        })
        .catch(() => undefined);
    }, 2000);
    return () => window.clearInterval(timer);
  }, [loadWeChatQr, message, navigate, qrData?.state, qrExpired, redirectTarget, setSession, showWeChatView, t]);

  const handlePasswordSubmit = async (values: { phone: string; password: string }) => {
    setSubmitting(true);
    try {
      const res = await adminRequest<AdminLoginResultDTO>('/admin/api/v1/auth/login', {
        method: 'POST',
        body: { phone: values.phone.trim(), password: values.password },
        skipUnauthorizedHook: true,
      });
      setSession(res.access_token, res.admin);
      void message.success(t('auth.loginSuccess', { name: res.admin.name }));
      void navigate(redirectTarget, { replace: true });
    } catch (err) {
      if (
        err instanceof AdminApiError &&
        err.status === 403 &&
        (err.code === 'ADMIN_ACCESS_DENIED' || err.code === 'FORBIDDEN')
      ) {
        void message.error(t('auth.roleBlocked'));
      } else {
        void message.error(err instanceof Error ? err.message : '账号或密码错误');
      }
    } finally {
      setSubmitting(false);
    }
  };

  const handleSmsSubmit = async (values: { phone: string; sms_code: string }) => {
    setSubmitting(true);
    try {
      const res = await adminRequest<{ access_token: string }>('/api/v1/auth/login/sms', {
        method: 'POST',
        body: { phone: values.phone.trim(), code: values.sms_code.trim(), locale },
        skipUnauthorizedHook: true,
      });
      const profile = await adminRequest<AdminProfileDTO>('/admin/api/v1/auth/me', {
        token: res.access_token,
        skipUnauthorizedHook: true,
      });
      setSession(res.access_token, profile);
      void message.success(t('auth.loginSuccess', { name: profile.name }));
      void navigate(redirectTarget, { replace: true });
    } catch (err) {
      if (
        err instanceof AdminApiError &&
        err.status === 403 &&
        (err.code === 'ADMIN_ACCESS_DENIED' || err.code === 'FORBIDDEN')
      ) {
        void message.error(t('auth.roleBlocked'));
      } else {
        void message.error(err instanceof Error ? err.message : '验证码无效');
      }
    } finally {
      setSubmitting(false);
    }
  };

  const phoneModeOptions = [
    { value: 'password', label: t('auth.tabPassword') },
    ...(authConfig.sms_login_enabled ? [{ value: 'sms', label: t('auth.tabSms') }] : []),
  ];

  return (
    <div className="halo-login-shell">
      <header className="halo-login-topbar">
        <div className="halo-login-brand">
          <HaloAdminLogo size={28} />
          <span className="halo-login-brand-name">{t('brand.title')}</span>
          <span className="halo-login-brand-sub" translate="no">
            HaloCanvas
          </span>
        </div>

        <Space size={6}>
          <Button
            type="text"
            icon={<GlobalOutlined />}
            aria-label={t('common.switchLang')}
            onClick={toggleLocale}
          >
            {locale === 'zh-CN' ? 'EN' : '中文'}
          </Button>
          <Button
            type="text"
            shape="circle"
            aria-label={t('common.switchTheme')}
            icon={colorScheme === 'light' ? <MoonOutlined /> : <SunOutlined />}
            onClick={toggleColorScheme}
          />
        </Space>
      </header>

      <main className="halo-login-stage">
        <div className="halo-login-frame">
          {/* Left Studio Canvas Stage */}
          <section className="halo-login-canvas-pane" aria-label="HaloCanvas workflow preview">
            <div>
              <h1 className="halo-login-headline">{t('auth.heroHeading')}</h1>
              <p className="halo-login-lead">{t('auth.heroDesc')}</p>
            </div>

            <div className="halo-mini-workbench" aria-hidden="true">
              <div className="halo-mini-node">
                <div>
                  <div className="halo-mini-node-title">{t('auth.nodeScript')}</div>
                  <div className="halo-mini-node-meta">{t('auth.nodeScriptMeta')}</div>
                </div>
                <span className="halo-mini-pill is-tag">{t('auth.nodeScriptTag')}</span>
              </div>

              <div className="halo-mini-node is-active">
                <div>
                  <div className="halo-mini-node-title" translate="no">
                    {t('auth.nodeEngine')}
                  </div>
                  <div className="halo-mini-node-meta">{t('auth.nodeEngineMeta')}</div>
                </div>
                <span className="halo-mini-pill is-credits tabular-nums">
                  {t('auth.nodeEngineCredits')}
                </span>
              </div>

              <div className="halo-mini-node is-output">
                <div>
                  <div className="halo-mini-node-title">{t('auth.nodeOutput')}</div>
                  <div className="halo-mini-node-meta">{t('auth.nodeOutputMeta')}</div>
                </div>
                <span className="halo-mini-pill is-ready">{t('auth.nodeOutputReady')}</span>
              </div>
            </div>

            <div className="halo-login-facts">
              <span>{t('auth.factLeft')}</span>
              <span>{t('auth.factRight')}</span>
            </div>
          </section>

          {/* Right Sign-In Form with SaaS Top-Right Half-QR + Dog-Ear Page-Curl Switcher */}
          <section className="halo-login-form-pane">
            {authConfig.wechat_login_enabled && (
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
                onToggle={() => setQrMode((prev) => !prev)}
              />
            )}

            <div style={{ marginBottom: 24 }}>
              <Typography.Title
                level={3}
                style={{ margin: '0 0 6px', fontSize: 22, fontWeight: 600, letterSpacing: '-0.02em' }}
              >
                {showWeChatView
                  ? locale === 'en-US'
                    ? 'WeChat QR Sign In'
                    : '微信扫码登录'
                  : t('auth.welcomeTitle')}
              </Typography.Title>
              <Typography.Text type="secondary" style={{ fontSize: 14 }}>
                {showWeChatView
                  ? locale === 'en-US'
                    ? 'Scan with WeChat bound to your administrator phone account'
                    : '使用已绑定管理员手机号的微信扫一扫安全进入后台'
                  : t('auth.welcomeSub')}
              </Typography.Text>
            </div>

            {showWeChatView ? (
              <Flex vertical align="center" gap={14} style={{ padding: '12px 0 8px' }}>
                {qrData && !qrData.is_sandbox ? (
                  <div
                    style={{
                      width: 204,
                      height: 204,
                      borderRadius: 14,
                      border: '1px solid var(--ant-color-border)',
                      background: '#fff',
                      display: 'grid',
                      placeItems: 'center',
                      overflow: 'hidden',
                    }}
                  >
                    <iframe
                      src={qrData.authorize_url}
                      title="微信扫码登录"
                      scrolling="no"
                      style={{ width: 184, height: 184, border: 0 }}
                    />
                  </div>
                ) : (
                  <QRCode
                    value={qrData?.authorize_url || 'https://halocanvas.com/wechat-auth'}
                    size={196}
                    bgColor="#ffffff"
                    color="#141720"
                    status={qrLoading ? 'loading' : qrExpired ? 'expired' : 'active'}
                    onRefresh={() => void loadWeChatQr()}
                  />
                )}

                <Space size={12}>
                  <Button
                    type="link"
                    size="small"
                    icon={<ReloadOutlined />}
                    onClick={() => void loadWeChatQr()}
                  >
                    {locale === 'en-US' ? 'Refresh QR' : '刷新二维码'}
                  </Button>
                  {qrData?.is_sandbox && (
                    <Button
                      size="small"
                      onClick={() => {
                        void adminRequest('/api/v1/auth/wechat/dev-simulate', {
                          method: 'POST',
                          body: { state: qrData.state, mode: 'bound' },
                          skipUnauthorizedHook: true,
                        });
                      }}
                    >
                      模拟管理员扫码（开发联调）
                    </Button>
                  )}
                </Space>
              </Flex>
            ) : (
              <>
                {phoneModeOptions.length > 1 && (
                  <Segmented
                    block
                    value={activeMode}
                    options={phoneModeOptions}
                    onChange={(val) => setActiveMode(val as 'password' | 'sms')}
                    style={{ marginBottom: 20 }}
                  />
                )}

                {activeMode === 'password' && (
                  <Form
                    form={form}
                    layout="vertical"
                    onFinish={(vals) => void handlePasswordSubmit(vals)}
                    requiredMark={false}
                  >
                    <Form.Item
                      name="phone"
                      label={t('auth.phoneLabel')}
                      rules={[
                        { required: true, message: t('auth.phonePlaceholder') },
                        {
                          pattern: /^(1\d{10}|\+[1-9]\d{6,14})$/,
                          message: t('auth.phonePlaceholder'),
                        },
                      ]}
                    >
                      <Input
                        size="large"
                        type="tel"
                        inputMode="tel"
                        spellCheck={false}
                        autoComplete="tel"
                        prefix={<MobileOutlined style={{ color: 'var(--ant-color-text-tertiary)' }} />}
                        placeholder={t('auth.phonePlaceholder')}
                      />
                    </Form.Item>

                    <Form.Item
                      name="password"
                      label={t('auth.passwordLabel')}
                      rules={[{ required: true, message: t('auth.passwordPlaceholder') }]}
                    >
                      <Input.Password
                        size="large"
                        autoComplete="current-password"
                        prefix={<LockOutlined style={{ color: 'var(--ant-color-text-tertiary)' }} />}
                        placeholder={t('auth.passwordPlaceholder')}
                      />
                    </Form.Item>

                    <Button
                      type="primary"
                      htmlType="submit"
                      size="large"
                      block
                      loading={submitting}
                      style={{ marginTop: 8, height: 42, fontWeight: 500 }}
                    >
                      {t('auth.loginBtn')}
                    </Button>
                  </Form>
                )}

                {activeMode === 'sms' && (
                  <Form
                    form={form}
                    layout="vertical"
                    onFinish={(vals) => void handleSmsSubmit(vals)}
                    requiredMark={false}
                  >
                    <Form.Item
                      name="phone"
                      label={t('auth.phoneLabel')}
                      rules={[{ required: true, message: t('auth.phonePlaceholder') }]}
                    >
                      <Input
                        size="large"
                        type="tel"
                        inputMode="tel"
                        spellCheck={false}
                        autoComplete="tel"
                        prefix={<MobileOutlined style={{ color: 'var(--ant-color-text-tertiary)' }} />}
                        placeholder={t('auth.phonePlaceholder')}
                      />
                    </Form.Item>
                    <Form.Item
                      name="sms_code"
                      label={t('auth.smsCodeLabel')}
                      rules={[{ required: true, message: t('auth.smsCodePlaceholder') }]}
                    >
                      <Space.Compact style={{ width: '100%' }}>
                        <Input
                          size="large"
                          maxLength={6}
                          inputMode="numeric"
                          spellCheck={false}
                          autoComplete="one-time-code"
                          placeholder={t('auth.smsCodePlaceholder')}
                        />
                        <Button
                          size="large"
                          disabled={smsCooldown > 0}
                          onClick={async () => {
                            const ph = String(form.getFieldValue('phone') || '').trim();
                            if (!ph) {
                              void message.warning(t('auth.phonePlaceholder'));
                              return;
                            }
                            try {
                              const res = await adminRequest<{ cooldown_seconds: number }>(
                                '/api/v1/auth/sms/send',
                                {
                                  method: 'POST',
                                  body: { phone: ph },
                                  skipUnauthorizedHook: true,
                                },
                              );
                              setSmsCooldown(res.cooldown_seconds || 60);
                              void message.success('验证码已发送');
                            } catch (err) {
                              void message.error(err instanceof Error ? err.message : '验证码发送失败');
                            }
                          }}
                        >
                          {smsCooldown > 0 ? `${smsCooldown}s` : t('auth.sendSms')}
                        </Button>
                      </Space.Compact>
                    </Form.Item>
                    <Button
                      type="primary"
                      htmlType="submit"
                      size="large"
                      block
                      loading={submitting}
                      style={{ marginTop: 6, height: 38 }}
                    >
                      {t('auth.loginBtn')}
                    </Button>
                  </Form>
                )}
              </>
            )}
          </section>
        </div>
      </main>

      <footer className="halo-login-footer">
        <span translate="no">HaloCanvas</span>
      </footer>
    </div>
  );
}
