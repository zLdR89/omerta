import { useState } from 'react';
import { SlidersHorizontal } from 'lucide-react';
import { api, type AISwitch } from '../../lib/api';
import { accessOf } from '../../lib/access';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { GlassPanel, Select } from '../../components/ui';

/** What the active workspace uses AI for, and whether it waits for a click. */
export function AIFunctions() {
  const { activeWorkspace: ws, systemStatus, refreshWorkspaces } = useAuth();
  const { t } = useI18n();
  const tf = t.settings.ai.functions;
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  if (!ws || ws.share) return null;
  const owner = accessOf(ws).manage;

  async function save(patch: { ai_categories?: AISwitch; ai_questions?: AISwitch }) {
    if (!ws) return;
    setBusy(true);
    setMessage('');
    try {
      await api.updateWorkspace(ws.id, patch);
      await refreshWorkspaces();
      setMessage(tf.saved);
    } catch (err) {
      setMessage(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  const categories = ws.ai_categories ?? 'click';
  return (
    <GlassPanel className="space-y-4">
      <div className="flex items-center gap-2">
        <SlidersHorizontal className="h-5 w-5 shrink-0 text-primary" />
        <h2 className="min-w-0 text-base font-bold">{tf.title.replace('{name}', ws.name)}</h2>
      </div>
      <p className="text-xs text-muted-foreground">{tf.subtitle}</p>
      {!systemStatus?.ai_enabled && <p className="text-xs status-warning">{tf.noProvider}</p>}
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <label htmlFor="ai-fn-categories" className="text-sm font-semibold">
            {tf.categories}
          </label>
          <Select
            id="ai-fn-categories"
            className="w-full"
            disabled={!owner || busy}
            value={categories}
            onChange={(e) => void save({ ai_categories: e.target.value as AISwitch })}
          >
            <option value="off">{tf.off}</option>
            <option value="click">{tf.click}</option>
            <option value="auto">{tf.auto}</option>
          </Select>
          <p className="text-xs text-muted-foreground">
            {tf.categoriesHint} {categories === 'auto' && tf.autoHint}
          </p>
        </div>
        <div className="space-y-1.5">
          <label htmlFor="ai-fn-questions" className="text-sm font-semibold">
            {tf.questions}
          </label>
          <Select
            id="ai-fn-questions"
            className="w-full"
            disabled={!owner || busy}
            value={ws.ai_questions ?? 'click'}
            onChange={(e) => void save({ ai_questions: e.target.value as AISwitch })}
          >
            <option value="off">{tf.off}</option>
            <option value="click">{tf.click}</option>
          </Select>
          <p className="text-xs text-muted-foreground">{tf.questionsHint}</p>
        </div>
      </div>
      {!owner && <p className="text-xs text-muted-foreground">{tf.ownerOnly}</p>}
      {message && (
        <p role="status" className="text-sm">
          {message}
        </p>
      )}
    </GlassPanel>
  );
}
