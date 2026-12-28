import { useCallback, useEffect, useState } from 'react';
import { Check, Sparkles } from 'lucide-react';
import { api, type Category, type OpenMerchant } from '../lib/api';
import { useI18n } from '../i18n/context';
import { translateCategoryName } from '../lib/formatters';
import { Button, Modal, Select, SkeletonRows } from './ui';

const PAGE = 20;
const CHUNK = 5; // small requests, so suggestions of a slow local model appear one after another

/** Merchants without a category, most bookings first. One choice covers all their bookings. */
export function OpenMerchants({
  wsId,
  categories,
  aiEnabled,
  onClose,
}: {
  wsId: string;
  categories: Category[];
  aiEnabled: boolean;
  onClose: (changed: boolean) => void;
}) {
  const { t, locale } = useI18n();
  const tm = t.openMerchants;
  const [merchants, setMerchants] = useState<OpenMerchant[] | null>(null);
  const [unnamed, setUnnamed] = useState(0);
  const [shown, setShown] = useState(PAGE);
  const [choice, setChoice] = useState<Record<string, string>>({});
  const [suggested, setSuggested] = useState<Record<string, boolean>>({});
  const [asking, setAsking] = useState(false);
  const [saving, setSaving] = useState<string | null>(null);
  const [changed, setChanged] = useState(false);
  const [message, setMessage] = useState('');

  const load = useCallback(async () => {
    const res = await api.listOpenMerchants(wsId);
    setMerchants(res.merchants);
    setUnnamed(res.unnamed_bookings);
    // Suggestions of automatic runs are filled in, but saved only by the person.
    const waiting = res.merchants.filter((m) => m.suggested_category_id);
    setChoice(Object.fromEntries(waiting.map((m) => [m.key, m.suggested_category_id as string])));
    setSuggested(Object.fromEntries(waiting.map((m) => [m.key, true])));
  }, [wsId]);

  useEffect(() => {
    load().catch((err) => {
      setMerchants([]);
      setMessage(err instanceof Error ? err.message : String(err));
    });
  }, [load]);

  const visible = (merchants ?? []).slice(0, shown);
  const askable = visible.filter((m) => !m.ai_withheld && !choice[m.key]);

  async function askAI() {
    setAsking(true);
    setMessage('');
    let found = 0;
    try {
      for (let i = 0; i < askable.length; i += CHUNK) {
        const res = await api.suggestMerchantCategories(wsId, askable.slice(i, i + CHUNK).map((m) => m.key));
        found += res.suggestions.length;
        // A choice made in the meantime wins over the suggestion.
        setChoice((prev) => ({ ...Object.fromEntries(res.suggestions.map((s) => [s.key, s.category_id])), ...prev }));
        setSuggested((prev) => ({ ...prev, ...Object.fromEntries(res.suggestions.map((s) => [s.key, true])) }));
      }
      setMessage(tm.aiDone.replace('{n}', String(found)).replace('{all}', String(askable.length)));
    } catch (err) {
      setMessage(err instanceof Error ? err.message : String(err));
    } finally {
      setAsking(false);
    }
  }

  async function save(m: OpenMerchant) {
    const categoryId = choice[m.key];
    if (!categoryId) return;
    setSaving(m.key);
    setMessage('');
    try {
      // The merchant memory on the server passes the category on to the other bookings.
      await api.patchTransaction(wsId, m.transaction_id, { category_id: categoryId });
      setChanged(true);
      setMerchants((prev) => (prev ?? []).filter((x) => x.key !== m.key));
    } catch (err) {
      setMessage(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(null);
    }
  }

  return (
    <Modal open title={tm.title} onClose={() => onClose(changed)} maxWidth="max-w-2xl">
      {merchants === null ? (
        <SkeletonRows count={5} />
      ) : (
        <div className="space-y-4">
          <p className="text-sm text-muted-foreground">{merchants.length ? tm.intro : tm.empty}</p>
          {aiEnabled && askable.length > 0 && (
            <div className="flex flex-wrap items-center justify-between gap-3">
              <p className="min-w-0 flex-1 basis-60 text-xs text-muted-foreground">{tm.aiNote}</p>
              <Button variant="secondary" size="sm" disabled={asking} onClick={() => void askAI()}>
                <Sparkles className="h-4 w-4" />
                <span>{asking ? tm.aiBusy : tm.aiAsk.replace('{n}', String(askable.length))}</span>
              </Button>
            </div>
          )}
          {message && (
            <p role="status" className="rounded-md border border-border bg-muted/30 px-3 py-2 text-sm">
              {message}
            </p>
          )}
          <ul className="max-h-[55vh] divide-y divide-border overflow-y-auto">
            {visible.map((m) => (
              <li key={m.key} className="flex flex-wrap items-center gap-2 py-2.5 pr-1">
                <div className="min-w-0 flex-1 basis-48">
                  <div className="truncate text-sm font-semibold">{m.name}</div>
                  <div className="text-xs text-muted-foreground">
                    {m.money_in ? tm.moneyIn : tm.moneyOut} · {m.bookings}×
                    {suggested[m.key] && <> · {tm.aiSuggested}</>}
                    {m.ai_withheld && <> · {tm.aiWithheld}</>}
                  </div>
                </div>
                <div className="w-52 shrink-0">
                  <Select
                    aria-label={`${tm.category}: ${m.name}`}
                    value={choice[m.key] ?? ''}
                    onChange={(e) => {
                      setChoice((prev) => ({ ...prev, [m.key]: e.target.value }));
                      setSuggested((prev) => ({ ...prev, [m.key]: false }));
                    }}
                  >
                    <option value="">{tm.choose}</option>
                    {categories.map((c) => (
                      <option key={c.id} value={c.id}>
                        {translateCategoryName(c.name, locale)}
                      </option>
                    ))}
                  </Select>
                </div>
                <Button
                  size="sm"
                  aria-label={`${tm.save}: ${m.name}`}
                  disabled={!choice[m.key] || saving !== null}
                  onClick={() => void save(m)}
                >
                  <Check className="h-4 w-4" />
                </Button>
              </li>
            ))}
          </ul>
          {merchants.length > shown && (
            <Button variant="outline" size="sm" onClick={() => setShown((n) => n + PAGE)}>
              {tm.more.replace('{n}', String(merchants.length - shown))}
            </Button>
          )}
          {unnamed > 0 && <p className="text-xs text-muted-foreground">{tm.unnamed.replace('{n}', String(unnamed))}</p>}
        </div>
      )}
    </Modal>
  );
}
