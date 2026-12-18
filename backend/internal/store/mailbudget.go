package store

import (
	"context"
	"fmt"
	"time"
)

// SpendMailBudget records one mail of this kind if fewer than limit were
// recorded within the last window, and reports whether it did (decision
// #114). false means "do not send": the kind's share of the relay's quota
// is used up.
//
// Counting and then inserting is a race on its own: two requests could
// both count 19 under a limit of 20 and both insert the 20th. The table
// lock turns the three statements into one critical section for EVERY
// process using this database, which an in-memory mutex could never do
// once there are two replicas.
//
// The window slides (any 24 hours, not a calendar day), so the count is
// never looser than the relay's own, however the relay defines its day.
func (s *Store) SpendMailBudget(ctx context.Context, kind string, limit int, window time.Duration) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("beginning mail budget: %w", err)
	}
	// Rollback after a successful Commit is a harmless no-op.
	defer func() { _ = tx.Rollback(ctx) }()

	// SHARE ROW EXCLUSIVE conflicts with itself, so spenders queue one
	// behind another, while plain SELECTs carry on. Postgres releases it
	// at COMMIT or ROLLBACK and never by hand, so no return path below can
	// forget to unlock: std::lock_guard, with the transaction as the scope.
	//
	// Under the default READ COMMITTED, each statement sees everything
	// committed before IT began. So the count below, taken after the lock,
	// sees the row of whoever held the lock before us. Taking the lock acts
	// as the acquire, the other spender's COMMIT as the release.
	if _, err := tx.Exec(ctx, `LOCK TABLE mail_sends IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return false, fmt.Errorf("locking mail budget: %w", err)
	}

	secs := window.Seconds()

	// Housekeeping, not correctness: a row past the window can never count
	// again. The count below filters by time on its own, so it would be
	// right even if this delete never ran.
	if _, err := tx.Exec(ctx, `
		DELETE FROM mail_sends
		WHERE kind = $1 AND sent_at <= now() - make_interval(secs => $2)`,
		kind, secs); err != nil {
		return false, fmt.Errorf("pruning mail budget: %w", err)
	}

	var sent int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM mail_sends
		WHERE kind = $1 AND sent_at > now() - make_interval(secs => $2)`,
		kind, secs).Scan(&sent); err != nil {
		return false, fmt.Errorf("counting mail budget: %w", err)
	}

	if sent < limit {
		if _, err := tx.Exec(ctx, `INSERT INTO mail_sends (kind) VALUES ($1)`, kind); err != nil {
			return false, fmt.Errorf("recording mail send: %w", err)
		}
	}
	// Committed in both cases: a refusal still keeps the housekeeping.
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("committing mail budget: %w", err)
	}
	return sent < limit, nil
}
