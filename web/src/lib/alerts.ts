import type { PriceIncreaseAlert } from './api';

/** Stable key of a price alert, shared with the app (dismissals live in the user's preferences). */
export function alertKey(a: Pick<PriceIncreaseAlert, 'contract_id' | 'provider_name' | 'current_amount_minor'>): string {
  return `${a.contract_id || a.provider_name}@${a.current_amount_minor}`;
}

export const DISMISSED_ALERTS_PREF = 'alerts.dismissed';
