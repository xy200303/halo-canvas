import { useEffect, useState } from 'react';
import { Dialog } from 'radix-ui';
import { Clock, ExternalLink, QrCode, RefreshCw, ShieldCheck, X } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@infinite-canvas/plugin-sdk/ui/button';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { formatCashYuan, toDecimal } from '../../../shared/billingDisplay';
import { useHaloCommercialStore } from './useHaloCommercialStore';

function formatCountdown(expiresAtISO: string): { text: string; expired: boolean } {
  const target = new Date(expiresAtISO).getTime();
  if (Number.isNaN(target)) return { text: '15:00', expired: false };
  const diffSec = Math.max(0, Math.floor((target - Date.now()) / 1000));
  if (diffSec <= 0) return { text: '00:00', expired: true };
  const mm = String(Math.floor(diffSec / 60)).padStart(2, '0');
  const ss = String(diffSec % 60).padStart(2, '0');
  return { text: `${mm}:${ss}`, expired: false };
}

export function HaloPaymentCheckoutModal() {
  const order = useHaloCommercialStore((s) => s.checkoutOrder);
  const locale = useHaloCommercialStore((s) => s.locale);
  const switchCheckoutChannel = useHaloCommercialStore((s) => s.switchCheckoutChannel);
  const pollCheckoutOrder = useHaloCommercialStore((s) => s.pollCheckoutOrder);
  const cancelCheckoutOrder = useHaloCommercialStore((s) => s.cancelCheckoutOrder);
  const closeCheckoutModal = useHaloCommercialStore((s) => s.closeCheckoutModal);

  const [switching, setSwitching] = useState(false);
  const [checking, setChecking] = useState(false);
  const [countdown, setCountdown] = useState<{ text: string; expired: boolean }>({
    text: '15:00',
    expired: false,
  });

  useEffect(() => {
    if (!order) return;
    setCountdown(formatCountdown(order.expires_at));
    const tick = window.setInterval(() => {
      setCountdown(formatCountdown(order.expires_at));
    }, 1000);
    return () => window.clearInterval(tick);
  }, [order]);

  useEffect(() => {
    if (!order || order.status !== 'pending' || countdown.expired) return;
    const poll = window.setInterval(() => {
      void pollCheckoutOrder(order.order_no)
        .then((res) => {
          if (res.status === 'paid') {
            toast.success(
              locale === 'en-US'
                ? 'Payment confirmed, entitlements activated!'
                : '扫码支付成功，权益与算力已实时到账',
            );
          }
        })
        .catch(() => undefined);
    }, 2500);
    return () => window.clearInterval(poll);
  }, [countdown.expired, locale, order, pollCheckoutOrder]);

  if (!order) return null;

  const isEn = locale === 'en-US';
  const activeChannel = order.pay_channel === 'wechat_native' ? 'wechat_native' : 'alipay_qr';
  const availableChannels = (
    order.available_channels && order.available_channels.length > 0
      ? order.available_channels
      : [activeChannel]
  ).filter((ch): ch is 'wechat_native' | 'alipay_qr' => ch === 'wechat_native' || ch === 'alipay_qr');
  const discountDec = toDecimal(order.discount_yuan);

  const handleSwitchChannel = async (ch: 'wechat_native' | 'alipay_qr') => {
    if (ch === activeChannel || switching) return;
    setSwitching(true);
    try {
      await switchCheckoutChannel(order.order_no, ch);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setSwitching(false);
    }
  };

  const handleManualCheck = async () => {
    setChecking(true);
    try {
      const updated = await pollCheckoutOrder(order.order_no);
      if (updated.status === 'paid') {
        toast.success(isEn ? 'Payment confirmed!' : '支付已确认，权益已生效');
      } else {
        toast.message(
          isEn
            ? 'Waiting for payment confirmation from gateway…'
            : '暂未收到支付成功通知，请完成扫码后稍候片刻',
        );
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    } finally {
      setChecking(false);
    }
  };

  return (
    <Dialog.Root open={Boolean(order)} onOpenChange={(next) => !next && closeCheckoutModal()}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-[1100] flex items-center justify-center bg-black/60 p-4 backdrop-blur-[2px]">
          <Dialog.Content
            aria-describedby={undefined}
            className="workbench-dialog relative w-full max-w-[460px] overflow-hidden rounded-2xl bg-(--workbench-elevated-panel) text-(--workbench-elevated-text) shadow-2xl outline-none"
          >
            <header className="flex items-center justify-between border-b border-stone-200/80 px-6 py-4 dark:border-white/10">
              <div className="flex items-center gap-2">
                <QrCode className="size-4 text-muted-foreground" />
                <Dialog.Title className="m-0 text-base font-semibold">
                  {isEn ? 'Scan QR to Pay' : '扫码收银台'}
                </Dialog.Title>
              </div>
              <Dialog.Close
                aria-label={isEn ? 'Close' : '关闭'}
                className="grid size-8 cursor-pointer place-items-center rounded text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
              >
                <X className="size-4" />
              </Dialog.Close>
            </header>

            <div className="space-y-4 p-6">
              {/* Order Summary */}
              <div className="rounded-xl border border-border/70 bg-foreground/[0.025] px-4 py-3.5">
                <div className="flex items-baseline justify-between gap-3">
                  <span className="truncate text-sm font-medium">
                    {order.subject_label || order.target_id}
                  </span>
                  <span className="text-2xl font-semibold tabular-nums">
                    {formatCashYuan(order.payable_yuan, { minDecimals: 2 })}
                  </span>
                </div>
                <div className="mt-1.5 flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
                  <span className="font-mono">{order.order_no}</span>
                  {discountDec.gt(0) ? (
                    <span className="tabular-nums text-emerald-600 dark:text-emerald-400">
                      {isEn
                        ? `Prorated -${formatCashYuan(order.discount_yuan, { minDecimals: 2 })}`
                        : `已折抵 -${formatCashYuan(order.discount_yuan, { minDecimals: 2 })}`}
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 tabular-nums">
                      <Clock className="size-3" />
                      {countdown.expired
                        ? isEn
                          ? 'Order expired'
                          : '订单已超时释放'
                        : isEn
                          ? `Expires in ${countdown.text}`
                          : `锁单剩余 ${countdown.text}`}
                    </span>
                  )}
                </div>
              </div>

              {/* Payment Channel Header / Switcher (renders only live configured channels) */}
              {availableChannels.length > 1 ? (
                <div className="grid grid-cols-2 gap-2 rounded-xl bg-foreground/[0.05] p-1">
                  {availableChannels.map((ch) => {
                    const active = activeChannel === ch;
                    return (
                      <button
                        key={ch}
                        type="button"
                        disabled={switching || countdown.expired}
                        onClick={() => void handleSwitchChannel(ch)}
                        className={cn(
                          'flex h-9 cursor-pointer items-center justify-center gap-2 rounded-lg text-xs font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-45',
                          active
                            ? 'bg-background text-foreground shadow-xs'
                            : 'text-muted-foreground hover:text-foreground',
                        )}
                      >
                        <span
                          className={cn(
                            'size-2 rounded-full',
                            ch === 'wechat_native' ? 'bg-emerald-500' : 'bg-sky-500',
                          )}
                        />
                        <span>
                          {ch === 'wechat_native'
                            ? isEn
                              ? 'WeChat Pay'
                              : '微信扫码支付'
                            : isEn
                              ? 'Alipay'
                              : '支付宝扫码'}
                        </span>
                      </button>
                    );
                  })}
                </div>
              ) : (
                <div className="flex h-9 items-center justify-center gap-2 rounded-xl border border-border/70 bg-foreground/[0.03] text-xs font-medium text-foreground">
                  <span
                    className={cn(
                      'size-2 rounded-full',
                      activeChannel === 'wechat_native' ? 'bg-emerald-500' : 'bg-sky-500',
                    )}
                  />
                  <span>
                    {activeChannel === 'wechat_native'
                      ? isEn
                        ? 'WeChat Pay Official QR'
                        : '微信官方扫码支付'
                      : isEn
                        ? 'Alipay Official QR'
                        : '支付宝官方扫码支付'}
                  </span>
                </div>
              )}

              {/* QR Canvas */}
              <div className="flex flex-col items-center justify-center rounded-xl border border-border/70 py-5">
                <div className="relative grid size-48 place-items-center overflow-hidden rounded-xl border border-stone-200 bg-white p-2.5">
                  {order.qr_svg_data_url ? (
                    <img
                      src={order.qr_svg_data_url}
                      alt="Payment QR Code"
                      className={cn('size-full object-contain', countdown.expired && 'opacity-20 blur-[2px]')}
                    />
                  ) : (
                    <QrCode className="size-16 text-stone-400" />
                  )}
                  {countdown.expired ? (
                    <div className="absolute inset-0 flex items-center justify-center bg-black/55 px-3 text-center text-xs font-medium text-white">
                      {isEn ? 'Order Expired — Please Recreate' : '二维码已过期，请关闭后重新下单'}
                    </div>
                  ) : null}
                </div>

                <div className="mt-3 flex items-center gap-1.5 text-xs text-muted-foreground">
                  <ShieldCheck className="size-3.5 text-emerald-500" />
                  <span>
                    {activeChannel === 'wechat_native'
                      ? isEn
                        ? 'Open WeChat and scan to complete payment'
                        : '请使用手机微信「扫一扫」完成支付，到账自动激活'
                      : isEn
                        ? 'Open Alipay and scan to complete payment'
                        : '请使用手机支付宝「扫一扫」完成支付，到账自动激活'}
                  </span>
                </div>

                {activeChannel === 'alipay_qr' &&
                !countdown.expired &&
                /^https?:\/\//i.test(order.code_url || '') ? (
                  <button
                    type="button"
                    onClick={() => window.open(order.code_url, '_blank', 'noopener,noreferrer')}
                    className="mt-2.5 inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-border/70 bg-foreground/[0.035] px-3 py-1.5 text-xs font-medium text-foreground/90 transition-colors hover:bg-foreground/[0.07] hover:text-foreground"
                  >
                    <ExternalLink className="size-3.5 text-sky-500" />
                    <span>
                      {isEn ? 'Open Alipay Web Cashier in Browser' : '在浏览器打开支付宝网页收银台'}
                    </span>
                  </button>
                ) : null}
              </div>

              {/* Footer Actions */}
              <div className="flex items-center justify-between gap-2.5 pt-1">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={checking}
                  onClick={async () => {
                    setChecking(true);
                    try {
                      await cancelCheckoutOrder(order.order_no);
                      toast.message(isEn ? 'Pending order cancelled' : '已取消该笔待支付订单');
                    } catch (err) {
                      toast.error(err instanceof Error ? err.message : String(err));
                    } finally {
                      setChecking(false);
                    }
                  }}
                >
                  {isEn ? 'Cancel Order' : '取消订单'}
                </Button>

                <Button
                  type="button"
                  size="sm"
                  disabled={checking || countdown.expired}
                  onClick={() => void handleManualCheck()}
                >
                  <RefreshCw className={cn('size-3.5', checking && 'animate-spin')} />
                  <span>{isEn ? 'I Have Paid' : '我已完成支付'}</span>
                </Button>
              </div>
            </div>
          </Dialog.Content>
        </Dialog.Overlay>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
