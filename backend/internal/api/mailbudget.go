package api

import (
	"context"
	"time"
)

// The mail relay's quota is one number shared by every mail the shop sends
// (decision #114): Resend's free plan sends 100 in a day, and past that it
// refuses everything, order confirmations included.
//
// Two kinds of mail can be triggered by a stranger at no cost to them: the
// newsletter's confirmation (any address typed into the footer) and the
// password reset (any registered address). Each gets a share of the quota.
// Order mail takes no share. A stranger cannot place an order for free,
// and leaving it out of the count is what keeps the rest of the quota for
// it.
//
// Not done here: telling the customer "mail is used up". The newsletter
// says so (429, mail_quota_reached); the reset cannot without becoming a
// membership oracle, so it stays silent. See the two handlers.
type mailKind string

const (
	mailNewsletterConfirm mailKind = "newsletter_confirm"
	mailPasswordReset     mailKind = "password_reset"
)

// mailWindow is the relay's day, as a sliding 24 hours: never looser than
// the relay's own count, whether that resets at midnight or slides.
const mailWindow = 24 * time.Hour

// mailShare is the allowance of one stranger-triggered kind: a fifth of the
// quota, and at least one. Two kinds at a fifth each leave three fifths
// (60 of Resend's 100) that no stranger can spend. A real day for this
// shop is a handful of each, so 20 is far above honest use.
func mailShare(dailyLimit int) int {
	return max(1, dailyLimit/5)
}

// spendMail asks for one mail of this kind. A zero limit means there is no
// quota to protect, and nothing is counted.
func (s *Server) spendMail(ctx context.Context, kind mailKind) (bool, error) {
	if s.mailDailyLimit <= 0 {
		return true, nil
	}
	return s.store.SpendMailBudget(ctx, string(kind), mailShare(s.mailDailyLimit), mailWindow)
}
