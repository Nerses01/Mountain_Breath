package api_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestProbes_DatabaseUp(t *testing.T) {
	srv := newTestServer(newFakeStore())
	for _, path := range []string{"/health", "/livez", "/readyz"} {
		if rec := doRequest(srv, http.MethodGet, path, "", nil); rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, rec.Code)
		}
	}
}

// The two probes must DISAGREE when the database is down: "send no customers
// here" is right, "kill this process" is not.
func TestProbes_DatabaseDown(t *testing.T) {
	fake := newFakeStore()
	fake.ping = func(context.Context) error {
		return errors.New("dial tcp: user=mb host=postgres: connection refused")
	}
	srv := newTestServer(fake)

	if rec := doRequest(srv, http.MethodGet, "/livez", "", nil); rec.Code != http.StatusOK {
		t.Errorf("GET /livez = %d, want 200: a restart does not repair a database", rec.Code)
	}
	rec := doRequest(srv, http.MethodGet, "/readyz", "", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /readyz = %d, want 503", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "host=") {
		t.Errorf("the driver's error reached the caller: %s", rec.Body)
	}
}

// A frozen database does not refuse, it just never answers — so the probe has
// to give up by itself. synctest runs the function in a bubble with a fake
// clock that jumps forward whenever everything inside is waiting: the second
// below is exact, and costs no real time.
func TestReadyz_GivesUpOnAFrozenDatabase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := newFakeStore()
		fake.ping = func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}
		srv := newTestServer(fake)

		start := time.Now()
		rec := doRequest(srv, http.MethodGet, "/readyz", "", nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET /readyz = %d, want 503", rec.Code)
		}
		if waited := time.Since(start); waited != time.Second {
			t.Errorf("gave up after %v, want 1s", waited)
		}
	})
}
