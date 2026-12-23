import { Fragment, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  ChevronRight,
  Eye,
  EyeOff,
  FolderInput,
  GitMerge,
  GripVertical,
  Layers,
  ListFilter,
  Pencil,
  UserRound,
} from 'lucide-react';
import { api, type Account, type Person } from '../lib/api';
import { useAccess } from '../lib/access';
import { useI18n } from '../i18n/context';
import { formatMinor } from '../lib/money';
import {
  accountSubtitle,
  accountTitle,
  bankHue,
  bankMonogram,
  groupAccounts,
  accountGroupOf,
  customGroupNames,
  groupNameForKey,
  PURPOSES,
  typePurpose,
  isFoldedAccount,
  moveAccount,
  totalsByCurrency,
  type AccountGrouping,
} from '../lib/accounts';
import { usePersistentState } from '../lib/usePersistentState';
import { ActionMenu, Button, GlassPanel, Input, Modal, PersonBadge, Select, cn } from './ui';

const MORE_KEY = '__more';

/** Card brand or bank logo from the server, else a monogram with a stable colour per bank. */
export function BankAvatar({ account, size = 'md' }: { account: Account; size?: 'sm' | 'md' }) {
  const { t } = useI18n();
  const [logoFailed, setLogoFailed] = useState(false);
  const mono = bankMonogram(account, t.accountTypes);
  const hue = bankHue(account.bank_name || mono);
  if (account.bank_logo && /^\/api\/v1\/(bank|merchant)-logos\//.test(account.bank_logo) && !logoFailed) {
    return (
      <span
        aria-hidden="true"
        className={cn(
          'inline-flex shrink-0 items-center justify-center overflow-hidden rounded-lg bg-white',
          size === 'sm' ? 'h-6 w-6' : 'h-9 w-9'
        )}
      >
        <img src={account.bank_logo} alt="" className="h-full w-full object-contain p-0.5" onError={() => setLogoFailed(true)} />
      </span>
    );
  }
  return (
    <span
      aria-hidden="true"
      className={cn(
        'inline-flex shrink-0 items-center justify-center rounded-lg font-bold tracking-tight text-white',
        size === 'sm' ? 'h-6 w-6 text-[9px]' : 'h-9 w-9 text-[11px]'
      )}
      style={{ backgroundColor: `hsl(${hue} 45% 38%)` }}
    >
      {mono}
    </span>
  );
}

interface Props {
  workspaceId: string;
  homeCurrency: string;
  accounts: Account[];
  persons: Person[];
  mergeCount: number;
  onChanged: () => void | Promise<void>;
}

/**
 * Account list for the overview: grouped (bank, person, type), manually ordered, groups
 * collapsible with the state kept on this device. A tap opens the account's transactions;
 * editing lives in the ⋯ menu.
 */
