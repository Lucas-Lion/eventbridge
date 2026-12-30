package postgres

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"

	"github.com/Lucas-Lion/eventbridge/internal/platform/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Open returns a verified connection pool. The caller owns its lifetime.
func Open(ctx context.Context, cfg config.Database) (*sql.DB, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	conn, err := connectionConfig(cfg)
	if err != nil {
		return nil, err
	}
	db := stdlib.OpenDB(*conn)
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	pingCtx, cancel := context.WithTimeout(ctx, cfg.PingTimeout)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		if pingCtx.Err() != nil {
			return nil, pingCtx.Err()
		}
		return nil, errors.New("postgres: connection check failed")
	}
	return db, nil
}

func connectionConfig(cfg config.Database) (*pgx.ConnConfig, error) {
	sslMode := "verify-full"
	env := os.Getenv("APP_ENV")
	if (env == "development" && cfg.Host == "postgres") || (env == "test" && cfg.Host == "postgres-test") {
		sslMode = "disable"
	}
	address := url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		RawQuery: "sslmode=" + sslMode,
	}
	conn, err := pgx.ParseConfig(address.String())
	if err != nil {
		return nil, errors.New("postgres: invalid connection settings")
	}
	conn.User = cfg.User
	conn.Password = cfg.Password
	conn.Database = cfg.Name
	conn.ConnectTimeout = cfg.PingTimeout
	conn.RuntimeParams["timezone"] = "UTC"
	return conn, nil
}
