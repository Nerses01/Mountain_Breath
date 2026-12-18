package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/Nerses01/Mountain_Breath/backend/internal/api"
	"github.com/Nerses01/Mountain_Breath/backend/internal/domain"
)

// The limiter's own test covers counting. These cover the other half of the
// promise: WHOSE attempts are being counted. Every request below arrives the
// way production sees it — from a peer address, with a header naming somebody.

const (
	nginxPeer    = "172.18.0.4:41000" // inside the trusted range below
	strangerPeer = "198.51.100.9:41000"
	ownerIP      = "203.0.113.10"
	attackerIP   = "203.0.113.66"

	ownerEmail    = "owner@test.local"
	ownerPassword = "correct-horse-battery"
)

// behindNginx is a server configured like production, with one real customer.
func behindNginx(t *testing.T) http.Handler {
	t.Helper()
	fake := newFakeStore()
	fake.userByEmail = &domain.User{
		ID: 1, Email: ownerEmail, Role: domain.RoleCustomer,
		PasswordHash: testPasswordHash(t, ownerPassword),
	}
	return newTestServerOpts(fake, api.Options{
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")},
	})
}

// loginFrom signs in as the owner over a connection from peer. realIP is the
// X-Real-IP header; empty means the header is absent.
func loginFrom(srv http.Handler, peer, realIP, password string) int {
	return postFrom(srv, peer, realIP, "/api/v1/auth/login",
		fmt.Sprintf(`{"email": %q, "password": %q}`, ownerEmail, password))
}

func postFrom(srv http.Handler, peer, realIP, path, body string) int {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.RemoteAddr = peer
	if realIP != "" {
		req.Header.Set("X-Real-IP", realIP)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec.Code
}

// exhaust guesses until the limiter answers, proving the attacker IS stopped —
// without that, "the owner gets in" would also pass with no limiter at all.
func exhaust(t *testing.T, srv http.Handler, peer, realIP string) {
	t.Helper()
	for i := 0; i < 11; i++ {
		if loginFrom(srv, peer, realIP, "wrong-guess") == http.StatusTooManyRequests {
			return
		}
	}
	t.Fatalf("11 wrong guesses from peer %s as %q were never limited", peer, realIP)
}

func TestLoginLimit_StrangerCannotLockTheOwnerOut(t *testing.T) {
	srv := behindNginx(t)
	exhaust(t, srv, nginxPeer, attackerIP)

	if got := loginFrom(srv, nginxPeer, ownerIP, ownerPassword); got != http.StatusOK {
		t.Errorf("owner with the right password, from their own address = %d, want 200", got)
	}
}

func TestLoginLimit_ForgedHeaderFromUntrustedPeerIsIgnored(t *testing.T) {
	srv := behindNginx(t)
	// Somebody who reached the API without going through nginx, claiming to be
	// a new visitor on every request. All of it is one peer.
	for i := 0; i < 10; i++ {
		loginFrom(srv, strangerPeer, fmt.Sprintf("203.0.113.%d", 100+i), "wrong-guess")
	}
	if got := loginFrom(srv, strangerPeer, "203.0.113.200", "wrong-guess"); got != http.StatusTooManyRequests {
		t.Errorf("11th guess under a fresh forged address = %d, want 429", got)
	}
}

func TestLoginLimit_IPv6CountsTheNetworkNotTheAddress(t *testing.T) {
	srv := behindNginx(t)
	for i := 0; i < 10; i++ {
		loginFrom(srv, nginxPeer, fmt.Sprintf("2001:db8:1:1::%x", i+1), "wrong-guess")
	}
	if got := loginFrom(srv, nginxPeer, "2001:db8:1:1:ffff::1", "wrong-guess"); got != http.StatusTooManyRequests {
		t.Errorf("11th guess from another address in the same /64 = %d, want 429", got)
	}
	if got := loginFrom(srv, nginxPeer, "2001:db8:1:2::1", ownerPassword); got != http.StatusOK {
		t.Errorf("owner from the neighbouring /64 = %d, want 200", got)
	}
}

// One common password, tried once on each of many accounts. No account sees
// more than a single attempt, so only a budget for the address can notice.
func TestLoginLimit_OneGuessOnManyAccountsIsLimited(t *testing.T) {
	srv := behindNginx(t)
	guess := func(i int) int {
		return postFrom(srv, nginxPeer, attackerIP, "/api/v1/auth/login",
			fmt.Sprintf(`{"email": "customer%d@test.local", "password": "Password123"}`, i))
	}
	for i := 1; i <= 100; i++ {
		if got := guess(i); got != http.StatusUnauthorized {
			t.Fatalf("account %d = %d, want a plain 401 within the budget", i, got)
		}
	}
	if got := guess(101); got != http.StatusTooManyRequests {
		t.Errorf("account 101 = %d, want 429", got)
	}

	// The same spent budget closes the other doors that take an email from a
	// stranger — and only for this address.
	for _, path := range []string{"/api/v1/auth/forgot-password", "/api/v1/newsletter/subscribe"} {
		body := `{"email": "somebody-new@test.local"}`
		if got := postFrom(srv, nginxPeer, attackerIP, path, body); got != http.StatusTooManyRequests {
			t.Errorf("%s from the spent address = %d, want 429", path, got)
		}
		if got := postFrom(srv, nginxPeer, ownerIP, path, body); got != http.StatusNoContent {
			t.Errorf("%s from another address = %d, want 204", path, got)
		}
	}
	if got := loginFrom(srv, nginxPeer, ownerIP, ownerPassword); got != http.StatusOK {
		t.Errorf("owner from their own address = %d, want 200", got)
	}
}

// With no usable header the proxy's own address is all there is. The limit
// must still hold: everybody shares one budget, nobody gets an unlimited one.
func TestLoginLimit_StillLimitsWhenTheProxySendsNoUsableAddress(t *testing.T) {
	for _, header := range []string{"", "not-an-address"} {
		t.Run(fmt.Sprintf("X-Real-IP=%q", header), func(t *testing.T) {
			exhaust(t, behindNginx(t), nginxPeer, header)
		})
	}
}