export function AccountsPanel({ workspaceId, homeCurrency, accounts, persons, mergeCount, onChanged }: Props) {
  const { locale, t } = useI18n();
  const navigate = useNavigate();
  const { edit, manage, share } = useAccess();
  const [grouping, setGrouping] = usePersistentState<AccountGrouping>('accounts.groupBy', 'purpose');
  const [collapsed, setCollapsed] = usePersistentState<string[]>('accounts.collapsed', [MORE_KEY]);
  const [renaming, setRenaming] = useState<Account | null>(null);
  const [assigning, setAssigning] = useState<Account | null>(null);
  const [regrouping, setRegrouping] = useState<Account | null>(null);
  const [dropKey, setDropKey] = useState<string | null>(null);
  const [dragId, setDragId] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [sourcesOf, setSourcesOf] = useState<Account | null>(null);
  const [openPockets, setOpenPockets] = useState<string[]>([]);

  const personById = useMemo(() => new Map(persons.map((p) => [p.id, p])), [persons]);
  // Currency pockets (same IBAN, other currency) are listed under their main account.
  const pocketsByParent = useMemo(() => {
    const ids = new Set(accounts.map((a) => a.id));
    const map = new Map<string, Account[]>();
    for (const a of accounts) {
      if (a.currency_parent_id && ids.has(a.currency_parent_id)) {
        map.set(a.currency_parent_id, [...(map.get(a.currency_parent_id) || []), a]);
      }
    }
    return map;
  }, [accounts]);
  const isPocket = (a: Account) => !!a.currency_parent_id && pocketsByParent.has(a.currency_parent_id);
  const visible = accounts.filter((a) => !isPocket(a) && !isFoldedAccount(a));
  const folded = accounts.filter((a) => !isPocket(a) && isFoldedAccount(a));
  const groups = useMemo(
    () =>
      groupAccounts(visible, grouping, {
        labels: t.accountTypes,
        unknownBank: t.accounts.unknownBank,
        unassigned: t.app.unassigned,
        personName: (id) => personById.get(id)?.name,
        purposeLabels: t.accounts.purposes,
      }),
    [visible, grouping, t, personById]
  );

  const isCollapsed = (key: string) => collapsed.includes(key);
  const toggle = (key: string) =>
    setCollapsed((prev) => (prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]));

  async function run(fn: () => Promise<unknown>) {
    setBusy(true);
    try {
      await fn();
      await onChanged();
    } finally {
      setBusy(false);
    }
  }

  const reorder = (id: string, target: string | 'up' | 'down') => {
    const ids = moveAccount(
      accounts.map((a) => a.id),
      id,
      target
    );
    if (ids.join() === accounts.map((a) => a.id).join()) return;
    void run(() => api.reorderAccounts(workspaceId, ids));
  };

  /**
   * Drop handler: reorders, and when the account lands in another group, moves it there
   * (own/purpose group or person, depending on the grouping).
   */
  const dropInto = (id: string, groupKey: string, groupLabel: string, beforeId?: string) => {
    const acc = accounts.find((a) => a.id === id);
    if (!acc) return;
    const from = groups.find((g) => g.accounts.some((a) => a.id === id))?.key;
    const ids = beforeId ? moveAccount(accounts.map((a) => a.id), id, beforeId) : accounts.map((a) => a.id);
    void run(async () => {
      if (from !== groupKey) {
        if (grouping === 'purpose') {
          const g = groupNameForKey(acc, groupKey, groupLabel);
          if (g !== null) await api.patchAccount(workspaceId, id, { group_name: g });
        } else if (grouping === 'person' && groupKey.startsWith('person:')) {
          await api.patchAccount(workspaceId, id, { person_id: groupKey.slice('person:'.length) });
        }
      }
      if (beforeId) await api.reorderAccounts(workspaceId, ids);
    });
  };

  function totals(list: Account[]) {
    return totalsByCurrency([...list, ...list.flatMap((a) => pocketsByParent.get(a.id) || [])])
      .slice(0, 2)
      .map((x) => formatMinor(x.minor, x.currency, locale))
      .join(' · ');
  }

  /** Pockets of an account: those with money always, empty ones behind "+N currencies". */
  function pocketRows(acc: Account) {
    const pockets = pocketsByParent.get(acc.id) || [];
    if (pockets.length === 0) return null;
    const open = openPockets.includes(acc.id);
    const empty = pockets.filter((p) => p.balance_minor === 0);
    const shown = pockets.filter((p) => p.balance_minor !== 0 || open);
    return (
      <>
        {shown.map((p) => (
          <li key={p.id} className="flex items-center gap-2 pl-6 md:pl-10">
            <Link
              to={`/transactions?account_id=${encodeURIComponent(p.id)}`}
              className="flex min-w-0 flex-1 items-center gap-2 rounded-md px-1 py-1.5 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              aria-label={`${accountTitle(p, t.accountTypes)}, ${t.accounts.showTransactions}`}
            >
              <span className="inline-flex h-6 min-w-6 items-center justify-center rounded-md bg-muted px-1 font-data text-[10px] font-semibold">
                {p.currency}
              </span>
              <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground">{accountTitle(p, t.accountTypes)}</span>
              <span className={cn('shrink-0 font-data text-xs font-semibold', p.balance_minor < 0 && 'status-critical')}>
                {formatMinor(p.balance_minor, p.currency, locale)}
              </span>
            </Link>
            <span className="w-9 shrink-0" aria-hidden="true" />
          </li>
        ))}
        {empty.length > 0 && (
          <li className="pl-6 md:pl-10">
            <button
              type="button"
              onClick={() => setOpenPockets((prev) => (open ? prev.filter((id) => id !== acc.id) : [...prev, acc.id]))}
              aria-expanded={open}
              className="inline-flex items-center gap-1.5 rounded-md px-1 py-1.5 text-xs font-medium text-muted-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Layers className="h-3.5 w-3.5" />
              {open
                ? t.accounts.pocketsHide
                : empty.length === 1
                  ? t.accounts.pocketsOne
                  : t.accounts.pocketsMore.replace('{count}', String(empty.length))}
            </button>
          </li>
        )}
      </>
    );
  }

  function row(acc: Account, idx: number, list: Account[], groupKey: string, groupLabel: string) {
    return (
      <Fragment key={acc.id}>
        {mainRow(acc, idx, list, groupKey, groupLabel)}
        {pocketRows(acc)}
      </Fragment>
    );
  }

  function mainRow(acc: Account, idx: number, list: Account[], groupKey: string, groupLabel: string) {
    const person = acc.person_id ? personById.get(acc.person_id) : undefined;
    const title = accountTitle(acc, t.accountTypes);
    const sources = acc.linked_sources || [];
    return (
      <li
        draggable={edit}
        onDragStart={(e) => {
          setDragId(acc.id);
          e.dataTransfer.effectAllowed = 'move';
        }}
        onDragEnd={() => setDragId(null)}
        onDragOver={(e) => {
          if (dragId && dragId !== acc.id) e.preventDefault();
        }}
        onDrop={(e) => {
          e.preventDefault();
          e.stopPropagation();
          if (dragId && dragId !== acc.id) dropInto(dragId, groupKey, groupLabel, acc.id);
          setDragId(null);
          setDropKey(null);
        }}
        className={cn(
          'group flex items-center gap-2 rounded-md transition-colors',
          dragId === acc.id && 'opacity-50'
        )}
      >
        {edit && <span
          className="hidden md:flex h-8 w-4 cursor-grab items-center justify-center text-muted-foreground/60 opacity-0 group-hover:opacity-100"
          title={t.accounts.dragHint}
          aria-hidden="true"
        >
          <GripVertical className="h-3.5 w-3.5" />
        </span>}
        <Link
          to={`/transactions?account_id=${encodeURIComponent(acc.id)}`}
          className="flex min-w-0 flex-1 items-center gap-3 rounded-md px-1 py-2 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          aria-label={`${title}, ${t.accounts.showTransactions}`}
        >
          <BankAvatar account={acc} />
          <span className="min-w-0 flex-1">
            <span className="flex items-center gap-1.5">
              <span className="truncate text-sm font-semibold">{title}</span>
              {acc.hidden && <EyeOff className="h-3 w-3 shrink-0 text-muted-foreground" aria-label={t.accounts.hide} />}
              {sources.length > 0 && (
                <span
                  className="inline-flex shrink-0 items-center gap-0.5 rounded-full border border-border px-1.5 text-[10px] font-medium text-muted-foreground"
                  title={sources.map((x) => x.name).join(', ')}
                >
                  <GitMerge className="h-2.5 w-2.5" aria-hidden="true" />
                  {(sources.length === 1 ? t.accounts.linkedBadge : t.accounts.linkedBadgeMany).replace(
                    '{count}',
                    String(sources.length)
                  )}
                </span>
              )}
            </span>
            <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <span className="truncate font-data">{accountSubtitle(acc, t.accountTypes, homeCurrency)}</span>
              {person && grouping !== 'person' && (
                <span className="inline-flex">
                  <PersonBadge name={person.name} shortName={person.short_name} isShared={person.is_shared} compact />
                </span>
              )}
            </span>
          </span>
          <span
            className={cn(
              'shrink-0 text-right font-data text-sm font-bold',
              acc.balance_minor < 0 && 'status-critical'
            )}
          >
            {formatMinor(acc.balance_minor, acc.currency, locale)}
          </span>
        </Link>
        <ActionMenu
          label={`${title}: ${t.accounts.menu}`}
          items={[
            {
              label: t.accounts.showTransactions,
              icon: <ListFilter className="h-3.5 w-3.5" />,
              onClick: () => navigate(`/transactions?account_id=${encodeURIComponent(acc.id)}`),
            },
            ...(edit ? [
            { label: t.accounts.rename, icon: <Pencil className="h-3.5 w-3.5" />, onClick: () => setRenaming(acc) },
            { label: t.accounts.changeGroup, icon: <FolderInput className="h-3.5 w-3.5" />, onClick: () => setRegrouping(acc) },
            ...(persons.length > 0
              ? [{ label: t.accounts.assignPerson, icon: <UserRound className="h-3.5 w-3.5" />, onClick: () => setAssigning(acc) }]
              : []),
            {
              label: t.accounts.moveUp,
              icon: <ArrowUp className="h-3.5 w-3.5" />,
              disabled: busy || (idx === 0 && list[0] === accounts[0]),
              onClick: () => reorder(acc.id, 'up'),
            },
            {
              label: t.accounts.moveDown,
              icon: <ArrowDown className="h-3.5 w-3.5" />,
              disabled: busy || acc.id === accounts[accounts.length - 1]?.id,
              onClick: () => reorder(acc.id, 'down'),
            },
            {
              label: acc.hidden ? t.accounts.unhide : t.accounts.hide,
              icon: acc.hidden ? <Eye className="h-3.5 w-3.5" /> : <EyeOff className="h-3.5 w-3.5" />,
              disabled: busy,
              onClick: () => void run(() => api.patchAccount(workspaceId, acc.id, { hidden: !acc.hidden })),
            },
            ] : []),
            ...(sources.length > 0
              ? [{ label: t.accounts.sources, icon: <Layers className="h-3.5 w-3.5" />, onClick: () => setSourcesOf(acc) }]
              : []),
            ...(manage ? [{ label: t.accounts.merge, icon: <GitMerge className="h-3.5 w-3.5" />, onClick: () => navigate('/import') }] : []),
          ]}
        />
      </li>
    );
  }

  function groupBlock(key: string, label: string, list: Account[], hint?: string) {
    const closed = isCollapsed(key);
    const droppable = key !== MORE_KEY && dragId !== null;
    return (
      <GlassPanel
        key={key}
        variant="compact"
        className={cn('space-y-1', droppable && dropKey === key && 'ring-2 ring-primary/60')}
        onDragOver={(e: React.DragEvent) => {
          if (!droppable) return;
          e.preventDefault();
          if (dropKey !== key) setDropKey(key);
        }}
        onDragLeave={() => setDropKey((k) => (k === key ? null : k))}
        onDrop={(e: React.DragEvent) => {
          if (!droppable || !dragId) return;
          e.preventDefault();
          dropInto(dragId, key, label);
          setDragId(null);
          setDropKey(null);
        }}
      >
        {label && (
          <button
            type="button"
            onClick={() => toggle(key)}
            aria-expanded={!closed}
            className="flex w-full items-center gap-2 rounded-md py-1 text-left hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {closed ? <ChevronRight className="h-4 w-4 shrink-0" /> : <ChevronDown className="h-4 w-4 shrink-0" />}
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm font-bold">{label}</span>
              {hint && <span className="block text-[11px] text-muted-foreground">{hint}</span>}
            </span>
            <span
              className={cn(
                'shrink-0 font-data text-sm font-bold',
                totalsByCurrency([...list, ...list.flatMap((a) => pocketsByParent.get(a.id) || [])])[0]?.minor < 0
                  ? 'status-critical'
                  : 'text-foreground'
              )}
            >
              {totals(list)}
            </span>
          </button>
        )}
        {!closed && <ul className="divide-y divide-border/50">{list.map((a, i) => row(a, i, list, key, label))}</ul>}
      </GlassPanel>
    );
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-base font-bold tracking-tight">{t.dashboard.accountsTitle}</h2>
        <div className="flex items-center gap-2">
          <Select
            aria-label={t.accounts.groupBy}
            value={grouping}
            onChange={(e) => setGrouping(e.target.value as AccountGrouping)}
            className="h-8 text-xs"
          >
            <option value="purpose">{t.accounts.groupPurpose}</option>
            <option value="bank">{t.accounts.groupBank}</option>
            <option value="person">{t.accounts.groupPerson}</option>
            <option value="type">{t.accounts.groupType}</option>
            <option value="none">{t.accounts.groupNone}</option>
          </Select>
          {!share && <Link to="/settings/connections" className="text-xs font-medium text-primary hover:underline">
            {t.nav.settings}
          </Link>}
        </div>
      </div>

      {manage && mergeCount > 0 && (
        <GlassPanel variant="compact" className="flex items-center gap-3">
          <GitMerge className="h-4 w-4 shrink-0 text-primary" />
          <div className="min-w-0 flex-1">
            <div className="text-sm font-semibold">
              {t.accounts.mergeBanner.replace('{count}', String(mergeCount * 2))}
            </div>
            <div className="text-xs text-muted-foreground">{t.accounts.mergeBannerHint}</div>
          </div>
          <Link to="/import">
            <Button size="sm" variant="outline">
              {t.accounts.review}
            </Button>
          </Link>
        </GlassPanel>
      )}

      {groups.map((g) => groupBlock(g.key, g.label, g.accounts))}
      {folded.length > 0 &&
        groupBlock(MORE_KEY, t.accounts.more.replace('{count}', String(folded.length)), folded, t.accounts.moreHint)}

      <SourcesModal
        account={sourcesOf}
        onClose={() => setSourcesOf(null)}
        onShowHidden={(acc) => {
          setSourcesOf(null);
          navigate(`/transactions?account_id=${encodeURIComponent(acc.id)}&duplicates=only`);
        }}
        onUnlink={manage ? (sourceId) => {
          setSourcesOf(null);
          void run(() => api.unlinkAccount(workspaceId, sourceId));
        } : undefined}
      />
      <RenameModal
        account={renaming}
        onClose={() => setRenaming(null)}
        onSave={(acc, nickname) => run(() => api.patchAccount(workspaceId, acc.id, { nickname }))}
      />
      <GroupModal
        account={regrouping}
        customGroups={customGroupNames(accounts)}
        onClose={() => setRegrouping(null)}
        onPick={(acc, groupName) => run(() => api.patchAccount(workspaceId, acc.id, { group_name: groupName }))}
      />
      <Modal open={!!assigning} title={t.accounts.assignPerson} onClose={() => setAssigning(null)} maxWidth="max-w-sm">
        {assigning && (
          <div className="space-y-2">
            {[{ id: '', name: t.app.unassigned }, ...persons].map((p) => (
              <button
                key={p.id || 'none'}
                type="button"
                onClick={() => {
                  const acc = assigning;
                  setAssigning(null);
                  void run(() => api.patchAccount(workspaceId, acc.id, { person_id: p.id }));
                }}
                className={cn(
                  'flex w-full items-center gap-2 rounded-md border border-border px-3 py-2.5 text-left text-sm hover:bg-muted',
                  (assigning.person_id || '') === p.id && 'border-primary bg-primary/10 font-semibold'
                )}
              >
                <UserRound className="h-4 w-4" />
                {p.name}
              </button>
            ))}
          </div>
        )}
      </Modal>
    </div>
  );
}

