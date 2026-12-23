import React, { useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { api, ApiError } from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { AuthShell, Field, FormError } from '../components/AuthShell';
import { Button } from '../components/ui';

/** `/reset#<secret>`: set a new password with a single-use link. */
export function ResetPage() {
  const { t } = useI18n();
  const tr = t.sharing.reset;
  const { refreshSession } = useAuth();
  const navigate = useNavigate();
  const secret = useLocation().hash.slice(1);
  const [password, setPassword] = useState('');
  const [repeat, setRepeat] = useState('');
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState(secret ? '' : tr.invalid);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (password !== repeat) {
      setError(t.sharing.account.mismatch);
      return;
    }
    setBusy(true);
    setError('');
    try {
      await api.redeemPasswordReset(secret, password);
      setDone(true);
      await refreshSession(); // a session in this browser has ended too
    } catch (err) {
      setError(err instanceof ApiError && err.status === 404 ? tr.invalid : err instanceof Error ? err.message : tr.invalid);
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthShell title={tr.title} subtitle={done ? tr.done : undefined}>
      <FormError>{error}</FormError>
      {done || !secret ? (
        <Button className="w-full" size="lg" onClick={() => navigate('/', { replace: true })}>
          {tr.back}
        </Button>
      ) : (
        <form onSubmit={(e) => void submit(e)} className="space-y-4">
          <Field
            id="reset-password"
            label={t.sharing.account.next}
            hint={t.auth.passwordHint}
            type="password"
            required
            minLength={10}
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          <Field
            id="reset-repeat"
            label={t.sharing.account.repeat}
            type="password"
            required
            autoComplete="new-password"
            value={repeat}
            onChange={(e) => setRepeat(e.target.value)}
          />
          <Button type="submit" size="lg" shine disabled={busy} className="w-full">
            {busy ? t.app.loading : tr.button}
          </Button>
        </form>
      )}
    </AuthShell>
  );
}
