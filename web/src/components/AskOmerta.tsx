import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Send, Shield } from 'lucide-react';
import { api, type AskAnswer, type AskLine, type AskSent } from '../lib/api';
import { useI18n } from '../i18n/context';
import { translateCategoryName } from '../lib/formatters';
import { formatDate, formatMinor } from '../lib/money';
import { usePersistentState } from '../lib/usePersistentState';
import { FormError } from './AuthShell';
import { Button, Input, Modal } from './ui';

/** A question about the bookings. The AI only translates it, the server computes the answer. */
export function AskOmerta({ wsId, onClose }: { wsId: string; onClose: () => void }) {
  const { t } = useI18n();
  const ta = t.ask;
  const [question, setQuestion] = useState('');
  const [showSent, setShowSent] = usePersistentState('ask.showSent', true);
  const [sent, setSent] = useState<AskSent | null>(null);
  const [result, setResult] = useState<{ understood: boolean; answer: AskAnswer | null } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  function change(text: string) {
    setQuestion(text);
    setSent(null); // a preview belongs to exactly one question
    setResult(null);
    setError('');
  }

  async function ask(preview: boolean) {
    setBusy(true);
    setError('');
    setResult(null);
    try {
      const res = await api.ask(wsId, question.trim(), preview);
      if (preview) {
        setSent(res.sent);
      } else {
        setSent(null);
        setResult({ understood: Boolean(res.understood), answer: res.answer ?? null });
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (question.trim() && !busy) void ask(showSent);
  }

  return (
    <Modal open title={ta.title} onClose={onClose} maxWidth="max-w-2xl">
      <div className="space-y-4">
        <p className="text-sm text-muted-foreground">{ta.intro}</p>
        <form onSubmit={submit} className="space-y-3">
          <div className="flex gap-2">
            <Input
              aria-label={ta.label}
              placeholder={ta.placeholder}
              maxLength={300}
              value={question}
              disabled={busy}
              onChange={(e) => change(e.target.value)}
            />
            <Button type="submit" className="shrink-0" disabled={busy || !question.trim() || sent !== null}>
              {busy ? ta.busy : ta.submit}
            </Button>
          </div>
          <label className="flex items-center gap-2 text-xs text-muted-foreground">
            <input type="checkbox" checked={showSent} onChange={(e) => setShowSent(e.target.checked)} />
            {ta.showSent}
          </label>
        </form>

        {!question && (
          <div className="flex flex-wrap gap-2">
            {ta.examples.map((ex) => (
              <button
                key={ex}
                type="button"
                onClick={() => change(ex)}
                className="rounded-full border border-border px-3 py-1.5 text-left text-xs text-muted-foreground hover:border-primary hover:text-foreground"
              >
                {ex}
              </button>
            ))}
          </div>
        )}

        <FormError>{error}</FormError>

        {sent && (
          <div className="space-y-3 rounded-md border border-border bg-muted/25 p-3">
            <div className="flex items-center gap-2 text-sm font-semibold">
              <Shield className="h-4 w-4 shrink-0 text-status-positive" />
              {ta.sentTitle}
            </div>
            <p className="break-words font-data text-sm">{sent.question}</p>
            <p className="text-xs text-muted-foreground">
              {ta.sentNote} {sent.question.includes('PERSON_') && ta.sentNames}
            </p>
            <details className="text-xs">
              <summary className="cursor-pointer text-primary">{ta.sentFull}</summary>
              <pre className="mt-2 max-h-56 overflow-auto whitespace-pre-wrap break-words rounded-md border border-border bg-background p-2 font-data text-[11px]">
                {sent.system}
                {'\n\n'}
                {sent.message}
              </pre>
            </details>
            <Button size="sm" disabled={busy} onClick={() => void ask(false)}>
              <Send className="h-4 w-4" />
              <span>{busy ? ta.busy : ta.send}</span>
            </Button>
          </div>
        )}

        {result && (result.answer ? <Answer answer={result.answer} onLeave={onClose} /> : <p role="status" className="text-sm">{ta.notUnderstood}</p>)}
      </div>
    </Modal>
  );
}

function Answer({ answer, onLeave }: { answer: AskAnswer; onLeave: () => void }) {
  const { t, locale } = useI18n();
  const ta = t.ask;
  const q = answer.query;
  const monthly = q.kind === 'contracts' ? ` ${ta.perMonth}` : '';
  const understood = [
    ta.kinds[q.kind],
    q.kind !== 'balance' && q.kind !== 'contracts' && (ta.periods[q.period] ?? q.period),
    q.category && translateCategoryName(q.category, locale),
    q.merchant,
    ta.groups[q.group_by],
  ].filter(Boolean);
  const value = (l: AskLine) =>
    q.kind === 'count' ? ta.payments.replace('{n}', String(l.count)) : `${formatMinor(l.amount_minor, l.currency, locale)}${monthly}`;
  const label = (l: AskLine) => {
    if (!l.label) return ta.uncategorized;
    return q.group_by === 'category' || q.kind === 'budget' ? translateCategoryName(l.label, locale) : l.label;
  };
  const totals = q.kind === 'count' ? answer.totals.slice(0, 1).map((l) => ({ ...l, count: answer.booking_count })) : answer.totals;

  return (
    <div role="status" className="space-y-3">
      <p className="text-xs text-muted-foreground">
        {ta.understood}: <strong className="text-foreground">{understood.join(' · ')}</strong>
      </p>
      {totals.length === 0 && <p className="text-sm">{ta.nothing}</p>}
      {totals.map((l) => (
        <div key={l.currency}>
          <div className="font-data text-2xl font-bold">{value(l)}</div>
          {l.label && <div className="text-sm text-muted-foreground">{l.label}</div>}
        </div>
      ))}
      {answer.groups && answer.groups.length > 0 && (
        <ul className="max-h-64 divide-y divide-border overflow-y-auto pr-1">
          {answer.groups.map((l) => (
            <li key={`${l.label}|${l.currency}`} className="flex justify-between gap-3 py-1.5 text-sm">
              <span className="min-w-0 truncate">{label(l)}</span>
              <span className="shrink-0 font-data">{value(l)}</span>
            </li>
          ))}
        </ul>
      )}
      {answer.bookings && answer.bookings.length > 0 && (
        <details className="text-sm">
          <summary className="cursor-pointer text-primary">{ta.bookings.replace('{n}', String(answer.booking_count))}</summary>
          <ul className="mt-2 max-h-64 divide-y divide-border overflow-y-auto pr-1">
            {answer.bookings.map((b) => (
              <li key={b.id}>
                <Link
                  to={`/transactions?search=${encodeURIComponent(b.name)}`}
                  reloadDocument
                  onClick={onLeave}
                  className="flex justify-between gap-3 py-1.5 hover:text-primary"
                >
                  <span className="min-w-0 truncate">
                    <span className="text-muted-foreground">{formatDate(b.date, locale)}</span> {b.name}
                  </span>
                  <span className="shrink-0 font-data">{formatMinor(b.amount_minor, b.currency, locale)}</span>
                </Link>
              </li>
            ))}
          </ul>
          {answer.booking_count > answer.bookings.length && (
            <p className="mt-2 text-xs text-muted-foreground">
              {ta.bookingsLimited.replace('{shown}', String(answer.bookings.length)).replace('{n}', String(answer.booking_count))}
            </p>
          )}
        </details>
      )}
      <p className="text-xs text-muted-foreground">{ta.check}</p>
    </div>
  );
}
