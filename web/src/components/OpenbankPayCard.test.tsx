import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { OpenbankPayCard } from './OpenbankPayCard';
import { I18nProvider } from '../i18n/context';

vi.mock('../lib/auth', () => ({
  useAuth: () => ({
    activeWorkspace: { id: 'ws-1', name: 'Personal', kind: 'personal', default_currency: 'EUR' },
  }),
}));

const importMock = vi.fn();
const statusMock = vi.fn().mockResolvedValue({
  portal_sync_enabled: false,
  sidecar_healthy: false,
  has_credentials: false,
  auto_sync_enabled: false,
});
vi.mock('../lib/api', () => ({
  api: {
    importOpenbankPayJSON: (...args: unknown[]) => importMock(...args),
    getOpenbankPayStatus: (...args: unknown[]) => statusMock(...args),
  },
}));

describe('OpenbankPayCard', () => {
  it('submits pasted Openbank Pay capture JSON and renders balance summary', async () => {
    importMock.mockResolvedValueOnce({
      connection_id: 'conn-obp-1',
      account_name: 'Amazon Visa •••• 4242',
      accounts_imported: 1,
      transactions_added: 3,
      transactions_updated: 1,
      booked_count: 3,
      pending_count: 1,
      balance_found: true,
      balance_minor: -18450,
      currency: 'EUR',
      credit_limit_minor: 200000,
      available_amount_minor: 181550,
    });

    const onSynced = vi.fn();
    render(
      <I18nProvider>
        <OpenbankPayCard onSynced={onSynced} />
      </I18nProvider>
    );

    const ta = document.querySelector('textarea') as HTMLTextAreaElement;
    fireEvent.change(ta, { target: { value: '{"responses":[]}' } });

    const submit = screen.getByRole('button', { name: /Amazon Visa/i });
    fireEvent.click(submit);

    await waitFor(() => {
      expect(importMock).toHaveBeenCalledWith('ws-1', '{"responses":[]}', {
        account_name: undefined,
        card_last4: undefined,
        currency: 'EUR',
      });
    });
    expect(onSynced).toHaveBeenCalledTimes(1);
    expect(screen.getByText(/Amazon Visa •••• 4242/)).toBeTruthy();
  });
});
