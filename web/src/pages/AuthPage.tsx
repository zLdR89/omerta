import React, { useState } from 'react';
import { Lock, Moon, Play, ShieldCheck, Sun } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { useTheme } from '../lib/theme';
import { Button, GlassPanel, Input, StatusPill } from '../components/ui';

export function AuthPage() {
  const { authStatus, refreshSession } = useAuth();
  const { locale, setLocale, t } = useI18n();
  const { theme, toggleTheme } = useTheme();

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
  const [error, setError] = useState('');

  const effectiveMode = canRegister ? mode : 'login';
  const wordmarkSrc = theme === 'dark' ? '/icons/wordmark-dark.svg' : '/icons/wordmark-light.svg';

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

  return (
    <div className="min-h-screen bg-background text-foreground flex flex-col items-center justify-center p-4">
      <div className="fixed top-4 right-4 flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          onClick={() => setLocale(locale === 'de' ? 'en' : 'de')}
          className="h-9 min-w-[44px] font-data text-xs font-semibold uppercase"
        >
          {locale.toUpperCase()}
        </Button>
        <Button variant="outline" size="sm" onClick={toggleTheme} className="h-9 w-9 min-w-[44px] px-0">
          {theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
        </Button>
      </div>

      <div className="w-full max-w-md space-y-6">
        <div className="flex flex-col items-center text-center space-y-3">
          <img src={wordmarkSrc} alt="Omerta" className="h-12 w-auto" />
          <StatusPill tone="positive">
            <ShieldCheck className="h-3.5 w-3.5" />
            <span>{t.app.readOnlyBadge}</span>
          </StatusPill>
        </div>

        <GlassPanel variant="featured" className="space-y-5">
          <div>
            <h1 className="text-xl font-bold tracking-tight">
              {effectiveMode === 'register' ? t.auth.registerTitle : t.auth.signInTitle}
            </h1>
            <p className="mt-1 text-sm text-muted-foreground">
              {effectiveMode === 'register' ? t.auth.registerSubtitle : t.auth.signInSubtitle}
            </p>
          </div>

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

          {error && (
            <div
              role="alert"
              className="rounded-md border border-status-critical/40 bg-status-critical/10 px-3 py-2 text-sm status-critical"
            >
              {error}
            </div>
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
        </GlassPanel>
      </div>
    </div>
  );
}
