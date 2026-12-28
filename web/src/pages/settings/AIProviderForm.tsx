import { useCallback, useEffect, useState } from 'react';
import { Bot, PlugZap, RefreshCw } from 'lucide-react';
import { ApiError, api, type AIProvider, type AISettings, type AISettingsPayload } from '../../lib/api';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { Field, FormError } from '../../components/AuthShell';
import { Button, GlassPanel, Input, Select, StatusPill, Textarea } from '../../components/ui';

const labelClass = 'text-xs font-semibold uppercase tracking-wider text-muted-foreground';

const MODEL_EXAMPLES: Record<AIProvider, string> = {
  openai_compatible: 'llama3.1:8b',
  openai: 'gpt-…',
  anthropic: 'claude-haiku-5-5',
  gemini: 'gemini-…',
};

interface FormState {
  enabled: boolean;
  provider: AIProvider;
  baseUrl: string;
  model: string;
  apiKey: string;
  removeKey: boolean;
  piiMode: 'strict' | 'balanced' | 'full';
  prompt: string;
  outsideConfirmed: boolean;
}

function toForm(s: AISettings): FormState {
  return {
    enabled: s.pii_mode !== 'disabled',
    provider: s.provider,
    baseUrl: s.provider === 'openai_compatible' ? s.base_url : '',
    model: s.model,
    apiKey: '',
    removeKey: false,
    piiMode: s.pii_mode === 'disabled' ? 'strict' : s.pii_mode,
    prompt: s.category_prompt || s.default_category_prompt,
    outsideConfirmed: Boolean(s.outside_confirmed),
  };
}

