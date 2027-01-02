import { useQuery } from '@tanstack/react-query';
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  CopyIcon,
  LoaderCircleIcon,
  RefreshCwIcon,
  WalletIcon,
  XIcon,
} from 'lucide-react';
import { useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { adminRequest, normalizePage } from '@/api/client';
import { Button } from '@/components/ui/button';
import { DateRangePicker } from '@/components/ui/date-picker';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { cn } from '@/lib/utils';
import { formatBeijingDateTime } from '@/shared/beijingTime';
import { formatYuan, toDecimal } from '@/shared/money';
import { useAdminStore } from '@/stores/useAdminStore';

export type PersonalHistoryKind = 'ledger' | 'usage-logs';

export interface PersonalWalletPayload {
  wallet: {
    wallet_id?: string;
    user_id: string;
    currency?: string;
    balance?: string;
    balance_yuan?: string;
    frozen?: string;
    frozen_yuan?: string;
    available?: string;
    available_yuan?: string;
    ledger_seq?: number;
    status?: string;
  };
  entitlement?: {
    plan_code?: string;
    plan_name?: string;
    tier_level?: number;
    expires_at?: string | null;
  } | null;
}

interface PersonalLedgerEntryDTO {
  id: string;
  wallet_id?: string;
  seq: number;
  kind?: string;
  tx_type?: string;
  balance_before?: string;
  balance_before_yuan?: string;
  amount?: string;
  delta_yuan?: string;
  balance_after?: string;
  balance_after_yuan?: string;
  hold_id?: string;
  order_no?: string;
  ref_id?: string;
  remark?: string;
  created_at: string;
}

interface PersonalLedgerResponseDTO {
  items: PersonalLedgerEntryDTO[];
  list: PersonalLedgerEntryDTO[];
  total: number;
  page: number;
  page_size: number;
  spent_yuan?: string;
}

interface PersonalCallRecordDTO {
  id: string;
  media_type: string;
  model_key: string;
  call_mode?: string;
  channel_name?: string;
  protocol?: string;
  prompt_tokens: number;
  completion_tokens: number;
  cached_tokens: number;
  char_count?: number;
  usage_units: string;
  latency_ms: number;
  pricing_mode?: string;
  charged_yuan: string;
  status: string;
  billing_state: string;
  created_at: string;
}

const pageSize = 8;
const blank = { start: '', end: '', model: '', status: '', charge: '', kind: '' };

function dateBoundary(day: string, next = false): string {
  if (!next) {
    return `${day}T00:00:00+08:00`;
  }
  const [y, m, d] = day.split('-').map(Number);
  const utcNext = new Date(Date.UTC(y, m - 1, d + 1));
  const ny = String(utcNext.getUTCFullYear()).padStart(4, '0');
  const nm = String(utcNext.getUTCMonth() + 1).padStart(2, '0');
  const nd = String(utcNext.getUTCDate()).padStart(2, '0');
  return `${ny}-${nm}-${nd}T00:00:00+08:00`;
}

function buildQueryParams(fields: typeof blank, isLedger: boolean): Record<string, string> {
  const filters: Record<string, string> = {};
  if (fields.start) filters.from = dateBoundary(fields.start);
  if (fields.end) filters.until = dateBoundary(fields.end, true);
  if (isLedger) {
    if (fields.kind) filters.kind = fields.kind;
  } else {
    if (fields.model.trim()) filters.model = fields.model.trim();
    if (fields.status) filters.status = fields.status;
    if (fields.charge) filters.charge = fields.charge;
  }
  return filters;
}

function formatSignedAmount(raw: string): string {
  const dec = toDecimal(raw);
  if (dec.isNeg()) {
    return `−${formatYuan(dec.abs().toString(), { minDecimals: 2, maxDecimals: 4 })}`;
  }
  return `+${formatYuan(dec.toString(), { minDecimals: 2, maxDecimals: 4 })}`;
}

export function PersonalHistory({ token, kind }: { token: string; kind: PersonalHistoryKind }) {
  const { t, i18n } = useTranslation();
  const sessionKey = useAdminStore((s) => s.sessionKey);
  const isLedger = kind === 'ledger';
  const [form, setForm] = useState(blank);
  const [filters, setFilters] = useState<Record<string, string>>({});
  const [page, setPage] = useState(1);
  const [ledgerDetail, setLedgerDetail] = useState<PersonalLedgerEntryDTO | null>(null);
  const [ledgerOpen, setLedgerOpen] = useState(false);
  const [callDetail, setCallDetail] = useState<PersonalCallRecordDTO | null>(null);
  const [callOpen, setCallOpen] = useState(false);
  const detailTriggerId = useRef('');
  const [refreshing, setRefreshing] = useState(false);
  const label = (key: string) => t('personalBilling.' + key);

  const walletQuery = useQuery({
    queryKey: ['personal-wallet', sessionKey],
    enabled: isLedger,
    queryFn: ({ signal }) => adminRequest<PersonalWalletPayload>('/api/v1/me/wallet', { token, signal }),
  });

  const ledgerQuery = useQuery({
    queryKey: ['personal-ledger', sessionKey, page, filters],
    enabled: isLedger,
    queryFn: ({ signal }) =>
      adminRequest<PersonalLedgerResponseDTO>('/api/v1/me/ledger', {
        token,
        signal,
        query: { page, page_size: pageSize, ...filters },
      }),
  });

  const callsQuery = useQuery({
    queryKey: ['personal-usage-logs', sessionKey, page, filters],
    enabled: !isLedger,
    queryFn: async ({ signal }) => {
      const raw = await adminRequest<unknown>('/api/v1/me/usage-logs', {
        token,
        signal,
        query: { page, page_size: pageSize, ...filters },
      });
      return normalizePage<PersonalCallRecordDTO>(raw, page, pageSize);
    },
  });

  const activeQuery = isLedger ? ledgerQuery : callsQuery;
  const totalCount = isLedger ? (ledgerQuery.data?.total ?? 0) : (callsQuery.data?.total ?? 0);
  const totalPages = Math.max(1, Math.ceil(totalCount / pageSize));
  const wallet = walletQuery.data?.wallet;
  const walletAvailable = wallet?.available_yuan ?? wallet?.available;
  const walletFrozen = wallet?.frozen_yuan ?? wallet?.frozen;
  const walletBalance = wallet?.balance_yuan ?? wallet?.balance;
  const hasFrozen = Boolean(wallet && toDecimal(walletFrozen).gt(0));

  async function refreshBalance() {
    setRefreshing(true);
    try {
      await Promise.all([walletQuery.refetch(), ledgerQuery.refetch()]);
      void toast.success(label('refreshOK'));
    } catch {
      void toast.error(label('refreshError'));
    } finally {
      setRefreshing(false);
    }
  }

  function handleSearch(event: FormEvent) {
    event.preventDefault();
    if (form.start && form.end && form.start > form.end) {
      void toast.warning(label('badRange'));
      return;
    }
    setPage(1);
    setFilters(buildQueryParams(form, isLedger));
  }

  function clearFilters() {
    setForm(blank);
    setPage(1);
    setFilters({});
  }

  function formatCallUsage(record: PersonalCallRecordDTO) {
    if (record.billing_state === 'pending_usage' || record.billing_state === 'pending_verify') {
      return label('missing');
    }
    const tokens = (record.prompt_tokens || 0) + (record.completion_tokens || 0);
    if (tokens > 0 || record.pricing_mode === 'token' || record.media_type === 'text') {
      return `${tokens.toLocaleString(i18n.language)} Token`;
    }
    if (record.char_count && record.char_count > 0) {
      return `${record.char_count.toLocaleString(i18n.language)} Chars`;
    }
    const units = toDecimal(record.usage_units);
    return units.gt(0) ? `${units.toString()} ×` : '1 ×';
  }

  async function copyRecordId(id: string) {
    try {
      await navigator.clipboard.writeText(id);
      toast.success(t('common.copied'));
    } catch {
      toast.error(t('common.copyFailed'));
    }
  }

  const ledgerKindLabels: Record<string, string> = {
    consume: label('kindConsume'),
    topup: label('kindTopup'),
    grant: label('kindGrant'),
    refund: label('kindRefund'),
    reversal: label('kindReversal'),
  };

  const statusLabels: Record<string, string> = {
    succeeded: label('success'),
    failed: label('failed'),
    running: label('running'),
    queued: label('running'),
    refunded: label('kindRefund'),
    usage_missing: label('missing'),
  };

  const columns = isLedger
    ? ['time', 'bill', 'amount', 'balanceAfter', 'more']
    : ['time', 'model', 'usageColumn', 'statusColumn', 'more'];

  const ledgerRows = ledgerQuery.data?.items ?? ledgerQuery.data?.list ?? [];
  const callRows = callsQuery.data?.items ?? [];

  return (
    <section className="grid min-w-0 gap-4 text-sm tabular-nums">
      {isLedger && (
        <>
          <header className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="m-0 text-lg font-semibold text-foreground">{label('ledger')}</h2>
              <p className="m-0 mt-0.5 text-xs text-muted-foreground">{label('personal')}</p>
            </div>
            <Button
              variant="outline"
              className="pointer-fine:min-h-9"
              disabled={refreshing}
              onClick={() => void refreshBalance()}
            >
              <RefreshCwIcon className={cn(refreshing && 'is-spinning')} />
              {label('reload')}
            </Button>
          </header>

          <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-solid border-border bg-muted/35 px-5 py-4">
            <div className="min-w-0">
              <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
                <WalletIcon className="size-3.5 text-primary" />
                {t('personalBilling.available')}
              </span>
              <strong className="mt-1 block text-2xl font-semibold text-foreground">
                {wallet ? formatYuan(walletAvailable, { minDecimals: 2, maxDecimals: 4 }) : '—'}
              </strong>
              {hasFrozen && wallet && (
                <span className="mt-1 block text-xs text-muted-foreground">
                  {t('personalBilling.frozenSummary', {
                    frozen: formatYuan(walletFrozen, { minDecimals: 2, maxDecimals: 4 }),
                    balance: formatYuan(walletBalance, { minDecimals: 2, maxDecimals: 4 }),
                  })}
                </span>
              )}
            </div>
            <div className="ms-auto text-end">
              <span className="block text-xs text-muted-foreground">{label('spent')}</span>
              <strong className="mt-1 block text-lg font-semibold text-foreground">
                {ledgerQuery.data?.spent_yuan
                  ? formatYuan(ledgerQuery.data.spent_yuan, { minDecimals: 2, maxDecimals: 4 })
                  : '¥0.00'}
              </strong>
            </div>
          </div>
        </>
      )}

      <form className="flex flex-wrap items-end gap-2.5" onSubmit={handleSearch}>
        <div className="grid min-w-60 flex-1 basis-64 gap-1 sm:flex-none">
          <label htmlFor="personal-filter-range" className="text-xs text-muted-foreground">
            {label('dateRange')}
          </label>
          <DateRangePicker
            id="personal-filter-range"
            aria-label={label('dateRange')}
            value={{ start: form.start, end: form.end }}
            onValueChange={({ start, end }) => setForm({ ...form, start, end })}
          />
        </div>

        {isLedger ? (
          <div className="grid min-w-36 flex-1 basis-36 gap-1 sm:flex-none">
            <label htmlFor="personal-filter-kind" className="text-xs text-muted-foreground">
              {label('type')}
            </label>
            <Select
              id="personal-filter-kind"
              aria-label={label('type')}
              value={form.kind}
              options={[
                { value: '', label: t('common.all') },
                ...Object.entries(ledgerKindLabels).map(([value, text]) => ({ value, label: text })),
              ]}
              onValueChange={(nextKind) => setForm({ ...form, kind: nextKind })}
            />
          </div>
        ) : (
          <>
            <div className="grid min-w-36 flex-1 basis-36 gap-1 sm:flex-none">
              <label htmlFor="personal-filter-model" className="text-xs text-muted-foreground">
                {label('model')}
              </label>
              <Input
                id="personal-filter-model"
                className="pointer-fine:h-9"
                placeholder={label('models')}
                value={form.model}
                onChange={(event) => setForm({ ...form, model: event.target.value })}
              />
            </div>
            <div className="grid min-w-36 flex-1 basis-36 gap-1 sm:flex-none">
              <label htmlFor="personal-filter-status" className="text-xs text-muted-foreground">
                {t('common.status')}
              </label>
              <Select
                id="personal-filter-status"
                aria-label={label('allStatus')}
                value={form.status}
                options={[
                  { value: '', label: label('allStatus') },
                  { value: 'succeeded', label: label('success') },
                  { value: 'failed', label: label('failed') },
                  { value: 'usage_missing', label: label('missing') },
                ]}
                onValueChange={(status) => setForm({ ...form, status })}
              />
            </div>
            <div className="grid min-w-36 flex-1 basis-36 gap-1 sm:flex-none">
              <label htmlFor="personal-filter-charge" className="text-xs text-muted-foreground">
                {label('allCharges')}
              </label>
              <Select
                id="personal-filter-charge"
                aria-label={label('allCharges')}
                value={form.charge}
                options={[
                  { value: '', label: label('allCharges') },
                  { value: 'paid', label: label('paid') },
                  { value: 'free', label: label('noFee') },
                ]}
                onValueChange={(charge) => setForm({ ...form, charge })}
              />
            </div>
          </>
        )}

        <div className="flex items-center gap-1.5">
          <Button type="submit" variant="outline" className="pointer-fine:min-h-9">
            {label('query')}
          </Button>
          <Button variant="ghost" className="pointer-fine:min-h-9" onClick={clearFilters}>
            {label('clear')}
          </Button>
        </div>
      </form>

      <div className="overflow-hidden rounded-xl border border-solid border-border">
        <Table>
          <TableHeader>
            <TableRow>
              {columns.map((key) => (
                <TableHead
                  key={key}
                  className={cn(
                    (key === 'amount' || key === 'balanceAfter' || key === 'usageColumn' || key === 'more') && 'text-end',
                  )}
                >
                  {label(key)}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {activeQuery.isPending && (
              <TableRow>
                <TableCell colSpan={5} className="h-36 text-center text-muted-foreground">
                  <span className="inline-flex items-center gap-2" role="status">
                    <LoaderCircleIcon />
                    {t('common.loading')}
                  </span>
                </TableCell>
              </TableRow>
            )}
            {activeQuery.isError && (
              <TableRow>
                <TableCell colSpan={5} className="h-36 text-center">
                  <div className="inline-flex flex-col items-center gap-2" role="alert">
                    <span className="text-sm text-destructive">
                      {activeQuery.error instanceof Error ? activeQuery.error.message : t('common.loadFailed')}
                    </span>
                    <Button variant="outline" className="pointer-fine:min-h-9" onClick={() => void activeQuery.refetch()}>
                      {label('loadError')}
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            )}
            {!activeQuery.isPending && !activeQuery.isError && (isLedger ? ledgerRows.length === 0 : callRows.length === 0) && (
              <TableRow>
                <TableCell colSpan={5} className="h-36 text-center text-muted-foreground">
                  {label(isLedger ? 'noCharges' : 'noCalls')}
                </TableCell>
              </TableRow>
            )}

            {isLedger
              ? ledgerRows.map((entry) => {
                  const entryAmount = entry.delta_yuan ?? entry.amount ?? '0';
                  const entryBalanceAfter = entry.balance_after_yuan ?? entry.balance_after ?? '0';
                  const entryKind = entry.kind || entry.tx_type || '';
                  const positive = !toDecimal(entryAmount).isNeg();
                  return (
                    <TableRow key={entry.id}>
                      <TableCell className="whitespace-nowrap text-xs text-muted-foreground">
                        <time dateTime={entry.created_at}>{formatBeijingDateTime(entry.created_at)}</time>
                      </TableCell>
                      <TableCell>
                        <div>
                          <div className="font-medium text-foreground">{ledgerKindLabels[entryKind] ?? entryKind}</div>
                          <span className="block text-xs text-muted-foreground">
                            {entry.remark || entry.order_no || entry.ref_id || entry.hold_id || `#${entry.seq}`}
                          </span>
                        </div>
                      </TableCell>
                      <TableCell className="text-end">
                        <strong className={cn('font-semibold', positive ? 'text-success' : 'text-foreground')}>
                          {formatSignedAmount(entryAmount)}
                        </strong>
                      </TableCell>
                      <TableCell className="text-end text-muted-foreground">
                        {formatYuan(entryBalanceAfter, { minDecimals: 2, maxDecimals: 4 })}
                      </TableCell>
                      <TableCell className="text-end">
                        <Button
                          id={'personal-ledger-' + entry.id}
                          variant="link"
                          size="link"
                          aria-haspopup="dialog"
                          className="pointer-fine:min-h-8"
                          onClick={() => {
                            detailTriggerId.current = 'personal-ledger-' + entry.id;
                            setLedgerDetail(entry);
                            setLedgerOpen(true);
                          }}
                        >
                          {label('show')}
                        </Button>
                      </TableCell>
                    </TableRow>
                  );
                })
              : callRows.map((record) => {
                  const isMissing =
                    record.billing_state === 'pending_usage' || record.billing_state === 'pending_verify';
                  const stKey = isMissing ? 'usage_missing' : record.status;
                  const charged = toDecimal(record.charged_yuan).gt(0);
                  return (
                    <TableRow key={record.id}>
                      <TableCell className="whitespace-nowrap text-xs text-muted-foreground">
                        <time dateTime={record.created_at}>{formatBeijingDateTime(record.created_at)}</time>
                      </TableCell>
                      <TableCell>
                        <span className="font-medium text-foreground">{record.model_key}</span>
                        <span className="block text-xs text-muted-foreground">{record.media_type}</span>
                      </TableCell>
                      <TableCell className="text-end">
                        <div>{formatCallUsage(record)}</div>
                        <span className="block text-xs text-muted-foreground">
                          {formatYuan(record.charged_yuan, { minDecimals: 2, maxDecimals: 4 })}
                        </span>
                      </TableCell>
                      <TableCell>
                        <div>
                          <span
                            data-status={stKey}
                            className={cn(
                              'font-medium',
                              record.status === 'failed' && 'text-destructive',
                              isMissing && 'text-warning',
                            )}
                          >
                            {statusLabels[stKey] ?? record.status}
                          </span>
                          <span className="block text-xs text-muted-foreground">
                            {label(charged ? 'paid' : 'noFee')}
                          </span>
                        </div>
                      </TableCell>
                      <TableCell className="text-end">
                        <Button
                          id={'personal-call-' + record.id}
                          variant="link"
                          size="link"
                          aria-haspopup="dialog"
                          className="pointer-fine:min-h-8"
                          onClick={() => {
                            detailTriggerId.current = 'personal-call-' + record.id;
                            setCallDetail(record);
                            setCallOpen(true);
                          }}
                        >
                          {label('show')}
                        </Button>
                      </TableCell>
                    </TableRow>
                  );
                })}
          </TableBody>
        </Table>
      </div>

      {!activeQuery.isPending && !activeQuery.isError && (
        <footer className="flex flex-wrap items-center justify-between gap-3">
          <span className="text-xs text-muted-foreground">{t('personalBilling.records', { count: totalCount })}</span>
          {totalPages > 1 && (
            <div className="flex items-center gap-1.5">
              <Button
                variant="outline"
                size="icon"
                className="pointer-fine:size-8"
                disabled={page <= 1 || activeQuery.isFetching}
                aria-label={t('common.prevPage')}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
              >
                <ChevronLeftIcon />
              </Button>
              <span className="px-2 text-xs text-muted-foreground">
                {page} / {totalPages}
              </span>
              <Button
                variant="outline"
                size="icon"
                className="pointer-fine:size-8"
                disabled={page >= totalPages || activeQuery.isFetching}
                aria-label={t('common.nextPage')}
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              >
                <ChevronRightIcon />
              </Button>
            </div>
          )}
        </footer>
      )}

      {/* Ledger Detail Dialog */}
      <Dialog
        open={ledgerOpen}
        onOpenChange={setLedgerOpen}
        onOpenChangeComplete={(open) => {
          if (!open) setLedgerDetail(null);
        }}
      >
        <DialogContent
          className="w-[min(32rem,94vw)]"
          finalFocus={() => (detailTriggerId.current ? document.getElementById(detailTriggerId.current) : null)}
        >
          <div className="flex items-center justify-between gap-3">
            <DialogTitle>{label('billDetail')}</DialogTitle>
            <Button variant="ghost" size="icon" onClick={() => setLedgerOpen(false)} aria-label={t('common.close')}>
              <XIcon />
            </Button>
          </div>
          {ledgerDetail && (() => {
            const detailAmount = ledgerDetail.delta_yuan ?? ledgerDetail.amount ?? '0';
            const detailBefore = ledgerDetail.balance_before_yuan ?? ledgerDetail.balance_before ?? '0';
            const detailAfter = ledgerDetail.balance_after_yuan ?? ledgerDetail.balance_after ?? '0';
            const detailKind = ledgerDetail.kind || ledgerDetail.tx_type || '';
            const detailOrderNo = ledgerDetail.order_no || ledgerDetail.ref_id;
            return (
              <div className="grid gap-4 tabular-nums">
                <header className="flex flex-wrap items-center justify-between gap-2 border-0 border-b border-solid border-border pb-4">
                  <strong
                    className={cn(
                      'text-2xl font-semibold',
                      !toDecimal(detailAmount).isNeg() ? 'text-success' : 'text-foreground',
                    )}
                  >
                    {formatSignedAmount(detailAmount)}
                  </strong>
                  <span className="text-sm font-medium text-muted-foreground">
                    {ledgerKindLabels[detailKind] ?? detailKind} · #{ledgerDetail.seq}
                  </span>
                </header>
                <dl className="m-0 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-3 text-sm">
                  <dt className="text-muted-foreground">{label('time')}</dt>
                  <dd className="m-0 text-end">{formatBeijingDateTime(ledgerDetail.created_at)}</dd>

                  <dt className="text-muted-foreground">{label('balanceBefore')}</dt>
                  <dd className="m-0 text-end">{formatYuan(detailBefore, { minDecimals: 2, maxDecimals: 6 })}</dd>

                  <dt className="text-muted-foreground">{label('balanceAfter')}</dt>
                  <dd className="m-0 text-end font-medium">
                    {formatYuan(detailAfter, { minDecimals: 2, maxDecimals: 6 })}
                  </dd>

                  {detailOrderNo && (
                    <>
                      <dt className="text-muted-foreground">{label('orderNo')}</dt>
                      <dd className="m-0 text-end font-mono text-xs">{detailOrderNo}</dd>
                    </>
                  )}

                {ledgerDetail.remark && (
                  <>
                    <dt className="text-muted-foreground">{label('remark')}</dt>
                    <dd className="m-0 text-end [overflow-wrap:anywhere]">{ledgerDetail.remark}</dd>
                  </>
                )}

                <dt className="text-muted-foreground">{label('id')}</dt>
                <dd className="m-0 flex items-center justify-end gap-1 text-end [overflow-wrap:anywhere]">
                  <code className="font-mono text-xs">{ledgerDetail.id}</code>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="pointer-fine:size-7"
                    aria-label={t('common.copyValue', { label: label('id') })}
                    onClick={() => void copyRecordId(ledgerDetail.id)}
                  >
                    <CopyIcon className="size-3.5" />
                  </Button>
                </dd>
                </dl>
              </div>
            );
          })()}
        </DialogContent>
      </Dialog>

      {/* Call Detail Dialog */}
      <Dialog
        open={callOpen}
        onOpenChange={setCallOpen}
        onOpenChangeComplete={(open) => {
          if (!open) setCallDetail(null);
        }}
      >
        <DialogContent
          className="w-[min(32rem,94vw)]"
          finalFocus={() => (detailTriggerId.current ? document.getElementById(detailTriggerId.current) : null)}
        >
          <div className="flex items-center justify-between gap-3">
            <DialogTitle>{label('callDetail')}</DialogTitle>
            <Button variant="ghost" size="icon" onClick={() => setCallOpen(false)} aria-label={t('common.close')}>
              <XIcon />
            </Button>
          </div>
          {callDetail && (
            <div className="grid gap-4 tabular-nums">
              <header className="flex flex-wrap items-center justify-between gap-2 border-0 border-b border-solid border-border pb-4">
                <strong className="text-2xl font-semibold text-foreground">
                  {formatYuan(callDetail.charged_yuan, { minDecimals: 2, maxDecimals: 6 })}
                </strong>
                <span
                  className={cn(
                    'text-sm font-medium',
                    callDetail.status === 'failed' ? 'text-destructive' : 'text-muted-foreground',
                  )}
                >
                  {statusLabels[callDetail.status] ?? callDetail.status} /{' '}
                  {label(toDecimal(callDetail.charged_yuan).gt(0) ? 'paid' : 'noFee')}
                </span>
              </header>
              <dl className="m-0 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-3 text-sm">
                <dt className="text-muted-foreground">{label('model')}</dt>
                <dd className="m-0 text-end font-medium [overflow-wrap:anywhere]">
                  {callDetail.model_key} ({callDetail.media_type})
                </dd>

                <dt className="text-muted-foreground">{label('time')}</dt>
                <dd className="m-0 text-end">{formatBeijingDateTime(callDetail.created_at)}</dd>

                <dt className="text-muted-foreground">{label('usage')}</dt>
                <dd className="m-0 text-end">
                  <div>{formatCallUsage(callDetail)}</div>
                  {(callDetail.prompt_tokens > 0 || callDetail.completion_tokens > 0 || callDetail.cached_tokens > 0) && (
                    <span className="mt-0.5 block text-xs text-muted-foreground">
                      {t('personalBilling.tokenUsage', {
                        input: callDetail.prompt_tokens,
                        output: callDetail.completion_tokens,
                      })}
                      {' · '}
                      {t('personalBilling.cached', { count: callDetail.cached_tokens })}
                    </span>
                  )}
                </dd>

                <dt className="text-muted-foreground">{label('source')}</dt>
                <dd className="m-0 text-end">{callDetail.channel_name || callDetail.protocol || '—'}</dd>

                <dt className="text-muted-foreground">{label('elapsed')}</dt>
                <dd className="m-0 text-end">{t('personalBilling.duration', { ms: callDetail.latency_ms })}</dd>

                <dt className="text-muted-foreground">{label('id')}</dt>
                <dd className="m-0 flex items-center justify-end gap-1 text-end [overflow-wrap:anywhere]">
                  <code className="font-mono text-xs">{callDetail.id}</code>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="pointer-fine:size-7"
                    aria-label={t('common.copyValue', { label: label('id') })}
                    onClick={() => void copyRecordId(callDetail.id)}
                  >
                    <CopyIcon className="size-3.5" />
                  </Button>
                </dd>
              </dl>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </section>
  );
}
