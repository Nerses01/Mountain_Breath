package api_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Nerses01/Mountain_Breath/backend/internal/api"
	"github.com/Nerses01/Mountain_Breath/backend/internal/domain"
)

// Decision #114: a stranger must not be able to spend the shop's daily
// mail. Each stranger-triggered kind gets a fifth of the quota; these tests
// use the real quota, 100, so they also pin the share at 20.

const resendFreePlan = 100

func errorCodeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("not an error envelope: %q", rec.Body.String())
	}
	return body.Error.Code
}

func subscribe(srv http.Handler, email string) *httptest.ResponseRecorder {
	return doRequest(srv, http.MethodPost, "/api/v1/newsletter/subscribe",
		fmt.Sprintf(`{"email": %q}`, email), nil)
}

func TestNewsletterMail_StopsAtItsShare(t *testing.T) {
	fake := newFakeStore()
	mailer := &fakeMailer{}
	srv := newTestServerOpts(fake, api.Options{Mailer: mailer, MailDailyLimit: resendFreePlan})

	for i := range 20 {
		if rec := subscribe(srv, fmt.Sprintf("reader%d@test.local", i)); rec.Code != http.StatusNoContent {
			t.Fatalf("sign-up %d = %d, want 204 (%s)", i+1, rec.Code, rec.Body.String())
		}
	}

	rec := subscribe(srv, "reader-21@test.local")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("21st sign-up = %d, want 429", rec.Code)
	}
	if code := errorCodeOf(t, rec); code != "mail_quota_reached" {
		t.Errorf("code = %q, want mail_quota_reached (the form shows a different sentence for it)", code)
	}
	if len(mailer.sent) != 20 {
		t.Errorf("%d mails sent, want 20", len(mailer.sent))
	}
	// Refused before the store heard of it: no row, no token nobody received.
	if fake.newsletterEmail == "reader-21@test.local" {
		t.Error("the refused address was still saved")
	}
}

// The refusal must not depend on the address. If a live subscriber (who
// needs no mail) still got 204 once the allowance is used up, the 429
// everyone else gets would mark them as "not on the list".
func TestNewsletterMail_RefusalDoesNotRevealMembership(t *testing.T) {
	fake := newFakeStore()
	srv := newTestServerOpts(fake, api.Options{Mailer: &fakeMailer{}, MailDailyLimit: resendFreePlan})
	for i := range 20 {
		subscribe(srv, fmt.Sprintf("reader%d@test.local", i))
	}

	fake.newsletterLive = true
	if rec := subscribe(srv, "loyal@test.local"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("live subscriber = %d, want the same 429 as everyone", rec.Code)
	}
}

func TestNewsletterMail_BudgetErrorIs500(t *testing.T) {
	fake := newFakeStore()
	fake.mailBudgetErr = errors.New("connection refused")
	mailer := &fakeMailer{}
	srv := newTestServerOpts(fake, api.Options{Mailer: mailer, MailDailyLimit: resendFreePlan})

	if rec := subscribe(srv, "reader@test.local"); rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if len(mailer.sent) != 0 {
		t.Error("mail was sent although the count could not be checked")
	}
}

func forgot(srv http.Handler, email string) int {
	return doRequest(srv, http.MethodPost, "/api/v1/auth/forgot-password",
		fmt.Sprintf(`{"email": %q}`, email), nil).Code
}

// The reset's refusal is silent: the same 204 as a sent link and as an
// unknown address, so the answer never says whether an account exists.
func TestResetMail_StopsAtItsShareSilently(t *testing.T) {
	fake := newFakeStore()
	fake.userByEmail = &domain.User{ID: 7, Email: "anahit@test.local"}
	mailer := &fakeMailer{}
	srv := newTestServerOpts(fake, api.Options{Mailer: mailer, MailDailyLimit: resendFreePlan})

	// The per-account limiter allows 10 per address and account, so the
	// 20 reach the allowance from two addresses.
	for i := range 21 {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password",
			strings.NewReader(`{"email": "anahit@test.local"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = fmt.Sprintf("203.0.113.%d:4000", i/10+1)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("request %d = %d, want 204 every time", i+1, rec.Code)
		}
	}
	if len(mailer.sent) != 20 {
		t.Errorf("%d reset mails, want 20", len(mailer.sent))
	}
}

// Invented addresses send nothing, so they must spend nothing: otherwise a
// stranger could use up the real customers' allowance for free.
func TestResetMail_UnknownAddressesSpendNothing(t *testing.T) {
	fake := newFakeStore()
	fake.userByEmail = &domain.User{ID: 7, Email: "anahit@test.local"}
	mailer := &fakeMailer{}
	srv := newTestServerOpts(fake, api.Options{Mailer: mailer, MailDailyLimit: resendFreePlan})

	for i := range 30 {
		forgot(srv, fmt.Sprintf("nobody%d@test.local", i))
	}
	if forgot(srv, "anahit@test.local") != http.StatusNoContent || len(mailer.sent) != 1 {
		t.Errorf("a real customer got %d mails after 30 invented addresses, want 1", len(mailer.sent))
	}
}

// One kind's spent share must not touch the other's.
func TestMailShares_AreSeparate(t *testing.T) {
	fake := newFakeStore()
	fake.userByEmail = &domain.User{ID: 7, Email: "anahit@test.local"}
	mailer := &fakeMailer{}
	srv := newTestServerOpts(fake, api.Options{Mailer: mailer, MailDailyLimit: resendFreePlan})
	for i := range 21 {
		subscribe(srv, fmt.Sprintf("reader%d@test.local", i))
	}

	forgot(srv, "anahit@test.local")
	if len(mailer.sent) != 21 {
		t.Errorf("%d mails, want 20 newsletter + 1 reset", len(mailer.sent))
	}
}

// Zero limit (tests, the log sink): nothing is counted at all.
func TestMailBudget_ZeroLimitCountsNothing(t *testing.T) {
	fake := newFakeStore()
	srv := newTestServerOpts(fake, api.Options{Mailer: &fakeMailer{}})
	subscribe(srv, "reader@test.local")
	if fake.mailSpent != nil {
		t.Errorf("counted %v with no limit configured", fake.mailSpent)
	}
}
