package store_test

import (
	"context"
	"io/fs"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/Nerses01/Mountain_Breath/backend/internal/store"
	"github.com/Nerses01/Mountain_Breath/backend/migrations"
)

// emptyDatabase creates a database of its own inside the shared container:
// these tests move the schema around, which the other tests must not see.
func emptyDatabase(t *testing.T) (dsn string, conn *pgx.Conn) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test (needs Docker)")
	}
	ctx := context.Background()
	name := "mig_" + strings.ToLower(strings.TrimPrefix(t.Name(), "TestMigrate_"))
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := testPool.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(testPool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	conn, err = pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close(ctx)
		if _, err := testPool.Exec(ctx, "DROP DATABASE "+ident); err != nil {
			t.Errorf("dropping %s: %v (did Migrate leave a connection open?)", name, err)
		}
	})
	return u.String(), conn
}

func schemaVersion(t *testing.T, conn *pgx.Conn) (version int, dirty bool) {
	t.Helper()
	if err := conn.QueryRow(context.Background(),
		`SELECT version, dirty FROM schema_migrations`).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}
	return version, dirty
}

func setSchemaVersion(t *testing.T, conn *pgx.Conn, version int, dirty bool) {
	t.Helper()
	if _, err := conn.Exec(context.Background(),
		`UPDATE schema_migrations SET version = $1, dirty = $2`, version, dirty); err != nil {
		t.Fatal(err)
	}
}

// files builds a release's migrations, one SQL text per version from 1 up.
func files(sql ...string) fs.FS {
	m := fstest.MapFS{}
	for i, text := range sql {
		m["00000"+string(rune('1'+i))+"_step.up.sql"] = &fstest.MapFile{Data: []byte(text)}
	}
	return m
}

var quiet = slog.New(slog.DiscardHandler)

func TestMigrate_EmptyThenAgain(t *testing.T) {
	dsn, conn := emptyDatabase(t)
	// Twice: a Pod that restarts runs it again, and must find nothing to do.
	for i := range 2 {
		if err := store.Migrate(quiet, dsn, migrations.FS); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	if v, dirty := schemaVersion(t, conn); v < 28 || dirty {
		t.Errorf("version %d dirty %v, want at least 28 and clean", v, dirty)
	}
}

// The rollback: an older release starts on a database that a newer one has
// already migrated, or failed to. Neither may stop it from starting.
func TestMigrate_OlderReleaseStartsOnNewerDatabase(t *testing.T) {
	dsn, conn := emptyDatabase(t)
	old := files(`CREATE TABLE a (id int)`)
	if err := store.Migrate(quiet, dsn, old); err != nil {
		t.Fatal(err)
	}
	for _, dirty := range []bool{false, true} {
		setSchemaVersion(t, conn, 2, dirty)
		if err := store.Migrate(quiet, dsn, old); err != nil {
			t.Errorf("dirty=%v: the older release was blocked: %v", dirty, err)
		}
		if v, d := schemaVersion(t, conn); v != 2 || d != dirty {
			t.Errorf("dirty=%v: the older release changed the mark to %d/%v", dirty, v, d)
		}
	}
}

// What a failed migration leaves behind: its mark and nothing else, because
// each file runs as one transaction. Migrate relies on that when it lets an
// older release start on a dirty database.
func TestMigrate_FailureLeavesOnlyTheMark(t *testing.T) {
	dsn, conn := emptyDatabase(t)
	good := `CREATE TABLE a (id int)`
	broken := `CREATE TABLE b (id int); ALTER TABLE no_such_table ADD x int;`

	if err := store.Migrate(quiet, dsn, files(good, broken)); err == nil {
		t.Fatal("a broken migration reported success")
	}
	if v, dirty := schemaVersion(t, conn); v != 2 || !dirty {
		t.Errorf("mark is %d/%v, want 2/dirty", v, dirty)
	}
	var b *string
	if err := conn.QueryRow(context.Background(), `SELECT to_regclass('b')::text`).Scan(&b); err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Error("table b survived the failed migration: the file did not run as one transaction")
	}

	// The same release must keep failing, loudly, until a person decides.
	err := store.Migrate(quiet, dsn, files(good, broken))
	if err == nil || !strings.Contains(err.Error(), "dirty") {
		t.Errorf("second run: err = %v, want one explaining the dirty mark", err)
	}
	// The release before it still starts.
	if err := store.Migrate(quiet, dsn, files(good)); err != nil {
		t.Errorf("rollback after a failed migration is blocked: %v", err)
	}
}

// Several Pods run the same init container at the same moment.
func TestMigrate_ConcurrentRunsAllSucceed(t *testing.T) {
	dsn, conn := emptyDatabase(t)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if err := store.Migrate(quiet, dsn, migrations.FS); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if v, dirty := schemaVersion(t, conn); v < 28 || dirty {
		t.Errorf("version %d dirty %v after five concurrent runs", v, dirty)
	}
}
