import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ViewEditor } from '../components/ViewEditor';
import { WorkspaceSwitcher } from '../components/WorkspaceSwitcher';
import { I18nProvider } from '../i18n/context';
import type { CombinedView, Workspace } from '../lib/api';
import { ThemeProvider } from '../lib/theme';
import { pickView } from '../lib/views';
import { ViewContractsPage, ViewOverviewPage, ViewTransactionsPage } from './ViewPages';

const own: Workspace = { id: 'w1', name: 'Family', kind: 'household', default_currency: 'EUR', created_at: '', role: 'owner' };
const sam: Workspace = {
  id: 'w2',
  name: 'Shared by Sam',
  kind: 'personal',
  default_currency: 'EUR',
  created_at: '',
  share: { id: 'w2', shared_by: 'Sam', access: 'view', default_currency: 'EUR', account_ids: ['a2'], edit_account_ids: [] },
};
const view: CombinedView = {
  id: 'v1',
  name: '',
  target_currency: 'EUR',
  start: false,
  created_at: '',
  updated_at: '',
  sources: [
    { id: 'w1', kind: 'workspace', name: 'Family', workspace_kind: 'household', access: 'owner', default_currency: 'EUR' },
    { id: 'w2', kind: 'share', shared_by: 'Sam', access: 'view', default_currency: 'EUR' },
  ],
};
const base = {
  principal: { kind: 'session', user_id: 'u1', role: 'user' },
  workspaces: [own],
  sharedWorkspaces: [sam],
  activeWorkspace: own,
  views: [] as CombinedView[],
  activeView: null as CombinedView | null,
  setActiveViewId: vi.fn(),
  setActiveWorkspaceId: vi.fn(),
  refreshViews: vi.fn().mockResolvedValue(undefined),
  persons: [],
  personFilter: '',
  setPersonFilter: vi.fn(),
};
let state = base;
vi.mock('../lib/auth', () => ({ useAuth: () => state }));

const calls = vi.hoisted(() => ({}) as Record<string, ReturnType<typeof vi.fn>>);
vi.mock('../lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/api')>()),
  api: new Proxy({}, { get: (_t, name: string) => (calls[name] ??= vi.fn().mockResolvedValue({})) }),
}));
const answer = (name: string, value: unknown) => (calls[name] ??= vi.fn()).mockResolvedValue(value);

const show = (node: ReactNode, path = '/') =>
  render(
    <ThemeProvider>
      <I18nProvider>
        <MemoryRouter initialEntries={[path]}>{node}</MemoryRouter>
      </I18nProvider>
    </ThemeProvider>
  );

const tx = (id: string, who: string, amount: number) => ({
  id,
  account_id: 'a1',
  booking_date: '2026-12-01T00:00:00Z',
  amount_minor: amount,
  currency: 'EUR',
  counterparty_name: who,
  remittance_info: `Text of ${who}`,
  status: 'booked',
  is_internal_transfer: false,
});
const summary = {
  view,
  net_worth: { target_currency: 'EUR', total_net_worth_minor: 350000 },
  by_source: [
    { source_id: 'w1', cash_minor: 100000, portfolio_minor: 0, total_minor: 100000, accounts_count: 1 },
    { source_id: 'w2', cash_minor: 250000, portfolio_minor: 0, total_minor: 250000, accounts_count: 1 },
  ],
  monthly: [],
  by_category: [],
  balance_history: [],
  transfers: { matched: 1, suggested: 1 },
  missing_currencies: ['JPY'],
};

beforeEach(() => {
  localStorage.setItem('omerta.lang', 'en');
  state = base;
  for (const k of Object.keys(calls)) calls[k].mockReset().mockResolvedValue({});
  vi.clearAllMocks();
  answer('viewSummary', summary);
  answer('viewForecast', {
    forecast: { currency: 'EUR', free_to_spend_minor: 222200, upcoming_obligations: [{ contract_id: 'c1', provider_name: 'Rent GmbH', due_date: '2026-12-24T00:00:00Z', amount_minor: 135000, currency: 'EUR' }] },
    missing_currencies: [],
  });
  answer('viewAccounts', { accounts: [{ source_id: 'w1', account: { id: 'a1', name: 'Giro', account_type: 'checking', currency: 'EUR', balance_minor: 100000 } }] });
});

