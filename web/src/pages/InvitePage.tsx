import React, { useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { Globe, Smartphone } from 'lucide-react';
import { api, ApiError, type InviteInfo } from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { AuthShell, Field, FormError } from '../components/AuthShell';
import { BrandSpinner } from '../components/BrandSpinner';
import { Button, StatusPill } from '../components/ui';

/** Opens the native app with the same invite. */
export function inviteDeepLink(origin: string, secret: string): string {
  return `omerta://invite?url=${encodeURIComponent(origin)}&secret=${encodeURIComponent(secret)}`;
}

/** `/invite#<secret>`: who invites to what, then sign in or register, then joined. */
export function InvitePage() {
  const { t } = useI18n();
  const tj = t.sharing.join;
  const { principal, authStatus, refreshSession, setActiveWorkspaceId, logout } = useAuth();
  const navigate = useNavigate();
  const secret = useLocation().hash.slice(1);

  const [info, setInfo] = useState<InviteInfo | null>(null);
  const [invalid, setInvalid] = useState(!secret);
  const [isNew, setIsNew] = useState(true);
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!secret) return;
    let cancelled = false;
    api
      .lookupInvite(secret)
      .then((i) => !cancelled && setInfo(i))
      .catch((err) => {
        if (cancelled) return;
        if (err instanceof ApiError && err.status !== 404) setError(err.message);
        setInvalid(true);
      });
    return () => {
      cancelled = true;
    };
  }, [secret]);

  async function accept(e?: React.FormEvent) {
    e?.preventDefault();
    setBusy(true);
    setError('');
    try {
      if (!principal && !isNew) await api.login(email, password);
      const res = await api.acceptInvite(
        !principal && isNew ? { secret, email, password, display_name: name.trim() || undefined } : { secret }
      );
      if (res.workspace_id) setActiveWorkspaceId(res.workspace_id);
      await refreshSession();
      navigate('/', { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : tj.invalid);
      // Signed in but not joined (already a member, for instance): show it as signed in.
      if (!principal && !isNew) await refreshSession();
    } finally {
      setBusy(false);
    }
  }

  if (invalid) {
    return (
      <AuthShell title={tj.invalidTitle} subtitle={tj.invalid}>
        <FormError>{error}</FormError>
        <Button className="w-full" onClick={() => navigate('/', { replace: true })}>
          {tj.toApp}
        </Button>
      </AuthShell>
    );
  }
  if (!info) {
    return (
      <AuthShell title={tj.title}>
        <div className="flex justify-center py-4">
          <BrandSpinner size={40} />
        </div>
      </AuthShell>
    );
  }

  const text =
    info.kind === 'workspace'
      ? tj.workspace.replace('{workspace}', info.workspace_name ?? '')
      : info.kind === 'share'
        ? info.account_count === 1
          ? tj.shareOne
          : tj.share.replace('{n}', String(info.account_count ?? 0))
        : tj.server;
  const level = info.role ? t.sharing.roles[info.role] : info.access ? t.sharing.access[info.access] : '';
  const levelHint = info.role ? t.sharing.roleHints[info.role] : info.access ? t.sharing.accessHints[info.access] : '';

  return (
    <AuthShell title={tj.title} subtitle={text.replace('{name}', info.invited_by)}>
      {level && (
        <div className="space-y-1.5 rounded-md border border-border bg-muted/40 p-3">
          <StatusPill tone="primary">{level}</StatusPill>
          <p className="text-xs text-muted-foreground">{levelHint}</p>
        </div>
      )}
      <FormError>{error}</FormError>

      {authStatus?.demo_mode ? (
        <p className="text-sm text-muted-foreground">{tj.demo}</p>
      ) : principal ? (
        <div className="space-y-2">
          <Button size="lg" shine disabled={busy} className="w-full" onClick={() => void accept()}>
            {busy ? t.app.loading : tj.acceptAs.replace('{name}', principal.display_name || principal.email)}
          </Button>
          <Button variant="ghost" size="sm" className="w-full" onClick={() => void logout()}>
            {tj.otherAccount}
          </Button>
        </div>
      ) : (
        <>
          <div role="tablist" className="grid grid-cols-2 gap-1 rounded-md bg-muted p-1">
            {[true, false].map((v) => (
              <button
                key={String(v)}
                type="button"
                role="tab"
                aria-selected={isNew === v}
                onClick={() => {
                  setIsNew(v);
                  setError('');
                }}
                className={`rounded px-2 py-1.5 text-sm font-medium ${
                  isNew === v ? 'bg-card text-foreground elevation-1' : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                {v ? tj.newUser : tj.existing}
              </button>
            ))}
          </div>
          <form onSubmit={(e) => void accept(e)} className="space-y-4">
            {isNew && (
              <Field id="join-name" label={tj.name} hint={tj.nameHint} maxLength={40} required autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} />
            )}
            <Field id="join-email" label={t.auth.email} type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} />
            <Field
              id="join-password"
              label={t.auth.password}
              type="password"
              required
              minLength={isNew ? 10 : 1}
              hint={isNew ? t.auth.passwordHint : undefined}
              autoComplete={isNew ? 'new-password' : 'current-password'}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <Button type="submit" size="lg" shine disabled={busy} className="w-full">
              {busy ? t.app.loading : isNew ? tj.registerAccept : tj.signInAccept}
            </Button>
          </form>
        </>
      )}

      {!authStatus?.demo_mode && (
        <div className="flex flex-wrap justify-center gap-x-6 gap-y-2 border-t border-border pt-3">
          <a
            href={inviteDeepLink(window.location.origin, secret)}
            className="inline-flex items-center gap-2 text-sm font-medium text-primary hover:underline"
          >
            <Smartphone className="h-4 w-4" />
            {tj.openInApp}
          </a>
          {authStatus?.mobile_web && (
            <a
              href={`/m/#/invite?secret=${encodeURIComponent(secret)}`}
              className="inline-flex items-center gap-2 text-sm font-medium text-primary hover:underline"
            >
              <Globe className="h-4 w-4" />
              {tj.openInBrowserApp}
            </a>
          )}
        </div>
      )}
    </AuthShell>
  );
}
