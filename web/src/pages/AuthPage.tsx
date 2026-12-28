import React, { useState } from 'react';
import { KeyRound, Lock, Play } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { useAuth } from '../lib/auth';
import { ssoErrorText, takeSSOResult } from '../lib/sso';
import { useI18n } from '../i18n/context';
import { AuthShell, Field, FormError } from '../components/AuthShell';
import { Button, Input } from '../components/ui';

export function AuthPage() {
  const { authStatus, refreshSession } = useAuth();
  const { t } = useI18n();
  const tr = t.sharing.reset;

  const canRegister = authStatus?.registration_enabled ?? false;
  const demoMode = authStatus?.demo_mode ?? false;
  const initialMode = authStatus && !authStatus.initialized ? 'register' : 'login';
  const [mode, setMode] = useState<'login' | 'register'>(initialMode);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [workspaceName, setWorkspaceName] = useState('Personal');
  const [currency, setCurrency] = useState('EUR');
  const [submitting, setSubmitting] = useState(false);
  const [demoLoading, setDemoLoading] = useState(false);
  const [ssoError] = useState(() => takeSSOResult().error);
  const [error, setError] = useState(() => ssoErrorText(t.sharing.sso.errors, ssoError));

  const effectiveMode = canRegister ? mode : 'login';
  const firstUser = !authStatus?.initialized;
  const [forgot, setForgot] = useState(false);
  const [resetSent, setResetSent] = useState(false);

  function switchTo(next: boolean) {
    setForgot(next);
    setResetSent(false);
    setError('');
  }

  async function handleForgot(e: React.FormEvent) {
    e.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      await api.requestPasswordReset(email);
      setResetSent(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  }

  async function handleDemoLogin() {
    setError('');
    setDemoLoading(true);
    try {
      await api.demoLogin();
      await refreshSession();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Demo login failed');
    } finally {
      setDemoLoading(false);
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      if (effectiveMode === 'register') {
        await api.register({
          email,
          password,
          workspace_name: workspaceName,
          default_currency: currency,
        });
      }
      await api.login(email, password);
      await refreshSession();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Authentication failed');
    } finally {
      setSubmitting(false);
    }
  }

  if (forgot) {
    return (
      <AuthShell title={tr.requestTitle} subtitle={resetSent ? tr.requestHint : undefined}>
        <FormError>{error}</FormError>
        {!resetSent && (
          <form onSubmit={(e) => void handleForgot(e)} className="space-y-4">
            <Field id="forgot-email" label={t.auth.email} type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} />
            <Button type="submit" size="lg" disabled={submitting} className="w-full">
              {submitting ? t.app.loading : tr.requestButton}
            </Button>
          </form>
        )}
        <Button variant="ghost" size="sm" className="w-full" onClick={() => switchTo(false)}>
          {tr.back}
        </Button>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      title={effectiveMode === 'register' ? (firstUser ? t.auth.registerTitle : t.auth.switchToRegister) : t.auth.signInTitle}
      subtitle={effectiveMode === 'register' ? (firstUser ? t.auth.registerSubtitle : undefined) : t.auth.signInSubtitle}
    >
          {demoMode && (
            <div className="space-y-3 rounded-lg border border-primary/30 bg-primary/10 p-4">
              <p className="text-xs text-muted-foreground">{t.auth.demoHint}</p>
              <Button
                type="button"
                size="lg"
                shine
                disabled={demoLoading || submitting}
                onClick={() => void handleDemoLogin()}
                className="w-full"
              >
                <Play className="h-4 w-4" />
                <span>{demoLoading ? t.app.loading : t.auth.launchDemoButton}</span>
              </Button>
            </div>
          )}

          {demoMode && (
            <div className="relative flex items-center py-1">
              <div className="flex-grow border-t border-border" />
              <span className="mx-3 shrink-0 text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
                {t.auth.demoOrSignIn}
              </span>
              <div className="flex-grow border-t border-border" />
            </div>
          )}

          {!canRegister && !demoMode && (
            <div className="rounded-md border border-border bg-muted/50 p-3 text-xs text-muted-foreground flex items-start gap-2.5">
              <Lock className="h-4 w-4 shrink-0 text-primary mt-0.5" />
              <div>
                <div className="font-semibold text-foreground">{t.auth.registrationLockedTitle}</div>
                <p className="mt-0.5">{t.auth.registrationLockedDesc}</p>
              </div>
            </div>
          )}

          <FormError>{error}</FormError>

          {authStatus?.oidc && effectiveMode === 'login' && (
            <>
              <Button type="button" variant="outline" size="lg" className="w-full" onClick={() => window.location.assign(authStatus.oidc!.login_url)}>
                <KeyRound className="h-4 w-4" />
                <span>{t.auth.ssoButton.replace('{name}', authStatus.oidc.name)}</span>
              </Button>
              <p className="text-center text-xs text-muted-foreground">{t.auth.ssoOr}</p>
            </>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="space-y-1.5">
              <label htmlFor="auth-email" className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.auth.email}
              </label>
              <Input
                id="auth-email"
                type="email"
                required
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@example.com"
              />
            </div>

            <div className="space-y-1.5">
              <label htmlFor="auth-password" className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.auth.password}
              </label>
              <Input
                id="auth-password"
                type="password"
                required
                minLength={effectiveMode === 'register' ? 10 : 1}
                autoComplete={effectiveMode === 'register' ? 'new-password' : 'current-password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
              {effectiveMode === 'register' && (
                <p className="text-xs text-muted-foreground">{t.auth.passwordHint}</p>
              )}
            </div>

            {effectiveMode === 'register' && (
              <div className="grid grid-cols-3 gap-3">
                <div className="col-span-2 space-y-1.5">
                  <label htmlFor="auth-ws" className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    {t.auth.workspaceName}
                  </label>
                  <Input
                    id="auth-ws"
                    value={workspaceName}
                    onChange={(e) => setWorkspaceName(e.target.value)}
                  />
                </div>
                <div className="space-y-1.5">
                  <label htmlFor="auth-cur" className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    {t.auth.currency}
                  </label>
                  <Input
                    id="auth-cur"
                    maxLength={3}
                    value={currency}
                    onChange={(e) => setCurrency(e.target.value.toUpperCase())}
                  />
                </div>
              </div>
            )}

            <Button type="submit" size="lg" shine disabled={submitting} className="w-full">
              {submitting
                ? t.app.loading
                : effectiveMode === 'register'
                  ? t.auth.registerButton
                  : t.auth.signInButton}
            </Button>
          </form>

          {authStatus?.mail_available && effectiveMode === 'login' && (
            <div className="text-center">
              <Button variant="ghost" size="sm" onClick={() => switchTo(true)}>
                {tr.forgot}
              </Button>
            </div>
          )}

          {canRegister && (
            <div className="pt-2 border-t border-border text-center">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  setError('');
                  setMode(effectiveMode === 'register' ? 'login' : 'register');
                }}
              >
                {effectiveMode === 'register' ? t.auth.switchToLogin : t.auth.switchToRegister}
              </Button>
            </div>
          )}
    </AuthShell>
  );
}
