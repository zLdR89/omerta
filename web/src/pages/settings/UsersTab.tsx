import { useCallback, useEffect, useState } from 'react';
import { Mail, UserPlus, Users } from 'lucide-react';
import { api, type AdminUser, type Invite, type InviteOffer } from '../../lib/api';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { formatDate } from '../../lib/money';
import { Field, FormError } from '../../components/AuthShell';
import { SecretLink } from '../../components/SecretLink';
import { Button, GlassPanel, Modal, StatusPill } from '../../components/ui';

/** Instance admin: who has an account on this server, invites, reset links, mail. */
export function UsersTab() {
  const { principal, authStatus } = useAuth();
  const { t, locale } = useI18n();
  const ta = t.sharing.admin;
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [invites, setInvites] = useState<Invite[]>([]);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [inviting, setInviting] = useState(false);
  const [email, setEmail] = useState('');
  const [link, setLink] = useState<{ title: string; hint: string; offer: InviteOffer; email?: string } | null>(null);
  const demo = Boolean(authStatus?.demo_mode);

  const load = useCallback(async () => {
    const [u, i] = await Promise.all([api.listUsers(), api.listServerInvites()]);
    setUsers(u.users || []);
    setInvites(i.invites || []);
  }, []);

  const run = useCallback(
    async (action: () => Promise<unknown>) => {
      setError('');
      setMessage('');
      try {
        await action();
        await load();
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      }
    },
    [load]
  );

  useEffect(() => {
    void run(async () => undefined);
  }, [run]);

  const nameOf = (u: AdminUser) => u.display_name || u.email;

  return (
    <div className="space-y-6">
      <FormError>{error}</FormError>
      {message && (
        <div role="status" className="rounded-md border border-status-positive/40 bg-status-positive/10 px-4 py-2.5 text-sm status-positive">
          {message}
        </div>
      )}
      <GlassPanel className="space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-center gap-2">
            <Users className="h-4 w-4 text-primary" />
            <div>
              <h2 className="text-base font-bold">{ta.title}</h2>
              <p className="text-xs text-muted-foreground">{ta.subtitle}</p>
            </div>
          </div>
          <Button size="sm" onClick={() => setInviting(true)}>
            <UserPlus className="h-3.5 w-3.5" />
            <span>{ta.invite}</span>
          </Button>
        </div>
        <ul className="divide-y divide-border">
          {users.map((u) => (
            <li key={u.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                  <span className="truncate">{nameOf(u)}</span>
                  {u.role === 'admin' && <StatusPill tone="primary">{ta.adminBadge}</StatusPill>}
                  {u.disabled_at && <StatusPill tone="critical">{ta.disabledBadge}</StatusPill>}
                </div>
                <div className="text-xs text-muted-foreground">
                  {u.email} · {u.workspace_count === 1 ? ta.workspacesOne : ta.workspaces.replace('{n}', String(u.workspace_count))} ·{' '}
                  {t.sharing.members.since.replace('{date}', formatDate(u.created_at, locale))}
                </div>
              </div>
              {u.id !== principal?.user_id && !demo && (
                <div className="flex flex-wrap gap-1.5">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() =>
                      void run(async () =>
                        setLink({ title: ta.resetTitle.replace('{name}', nameOf(u)), hint: ta.resetHint, offer: await api.createResetLink(u.id) })
                      )
                    }
                  >
                    {ta.reset}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      if (!u.disabled_at && !window.confirm(ta.disableConfirm.replace('{name}', nameOf(u)))) return;
                      void run(() => api.setUserDisabled(u.id, !u.disabled_at));
                    }}
                  >
                    {u.disabled_at ? ta.enable : ta.disable}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="status-critical"
                    onClick={() => {
                      if (window.confirm(ta.removeConfirm.replace('{name}', nameOf(u)))) void run(() => api.deleteUser(u.id));
                    }}
                  >
                    {ta.remove}
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>
      </GlassPanel>

      {invites.length > 0 && (
        <GlassPanel className="space-y-3">
          <h2 className="text-base font-bold">{ta.invitesTitle}</h2>
          <ul className="divide-y divide-border text-sm">
            {invites.map((i) => (
              <li key={i.id} className="flex items-center justify-between gap-3 py-2">
                <span>
                  {formatDate(i.created_at, locale)} · {t.sharing.members.until.replace('{date}', formatDate(i.expires_at, locale))}
                </span>
                <Button size="sm" variant="ghost" onClick={() => void run(() => api.revokeServerInvite(i.id))}>
                  {t.sharing.members.revoke}
                </Button>
              </li>
            ))}
          </ul>
        </GlassPanel>
      )}

      <GlassPanel className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Mail className="h-4 w-4 text-primary" />
          <div>
            <h2 className="text-base font-bold">{ta.mailTitle}</h2>
            <p className="text-xs text-muted-foreground">{authStatus?.mail_available ? ta.mailOn : ta.mailOff}</p>
          </div>
        </div>
        {authStatus?.mail_available && (
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              void run(async () => {
                await api.sendTestMail();
                setMessage(ta.mailTestSent);
              })
            }
          >
            {ta.mailTest}
          </Button>
        )}
      </GlassPanel>

      <Modal open={inviting} title={ta.invite} onClose={() => setInviting(false)} maxWidth="max-w-md">
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            void run(async () => {
              setInviting(false);
              const to = email.trim();
              const offer = await api.createServerInvite(to || undefined);
              setEmail('');
              setLink({ title: ta.invite, hint: t.sharing.invite.linkHint, offer, email: to });
            });
          }}
        >
          <p className="text-sm text-muted-foreground">{ta.inviteHint}</p>
          {demo && <p className="text-xs status-warning">{t.sharing.invite.demoNote}</p>}
          {authStatus?.mail_available && (
            <Field
              id="server-invite-email"
              label={t.sharing.invite.email}
              hint={t.sharing.invite.emailHint}
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          )}
          <Button type="submit" className="w-full">
            {t.sharing.invite.create}
          </Button>
        </form>
      </Modal>
      <Modal open={!!link} title={link?.title ?? ''} onClose={() => setLink(null)} maxWidth="max-w-md">
        {link && <SecretLink offer={link.offer} email={link.email} hint={link.hint} />}
      </Modal>
    </div>
  );
}
