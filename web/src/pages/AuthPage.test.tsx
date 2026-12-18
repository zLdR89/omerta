import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../i18n/context';
import { ThemeProvider } from '../lib/theme';
import { AuthPage } from './AuthPage';

const mockRefreshSession = vi.fn();
const mockDemoLogin = vi.fn();
let mockAuthStatus: {
  initialized: boolean;
  registration_enabled: boolean;
  demo_mode?: boolean;
  demo_sandbox?: boolean;
  demo_hide_badge?: boolean;
} = { initialized: true, registration_enabled: false, demo_mode: false };

vi.mock('../lib/auth', () => ({
  useAuth: () => ({
    authStatus: mockAuthStatus,
    refreshSession: mockRefreshSession,
  }),
}));

vi.mock('../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api')>();
  return {
    ...actual,
    api: {
      ...actual.api,
      demoLogin: (...args: unknown[]) => mockDemoLogin(...args),
    },
  };
});

describe('AuthPage', () => {
  beforeEach(() => {
    localStorage.setItem('omerta.lang', 'en');
    mockRefreshSession.mockReset();
    mockDemoLogin.mockReset();
  });

  it('shows registration locked notice when registration_enabled is false and demo_mode is off', () => {
    mockAuthStatus = { initialized: true, registration_enabled: false, demo_mode: false };
    render(
      <ThemeProvider>
        <I18nProvider>
          <AuthPage />
        </I18nProvider>
      </ThemeProvider>
    );
    expect(screen.getByText('Registration is locked')).toBeInTheDocument();
    expect(screen.queryByText('Create new account')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Launch Live Demo' })).not.toBeInTheDocument();
  });

  it('shows Launch Live Demo CTA and calls demoLogin when demo_mode is active', async () => {
    mockAuthStatus = { initialized: true, registration_enabled: false, demo_mode: true, demo_sandbox: true };
    mockDemoLogin.mockResolvedValue({ user: { email: 'demo@omerta.local' }, demo_mode: true });
    mockRefreshSession.mockResolvedValue(undefined);

    render(
      <ThemeProvider>
        <I18nProvider>
          <AuthPage />
        </I18nProvider>
      </ThemeProvider>
    );

    const btn = screen.getByRole('button', { name: 'Launch Live Demo' });
    expect(btn).toBeInTheDocument();
    expect(screen.queryByText('Registration is locked')).not.toBeInTheDocument();

    fireEvent.click(btn);
    await waitFor(() => {
      expect(mockDemoLogin).toHaveBeenCalledTimes(1);
      expect(mockRefreshSession).toHaveBeenCalledTimes(1);
    });
  });
});
