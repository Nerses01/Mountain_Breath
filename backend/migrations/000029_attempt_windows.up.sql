-- The login limiter's counts (decision #122, PLAN_KUBERNETES K5). They
-- lived in each API process's memory, so two processes counted separately:
-- measured in the cluster with two Pods, 20 wrong passwords for one account
-- and not one refused, where the limit is 10. In the database, every process
-- adds to the same row.
--
-- One row per budget and key: a fixed window, its start and how many
-- attempts it has seen (store.CountAttempt). The key is a SHA-256 hash of
-- the budget's name, the visitor's address and, for the per-account budget,
-- the email, so the table holds no address and no email, and neither do the
-- backups. A hash also has one size, however long an invented email is.
--
-- A row is worth nothing once its window is over: CountAttempt deletes
-- expired rows whenever it starts a new window.
CREATE TABLE attempt_windows (
    key        BYTEA       PRIMARY KEY,
    started_at TIMESTAMPTZ NOT NULL,
    attempts   INTEGER     NOT NULL
);

-- For that clean-up: "which windows started before this moment?"
CREATE INDEX attempt_windows_started_at_idx ON attempt_windows (started_at);
