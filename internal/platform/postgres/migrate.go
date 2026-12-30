package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"regexp"

	"github.com/Lucas-Lion/eventbridge/internal/platform/config"
	"github.com/Lucas-Lion/eventbridge/migrations"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrUnsafeTarget   = errors.New("postgres: migration target is not an isolated integration database")
	ErrDirtyMigration = errors.New("postgres: dirty migration state; inspect the database before retrying")
	testRunID         = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

type MigrationStatus struct {
	Version  int
	Dirty    bool
	NoChange bool
}

// Migrate uses a dedicated pool because the migration driver closes it.
func Migrate(ctx context.Context, cfg config.Database, action string) (MigrationStatus, error) {
	if action != "up" && action != "down" && action != "version" {
		return MigrationStatus{}, errors.New("postgres: expected up, down or version")
	}
	runID, err := migrationRunID(cfg, action)
	if err != nil {
		return MigrationStatus{}, err
	}
	db, err := Open(ctx, cfg)
	if err != nil {
		return MigrationStatus{}, err
	}
	if runID != "" {
		if err := verifyTestDatabase(ctx, db, runID); err != nil {
			db.Close()
			return MigrationStatus{}, err
		}
	}
	if action == "version" {
		defer db.Close()
		return readVersion(ctx, db)
	}

	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		db.Close()
		return MigrationStatus{}, errors.New("postgres: failed to read embedded migrations")
	}
	driver, err := pgxmigrate.WithInstance(db, &pgxmigrate.Config{SchemaName: "public"})
	if err != nil {
		source.Close()
		db.Close()
		return MigrationStatus{}, errors.New("postgres: failed to initialize migrations")
	}
	runner, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	if err != nil {
		source.Close()
		driver.Close()
		return MigrationStatus{}, errors.New("postgres: failed to create migration runner")
	}
	defer runner.Close()

	switch action {
	case "up":
		err = runner.Up()
	case "down":
		err = runner.Steps(-1)
	}
	noChange := errors.Is(err, migrate.ErrNoChange)
	if err != nil && !noChange {
		var dirty migrate.ErrDirty
		if errors.As(err, &dirty) {
			return MigrationStatus{}, fmt.Errorf("%w (version %d)", ErrDirtyMigration, dirty.Version)
		}
		return MigrationStatus{}, errors.New("postgres: migration failed; inspect version and dirty state")
	}

	version, dirty, err := driver.Version()
	if err != nil {
		return MigrationStatus{}, errors.New("postgres: failed to read migration state")
	}
	return MigrationStatus{Version: version, Dirty: dirty, NoChange: noChange}, nil
}

// Query the metadata directly so version never creates a table or hides a dirty -1.
func readVersion(ctx context.Context, db *sql.DB) (MigrationStatus, error) {
	var status MigrationStatus
	err := db.QueryRowContext(ctx, "SELECT version, dirty FROM public.schema_migrations").Scan(&status.Version, &status.Dirty)
	var pgErr *pgconn.PgError
	if errors.Is(err, sql.ErrNoRows) || (errors.As(err, &pgErr) && pgErr.Code == "42P01") {
		return MigrationStatus{Version: database.NilVersion}, nil
	}
	if err != nil {
		return MigrationStatus{}, errors.New("postgres: failed to read migration state")
	}
	return status, nil
}

func migrationRunID(cfg config.Database, action string) (string, error) {
	runID := os.Getenv("EVENTBRIDGE_TEST_RUN_ID")
	if os.Getenv("APP_ENV") != "test" {
		if action == "down" || runID != "" || cfg.Host == "postgres-test" || cfg.Name == "eventbridge_test" {
			return "", ErrUnsafeTarget
		}
		return "", nil
	}
	if cfg.Host != "postgres-test" || cfg.Port != 5432 || cfg.Name != "eventbridge_test" ||
		cfg.User != "eventbridge_test" || !testRunID.MatchString(runID) {
		return "", ErrUnsafeTarget
	}
	return runID, nil
}

func verifyTestDatabase(ctx context.Context, db *sql.DB, runID string) error {
	var matches bool
	err := db.QueryRowContext(ctx, `
		SELECT current_database() = 'eventbridge_test'
			AND current_user = 'eventbridge_test'
			AND current_setting('eventbridge.test_run_id', true) IS NOT DISTINCT FROM $1
	`, runID).Scan(&matches)
	if err != nil || !matches {
		return ErrUnsafeTarget
	}
	return nil
}
