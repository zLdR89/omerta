package demo

import (
	"context"
	"fmt"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

// DemoCombinedViewID is the visitor's saved view of both workspaces and Sam's shared account.
func DemoCombinedViewID() string { return demoID("view:total") }

// seedDemoCombinedView saves a view and adds what it is about: a monthly share for the
// travel fund (recognised by Sam's name) and one payout between the workspaces that only
// has the same amount, so the view asks instead of deciding.
func seedDemoCombinedView(ctx context.Context, st *store.Store, userID, personalID, businessID string, personalCats, businessCats map[string]string, today time.Time) (int, error) {
	n := 0
	add := func(ws, acctKey string, day time.Time, amount int64, who, text, categoryID string) error {
		n++
		id, acct := demoID(fmt.Sprintf("tx:view:%04d", n)), demoID(acctKey)
		_, err := st.UpsertTransaction(ctx, &domain.Transaction{
			ID: id, WorkspaceID: ws, AccountID: acct, ExternalID: fmt.Sprintf("view-%04d", n), DedupHash: demoDedupHash(acct, id),
			BookingDate: day, AmountMinor: amount, Currency: "EUR", CounterpartyName: who, RemittanceInfo: text,
			CategoryID: &categoryID, Status: "booked", CreatedAt: day,
		})
		if err != nil {
			return fmt.Errorf("create demo booking between workspaces: %w", err)
		}
		return nil
	}
	for m := 5; m >= 0; m-- {
		if err := add(personalID, "acct:personal:c24-giro", anchoredMonthDate(today, m, 2), -25000, "Sam", "Travel fund, monthly share", personalCats["Transfer"]); err != nil {
			return n, err
		}
	}
	if err := add(businessID, "acct:biz:rev-eur", anchoredMonthDate(today, 1, 24), -14850, "Expense payout", "Trade fair Hamburg", businessCats["Transport"]); err != nil {
		return n, err
	}
	if err := add(personalID, "acct:personal:c24-giro", anchoredMonthDate(today, 1, 25), 14850, "Incoming credit", "Travel costs", personalCats["Income"]); err != nil {
		return n, err
	}
	err := st.SaveCombinedView(ctx, &domain.CombinedView{
		ID: DemoCombinedViewID(), UserID: userID, TargetCurrency: "EUR",
		SourceIDs: []string{personalID, businessID, DemoSamWorkspaceID()},
	})
	if err != nil {
		return n, fmt.Errorf("save demo combined view: %w", err)
	}
	return n, nil
}
