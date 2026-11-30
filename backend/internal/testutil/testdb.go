// Package testutil provides a disposable Postgres schema for HTTP tests.
package testutil

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kraven_pedra/casa-rotinas/internal/database"
)

// DefaultURL is used when TEST_DATABASE_URL is unset.
const DefaultURL = "postgres://casa:casa@localhost:5432/casa_test?sslmode=disable"

// URL returns the test database connection string.
func URL() string {
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v
	}
	return DefaultURL
}

// Pool returns a pool pointing at an empty, fully migrated database. The test
// is skipped when Postgres is not reachable, so `go test` still works offline.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := URL()
	ensureDatabase(t, url)

	pool, err := database.Open(context.Background(), url)
	if err != nil {
		t.Skipf("postgres unavailable at %s: %v", url, err)
	}
	t.Cleanup(pool.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public"); err != nil {
		t.Fatalf("reset schema: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := database.Migrate(url, logger); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	return pool
}

func ensureDatabase(t *testing.T, url string) {
	t.Helper()

	adminCfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse test database url: %v", err)
	}
	target := adminCfg.Database
	adminCfg.Database = "postgres"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := pgx.ConnectConfig(ctx, adminCfg)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	var exists bool
	if err := conn.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", target,
	).Scan(&exists); err != nil {
		t.Fatalf("check database existence: %v", err)
	}

	if !exists {
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{target}.Sanitize()); err != nil {
			t.Fatalf("create test database: %v", err)
		}
	}
}
