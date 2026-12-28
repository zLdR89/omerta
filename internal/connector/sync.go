package connector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/banks"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

// PostSyncHook is invoked after transactions are persisted (e.g. to apply categorization rules).
type PostSyncHook func(ctx context.Context, workspaceID string) error

// SyncService orchestrates connector syncs, ingestion, deduplication, audit logs, and scheduling.
type SyncService struct {
	store      *store.Store
	vault      *crypto.Vault
	registry   *Registry
	logger     *slog.Logger
	maxRetries int
	baseDelay  time.Duration
	postSync   PostSyncHook
}

// NewSyncService constructs a SyncService.
func NewSyncService(st *store.Store, vault *crypto.Vault, reg *Registry, logger *slog.Logger) *SyncService {
	if logger == nil {
		logger = slog.Default()
	}
	return &SyncService{
		store:      st,
		vault:      vault,
		registry:   reg,
		logger:     logger,
		maxRetries: 2,
		baseDelay:  200 * time.Millisecond,
	}
}

// SetPostSyncHook registers an optional hook called after successful ingestion.
func (s *SyncService) SetPostSyncHook(fn PostSyncHook) {
	s.postSync = fn
}

// ConnectionAAD produces the authenticated encryption AAD binding ciphertext to a workspace & connection.
func ConnectionAAD(workspaceID, connectionID string) string {
	return fmt.Sprintf("workspace:%s:connection:%s", workspaceID, connectionID)
}

// SyncConnection executes a read-only sync for a single connection with retry and audit logging.
func (s *SyncService) SyncConnection(ctx context.Context, workspaceID, connectionID string) (*domain.SyncRun, error) {
	conn, err := s.store.GetConnection(ctx, workspaceID, connectionID)
	if err != nil {
		return nil, err
	}

	c, ok := s.registry.Get(conn.Provider)
	if !ok {
		return nil, fmt.Errorf("no connector registered for provider %q", conn.Provider)
	}

	run := &domain.SyncRun{
		ConnectionID: conn.ID,
		StartedAt:    time.Now().UTC(),
		Status:       "running",
	}
	if err := s.store.CreateSyncRun(ctx, run); err != nil {
		return nil, fmt.Errorf("create sync run: %w", err)
	}

	var cfgJSON []byte
	if conn.EncryptedConfig != "" {
		if s.vault == nil {
			return s.failRun(ctx, run, errors.New("secret vault is not configured"))
		}
		plain, err := s.vault.DecryptString(conn.EncryptedConfig, ConnectionAAD(workspaceID, conn.ID))
		if err != nil {
			return s.failRun(ctx, run, fmt.Errorf("decrypt connection config: %w", err))
		}
		cfgJSON = []byte(plain)
	}

	var res *SyncResult
	var syncErr error
	for attempt := 0; attempt <= s.maxRetries; attempt++ {
		res, syncErr = c.Sync(ctx, cfgJSON, conn.LastSyncAt)
		if syncErr == nil {
			break
		}
		if ctx.Err() != nil ||
			errors.Is(syncErr, ErrRateLimited) ||
			errors.Is(syncErr, ErrAuthRequired) ||
			errors.Is(syncErr, ErrInvalidCredentials) {
			break
		}
		if attempt < s.maxRetries {
			delay := s.baseDelay * time.Duration(1<<attempt)
			select {
			case <-ctx.Done():
				syncErr = ctx.Err()
			case <-time.After(delay):
			}
		}
	}
	if syncErr != nil {
		// Rate limits are temporary: keep the connection active for the next budget window.
		// Auth/2FA challenges require user intervention (action_required).
		// Invalid credentials trip the hard circuit-breaker immediately (error, 0 retries).
		// Transient bank errors stay active for up to 2 consecutive failures (with backoff)
		// before marking the connection as error on the 3rd consecutive failure.
		switch {
		case errors.Is(syncErr, ErrRateLimited):
			// Keep active so the smart scheduler retries after cooldown.
		case errors.Is(syncErr, ErrAuthRequired):
			conn.Status = "action_required"
			_ = s.store.UpdateConnection(ctx, conn)
		default:
			conn.Status = "error"
			_ = s.store.UpdateConnection(ctx, conn)
		}
		return s.failRun(ctx, run, syncErr)
	}

	added, updated, err := s.IngestResult(ctx, workspaceID, conn.ID, res)
	if err != nil {
		return s.failRun(ctx, run, err)
	}

	now := time.Now().UTC()
	conn.LastSyncAt = &now
	if res.ConsentExpiresAt != nil {
		conn.ConsentExpiresAt = res.ConsentExpiresAt
		if res.ConsentExpiresAt.Before(now) {
			conn.Status = "expired"
		} else {
			conn.Status = "active"
		}
	} else {
		conn.Status = "active"
	}
	if len(res.UpdatedConfigJSON) > 0 && s.vault != nil {
		enc, err := s.vault.EncryptString(string(res.UpdatedConfigJSON), ConnectionAAD(workspaceID, conn.ID))
		if err == nil {
			conn.EncryptedConfig = enc
		}
	}
	_ = s.store.UpdateConnection(ctx, conn)

	run.Status = "success"
	run.TransactionsAdded = added
	run.TransactionsUpdated = updated
	finished := time.Now().UTC()
	run.FinishedAt = &finished
	if err := s.store.FinishSyncRun(ctx, run); err != nil {
		return run, err
	}

	if s.postSync != nil {
		seenWS := map[string]struct{}{workspaceID: {}}
		if acctWSList, err := s.store.ListWorkspaceIDsForConnection(ctx, conn.ID); err == nil {
			for _, wsID := range acctWSList {
				seenWS[wsID] = struct{}{}
			}
		}
		for wsID := range seenWS {
			if err := s.postSync(ctx, wsID); err != nil {
				s.logger.Warn("post-sync hook failed", "workspace_id", wsID, "error", err)
			}
		}
	}

	return run, nil
}

