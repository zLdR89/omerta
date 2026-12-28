import React, { useState } from 'react';
import { KeyRound, UserRound } from 'lucide-react';
import { api } from '../../lib/api';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { Field, FormError } from '../../components/AuthShell';
import { Button, GlassPanel } from '../../components/ui';
import { SSOCard } from './SSOCard';

/** Display name and password of the signed-in user. */
export function AccountTab() {
  const { principal, authStatus, refreshSession } = useAuth();
  const { t } = useI18n();
  const ta = t.sharing.account;
  const [name, setName] = useState(principal?.display_name ?? '');
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [repeat, setRepeat] = useState('');
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  async function run(action: () => Promise<unknown>, done: string) {
    setError('');
    setMessage('');
    try {
      await action();
      setMessage(done);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }

  function saveName(e: React.FormEvent) {
    e.preventDefault();
    void run(async () => {
      await api.updateMe(name.trim());
      await refreshSession();
    }, ta.saved);
  }

  function savePassword(e: React.FormEvent) {
    e.preventDefault();
    if (next !== repeat) {
      setMessage('');
      setError(ta.mismatch);
      return;
    }
    void run(async () => {
      await api.changePassword(current, next);
      setCurrent('');
      setNext('');
      setRepeat('');
    }, ta.passwordSaved);
  }

  return (
    <div className="space-y-6">
      {message && (
        <div role="status" className="rounded-md border border-status-positive/40 bg-status-positive/10 px-4 py-2.5 text-sm status-positive">
          {message}
        </div>
      )}
      <FormError>{error}</FormError>
      <GlassPanel className="space-y-4">
        <div className="flex items-center gap-2">
          <UserRound className="h-4 w-4 text-primary" />
          <div>
            <h2 className="text-base font-bold">{ta.title}</h2>
            <p className="text-xs text-muted-foreground">{principal?.email}</p>
          </div>
        </div>
        <form onSubmit={saveName} className="max-w-sm space-y-3">
          <Field
            id="account-name"
            label={ta.name}
            hint={ta.nameHint}
            maxLength={40}
            placeholder={principal?.email.split('@')[0]}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <Button type="submit" size="sm">
            {t.app.save}
          </Button>
        </form>
      </GlassPanel>
      <GlassPanel className="space-y-4">
        <div className="flex items-center gap-2">
          <KeyRound className="h-4 w-4 text-primary" />
          <div>
            <h2 className="text-base font-bold">{ta.passwordTitle}</h2>
            <p className="text-xs text-muted-foreground">{authStatus?.demo_mode ? ta.demo : ta.passwordHint}</p>
          </div>
        </div>
        {!authStatus?.demo_mode && (
          <form onSubmit={savePassword} className="max-w-sm space-y-3">
            <Field id="pw-current" label={ta.current} type="password" required autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />
            <Field id="pw-next" label={ta.next} hint={t.auth.passwordHint} type="password" required minLength={10} autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} />
            <Field id="pw-repeat" label={ta.repeat} type="password" required autoComplete="new-password" value={repeat} onChange={(e) => setRepeat(e.target.value)} />
            <Button type="submit" size="sm">
              {ta.passwordTitle}
            </Button>
          </form>
        )}
      </GlassPanel>
      <SSOCard />
    </div>
  );
}
