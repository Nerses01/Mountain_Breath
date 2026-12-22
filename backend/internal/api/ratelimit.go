package api

import (
	"net/http"
	"sync"
	"time"
)

// rateLimiter guards the endpoints where guessing pays: login, and the
// forgot-password mailer (which would otherwise let anyone use the shop as
// a spam cannon). Phase 11 parked it; E8 builds it, because this is the
// phase with auth already open on the table.
//
// Design: a FIXED-WINDOW counter per key, not a token bucket. The property
// password protection needs is crude — "no key gets more than N attempts
// per window" — and a window counter delivers it in twenty lines with one
// knob, N, which is why the two limits below are two instances of it. Its known wart (a burst straddling the window boundary can see up
// to 2N) is harmless at these numbers: twenty guesses per ten minutes stops
// no customer and every dictionary.
//
// In-memory and per-process, deliberately. One API process serves this shop
// (the compose stack runs a single replica), so a shared store would be
// paying Redis prices for a constraint we do not have. The comment is the
// contract: horizontal scaling multiplies the limit by the replica count,
// and THAT is when this moves to storage.
//
// `now` is injectable for the same reason domain.Price takes a clock: the
// "trips and recovers" test would otherwise have to actually wait ten
// minutes.
type rateLimiter struct {
	mu      sync.Mutex
	windows map[string]*window
	limit   int
	span    time.Duration
	now     func() time.Time
}

type window struct {
	start time.Time
	count int
}

const (
	attemptWindow = 10 * time.Minute

	// One visitor against one account.
	attemptsPerAccount = 10

	// One address against ALL accounts together. Far above the other number
	// because an address is not a person: providers here put many homes
	// behind one (CGNAT, decision #100), and those neighbours share this
	// budget. It has to be a number that honest people never reach between
	// them, and that still makes trying a list of stolen passwords useless.
	attemptsPerAddress = 100
)

func newRateLimiter(limit int) *rateLimiter {
	return &rateLimiter{
		windows: make(map[string]*window),
		limit:   limit,
		span:    attemptWindow,
		now:     time.Now,
	}
}

// allow records an attempt for key and says whether it is within the limit.
// Attempts are counted whether or not they later succeed — the limiter runs
// BEFORE the password check on purpose, so it also bounds the bcrypt work
// an attacker can make this CPU do.
func (rl *rateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	w, ok := rl.windows[key]
	if !ok || now.Sub(w.start) >= rl.span {
		// A stale window recovers by being replaced — this is the "recovers"
		// half of the test. Expired entries for keys never seen again are
		// swept below rather than leaking forever.
		rl.windows[key] = &window{start: now, count: 1}
		rl.sweep(now)
		return true
	}
	w.count++
	return w.count <= rl.limit
}

// sweep drops expired windows. Called opportunistically from allow (already
// under the lock, already rare) instead of from a background goroutine —
// a janitor goroutine is a lifecycle to manage for a map that a busy day
// grows to a few hundred entries.
func (rl *rateLimiter) sweep(now time.Time) {
	for key, w := range rl.windows {
		if now.Sub(w.start) >= rl.span {
			delete(rl.windows, key)
		}
	}
}

// allowAttempt is the one question the anonymous email-taking endpoints ask:
// may this visitor try this email now? Two budgets answer, because there are
// two ways to guess:
//
//   - MANY passwords on ONE account. Counted per (address, account), so the
//     attacker is stopped and the account's real owner, at another address,
//     is not. That promise depends on clientAddr: until 2026-12 this read
//     r.RemoteAddr, which behind nginx is nginx, so the address half was the
//     same for everyone and any stranger could spend a customer's attempts.
//   - ONE password on MANY accounts. Every account is a fresh pair, so the
//     first budget never notices. The second counts the address alone.
//
// The address is asked FIRST, and && stops there when it says no. The order
// matters: the pair's key contains text the caller invents, so every made-up
// email is one more map entry. Asked this way round, one address can create
// at most attemptsPerAddress of them per window.
func (s *Server) allowAttempt(r *http.Request, email string) bool {
	addr := addrBucket(s.clientAddr(r))
	return s.addressLimiter.allow(addr) && s.accountLimiter.allow(addr+"|"+email)
}
