import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { I18nProvider } from '../../i18n/context';
import { AIProviderForm } from './AIProviderForm';

const getAISettings = vi.fn();
const updateAISettings = vi.fn();
const testAISettings = vi.fn();

vi.mock('../../lib/auth', () => ({ useAuth: () => ({ authStatus: {}, refreshSession: async () => undefined }) }));
vi.mock('../../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api')>();
  return {
    ...actual,
    api: {
      ...actual.api,
      getAISettings: () => getAISettings(),
      updateAISettings: (p: unknown) => updateAISettings(p),
      testAISettings: (p: unknown) => testAISettings(p),
    },
  };
});

const stored = {
  source: 'settings',
  provider: 'openai_compatible',
  base_url: 'http://192.0.2.10:11434/v1',
  model: 'small',
  has_api_key: true,
  pii_mode: 'strict',
  category_prompt: '',
  default_category_prompt: 'Default prompt',
};

async function open() {
  render(
    <I18nProvider>
      <AIProviderForm />
    </I18nProvider>
  );
  await screen.findByLabelText('Provider');
}

describe('AIProviderForm', () => {
  beforeEach(() => {
    localStorage.setItem('omerta.lang', 'en');
    vi.clearAllMocks();
    getAISettings.mockResolvedValue(stored);
    updateAISettings.mockResolvedValue(stored);
  });

  it('keeps the stored key and sends the default prompt as empty', async () => {
    await open();
    fireEvent.change(screen.getByLabelText('Model'), { target: { value: 'large' } });
    fireEvent.click(screen.getByText('Save'));
    await waitFor(() => expect(updateAISettings).toHaveBeenCalled());
    expect(updateAISettings.mock.calls[0][0]).toEqual({
      provider: 'openai_compatible',
      base_url: 'http://192.0.2.10:11434/v1',
      model: 'large',
      pii_mode: 'strict',
      category_prompt: '',
    });
  });

  it('asks for a key and hides URL and full mode for a cloud provider', async () => {
    await open();
    expect(screen.getByLabelText('API key')).not.toBeRequired();
    fireEvent.change(screen.getByLabelText('Provider'), { target: { value: 'anthropic' } });
    expect(screen.queryByLabelText('Base URL')).toBeNull();
    expect(screen.getByLabelText('API key')).toBeRequired();
    expect(screen.getByLabelText('Data sent').querySelector('option[value="full"]')).toBeNull();
  });

  it('shows why a test failed', async () => {
    testAISettings.mockRejectedValue(new Error('AI provider returned status 401'));
    await open();
    fireEvent.click(screen.getByText('Test connection'));
    expect(await screen.findByText('AI provider returned status 401')).toBeTruthy();
  });
});
