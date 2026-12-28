import type { ReactNode } from 'react';
import { StickyNote } from 'lucide-react';
import type { Account, Category, Transaction } from '../lib/api';
import { useI18n } from '../i18n/context';
import { formatDate, formatMinor } from '../lib/money';
import { translateCategoryName } from '../lib/formatters';
import { accountTitle } from '../lib/accounts';
import { BankAvatar } from './AccountsPanel';
import { txTitle } from '../lib/txVisual';
import { TxIcon } from './TxIcon';
import { Button, StatusPill, cn } from './ui';

/**
 * One booking as a list row (phones, tablets and the overview): what it is (icon),
 * who, category and account, and the signed amount.
 */
export function TxRow({
  tx,
  category,
  account,
  unread,
  mark,
  onClick,
  expanded,
  children,
}: {
  tx: Transaction;
  category?: Category;
  account?: Account;
  unread?: boolean;
  /** Which source of a combined view the booking comes from. */
  mark?: ReactNode;
  onClick?: () => void;
  expanded?: boolean;
  children?: ReactNode;
}) {
  const { locale, t } = useI18n();
  const title = txTitle(tx);
  const pending = tx.status === 'pending';
  const catLabel = tx.is_internal_transfer
    ? t.transactions.internalTransfer
    : category
      ? translateCategoryName(category, locale)
      : t.app.uncategorized;
  const amountTone =
    tx.amount_minor > 0 ? 'status-positive' : tx.amount_minor < 0 ? 'status-critical' : 'text-foreground';
  const body = (
    <>
      <span className="relative shrink-0">
        <TxIcon tx={tx} category={category} />
        {unread && (
          <span
            aria-label={t.transactions.unread}
            title={t.transactions.unread}
            className="absolute -top-0.5 -left-0.5 h-2 w-2 rounded-full bg-primary"
          />
        )}
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-1.5">
          <span className="truncate text-sm font-medium">{title}</span>
          {pending && <StatusPill tone="warning">{t.transactions.pending}</StatusPill>}
          <DuplicatePill tx={tx} />
        </span>
        <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
          {mark && (
            <>
              {mark}
              <span aria-hidden="true">·</span>
            </>
          )}
          <span className="truncate">{catLabel}</span>
          {account && (
            <>
              <span aria-hidden="true">·</span>
              <BankAvatar account={account} size="sm" />
              <span className="hidden truncate sm:inline">{accountTitle(account, t.accountTypes)}</span>
            </>
          )}
        </span>
        {tx.note && <TxNote note={tx.note} />}
      </span>
      <span className="shrink-0 text-right">
        <span
          className={cn(
            'block font-data text-sm',
            pending ? 'font-medium' : 'font-semibold',
            amountTone
          )}
        >
          {formatMinor(tx.amount_minor, tx.currency, locale, { showSign: true })}
        </span>
        <span className="block font-data text-[11px] text-muted-foreground">{formatDate(tx.booking_date, locale)}</span>
      </span>
    </>
  );
  return (
    <li className={cn(pending && 'border-l-2 border-status-info/70 pl-1.5 opacity-75')}>
      {onClick ? (
        <button
          type="button"
          onClick={onClick}
          aria-expanded={expanded}
          className="flex w-full items-center gap-3 rounded-md px-1 py-2.5 text-left hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {body}
        </button>
      ) : (
        <div className="flex items-center gap-3 px-1 py-2.5">{body}</div>
      )}
      {expanded && children}
    </li>
  );
}

/** The users' own note on a booking. */
export function TxNote({ note }: { note: string }) {
  return (
    <span className="mt-0.5 flex items-start gap-1 text-xs text-foreground">
      <StickyNote className="mt-0.5 h-3 w-3 shrink-0 text-primary" aria-hidden="true" />
      <span className="min-w-0 break-words">{note}</span>
    </span>
  );
}

/** Marks an open duplicate suspect or (in the hidden-duplicates view) a hidden copy. */
export function DuplicatePill({ tx }: { tx: Transaction }) {
  const { t } = useI18n();
  if (tx.duplicate_state === 'suspect') return <StatusPill tone="warning">{t.transactions.suspect}</StatusPill>;
  if (tx.duplicate_of) return <StatusPill tone="neutral">{t.transactions.hiddenDuplicate}</StatusPill>;
  return null;
}

/**
 * The decision on a possible duplicate: a suspect is confirmed or kept, a hidden copy can
 * be restored (kept for good). Renders nothing for ordinary bookings.
 */
export function DuplicateActions({
  tx,
  onDecide,
  compact,
}: {
  tx: Transaction;
  onDecide: (action: 'confirm' | 'keep') => void | Promise<void>;
  compact?: boolean;
}) {
  const { t } = useI18n();
  if (tx.duplicate_state === 'suspect') {
    return (
      <div className={cn('space-y-1.5', compact && 'space-y-1')}>
        {!compact && <p className="text-xs text-muted-foreground">{t.transactions.suspectHint}</p>}
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="outline" onClick={() => void onDecide('confirm')}>
            {t.transactions.confirmDuplicate}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => void onDecide('keep')}>
            {t.transactions.keepBooking}
          </Button>
        </div>
      </div>
    );
  }
  if (tx.duplicate_of) {
    return (
      <Button size="sm" variant="outline" onClick={() => void onDecide('keep')}>
        {t.transactions.restoreBooking}
      </Button>
    );
  }
  return null;
}
