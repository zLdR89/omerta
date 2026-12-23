import { describe, expect, it } from 'vitest';
import { accessOf, pickWorkspace } from './access';
import type { Workspace } from './api';

const ws = (id: string, extra: Partial<Workspace>): Workspace => ({
  id,
  name: id,
  kind: 'personal',
  default_currency: 'EUR',
  created_at: '',
  ...extra,
});
const share = (access: 'view' | 'edit', edit: string[]) =>
  ws('s', { share: { id: 's', shared_by: 'Sam', access, default_currency: 'EUR', account_ids: ['a', 'b'], edit_account_ids: edit } });

describe('accessOf', () => {
  it('follows the role', () => {
    expect(accessOf(ws('o', { role: 'owner' }))).toMatchObject({ manage: true, edit: true, readOnly: false });
    expect(accessOf(ws('e', { role: 'editor' }))).toMatchObject({ manage: false, edit: true, readOnly: false });
    const viewer = accessOf(ws('v', { role: 'viewer' }));
    expect(viewer).toMatchObject({ manage: false, edit: false, readOnly: true });
    expect(viewer.editBooking('a')).toBe(false);
  });

  it('limits shares to bookings of the accounts that may be edited', () => {
    expect(accessOf(share('view', []))).toMatchObject({ manage: false, edit: false, readOnly: true });
    const edit = accessOf(share('edit', ['a']));
    expect(edit).toMatchObject({ manage: false, edit: false, readOnly: false });
    expect(edit.editBooking('a')).toBe(true);
    expect(edit.editBooking('b')).toBe(false);
  });

  it('starts in an own workspace, not in the first one listed', () => {
    const list = [ws('household', { role: 'editor' }), ws('mine', { role: 'owner' }), share('view', [])];
    expect(pickWorkspace(list, '')?.id).toBe('mine');
    expect(pickWorkspace(list, 'gone')?.id).toBe('mine');
    expect(pickWorkspace(list, 's')?.id).toBe('s');
    expect(pickWorkspace([], 'x')).toBeNull();
  });
});
