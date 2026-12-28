import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { api, type Transaction } from '../lib/api';
import { useI18n } from '../i18n/context';
import { formatDate, formatMinor } from '../lib/money';
import { Button, Input, Modal, cn } from './ui';

/** Bookings that look like the same payment: same counterparty and direction. */
export function similarBookings(base: Transaction, candidates: Transaction[]): Transaction[] {
  const key = (s?: string | null) => (s || '').toLowerCase().replace(/[^a-zäöüß]+/g, ' ').trim();
  const k = key(base.counterparty_name);
  return candidates
    .filter((t) => t.id !== base.id && !t.is_internal_transfer && t.amount_minor !== 0)
    .filter((t) => Math.sign(t.amount_minor) === Math.sign(base.amount_minor) && t.currency === base.currency)
    .filter((t) => k !== '' && key(t.counterparty_name) === k);
}

/**
 * Creates a contract from a booking and the bookings picked alongside it; the server
 * infers the interval from their gaps and links them to the contract.
 */
export function ContractFromTxModal({
  workspaceId,
  tx,
  onClose,
}: {
  workspaceId: string;
  tx: Transaction | null;
  onClose: () => void;
}) {
  const { locale, t } = useI18n();
  const navigate = useNavigate();
  const [candidates, setCandidates] = useState<Transaction[]>([]);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!tx) return;
    setName(tx.merchant_name || tx.counterparty_name || '');
    setError('');
    setPicked(new Set([tx.id]));
    setCandidates([]);
    const search = (tx.counterparty_name || '').trim();
    if (!search) return;
    let cancelled = false;
    api
      .listTransactions(workspaceId, { search, limit: 100, offset: 0 })
      .then((r) => {
        if (cancelled) return;
        const similar = similarBookings(tx, r.transactions || []);
        setCandidates(similar);
        setPicked(new Set([tx.id, ...similar.map((s) => s.id)]));
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [tx, workspaceId]);

  const rows = useMemo(
    () => (tx ? [tx, ...candidates].sort((a, b) => b.booking_date.localeCompare(a.booking_date)) : []),
    [tx, candidates]
  );

  if (!tx) return null;
  const toggle = (id: string) =>
    setPicked((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (picked.size === 0) return;
    setBusy(true);
    setError('');
    try {
      await api.contractFromTransactions(workspaceId, { transaction_ids: [...picked], name: name.trim() || undefined });
      onClose();
      navigate('/contracts');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal open title={t.transactions.makeContract} onClose={onClose}>
      <form onSubmit={submit} className="space-y-3">
        <Input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} aria-label={t.contracts.name} />
        <p className="text-xs text-muted-foreground">{t.transactions.makeContractHint}</p>
        <ul className="max-h-72 divide-y divide-border/50 overflow-y-auto rounded-md border border-border">
          {rows.map((r) => (
            <li key={r.id}>
              <label className={cn('flex cursor-pointer items-center gap-3 px-3 py-2 text-sm hover:bg-muted', picked.has(r.id) && 'bg-primary/5')}>
                <input type="checkbox" checked={picked.has(r.id)} onChange={() => toggle(r.id)} className="h-4 w-4 accent-[hsl(var(--primary))]" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate">{r.counterparty_name || r.remittance_info}</span>
                  <span className="block font-data text-xs text-muted-foreground">{formatDate(r.booking_date, locale)}</span>
                </span>
                <span className="font-data">{formatMinor(r.amount_minor, r.currency, locale, { showSign: true })}</span>
              </label>
            </li>
          ))}
        </ul>
        {error && <p className="text-xs status-critical">{error}</p>}
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs text-muted-foreground">
            {t.transactions.makeContractCount.replace('{count}', String(picked.size))}
          </span>
          <div className="flex gap-2">
            <Button variant="ghost" onClick={onClose}>
              {t.app.cancel}
            </Button>
            <Button type="submit" disabled={busy || picked.size === 0}>
              {t.transactions.makeContract}
            </Button>
          </div>
        </div>
      </form>
    </Modal>
  );
}