/** The sources linked into an account, with their counts and a way to split them off. */
function SourcesModal({
  account,
  onClose,
  onShowHidden,
  onUnlink,
}: {
  account: Account | null;
  onClose: () => void;
  onShowHidden: (acc: Account) => void;
  onUnlink?: (sourceId: string) => void;
}) {
  const { t } = useI18n();
  const sources = account?.linked_sources || [];
  const hidden = sources.reduce((n, s) => n + s.hidden_duplicates, 0);
  return (
    <Modal open={!!account} title={t.accounts.sourcesTitle} onClose={onClose} maxWidth="max-w-md">
      {account && (
        <div className="space-y-3">
          <p className="text-xs text-muted-foreground">{t.accounts.sourcesHint}</p>
          <div className="flex items-center gap-3 rounded-md border border-primary/40 bg-primary/5 px-3 py-2.5">
            <BankAvatar account={account} size="sm" />
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-semibold">{accountTitle(account, t.accountTypes)}</div>
              <div className="text-xs text-muted-foreground">{t.accounts.sourcesPrimary}</div>
            </div>
          </div>
          <ul className="space-y-2">
            {sources.map((src) => (
              <li key={src.account_id} className="flex items-center gap-3 rounded-md border border-border px-3 py-2.5">
                <GitMerge className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm font-medium">
                    {src.name}{' '}
                    <span className="text-xs font-normal text-muted-foreground">
                      · {t.accounts.sourceProviders[src.provider] || src.provider}
                    </span>
                  </div>
                  <div className="font-data text-xs text-muted-foreground">
                    {t.accounts.sourceLine
                      .replace('{count}', String(src.transaction_count))
                      .replace('{hidden}', String(src.hidden_duplicates))}
                  </div>
                </div>
                {onUnlink && <Button size="sm" variant="outline" onClick={() => onUnlink(src.account_id)}>
                  {t.accounts.unlink}
                </Button>}
              </li>
            ))}
          </ul>
          {onUnlink && <p className="text-[11px] text-muted-foreground">{t.accounts.unlinkHint}</p>}
          {hidden > 0 && (
            <div className="flex justify-end">
              <Button size="sm" variant="ghost" onClick={() => onShowHidden(account)}>
                {t.accounts.showHidden}
              </Button>
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}

function RenameModal({
  account,
  onClose,
  onSave,
}: {
  account: Account | null;
  onClose: () => void;
  onSave: (acc: Account, nickname: string) => Promise<void>;
}) {
  const { t } = useI18n();
  const [value, setValue] = useState('');
  const [openFor, setOpenFor] = useState<string | null>(null);
  if (account && openFor !== account.id) {
    setOpenFor(account.id);
    setValue(account.nickname || '');
  }
  if (!account && openFor !== null) setOpenFor(null);
  return (
    <Modal open={!!account} title={t.accounts.renameTitle} onClose={onClose} maxWidth="max-w-sm">
      {account && (
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault();
            const acc = account;
            onClose();
            void onSave(acc, value.trim());
          }}
        >
          <Input
            autoFocus
            value={value}
            maxLength={80}
            placeholder={accountTitle({ ...account, nickname: '' }, t.accountTypes)}
            onChange={(e) => setValue(e.target.value)}
            aria-label={t.accounts.renameTitle}
          />
          <p className="text-xs text-muted-foreground">{t.accounts.renameHint}</p>
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={onClose}>
              {t.accounts.cancel}
            </Button>
            <Button type="submit">{t.accounts.save}</Button>
          </div>
        </form>
      )}
    </Modal>
  );
}

/** Pick one of the purpose groups, an own group, or create a new own group. */
function GroupModal({
  account,
  customGroups,
  onClose,
  onPick,
}: {
  account: Account | null;
  customGroups: string[];
  onClose: () => void;
  onPick: (acc: Account, groupName: string) => Promise<void>;
}) {
  const { t } = useI18n();
  const [name, setName] = useState('');
  if (!account) return null;
  const current = accountGroupOf(account);
  const pick = (g: string) => {
    onClose();
    setName('');
    void onPick(account, g);
  };
  const option = (label: string, value: string, active: boolean) => (
    <button
      key={value || 'derived'}
      type="button"
      onClick={() => pick(value)}
      className={cn(
        'flex w-full items-center gap-2 rounded-md border border-border px-3 py-2.5 text-left text-sm hover:bg-muted',
        active && 'border-primary bg-primary/10 font-semibold'
      )}
    >
      <FolderInput className="h-4 w-4" />
      {label}
    </button>
  );
  return (
    <Modal open title={t.accounts.changeGroup} onClose={onClose} maxWidth="max-w-sm">
      <div className="space-y-2">
        {PURPOSES.map((p) =>
          option(
            t.accounts.purposes[p],
            p === typePurpose(account.account_type) ? '' : '@' + p,
            'purpose' in current && current.purpose === p
          )
        )}
        {customGroups.map((g) => option(g, g, 'custom' in current && current.custom.toLowerCase() === g.toLowerCase()))}
        <form
          className="flex gap-2 pt-2"
          onSubmit={(e) => {
            e.preventDefault();
            const n = name.trim();
            if (n && !n.startsWith('@')) pick(n);
          }}
        >
          <Input
            value={name}
            maxLength={40}
            placeholder={t.accounts.newGroup}
            aria-label={t.accounts.newGroup}
            onChange={(e) => setName(e.target.value)}
          />
          <Button type="submit" disabled={!name.trim() || name.trim().startsWith('@')}>
            {t.accounts.save}
          </Button>
        </form>
      </div>
    </Modal>
  );
}
