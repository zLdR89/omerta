package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// ListTransferSides returns what matching transfers across sources needs of every visible
// booking of a workspace, within the account scope of ctx.
func (s *Store) ListTransferSides(ctx context.Context, workspaceID string) ([]domain.TransferSide, error) {
	where, args := buildTransactionWhere(ctx, domain.TransactionFilter{WorkspaceID: workspaceID})
	// #nosec G202 -- where holds only fixed conditions with placeholders
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT t.id, `+txAccountExpr+`, t.booking_date, t.amount_minor, t.currency,
		       t.counterparty_name, t.counterparty_iban_masked, t.remittance_info, t.is_internal_transfer, t.contract_id
		FROM transactions t
		LEFT JOIN accounts a ON a.id = t.account_id
		LEFT JOIN accounts pa ON pa.id = a.linked_account_id
		WHERE `+where+` AND t.amount_minor <> 0
		ORDER BY t.booking_date, t.id
	`), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.TransferSide
	for rows.Next() {
		x := domain.TransferSide{SourceID: workspaceID}
		var date string
		var contract sql.NullString
		if err := rows.Scan(&x.ID, &x.AccountID, &date, &x.AmountMinor, &x.Currency, &x.Counterparty, &x.CounterpartyIBAN, &x.Text, &x.Flagged, &contract); err != nil {
			return nil, err
		}
		if x.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		x.ContractID = contract.String
		out = append(out, x)
	}
	return out, rows.Err()
}

// ListTransferDecisions returns what the user decided about pairs of bookings.
func (s *Store) ListTransferDecisions(ctx context.Context, userID string) ([]domain.TransferDecision, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT out_tx_id, in_tx_id, confirmed FROM view_transfer_decisions
		WHERE user_id = ? ORDER BY created_at, out_tx_id, in_tx_id
	`), userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.TransferDecision
	for rows.Next() {
		var d domain.TransferDecision
		if err := rows.Scan(&d.OutID, &d.InID, &d.Confirmed); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SetTransferDecision stores a decision about a pair. A booking has one confirmed partner,
// so confirming a pair drops earlier confirmations of either booking.
func (s *Store) SetTransferDecision(ctx context.Context, userID string, d domain.TransferDecision) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if d.Confirmed {
			if _, err := tx.ExecContext(ctx, s.rebind(`
				DELETE FROM view_transfer_decisions
				WHERE user_id = ? AND confirmed = TRUE AND (out_tx_id = ? OR in_tx_id = ?)
			`), userID, d.OutID, d.InID); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO view_transfer_decisions (user_id, out_tx_id, in_tx_id, confirmed, created_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (user_id, out_tx_id, in_tx_id) DO UPDATE SET confirmed = excluded.confirmed, created_at = excluded.created_at
		`), userID, d.OutID, d.InID, d.Confirmed, formatTime(time.Now().UTC()))
		return err
	})
}

// ClearTransferDecision forgets a decision; the pair is matched automatically again.
func (s *Store) ClearTransferDecision(ctx context.Context, userID, outID, inID string) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`
		DELETE FROM view_transfer_decisions WHERE user_id = ? AND out_tx_id = ? AND in_tx_id = ?
	`), userID, outID, inID)
	return err
}
