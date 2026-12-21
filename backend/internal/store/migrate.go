package store

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the "pgx5" scheme
	"github.com/golang-migrate/migrate/v4/source"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// Migrate brings the database at dsn up to the newest schema in files. It is
// what `api migrate` runs before the API starts: the init container in
// Kubernetes, the one-shot migrate service in Compose (decision #116).
//
// Safe to run from several processes at once: golang-migrate takes a
// Postgres advisory lock, a mutex that lives in the database. The winner
// migrates, the others wait and then find nothing to do.
//
// A database NEWER than this binary is a success, not an error. That is a
// rollback: the old release starts again after the new one has migrated.
// The stock tool fails there ("no migration found for version 29"), and a
// failing init container would block the very rollback it runs in. Old code
// works on a newer schema only if nothing it reads was removed: "expand,
// then contract", PLAN_KUBERNETES K4.
func Migrate(log *slog.Logger, dsn string, files fs.FS) error {
	src, err := iofs.New(files, ".")
	if err != nil {
		return fmt.Errorf("reading migrations: %w", err)
	}
	newest, err := newestVersion(src)
	if err != nil {
		return fmt.Errorf("finding the newest migration: %w", err)
	}

	_, rest, ok := strings.Cut(dsn, "://")
	if !ok {
		return errors.New("the database address must look like postgres://user@host/name")
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, "pgx5://"+rest)
	if err != nil {
		return fmt.Errorf("connecting to migrate: %w", err)
	}
	defer func() { _, _ = m.Close() }()

	current, dirty, err := m.Version()
	if err != nil && !errors.Is(err, migrate.ErrNilVersion) { // nil version = empty database
		return fmt.Errorf("reading the schema version: %w", err)
	}
	if current > newest {
		// Even when dirty, i.e. when the newer release's migration failed.
		// That is the likeliest reason to be rolling back at all, and each
		// file runs as one transaction, so the failed one left nothing
		// behind but its mark.
		log.Warn("database is newer than this release, leaving it as it is",
			"database", current, "release", newest, "dirty", dirty)
		return nil
	}
	if dirty {
		return fmt.Errorf("migration %d failed earlier and is marked dirty: fix its SQL, then set "+
			"schema_migrations back to the version before it (dirty = false)", current)
	}

	switch err := m.Up(); {
	case errors.Is(err, migrate.ErrNoChange):
		log.Info("schema is up to date", "version", newest)
	case err != nil:
		return fmt.Errorf("applying migrations: %w", err)
	default:
		log.Info("schema migrated", "from", current, "to", newest)
	}
	return nil
}

// newestVersion walks the source to its last migration. The driver offers
// only First and Next, and says "no more" with fs.ErrNotExist.
func newestVersion(src source.Driver) (uint, error) {
	v, err := src.First()
	if err != nil {
		return 0, err
	}
	for {
		next, err := src.Next(v)
		if errors.Is(err, fs.ErrNotExist) {
			return v, nil
		}
		if err != nil {
			return 0, err
		}
		v = next
	}
}