// ImportAccountKeyPrefix marks import account keys that are keyed hashes of the label.
const ImportAccountKeyPrefix = "imp:"

// ImportAccountKey turns an import's account label key (often a full IBAN, card number or
// e-mail address) into a keyed hash, so the raw identifier is never stored. The same label
// always gives the same key, so a later import finds its account again.
func ImportAccountKey(v *crypto.Vault, labelKey string) string {
	if strings.HasPrefix(labelKey, ImportAccountKeyPrefix) {
		return labelKey
	}
	return ImportAccountKeyPrefix + v.HashIdentifier("import-account", labelKey)
}

// protectImportKeys returns a copy of res whose account keys are ImportAccountKeys.
func (s *SyncService) protectImportKeys(res *SyncResult) *SyncResult {
	out := *res
	out.Accounts = make([]AccountSnapshot, len(res.Accounts))
	for i, a := range res.Accounts {
		a.ExternalID = ImportAccountKey(s.vault, a.ExternalID)
		out.Accounts[i] = a
	}
	out.Transactions = make([]TransactionSnapshot, len(res.Transactions))
	for i, t := range res.Transactions {
		t.AccountExternalID = ImportAccountKey(s.vault, t.AccountExternalID)
		out.Transactions[i] = t
	}
	return &out
}

