package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// dbWait is how long migrate and cleanup wait for the database to answer
// before they give up (PLAN_KUBERNETES K8).
//
// Both are the first program in their Pod to connect, and a new Pod can
// start before the network policy that lets it reach Postgres is in place on
// its node: on k3s, under a second. Failing at once, as before, cost every
// API Pod a 10 s back-off on every release, and made the CronJobs useless:
// a Job's retry is a new Pod, with a new address, which meets the same
// second. A database that is really gone is still an error, only 15 s later.
const dbWait = 15 * time.Second

// dbTryEvery is the pause between two tries. The policy usually arrives
// within one or two.
const dbTryEvery = 500 * time.Millisecond

// waitForDatabase returns nil as soon as one connection to url succeeds, or
// the last error once `within` has passed or ctx is cancelled. It only opens
// and closes a connection: the caller then connects as it always did.
func waitForDatabase(ctx context.Context, logger *slog.Logger, url string, within time.Duration) error {
	start := time.Now()
	failures, err := retry(ctx, within, dbTryEvery, func(ctx context.Context) error {
		// One try may not take the whole budget: a policy that DROPS
		// packets, instead of refusing them as k3s's does, would leave a
		// connection hanging until its timeout.
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, url)
		if err != nil {
			return err
		}
		return conn.Close(ctx)
	})
	if err != nil {
		return err
	}
	if failures > 0 { // silent when the database answered at once, as usual
		logger.Info("database answered", "after", time.Since(start).Round(time.Millisecond).String(), "refused_tries", failures)
	}
	return nil
}

// retry calls try until it returns nil, waiting `every` between calls, for
// at most `within` (or until ctx is cancelled). It reports how many calls
// failed, and the last error if none succeeded.
//
// Every call gets the remaining time as its context, so a call that would
// outlast the budget is cut off with it.
func retry(ctx context.Context, within, every time.Duration, try func(context.Context) error) (failures int, err error) {
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	for {
		if err = try(ctx); err == nil {
			return failures, nil
		}
		failures++
		select {
		case <-ctx.Done():
			return failures, err // the try's own error says more than "deadline exceeded"
		case <-time.After(every):
		}
	}
}
