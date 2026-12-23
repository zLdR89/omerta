import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../i18n/context';
import { ThemeProvider } from '../lib/theme';
import { Layout } from './Layout';

let mockAuthState = {
  authStatus: { initialized: true, registration_enabled: false, demo_mode: true, demo_hide_badge: false },
  systemStatus: {
    version: 'test',
    db_driver: 'sqlite',
    ai_enabled: true,
    ai_pii_mode: 'strict',
    ai_model: 'omerta-demo-classifier',
    registration_enabled: false,
    demo_mode: true,
    demo_sandbox: true,
    demo_hide_badge: false,
  },
  principal: { kind: 'session', user_id: 'u1', email: 'demo@omerta.local', role: 'admin' },
  sharedWorkspaces: [],
  views: [],
  activeView: null,
  workspaces: [{ id: 'w1', name: 'Personal', kind: 'personal', default_currency: 'EUR', created_at: '2026-01-01' }],
  activeWorkspace: { id: 'w1', name: 'Personal', kind: 'personal', default_currency: 'EUR', created_at: '2026-01-01' },
  setActiveWorkspaceId: vi.fn(),
  logout: vi.fn(),
  persons: [{ id: 'p1', name: 'Alex', is_shared: false }],
  personFilter: '',
  setPersonFilter: vi.fn(),
};

vi.mock('../lib/auth', () => ({
  useAuth: () => mockAuthState,
}));

describe('Layout demo badge visibility', () => {
  beforeEach(() => {
    localStorage.setItem('omerta.lang', 'en');
  });

  it('shows subtle DEMO badge when demo_mode is true and demo_hide_badge is false', () => {
    mockAuthState = {
      ...mockAuthState,
      authStatus: { ...mockAuthState.authStatus, demo_mode: true, demo_hide_badge: false },
      systemStatus: { ...mockAuthState.systemStatus, demo_mode: true, demo_hide_badge: false },
    };
    render(
      <MemoryRouter>
        <ThemeProvider>
          <I18nProvider>
            <Layout />
          </I18nProvider>
        </ThemeProvider>
      </MemoryRouter>
    );
    expect(screen.getByText('DEMO')).toBeInTheDocument();
  });

  it('hides DEMO badge when demo_hide_badge is true (--clean-ui)', () => {
    mockAuthState = {
      ...mockAuthState,
      authStatus: { ...mockAuthState.authStatus, demo_mode: true, demo_hide_badge: true },
      systemStatus: { ...mockAuthState.systemStatus, demo_mode: true, demo_hide_badge: true },
    };
    render(
      <MemoryRouter>
        <ThemeProvider>
          <I18nProvider>
            <Layout />
          </I18nProvider>
        </ThemeProvider>
      </MemoryRouter>
    );
    expect(screen.queryByText('DEMO')).not.toBeInTheDocument();
  });
});

describe('Layout sidebar and switcher', () => {
  it('collapses the sidebar to an icon rail', () => {
    render(
      <ThemeProvider>
        <I18nProvider>
          <MemoryRouter>
            <Layout />
          </MemoryRouter>
        </I18nProvider>
      </ThemeProvider>
    );
    expect(screen.getAllByRole('button', { name: /Switch workspace or person: Personal · All/ }).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole('button', { name: 'Collapse' }));
    expect(screen.getByRole('button', { name: 'Expand' })).toBeInTheDocument();
  });
});
