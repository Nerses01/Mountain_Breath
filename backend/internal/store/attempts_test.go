package store_test

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/Nerses01/Mountain_Breath/backend/internal/store"
)

func TestCountAttempt(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test (needs Docker)")
	}
	ctx := context.Background()
	const window = 10 * time.Minute

	count := func(t *testing.T, s *store.Store, key string) int {
		t.Helper()
		n, err := s.CountAttempt(ctx, key, window)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("counts up, and each key counts on its own", func(t *testing.T) {
		resetDB(t)
		s := store.New(testPool)
		for want := 1; want <= 3; want++ {
			if got := count(t, s, "account|a"); got != want {
				t.Fatalf("attempt %d counted as %d", want, got)
			}
		}
		if got := count(t, s, "account|b"); got != 1 {
			t.Errorf("another key's first attempt counted as %d, want 1", got)
		}
	})

	t.Run("an expired window starts over, and expired rows are deleted", func(t *testing.T) {
		resetDB(t)
		s := store.New(testPool)
		for range 3 {
			count(t, s, "account|a")
		}
		count(t, s, "account|seen-once")
		// Eleven minutes pass, for every row.
		if _, err := testPool.Exec(ctx,
			`UPDATE attempt_windows SET started_at = started_at - interval '11 minutes'`); err != nil {
			t.Fatal(err)
		}

		if got := count(t, s, "account|a"); got != 1 {
			t.Errorf("first attempt after the window counted as %d, want 1", got)
		}
		// Starting that window swept the key nobody will ask about again.
		var rows int
		if err := testPool.QueryRow(ctx, `SELECT count(*) FROM attempt_windows`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if rows != 1 {
			t.Errorf("%d rows left, want 1: the expired one was not deleted", rows)
		}
	})

	t.Run("the table holds neither the address nor the email", func(t *testing.T) {
		resetDB(t)
		s := store.New(testPool)
		count(t, s, "account|203.0.113.7|someone@example.com")

		var size, leaks int
		if err := testPool.QueryRow(ctx, `
			SELECT octet_length(key),
			       (position(convert_to('someone@example.com', 'UTF8') IN key) > 0)::int +
			       (position(convert_to('203.0.113.7', 'UTF8') IN key) > 0)::int
			FROM attempt_windows`).Scan(&size, &leaks); err != nil {
			t.Fatal(err)
		}
		if size != 32 || leaks != 0 {
			t.Errorf("key is %d bytes with %d readable parts, want a 32-byte hash and none", size, leaks)
		}
	})

	// The reason the limiter moved here (decision #122). Fifty requests for
	// one key at once, as if from many API processes: every one must get a
	// different number, 1 to 50. Two that both got 10 would mean the 11th
	// guess slips through, which is exactly what two Pods did with the
	// in-memory limiter.
	t.Run("simultaneous attempts each get their own number", func(t *testing.T) {
		resetDB(t)
		s := store.New(testPool)
		const callers = 50

		got := make([]int, callers)
		var wg sync.WaitGroup
		for i := range callers {
			wg.Go(func() {
				n, err := s.CountAttempt(ctx, "account|crowded", window)
				if err != nil {
					t.Error(err)
				}
				got[i] = n
			})
		}
		wg.Wait()

		sort.Ints(got)
		for i, n := range got {
			if n != i+1 {
				t.Fatalf("sorted counts %v: want exactly 1 to %d, each once", got, callers)
			}
		}
	})
}
