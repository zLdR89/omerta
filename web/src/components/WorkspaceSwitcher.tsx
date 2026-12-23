import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronDown, Layers, Plus, UserPlus, Users } from 'lucide-react';
import { api, type Person, type Workspace } from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatMinor } from '../lib/money';
import { viewName } from '../lib/views';
import { SourceMark } from './SourceMark';
import { cn, personShortLabel } from './ui';
import { ViewEditor } from './ViewEditor';

const markKind = (ws: Workspace) => (ws.share ? 'share' : ws.kind);

/** The mark of a combined view, next to those of the workspaces. */
function ViewMark({ small }: { small?: boolean }) {
  return (
    <span className={cn('inline-flex shrink-0 items-center justify-center rounded-lg bg-primary text-primary-foreground', small ? 'h-8 w-8' : 'h-10 w-10')}>
      <Layers className={small ? 'h-4 w-4' : 'h-5 w-5'} />
    </span>
  );
}

function Avatar({ person, small }: { person?: Person; small?: boolean }) {
  return (
    <span
      className={cn(
        'inline-flex shrink-0 items-center justify-center rounded-full font-bold',
        small ? 'h-6 w-6 text-[10px]' : 'h-12 w-12 text-sm',
        person ? 'bg-primary/20 text-primary' : 'bg-muted text-muted-foreground'
      )}
    >
      {person ? personShortLabel(person.name, person.short_name) : <Users className={small ? 'h-3.5 w-3.5' : 'h-5 w-5'} />}
    </span>
  );
}

type Summary = { cash: number; accounts: number };

/** Cash balance and number of accounts per entry, loaded each time the list opens. */
function useSummaries(open: boolean, list: Workspace[]): Record<string, Summary> {
  const [summaries, setSummaries] = useState<Record<string, Summary>>({});
  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    for (const ws of list) {
      void Promise.all([api.listAccounts(ws.id), api.netWorth(ws.id, undefined, ws.default_currency)])
        .then(([a, nw]) => {
          if (cancelled) return;
          const own = (nw.net_worth || []).find((n) => n.currency === ws.default_currency);
          setSummaries((prev) => ({
            ...prev,
            [ws.id]: {
              cash: nw.consolidated?.cash_balance_minor ?? own?.cash_balance_minor ?? 0,
              accounts: (a.accounts || []).filter((x) => !x.hidden && !x.currency_parent_id).length,
            },
          }));
        })
        .catch(() => undefined); // the entry stays usable without its numbers
    }
    return () => {
      cancelled = true;
    };
  }, [open, list]);
  return summaries;
}

/**
 * One button for workspace and person, like in the app: the workspace's mark, its name only
 * where the kind alone is ambiguous, and the person filter. With nothing to switch it shows
 * the app's own mark and offers to add a workspace or a person.
 */
