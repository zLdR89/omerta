import React, { useState } from 'react';
import { api, type Account, type InviteOffer, type Person, type ShareAccess, type WorkspaceRole } from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatAccountLabel } from '../lib/formatters';
import { Field, FormError } from './AuthShell';
import { SecretLink } from './SecretLink';
import { Button, cn, Modal, Select } from './ui';

/** Radio cards: one choice with a line that says what it means. */
function Choice<T extends string>({
  name,
  value,
  options,
  onChange,
}: {
  name: string;
  value: T;
  options: { value: T; label: string; hint: string }[];
  onChange: (v: T) => void;
}) {
  return (
    <fieldset className="space-y-2">
      <legend className="mb-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground">{name}</legend>
      {options.map((o) => (
        <label
          key={o.value}
          className={cn(
            'flex cursor-pointer items-start gap-2.5 rounded-md border p-2.5',
            value === o.value ? 'border-primary bg-primary/10' : 'border-border hover:bg-muted'
          )}
        >
          <input type="radio" name={name} checked={value === o.value} onChange={() => onChange(o.value)} className="mt-0.5 h-4 w-4 accent-primary" />
          <span>
            <span className="block text-sm font-semibold">{o.label}</span>
            <span className="block text-xs text-muted-foreground">{o.hint}</span>
          </span>
        </label>
      ))}
    </fieldset>
  );
}

/** Pick accounts and access; used by a new share and to change an existing one. */
export function ShareFields({
  accounts,
  selected,
  onSelected,
  access,
  onAccess,
}: {
  accounts: Account[];
  selected: string[];
  onSelected: (ids: string[]) => void;
  access: ShareAccess;
  onAccess: (a: ShareAccess) => void;
}) {
  const { t } = useI18n();
  const ti = t.sharing.invite;
  return (
    <>
      <fieldset>
        <legend className="mb-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground">{ti.accounts}</legend>
        {accounts.length === 0 && <p className="text-sm text-muted-foreground">{ti.noAccounts}</p>}
        <div className="max-h-52 divide-y divide-border overflow-y-auto rounded-md border border-border">
          {accounts.map((a) => (
            <label key={a.id} className="flex cursor-pointer items-center gap-2.5 px-3 py-2 text-sm hover:bg-muted">
              <input
                type="checkbox"
                checked={selected.includes(a.id)}
                onChange={(e) => onSelected(e.target.checked ? [...selected, a.id] : selected.filter((id) => id !== a.id))}
                className="h-4 w-4 accent-primary"
              />
              <span className="truncate">{formatAccountLabel(a, t.accountTypes)}</span>
            </label>
          ))}
        </div>
      </fieldset>
      <Choice
        name={ti.accessLabel}
        value={access}
        onChange={onAccess}
        options={(['view', 'edit'] as const).map((v) => ({ value: v, label: t.sharing.access[v], hint: t.sharing.accessHints[v] }))}
      />
      <p className="text-xs text-muted-foreground">{ti.shareNote}</p>
    </>
  );
}

/** Invite someone as a member or share accounts; ends with the link and its QR code. */
export function InviteDialog({
  workspaceId,
  accounts,
  persons,
  onClose,
}: {
  workspaceId: string;
  accounts: Account[];
  /** Persons not linked to a member yet. */
  persons: Person[];
  onClose: () => void;
}) {
  const { authStatus } = useAuth();
  const { t } = useI18n();
  const ti = t.sharing.invite;
  const [kind, setKind] = useState<'workspace' | 'share'>('workspace');
  const [role, setRole] = useState<WorkspaceRole>('editor');
  const [personId, setPersonId] = useState('');
  const [selected, setSelected] = useState<string[]>([]);
  const [access, setAccess] = useState<ShareAccess>('view');
  const [email, setEmail] = useState('');
  const [offer, setOffer] = useState<InviteOffer | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      const mail = email.trim() || undefined;
      setOffer(
        await api.createInvite(
          workspaceId,
          kind === 'workspace'
            ? { kind, role, person_id: personId || undefined, email: mail }
            : { kind, access, account_ids: selected, email: mail }
        )
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal open title={ti.title} onClose={onClose} maxWidth="max-w-md">
      {offer ? (
        <SecretLink offer={offer} email={email.trim()} hint={ti.linkHint} />
      ) : (
        <form onSubmit={(e) => void submit(e)} className="space-y-4">
          {authStatus?.demo_mode && <p className="text-xs status-warning">{ti.demoNote}</p>}
          <div role="tablist" className="grid grid-cols-2 gap-1 rounded-md bg-muted p-1">
            {(['workspace', 'share'] as const).map((k) => (
              <button
                key={k}
                type="button"
                role="tab"
                aria-selected={kind === k}
                onClick={() => setKind(k)}
                className={cn('rounded px-2 py-1.5 text-center', kind === k ? 'bg-card elevation-1' : 'text-muted-foreground hover:text-foreground')}
              >
                <span className="block text-sm font-semibold">{k === 'workspace' ? ti.kindWorkspace : ti.kindShare}</span>
                <span className="block text-[11px] text-muted-foreground">{k === 'workspace' ? ti.kindWorkspaceHint : ti.kindShareHint}</span>
              </button>
            ))}
          </div>
          {kind === 'workspace' ? (
            <>
              <Choice
                name={ti.role}
                value={role}
                onChange={setRole}
                options={(['editor', 'viewer', 'owner'] as const).map((r) => ({ value: r, label: t.sharing.roles[r], hint: t.sharing.roleHints[r] }))}
              />
              {persons.length > 0 && (
                <div className="space-y-1.5">
                  <label htmlFor="invite-person" className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    {ti.person}
                  </label>
                  <Select id="invite-person" value={personId} onChange={(e) => setPersonId(e.target.value)} className="w-full">
                    <option value="">{t.sharing.members.noPerson}</option>
                    {persons.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                      </option>
                    ))}
                  </Select>
                  <p className="text-xs text-muted-foreground">{t.sharing.members.personHint}</p>
                </div>
              )}
            </>
          ) : (
            <ShareFields accounts={accounts} selected={selected} onSelected={setSelected} access={access} onAccess={setAccess} />
          )}
          {authStatus?.mail_available && (
            <Field id="invite-email" label={ti.email} hint={ti.emailHint} type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
          )}
          <FormError>{error}</FormError>
          <Button type="submit" className="w-full" disabled={busy || (kind === 'share' && selected.length === 0)}>
            {busy ? t.app.loading : ti.create}
          </Button>
        </form>
      )}
    </Modal>
  );
}
