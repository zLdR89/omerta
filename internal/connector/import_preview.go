package connector

import (
	"context"

	"github.com/zLdR89/omerta/internal/store"
)

// ImportPreview says what importing a file would do. Nothing is written.
type ImportPreview struct {
	Accounts   int `json:"accounts_imported"`
	New        int `json:"transactions_added"`
	Known      int `json:"transactions_updated"` // already there, recognised by their fingerprint
	Categories int `json:"categories_added"`     // known bookings that get a category
}

// PreviewImport compares a parsed file with what the import source connectionID already holds;
// an empty connectionID is a source that does not exist yet. New bookings that the bank
// delivered as well are still counted as new here, the import hides them as duplicates.
func (s *SyncService) PreviewImport(ctx context.Context, workspaceID, connectionID string, res *SyncResult) (ImportPreview, error) {
	if s.vault != nil {
		res = s.protectImportKeys(res)
	}
	out := ImportPreview{Accounts: len(res.Accounts)}
	accounts, known := map[string]store.ImportedAccount{}, map[string]bool{}
	if connectionID != "" {
		var err error
		if accounts, known, err = s.store.ImportedBookings(ctx, connectionID); err != nil {
			return out, err
		}
	}
	occurrences := map[string]int{}
	categories := map[string]bool{}
	for _, t := range res.Transactions {
		acct, ok := accounts[t.AccountExternalID]
		if !ok {
			out.New++
			continue
		}
		if t.Currency == "" {
			t.Currency = "EUR"
		}
		open, ok := known[occurrenceHash(occurrences, ComputeDedupHash(acct.ID, t), t.ExternalID)]
		if !ok {
			out.New++
			continue
		}
		out.Known++
		if !open || t.CategoryName == "" {
			continue
		}
		key := acct.WorkspaceID + "/" + t.CategoryName
		exists, seen := categories[key]
		if !seen {
			_, err := s.store.GetCategoryByName(ctx, acct.WorkspaceID, t.CategoryName)
			exists = err == nil
			categories[key] = exists
		}
		if exists {
			out.Categories++
		}
	}
	return out, nil
}

// ImportOwner returns the first of the connections that already holds an account of the file,
// or "". Importing the file elsewhere would create all its bookings a second time.
func (s *SyncService) ImportOwner(ctx context.Context, res *SyncResult, connectionIDs []string) (string, error) {
	if s.vault != nil {
		res = s.protectImportKeys(res)
	}
	for _, id := range connectionIDs {
		accounts, err := s.store.ImportedAccounts(ctx, id)
		if err != nil {
			return "", err
		}
		for _, a := range res.Accounts {
			if _, ok := accounts[a.ExternalID]; ok {
				return id, nil
			}
		}
	}
	return "", nil
}
