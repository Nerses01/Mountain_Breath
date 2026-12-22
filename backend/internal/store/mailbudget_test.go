package store_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Nerses01/Mountain_Breath/backend/internal/store"
)

func TestSpendMailBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test (needs Docker)")
	}
	ctx := context.Background()
	const day = 24 * time.Hour

	spend := func(t *testing.T, s *store.Store, kind string, limit int) bool {
		t.Helper()
		ok, err := s.SpendMailBudget(ctx, kind, limit, day)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	t.Run("grants up to the limit, then refuses", func(t *testing.T) {
		resetDB(t)
		s := store.New(testPool)
		for i := range 3 {
			if !spend(t, s, "newsletter_confirm", 3) {
				t.Fatalf("send %d of 3 refused", i+1)
			}
		}
		if spend(t, s, "newsletter_confirm", 3) {
			t.Fatal("the fourth send of three was granted")
		}
	})

	t.Run("each kind has its own count", func(t *testing.T) {
		resetDB(t)
		s := store.New(testPool)
		if !spend(t, s, "newsletter_confirm", 1) || spend(t, s, "newsletter_confirm", 1) {
			t.Fatal("setup: newsletter should allow exactly one")
		}
		if !spend(t, s, "password_reset", 1) {
			t.Error("the newsletter's exhausted share blocked password resets")
		}
	})

	t.Run("a send older than the window no longer counts, and is cleaned up", func(t *testing.T) {
		resetDB(t)
		s := store.New(testPool)
		if _, err := testPool.Exec(ctx, `
			INSERT INTO mail_sends (kind, sent_at)
			VALUES ('newsletter_confirm', now() - interval '25 hours')`); err != nil {
			t.Fatal(err)
		}
		if !spend(t, s, "newsletter_confirm", 1) {
			t.Fatal("yesterday's send still counted against today")
		}
		var rows int
		if err := testPool.QueryRow(ctx, `SELECT count(*) FROM mail_sends`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if rows != 1 {
			t.Errorf("%d rows left, want 1: the old row should be pruned", rows)
		}
	})

	// The reason for the table lock. Without it, several goroutines read
	// the same count before any of them inserts, and more than the limit
	// get through. Remove the LOCK TABLE line and this test fails.
	t.Run("concurrent spenders never exceed the limit", func(t *testing.T) {
		resetDB(t)
		s := store.New(testPool)
		const workers, limit = 10, 3

		var wg sync.WaitGroup
		results := make(chan bool, workers)
		start := make(chan struct{})
		for range workers {
			wg.Go(func() {
				<-start // line everyone up, then release them together
				ok, err := s.SpendMailBudget(ctx, "password_reset", limit, day)
				if err != nil {
					t.Error(err)
				}
				results <- ok
			})
		}
		close(start)
		wg.Wait()
		close(results)

		granted := 0
		for ok := range results {
			if ok {
				granted++
			}
		}
		if granted != limit {
			t.Errorf("%d of %d concurrent sends granted, want exactly %d", granted, workers, limit)
		}
	})
}