/** Instance admin: which language model the server uses for category suggestions. */
export function AIProviderForm() {
  const { authStatus, refreshSession } = useAuth();
  const { t } = useI18n();
  const ta = t.settings.ai.provider;
  const [saved, setSaved] = useState<AISettings | null>(null);
  const [form, setForm] = useState<FormState | null>(null);
  const [models, setModels] = useState<string[]>([]);
  const [busy, setBusy] = useState<'' | 'save' | 'test' | 'models' | 'remove'>('');
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [outside, setOutside] = useState(false);
  const demo = Boolean(authStatus?.demo_mode || authStatus?.demo_sandbox);

  const show = useCallback((s: AISettings) => {
    setSaved(s);
    setForm(toForm(s));
    setOutside(Boolean(s.outside_confirmed));
  }, []);

  useEffect(() => {
    api
      .getAISettings()
      .then(show)
      .catch((err) => setError(err instanceof Error ? err.message : String(err)));
  }, [show]);

  if (!saved || !form) return error ? <FormError>{error}</FormError> : null;

  const custom = form.provider === 'openai_compatible';
  const keyStored = saved.has_api_key && !form.removeKey && saved.provider === form.provider && (!custom || saved.base_url === form.baseUrl.trim());
  const set = (patch: Partial<FormState>) => setForm((f) => (f ? { ...f, ...patch } : f));
  // The confirmation counts for one address and one amount of data.
  const setTarget = (patch: Partial<FormState>) => {
    setOutside(false);
    set({ ...patch, outsideConfirmed: false });
  };

  function payload(f: FormState, enabled: boolean): AISettingsPayload {
    const prompt = f.prompt.trim();
    return {
      provider: f.provider,
      base_url: custom ? f.baseUrl.trim() : '',
      model: f.model.trim(),
      ...(f.apiKey.trim() ? { api_key: f.apiKey.trim() } : f.removeKey ? { api_key: '' } : {}),
      pii_mode: enabled ? f.piiMode : 'disabled',
      category_prompt: prompt === saved?.default_category_prompt ? '' : prompt,
      ...(f.outsideConfirmed ? { outside_confirmed: true } : {}),
    };
  }

  async function run(kind: typeof busy, action: () => Promise<string>) {
    setBusy(kind);
    setError('');
    setMessage('');
    try {
      setMessage(await action());
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) setOutside(true);
      else setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy('');
    }
  }

  const save = (f: FormState) =>
    run('save', async () => {
      show(await api.updateAISettings(payload(f, f.enabled)));
      void refreshSession();
      return ta.saved;
    });
  const test = (f: FormState) =>
    run('test', async () => {
      const r = await api.testAISettings(payload(f, true));
      return ta.testOk.replace('{category}', r.category_name).replace('{seconds}', (r.duration_ms / 1000).toFixed(1));
    });
  const loadModels = (f: FormState) =>
    run('models', async () => {
      const r = await api.listAIModels(payload(f, true));
      setModels(r.models);
      return ta.modelsLoaded.replace('{count}', String(r.models.length));
    });
  const remove = () =>
    run('remove', async () => {
      show(await api.deleteAISettings());
      void refreshSession();
      return ta.removed;
    });

  return (
    <GlassPanel className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Bot className="h-5 w-5 text-primary" />
        <h2 className="text-base font-bold">{ta.title}</h2>
        {saved.source === 'environment' && <StatusPill tone="info">{ta.fromEnvironment}</StatusPill>}
      </div>
      <p className="text-xs text-muted-foreground">{ta.subtitle}</p>

      <form
        onSubmit={(e) => {
          e.preventDefault();
          void save(form);
        }}
      >
        <fieldset disabled={demo || busy !== ''} className="min-w-0 space-y-4">
          <label className="flex items-center gap-2 text-sm font-medium">
            <input type="checkbox" checked={form.enabled} onChange={(e) => set({ enabled: e.target.checked })} />
            {ta.enabled}
          </label>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <label htmlFor="ai-provider" className={labelClass}>
                {ta.provider}
              </label>
              <Select
                id="ai-provider"
                className="w-full"
                value={form.provider}
                onChange={(e) => {
                  const provider = e.target.value as AIProvider;
                  setModels([]);
                  setTarget({
                    provider,
                    model: provider === saved.provider ? saved.model : '',
                    apiKey: '',
                    removeKey: false,
                    piiMode: provider !== 'openai_compatible' ? 'strict' : form.piiMode,
                  });
                }}
              >
                <option value="openai_compatible">{ta.compatible}</option>
                <option value="openai">OpenAI</option>
                <option value="anthropic">Claude (Anthropic)</option>
                <option value="gemini">Gemini (Google)</option>
              </Select>
            </div>

            {custom && (
              <Field
                id="ai-base-url"
                label={ta.baseUrl}
                hint={ta.baseUrlHint}
                placeholder="http://192.0.2.10:11434/v1"
                value={form.baseUrl}
                onChange={(e) => setTarget({ baseUrl: e.target.value })}
                required={form.enabled}
              />
            )}

            <div>
              <Field
                id="ai-api-key"
                label={ta.apiKey}
                hint={keyStored ? ta.keyStored : custom ? ta.keyOptional : undefined}
                type="password"
                autoComplete="off"
                placeholder={keyStored ? '••••••••' : ''}
                value={form.apiKey}
                onChange={(e) => set({ apiKey: e.target.value })}
                required={form.enabled && !custom && !keyStored}
              />
              {keyStored && custom && (
                <button type="button" className="mt-1 text-xs text-primary hover:underline" onClick={() => set({ apiKey: '', removeKey: true })}>
                  {ta.removeKey}
                </button>
              )}
            </div>

            <div className="space-y-1.5">
              <label htmlFor="ai-model" className={labelClass}>
                {ta.model}
              </label>
              <div className="flex gap-2">
                <Input
                  id="ai-model"
                  list="ai-models"
                  placeholder={MODEL_EXAMPLES[form.provider]}
                  value={form.model}
                  onChange={(e) => set({ model: e.target.value })}
                  required={form.enabled}
                />
                <datalist id="ai-models">
                  {models.map((m) => (
                    <option key={m} value={m} />
                  ))}
                </datalist>
                <Button type="button" variant="secondary" className="shrink-0 whitespace-nowrap" onClick={() => void loadModels(form)}>
                  <RefreshCw className="h-4 w-4" />
                  <span>{ta.loadModels}</span>
                </Button>
              </div>
              <p className="text-xs text-muted-foreground">{ta.recommendation}</p>
            </div>

            <div className="space-y-1.5">
              <label htmlFor="ai-pii" className={labelClass}>
                {ta.privacy}
              </label>
              <Select id="ai-pii" className="w-full" value={form.piiMode} onChange={(e) => setTarget({ piiMode: e.target.value as FormState['piiMode'] })}>
                <option value="strict">{ta.strict}</option>
                {custom && <option value="balanced">{ta.balanced}</option>}
                {custom && <option value="full">{ta.full}</option>}
              </Select>
              <p className="text-xs text-muted-foreground">{custom ? ta.privacyHint : ta.cloudStrict}</p>
              {form.piiMode === 'full' && <p className="text-xs status-warning">{ta.fullWarning}</p>}
            </div>
          </div>

          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <label htmlFor="ai-prompt" className={labelClass}>
                {ta.prompt}
              </label>
              {form.prompt.trim() !== saved.default_category_prompt && (
                <button type="button" className="text-xs text-primary hover:underline" onClick={() => set({ prompt: saved.default_category_prompt })}>
                  {ta.promptReset}
                </button>
              )}
            </div>
            <Textarea id="ai-prompt" rows={5} maxLength={4000} value={form.prompt} onChange={(e) => set({ prompt: e.target.value })} />
            <p className="text-xs text-muted-foreground">{ta.promptHint}</p>
          </div>

          {outside && (
            <div role="alert" className="space-y-2 rounded-md border border-status-warning/40 bg-status-warning/10 px-4 py-3 text-sm">
              <p className="font-medium">{ta.outsideTitle}</p>
              <p className="text-xs">{ta.outsideText}</p>
              <label className="flex items-start gap-2 text-xs font-medium">
                <input type="checkbox" className="mt-0.5" checked={form.outsideConfirmed} onChange={(e) => set({ outsideConfirmed: e.target.checked })} />
                {ta.outsideConfirm}
              </label>
            </div>
          )}
          <FormError>{error}</FormError>
          {message && (
            <div role="status" className="rounded-md border border-status-positive/40 bg-status-positive/10 px-4 py-2.5 text-sm status-positive">
              {message}
            </div>
          )}

          <div className="flex flex-wrap gap-2">
            <Button type="submit">{busy === 'save' ? t.app.loading : t.app.save}</Button>
            <Button type="button" variant="secondary" onClick={() => void test(form)}>
              <PlugZap className="h-4 w-4" />
              <span>{busy === 'test' ? ta.testing : ta.test}</span>
            </Button>
            {saved.source === 'settings' && (
              <Button type="button" variant="ghost" onClick={() => void remove()}>
                {ta.remove}
              </Button>
            )}
          </div>
        </fieldset>
      </form>
      {demo && <p className="text-xs status-warning">{t.sharing.invite.demoNote}</p>}
    </GlassPanel>
  );
}
