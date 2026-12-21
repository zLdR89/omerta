// Typed REST API client for Omerta backend.
// Always uses HttpOnly session cookies (credentials: 'include').

export type WorkspaceKind = 'personal' | 'business' | 'household';

export interface AuthStatus {
  initialized: boolean;
  registration_enabled: boolean;
  demo_mode?: boolean;
  demo_sandbox?: boolean;
  demo_hide_badge?: boolean;
}

export interface SystemStatus {
  version: string;
  db_driver: string;
  ai_enabled: boolean;
  ai_pii_mode: string;
  ai_model: string;
  registration_enabled: boolean;
  demo_mode?: boolean;
  demo_sandbox?: boolean;
  demo_hide_badge?: boolean;
}

export interface Principal {
  kind: string;
  user_id: string;
  email: string;
  role: string;
  workspace_id?: string;
  scopes?: string[];
  pii_mode?: string;
}

export interface Workspace {
  id: string;
  name: string;
  kind: WorkspaceKind;
  default_currency: string;
  created_at: string;
}

export interface Person {
  id: string;
  workspace_id: string;
  name: string;
  short_name?: string;
  color?: string;
  is_shared: boolean;
  created_at: string;
}

export interface Account {
  id: string;
  workspace_id: string;
  connection_id: string;
  external_id: string;
  name: string;
  iban_masked?: string;
  account_type: string;
  currency: string;
  balance_minor: number;
  balance_updated_at?: string;
  person_id?: string | null;
  /** Institution for display, derived from the connection or the IBAN's bank code. */
  bank_name?: string;
  /** The bank's product name of the account, if reported. */
  product?: string;
  /** Own group ("Urlaub") or a pinned purpose ("@savings"); empty: derived from the type. */
  group_name?: string;
  /** Server path of the bank's stored logo, if Omerta has one. */
  bank_logo?: string;
  /** The user's own display name; wins over derived names. */
  nickname?: string;
  /** Folded away in overviews (still synced and analysed). */
  hidden?: boolean;
  /** Manual order, ascending. */
  sort_order?: number;
  /** Newest booking date (linked sources included); missing when the account has no transactions. */
  last_transaction_at?: string;
  /** Accounts linked into this one (same real account from another source, e.g. an import). */
  linked_sources?: LinkedSource[];
  /** Main pocket of the same bank account (same IBAN, other currency): list this one under it. */
  currency_parent_id?: string;
  created_at: string;
  updated_at: string;
}

export interface LinkedSource {
  account_id: string;
  name: string;
  provider: string;
  transaction_count: number;
  hidden_duplicates: number;
}

export interface Transaction {
  id: string;
  workspace_id: string;
  account_id: string;
  external_id?: string;
  dedup_hash: string;
  booking_date: string;
  value_date?: string;
  amount_minor: number;
  currency: string;
  counterparty_name?: string;
  counterparty_iban_masked?: string;
  /** API path of the recognised merchant's logo (".svg" = brand mark). */
  merchant_logo?: string;
  remittance_info?: string;
  status: 'booked' | 'pending';
  category_id?: string | null;
  contract_id?: string | null;
  person_id?: string | null;
  is_internal_transfer: boolean;
  /** Booking another source already holds: hidden, or visible while duplicate_state is 'suspect'. */
  duplicate_of?: string;
  duplicate_state?: 'suspect' | 'confirmed' | 'kept';
  created_at?: string;
}

export interface Category {
  id: string;
  workspace_id: string;
  parent_id?: string | null;
  name: string;
  icon?: string;
  color?: string;
  is_system: boolean;
}

export interface RuleCondition {
  counterparty_contains?: string;
  counterparty_regex?: string;
  remittance_contains?: string;
  remittance_regex?: string;
  account_id?: string;
  min_amount_minor?: number;
  max_amount_minor?: number;
  direction?: '' | 'debit' | 'credit';
}

export interface RuleAction {
  assign_category_id?: string | null;
  rename_counterparty?: string;
  mark_internal_transfer?: boolean | null;
  assign_contract_id?: string | null;
}

export interface Rule {
  id: string;
  workspace_id: string;
  name: string;
  priority: number;
  enabled: boolean;
  match_conditions: RuleCondition;
  actions: RuleAction;
}

export interface Contract {
  id: string;
  workspace_id: string;
  name: string;
  provider_name: string;
  merchant_logo?: string;
  category_id?: string | null;
  person_id?: string | null;
  amount_minor: number;
  previous_amount_minor?: number | null;
  currency: string;
  interval: 'monthly' | 'quarterly' | 'yearly' | 'custom';
  interval_days: number;
  next_due_date?: string | null;
  cancellation_notice_days: number;
  renewal_date?: string | null;
  confidence_score: number;
  detection_source: 'heuristic' | 'ai' | 'manual';
  /** 'income' for salary and other recurring money in; amounts stay positive. */
  kind?: 'expense' | 'income';
  /** Active but long overdue: probably ended; left out of totals. */
  lapsed?: boolean;
  status: 'active' | 'paused' | 'cancelled' | 'dismissed';
}

