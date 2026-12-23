package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/Nerses01/Mountain_Breath/backend/internal/store"
)

// P10 (PLAN_KUBERNETES K6): what `api cleanup` deletes, what it must leave,
// and that a second run is harmless, because a scheduler will one day start
// it twice.
func TestDeleteExpired(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test (needs Docker)")
	}
	resetDB(t)
	s := store.New(testPool)
	ctx := context.Background()
	hour := time.Hour

	alice := seedUser(t, "alice@test.local")
	bob := seedUser(t, "bob@test.local")

	for token, expires := range map[string]time.Time{
		"expired-session": time.Now().Add(-hour),
		"live-session":    time.Now().Add(hour),
	} {
		if err := s.CreateSession(ctx, token, alice, expires); err != nil {
			t.Fatal(err)
		}
	}
	// Asking for a second link marks the first one used: replaced, spent.
	for _, token := range []string{"replaced-link", "current-link"} {
		if err := s.CreatePasswordReset(ctx, alice, token, time.Now().Add(hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CreatePasswordReset(ctx, bob, "expired-link", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	got, err := s.DeleteExpired(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.Cleanup{Sessions: 1, ResetTokens: 2}); got != want {
		t.Errorf("first run deleted %+v, want %+v", got, want)
	}

	// What is left still works.
	if _, err := s.GetUserBySession(ctx, "live-session"); err != nil {
		t.Errorf("the live session is gone: %v", err)
	}
	var links int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM password_reset_tokens`).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if links != 1 {
		t.Errorf("%d reset tokens left, want 1 (the current link)", links)
	}

	// Run again: nothing left to delete, and no error.
	again, err := s.DeleteExpired(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if again != (store.Cleanup{}) {
		t.Errorf("second run deleted %+v, want nothing", again)
	}
}
