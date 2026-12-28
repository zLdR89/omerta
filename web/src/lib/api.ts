// Typed REST API client for Omerta backend.
// Always uses HttpOnly session cookies (credentials: 'include').

export type WorkspaceKind = 'personal' | 'business' | 'household';

export interface AuthStatus {
  initialized: boolean;
  registration_enabled: boolean;
  registration_mode?: 'invite' | 'open';
  /** Sign-in with an identity provider, if the operator set one up. */
  oidc?: { name: string; login_url: string };
  /** The server can send mail: "forgot password" and the invite's email field. */
  mail_available?: boolean;
  /** The server also serves the app for the browser at /m/. */
  mobile_web?: boolean;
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
  display_name?: string;
  workspace_id?: string;
  scopes?: string[];
  pii_mode?: string;
}

export interface Workspace {
  id: string;
  name: string;
  kind: WorkspaceKind;
  default_currency: string;
  /** How the workspace uses AI, if the server has a provider. */
  ai_categories?: AISwitch;
  ai_questions?: AISwitch;
  created_at: string;
  /** The caller's role (listings only). */
  role?: WorkspaceRole;
  /** The person the caller is in this workspace. */
  person_id?: string;
  /** Set by the client on entries that are only accounts someone else shares. */
  share?: SharedEntry;
}

export type AISwitch = 'off' | 'click' | 'auto';

export interface AskSent {
  system: string;
  message: string;
  question: string;
}

export interface AskLine {
  label?: string;
  currency: string;
  amount_minor: number;
  count: number;
}

export interface AskAnswer {
  query: { kind: string; period: string; category: string; merchant: string; group_by: string };
  totals: AskLine[];
  groups?: AskLine[];
  bookings?: { id: string; date: string; name: string; amount_minor: number; currency: string }[];
  booking_count: number;
}

export type WorkspaceRole = 'owner' | 'editor' | 'viewer';
export type ShareAccess = 'view' | 'edit';

/** Accounts another workspace shares with the caller; `id` is that workspace's id. */
export interface SharedEntry {
  id: string;
  shared_by: string;
  access: ShareAccess;
  default_currency: string;
  account_ids: string[];
  edit_account_ids: string[];
}

export interface Member {
  user_id: string;
  name: string;
  email?: string;
  role: WorkspaceRole;
  person_id?: string;
  joined_at: string;
}

export interface Share {
  id: string;
  name: string;
  email: string;
  access: ShareAccess;
  accounts: { account_id: string; access: ShareAccess }[];
  created_at: string;
}

export interface Invite {
  id: string;
  kind: 'workspace' | 'share' | 'server' | 'password_reset';
  role?: WorkspaceRole;
  person_id?: string;
  access?: ShareAccess;
  account_ids?: string[];
  created_at: string;
  expires_at: string;
}

export interface InviteOffer {
  invite: Invite;
  secret: string;
  path: string;
  mail_sent: boolean;
}

export interface InviteInfo {
  kind: Invite['kind'];
  workspace_name?: string;
  invited_by: string;
  role?: WorkspaceRole;
  access?: ShareAccess;
  account_count?: number;
  expires_at: string;
}

