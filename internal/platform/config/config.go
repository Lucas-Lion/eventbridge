package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv   string
	AppPort  int
	LogLevel string
	Database Database
	RabbitMQ RabbitMQ
}

type Database struct {
	Host            string
	Port            int
	Name            string
	User            string
	Password        string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxIdleTime time.Duration
	ConnMaxLifetime time.Duration
	PingTimeout     time.Duration
}

type RabbitMQ struct {
	Host     string
	Port     int
	User     string
	Password string
}

// Load reads the process environment and reports invalid settings by name.
func Load() (Config, error) {
	var cfg Config
	required := []struct {
		name   string
		target *string
	}{
		{"APP_ENV", &cfg.AppEnv},
		{"LOG_LEVEL", &cfg.LogLevel},
		{"RABBITMQ_HOST", &cfg.RabbitMQ.Host},
		{"RABBITMQ_USER", &cfg.RabbitMQ.User},
		{"RABBITMQ_PASSWORD", &cfg.RabbitMQ.Password},
	}
	for _, field := range required {
		value := os.Getenv(field.name)
		if strings.TrimSpace(value) == "" {
			return Config{}, fmt.Errorf("%s is required", field.name)
		}
		*field.target = value
	}

	ports := []struct {
		name   string
		target *int
	}{
		{"APP_PORT", &cfg.AppPort},
		{"RABBITMQ_PORT", &cfg.RabbitMQ.Port},
	}
	for _, field := range ports {
		port, err := parsePort(field.name)
		if err != nil {
			return Config{}, err
		}
		*field.target = port
	}

	database, err := LoadDatabase()
	if err != nil {
		return Config{}, err
	}
	cfg.Database = database
	return cfg, nil
}

// LoadDatabase reads only the settings needed to connect to PostgreSQL.
func LoadDatabase() (Database, error) {
	db := Database{
		Host:            os.Getenv("DB_HOST"),
		Name:            os.Getenv("DB_NAME"),
		User:            os.Getenv("DB_USER"),
		Password:        os.Getenv("DB_PASSWORD"),
		MaxOpenConns:    10,
		MaxIdleConns:    2,
		ConnMaxIdleTime: 5 * time.Minute,
		ConnMaxLifetime: 30 * time.Minute,
		PingTimeout:     5 * time.Second,
	}
	port, err := parsePort("DB_PORT")
	if err != nil {
		return Database{}, err
	}
	db.Port = port

	limits := []struct {
		name   string
		target *int
	}{
		{"DB_MAX_OPEN_CONNS", &db.MaxOpenConns},
		{"DB_MAX_IDLE_CONNS", &db.MaxIdleConns},
	}
	for _, field := range limits {
		raw, ok := os.LookupEnv(field.name)
		if !ok {
			continue
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			return Database{}, fmt.Errorf("%s must be an integer", field.name)
		}
		*field.target = value
	}

	durations := []struct {
		name   string
		target *time.Duration
	}{
		{"DB_CONN_MAX_IDLE_TIME", &db.ConnMaxIdleTime},
		{"DB_CONN_MAX_LIFETIME", &db.ConnMaxLifetime},
		{"DB_PING_TIMEOUT", &db.PingTimeout},
	}
	for _, field := range durations {
		raw, ok := os.LookupEnv(field.name)
		if !ok {
			continue
		}
		value, err := time.ParseDuration(raw)
		if err != nil || value <= 0 {
			return Database{}, fmt.Errorf("%s must be a positive duration", field.name)
		}
		*field.target = value
	}

	if err := db.Validate(); err != nil {
		return Database{}, err
	}
	return db, nil
}

func (db Database) Validate() error {
	required := []struct {
		name  string
		value string
	}{
		{"DB_HOST", db.Host},
		{"DB_NAME", db.Name},
		{"DB_USER", db.User},
		{"DB_PASSWORD", db.Password},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("%s is required", field.name)
		}
	}
	if db.Port < 1 || db.Port > 65535 {
		return fmt.Errorf("DB_PORT must be between 1 and 65535")
	}
	if db.MaxOpenConns < 1 {
		return fmt.Errorf("DB_MAX_OPEN_CONNS must be positive")
	}
	if db.MaxIdleConns < 0 || db.MaxIdleConns > db.MaxOpenConns {
		return fmt.Errorf("DB_MAX_IDLE_CONNS must be between zero and DB_MAX_OPEN_CONNS")
	}
	if db.ConnMaxIdleTime <= 0 || db.ConnMaxLifetime <= 0 || db.PingTimeout <= 0 {
		return fmt.Errorf("database timeouts must be positive")
	}
	return nil
}

func parsePort(name string) (int, error) {
	port, err := strconv.Atoi(os.Getenv(name))
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("%s must be an integer between 1 and 65535", name)
	}
	return port, nil
}
