import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../i18n/context';
import { SettingsPage } from './SettingsPage';

vi.mock('../lib/auth', () => ({ useAuth: () => ({ activeWorkspace: null, principal: { role: 'viewer' } }) }));
vi.mock('../lib/access', () => ({ useAccess: () => ({ share: null }) }));

describe('SettingsPage support link', () => {
  it.each([
    ['en', 'Support Omerta', 'https://zldr89.github.io/omerta/#support'],
    ['de', 'Omerta unterstützen', 'https://zldr89.github.io/omerta/de/#support'],
  ])('links to the project website in %s, in a new tab and without a referrer', (lang, name, href) => {
    localStorage.setItem('omerta.lang', lang);
    render(<MemoryRouter><I18nProvider><SettingsPage /></I18nProvider></MemoryRouter>);
    const link = screen.getByRole('link', { name });
    expect(link).toHaveAttribute('href', href);
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });
});
