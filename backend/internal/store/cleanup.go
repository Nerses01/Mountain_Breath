package store

import (
	"context"
	"fmt"
)

// Cleanup is what one run of DeleteExpired removed.
type Cleanup struct {
	Sessions    int64
	ResetTokens int64
}

// DeleteExpired removes rows that no request can ever use again (P10,
// PLAN_KUBERNETES K6): sessions past their expiry, and reset tokens that
// were used, replaced by a newer one (which marks them used) or expired.
// Every reader already ignores them (sessions.go, password_reset.go ask
// for expires_at > now()), so deleting them changes no answer the shop
// gives; it only stops two tables from growing forever.
//
// Run by `api cleanup`, which a CronJob starts in the cluster and a systemd
// timer on the laptop. A scheduler promises "at least once", not "exactly
// once", so this must be harmless twice, and twice at the same moment. It
// is: a second run finds nothing left to match. Two runs at once both try
// the same rows; the second waits for the first one's row locks, then
// skips the rows that are gone.
//
// Two statements, not a transaction: they share nothing, and a failure in
// the second does not make the first one's work wrong. One DELETE each,
// not batches: since launch these tables hold thousands of rows, not
// millions. A table that large would want LIMITed batches, so that one run
// holds its locks briefly.
func (s *Store) DeleteExpired(ctx context.Context) (Cleanup, error) {
	var c Cleanup

	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	if err != nil {
		return c, fmt.Errorf("deleting expired sessions: %w", err)
	}
	c.Sessions = tag.RowsAffected()

	tag, err = s.pool.Exec(ctx, `
		DELETE FROM password_reset_tokens
		WHERE used_at IS NOT NULL OR expires_at <= now()`)
	if err != nil {
		return c, fmt.Errorf("deleting spent reset tokens: %w", err)
	}
	c.ResetTokens = tag.RowsAffected()

	return c, nil
}
