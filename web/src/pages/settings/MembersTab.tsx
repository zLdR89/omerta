import { useCallback, useEffect, useMemo, useState } from 'react';
import { LogOut, Share2, UserPlus, Users } from 'lucide-react';
import {
  api,
  type Account,
  type AuditEvent,
  type Invite,
  type Member,
  type Share,
  type ShareAccess,
  type WorkspaceRole,
} from '../../lib/api';
import { useAuth } from '../../lib/auth';
import { useAccess } from '../../lib/access';
import { useI18n } from '../../i18n/context';
import { formatAccountLabel } from '../../lib/formatters';
import { formatDate } from '../../lib/money';
import { FormError } from '../../components/AuthShell';
import { InviteDialog, ShareFields } from '../../components/InviteDialog';
import { Button, GlassPanel, Modal, Select, StatusPill } from '../../components/ui';

const ROLES: WorkspaceRole[] = ['owner', 'editor', 'viewer'];

/** The server logs "Sam: editor" or "share: view"; show the level by its name. */
function auditDetail(detail: string, texts: { roles: Record<string, string>; access: Record<string, string> }): string {
  return detail
    .replace(/^(workspace|share|server):\s*/, '')
    .replace(/(owner|editor|viewer|view|edit)$/, (level) => texts.roles[level] ?? texts.access[level]);
}

