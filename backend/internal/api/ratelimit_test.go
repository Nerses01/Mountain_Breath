package api_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The limiter's policy, through real requests. Counting itself, windows
// starting over and simultaneous attempts are the store's promises
// (store.TestCountAttempt, decision #122). These are the API's: which keys it
// counts, in which order, and what it answers when it cannot count.

// attemptsPerAddress in ratelimit.go: one address, all accounts together.
const addressBudget = 100

// The limiter's keys contain an email the caller invents, so a flood of
// made-up ones must not grow the table without end. This pins the ORDER of
// the two checks in allowAttempt: swap them and the limit still answers 429,
// while the table keeps a row for every invented email.
func TestAllowAttempt_AFloodStoresAtMostTheAddressBudget(t *testing.T) {
	fake := newFakeStore()
	srv := newTestServer(fake)

	var last int
	for i := range 10 * addressBudget {
		last = postFrom(srv, strangerPeer, "", "/api/v1/auth/login",
			fmt.Sprintf(`{"email": "invented%d@test.local", "password": "guess"}`, i))
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("guess %d = %d, want 429", 10*addressBudget, last)
	}

	accounts := 0
	for key := range fake.attempts {
		if strings.HasPrefix(key, "account|") {
			accounts++
		}
	}
	if accounts != addressBudget {
		t.Errorf("%d account keys stored, want %d", accounts, addressBudget)
	}
}

// When the count cannot be had, every endpoint that asks answers 500. Going
// on would answer 401 or 204 instead, so the status also proves they stop.
// Allowing would open the door the limiter exists to close; 429 would blame
// the visitor for the database.
func TestAllowAttempt_UnknownCountAnswers500(t *testing.T) {
	endpoints := []struct{ path, body string }{
		{"/api/v1/auth/login", `{"email": "a@test.local", "password": "guess"}`},
		{"/api/v1/auth/forgot-password", `{"email": "a@test.local"}`},
		{"/api/v1/newsletter/subscribe", `{"email": "a@test.local"}`},
	}
	for _, e := range endpoints {
		t.Run(e.path, func(t *testing.T) {
			fake := newFakeStore()
			fake.attemptErr = errors.New("connection refused")
			rec := doRequest(newTestServer(fake), http.MethodPost, e.path, e.body, nil)

			if rec.Code != http.StatusInternalServerError {
				t.Errorf("status = %d, want 500", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), `"internal_error"`) {
				t.Errorf("body = %s, want the internal_error envelope", rec.Body.String())
			}
		})
	}
}
