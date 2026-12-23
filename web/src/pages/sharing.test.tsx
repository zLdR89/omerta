import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../i18n/context';
import { ThemeProvider } from '../lib/theme';
import type { Workspace } from '../lib/api';
import { AccessBanner } from '../components/AccessBanner';
import { WorkspaceSwitcher } from '../components/WorkspaceSwitcher';
import { InvitePage, inviteDeepLink } from './InvitePage';
import { TransactionsPage } from './TransactionsPage';
import { MembersTab } from './settings/MembersTab';

const own: Workspace = { id: 'w1', name: 'Family', kind: 'household', default_currency: 'EUR', created_at: '', role: 'owner', person_id: 'p1' };
const sam: Workspace = {
  id: 'w2',
  name: 'Shared by Sam',
  kind: 'personal',
  default_currency: 'EUR',
  created_at: '',
  share: { id: 'w2', shared_by: 'Sam', access: 'view', default_currency: 'EUR', account_ids: ['a1'], edit_account_ids: [] },
};
const persons = [
  { id: 'p1', workspace_id: 'w1', name: 'Alex', is_shared: false, created_at: '' },
  { id: 'p2', workspace_id: 'w1', name: 'Kim', is_shared: false, created_at: '' },
];
const base = {
  principal: { kind: 'session', user_id: 'u1', email: 'alex@example.test', role: 'user' } as object | null,
  authStatus: { initialized: true, registration_enabled: false } as object,
  systemStatus: null,
  workspaces: [own],
  sharedWorkspaces: [sam],
  views: [],
  activeView: null,
  activeWorkspace: own,
  persons,
  personFilter: '',
  setPersonFilter: vi.fn(),
  setActiveWorkspaceId: vi.fn(),
  refreshSession: vi.fn().mockResolvedValue(undefined),
  refreshWorkspaces: vi.fn().mockResolvedValue(undefined),
  logout: vi.fn(),
};
let state = base;
vi.mock('../lib/auth', () => ({ useAuth: () => state }));

const calls = vi.hoisted(() => ({}) as Record<string, ReturnType<typeof vi.fn>>);
vi.mock('../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api')>();
  // Every API method is a spy; tests say what it answers.
  return {
    ...actual,
    api: new Proxy({}, { get: (_t, name: string) => (calls[name] ??= vi.fn().mockResolvedValue({})) }),
  };
});
function answer(name: string, value: unknown) {
  (calls[name] ??= vi.fn()).mockResolvedValue(value);
}

function show(node: ReactNode, path = '/') {
  return render(
    <ThemeProvider>
      <I18nProvider>
        <MemoryRouter initialEntries={[path]}>{node}</MemoryRouter>
      </I18nProvider>
    </ThemeProvider>
  );
}

beforeEach(() => {
  localStorage.setItem('omerta.lang', 'en');
  state = base;
  for (const k of Object.keys(calls)) calls[k].mockReset().mockResolvedValue({});
  vi.clearAllMocks();
});

describe('WorkspaceSwitcher', () => {
  it('lists workspaces, shared accounts and persons, with "Me" for the linked one', async () => {
    answer('listAccounts', { accounts: [{ id: 'a1' }, { id: 'a2', hidden: true }] });
    answer('netWorth', { net_worth: [{ currency: 'EUR', cash_balance_minor: 123400 }] });
    show(<WorkspaceSwitcher />);
    fireEvent.click(screen.getByRole('button', { name: /Switch workspace or person/ }));
    const dialog = screen.getByRole('dialog');
    expect(await within(dialog).findAllByText(/1,234\.00/)).toHaveLength(2);
    expect(within(dialog).getByText(/Household · 1 account/)).toBeInTheDocument();
    expect(within(dialog).getByText('Kim')).toBeInTheDocument();
    fireEvent.click(within(dialog).getByText('Shared by Sam'));
    expect(base.setActiveWorkspaceId).toHaveBeenCalledWith('w2');
    fireEvent.click(within(dialog).getByText('Me'));
    expect(base.setPersonFilter).toHaveBeenCalledWith('p1');
  });

  it('offers to add something when there is nothing to switch', () => {
    state = { ...base, sharedWorkspaces: [], persons: [] };
    show(<WorkspaceSwitcher />);
    fireEvent.click(screen.getByRole('button', { name: 'Add a workspace or person' }));
    expect(screen.getByText('New person')).toBeInTheDocument();
    expect(screen.queryByText('All')).not.toBeInTheDocument();
  });
});