// IngestResult persists accounts and deduplicated transactions from either live sync or file import.
func (s *SyncService) IngestResult(ctx context.Context, workspaceID, connectionID string, res *SyncResult) (added int, updated int, err error) {
	if res == nil {
		return 0, 0, nil
	}

	// Live connections are named after their bank; imports have no bank of their own.
	liveBank := ""
	isImport := false
	if conn, err := s.store.GetConnection(ctx, workspaceID, connectionID); err == nil {
		isImport = IsImportProvider(conn.Provider)
		if !isImport {
			liveBank = strings.TrimSpace(conn.Name)
		}
	}
	// A live connection is one source; every import run is a source of its own, so a later
	// export that repeats bookings with other text is recognised as duplicate (store/duplicates.go).
	batchID := connectionID
	if isImport {
		batchID = "import:" + uuid.NewString()
	}
	if isImport && s.vault != nil {
		res = s.protectImportKeys(res)
	}
	currentExt := make(map[string]bool, len(res.Accounts))
	for _, snap := range res.Accounts {
		currentExt[snap.ExternalID] = true
	}

	extToAccountID := make(map[string]string, len(res.Accounts))
	extToWorkspaceID := make(map[string]string, len(res.Accounts))
	touchedWorkspaces := make(map[string]struct{})
	for _, snap := range res.Accounts {
		ibanMasked := crypto.MaskIBAN(snap.IBAN)
		ibanHash := ""
		if s.vault != nil && snap.IBAN != "" {
			ibanHash = s.vault.HashIBAN(snap.IBAN)
		}
		identityHash := ""
		if s.vault != nil && strings.TrimSpace(snap.Identity) != "" {
			kind, val := splitIdentityKey(snap.Identity)
			identityHash = s.vault.HashIdentity(kind, val)
		}
		cur := snap.Currency
		if cur == "" {
			cur = "EUR"
		}
		bankName := strings.TrimSpace(snap.BankName)
		if bankName == "" {
			bankName = banks.NameForIBAN(snap.IBAN)
		}
		if bankName == "" {
			bankName = banks.NameForLabel(snap.Name)
		}
		if bankName == "" {
			bankName = liveBank
		}
		if strings.HasPrefix(snap.ExternalID, "openbankpay:card:") {
			_ = s.store.AdoptAccountExternalID(ctx, connectionID, "openbankpay:amazon-visa", snap.ExternalID)
		}
		if err := s.store.AdoptAccountByIBAN(ctx, connectionID, snap.ExternalID, ibanHash, cur, currentExt); err != nil {
			return added, updated, fmt.Errorf("match account %s: %w", snap.ExternalID, err)
		}
		if ibanHash == "" && identityHash != "" {
			if err := s.store.AdoptAccountByIdentity(ctx, connectionID, snap.ExternalID, identityHash, cur, currentExt); err != nil {
				return added, updated, fmt.Errorf("match account identity %s: %w", snap.ExternalID, err)
			}
		}
		accountType := banks.ClassifyAccount(banks.AccountFacts{
			ReportedType:   snap.AccountType,
			BankName:       bankName,
			Product:        snap.Product,
			Name:           snap.Name,
			HasIBAN:        ibanHash != "",
			CurrencyPocket: isCurrencyPocket(res.Accounts, snap),
		})
		acct := &domain.Account{
			BankName:         bankName,
			Product:          strings.TrimSpace(snap.Product),
			WorkspaceID:      workspaceID,
			ConnectionID:     connectionID,
			ExternalID:       snap.ExternalID,
			Name:             snap.Name,
			IBANMasked:       ibanMasked,
			IBANHash:         ibanHash,
			IdentityHash:     identityHash,
			AccountType:      accountType,
			Currency:         cur,
			BalanceMinor:     snap.BalanceMinor,
			BalanceUpdatedAt: snap.BalanceUpdatedAt,
		}
		if err := s.store.UpsertAccount(ctx, acct); err != nil {
			return added, updated, fmt.Errorf("upsert account %s: %w", snap.ExternalID, err)
		}
		extToAccountID[snap.ExternalID] = acct.ID
		extToWorkspaceID[snap.ExternalID] = acct.WorkspaceID
		touchedWorkspaces[acct.WorkspaceID] = struct{}{}
	}
	if res.BankLogoURL != "" && liveBank != "" {
		s.storeBankLogo(ctx, liveBank, res.BankLogoURL)
	}
	// Imports that share an IBAN with a live account inherit its bank name.
	if _, err := s.store.BackfillBankNames(ctx); err != nil {
		return added, updated, fmt.Errorf("derive bank names: %w", err)
	}
	if len(res.KnownBankLogos) > 0 {
		s.storeKnownBankLogos(ctx, res.KnownBankLogos)
	}

	occurrences := map[string]int{}
	categoryIDs := map[string]*string{} // workspace + name
	for _, tSnap := range res.Transactions {
		accountID, ok := extToAccountID[tSnap.AccountExternalID]
		if !ok {
			return added, updated, fmt.Errorf("transaction references unknown account external_id %q", tSnap.AccountExternalID)
		}
		acctWS := extToWorkspaceID[tSnap.AccountExternalID]
		if acctWS == "" {
			acctWS = workspaceID
		}
		cur := tSnap.Currency
		if cur == "" {
			cur = "EUR"
		}
		rawEnc := ""
		if tSnap.RawPayload != "" && s.vault != nil {
			enc, encErr := s.vault.EncryptString(tSnap.RawPayload, fmt.Sprintf("workspace:%s:account:%s", acctWS, accountID))
			if encErr == nil {
				rawEnc = enc
			}
		}
		txItem := &domain.Transaction{
			WorkspaceID:            acctWS,
			AccountID:              accountID,
			ExternalID:             tSnap.ExternalID,
			DedupHash:              occurrenceHash(occurrences, ComputeDedupHash(accountID, tSnap), tSnap.ExternalID),
			BatchID:                batchID,
			BookingDate:            tSnap.BookingDate.UTC(),
			ValueDate:              tSnap.ValueDate,
			AmountMinor:            tSnap.AmountMinor,
			Currency:               cur,
			CounterpartyName:       tSnap.CounterpartyName,
			CounterpartyIBANMasked: crypto.MaskIBAN(tSnap.CounterpartyIBAN),
			RemittanceInfo:         tSnap.RemittanceInfo,
			Status:                 tSnap.Status,
			RawPayloadEncrypted:    rawEnc,
		}
		if tSnap.CategoryName != "" {
			key := acctWS + "/" + tSnap.CategoryName
			id, known := categoryIDs[key]
			if !known {
				if c, err := s.store.GetCategoryByName(ctx, acctWS, tSnap.CategoryName); err == nil {
					id = &c.ID
				}
				categoryIDs[key] = id
			}
			txItem.CategoryID = id
		}
		created, err := s.store.UpsertTransaction(ctx, txItem)
		if err != nil {
			return added, updated, fmt.Errorf("upsert transaction: %w", err)
		}
		if created {
			added++
		} else {
			updated++
		}
	}

	// Link accounts that are the same real account and hide bookings two sources hold,
	// before internal transfers are paired on what stays visible.
	for wsID := range touchedWorkspaces {
		if err := s.store.RefreshLinks(ctx, wsID); err != nil {
			return added, updated, fmt.Errorf("link accounts: %w", err)
		}
		if err := s.store.InheritDuplicateCategories(ctx, wsID); err != nil {
			return added, updated, fmt.Errorf("inherit categories: %w", err)
		}
	}
	// Best-effort internal transfer pairing across each touched workspace.
	for wsID := range touchedWorkspaces {
		_ = s.markInternalTransfers(ctx, wsID)
	}

	return added, updated, nil
}

