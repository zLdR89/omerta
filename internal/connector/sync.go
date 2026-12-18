package connector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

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
		if ctx.Err() != nil {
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
		conn.Status = "error"
		_ = s.store.UpdateConnection(ctx, conn)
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

// IngestResult persists accounts and deduplicated transactions from either live sync or file import.
func (s *SyncService) IngestResult(ctx context.Context, workspaceID, connectionID string, res *SyncResult) (added int, updated int, err error) {
	if res == nil {
		return 0, 0, nil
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
		cur := snap.Currency
		if cur == "" {
			cur = "EUR"
		}
		acct := &domain.Account{
			WorkspaceID:      workspaceID,
			ConnectionID:     connectionID,
			ExternalID:       snap.ExternalID,
			Name:             snap.Name,
			IBANMasked:       ibanMasked,
			IBANHash:         ibanHash,
			AccountType:      snap.AccountType,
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
			DedupHash:              ComputeDedupHash(accountID, tSnap),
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

	// Best-effort internal transfer pairing across each touched workspace.
	for wsID := range touchedWorkspaces {
		_ = s.markInternalTransfers(ctx, wsID)
	}

	return added, updated, nil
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

// StartScheduler runs periodic syncs for all active connections until ctx is cancelled.
func (s *SyncService) StartScheduler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	ticker := time.NewTicker(interval)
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
			for _, conn := range conns {
				if ctx.Err() != nil {
					return
				}
				if _, ok := s.registry.Get(conn.Provider); !ok {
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
