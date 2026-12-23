package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/Nerses01/Mountain_Breath/backend/internal/api"
	"github.com/Nerses01/Mountain_Breath/backend/internal/config"
	"github.com/Nerses01/Mountain_Breath/backend/internal/domain"
	"github.com/Nerses01/Mountain_Breath/backend/internal/mail"
	"github.com/Nerses01/Mountain_Breath/backend/internal/store"
	"github.com/Nerses01/Mountain_Breath/backend/migrations"
)

// shutdownSignals are the ways this process is asked to stop. Interrupt
// (SIGINT) is Ctrl+C in a terminal. SIGTERM is what Docker, systemd and
// Kubernetes send, and a signal nobody registers for keeps its default action:
// the process dies on the spot. With only Interrupt here, the graceful shutdown
// below worked on a developer's desk and never once ran in production.
var shutdownSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

// shutdownGrace is how long in-flight requests get to finish. Whoever stops
// the process must wait LONGER before killing it: stop_grace_period in the
// compose files, terminationGracePeriodSeconds in Kubernetes.
//
// It has a price under Compose, which starts the new process only after this
// one is gone: while the last request finishes, the door is already closed to
// everybody else (decision #113).
const shutdownGrace = 10 * time.Second

// main only turns command's result into an exit code. This keeps `defer`
// working everywhere below — os.Exit skips deferred calls.
func main() {
	os.Exit(command(os.Args[1:]))
}

// command picks what this binary does. One binary with several verbs,
// because the distroless production image has no shell and no other tools:
// whatever the image must be able to do, this file has to do.
func command(args []string) int {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	verb := "serve"
	if len(args) > 0 {
		verb = args[0]
	}
	var err error
	switch verb {
	case "serve":
		err = run(logger)
	case "migrate":
		err = runMigrate(logger)
	case "cleanup":
		err = runCleanup(logger)
	case "healthcheck": // for Docker HEALTHCHECK: is the running server well?
		return healthcheck()
	default:
		// Refused, not ignored. A misspelt "migrate" that started a server
		// instead would leave an init container running forever.
		fmt.Fprintf(os.Stderr, "unknown command %q: want serve (the default), migrate, cleanup or healthcheck\n", verb)
		return 2
	}
	if err != nil {
		logger.Error("fatal", "command", verb, "error", err)
		return 1
	}
	return 0
}

// runMigrate brings the database up to this binary's schema and exits. It
// waits for the database dbWait at most (dbwait.go): long enough for a new
// Pod's network policy to arrive, not for a database that is down. That
// stays a failure, and whoever started it (the kubelet, Compose's
// depends_on) decides when to try again.
func runMigrate(logger *slog.Logger) error {
	_ = godotenv.Load() // dev convenience, as in run

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals...)
	defer stop()
	if err := waitForDatabase(ctx, logger, cfg.DatabaseURL, dbWait); err != nil {
		return err
	}
	return store.Migrate(logger, cfg.DatabaseURL, migrations.FS)
}

// cleanupTimeout bounds one run. Two DELETEs take milliseconds; a run still
// going after this is stuck on a lock, and the next scheduled run is a
// better try than this one waiting forever.
const cleanupTimeout = 2 * time.Minute

// runCleanup deletes what no request can use again, says how much, and
// exits (PLAN_KUBERNETES K6). Started on a schedule from outside: by a
// CronJob in the cluster, by deploy/systemd/mb-cleanup.timer on the laptop.
//
// Not a ticker inside the server, which is what PLAN_PAYMENTS had planned:
// with two to four API Pods it would run two to four times, and it would
// stop whenever the API stops. Scheduled from outside, it runs once per
// schedule however many servers there are.
func runCleanup(logger *slog.Logger) error {
	_ = godotenv.Load() // dev convenience, as in run

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Stopped like the server: SIGTERM (Kubernetes, systemd, Docker) cancels
	// the context, and the statement running at that moment is cancelled.
	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals...)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, cleanupTimeout)
	defer cancel()

	// A new Pod, possibly a moment ahead of its network policy (dbwait.go).
	if err := waitForDatabase(ctx, logger, cfg.DatabaseURL, dbWait); err != nil {
		return err
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	poolCfg.MaxConns = 1 // one statement at a time: one connection is all it uses
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	c, err := store.New(pool).DeleteExpired(ctx)
	if err != nil {
		return err
	}
	logger.Info("cleanup done", "expired_sessions", c.Sessions, "spent_reset_tokens", c.ResetTokens)
	return nil
}