// occurrenceHash keeps equal bookings of one delivery apart: without a bank reference, two
// identical coffees on one day hash alike, so the second and later get a counter. The first
// keeps the plain hash, which keeps earlier imports matching.
func occurrenceHash(seen map[string]int, hash, externalID string) string {
	if strings.TrimSpace(externalID) != "" {
		return hash
	}
	n := seen[hash]
	seen[hash] = n + 1
	if n == 0 {
		return hash
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s#%d", hash, n)))
	return hex.EncodeToString(sum[:])
}

// markInternalTransfers detects matching equal-and-opposite transactions across different
// accounts in the same workspace within +/- 3 days and flags them as internal transfers.
func (s *SyncService) markInternalTransfers(ctx context.Context, workspaceID string) error {
	txs, err := s.store.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID: workspaceID,
		Limit:       1000,
	})
	if err != nil {
		return err
	}
	paired := make(map[string]bool)
	for i := 0; i < len(txs); i++ {
		a := txs[i]
		if a.IsInternalTransfer || paired[a.ID] || a.AmountMinor == 0 {
			continue
		}
		for j := i + 1; j < len(txs); j++ {
			b := txs[j]
			if b.IsInternalTransfer || paired[b.ID] {
				continue
			}
			if a.AccountID == b.AccountID || a.Currency != b.Currency {
				continue
			}
			if a.AmountMinor != -b.AmountMinor {
				continue
			}
			diff := a.BookingDate.Sub(b.BookingDate)
			if diff < 0 {
				diff = -diff
			}
			if diff <= 3*24*time.Hour {
				flag := true
				_ = s.store.UpdateTransactionClassification(ctx, workspaceID, a.ID, nil, nil, nil, &flag)
				_ = s.store.UpdateTransactionClassification(ctx, workspaceID, b.ID, nil, nil, nil, &flag)
				paired[a.ID] = true
				paired[b.ID] = true
				break
			}
		}
	}
	return nil
}

