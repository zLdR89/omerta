import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../../i18n/context';
import { WorkspacesPersonsTab } from './WorkspacesPersonsTab';

const listAllAccounts = vi.fn();
const listPersons = vi.fn();
const moveAccount = vi.fn();
const patchAccount = vi.fn();
const refreshWorkspaces = vi.fn();
const setActiveWorkspaceId = vi.fn();

const mockWorkspaces = [
  { id: 'ws-1', name: 'Personal', kind: 'personal' as const, default_currency: 'EUR', created_at: '2026-01-01T00:00:00Z' },
  { id: 'ws-2', name: 'Business', kind: 'business' as const, default_currency: 'EUR', created_at: '2026-01-01T00:00:00Z' },
];

vi.mock('../../lib/auth', () => ({
  useAuth: () => ({
    workspaces: mockWorkspaces,
    activeWorkspace: mockWorkspaces[0],
    refreshWorkspaces,
    setActiveWorkspaceId,
  }),
}));

vi.mock('../../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api')>();
  return {
    ...actual,
    api: {
      ...actual.api,
      listAllAccounts: () => listAllAccounts(),
      listPersons: (wsId: string) => listPersons(wsId),
      moveAccount: (wsId: string, accountId: string, targetWorkspaceId: string) =>
        moveAccount(wsId, accountId, targetWorkspaceId),
      patchAccount: (wsId: string, accountId: string, payload: { person_id?: string }) =>
        patchAccount(wsId, accountId, payload),
    },
  };
});

describe('WorkspacesPersonsTab', () => {
  beforeEach(() => {
    localStorage.setItem('omerta.lang', 'en');
    vi.clearAllMocks();
    listAllAccounts.mockResolvedValue({
      accounts: [
        {
          id: 'acc-1',
          workspace_id: 'ws-1',
          connection_id: 'conn-1',
          external_id: 'ext-1',
          name: 'Main Checking',
          iban_masked: 'DE89 **** **** 3000',
          account_type: 'checking',
          currency: 'EUR',
          balance_minor: 125000,
          person_id: 'p-1',
        },
      ],
    });
    listPersons.mockImplementation((wsId: string) => {
      if (wsId === 'ws-1') {
        return Promise.resolve({
          persons: [
            { id: 'p-1', workspace_id: 'ws-1', name: 'Alex', color: '#C9A25B', is_shared: false, created_at: '' },
            { id: 'p-2', workspace_id: 'ws-1', name: 'Sam', color: '#4A7C59', is_shared: false, created_at: '' },
          ],
        });
      }
      return Promise.resolve({ persons: [] });
    });
    patchAccount.mockResolvedValue({});
    moveAccount.mockResolvedValue({});
  });

  it('allows changing both workspace and person for an account', async () => {
    render(
      <I18nProvider>
        <WorkspacesPersonsTab />
      </I18nProvider>
    );

    expect(await screen.findByText(/Main Checking/)).toBeInTheDocument();

    const personSelect = await screen.findByLabelText('Assign person');
    expect(personSelect).toHaveValue('p-1');

    fireEvent.change(personSelect, { target: { value: 'p-2' } });
    await waitFor(() => expect(patchAccount).toHaveBeenCalledWith('ws-1', 'acc-1', { person_id: 'p-2' }));

    const workspaceSelect = screen.getByLabelText('Target workspace');
    fireEvent.change(workspaceSelect, { target: { value: 'ws-2' } });
    await waitFor(() => expect(moveAccount).toHaveBeenCalledWith('ws-1', 'acc-1', 'ws-2'));
  });
});