export interface Connection {
  id: string;
  workspace_id: string;
  provider: string;
  name: string;
  status: 'pending' | 'active' | 'expired' | 'error';
  consent_expires_at?: string | null;
  has_config: boolean;
  last_sync_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface SyncRun {
  id: string;
  connection_id: string;
  started_at: string;
  finished_at?: string | null;
  status: 'running' | 'success' | 'error';
  transactions_added: number;
  transactions_updated: number;
  error_message?: string;
}

export interface EnableBankingApp {
  id: string;
  workspace_id: string;
  name: string;
  app_id?: string;
  certificate_pem?: string;
  has_private_key: boolean;
  redirect_url?: string;
  created_at: string;
  updated_at: string;
}

export interface ASPSP {
  name: string;
  country: string;
  bic?: string;
  maximum_consent_validity?: number;
}

export interface Device {
  id: string;
  user_id: string;
  name: string;
  platform: 'ios' | 'android' | 'other';
  model: string;
  app_version: string;
  token_prefix: string;
  has_biometric_key: boolean;
  elevated_until?: string;
  last_seen_at?: string;
  created_at: string;
}

export interface DevicePairingOffer {
  id: string;
  code: string;
  secret: string;
  expires_at: string;
}

export interface DevicePairingStatus {
  id: string;
  status: 'pending' | 'paired' | 'expired';
  expires_at: string;
  device?: Device;
}

export interface AuditEvent {
  id: string;
  actor_kind: 'session' | 'device' | 'system';
  device_id?: string;
  workspace_id?: string;
  action: string;
  detail: string;
  created_at: string;
}

export interface APIToken {
  id: string;
  user_id: string;
  workspace_id: string;
  workspace_ids?: string[];
  all_workspaces?: boolean;
  name: string;
  token_prefix: string;
  scopes: string[];
  pii_mode: 'strict' | 'balanced' | 'full';
  expires_at?: string | null;
  last_used_at?: string | null;
  revoked_at?: string | null;
  created_at: string;
}

export type NotificationPreset = 'home_assistant' | 'ntfy' | 'matrix' | 'custom';

export interface NotificationChannel {
  id: string;
  user_id: string;
  workspace_id?: string | null;
  name: string;
  preset: NotificationPreset;
  has_config: boolean;
  events: string[];
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface NotificationDelivery {
  id: string;
  channel_id: string;
  dedup_key: string;
  event_type: string;
  status: 'sent' | 'error';
  error_message?: string;
  sent_at: string;
}

export interface Budget {
  id: string;
  workspace_id: string;
  category_id: string;
  person_id?: string | null;
  period: 'monthly' | 'yearly';
  limit_minor: number;
  currency: string;
  alert_threshold_pct: number;
}

export interface BudgetStatus {
  budget_id: string;
  category_id: string;
  category_name: string;
  person_id?: string | null;
  period: 'monthly' | 'yearly';
  period_label: string;
  currency: string;
  limit_minor: number;
  spent_minor: number;
  remaining_minor: number;
  percent_used: number;
  alert_threshold_pct: number;
  status: 'ok' | 'warning' | 'exceeded';
}

export interface OpenbankPayImportResponse {
  connection_id: string;
  account_name: string;
  card_last4?: string;
  accounts_imported: number;
  transactions_added: number;
  transactions_updated: number;
  booked_count: number;
  pending_count: number;
  balance_found: boolean;
  balance_minor: number;
  currency: string;
  credit_limit_minor?: number;
  available_amount_minor?: number;
}

export interface OpenbankPayStatusResponse {
  portal_sync_enabled: boolean;
  sidecar_healthy: boolean;
  connection_id?: string;
  status?: string;
  has_credentials: boolean;
  auto_sync_enabled: boolean;
  card_last4?: string;
  account_name?: string;
  last_sync_at?: string;
}

export interface OpenbankPaySidecarSyncResponse {
  challenge_required: boolean;
  challenge_id?: string;
  challenge_text?: string;
  connection_id: string;
  account_name?: string;
  card_last4?: string;
  accounts_imported?: number;
  transactions_added?: number;
  transactions_updated?: number;
  booked_count?: number;
  pending_count?: number;
  balance_found?: boolean;
  balance_minor?: number;
  currency?: string;
  credit_limit_minor?: number;
  available_amount_minor?: number;
}

export interface HoldingDetail {
  id: string;
  workspace_id: string;
  account_id?: string | null;
  person_id?: string | null;
  security_id: string;
  quantity_micros: number;
  avg_cost_minor: number;
  market_value_minor: number;
  currency: string;
  source: string;
  updated_at: string;
  isin: string;
  ticker?: string;
  security_name: string;
  asset_class: 'etf' | 'stock' | 'bond' | 'fund' | 'crypto' | 'other';
  last_price_minor: number;
  cost_basis_minor: number;
  unrealized_gain_minor: number;
  unrealized_gain_bps: number;
}

export interface CurrencyNetWorth {
  currency: string;
  cash_balance_minor: number;
  portfolio_market_minor: number;
  portfolio_cost_basis_minor: number;
  portfolio_gain_minor: number;
  portfolio_gain_bps: number;
  total_net_worth_minor: number;
  accounts_count: number;
  holdings_count: number;
}

export interface FXRate {
  base_currency: string;
  quote_currency: string;
  rate_micros: number;
  source: string;
  as_of_date: string;
  updated_at: string;
}

export interface ConsolidatedNetWorth {
  target_currency: string;
  cash_balance_minor: number;
  portfolio_market_minor: number;
  portfolio_cost_basis_minor: number;
  portfolio_gain_minor: number;
  portfolio_gain_bps: number;
  total_net_worth_minor: number;
  accounts_count: number;
  holdings_count: number;
  as_of_date?: string;
  missing_currencies?: string[];
  rates_used?: FXRate[];
}

export interface RestoreResult {
  dry_run: boolean;
  persons_restored: number;
  categories_restored: number;
  accounts_restored: number;
  contracts_restored: number;
  rules_restored: number;
  budgets_restored: number;
  securities_restored: number;
  holdings_restored: number;
  transactions_added: number;
  transactions_skipped: number;
}

export interface FinancialDigest {
  workspace_id: string;
  workspace_name: string;
  period: 'weekly' | 'monthly';
  period_label: string;
  from_date: string;
  to_date: string;
  budget_warnings: number;
  budget_exceeded: number;
  expiring_consents: number;
  price_increase_count: number;
  title: string;
  message: string;
}

export interface FinTSBankEndpoint {
  name: string;
  blz: string;
  bic: string;
  fints_url: string;
  sca_method: string;
  notes: string;
}

export interface FinTSSyncResponse {
  challenge_required: boolean;
  dialog_id?: string;
  order_ref?: string;
  challenge_text?: string;
  transactions_added?: number;
  transactions_updated?: number;
}

export interface BatchCategorySuggestion {
  transaction_id: string;
  counterparty_name: string;
  amount_minor: number;
  currency: string;
  category_id?: string;
  category_name: string;
  confidence: number;
  reason?: string;
}

export interface CategorySpending {
  category_id?: string;
  category_name: string;
  currency: string;
  total_minor: number;
  outflow_minor: number;
  inflow_minor: number;
  tx_count: number;
}

export interface CurrencySummary {
  currency: string;
  inflow_minor: number;
  outflow_minor: number;
  net_minor: number;
  tx_count: number;
  by_category: CategorySpending[];
}

export interface UpcomingObligation {
  contract_id?: string;
  provider_name: string;
  merchant_logo?: string;
  due_date: string;
  amount_minor: number;
  currency: string;
}

export interface CurrencyForecast {
  currency: string;
  horizon_days: number;
  current_balance_minor: number;
  upcoming_fixed_minor: number;
  free_to_spend_minor: number;
  upcoming_obligations: UpcomingObligation[];
  upcoming_income?: UpcomingObligation[];
}

export interface PriceIncreaseAlert {
  contract_id?: string;
  provider_name: string;
  currency: string;
  previous_amount_minor: number;
  current_amount_minor: number;
  delta_minor: number;
  increase_bps: number;
  detected_at: string;
}

export interface MonthlyCategorySpend {
  month: string;
  currency: string;
  category_id?: string;
  category_name: string;
  outflow_minor: number;
}

export interface MonthlyBalance {
  month: string;
  currency: string;
  balance_minor: number;
}

export interface MonthlyCashflowBucket {
  month: string;
  currency: string;
  inflow_minor: number;
  outflow_minor: number;
  net_minor: number;
  tx_count: number;
}

export interface PersonBreakdown {
  person_id?: string;
  person_name: string;
  color?: string;
  is_shared: boolean;
  currency: string;
  balance_minor: number;
  inflow_minor: number;
  outflow_minor: number;
  net_minor: number;
  tx_count: number;
}

export interface AccountMergeSuggestion {
  source_account: Account;
  target_account: Account;
  source_provider: string;
  target_provider: string;
  source_tx_count: number;
  target_tx_count: number;
  match_reason: string;
}

export interface AccountMergeResult {
  source_account_id: string;
  target_account_id: string;
  transactions_moved: number;
  transactions_deduplicated: number;
  source_deleted: boolean;
  dry_run: boolean;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    ...init,
    headers: {
      ...(init?.body && !(init.body instanceof ArrayBuffer) && !(init.body instanceof Uint8Array) && !(init.body instanceof Blob)
        ? { 'Content-Type': 'application/json' }
        : {}),
      ...(init?.headers || {}),
    },
  });

