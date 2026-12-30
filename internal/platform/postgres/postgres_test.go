package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Lucas-Lion/eventbridge/internal/platform/config"
)

func testSettings() config.Database {
	return config.Database{
		Host:            "postgres-test",
		Port:            5432,
		Name:            "eventbridge_test",
		User:            "eventbridge_test",
		Password:        "test-marker-@:/?#%",
		MaxOpenConns:    4,
		MaxIdleConns:    1,
		ConnMaxIdleTime: time.Minute,
		ConnMaxLifetime: 10 * time.Minute,
		PingTimeout:     time.Second,
	}
}

func TestConnectionConfig(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	cfg := testSettings()
	conn, err := connectionConfig(cfg)
	if err != nil {
		t.Fatal("could not prepare connection settings")
	}
	if conn.Password != cfg.Password || conn.User != cfg.User || conn.Database != cfg.Name ||
		conn.Host != cfg.Host || conn.Port != uint16(cfg.Port) || conn.RuntimeParams["timezone"] != "UTC" {
		t.Fatal("connection settings were not preserved")
	}
	if strings.Contains(conn.ConnString(), "test-marker") {
		t.Fatal("connection string contains the password")
	}
}

func TestConnectionVerifiesTLSOutsideLocalCompose(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	cfg := testSettings()
	cfg.Host = "postgres"
	conn, err := connectionConfig(cfg)
	if err != nil || conn.TLSConfig == nil || conn.TLSConfig.InsecureSkipVerify || conn.TLSConfig.ServerName != cfg.Host {
		t.Fatal("expected verified TLS outside local Compose")
	}
}

func TestOpenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	db, err := Open(ctx, testSettings())
	if db != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("Open must respect cancellation and return no pool")
	}
}

func TestOpenInvalidConfig(t *testing.T) {
	cfg := testSettings()
	cfg.MaxOpenConns = 0
	db, err := Open(t.Context(), cfg)
	if db != nil || err == nil || !strings.Contains(err.Error(), "DB_MAX_OPEN_CONNS") {
		t.Fatal("Open must reject invalid pool settings before connecting")
	}
}

func TestMigrationTargetGuard(t *testing.T) {
	const runID = "1234567890abcdef1234567890abcdef"
	for _, tc := range []struct {
		name string
		env  string
		id   string
		host string
		user string
	}{
		{"development", "development", runID, "postgres-test", "eventbridge_test"},
		{"missing run ID", "test", "", "postgres-test", "eventbridge_test"},
		{"invalid run ID", "test", "invalid", "postgres-test", "eventbridge_test"},
		{"wrong host", "test", runID, "postgres", "eventbridge_test"},
		{"wrong user", "test", runID, "postgres-test", "eventbridge"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_ENV", tc.env)
			t.Setenv("EVENTBRIDGE_TEST_RUN_ID", tc.id)
			cfg := testSettings()
			cfg.Host, cfg.User = tc.host, tc.user
			_, err := Migrate(t.Context(), cfg, "down")
			if !errors.Is(err, ErrUnsafeTarget) {
				t.Fatal("unsafe rollback target was not rejected")
			}
		})
	}
}
