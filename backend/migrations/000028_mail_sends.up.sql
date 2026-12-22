-- The shop's count of mail sent against the relay's daily quota
-- (decision #114). Resend's free plan sends 100 a day; the two kinds of
-- mail a stranger can trigger for free (newsletter confirmation, password
-- reset) each get a share of that, so order mail always keeps the rest.
--
-- In the database, not in the API's memory, because the quota belongs to
-- the relay ACCOUNT, not to one process: two replicas would each count to
-- the limit from memory, and every deploy would forget the count.
--
-- One row per mail sent, and nothing about the recipient: the count needs
-- a kind and a moment, and a table without addresses is one that account
-- deletion never has to visit. Rows older than the window are deleted by
-- the same transaction that counts (store.SpendMailBudget), so the table
-- holds at most a day of mail.
CREATE TABLE mail_sends (
    kind    TEXT        NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The only question ever asked: how many of this kind since a moment?
CREATE INDEX mail_sends_kind_sent_at_idx ON mail_sends (kind, sent_at);
