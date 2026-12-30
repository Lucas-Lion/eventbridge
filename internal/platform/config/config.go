package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv   string
	AppPort  int
	LogLevel string
	Database Database
	RabbitMQ RabbitMQ
}

type Database struct {
	Host     string
	Port     int
	Name     string
	User     string
	Password string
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
		{"DB_HOST", &cfg.Database.Host},
		{"DB_NAME", &cfg.Database.Name},
		{"DB_USER", &cfg.Database.User},
		{"DB_PASSWORD", &cfg.Database.Password},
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
		{"DB_PORT", &cfg.Database.Port},
		{"RABBITMQ_PORT", &cfg.RabbitMQ.Port},
	}
	for _, field := range ports {
		port, err := parsePort(field.name)
		if err != nil {
			return Config{}, err
		}
		*field.target = port
	}
	return cfg, nil
}

func parsePort(name string) (int, error) {
	port, err := strconv.Atoi(os.Getenv(name))
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("%s must be an integer between 1 and 65535", name)
	}
	return port, nil
}
