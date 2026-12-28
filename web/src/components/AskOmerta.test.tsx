import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { AskOmerta } from './AskOmerta';
import { I18nProvider } from '../i18n/context';

const ask = vi.fn();
vi.mock('../lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/api')>()),
  api: { ask: (...a: unknown[]) => ask(...a), updatePreferences: async () => ({}) },
}));

const sent = { system: 'SYSTEM', message: 'MESSAGE', question: 'How much went to PERSON_1?' };

function open() {
  render(
    <MemoryRouter>
      <I18nProvider>
        <AskOmerta wsId="ws" onClose={() => undefined} />
      </I18nProvider>
    </MemoryRouter>
  );
  fireEvent.change(screen.getByLabelText('Your question'), { target: { value: 'How much went to Erika?' } });
}

describe('AskOmerta', () => {
  beforeEach(() => {
    localStorage.setItem('omerta.lang', 'en');
    vi.clearAllMocks();
  });

  it('shows what is sent first and asks only after a second click', async () => {
    ask.mockResolvedValueOnce({ sent }).mockResolvedValueOnce({
      sent,
      understood: true,
      answer: {
        query: { kind: 'spending', period: 'this_year', category: '', merchant: 'Erika', group_by: '' },
        totals: [{ currency: 'EUR', amount_minor: 5000, count: 1 }],
        bookings: [{ id: 'b', date: '2026-01-02T00:00:00Z', name: 'Erika', amount_minor: -5000, currency: 'EUR' }],
        booking_count: 1,
      },
    });
    open();
    fireEvent.click(screen.getByRole('button', { name: 'Ask' }));
    expect(await screen.findByText(sent.question)).toBeInTheDocument();
    expect(ask.mock.calls).toEqual([['ws', 'How much went to Erika?', true]]);
    fireEvent.click(screen.getByRole('button', { name: 'Send this' }));
    expect(await screen.findByText('Spending · this year · Erika')).toBeInTheDocument();
    expect(ask.mock.calls[1]).toEqual(['ws', 'How much went to Erika?', false]);
    expect(screen.getByText('Bookings behind this (1)')).toBeInTheDocument();
  });

  it('says so when a question is not understood', async () => {
    ask.mockResolvedValue({ sent, understood: false, answer: null });
    open();
    fireEvent.click(screen.getByLabelText('Show what the AI gets before sending'));
    fireEvent.click(screen.getByRole('button', { name: 'Ask' }));
    expect(await screen.findByText(/I cannot answer that/)).toBeInTheDocument();
    expect(ask.mock.calls).toEqual([['ws', 'How much went to Erika?', false]]);
  });
});