// ShouldAutoSync evaluates PSD2 daily budgets, minimum cooldowns, deterministic jitter,
// and anti-lockout error backoff before the background scheduler triggers a sync.
func ShouldAutoSync(conn domain.Connection, recentRuns []domain.SyncRun, baseInterval time.Duration, now time.Time) (bool, string) {
	nowUTC := now.UTC()
	if conn.Status != "active" && conn.Status != "error" {
		return false, "connection_not_active"
	}
	if conn.Provider == "openbankpay" && conn.Status != "active" {
		return false, "portal_error_paused"
	}
	if conn.ConsentExpiresAt != nil && conn.ConsentExpiresAt.UTC().Before(nowUTC) {
		return false, "consent_expired"
	}

	// Per-provider safe defaults:
	// - PSD2 (enable_banking): max 3 automated syncs/24h (leaves >=1 slot for manual sync
	//   under the EU PSD2 RTS 4x/24h cap), min 6h cooldown.
	// - Portal sync (openbankpay): max 2 automated syncs/24h, min 12h cooldown, and
	//   hard stop on any prior failed run so wrong credentials/WAF are never hammered.
	maxRuns24h := 3
	minCooldown := 6 * time.Hour
	if baseInterval > minCooldown {
		minCooldown = baseInterval
	}
	if conn.Provider == "openbankpay" {
		if strings.TrimSpace(conn.EncryptedConfig) == "" {
			return false, "no_portal_credentials"
		}
		maxRuns24h = 2
		minCooldown = 12 * time.Hour
		if baseInterval > minCooldown {
			minCooldown = baseInterval
		}
	}

	// Deterministic 0..15m jitter per connection + day so automated traffic spreads naturally.
	jitter := connectionJitter(conn.ID, nowUTC)

	cutoff24h := nowUTC.Add(-24 * time.Hour)
	runs24h := 0
	consecErrors := 0
	countingErrors := true
	var lastAttempt *time.Time
	lastWasRateLimited := false

	for _, r := range recentRuns {
		t := r.StartedAt.UTC()
		if lastAttempt == nil || t.After(*lastAttempt) {
			cp := t
			lastAttempt = &cp
		}
		if !t.Before(cutoff24h) {
			runs24h++
		}
		if countingErrors {
			if r.Status == "error" || r.Status == "failed" {
				if consecErrors == 0 {
					lowerMsg := strings.ToLower(r.ErrorMessage)
					if strings.Contains(lowerMsg, "access limit") || strings.Contains(lowerMsg, "429") || strings.Contains(lowerMsg, "rate") {
						lastWasRateLimited = true
					}
				}
				consecErrors++
			} else if r.Status == "success" {
				countingErrors = false
			}
		}
	}

	if runs24h >= maxRuns24h {
		return false, "daily_budget_reached"
	}

	// Hard anti-lockout circuit-breaker for portal syncs: never auto-retry after any error.
	if conn.Provider == "openbankpay" && consecErrors > 0 {
		return false, "portal_error_paused"
	}

	// Exponential backoff for transient bank errors / PSD2 rate limits.
	if consecErrors >= 3 {
		return false, "consecutive_errors_paused"
	}
	if consecErrors > 0 && lastAttempt != nil {
		backoff := 2 * time.Hour
		if consecErrors >= 2 || lastWasRateLimited {
			backoff = 6 * time.Hour
		}
		if nowUTC.Sub(*lastAttempt) < backoff+jitter {
			return false, "error_backoff"
		}
	}

	// Respect cooldown since last successful sync (or last attempt) even across server restarts.
	var lastRef *time.Time
	if conn.LastSyncAt != nil {
		t := conn.LastSyncAt.UTC()
		lastRef = &t
	}
	if lastAttempt != nil && (lastRef == nil || lastAttempt.After(*lastRef)) {
		lastRef = lastAttempt
	}
	if lastRef != nil && nowUTC.Sub(*lastRef) < minCooldown+jitter {
		return false, "cooldown"
	}

	return true, "due"
}

