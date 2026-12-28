import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../../i18n/context';
import { SSOCard } from './SSOCard';

let connection = { available: true, name: 'Home ID', connected: false, has_password: true };
const connect = vi.fn();
const disconnect = vi.fn().mockResolvedValue({ status: 'disconnected' });

vi.mock('../../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api')>();
  return {
    ...actual,
    api: {
      ...actual.api,
      oidcConnection: () => Promise.resolve(connection),
      connectOIDC: (pw: string) => connect(pw),
      disconnectOIDC: () => disconnect(),
    },
  };
});

const show = () => render(<I18nProvider><SSOCard /></I18nProvider>);

describe('SSOCard', () => {
  beforeEach(() => {
    localStorage.setItem('omerta.lang', 'en');
    window.history.replaceState(null, '', '/settings/account');
    connection = { available: true, name: 'Home ID', connected: false, has_password: true };
  });

  it('is hidden without a provider', async () => {
    connection = { ...connection, available: false };
    const { container } = show();
    await Promise.resolve();
    expect(container).toBeEmptyDOMElement();
  });

  it('asks for the password and shows a refusal', async () => {
    connect.mockRejectedValue(new Error('current password is wrong'));
    show();
    fireEvent.change(await screen.findByLabelText(/current password/i), { target: { value: 'pw' } });
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }));
    await waitFor(() => expect(connect).toHaveBeenCalledWith('pw'));
    expect(await screen.findByText('current password is wrong')).toBeInTheDocument();
  });

  it('explains the result in own words and cleans the address', async () => {
    window.history.replaceState(null, '', '/settings/account?sso_error=%3Cb%3Ex');
    show();
    expect(await screen.findByText(/The sign-in failed/)).toBeInTheDocument();
    expect(window.location.search).toBe('');
  });

  it('disconnects only with a password to fall back to', async () => {
    connection = { ...connection, connected: true };
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    const { unmount } = show();
    fireEvent.click(await screen.findByRole('button', { name: 'Disconnect' }));
    await waitFor(() => expect(disconnect).toHaveBeenCalled());
    unmount();
    connection = { ...connection, connected: true, has_password: false };
    show();
    expect(await screen.findByText(/no password yet/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Disconnect' })).toBeNull();
  });
});
