import { useCallback, useEffect, useState } from 'react';
import { ArrowRight } from 'lucide-react';
import { api, type CombinedView, type ViewTransfer, type ViewTransferList } from '../lib/api';
import { useI18n } from '../i18n/context';
import { formatDate, formatMinor } from '../lib/money';
import { sourceKind, sourceName } from '../lib/views';
import { FormError } from './AuthShell';
import { SourceMark } from './SourceMark';
import { Button, Modal, SkeletonRows } from './ui';

type Decision = 'confirmed' | 'rejected' | 'auto';

/** Review of the transfers between the sources of a view: confirm, reject, undo. */
export function ViewTransfers({ view, onClose, onChanged }: { view: CombinedView; onClose: () => void; onChanged: () => void }) {
  const { t, locale } = useI18n();
  const [list, setList] = useState<ViewTransferList | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const load = useCallback(async () => {
    try {
      setList(await api.viewTransfers(view.id));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [view.id]);
  useEffect(() => {
    void load();
  }, [load]);

  async function decide(p: ViewTransfer, decision: Decision) {
    setBusy(true);
    setError('');
    try {
      await api.decideViewTransfer(view.id, { from_id: p.from.transaction.id, to_id: p.to.transaction.id, decision });
      await load();
      onChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  const side = (s: ViewTransfer['from']) => {
    const src = view.sources.find((x) => x.id === s.source_id);
    return (
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
          {src && <SourceMark kind={sourceKind(src)} size="xs" />}
          <span className="truncate">{sourceName(src, t)}</span>
        </span>
        <span className="block truncate text-sm font-medium">{s.transaction.counterparty_name || s.transaction.remittance_info || '—'}</span>
        <span className="block font-data text-[11px] text-muted-foreground">{formatDate(s.transaction.booking_date, locale)}</span>
      </span>
    );
  };
  const section = (title: string, pairs: ViewTransfer[], actions: { label: string; decision: Decision; primary?: boolean }[]) =>
    pairs.length > 0 && (
      <section className="space-y-1" aria-label={title}>
        <h3 className="text-sm font-bold">{title}</h3>
        <ul className="divide-y divide-border/50">
          {pairs.map((p) => (
            <li key={p.from.transaction.id + p.to.transaction.id} className="space-y-2 py-3">
              <div className="flex items-center gap-2">
                {side(p.from)}
                <ArrowRight className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                {side(p.to)}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <span className="mr-auto font-data text-sm font-semibold">
                  {formatMinor(p.to.transaction.amount_minor, p.to.transaction.currency, locale)}
                  {p.reason && <span className="ml-2 font-sans text-xs font-normal text-muted-foreground">{t.view.reason[p.reason]}</span>}
                </span>
                {actions.map((a) => (
                  <Button key={a.decision} size="sm" variant={a.primary ? 'primary' : 'outline'} disabled={busy} onClick={() => void decide(p, a.decision)}>
                    {a.label}
                  </Button>
                ))}
              </div>
            </li>
          ))}
        </ul>
      </section>
    );

  const empty = list && list.matched.length + list.suggestions.length + list.rejected.length === 0;
  return (
    <Modal open title={t.view.transfers} onClose={onClose} maxWidth="max-w-xl">
      <div className="space-y-5">
        <p className="text-sm text-muted-foreground">{t.view.transfersHint}</p>
        <FormError>{error}</FormError>
        {!list && !error && <SkeletonRows count={3} />}
        {empty && <p className="text-sm">{t.view.none}</p>}
        {list && (
          <>
            {section(t.view.suggestions, list.suggestions, [
              { label: t.view.no, decision: 'rejected' },
              { label: t.view.yes, decision: 'confirmed', primary: true },
            ])}
            {section(t.view.matched, list.matched, [{ label: t.view.no, decision: 'rejected' }])}
            {section(t.view.rejected, list.rejected, [{ label: t.view.undo, decision: 'auto' }])}
          </>
        )}
      </div>
    </Modal>
  );
}