// manualRunsPer24h is the most syncs of a connection per 24 hours once a manual one is
// asked for: the PSD2 cap of 4 per consent, shared by the scheduler and all members.
const manualRunsPer24h = 4

// ManualSyncAllowed reports whether someone may start a sync now, and if not, when the next
// slot of the daily budget opens. FinTS is not covered: each run needs the user's PIN and
// the bank does not count it as unattended access.
func ManualSyncAllowed(recentRuns []domain.SyncRun, now time.Time) (bool, time.Time) {
	cutoff := now.UTC().Add(-24 * time.Hour)
	var started []time.Time
	for _, r := range recentRuns {
		if t := r.StartedAt.UTC(); t.After(cutoff) {
			started = append(started, t)
		}
	}
	if len(started) < manualRunsPer24h {
		return true, time.Time{}
	}
	slices.SortFunc(started, func(a, b time.Time) int { return b.Compare(a) })
	return false, started[manualRunsPer24h-1].Add(24 * time.Hour)
}

func connectionJitter(connID string, now time.Time) time.Duration {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%04d-%02d-%02d", connID, now.Year(), now.Month(), now.Day())))
	mins := int(sum[0]) % 16 // 0..15 minutes
	return time.Duration(mins) * time.Minute
}

// StartScheduler evaluates active connections periodically and executes read-only syncs
// strictly within per-provider daily budgets, cooldowns, and anti-lockout backoff rules.
func (s *SyncService) StartScheduler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 8 * time.Hour
	}
	// Check every 30 minutes (lightweight local DB inspection) so cooldowns and 24h budgets
	// stay accurate across restarts without polling banks more frequently than allowed.
	checkEvery := 30 * time.Minute
	if interval < checkEvery {
		checkEvery = interval
	}
	ticker := time.NewTicker(checkEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			conns, err := s.store.ListActiveConnections(ctx)
			if err != nil {
				s.logger.Error("scheduler failed listing active connections", "error", err)
				continue
			}
			now := time.Now().UTC()
			for _, conn := range conns {
				if ctx.Err() != nil {
					return
				}
				if _, ok := s.registry.Get(conn.Provider); !ok {
					continue
				}
				recentRuns, err := s.store.ListSyncRuns(ctx, conn.ID, 20)
				if err != nil {
					s.logger.Warn("scheduler failed listing sync runs", "connection_id", conn.ID, "error", err)
					continue
				}
				ok, reason := ShouldAutoSync(conn, recentRuns, interval, now)
				if !ok {
					s.logger.Debug("scheduler skipped connection", "connection_id", conn.ID, "provider", conn.Provider, "reason", reason)
					continue
				}
				run, err := s.SyncConnection(ctx, conn.WorkspaceID, conn.ID)
				if err != nil {
					s.logger.Warn("scheduled sync failed", "connection_id", conn.ID, "provider", conn.Provider, "error", err)
					continue
				}
				s.logger.Info("scheduled sync completed",
					"connection_id", conn.ID,
					"added", run.TransactionsAdded,
					"updated", run.TransactionsUpdated,
				)
			}
		}
	}
}

