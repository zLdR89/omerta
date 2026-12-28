import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { OpenMerchants } from './OpenMerchants';
import { I18nProvider } from '../i18n/context';

const list = vi.fn();
const suggest = vi.fn();
const patch = vi.fn();
vi.mock('../lib/api', () => ({
  api: {
    listOpenMerchants: (...a: unknown[]) => list(...a),
    suggestMerchantCategories: (...a: unknown[]) => suggest(...a),
    patchTransaction: (...a: unknown[]) => patch(...a),
  },
}));

const merchant = (key: string, name: string, bookings: number, ai_withheld = false) => ({
  key,
  name,
  money_in: false,
  bookings,
  transaction_id: `tx-${key}`,
  ai_withheld,
});
const categories = [
  { id: 'c1', name: 'Groceries' },
  { id: 'c2', name: 'Dining' },
] as never;

function show(aiEnabled: boolean) {
  const onClose = vi.fn();
  render(
    <I18nProvider>
      <OpenMerchants wsId="ws" categories={categories} aiEnabled={aiEnabled} onClose={onClose} />
    </I18nProvider>
  );
  return onClose;
}

describe('OpenMerchants', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    list.mockResolvedValue({
      merchants: [merchant('a', 'Sample Bakery', 9), merchant('b', 'Erika Mustermann', 2, true)],
      unnamed_bookings: 0,
    });
    patch.mockResolvedValue({});
  });

  it('works without AI and saves the choice on the latest booking', async () => {
    show(false);
    const select = await screen.findByLabelText(/: Sample Bakery/, { selector: 'select' });
    const [save] = screen.getAllByRole('button', { name: /: Sample Bakery/ });
    expect(save).toBeDisabled();
    fireEvent.change(select, { target: { value: 'c1' } });
    fireEvent.click(save);
    await waitFor(() => expect(screen.queryByText('Sample Bakery')).toBeNull());
    expect(patch).toHaveBeenCalledWith('ws', 'tx-a', { category_id: 'c1' });
    expect(suggest).not.toHaveBeenCalled();
  });

  it('asks the AI only for names that may be sent and saves nothing by itself', async () => {
    suggest.mockResolvedValue({ suggestions: [{ key: 'a', category_id: 'c2', category_name: 'Dining' }] });
    show(true);
    const select = (await screen.findByLabelText(/: Sample Bakery/, { selector: 'select' })) as HTMLSelectElement;
    fireEvent.click(screen.getByRole('button', { name: /1/ }));
    await waitFor(() => expect(select.value).toBe('c2'));
    expect(suggest).toHaveBeenCalledTimes(1);
    expect(suggest).toHaveBeenCalledWith('ws', ['a']);
    expect(patch).not.toHaveBeenCalled();
  });
});