export function WorkspaceSwitcher({ iconOnly }: { iconOnly?: boolean }) {
  const { workspaces, sharedWorkspaces, activeWorkspace, setActiveWorkspaceId, persons, personFilter, setPersonFilter, views, activeView, setActiveViewId } =
    useAuth();
  const [creating, setCreating] = useState(false);
  const { t, locale } = useI18n();
  const ts = t.sharing.switcher;
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const [all, setAll] = useState<Workspace[]>([]);
  const summaries = useSummaries(open, all);

  useEffect(() => {
    if (!open) return;
    const outside = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', outside);
    document.addEventListener('keydown', key);
    return () => {
      document.removeEventListener('mousedown', outside);
      document.removeEventListener('keydown', key);
    };
  }, [open]);

  if (!activeWorkspace) return null;
  const list = [...workspaces, ...sharedWorkspaces];
  const solo = list.length <= 1 && persons.length === 0 && !activeView;
  const canCombine = list.length > 1 || views.length > 0;
  const person = persons.find((p) => p.id === personFilter);
  const personName = (p: Person) => (p.id === activeWorkspace.person_id ? ts.me : p.name);
  const named = activeWorkspace.share || workspaces.filter((w) => w.kind === activeWorkspace.kind).length > 1;
  const label = solo
    ? ts.soloTitle
    : activeView
    ? `${ts.open}: ${viewName(activeView, t)}`
    : `${ts.open}: ${activeWorkspace.name}${persons.length > 0 ? ` · ${person ? personName(person) : ts.everyone}` : ''}`;

  return (
    <div ref={ref} className="relative min-w-0">
      <button
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label={label}
        title={iconOnly ? label : undefined}
        onClick={() => {
          setAll(list);
          setOpen((v) => !v);
        }}
        className={cn(
          'flex min-h-11 w-full items-center gap-2 rounded-lg border border-border bg-card px-1.5 text-left text-sm hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
          iconOnly && 'justify-center'
        )}
      >
        {solo ? <img src="/icons/icon.svg" alt="" className="h-8 w-8 shrink-0 rounded-lg" /> : activeView ? <ViewMark small /> : <SourceMark kind={markKind(activeWorkspace)} size="sm" />}
        {!iconOnly && (
          <>
            <span className="flex min-w-0 flex-1 items-center gap-1.5 font-semibold">
              {solo ? (
                <span>Omerta</span>
              ) : activeView ? (
                <span className="truncate">{viewName(activeView, t)}</span>
              ) : (
                <>
                  {(named || persons.length === 0) && <span className="truncate">{activeWorkspace.name}</span>}
                  {persons.length > 0 && (
                    <>
                      <Avatar person={person} small />
                      <span className={cn('truncate', person ? 'text-primary' : 'font-medium text-muted-foreground')}>
                        {person ? personName(person) : ts.everyone}
                      </span>
                    </>
                  )}
                </>
              )}
            </span>
            <ChevronDown className="h-4 w-4 shrink-0 text-muted-foreground" />
          </>
        )}
      </button>

      {open && (
        <div
          role="dialog"
          aria-label={ts.open}
          className="fixed inset-x-3 top-[4.5rem] z-50 max-h-[75vh] overflow-y-auto rounded-lg border border-border bg-popover p-3 text-popover-foreground elevation-2 sm:absolute sm:inset-x-auto sm:right-0 sm:top-full sm:mt-2 sm:w-96 lg:left-0 lg:right-auto"
        >
          {solo ? (
            <div className="space-y-1">
              {[
                { to: '/settings/workspaces', label: ts.addWorkspace, Icon: Layers },
                { to: '/settings/persons', label: ts.addPerson, Icon: UserPlus },
              ].map(({ to, label: text, Icon }) => (
                <Link
                  key={to}
                  to={to}
                  onClick={() => setOpen(false)}
                  className="flex items-center gap-3 rounded-md px-3 py-2.5 text-sm font-medium transition-colors hover:bg-primary/10"
                >
                  <Icon className="h-4 w-4 text-primary" />
                  {text}
                </Link>
              ))}
            </div>
          ) : (
            <div className="space-y-4">
              <div className="space-y-2">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{ts.workspaces}</div>
                {list.map((w) => {
                  const active = !activeView && w.id === activeWorkspace.id;
                  const sum = summaries[w.id];
                  const count = sum && (sum.accounts === 1 ? ts.accountsOne : ts.accounts.replace('{n}', String(sum.accounts)));
                  return (
                    <button
                      key={w.id}
                      type="button"
                      aria-pressed={active}
                      onClick={() => {
                        // Stays open: the persons below now belong to the new workspace.
                        setActiveWorkspaceId(w.id);
                      }}
                      className={cn(
                        'flex w-full items-center gap-3 rounded-lg border p-2.5 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                        // Important: brandkit's unlayered `* { border-color }` beats plain border utilities.
                        active ? 'border-primary! bg-primary/10' : 'hover:border-primary/60! hover:bg-primary/10'
                      )}
                    >
                      <SourceMark kind={markKind(w)} />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-bold">{w.name}</span>
                        <span className="block text-xs text-muted-foreground">
                          {[w.share ? t.sharing.access[w.share.access] : t.workspaceKinds[w.kind], count].filter(Boolean).join(' · ')}
                        </span>
                      </span>
                      {sum && (
                        <span className={cn('shrink-0 font-data text-sm font-bold', sum.cash < 0 && 'status-critical')}>
                          {formatMinor(sum.cash, w.default_currency, locale)}
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
              {canCombine && (
                <div className="space-y-2">
                  <div className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{t.view.together}</div>
                  {views.map((v) => {
                    const active = v.id === activeView?.id;
                    return (
                      <button
                        key={v.id}
                        type="button"
                        aria-pressed={active}
                        onClick={() => {
                          setActiveViewId(v.id);
                          setOpen(false);
                        }}
                        className={cn(
                          'flex w-full items-center gap-3 rounded-lg border p-2.5 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                          active ? 'border-primary! bg-primary/10' : 'hover:border-primary/60! hover:bg-primary/10'
                        )}
                      >
                        <ViewMark />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm font-bold">{viewName(v, t)}</span>
                          <span className="block text-xs text-muted-foreground">
                            {v.sources.length === 1 ? t.view.sourcesOne : t.view.sourcesCount.replace('{n}', String(v.sources.length))}
                          </span>
                        </span>
                      </button>
                    );
                  })}
                  <button
                    type="button"
                    onClick={() => {
                      setCreating(true);
                      setOpen(false);
                    }}
                    className="flex w-full items-center gap-3 rounded-md px-3 py-2.5 text-left text-sm font-medium transition-colors hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    {views.length === 0 ? <ViewMark small /> : <Plus className="h-4 w-4 text-primary" />}
                    <span className="min-w-0">
                      {views.length === 0 ? t.view.total : t.view.add}
                      {views.length === 0 && <span className="block text-xs font-normal text-muted-foreground">{t.view.offer}</span>}
                    </span>
                  </button>
                </div>
              )}
              {!activeView && persons.length > 0 && (
                <div className="space-y-2">
                  <div className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{ts.persons}</div>
                  <div className="flex flex-wrap gap-1">
                    {[undefined, ...persons].map((p) => {
                      const active = (p?.id ?? '') === personFilter;
                      return (
                        <button
                          key={p?.id ?? 'all'}
                          type="button"
                          aria-pressed={active}
                          title={p?.name}
                          onClick={() => {
                            setPersonFilter(p?.id ?? '');
                            setOpen(false);
                          }}
                          className="flex w-20 flex-col items-center gap-1 rounded-md p-1.5 text-xs font-semibold transition-colors hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        >
                          <span className={cn('rounded-full border-2', active ? 'border-primary!' : 'border-transparent!')}>
                            <Avatar person={p} />
                          </span>
                          <span className={cn('max-w-full truncate', active && 'text-primary')}>{p ? personName(p) : ts.everyone}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      )}
      {creating && <ViewEditor onClose={() => setCreating(false)} />}
    </div>
  );
}