func healthcheck() int {
	addr := os.Getenv("MB_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://localhost" + addr + "/health")
	if err != nil || resp.StatusCode != http.StatusOK {
		return 1
	}
	_ = resp.Body.Close()
	return 0
}

func run(logger *slog.Logger) error {
	// Dev convenience: load backend/.env into the process environment if it
	// exists. In prod there is no .env file — real env vars are set instead.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// ctx is cancelled the moment the process is asked to stop.
	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals...)
	defer stop()

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	// E10's load-test finding, and the single biggest latency fix in the
	// project: Postgres JIT-compiles queries whose ESTIMATED cost crosses
	// jit_above_cost, and variant_effective_prices' NUMERIC/power() math
	// inflates the estimate enough to trigger it — 49 LLVM functions
	// compiled per query, ~250ms of compiler time for a 1ms, 4-row answer,
	// paid on EVERY price read because JIT output is never cached across
	// queries. Under 25 virtual users that compounded to p95 = 3s.
	//
	// JIT exists for analytics — minutes-long scans where compilation
	// amortizes. Every query this shop runs is sub-millisecond OLTP, so it
	// is disabled for the app's connections (not server-wide: someone's
	// future reporting session may well want it). Measured: the catalog
	// p95 fell from 3,090ms to under the 200ms SLO with this one line.
	poolCfg.ConnConfig.RuntimeParams["jit"] = "off"
	poolCfg.MaxConns = cfg.DBMaxConns // wins over a pool_max_conns in the DSN

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Fail fast at startup if the DB is unreachable — better than
	// discovering it on the first request.
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return err
	}
	logger.Info("database connected", "max_conns", cfg.DBMaxConns)

	if err := os.MkdirAll(cfg.UploadsDir, 0o755); err != nil {
		return fmt.Errorf("creating uploads dir: %w", err)
	}

	// E8: outgoing mail. Configured SMTP (Mailpit in dev, a real relay in
	// prod) or the log sink, so an unconfigured machine still runs and
	// still SHOWS what it would have sent.
	var mailer mail.Mailer = &mail.LogSink{Log: logger}
	if cfg.SMTPAddr != "" {
		mailer = &mail.SMTP{
			Addr: cfg.SMTPAddr, From: cfg.MailFrom,
			Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
		}
		logger.Info("mail via SMTP", "addr", cfg.SMTPAddr, "daily_limit", cfg.MailDailyLimit)
	}

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: api.NewServer(logger, store.New(pool), cfg.Env == "dev",
			cfg.UploadsDir, api.Options{
				Mailer:             mailer,
				PublicURL:          cfg.PublicURL,
				GoogleClientID:     cfg.GoogleClientID,
				GoogleClientSecret: cfg.GoogleClientSecret,
				BankDetails: domain.BankDetails{
					Recipient: cfg.BankRecipient, Bank: cfg.BankName, Account: cfg.BankAccount,
				},
				TrustedProxies: cfg.TrustedProxies,
				MailDailyLimit: cfg.MailDailyLimit,
			}, store.NewPoolCollector(pool)).Routes(),
		// Never run an HTTP server without timeouts: a client that sends
		// its request one byte per minute would otherwise hold a goroutine
		// and a connection open forever (slowloris attack).
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err // e.g. port already in use
	}
	// trusted_proxies is logged because an empty list behind a proxy breaks
	// nothing visibly: the login limiter just counts everyone as one visitor.
	logger.Info("server starting", "addr", cfg.Addr, "env", cfg.Env,
		"trusted_proxies", cfg.TrustedProxies)
	return serve(ctx, logger, srv, ln)
}

// serve answers requests on ln until ctx is cancelled, then shuts down
// gracefully. Separate from run so a test can drive it without a database.
func serve(ctx context.Context, logger *slog.Logger, srv *http.Server, ln net.Listener) error {
	// Serve blocks, so it runs in its own goroutine; this function keeps
	// going and waits for the shutdown signal below.
	serveErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done(): // one of shutdownSignals
	}

	// Stop accepting new connections, wait for in-flight requests to
	// finish, then give up and close hard. A fresh context on purpose: ctx
	// is already cancelled, so deriving from it would leave no time at all.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()

	logger.Info("shutting down", "grace_period", shutdownGrace.String())
	if err := srv.Shutdown(shutdownCtx); err != nil {
		_ = srv.Close()
		return err
	}
	logger.Info("server stopped cleanly")
	return nil
}
