-- What a user decided about pairs of bookings in combined views (Plan 18, ADR-0013). The
-- pairs themselves are computed per view and never stored on a booking.
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS view_transfer_decisions (
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    out_tx_id  TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    in_tx_id   TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    confirmed  BOOLEAN NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (user_id, out_tx_id, in_tx_id)
);
CREATE INDEX IF NOT EXISTS idx_view_transfer_decisions_out ON view_transfer_decisions(out_tx_id);
CREATE INDEX IF NOT EXISTS idx_view_transfer_decisions_in ON view_transfer_decisions(in_tx_id);
