package store_test

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Nerses01/Mountain_Breath/backend/internal/store"
	"github.com/Nerses01/Mountain_Breath/backend/migrations"
)

// testPool is shared by all tests in this package. TestMain starts ONE
// throwaway Postgres container, migrates it, runs every test, then kills it.
var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	// TestMain runs before the testing framework parses flags — parse them
	// ourselves so testing.Short() is usable here.
	flag.Parse()

	// `go test -short ./...` skips the Docker-dependent setup entirely.
	if testing.Short() {
		os.Exit(m.Run())
	}

	ctx := context.Background()

	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("mb_test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Fatalf("starting postgres container: %v", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Fatalf("connection string: %v", err)
	}

	// The production path, not a copy of it: the test schema is BY
	// CONSTRUCTION the one `api migrate` gives dev and prod.
	if err := store.Migrate(slog.New(slog.DiscardHandler), dsn, migrations.FS); err != nil {
		log.Fatalf("migrating test db: %v", err)
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("connecting pool: %v", err)
	}

	code := m.Run()

	testPool.Close()
	timeout := 10 * time.Second
	_ = container.Stop(ctx, &timeout)
	os.Exit(code)
}

// resetDB wipes all data between tests (schema stays). RESTART IDENTITY
// makes generated ids predictable again.
func resetDB(t *testing.T) {
	t.Helper()
	// promo_codes, newsletter_subscribers, mail_sends and attempt_windows
	// are listed explicitly: every other E7/E8/E9 table hangs off users,
	// orders, products or promo_codes and is caught by CASCADE, but these
	// four reference nothing here and would leak between tests.
	_, err := testPool.Exec(context.Background(), `
		TRUNCATE cart_items, order_items, orders, sessions, users,
		         product_variants, products, categories, promo_codes,
		         newsletter_subscribers, mail_sends, attempt_windows
		RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("resetting db: %v", err)
	}
}
