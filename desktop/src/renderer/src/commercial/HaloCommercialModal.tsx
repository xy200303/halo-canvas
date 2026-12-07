import { useState } from 'react';
import { Dialog } from 'radix-ui';
import { Crown, Sparkles, Terminal, Zap } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { Input } from '@infinite-canvas/plugin-sdk/ui/input';
import { haloT } from '../../../shared/i18n';
import { useHaloCommercialStore } from './useHaloCommercialStore';

export function HaloCommercialModal() {
  const open = useHaloCommercialStore((s) => s.modalOpen);
  const setOpen = useHaloCommercialStore((s) => s.setModalOpen);
  const locale = useHaloCommercialStore((s) => s.locale);
  const signedIn = useHaloCommercialStore((s) => s.signedIn);
  const accountName = useHaloCommercialStore((s) => s.accountName);
  const tierLevel = useHaloCommercialStore((s) => s.tierLevel);
  const plans = useHaloCommercialStore((s) => s.plans);
  const packs = useHaloCommercialStore((s) => s.packs);
  const activeQuote = useHaloCommercialStore((s) => s.activeQuote);
  const mcpEndpoint = useHaloCommercialStore((s) => s.mcpEndpoint);
  const deviceFp = useHaloCommercialStore((s) => s.deviceFingerprint);
  const login = useHaloCommercialStore((s) => s.login);
  const sendSmsCode = useHaloCommercialStore((s) => s.sendSmsCode);
  const loginBySms = useHaloCommercialStore((s) => s.loginBySms);
  const fetchWeChatQrUrl = useHaloCommercialStore((s) => s.fetchWeChatQrUrl);
  const fetchQuote = useHaloCommercialStore((s) => s.fetchQuote);
  const purchase = useHaloCommercialStore((s) => s.purchase);
  const redeem = useHaloCommercialStore((s) => s.redeem);
  const installIntegration = useHaloCommercialStore((s) => s.installIntegration);

  const [tab, setTab] = useState<'plans' | 'packs' | 'mcp'>('plans');
  const [authMode, setAuthMode] = useState<'password' | 'sms' | 'wechat'>('password');
  const [phoneInput, setPhoneInput] = useState('13800138000');
  const [passwordInput, setPasswordInput] = useState('User@2026');
  const [smsCodeInput, setSmsCodeInput] = useState('');
  const [wechatUrl, setWechatUrl] = useState('');
  const [redeemInput, setRedeemInput] = useState('');
  const [busy, setBusy] = useState(false);

  return (
    <Dialog.Root open={open} onOpenChange={setOpen}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-[1200] bg-black/55 backdrop-blur-xs" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-[1200] max-h-[88vh] w-[min(860px,calc(100vw-32px))] -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-2xl border border-border bg-popover p-6 text-popover-foreground shadow-2xl outline-none">
          <div className="flex items-center justify-between gap-4 border-b border-border pb-4">
            <Dialog.Title className="flex items-center gap-2 text-lg font-semibold">
              <Crown className="size-5 text-amber-500" />
              {haloT(locale, 'modal.title')}
            </Dialog.Title>
            <div className="flex items-center gap-1.5">
              {(['plans', 'packs', 'mcp'] as const).map((k) => (
                <Button
                  key={k}
                  type="button"
                  size="sm"
                  variant={tab === k ? 'default' : 'outline'}
                  onClick={() => setTab(k)}
                >
                  {haloT(locale, k === 'plans' ? 'modal.tabPlans' : k === 'packs' ? 'modal.tabPacks' : 'modal.tabMcp')}
                </Button>
              ))}
            </div>
          </div>

          {tab === 'plans' ? (
            <div className="mt-4 space-y-4">
              <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3.5 py-2.5 text-xs leading-relaxed">
                {haloT(locale, 'modal.lifetimeRule')}
              </div>

              {activeQuote ? (
                <div className="rounded-xl border border-indigo-500/40 bg-indigo-500/10 p-3.5 text-xs">
                  <div className="font-semibold">
                    分段公平折抵预览：{activeQuote.from_plan_code} → {activeQuote.to_plan_code}
                  </div>
                  <div className="mt-1 flex flex-wrap gap-4 tabular-nums">
                    <span>原价：¥{(activeQuote.original_fen / 100).toFixed(2)}</span>
                    <span>旧卡折抵：-¥{(activeQuote.prorated_credit_fen / 100).toFixed(2)}</span>
                    <span className="font-semibold text-amber-500">
                      实付补差价：¥{(activeQuote.payable_fen / 100).toFixed(2)}
                    </span>
                    <span>立得积分：⚡{activeQuote.immediate_grant_credits}</span>
                  </div>
                </div>
              ) : null}

              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                {plans.map((p) => {
                  const hasPromo = p.promo_price_fen !== null && p.promo_limit > 0 && p.promo_sold < p.promo_limit;
                  const effFen = hasPromo ? p.promo_price_fen! : p.price_fen;
                  const isSame = tierLevel > 0 && tierLevel === p.tier_level;
                  const isLower = tierLevel > p.tier_level;
                  const isUpgrade = tierLevel > 0 && p.tier_level > tierLevel;

                  return (
                    <div
                      key={p.code}
                      className="flex flex-col justify-between rounded-xl border border-border bg-background/60 p-4"
                    >
                      <div>
                        <div className="flex items-center justify-between gap-1">
                          <span className="font-semibold">{p.name}</span>
                          {hasPromo ? (
                            <span className="rounded bg-amber-500/20 px-1.5 py-0.5 text-[11px] text-amber-500">
                              早鸟 {p.promo_limit - p.promo_sold} 席
                            </span>
                          ) : null}
                        </div>
                        <div className="mt-2 text-2xl font-bold tabular-nums">
                          ¥{(effFen / 100).toFixed(0)}
                          {hasPromo ? (
                            <span className="ml-1.5 text-xs font-normal text-muted-foreground line-through">
                              ¥{(p.price_fen / 100).toFixed(0)}
                            </span>
                          ) : null}
                        </div>
                        <p className="mt-2 text-xs text-muted-foreground">
                          {p.duration_unit === 'lifetime'
                            ? `终身会员权益 · 开卡赠 ${p.initial_grant_credits} 积分`
                            : `每 30 天发 ${p.cycle_grant_credits} 积分 × ${p.grant_cycles_limit} 期`}
                        </p>
                      </div>
                      <div className="mt-4 space-y-1.5">
                        {isUpgrade ? (
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="w-full text-xs"
                            onClick={() => void fetchQuote(p.code)}
                          >
                            查看补差价明细
                          </Button>
                        ) : null}
                        <Button
                          type="button"
                          size="sm"
                          className="w-full"
                          disabled={busy || isSame || isLower}
                          onClick={async () => {
                            setBusy(true);
                            try {
                              await purchase(isUpgrade ? 'subscription_upgrade' : 'subscription', p.code);
                              toast.success(`已开通 ${p.name}`);
                            } catch (err) {
                              toast.error(err instanceof Error ? err.message : String(err));
                            } finally {
                              setBusy(false);
                            }
                          }}
                        >
                          {isSame
                            ? haloT(locale, 'modal.sameTierBtn')
                            : isLower
                              ? haloT(locale, 'modal.lowerTierBtn')
                              : isUpgrade
                                ? haloT(locale, 'modal.upgradeBtn')
                                : haloT(locale, 'modal.buyBtn')}
                        </Button>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          ) : null}

          {tab === 'packs' ? (
            <div className="mt-4 space-y-4">
              <div className="grid gap-3 sm:grid-cols-3">
                {packs.map((pk) => (
                  <div key={pk.code} className="rounded-xl border border-border bg-background/60 p-4">
                    <div className="font-semibold">{pk.name}</div>
                    <div className="mt-1 flex items-center gap-1 text-lg font-bold text-amber-500 tabular-nums">
                      <Zap className="size-4" />
                      {pk.credits + pk.bonus_credits}
                    </div>
                    <div className="mt-1 text-xs text-muted-foreground">
                      永久有效 · ¥{(pk.price_fen / 100).toFixed(0)}
                    </div>
                    <Button
                      type="button"
                      size="sm"
                      className="mt-3 w-full"
                      disabled={busy || tierLevel < pk.min_tier_level}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          await purchase('credit_pack', pk.code);
                          toast.success(`已充值 ${pk.name}`);
                        } catch (err) {
                          toast.error(err instanceof Error ? err.message : String(err));
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      立即购买
                    </Button>
                  </div>
                ))}
              </div>
              <div className="flex items-center gap-2 rounded-xl border border-border p-3.5">
                <Sparkles className="size-4 shrink-0 text-amber-500" />
                <Input
                  value={redeemInput}
                  onChange={(e) => setRedeemInput(e.target.value)}
                  placeholder={haloT(locale, 'modal.redeemPlaceholder')}
                />
                <Button
                  type="button"
                  disabled={busy || !redeemInput.trim()}
                  onClick={async () => {
                    setBusy(true);
                    try {
                      await redeem(redeemInput.trim());
                      setRedeemInput('');
                      toast.success('兑换成功');
                    } catch (err) {
                      toast.error(err instanceof Error ? err.message : String(err));
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  {haloT(locale, 'modal.redeemBtn')}
                </Button>
              </div>
            </div>
          ) : null}

          {tab === 'mcp' ? (
            <div className="mt-4 space-y-4">
              <div className="rounded-xl border border-border p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="text-sm font-semibold">
                    云端商业账户 {signedIn ? `（已登录手机号：${accountName}）` : '（手机号主键登录）'}
                  </div>
                  <div className="flex items-center gap-1">
                    {(['password', 'sms', 'wechat'] as const).map((m) => (
                      <Button
                        key={m}
                        type="button"
                        size="sm"
                        variant={authMode === m ? 'default' : 'outline'}
                        onClick={() => setAuthMode(m)}
                      >
                        {m === 'password' ? '手机号密码' : m === 'sms' ? '短信验证码' : '微信扫码'}
                      </Button>
                    ))}
                  </div>
                </div>

                {authMode === 'password' ? (
                  <div className="mt-3 flex flex-wrap gap-2">
                    <Input
                      className="max-w-xs"
                      placeholder="11 位手机号"
                      value={phoneInput}
                      onChange={(e) => setPhoneInput(e.target.value)}
                    />
                    <Input
                      className="max-w-xs"
                      type="password"
                      placeholder="登录密码"
                      value={passwordInput}
                      onChange={(e) => setPasswordInput(e.target.value)}
                    />
                    <Button
                      type="button"
                      disabled={busy}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          await login(phoneInput, passwordInput);
                          toast.success('手机号账号已登录并完成本机 Ed25519 权益验签');
                        } catch (err) {
                          toast.error(err instanceof Error ? err.message : String(err));
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      登录云账号
                    </Button>
                  </div>
                ) : null}

                {authMode === 'sms' ? (
                  <div className="mt-3 flex flex-wrap gap-2">
                    <Input
                      className="max-w-xs"
                      placeholder="11 位手机号"
                      value={phoneInput}
                      onChange={(e) => setPhoneInput(e.target.value)}
                    />
                    <Input
                      className="max-w-[140px]"
                      placeholder="6 位短信验证码"
                      value={smsCodeInput}
                      onChange={(e) => setSmsCodeInput(e.target.value)}
                    />
                    <Button
                      type="button"
                      variant="outline"
                      disabled={busy}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          const sec = await sendSmsCode(phoneInput);
                          toast.success(`验证码已发送（${sec}s 后可重发）`);
                        } catch (err) {
                          toast.error(err instanceof Error ? err.message : String(err));
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      获取验证码
                    </Button>
                    <Button
                      type="button"
                      disabled={busy || !smsCodeInput.trim()}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          await loginBySms(phoneInput, smsCodeInput.trim());
                          toast.success('短信验证码登录成功并完成权益验签');
                        } catch (err) {
                          toast.error(err instanceof Error ? err.message : String(err));
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      短信登录
                    </Button>
                  </div>
                ) : null}

                {authMode === 'wechat' ? (
                  <div className="mt-3 space-y-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <Button
                        type="button"
                        disabled={busy}
                        onClick={async () => {
                          setBusy(true);
                          try {
                            const url = await fetchWeChatQrUrl();
                            setWechatUrl(url);
                            window.open(url, '_blank', 'noopener,noreferrer');
                          } catch (err) {
                            toast.error(err instanceof Error ? err.message : String(err));
                          } finally {
                            setBusy(false);
                          }
                        }}
                      >
                        获取微信开放平台扫码授权
                      </Button>
                      <span className="text-xs text-muted-foreground">
                        扫码后自动关联或引导绑定手机号主键账号
                      </span>
                    </div>
                    {wechatUrl ? (
                      <div className="truncate text-xs text-muted-foreground">授权链接：{wechatUrl}</div>
                    ) : null}
                  </div>
                ) : null}

                <div className="mt-2 text-xs text-muted-foreground">
                  硬件指纹：{deviceFp || 'initializing...'} · 本地 MCP：{mcpEndpoint}
                </div>
              </div>
              <div className="flex flex-wrap gap-2">
                {(['cursor_mcp', 'claude_mcp', 'halo_skill'] as const).map((target) => (
                  <Button
                    key={target}
                    type="button"
                    variant="outline"
                    onClick={async () => {
                      try {
                        const p = await installIntegration(target);
                        toast.success(`已写入：${p}`);
                      } catch (err) {
                        toast.error(err instanceof Error ? err.message : String(err));
                      }
                    }}
                  >
                    <Terminal className="mr-1.5 size-4" />
                    {haloT(
                      locale,
                      target === 'cursor_mcp'
                        ? 'modal.installCursor'
                        : target === 'claude_mcp'
                          ? 'modal.installClaude'
                          : 'modal.installSkill',
                    )}
                  </Button>
                ))}
              </div>
            </div>
          ) : null}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