func (s *SyncService) failRun(ctx context.Context, run *domain.SyncRun, err error) (*domain.SyncRun, error) {
	run.Status = "error"
	run.ErrorMessage = err.Error()
	finished := time.Now().UTC()
	run.FinishedAt = &finished
	_ = s.store.FinishSyncRun(ctx, run)
	return run, err
}

// IsImportProvider reports whether a connection provider is a file import rather than a
// live bank connection.
func IsImportProvider(provider string) bool {
	switch provider {
	case "manual_import", "finanzguru_xlsx", "csv_import":
		return true
	}
	return false
}

// logoHTTPClient downloads bank logos; logos are small and optional.
var logoHTTPClient = &http.Client{Timeout: 10 * time.Second}

// storeKnownBankLogos stores logos from the provider's bank list for banks that accounts
// name (imports included) but that have no logo yet. Names match by LogoKey, so "Trade
// Republic" finds "Trade Republic Bank".
func (s *SyncService) storeKnownBankLogos(ctx context.Context, known map[string]string) {
	names, err := s.store.BankNamesWithoutLogo(ctx)
	if err != nil || len(names) == 0 {
		return
	}
	byKey := make(map[string]string, len(known))
	for name, u := range known {
		if k := banks.LogoKey(name); k != "" && u != "" {
			if _, dup := byKey[k]; !dup {
				byKey[k] = u
			}
		}
	}
	for _, name := range names {
		if u, ok := byKey[banks.LogoKey(name)]; ok {
			s.storeBankLogo(ctx, name, u)
		}
	}
}

// storeBankLogo downloads and keeps the bank's logo once; failures only mean no logo.
func (s *SyncService) storeBankLogo(ctx context.Context, bankName, logoURL string) {
	key := banks.LogoKey(bankName)
	if key == "" {
		return
	}
	if has, err := s.store.HasBankLogo(ctx, key); err != nil || has {
		return
	}
	ct, data, err := banks.FetchLogo(ctx, logoHTTPClient, logoURL)
	if err != nil {
		s.logger.Info("bank logo not stored", "bank", bankName, "error", err.Error())
		return
	}
	if err := s.store.PutBankLogo(ctx, key, ct, data, logoURL); err != nil {
		s.logger.Warn("store bank logo failed", "bank", bankName, "error", err.Error())
	}
}

// isCurrencyPocket reports whether another account of the same sync has the same IBAN in
// another currency.
func isCurrencyPocket(all []AccountSnapshot, a AccountSnapshot) bool {
	if strings.TrimSpace(a.IBAN) == "" {
		return false
	}
	for _, o := range all {
		if o.IBAN == a.IBAN && !strings.EqualFold(o.Currency, a.Currency) {
			return true
		}
	}
	return false
}

func splitIdentityKey(raw string) (kind, value string) {
	raw = strings.TrimSpace(raw)
	if idx := strings.IndexByte(raw, ':'); idx > 0 {
		return raw[:idx], raw[idx+1:]
	}
	return "other", raw
}
