import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../../i18n/context';
import { DevicesTab, pairingDeepLink } from './DevicesTab';

const listDevices = vi.fn();
const listAuditEvents = vi.fn();
const createDevicePairing = vi.fn();
const getDevicePairing = vi.fn();
const revokeDevice = vi.fn();

vi.mock('../../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api')>();
  return {
    ...actual,
    api: {
      ...actual.api,
      listDevices: () => listDevices(),
      listAuditEvents: () => listAuditEvents(),
      createDevicePairing: () => createDevicePairing(),
      getDevicePairing: (id: string) => getDevicePairing(id),
      revokeDevice: (id: string) => revokeDevice(id),
    },
  };
});

const device = {
  id: 'dev-1',
  user_id: 'u-1',
  name: 'Test Phone',
  platform: 'ios' as const,
  model: 'iPhone',
  app_version: '0.4.0',
  token_prefix: 'omrd_abcdefg',
  has_biometric_key: true,
  created_at: '2026-12-01T10:00:00Z',
};

describe('DevicesTab', () => {
  beforeEach(() => {
    localStorage.setItem('omerta.lang', 'en');
    vi.clearAllMocks();
    listDevices.mockResolvedValue({ devices: [device], current_device_id: '' });
    listAuditEvents.mockResolvedValue({
      events: [{ id: 'e1', actor_kind: 'device', action: 'device.paired', detail: '', created_at: '2026-12-01T10:00:00Z' }],
    });
  });

  it('builds the pairing deep link with the server origin', () => {
    expect(pairingDeepLink('https://omerta.example.test', 'abc/+=')).toBe(
      'omerta://pair?url=https%3A%2F%2Fomerta.example.test&secret=abc%2F%2B%3D'
    );
  });

  it('lists devices with biometric state and the security log', async () => {
    render(
      <I18nProvider>
        <DevicesTab />
      </I18nProvider>
    );
    expect(await screen.findByText('Test Phone')).toBeInTheDocument();
    expect(screen.getByText('Critical actions via biometrics')).toBeInTheDocument();
    expect(screen.getByText('Device paired')).toBeInTheDocument();
  });

  it('shows the short code and QR code for a new pairing', async () => {
    createDevicePairing.mockResolvedValue({
      id: 'p-1',
      code: '7KQ2-XM9D',
      secret: 'x'.repeat(43),
      expires_at: new Date(Date.now() + 300_000).toISOString(),
    });
    getDevicePairing.mockResolvedValue({ id: 'p-1', status: 'pending', expires_at: '' });
    render(
      <I18nProvider>
        <DevicesTab />
      </I18nProvider>
    );
    fireEvent.click(await screen.findByRole('button', { name: /Pair new device/ }));
    await waitFor(() => expect(screen.getByTestId('pairing-code')).toHaveTextContent('7KQ2-XM9D'));
    expect(screen.getByRole('img', { name: 'Pair a mobile device' })).toBeInTheDocument();
  });

  it('revokes a device after confirmation', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    revokeDevice.mockResolvedValue({ status: 'revoked' });
    render(
      <I18nProvider>
        <DevicesTab />
      </I18nProvider>
    );
    fireEvent.click(await screen.findByRole('button', { name: /Revoke/ }));
    await waitFor(() => expect(revokeDevice).toHaveBeenCalledWith('dev-1'));
  });
});