/** Who is in the active workspace and which accounts are shared with whom. */
export function MembersTab() {
  const { principal, activeWorkspace, persons, refreshWorkspaces } = useAuth();
  const { manage, share: isShare } = useAccess();
  const { t, locale } = useI18n();
  const tm = t.sharing.members;
  const wsId = activeWorkspace && !isShare ? activeWorkspace.id : '';

  const [members, setMembers] = useState<Member[]>([]);
  const [shares, setShares] = useState<Share[]>([]);
  const [invites, setInvites] = useState<Invite[]>([]);
  const [events, setEvents] = useState<AuditEvent[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [inviting, setInviting] = useState(false);
  const [editing, setEditing] = useState<{ share: Share; selected: string[]; access: ShareAccess } | null>(null);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    if (!wsId) return;
    setMembers((await api.listMembers(wsId)).members || []);
    if (!manage) {
      setShares([]);
      setInvites([]);
      setEvents([]);
      return;
    }
    const [s, i, e, a] = await Promise.all([
      api.listShares(wsId),
      api.listInvites(wsId),
      api.listWorkspaceAudit(wsId),
      api.listAccounts(wsId),
    ]);
    setShares(s.shares || []);
    setInvites(i.invites || []);
    setEvents(e.events || []);
    setAccounts(a.accounts || []);
  }, [wsId, manage]);

  const run = useCallback(
    async (action: () => Promise<unknown>) => {
      setError('');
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

  const accountName = useMemo(
    () => new Map(accounts.map((a) => [a.id, formatAccountLabel(a, t.accountTypes)])),
    [accounts, t]
  );
  const personName = (id?: string) => persons.find((p) => p.id === id)?.name;
  const freePersons = persons.filter((p) => !members.some((m) => m.person_id === p.id));

  if (!activeWorkspace || isShare) return null;

  const inviteText = (i: Invite) =>
    i.kind === 'share'
      ? `${(i.account_ids || []).map((id) => accountName.get(id) ?? '…').join(', ')} · ${t.sharing.access[i.access ?? 'view']}`
      : [t.sharing.roles[i.role ?? 'viewer'], personName(i.person_id)].filter(Boolean).join(' · ');

  return (
    <div className="space-y-6">
      <FormError>{error}</FormError>
      <GlassPanel className="space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-center gap-2">
            <Users className="h-4 w-4 text-primary" />
            <div>
              <h2 className="text-base font-bold">
                {tm.title} ({activeWorkspace.name})
              </h2>
              <p className="text-xs text-muted-foreground">{tm.subtitle}</p>
            </div>
          </div>
          {manage && (
            <Button size="sm" onClick={() => setInviting(true)}>
              <UserPlus className="h-3.5 w-3.5" />
              <span>{tm.invite}</span>
            </Button>
          )}
        </div>
        <ul className="divide-y divide-border">
          {members.map((m) => {
            const me = m.user_id === principal?.user_id;
            return (
              <li key={m.user_id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                <div className="min-w-0">
                  <div className="text-sm font-semibold">
                    {m.name}
                    {me && <span className="font-normal text-muted-foreground"> ({tm.you})</span>}
                  </div>
                  <div className="text-xs text-muted-foreground">
                    {[m.email, tm.since.replace('{date}', formatDate(m.joined_at, locale))].filter(Boolean).join(' · ')}
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {manage ? (
                    <>
                      {persons.length > 0 && (
                        <Select
                          aria-label={`${m.name}: ${tm.person}`}
                          value={m.person_id ?? ''}
                          onChange={(e) => {
                            const personId = e.target.value;
                            void run(async () => {
                              await api.updateMember(wsId, m.user_id, { person_id: personId });
                              if (me) await refreshWorkspaces();
                            });
                          }}
                          className="h-8 text-xs"
                        >
                          <option value="">{tm.noPerson}</option>
                          {persons
                            .filter((p) => p.id === m.person_id || freePersons.includes(p))
                            .map((p) => (
                              <option key={p.id} value={p.id}>
                                {p.name}
                              </option>
                            ))}
                        </Select>
                      )}
                      <Select
                        aria-label={`${m.name}: ${t.sharing.invite.role}`}
                        value={m.role}
                        onChange={(e) => {
                          const role = e.target.value as WorkspaceRole;
                          if (role === 'owner' && !window.confirm(tm.ownerConfirm.replace('{name}', m.name))) return;
                          void run(async () => {
                            await api.updateMember(wsId, m.user_id, { role });
                            if (me) await refreshWorkspaces();
                          });
                        }}
                        className="h-8 text-xs"
                      >
                        {ROLES.map((r) => (
                          <option key={r} value={r}>
                            {t.sharing.roles[r]}
                          </option>
                        ))}
                      </Select>
                    </>
                  ) : (
                    <>
                      {personName(m.person_id) && <span className="text-xs text-muted-foreground">{personName(m.person_id)}</span>}
                      <StatusPill tone={m.role === 'owner' ? 'primary' : 'neutral'}>{t.sharing.roles[m.role]}</StatusPill>
                    </>
                  )}
                  {me && members.length > 1 && (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        if (!window.confirm(tm.leaveConfirm.replace('{name}', activeWorkspace.name))) return;
                        setError('');
                        api
                          .leaveWorkspace(wsId)
                          .then(refreshWorkspaces)
                          .catch((err) => setError(err instanceof Error ? err.message : String(err)));
                      }}
                    >
                      <LogOut className="h-3.5 w-3.5" />
                      <span>{tm.leave}</span>
                    </Button>
                  )}
                  {manage && !me && (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="status-critical"
                      onClick={() => {
                        if (window.confirm(tm.removeConfirm.replace('{name}', m.name))) void run(() => api.removeMember(wsId, m.user_id));
                      }}
                    >
                      {tm.remove}
                    </Button>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      </GlassPanel>

      {manage && (
        <>
          <GlassPanel className="space-y-4">
            <div className="flex items-center gap-2">
              <Share2 className="h-4 w-4 text-primary" />
              <div>
                <h2 className="text-base font-bold">{tm.sharesTitle}</h2>
                <p className="text-xs text-muted-foreground">{tm.sharesSubtitle}</p>
              </div>
            </div>
            {shares.length === 0 ? (
              <p className="text-sm text-muted-foreground">{tm.noShares}</p>
            ) : (
              <ul className="divide-y divide-border">
                {shares.map((s) => (
                  <li key={s.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                        {s.name}
                        <StatusPill tone="neutral">{t.sharing.access[s.access]}</StatusPill>
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {s.accounts.map((a) => accountName.get(a.account_id) ?? '…').join(', ')}
                      </div>
                    </div>
                    <div className="flex gap-1.5">
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => setEditing({ share: s, access: s.access, selected: s.accounts.map((a) => a.account_id) })}
                      >
                        {tm.changeShare}
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        className="status-critical"
                        onClick={() => {
                          if (window.confirm(tm.endShareConfirm.replace('{name}', s.name))) void run(() => api.endShare(wsId, s.id));
                        }}
                      >
                        {tm.endShare}
                      </Button>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </GlassPanel>

          <GlassPanel className="space-y-3">
            <h2 className="text-base font-bold">{tm.invitesTitle}</h2>
            {invites.length === 0 ? (
              <p className="text-sm text-muted-foreground">{tm.noInvites}</p>
            ) : (
              <ul className="divide-y divide-border text-sm">
                {invites.map((i) => (
                  <li key={i.id} className="flex items-center justify-between gap-3 py-2">
                    <span className="min-w-0">
                      {inviteText(i)}{' '}
                      <span className="text-xs text-muted-foreground">{tm.until.replace('{date}', formatDate(i.expires_at, locale))}</span>
                    </span>
                    <Button size="sm" variant="ghost" onClick={() => void run(() => api.revokeInvite(wsId, i.id))}>
                      {tm.revoke}
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </GlassPanel>

          <GlassPanel className="space-y-3">
            <h2 className="text-base font-bold">{tm.auditTitle}</h2>
            {events.length === 0 ? (
              <p className="text-sm text-muted-foreground">{tm.noAudit}</p>
            ) : (
              <ul className="max-h-72 divide-y divide-border overflow-y-auto text-sm">
                {events.map((e) => (
                  <li key={e.id} className="flex flex-wrap items-baseline justify-between gap-2 py-2">
                    <span>
                      <span className="font-medium">{e.actor_name}</span>: {tm.actions[e.action] ?? t.settings.devices.actions[e.action] ?? e.action}
                      {e.detail && <span className="ml-1.5 text-xs text-muted-foreground">{auditDetail(e.detail, t.sharing)}</span>}
                    </span>
                    <span className="font-data text-xs text-muted-foreground">{formatDate(e.created_at, locale)}</span>
                  </li>
                ))}
              </ul>
            )}
          </GlassPanel>
        </>
      )}

      {inviting && (
        <InviteDialog
          workspaceId={wsId}
          accounts={accounts}
          persons={freePersons}
          onClose={() => {
            setInviting(false);
            void run(async () => undefined);
          }}
        />
      )}
      <Modal open={!!editing} title={`${tm.sharesTitle}: ${editing?.share.name ?? ''}`} onClose={() => setEditing(null)} maxWidth="max-w-md">
        {editing && (
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              const { share, access, selected } = editing;
              setEditing(null);
              void run(() => api.updateShare(wsId, share.id, { access, account_ids: selected }));
            }}
          >
            <ShareFields
              accounts={accounts}
              selected={editing.selected}
              onSelected={(selected) => setEditing({ ...editing, selected })}
              access={editing.access}
              onAccess={(access) => setEditing({ ...editing, access })}
            />
            <Button type="submit" className="w-full" disabled={editing.selected.length === 0}>
              {t.app.save}
            </Button>
          </form>
        )}
      </Modal>
    </div>
  );
}