describe('choosing a view', () => {
  it('opens the start view only on the home page, and only until something else is chosen', () => {
    const start = { ...view, start: true };
    expect(pickView([view, start], null, '/')).toBe(start);
    expect(pickView([start], null, '/settings/members')).toBeNull();
    expect(pickView([start], '', '/')).toBeNull();
    expect(pickView([view], 'gone', '/')).toBeNull();
  });

  it('is offered in the switcher and saves the picked sources', async () => {
    answer('createView', view);
    show(<WorkspaceSwitcher />);
    fireEvent.click(screen.getByRole('button', { name: /Switch workspace or person/ }));
    fireEvent.click(screen.getByRole('button', { name: /^Total/ }));
    const dialog = screen.getByRole('dialog', { name: 'Combined view' });
    fireEvent.click(within(dialog).getByRole('checkbox', { name: 'Shared by Sam' }));
    fireEvent.click(within(dialog).getByRole('checkbox', { name: 'Open this view first' }));
    fireEvent.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(calls.createView).toHaveBeenCalledWith({ name: '', target_currency: 'EUR', start: true, source_ids: ['w1'] }));
    await waitFor(() => expect(base.setActiveViewId).toHaveBeenCalledWith('v1'));
  });

  it('switches to a saved view and back to a workspace', () => {
    state = { ...base, views: [view], activeView: view };
    show(<WorkspaceSwitcher />);
    fireEvent.click(screen.getByRole('button', { name: 'Switch workspace or person: Total' }));
    expect(screen.getByRole('button', { name: /Total.*2 sources/ })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: /Family/ })).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(screen.getByRole('button', { name: /Family/ }));
    expect(base.setActiveWorkspaceId).toHaveBeenCalledWith('w1');
  });

  it('is not offered with a single workspace', () => {
    state = { ...base, sharedWorkspaces: [] };
    show(<WorkspaceSwitcher />);
    fireEvent.click(screen.getByRole('button', { name: 'Add a workspace or person' }));
    expect(screen.queryByText('Total')).not.toBeInTheDocument();
  });

  it('needs at least one source', () => {
    show(<ViewEditor view={{ ...view, sources: [] }} onClose={vi.fn()} />);
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });
});

describe('view pages', () => {
  it('shows the total, each source and what may be a transfer', async () => {
    answer('viewTransfers', {
      matched: [{ from: { source_id: 'w1', transaction: tx('t3', 'Sam', -100) }, to: { source_id: 'w2', transaction: tx('t4', 'Alex', 100) }, reason: 'name' }],
      suggestions: [{ from: { source_id: 'w1', transaction: tx('t1', 'Shop', -1999) }, to: { source_id: 'w2', transaction: tx('t2', 'Refund', 1999) } }],
      rejected: [],
    });
    show(<ViewOverviewPage view={view} />);
    expect(await screen.findByText(/3,500\.00/)).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Shared by Sam' })).toHaveTextContent('2,500.00');
    expect(screen.getByText(/no exchange rate is known: JPY/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Review' }));
    const pair = await screen.findByRole('region', { name: 'Is this a transfer?' });
    fireEvent.click(within(pair).getByRole('button', { name: 'Transfer' }));
    await waitFor(() => expect(calls.decideViewTransfer).toHaveBeenCalledWith('v1', { from_id: 't1', to_id: 't2', decision: 'confirmed' }));
    await waitFor(() => expect(calls.viewSummary).toHaveBeenCalledTimes(2));
    expect(screen.getByRole('region', { name: 'Recognised' })).toHaveTextContent('name matches');
  });

  it('marks the source of each booking and opens it in its workspace, with nothing to edit', async () => {
    answer('viewTransactions', {
      transactions: [
        { source_id: 'w2', transaction: tx('t1', 'Alex', 5000), transfer: true, partner: { source_id: 'w1', transaction_id: 't9', reason: 'name' } },
        { source_id: 'w1', transaction: tx('t2', 'Cafe', -500), transfer: false, category: { key: 'dining', name: 'Dining' } },
      ],
      total: 2,
    });
    show(<ViewTransactionsPage view={view} />, '/transactions?flow=income');
    fireEvent.click(await screen.findByRole('button', { name: /Alex/ }));
    expect(calls.viewTransactions).toHaveBeenCalledWith('v1', expect.objectContaining({ flow: 'income', offset: 0 }));
    expect(screen.getByRole('button', { name: /Alex/ })).toHaveTextContent(/Shared by Sam.*Transfer/);
    expect(screen.getByText(/Transfer between sources/)).toHaveTextContent('Family');
    expect(screen.queryByRole('button', { name: 'Actions' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Open in Shared by Sam' }));
    expect(base.setActiveWorkspaceId).toHaveBeenCalledWith('w2');
  });

  it('shows nothing stale when the server refuses', async () => {
    (calls.viewTransactions ??= vi.fn()).mockRejectedValue(new Error('view not found'));
    show(<ViewTransactionsPage view={view} />);
    expect(await screen.findByRole('alert')).toHaveTextContent('view not found');
    expect(screen.queryByText('Cafe')).not.toBeInTheDocument();
  });

  it('says so when every source is gone', () => {
    show(<ViewContractsPage view={{ ...view, sources: [] }} />);
    expect(screen.getByText(/no longer have access to any source/)).toBeInTheDocument();
  });

  it('lists contracts with their source and leaves transfers out of the costs', async () => {
    const contract = { id: 'c1', name: 'Household money', amount_minor: 80000, currency: 'EUR', interval: 'monthly', status: 'active' };
    answer('viewContracts', {
      contracts: [{ source_id: 'w1', contract, monthly_minor: 80000, transfer: true }],
      target_currency: 'EUR',
      missing_currencies: [],
      monthly_expenses_minor: 0,
      monthly_income_minor: 0,
    });
    show(<ViewContractsPage view={view} />);
    const row = (await screen.findByText('Household money')).closest('li')!;
    expect(row).toHaveTextContent('Transfer between sources');
    expect(row).toHaveTextContent('Family');
  });
});
