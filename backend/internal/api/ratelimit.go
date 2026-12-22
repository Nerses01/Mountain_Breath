package api

import (
	"net/http"
	"time"
)

// The limiter guards the endpoints where guessing pays: login, and the
// forgot-password and newsletter forms (which would otherwise let anyone use
// the shop as a spam cannon). E8 built it.
//
// Design: a FIXED-WINDOW counter per key, not a token bucket. The property
// password protection needs is crude — "no key gets more than N attempts per
// window" — and a window counter delivers it with one knob, N, which is why
// the two limits below are two keys of it. Its known wart (a burst straddling
// the window boundary can see up to 2N) is harmless at these numbers: twenty
// guesses per ten minutes stops no customer and every dictionary.
//
// The counts live in Postgres (decision #122, PLAN_KUBERNETES K5). Until
// 2026-12 they lived in a map in this process, and the comment here said:
// "horizontal scaling multiplies the limit by the replica count, and THAT is
// when this moves to storage." Measured in the cluster with two Pods: 20
// wrong passwords for one account, 10 to each Pod, not one refused. Now
// every process adds to the same row (store.CountAttempt), and the window
// runs on the database's clock, the same for all of them.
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
// The address is asked FIRST, and the account is not counted once it says
// no. The order matters: the pair's key contains text the caller invents, so
// every made-up email is one more row. Asked this way round, one address can
// create at most attemptsPerAddress of them per window.
//
// Attempts are counted whether or not they later succeed — the limiter runs
// BEFORE the password check on purpose, so it also bounds the bcrypt work an
// attacker can make this CPU do.
//
// An error means the count is unknown. The caller answers 500 rather than
// guess: allowing would open the door the limiter exists to close, and
// refusing would blame the visitor for the database. Every one of these
// endpoints needs the database next anyway.
func (s *Server) allowAttempt(r *http.Request, email string) (bool, error) {
	addr := addrBucket(s.clientAddr(r))

	n, err := s.store.CountAttempt(r.Context(), "address|"+addr, attemptWindow)
	if err != nil || n > attemptsPerAddress {
		return false, err
	}
	n, err = s.store.CountAttempt(r.Context(), "account|"+addr+"|"+email, attemptWindow)
	if err != nil {
		return false, err
	}
	return n <= attemptsPerAccount, nil
}

// refuseAttempt answers for a failed allowAttempt, and says whether it did:
// 500 if the count is unknown, 429 if the budget is spent. The three
// endpoints that ask must answer these two cases alike, so they share it.
func (s *Server) refuseAttempt(w http.ResponseWriter, r *http.Request, email string) bool {
	allowed, err := s.allowAttempt(r, email)
	switch {
	case err != nil:
		s.log.Error("counting an attempt", "error", err)
		s.respondError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		return true
	case !allowed:
		s.respondError(w, http.StatusTooManyRequests, "too_many_attempts",
			"too many attempts — try again later")
		return true
	}
	return false
}
