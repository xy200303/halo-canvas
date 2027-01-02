import { useQuery } from '@tanstack/react-query';
import { HistoryIcon, UserIcon, WalletIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { adminRequest } from '@/api/client';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';
import { PersonalDetails } from './PersonalDetails';
import { PersonalHistory, type PersonalWalletPayload } from './PersonalHistory';
import { SidePanelModal } from './SidePanelModal';

type PersonalTab = 'account' | 'ledger' | 'usage-logs';

export function PersonalCenterModal({
  token,
  onClose,
  onCredentialsChanged,
}: {
  token: string;
  onClose: () => void;
  onCredentialsChanged: () => void;
}) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<PersonalTab>('account');

  const sections = [
    { key: 'account' as const, icon: <UserIcon />, label: t('personalCenter.profile') },
    { key: 'ledger' as const, icon: <WalletIcon />, label: t('personalBilling.ledger') },
    { key: 'usage-logs' as const, icon: <HistoryIcon />, label: t('personalBilling.calls') },
  ];

  return (
    <SidePanelModal
      title={t('personalCenter.title')}
      active={tab}
      sections={sections}
      onSelect={setTab}
      onClose={onClose}
    >
      {tab === 'account' ? (
        <AccountProfileSection token={token} onCredentialsChanged={onCredentialsChanged} />
      ) : (
        <PersonalHistory key={tab} token={token} kind={tab} />
      )}
    </SidePanelModal>
  );
}

function AccountProfileSection({
  token,
  onCredentialsChanged,
}: {
  token: string;
  onCredentialsChanged: () => void;
}) {
  const { t } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const role = useAdminStore((s) => s.role);

  const walletQuery = useQuery({
    queryKey: ['personal-wallet', sessionKey],
    queryFn: ({ signal }) => adminRequest<PersonalWalletPayload>('/api/v1/me/wallet', { token, signal }),
  });

  const wallet = walletQuery.data?.wallet;
  const entitlement = walletQuery.data?.entitlement;
  const walletAvailable = wallet?.available_yuan ?? wallet?.available;
  const walletFrozen = wallet?.frozen_yuan ?? wallet?.frozen;
  const walletBalance = wallet?.balance_yuan ?? wallet?.balance;
  const hasFrozen = Boolean(wallet && toDecimal(walletFrozen).gt(0));

  return (
    <section className="grid min-w-0 gap-1 [overflow-wrap:anywhere] [&_dl]:m-0 [&_dl>div]:flex [&_dl>div]:flex-wrap [&_dl>div]:items-center [&_dl>div]:justify-between [&_dl>div]:gap-2 [&_dl>div]:border-0 [&_dl>div]:border-b [&_dl>div]:border-solid [&_dl>div]:border-border [&_dl>div]:py-4 [&_dt]:text-muted-foreground [&_dd]:m-0 [&_dd]:flex [&_dd]:flex-wrap [&_dd]:items-center [&_dd]:gap-2">
      <PersonalDetails onCredentialsChanged={onCredentialsChanged} />
      <dl>
        <div>
          <dt>{t('personalBilling.available')}</dt>
          <dd className="tabular-nums">
            <strong className="font-semibold text-foreground">
              {wallet ? formatYuan(walletAvailable, { minDecimals: 2, maxDecimals: 4 }) : '—'}
            </strong>
            {hasFrozen && wallet && (
              <span className="text-xs text-muted-foreground">
                ({t('personalBilling.frozenSummary', {
                  frozen: formatYuan(walletFrozen, { minDecimals: 2, maxDecimals: 4 }),
                  balance: formatYuan(walletBalance, { minDecimals: 2, maxDecimals: 4 }),
                })})
              </span>
            )}
          </dd>
        </div>
        {entitlement?.plan_name && (
          <div>
            <dt>{t('personalCenter.membership')}</dt>
            <dd>
              <span>{entitlement.plan_name}</span>
              <span className="text-xs text-muted-foreground">
                ({entitlement.expires_at ? formatBeijingDateTime(entitlement.expires_at) : t('billing.lifetimeLabel')})
              </span>
            </dd>
          </div>
        )}
        {role && (
          <div>
            <dt>{t('personalCenter.role')}</dt>
            <dd>
              <code>{role}</code>
            </dd>
          </div>
        )}
      </dl>
    </section>
  );
}
