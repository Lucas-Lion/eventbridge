package config

import (
	"os"
	"strings"
	"testing"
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
			Host:     "postgres",
			Port:     5432,
			Name:     "testdb",
			User:     "db-user",
			Password: "test-marker-db",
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