describe('role-aware UI', () => {
  const tx = {
    id: 't1',
    workspace_id: 'w1',
    account_id: 'a1',
    dedup_hash: '',
    booking_date: '2026-12-01T00:00:00Z',
    amount_minor: -500,
    currency: 'EUR',
    counterparty_name: 'Cafe',
    note: 'Split later',
    status: 'booked',
    is_internal_transfer: false,
  };
  beforeEach(() => {
    answer('listTransactions', { transactions: [tx], total: 1 });
    answer('listAccounts', { accounts: [{ id: 'a1', name: 'Giro', currency: 'EUR', balance_minor: 0, account_type: 'checking' }] });
    answer('listCategories', { categories: [{ id: 'c1', name: 'Food' }] });
  });

  it('lets an editor change a note', async () => {
    state = { ...base, activeWorkspace: { ...own, role: 'editor' } };
    answer('patchTransaction', { ...tx, note: 'Paid' });
    show(<TransactionsPage />);
    expect((await screen.findAllByText('Split later')).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole('button', { name: 'Actions' }));
    fireEvent.click(screen.getByText('Edit note'));
    fireEvent.change(screen.getByRole('textbox', { name: 'Note' }), { target: { value: ' Paid ' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(calls.patchTransaction).toHaveBeenCalledWith('w1', 't1', { note: 'Paid' }));
  });

  it.each([
    ['a viewer', { ...own, role: 'viewer' as const }],
    ['a view share', sam],
  ])('gives %s nothing to edit', async (_who, ws) => {
    state = { ...base, activeWorkspace: ws };
    show(<TransactionsPage />);
    expect((await screen.findAllByText('Cafe')).length).toBeGreaterThan(0);
    expect(screen.getByLabelText('Category')).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Actions' })).not.toBeInTheDocument();
  });

  it('explains why', () => {
    state = { ...base, activeWorkspace: sam };
    show(<AccessBanner />);
    expect(screen.getByRole('note')).toHaveTextContent('Sam shares these accounts with you. You can look, but not change anything.');
  });
});

describe('MembersTab', () => {
  const members = [
    { user_id: 'u1', name: 'Alex', email: 'alex@example.test', role: 'owner', person_id: 'p1', joined_at: '2026-01-01T00:00:00Z' },
    { user_id: 'u2', name: 'Sam', role: 'editor', joined_at: '2026-02-01T00:00:00Z' },
  ];
  beforeEach(() => {
    answer('listMembers', { members });
    answer('listAccounts', { accounts: [{ id: 'a1', name: 'Giro', currency: 'EUR', account_type: 'checking' }] });
  });

  it('shares single accounts and shows the link once', async () => {
    answer('createInvite', {
      invite: { id: 'i1', kind: 'share', created_at: '', expires_at: '2026-12-31T00:00:00Z' },
      secret: 'abc',
      path: '/invite#abc',
      mail_sent: false,
    });
    show(<MembersTab />);
    fireEvent.click(await screen.findByRole('button', { name: 'Invite' }));
    fireEvent.click(screen.getByRole('tab', { name: /Share accounts/ }));
    const create = screen.getByRole('button', { name: 'Create invite' });
    expect(create).toBeDisabled();
    fireEvent.click(screen.getByRole('checkbox'));
    fireEvent.click(create);
    expect(await screen.findByLabelText('Link')).toHaveValue(`${window.location.origin}/invite#abc`);
    expect(screen.getByRole('img', { name: 'QR code of the link' })).toBeInTheDocument();
    expect(calls.createInvite).toHaveBeenCalledWith('w1', { kind: 'share', access: 'view', account_ids: ['a1'], email: undefined });
  });

  it('shows an editor the members but no management', async () => {
    state = { ...base, principal: { ...base.principal, user_id: 'u2' }, activeWorkspace: { ...own, role: 'editor' } };
    show(<MembersTab />);
    expect(await screen.findByText('Sam')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Leave workspace' })).toBeInTheDocument();
    for (const name of ['Invite', 'Remove']) expect(screen.queryByRole('button', { name })).not.toBeInTheDocument();
    expect(calls.listShares).not.toHaveBeenCalled();
  });
});

describe('InvitePage', () => {
  const info = { kind: 'workspace', workspace_name: 'Family', invited_by: 'Alex', role: 'editor', expires_at: '2026-12-31T00:00:00Z' };

  it('registers a new person and joins', async () => {
    state = { ...base, principal: null };
    answer('lookupInvite', info);
    answer('acceptInvite', { kind: 'workspace', workspace_id: 'w1', registered: true });
    show(<InvitePage />, '/invite#abc');
    expect(await screen.findByText('Alex invites you to the workspace "Family".')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Your name'), { target: { value: 'Sam' } });
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'sam@example.test' } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'long-test-password' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create account and accept' }));
    await waitFor(() => expect(base.setActiveWorkspaceId).toHaveBeenCalledWith('w1'));
    expect(calls.acceptInvite).toHaveBeenCalledWith({
      secret: 'abc',
      email: 'sam@example.test',
      password: 'long-test-password',
      display_name: 'Sam',
    });
  });

  it('joins with the signed-in account', async () => {
    answer('lookupInvite', info);
    answer('acceptInvite', { kind: 'workspace', workspace_id: 'w1', registered: false });
    show(<InvitePage />, '/invite#abc');
    fireEvent.click(await screen.findByRole('button', { name: 'Accept as alex@example.test' }));
    await waitFor(() => expect(calls.acceptInvite).toHaveBeenCalledWith({ secret: 'abc' }));
  });

  it('says the same for every invite that does not work', async () => {
    (calls.lookupInvite ??= vi.fn()).mockRejectedValue(new Error('invite not found'));
    show(<InvitePage />, '/invite#gone');
    expect(await screen.findByText('This invite does not work (any more). Ask for a new one.')).toBeInTheDocument();
  });

  it('builds the app link', () => {
    expect(inviteDeepLink('https://omerta.example.test', 'a-b_c')).toBe('omerta://invite?url=https%3A%2F%2Fomerta.example.test&secret=a-b_c');
  });
});