export interface AdminUser {
  id: string;
  email: string;
  role: 'admin' | 'user';
  display_name: string;
  disabled_at?: string;
  created_at: string;
  workspace_count: number;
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
  /** Company a card is co-branded with; the card is titled with its product, not the bank. */
  brand?: string;
  /** Server path of the card brand's or bank's logo, if Omerta has one. */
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
  /** Readable form of counterparty_name; missing when it would be the same. */
  merchant_name?: string;
  counterparty_iban_masked?: string;
  /** API path of the recognised merchant's logo (".svg" = brand mark). */
  merchant_logo?: string;
  remittance_info?: string;
  /** The users' own note. */
  note?: string;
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
  /** Who did it (workspace listing only). */
  actor_name?: string;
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

/** A workspace or a share as part of a combined view; `id` is the workspace id. */
export interface ViewSource {
  id: string;
  kind: 'workspace' | 'share';
  name?: string;
  workspace_kind?: string;
  shared_by?: string;
  access: string;
  default_currency: string;
}

/** A saved selection of sources; `sources` holds only what the user may see now. */
export interface CombinedView {
  id: string;
  name: string;
  target_currency: string;
  start: boolean;
  sources: ViewSource[];
  created_at: string;
  updated_at: string;
}

export interface CombinedViewInput {
  name?: string;
  target_currency?: string;
  start?: boolean;
  source_ids: string[];
}

/** Categories of all sources with the same name, merged. */
export interface ViewCategory {
  key: string;
  name: string;
  icon?: string;
  color?: string;
}

export interface ViewAccount {
  source_id: string;
  account: Account;
}

export type TransferReason = 'confirmed' | 'iban' | 'name' | 'text';

export interface ViewTransaction {
  source_id: string;
  transaction: Transaction;
  category?: ViewCategory;
  /** Counts as a transfer in this view. */
  transfer: boolean;
  /** The matching booking in another source. */
  partner?: { source_id: string; transaction_id: string; reason: TransferReason };
}

export interface ViewTransfer {
  from: ViewTransaction;
  to: ViewTransaction;
  reason?: TransferReason;
}

export interface ViewTransferList {
  matched: ViewTransfer[];
  suggestions: ViewTransfer[];
  rejected: ViewTransfer[];
}

export interface ViewContractList {
  contracts: Array<{ source_id: string; contract: Contract; category?: ViewCategory; monthly_minor: number; transfer: boolean }>;
  target_currency: string;
  missing_currencies: string[];
  monthly_expenses_minor: number;
  monthly_income_minor: number;
}

export interface ViewSummary {
  view: CombinedView;
  net_worth: ConsolidatedNetWorth;
  by_source: Array<{ source_id: string; cash_minor: number; portfolio_minor: number; total_minor: number; accounts_count: number }>;
  monthly: MonthlyCashflowBucket[];
  by_category: MonthlyCategorySpend[];
  balance_history: MonthlyBalance[];
  transfers: { matched: number; suggested: number };
  missing_currencies: string[];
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

export type AIProvider = 'openai_compatible' | 'openai' | 'anthropic' | 'gemini';

export interface AISettingsPayload {
  provider: AIProvider;
  base_url: string;
  model: string;
  /** Omitted: keep the stored key. Empty: remove it. */
  api_key?: string;
  pii_mode: 'disabled' | 'strict' | 'balanced' | 'full';
  category_prompt: string;
  /** The admin was warned that the address may be outside the own network. */
  outside_confirmed?: boolean;
}

export interface AISettings extends Omit<AISettingsPayload, 'api_key'> {
  source: 'none' | 'environment' | 'settings';
  has_api_key: boolean;
  default_category_prompt: string;
}

export interface OpenMerchant {
  key: string;
  name: string;
  money_in: boolean;
  bookings: number;
  transaction_id: string;
  ai_withheld: boolean;
  /** From an automatic run; counts only after a person confirmed it. */
  suggested_category_id?: string;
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

/** What moving accounts to another workspace changes; the preview has the same numbers. */
export interface MoveResult {
  dry_run: boolean;
  accounts: number;
  transactions: number;
  categorized: number;
  categories_matched: string[];
  categories_created: string[];
  contracts_cleared: number;
  persons_cleared: number;
  account_persons_cleared: number;
  transfers_reopened: number;
  shares_ended: number;
  links_split: number;
  connection_moved: boolean;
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

  // Own account and password reset
  updateMe: (displayName: string) =>
    request<Principal>('/api/v1/auth/me', { method: 'PATCH', body: JSON.stringify({ display_name: displayName }) }),
  changePassword: (current: string, next: string) =>
    request<{ status: string }>('/api/v1/auth/me/password', {
      method: 'POST',
      body: JSON.stringify({ current_password: current, new_password: next }),
    }),
  oidcConnection: () =>
    request<{ available: boolean; name: string; connected: boolean; has_password: boolean }>('/api/v1/auth/me/oidc'),
  connectOIDC: (password: string) =>
    request<{ url: string }>('/api/v1/auth/me/oidc', { method: 'POST', body: JSON.stringify({ password }) }),
  disconnectOIDC: () => request<{ status: string }>('/api/v1/auth/me/oidc', { method: 'DELETE' }),
  requestPasswordReset: (email: string) =>
    request<{ status: string }>('/api/v1/auth/password-reset', { method: 'POST', body: JSON.stringify({ email }) }),
  redeemPasswordReset: (secret: string, newPassword: string) =>
    request<{ status: string }>('/api/v1/auth/password-reset/redeem', {
      method: 'POST',
      body: JSON.stringify({ secret, new_password: newPassword }),
    }),

