//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Lucas-Lion/eventbridge/internal/platform/config"
	"github.com/Lucas-Lion/eventbridge/internal/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func testDatabase(t *testing.T) config.Database {
	t.Helper()
	cfg, err := config.LoadDatabase()
	if err != nil || os.Getenv("APP_ENV") != "test" || os.Getenv("EVENTBRIDGE_TEST_RUN_ID") == "" ||
		cfg.Host != "postgres-test" || cfg.Name != "eventbridge_test" || cfg.User != "eventbridge_test" {
		t.Fatal("integration requires the disposable Compose database")
	}
	return cfg
}

func openDatabase(t *testing.T, cfg config.Database) *sql.DB {
	t.Helper()
	db, err := postgres.Open(t.Context(), cfg)
	if err != nil {
		t.Fatal("could not connect to the integration database")
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestConnectionPool(t *testing.T) {
	cfg := testDatabase(t)
	cfg.MaxOpenConns, cfg.MaxIdleConns = 1, 1
	db := openDatabase(t, cfg)
	if db.Stats().MaxOpenConnections != 1 {
		t.Fatal("pool did not apply the connection limit")
	}
	var timezone string
	if err := db.QueryRowContext(t.Context(), "SHOW timezone").Scan(&timezone); err != nil || timezone != "UTC" {
		t.Fatal("expected a UTC session")
	}
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal("failed to reserve the only connection")
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := db.PingContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("PingContext did not respect the deadline while the pool was full")
	}
}

func TestInvalidPassword(t *testing.T) {
	cfg := testDatabase(t)
	cfg.Password = "invalid-test-marker-@:/?#"
	db, err := postgres.Open(t.Context(), cfg)
	if db != nil || err == nil || strings.Contains(err.Error(), "test-marker") ||
		strings.Contains(err.Error(), "postgres://") || strings.Contains(err.Error(), cfg.User) {
		t.Fatal("invalid credentials must fail without exposing connection details")
	}
}

func TestMigrationCycle(t *testing.T) {
	cfg := testDatabase(t)
	db := openDatabase(t, cfg)
	expectMigration(t, cfg, "version", postgres.MigrationStatus{Version: -1})
	var metadataMissing bool
	if err := db.QueryRowContext(t.Context(), "SELECT to_regclass('public.schema_migrations') IS NULL").Scan(&metadataMissing); err != nil || !metadataMissing {
		t.Fatal("version must leave a fresh database unchanged")
	}
	expectMigration(t, cfg, "up", postgres.MigrationStatus{Version: 1})
	expectMigration(t, cfg, "up", postgres.MigrationStatus{Version: 1, NoChange: true})
	expectMigration(t, cfg, "version", postgres.MigrationStatus{Version: 1})

	t.Run("columns", func(t *testing.T) { checkUserColumns(t, db) })
	t.Run("constraints", func(t *testing.T) { checkUserConstraints(t, db) })
	t.Run("mismatched run ID", func(t *testing.T) {
		t.Setenv("EVENTBRIDGE_TEST_RUN_ID", strings.Repeat("0", 32))
		for _, action := range []string{"up", "down"} {
			if _, err := postgres.Migrate(t.Context(), cfg, action); !errors.Is(err, postgres.ErrUnsafeTarget) {
				t.Fatal("database did not match the integration run")
			}
		}
	})

	expectMigration(t, cfg, "down", postgres.MigrationStatus{Version: -1})
	var removed bool
	if err := db.QueryRowContext(t.Context(), "SELECT to_regclass('public.users') IS NULL").Scan(&removed); err != nil || !removed {
		t.Fatal("down did not remove the empty users table")
	}
	expectMigration(t, cfg, "version", postgres.MigrationStatus{Version: -1})
	expectMigration(t, cfg, "up", postgres.MigrationStatus{Version: 1})
	t.Run("nonempty rollback", func(t *testing.T) { checkDirtyRollback(t, db, cfg) })
}

func expectMigration(t *testing.T, cfg config.Database, action string, want postgres.MigrationStatus) {
	t.Helper()
	status, err := postgres.Migrate(t.Context(), cfg, action)
	if err != nil || status != want {
		t.Fatalf("%s failed or returned an unexpected migration state", action)
	}
	t.Logf("%s version=%d dirty=%t no_change=%t", action, status.Version, status.Dirty, status.NoChange)
}

func checkUserColumns(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `
		SELECT column_name, data_type, is_nullable
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'users'
		ORDER BY ordinal_position
	`)
	if err != nil {
		t.Fatal("failed to read users columns")
	}
	defer rows.Close()
	columns := []struct{ name, dataType string }{
		{"id", "uuid"},
		{"name", "text"},
		{"email_normalized", "text"},
		{"password_hash", "text"},
		{"active", "boolean"},
		{"created_at", "timestamp with time zone"},
		{"updated_at", "timestamp with time zone"},
	}
	for _, column := range columns {
		var name, dataType, nullable string
		if !rows.Next() || rows.Scan(&name, &dataType, &nullable) != nil ||
			name != column.name || dataType != column.dataType || nullable != "NO" {
			t.Fatalf("unexpected definition of users.%s", column.name)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("unexpected additional columns or read error")
	}
	t.Log("users: seven required columns with the expected types")
}

const insertUser = `
	INSERT INTO public.users (id, name, email_normalized, password_hash)
	VALUES ('00000000-0000-0000-0000-000000000001', 'Example', 'one@example.invalid', 'fixture')
`

func checkUserConstraints(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, tc := range []struct {
		name       string
		statement  string
		code       string
		constraint string
	}{
		{"primary key", `INSERT INTO public.users (id, name, email_normalized, password_hash)
			VALUES ('00000000-0000-0000-0000-000000000001', 'Other', 'two@example.invalid', 'fixture')`, "23505", "users_pkey"},
		{"email uniqueness", `INSERT INTO public.users (id, name, email_normalized, password_hash)
			VALUES ('00000000-0000-0000-0000-000000000002', 'Other', 'one@example.invalid', 'fixture')`, "23505", "users_email_normalized_key"},
		{"required name", "UPDATE public.users SET name = NULL", "23502", ""},
		{"invalid UUID", "UPDATE public.users SET id = 'invalid'", "22P02", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.BeginTx(t.Context(), nil)
			if err != nil {
				t.Fatal("failed to open fixture transaction")
			}
			defer tx.Rollback()
			var active bool
			var created, updated time.Time
			err = tx.QueryRowContext(t.Context(), insertUser+" RETURNING active, created_at, updated_at").Scan(&active, &created, &updated)
			if err != nil || !active || created.IsZero() || !updated.Equal(created) {
				t.Fatal("users defaults were not applied")
			}
			_, err = tx.ExecContext(t.Context(), tc.statement)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code || pgErr.ConstraintName != tc.constraint {
				t.Fatal("expected constraint violation was not detected")
			}
			t.Logf("SQLSTATE %s %s", pgErr.Code, pgErr.ConstraintName)
		})
	}
}

func checkDirtyRollback(t *testing.T, db *sql.DB, cfg config.Database) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), insertUser); err != nil {
		t.Fatal("failed to insert rollback fixture")
	}
	if _, err := postgres.Migrate(t.Context(), cfg, "down"); err == nil {
		t.Fatal("down accepted a nonempty users table")
	}
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM public.users").Scan(&count); err != nil || count != 1 {
		t.Fatal("failed rollback did not preserve the fixture")
	}
	t.Log("down rejected a nonempty users table and preserved the row")
	expectMigration(t, cfg, "version", postgres.MigrationStatus{Version: -1, Dirty: true})
	for _, action := range []string{"up", "down"} {
		if _, err := postgres.Migrate(t.Context(), cfg, action); !errors.Is(err, postgres.ErrDirtyMigration) {
			t.Fatal("dirty state did not prevent further migrations")
		}
	}
	expectMigration(t, cfg, "version", postgres.MigrationStatus{Version: -1, Dirty: true})
}
