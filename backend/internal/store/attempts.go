package store

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"
)

// CountAttempt adds one attempt to key's current window and returns how many
// that window now holds, this one included (decision #122). A window older
// than window starts over, at 1. Whether the count is too many is the
// caller's question: the store counts, the API decides.
//
// One statement does all of it. INSERT ... ON CONFLICT DO UPDATE either
// inserts the row or updates the one that is there, and Postgres guarantees
// one of the two however many requests arrive at once: a second request for
// the same key waits for the first one's row lock, then updates the row the
// first one left. So every caller gets a different number, from every API
// process, the way std::atomic<int>::fetch_add does inside one process.
// Counting with a SELECT and then writing would be the race that
// SpendMailBudget needs a table lock to prevent.
//
// In the SET list, w.started_at and w.attempts are the row as it was
// before this statement: the two CASEs ask the same question about the old
// window, so they cannot disagree.
//
// now() is the database's clock, the same one for every API process.
func (s *Store) CountAttempt(ctx context.Context, key string, window time.Duration) (int, error) {
	// The table never holds an address or an email (see migration 29).
	hash := sha256.Sum256([]byte(key))
	secs := window.Seconds()

	var attempts int
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO attempt_windows AS w (key, started_at, attempts)
		VALUES ($1, now(), 1)
		ON CONFLICT (key) DO UPDATE SET
			started_at = CASE WHEN w.started_at <= now() - make_interval(secs => $2)
			                  THEN now() ELSE w.started_at END,
			attempts   = CASE WHEN w.started_at <= now() - make_interval(secs => $2)
			                  THEN 1 ELSE w.attempts + 1 END
		RETURNING attempts`,
		hash[:], secs).Scan(&attempts); err != nil {
		return 0, fmt.Errorf("counting attempt: %w", err)
	}

	// Housekeeping, as in the in-memory limiter this replaces: whenever a
	// window starts, windows that are over go. Most keys are seen once (one
	// honest login), so without this the table would keep one row for every
	// visit. Its own statement, not part of the count: a request that
	// deletes another key's expired row while that key is being counted
	// again is handled by Postgres (the INSERT waits, sees the row gone and
	// inserts afresh). The count is right whether or not this runs.
	if attempts == 1 {
		if _, err := s.pool.Exec(ctx, `
			DELETE FROM attempt_windows
			WHERE started_at <= now() - make_interval(secs => $1)`,
			secs); err != nil {
			return 0, fmt.Errorf("pruning attempt windows: %w", err)
		}
	}
	return attempts, nil
}