  // Invites, members and account shares
  lookupInvite: (secret: string) =>
    request<InviteInfo>('/api/v1/invites/lookup', { method: 'POST', body: JSON.stringify({ secret }) }),
  acceptInvite: (payload: { secret: string; email?: string; password?: string; display_name?: string }) =>
    request<{ kind: Invite['kind']; workspace_id: string | null; registered: boolean }>('/api/v1/invites/accept', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listMembers: (wsId: string) => request<{ members: Member[] }>(`/api/v1/workspaces/${wsId}/members`),
  updateMember: (wsId: string, userId: string, payload: { role?: WorkspaceRole; person_id?: string }) =>
    request<{ members: Member[] }>(`/api/v1/workspaces/${wsId}/members/${userId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  removeMember: (wsId: string, userId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/members/${userId}`, { method: 'DELETE' }),
  leaveWorkspace: (wsId: string) => request<void>(`/api/v1/workspaces/${wsId}/members/me`, { method: 'DELETE' }),
  listShares: (wsId: string) => request<{ shares: Share[] }>(`/api/v1/workspaces/${wsId}/shares`),
  updateShare: (wsId: string, shareId: string, payload: { access?: ShareAccess; account_ids?: string[] }) =>
    request<{ shares: Share[] }>(`/api/v1/workspaces/${wsId}/shares/${shareId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  endShare: (wsId: string, shareId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/shares/${shareId}`, { method: 'DELETE' }),
  giveUpShare: (wsId: string) => request<void>(`/api/v1/workspaces/${wsId}/shares/me`, { method: 'DELETE' }),
  listInvites: (wsId: string) => request<{ invites: Invite[] }>(`/api/v1/workspaces/${wsId}/invites`),
  createInvite: (
    wsId: string,
    payload: {
      kind: 'workspace' | 'share';
      role?: WorkspaceRole;
      person_id?: string;
      access?: ShareAccess;
      account_ids?: string[];
      email?: string;
    }
  ) => request<InviteOffer>(`/api/v1/workspaces/${wsId}/invites`, { method: 'POST', body: JSON.stringify(payload) }),
  revokeInvite: (wsId: string, inviteId: string) =>
    request<void>(`/api/v1/workspaces/${wsId}/invites/${inviteId}`, { method: 'DELETE' }),
  listWorkspaceAudit: (wsId: string) => request<{ events: AuditEvent[] }>(`/api/v1/workspaces/${wsId}/audit-events`),

  // Instance admin
  listUsers: () => request<{ users: AdminUser[] }>('/api/v1/admin/users'),
  setUserDisabled: (userId: string, disabled: boolean) =>
    request<{ users: AdminUser[] }>(`/api/v1/admin/users/${userId}`, { method: 'PATCH', body: JSON.stringify({ disabled }) }),
  deleteUser: (userId: string) => request<void>(`/api/v1/admin/users/${userId}`, { method: 'DELETE' }),
  createResetLink: (userId: string) =>
    request<InviteOffer>(`/api/v1/admin/users/${userId}/reset-link`, { method: 'POST' }),
  listServerInvites: () => request<{ invites: Invite[] }>('/api/v1/admin/invites'),
  createServerInvite: (email?: string) =>
    request<InviteOffer>('/api/v1/admin/invites', { method: 'POST', body: JSON.stringify(email ? { email } : {}) }),
  revokeServerInvite: (inviteId: string) => request<void>(`/api/v1/admin/invites/${inviteId}`, { method: 'DELETE' }),
  sendTestMail: () => request<{ status: string }>('/api/v1/admin/mail/test', { method: 'POST' }),

  getAISettings: () => request<AISettings>('/api/v1/admin/ai'),
  updateAISettings: (payload: AISettingsPayload) =>
    request<AISettings>('/api/v1/admin/ai', { method: 'PUT', body: JSON.stringify(payload) }),
  deleteAISettings: () => request<AISettings>('/api/v1/admin/ai', { method: 'DELETE' }),
  testAISettings: (payload: AISettingsPayload) =>
    request<{ category_name: string; confidence: number; duration_ms: number }>('/api/v1/admin/ai/test', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listAIModels: (payload: AISettingsPayload) =>
    request<{ models: string[] }>('/api/v1/admin/ai/models', { method: 'POST', body: JSON.stringify(payload) }),

  // Workspaces
  listWorkspaces: () => request<{ workspaces: Workspace[]; shared?: SharedEntry[] }>('/api/v1/workspaces'),
  createWorkspace: (payload: { name: string; kind: WorkspaceKind; default_currency: string }) =>
    request<Workspace>('/api/v1/workspaces', { method: 'POST', body: JSON.stringify(payload) }),
  updateWorkspace: (wsId: string, payload: { name?: string; kind?: WorkspaceKind; default_currency?: string; ai_categories?: AISwitch; ai_questions?: AISwitch }) =>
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
    request<Account & { move?: MoveResult }>(`/api/v1/workspaces/${wsId}/accounts/${accountId}/move`, {
      method: 'POST',
      body: JSON.stringify({ target_workspace_id: targetWorkspaceId }),
    }),
  previewMoveAccount: (wsId: string, accountId: string, targetWorkspaceId: string) =>
    request<MoveResult>(`/api/v1/workspaces/${wsId}/accounts/${accountId}/move/preview`, {
      method: 'POST',
      body: JSON.stringify({ target_workspace_id: targetWorkspaceId }),
    }),
  // Combined views: read only, except for the saved selection and the user's own decisions.
  listViews: () => request<{ views: CombinedView[] }>('/api/v1/views'),
  createView: (body: CombinedViewInput) => request<CombinedView>('/api/v1/views', { method: 'POST', body: JSON.stringify(body) }),
  updateView: (id: string, body: CombinedViewInput) =>
    request<CombinedView>(`/api/v1/views/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  deleteView: (id: string) => request<{ status: string }>(`/api/v1/views/${id}`, { method: 'DELETE' }),
  viewSummary: (id: string, months: number) => request<ViewSummary>(`/api/v1/views/${id}/summary${qs({ months })}`),
  viewForecast: (id: string, days: number) =>
    request<{ forecast: CurrencyForecast; missing_currencies: string[] }>(`/api/v1/views/${id}/forecast${qs({ horizon_days: days })}`),
  viewAccounts: (id: string) => request<{ accounts: ViewAccount[] }>(`/api/v1/views/${id}/accounts`),
  viewTransactions: (id: string, params: Record<string, string | number | boolean | undefined>) =>
    request<{ transactions: ViewTransaction[]; total: number }>(`/api/v1/views/${id}/transactions${qs(params)}`),
  viewContracts: (id: string) => request<ViewContractList>(`/api/v1/views/${id}/contracts`),
  viewTransfers: (id: string) => request<ViewTransferList>(`/api/v1/views/${id}/transfers`),
  decideViewTransfer: (id: string, body: { from_id: string; to_id: string; decision: 'confirmed' | 'rejected' | 'auto' }) =>
    request<{ status: string }>(`/api/v1/views/${id}/transfers`, { method: 'PUT', body: JSON.stringify(body) }),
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
      note?: string;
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
    request<Connection & { move?: MoveResult }>(`/api/v1/workspaces/${wsId}/connections/${connId}/move`, {
      method: 'POST',
      body: JSON.stringify({ target_workspace_id: targetWorkspaceId }),
    }),
  previewMoveConnection: (wsId: string, connId: string, targetWorkspaceId: string) =>
    request<MoveResult>(`/api/v1/workspaces/${wsId}/connections/${connId}/move/preview`, {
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
  importFinanzguruXLSX: async (wsId: string, file: File, currency?: string, dryRun = false) => {
    const buf = await file.arrayBuffer();
    return request<{ accounts_imported: number; transactions_added: number; transactions_updated: number; categories_added?: number }>(
      `/api/v1/workspaces/${wsId}/imports/finanzguru-xlsx${qs({ currency, dry_run: dryRun ? 'true' : undefined })}`,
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

  // Merchants without a category
  listOpenMerchants: (wsId: string) =>
    request<{ merchants: OpenMerchant[]; unnamed_bookings: number }>(`/api/v1/workspaces/${wsId}/merchants/uncategorized`),
  suggestMerchantCategories: (wsId: string, keys: string[]) =>
    request<{ suggestions: { key: string; category_id: string; category_name: string }[] }>(
      `/api/v1/workspaces/${wsId}/merchants/suggest-categories`,
      { method: 'POST', body: JSON.stringify({ keys }) }
    ),

  /** With preview nothing is sent to the AI. */
  ask: (wsId: string, question: string, preview: boolean) =>
    request<{ sent: AskSent; understood?: boolean; answer?: AskAnswer | null }>(`/api/v1/workspaces/${wsId}/ask`, {
      method: 'POST',
      body: JSON.stringify({ question, preview }),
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