  if (res.status === 204) {
    return undefined as T;
  }

  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }

  if (!res.ok) {
    const msg =
      parsed && typeof parsed === 'object' && 'error' in parsed && typeof (parsed as { error: unknown }).error === 'string'
        ? (parsed as { error: string }).error
        : `HTTP ${res.status}`;
    throw new ApiError(res.status, msg);
  }
  return parsed as T;
}

function qs(params: Record<string, string | number | boolean | undefined | null>): string {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') {
      sp.set(k, String(v));
    }
  }
  const s = sp.toString();
  return s ? `?${s}` : '';
}

export const api = {
  // Auth & System
  authStatus: () => request<AuthStatus>('/api/v1/auth/status'),
  me: () => request<Principal>('/api/v1/auth/me'),
  getPreferences: () => request<Record<string, unknown>>('/api/v1/auth/me/preferences'),
  putPreferences: (prefs: Record<string, unknown>) =>
    request<Record<string, unknown>>('/api/v1/auth/me/preferences', { method: 'PUT', body: JSON.stringify(prefs) }),
  systemStatus: () => request<SystemStatus>('/api/v1/system/status'),
  login: (email: string, password: string) =>
    request<{ user: Principal }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    }),
  demoLogin: () =>
    request<{ user: Principal; demo_mode: boolean }>('/api/v1/auth/demo-login', {
      method: 'POST',
    }),
  register: (payload: { email: string; password: string; workspace_name?: string; default_currency?: string }) =>
    request<{ user: Principal; workspace: Workspace }>('/api/v1/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  logout: () => request<{ status: string }>('/api/v1/auth/logout', { method: 'POST' }),

  // Workspaces
  listWorkspaces: () => request<{ workspaces: Workspace[] }>('/api/v1/workspaces'),
  createWorkspace: (payload: { name: string; kind: WorkspaceKind; default_currency: string }) =>
    request<Workspace>('/api/v1/workspaces', { method: 'POST', body: JSON.stringify(payload) }),
  updateWorkspace: (wsId: string, payload: { name?: string; kind?: WorkspaceKind; default_currency?: string }) =>
    request<Workspace>(`/api/v1/workspaces/${wsId}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteWorkspace: (wsId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}`, { method: 'DELETE' }),

  // Persons
  listPersons: (wsId: string) => request<{ persons: Person[] }>(`/api/v1/workspaces/${wsId}/persons`),
  createPerson: (wsId: string, payload: { name: string; short_name?: string; color?: string; is_shared?: boolean }) =>
    request<Person>(`/api/v1/workspaces/${wsId}/persons`, { method: 'POST', body: JSON.stringify(payload) }),
  updatePerson: (
    wsId: string,
    personId: string,
    payload: { name?: string; short_name?: string; color?: string; is_shared?: boolean }
  ) => request<Person>(`/api/v1/workspaces/${wsId}/persons/${personId}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deletePerson: (wsId: string, personId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/persons/${personId}`, { method: 'DELETE' }),

  // Accounts, Merge & Move
  listAccounts: (wsId: string, personId?: string) =>
    request<{ accounts: Account[] }>(`/api/v1/workspaces/${wsId}/accounts${qs({ person_id: personId })}`),
  patchAccount: (
    wsId: string,
    accountId: string,
    payload: { name?: string; nickname?: string; account_type?: string; person_id?: string; hidden?: boolean; group_name?: string }
  ) => request<Account>(`/api/v1/workspaces/${wsId}/accounts/${accountId}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  reorderAccounts: (wsId: string, accountIds: string[]) =>
    request<{ accounts: Account[] }>(`/api/v1/workspaces/${wsId}/accounts/order`, {
      method: 'POST',
      body: JSON.stringify({ account_ids: accountIds }),
    }),
  moveAccount: (wsId: string, accountId: string, targetWorkspaceId: string) =>
    request<Account>(`/api/v1/workspaces/${wsId}/accounts/${accountId}/move`, {
      method: 'POST',
      body: JSON.stringify({ target_workspace_id: targetWorkspaceId }),
    }),
  listMergeSuggestions: (wsId: string) =>
    request<{ suggestions: AccountMergeSuggestion[] }>(`/api/v1/workspaces/${wsId}/accounts/merge-suggestions`),
  unlinkAccount: (wsId: string, accountId: string) =>
    request<{ accounts: Account[] }>(`/api/v1/workspaces/${wsId}/accounts/${accountId}/unlink`, { method: 'POST' }),
  decideDuplicate: (wsId: string, txId: string, action: 'confirm' | 'keep') =>
    request<Transaction>(`/api/v1/workspaces/${wsId}/transactions/${txId}/duplicate`, {
      method: 'POST',
      body: JSON.stringify({ action }),
    }),
  mergeAccounts: (wsId: string, payload: { source_account_id: string; target_account_id: string; dry_run?: boolean }) =>
    request<AccountMergeResult>(`/api/v1/workspaces/${wsId}/accounts/merge`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  // Transactions
  listTransactions: (
    wsId: string,
    params: {
      account_id?: string;
      category_id?: string;
      contract_id?: string;
      person_id?: string;
      from?: string;
      to?: string;
      search?: string;
      exclude_transfers?: boolean;
      /** income: only incoming bookings; expenses: only outgoing ones. */
      flow?: 'income' | 'expenses';
      /** include: also hidden duplicates; only: just hidden duplicates and open suspects. */
      duplicates?: 'include' | 'only';
      limit?: number;
      offset?: number;
    }
  ) =>
    request<{ transactions: Transaction[]; total: number; limit: number; offset: number }>(
      `/api/v1/workspaces/${wsId}/transactions${qs(params)}`
    ),
  patchTransaction: (
    wsId: string,
    txId: string,
    payload: {
      category_id?: string;
      contract_id?: string;
      person_id?: string;
      counterparty_name?: string;
      is_internal_transfer?: boolean;
    }
  ) =>
    request<Transaction>(`/api/v1/workspaces/${wsId}/transactions/${txId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  suggestCategory: (wsId: string, txId: string) =>
    request<{ category_id?: string; category_name: string; confidence: number; reason?: string }>(
      `/api/v1/workspaces/${wsId}/transactions/${txId}/suggest-category`,
      { method: 'POST' }
    ),

  // Categories
  listCategories: (wsId: string) => request<{ categories: Category[] }>(`/api/v1/workspaces/${wsId}/categories`),
  createCategory: (wsId: string, payload: { name: string; icon?: string; color?: string }) =>
    request<Category>(`/api/v1/workspaces/${wsId}/categories`, { method: 'POST', body: JSON.stringify(payload) }),

  // Rules
  listRules: (wsId: string) => request<{ rules: Rule[] }>(`/api/v1/workspaces/${wsId}/rules`),
  createRule: (wsId: string, payload: Omit<Rule, 'id' | 'workspace_id'>) =>
    request<Rule>(`/api/v1/workspaces/${wsId}/rules`, { method: 'POST', body: JSON.stringify(payload) }),
  updateRule: (wsId: string, ruleId: string, payload: Omit<Rule, 'id' | 'workspace_id'>) =>
    request<Rule>(`/api/v1/workspaces/${wsId}/rules/${ruleId}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteRule: (wsId: string, ruleId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/rules/${ruleId}`, { method: 'DELETE' }),
  applyRules: (wsId: string) =>
    request<{ transactions_updated: number }>(`/api/v1/workspaces/${wsId}/rules/apply`, { method: 'POST' }),

  // Contracts
  listContracts: (wsId: string, personId?: string) =>
    request<{ contracts: Contract[] }>(`/api/v1/workspaces/${wsId}/contracts${qs({ person_id: personId })}`),
  createContract: (wsId: string, payload: Partial<Contract>) =>
    request<Contract>(`/api/v1/workspaces/${wsId}/contracts`, { method: 'POST', body: JSON.stringify(payload) }),
  updateContract: (wsId: string, contractId: string, payload: Partial<Contract>) =>
    request<Contract>(`/api/v1/workspaces/${wsId}/contracts/${contractId}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteContract: (wsId: string, contractId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/contracts/${contractId}`, { method: 'DELETE' }),
  contractFromTransactions: (wsId: string, payload: { transaction_ids: string[]; name?: string }) =>
    request<{ contract: Contract; transactions_linked: number }>(`/api/v1/workspaces/${wsId}/contracts/from-transactions`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  detectContracts: (wsId: string) =>
    request<{ detected: Contract[]; newly_saved: Contract[]; price_increases: PriceIncreaseAlert[] }>(
      `/api/v1/workspaces/${wsId}/contracts/detect`,
      { method: 'POST' }
    ),

  // Analytics
  spendingSummary: (wsId: string, params?: { from?: string; to?: string; person_id?: string }) =>
    request<{ summaries: CurrencySummary[] }>(`/api/v1/workspaces/${wsId}/analytics/spending${qs(params || {})}`),
  cashflowForecast: (wsId: string, params?: { horizon_days?: number; person_id?: string }) =>
    request<{ forecasts: CurrencyForecast[] }>(`/api/v1/workspaces/${wsId}/analytics/forecast${qs(params || {})}`),
  priceIncreases: (wsId: string, personId?: string) =>
    request<{ alerts: PriceIncreaseAlert[] }>(
      `/api/v1/workspaces/${wsId}/analytics/price-increases${qs({ person_id: personId })}`
    ),
  cashflowAnalytics: (wsId: string, params?: { months?: number; person_id?: string; from?: string; to?: string }) =>
    request<{
      monthly: MonthlyCashflowBucket[];
      by_person: PersonBreakdown[];
      by_category?: MonthlyCategorySpend[];
      balance_history?: MonthlyBalance[];
    }>(
      `/api/v1/workspaces/${wsId}/analytics/cashflow${qs(params || {})}`
    ),

  // Connections & Enable Banking Wizard
  listConnections: (wsId: string) => request<{ connections: Connection[] }>(`/api/v1/workspaces/${wsId}/connections`),
  deleteConnection: (wsId: string, connId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/connections/${connId}`, { method: 'DELETE' }),
  moveConnection: (wsId: string, connId: string, targetWorkspaceId: string) =>
    request<Connection>(`/api/v1/workspaces/${wsId}/connections/${connId}/move`, {
      method: 'POST',
      body: JSON.stringify({ target_workspace_id: targetWorkspaceId }),
    }),
  triggerSync: (wsId: string, connId: string) =>
    request<SyncRun>(`/api/v1/workspaces/${wsId}/connections/${connId}/sync`, { method: 'POST' }),
  listSyncRuns: (wsId: string, connId: string) =>
    request<{ sync_runs: SyncRun[] }>(`/api/v1/workspaces/${wsId}/connections/${connId}/sync-runs`),

  generateEnableBankingKey: (wsId: string, payload?: { name?: string; app_id?: string; redirect_url?: string }) =>
    request<{ id: string; name: string; app_id: string; certificate_pem: string; callback_url: string; has_private_key: boolean }>(
      `/api/v1/workspaces/${wsId}/connections/enable-banking/generate-key`,
      { method: 'POST', body: JSON.stringify(payload || {}) }
    ),
  listEnableBankingApps: (wsId: string) =>
    request<{ apps: EnableBankingApp[]; recommended_callback: string }>(
      `/api/v1/workspaces/${wsId}/connections/enable-banking/apps`
    ),
  createEnableBankingApp: (
    wsId: string,
    payload: { name?: string; app_id?: string; private_key_pem: string; redirect_url?: string }
  ) =>
    request<EnableBankingApp>(`/api/v1/workspaces/${wsId}/connections/enable-banking/apps`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateEnableBankingApp: (wsId: string, appRef: string, payload: { name?: string; app_id?: string; redirect_url?: string }) =>
    request<EnableBankingApp>(`/api/v1/workspaces/${wsId}/connections/enable-banking/apps/${appRef}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteEnableBankingApp: (wsId: string, appRef: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/connections/enable-banking/apps/${appRef}`, { method: 'DELETE' }),
  listEnableBankingASPSPs: (wsId: string, country: string, appRef?: string) =>
    request<{ country: string; app_ref: string; aspsps: ASPSP[] }>(
      `/api/v1/workspaces/${wsId}/connections/enable-banking/aspsps${qs({ country, app_ref: appRef })}`
    ),
  authorizeEnableBanking: (
    wsId: string,
    payload: {
      name?: string;
      app_ref?: string;
      app_id?: string;
      private_key_pem?: string;
      renew_connection_id?: string;
      aspsp_name: string;
      country: string;
      psu_type?: 'personal' | 'business';
      redirect_url?: string;
    }
  ) =>
    request<{ connection_id: string; authorization_url: string; state: string }>(
      `/api/v1/workspaces/${wsId}/connections/enable-banking/authorize`,
      { method: 'POST', body: JSON.stringify(payload) }
    ),

  // Imports
  importFinanzguruXLSX: async (wsId: string, file: File, currency?: string) => {
    const buf = await file.arrayBuffer();
    return request<{ connection_id: string; accounts_imported: number; transactions_added: number; transactions_updated: number }>(
      `/api/v1/workspaces/${wsId}/imports/finanzguru-xlsx${qs({ currency })}`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' },
        body: buf,
      }
    );
  },
  importCSV: async (wsId: string, file: File, opts?: { account_name?: string; account_iban?: string; currency?: string }) => {
    const text = await file.text();
    return request<{ connection_id: string; transactions_added: number; transactions_updated: number }>(
      `/api/v1/workspaces/${wsId}/imports/csv`,
      {
        method: 'POST',
        body: JSON.stringify({
          csv: text,
          account_name: opts?.account_name || '',
          account_iban: opts?.account_iban || '',
          currency: opts?.currency || 'EUR',
        }),
      }
    );
  },
  importOpenbankPayJSON: async (
    wsId: string,
    rawJson: string,
    opts?: { account_name?: string; card_last4?: string; currency?: string }
  ) =>
    request<OpenbankPayImportResponse>(
      `/api/v1/workspaces/${wsId}/imports/openbankpay-json${qs(opts || {})}`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: rawJson,
      }
    ),
  getOpenbankPayStatus: (wsId: string) =>
    request<OpenbankPayStatusResponse>(`/api/v1/workspaces/${wsId}/connections/openbankpay/status`),
  configureOpenbankPay: (
    wsId: string,
    payload: {
      email?: string;
      passcode?: string;
      auto_sync_enabled: boolean;
      card_last4?: string;
      account_name?: string;
    }
  ) =>
    request<OpenbankPayStatusResponse>(`/api/v1/workspaces/${wsId}/connections/openbankpay/configure`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  syncOpenbankPay: (
    wsId: string,
    payload?: {
      email?: string;
      passcode?: string;
      save_credentials?: boolean;
      card_last4?: string;
      account_name?: string;
    }
  ) =>
    request<OpenbankPaySidecarSyncResponse>(`/api/v1/workspaces/${wsId}/connections/openbankpay/sync`, {
      method: 'POST',
      body: JSON.stringify(payload || {}),
    }),
  submitOpenbankPay2FA: (
    wsId: string,
    payload: { challenge_id: string; code: string; card_last4?: string; account_name?: string }
  ) =>
    request<OpenbankPaySidecarSyncResponse>(`/api/v1/workspaces/${wsId}/connections/openbankpay/2fa`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  // API / MCP Tokens (workspace-scoped & global multi-workspace)
  listTokens: (wsId: string) => request<{ tokens: APIToken[] }>(`/api/v1/workspaces/${wsId}/tokens`),
  createToken: (
    wsId: string,
    payload: {
      name: string;
      scopes: string[];
      pii_mode: 'strict' | 'balanced' | 'full';
      workspace_ids?: string[];
      all_workspaces?: boolean;
      expires_at?: string | null;
    }
  ) =>
    request<{ token: APIToken; raw_token: string }>(`/api/v1/workspaces/${wsId}/tokens`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  revokeToken: (wsId: string, tokenId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/tokens/${tokenId}`, { method: 'DELETE' }),

  // Global cross-workspace endpoints (Phase 2.5)
  listAllAccounts: () => request<{ accounts: Account[] }>('/api/v1/accounts'),
  listGlobalTokens: () => request<{ tokens: APIToken[] }>('/api/v1/tokens'),
  createGlobalToken: (payload: {
    name: string;
    workspace_id?: string;
    workspace_ids?: string[];
    all_workspaces?: boolean;
    scopes: string[];
    pii_mode: 'strict' | 'balanced' | 'full';
    expires_at?: string | null;
  }) =>
    request<{ token: APIToken; raw_token: string }>('/api/v1/tokens', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  revokeGlobalToken: (tokenId: string) =>
    request<void>(`/api/v1/tokens/${tokenId}`, { method: 'DELETE' }),

  // Paired mobile devices & security audit log (ADR-0009)
  listDevices: () => request<{ devices: Device[]; current_device_id: string }>('/api/v1/devices'),
  createDevicePairing: () => request<DevicePairingOffer>('/api/v1/devices/pairings', { method: 'POST' }),
  getDevicePairing: (pairingId: string) => request<DevicePairingStatus>(`/api/v1/devices/pairings/${pairingId}`),
  renameDevice: (deviceId: string, name: string) =>
    request<Device>(`/api/v1/devices/${deviceId}`, { method: 'PATCH', body: JSON.stringify({ name }) }),
  revokeDevice: (deviceId: string) => request<{ status: string }>(`/api/v1/devices/${deviceId}`, { method: 'DELETE' }),
  listAuditEvents: (limit = 50) => request<{ events: AuditEvent[] }>(`/api/v1/audit-events${qs({ limit })}`),

  // Notifications (Webhooks: Home Assistant, ntfy, Matrix, Custom)
  listNotificationChannels: () => request<{ channels: NotificationChannel[] }>('/api/v1/notifications/channels'),
  createNotificationChannel: (payload: {
    name: string;
    preset: NotificationPreset;
    workspace_id?: string | null;
    config: {
      url: string;
      token?: string;
      topic?: string;
      room_id?: string;
      service?: string;
      header_name?: string;
      header_value?: string;
    };
    events: string[];
    enabled?: boolean;
  }) =>
    request<NotificationChannel>('/api/v1/notifications/channels', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateNotificationChannel: (
    channelId: string,
    payload: { name?: string; enabled?: boolean; events?: string[] }
  ) =>
    request<NotificationChannel>(`/api/v1/notifications/channels/${channelId}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteNotificationChannel: (channelId: string) =>
    request<void>(`/api/v1/notifications/channels/${channelId}`, { method: 'DELETE' }),
  testNotificationChannel: (channelId: string) =>
    request<{ status: string }>(`/api/v1/notifications/channels/${channelId}/test`, { method: 'POST' }),
  listNotificationDeliveries: (channelId: string) =>
    request<{ deliveries: NotificationDelivery[] }>(`/api/v1/notifications/channels/${channelId}/deliveries`),

  // Budgets
  listBudgets: (wsId: string, personId?: string) =>
    request<{ budgets: Budget[] }>(`/api/v1/workspaces/${wsId}/budgets${qs({ person_id: personId })}`),
  budgetStatus: (wsId: string, params?: { person_id?: string; month?: string }) =>
    request<{ statuses: BudgetStatus[] }>(`/api/v1/workspaces/${wsId}/budgets/status${qs(params || {})}`),
  createBudget: (
    wsId: string,
    payload: {
      category_id: string;
      person_id?: string | null;
      period: 'monthly' | 'yearly';
      limit_minor: number;
      currency: string;
      alert_threshold_pct?: number;
    }
  ) =>
    request<Budget>(`/api/v1/workspaces/${wsId}/budgets`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteBudget: (wsId: string, budgetId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/budgets/${budgetId}`, { method: 'DELETE' }),

  // Portfolio / Depot & Net Worth
  listHoldings: (wsId: string, personId?: string) =>
    request<{ holdings: HoldingDetail[] }>(`/api/v1/workspaces/${wsId}/holdings${qs({ person_id: personId })}`),
  createHolding: (
    wsId: string,
    payload: {
      isin: string;
      ticker?: string;
      security_name: string;
      asset_class: string;
      last_price_minor?: number;
      person_id?: string | null;
      quantity_micros: number;
      avg_cost_minor: number;
      market_value_minor?: number;
      currency: string;
    }
  ) =>
    request<HoldingDetail>(`/api/v1/workspaces/${wsId}/holdings`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateHolding: (
    wsId: string,
    holdingId: string,
    payload: {
      security_id: string;
      person_id?: string | null;
      account_id?: string | null;
      quantity_micros: number;
      avg_cost_minor: number;
      market_value_minor: number;
      currency: string;
    }
  ) =>
    request<HoldingDetail>(`/api/v1/workspaces/${wsId}/holdings/${holdingId}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteHolding: (wsId: string, holdingId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/holdings/${holdingId}`, { method: 'DELETE' }),
  importPortfolioCSV: async (wsId: string, file: File, currency?: string) => {
    const text = await file.text();
    return request<{ positions_imported: number }>(`/api/v1/workspaces/${wsId}/imports/portfolio-csv`, {
      method: 'POST',
      body: JSON.stringify({ csv: text, currency: currency || 'EUR' }),
    });
  },
  netWorth: (wsId: string, personId?: string, targetCurrency?: string) =>
    request<{ net_worth: CurrencyNetWorth[]; consolidated?: ConsolidatedNetWorth }>(
      `/api/v1/workspaces/${wsId}/analytics/net-worth${qs({
        person_id: personId,
        target_currency: targetCurrency,
      })}`
    ),

  // FinTS 3.0 Read-Only
  listFinTSBanks: (q?: string) =>
    request<{ banks: FinTSBankEndpoint[] }>(`/api/v1/connectors/fints/banks${qs({ q })}`),
  createFinTSConnection: (
    wsId: string,
    payload: {
      name?: string;
      blz: string;
      fints_url: string;
      user_id: string;
      customer_id?: string;
      account_iban?: string;
      account_name?: string;
    }
  ) =>
    request<Connection>(`/api/v1/workspaces/${wsId}/connections/fints`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  syncFinTS: (wsId: string, connId: string, pin: string) =>
    request<FinTSSyncResponse>(`/api/v1/workspaces/${wsId}/connections/fints/${connId}/sync`, {
      method: 'POST',
      body: JSON.stringify({ pin }),
    }),
  submitFinTSTAN: (
    wsId: string,
    connId: string,
    payload: { pin: string; dialog_id: string; order_ref: string; tan: string }
  ) =>
    request<FinTSSyncResponse>(`/api/v1/workspaces/${wsId}/connections/fints/${connId}/tan-submit`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  // AI Batch Suggestions
  suggestCategoriesBatch: (wsId: string, limit = 20) =>
    request<{ suggestions: BatchCategorySuggestion[] }>(`/api/v1/workspaces/${wsId}/transactions/suggest-categories`, {
      method: 'POST',
      body: JSON.stringify({ limit }),
    }),

  // Zero Lock-In Data Exports & Restore
  exportTransactionsCSVUrl: (wsId: string, delimiter: 'comma' | 'semicolon' = 'comma') =>
    `/api/v1/workspaces/${wsId}/export/transactions.csv${qs({ delimiter })}`,
  exportWorkspaceBackupUrl: (wsId: string) =>
    `/api/v1/workspaces/${wsId}/export/backup.json`,
  importWorkspaceBackup: async (wsId: string, file: File, dryRun = false) => {
    const text = await file.text();
    return request<RestoreResult>(
      `/api/v1/workspaces/${wsId}/import/backup.json${qs({ dry_run: dryRun || undefined })}`,
      { method: 'POST', body: text }
    );
  },

  // Proactive Financial Digest
  triggerWorkspaceDigest: (wsId: string, period: 'weekly' | 'monthly', send: boolean) =>
    request<{ digest: FinancialDigest; sent: number; simulated?: boolean }>(
      `/api/v1/workspaces/${wsId}/notifications/digest`,
      { method: 'POST', body: JSON.stringify({ period, send }) }
    ),

  // ECB FX Rates
  listFXRates: () => request<{ rates: FXRate[] }>('/api/v1/fx/rates'),
  refreshFXRates: () =>
    request<{ rates: FXRate[]; updated: number; simulated?: boolean }>('/api/v1/fx/refresh', {
      method: 'POST',
    }),
};
