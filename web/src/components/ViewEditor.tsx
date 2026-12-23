import { useState } from 'react';
import { Trash2 } from 'lucide-react';
import { api, type CombinedView, type Workspace } from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { FormError } from './AuthShell';
import { SourceMark } from './SourceMark';
import { Button, Input, Modal, Select } from './ui';

const COMMON_CURRENCIES = ['EUR', 'CHF', 'USD', 'GBP'];

/** Creates or changes a combined view: its name, its sources and its currency. */
export function ViewEditor({ view, onClose }: { view?: CombinedView; onClose: () => void }) {
  const { workspaces, sharedWorkspaces, refreshViews, setActiveViewId } = useAuth();
  const { t } = useI18n();
  const all: Workspace[] = [...workspaces, ...sharedWorkspaces];
  const [name, setName] = useState(view?.name ?? '');
  const [picked, setPicked] = useState<string[]>(view ? view.sources.map((s) => s.id) : all.map((w) => w.id));
  const [currency, setCurrency] = useState(view?.target_currency ?? all[0]?.default_currency ?? 'EUR');
  const [start, setStart] = useState(view?.start ?? false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const currencies = [...new Set([currency, ...all.map((w) => w.default_currency), ...COMMON_CURRENCIES])];

  async function run(work: () => Promise<void>) {
    setBusy(true);
    setError('');
    try {
      await work();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setBusy(false);
    }
  }

  const save = () =>
    run(async () => {
      // In the order of the list, whatever the order of the clicks.
      const body = { name: name.trim(), target_currency: currency, start, source_ids: all.map((w) => w.id).filter((id) => picked.includes(id)) };
      const saved = view ? await api.updateView(view.id, body) : await api.createView(body);
      await refreshViews();
      setActiveViewId(saved.id);
    });
  const remove = () =>
    run(async () => {
      if (!view) return;
      await api.deleteView(view.id);
      setActiveViewId('');
      await refreshViews();
    });

  return (
    <Modal open title={t.view.editorTitle} onClose={onClose} maxWidth="max-w-md">
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          void save();
        }}
      >
        <p className="text-sm text-muted-foreground">{t.view.editorHint}</p>
        <label className="block space-y-1 text-xs font-medium text-muted-foreground">
          {t.view.name}
          <Input value={name} maxLength={60} placeholder={t.view.total} onChange={(e) => setName(e.target.value)} />
        </label>
        <fieldset className="space-y-1">
          <legend className="mb-1 text-xs font-medium text-muted-foreground">{t.view.sources}</legend>
          {all.map((w) => (
            <label key={w.id} className="flex min-h-11 cursor-pointer items-center gap-3 rounded-md px-2 hover:bg-primary/10">
              <input
                type="checkbox"
                className="h-4 w-4 accent-primary"
                checked={picked.includes(w.id)}
                onChange={(e) => setPicked((prev) => (e.target.checked ? [...prev, w.id] : prev.filter((x) => x !== w.id)))}
              />
              <SourceMark kind={w.share ? 'share' : w.kind} size="sm" />
              <span className="min-w-0 truncate text-sm font-medium text-foreground">{w.name}</span>
            </label>
          ))}
        </fieldset>
        <label className="block space-y-1 text-xs font-medium text-muted-foreground">
          {t.view.currency}
          <Select className="w-full" value={currency} onChange={(e) => setCurrency(e.target.value)}>
            {currencies.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </Select>
        </label>
        <label className="flex min-h-11 cursor-pointer items-center gap-3 px-2 text-sm">
          <input type="checkbox" className="h-4 w-4 accent-primary" checked={start} onChange={(e) => setStart(e.target.checked)} />
          {t.view.start}
        </label>
        <FormError>{error}</FormError>
        <div className="flex justify-end gap-2">
          {view && (
            <Button variant="ghost" className="mr-auto" disabled={busy} onClick={() => void remove()}>
              <Trash2 className="h-4 w-4" />
              {t.view.delete}
            </Button>
          )}
          <Button variant="outline" onClick={onClose}>
            {t.app.cancel}
          </Button>
          <Button type="submit" disabled={busy || picked.length === 0}>
            {t.app.save}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
