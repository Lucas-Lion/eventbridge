package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func setValidEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "test")
	t.Setenv("APP_PORT", "8080")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("DB_HOST", "postgres")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_NAME", "testdb")
	t.Setenv("DB_USER", "db-user")
	t.Setenv("DB_PASSWORD", "test-marker-db")
	t.Setenv("DB_MAX_OPEN_CONNS", "10")
	t.Setenv("DB_MAX_IDLE_CONNS", "2")
	t.Setenv("DB_CONN_MAX_IDLE_TIME", "5m")
	t.Setenv("DB_CONN_MAX_LIFETIME", "30m")
	t.Setenv("DB_PING_TIMEOUT", "5s")
	t.Setenv("RABBITMQ_HOST", "rabbitmq")
	t.Setenv("RABBITMQ_PORT", "5672")
	t.Setenv("RABBITMQ_USER", "broker-user")
	t.Setenv("RABBITMQ_PASSWORD", "test-marker-broker")
}

func TestLoad(t *testing.T) {
	setValidEnvironment(t)
	got, err := Load()
	if err != nil {
		t.Fatal("Load rejected a valid environment")
	}
	want := Config{
		AppEnv:   "test",
		AppPort:  8080,
		LogLevel: "info",
		Database: Database{
			Host:            "postgres",
			Port:            5432,
			Name:            "testdb",
			User:            "db-user",
			Password:        "test-marker-db",
			MaxOpenConns:    10,
			MaxIdleConns:    2,
			ConnMaxIdleTime: 5 * time.Minute,
			ConnMaxLifetime: 30 * time.Minute,
			PingTimeout:     5 * time.Second,
		},
		RabbitMQ: RabbitMQ{
			Host:     "rabbitmq",
			Port:     5672,
			User:     "broker-user",
			Password: "test-marker-broker",
		},
	}
	if got != want {
		t.Fatal("Load returned unexpected configuration")
	}
}

func TestLoadMissingOrBlank(t *testing.T) {
	keys := []string{
		"APP_ENV", "APP_PORT", "LOG_LEVEL",
		"DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD",
		"RABBITMQ_HOST", "RABBITMQ_PORT", "RABBITMQ_USER", "RABBITMQ_PASSWORD",
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			setValidEnvironment(t)
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
			assertInvalidSetting(t, key)
			t.Setenv(key, "")
			assertInvalidSetting(t, key)
			t.Setenv(key, "  ")
			assertInvalidSetting(t, key)
		})
	}
}

func TestLoadInvalidPorts(t *testing.T) {
	for _, key := range []string{"APP_PORT", "DB_PORT", "RABBITMQ_PORT"} {
		t.Run(key, func(t *testing.T) {
			setValidEnvironment(t)
			for _, value := range []string{"test-marker-port", "-1", "0", "65536"} {
				t.Setenv(key, value)
				assertInvalidSetting(t, key)
			}
		})
	}
}

func TestLoadPortBoundaries(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("APP_PORT", "1")
	t.Setenv("DB_PORT", "65535")
	cfg, err := Load()
	if err != nil || cfg.AppPort != 1 || cfg.Database.Port != 65535 {
		t.Fatal("Load rejected valid port boundaries")
	}
}

func TestLoadDatabaseDefaults(t *testing.T) {
	setValidEnvironment(t)
	for _, key := range []string{
		"DB_MAX_OPEN_CONNS", "DB_MAX_IDLE_CONNS", "DB_CONN_MAX_IDLE_TIME",
		"DB_CONN_MAX_LIFETIME", "DB_PING_TIMEOUT", "APP_ENV", "RABBITMQ_PASSWORD",
	} {
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	db, err := LoadDatabase()
	if err != nil {
		t.Fatal("LoadDatabase rejected the original database settings")
	}
	if db.MaxOpenConns != 10 || db.MaxIdleConns != 2 || db.ConnMaxIdleTime != 5*time.Minute ||
		db.ConnMaxLifetime != 30*time.Minute || db.PingTimeout != 5*time.Second {
		t.Fatal("unexpected default pool settings")
	}
}

func TestLoadDatabaseOverrides(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("DB_MAX_OPEN_CONNS", "3")
	t.Setenv("DB_MAX_IDLE_CONNS", "0")
	t.Setenv("DB_CONN_MAX_IDLE_TIME", "1m")
	t.Setenv("DB_CONN_MAX_LIFETIME", "10m")
	t.Setenv("DB_PING_TIMEOUT", "750ms")
	db, err := LoadDatabase()
	if err != nil || db.MaxOpenConns != 3 || db.MaxIdleConns != 0 ||
		db.ConnMaxIdleTime != time.Minute || db.ConnMaxLifetime != 10*time.Minute ||
		db.PingTimeout != 750*time.Millisecond {
		t.Fatal("pool overrides were not applied")
	}
}

func TestLoadInvalidPoolSettings(t *testing.T) {
	cases := []struct {
		key   string
		value string
	}{
		{"DB_MAX_OPEN_CONNS", "0"},
		{"DB_MAX_OPEN_CONNS", "-1"},
		{"DB_MAX_OPEN_CONNS", "test-marker-count"},
		{"DB_MAX_IDLE_CONNS", "-1"},
		{"DB_MAX_IDLE_CONNS", "11"},
		{"DB_MAX_IDLE_CONNS", ""},
		{"DB_CONN_MAX_IDLE_TIME", "0s"},
		{"DB_CONN_MAX_LIFETIME", "-1m"},
		{"DB_PING_TIMEOUT", "test-marker-timeout"},
		{"DB_PING_TIMEOUT", ""},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			setValidEnvironment(t)
			t.Setenv(tc.key, tc.value)
			assertInvalidSetting(t, tc.key)
		})
	}
}

func assertInvalidSetting(t *testing.T, key string) {
	t.Helper()
	cfg, err := Load()
	if err == nil || !strings.HasPrefix(err.Error(), key+" ") {
		t.Fatalf("expected a validation error for %s", key)
	}
	if strings.Contains(err.Error(), "test-marker-") {
		t.Fatal("validation error exposed an environment value")
	}
	if cfg != (Config{}) {
		t.Fatal("Load returned partial configuration on failure")
	}
}
