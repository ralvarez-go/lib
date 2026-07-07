package testhelper

import (
	"context"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DBConnectTimeout is the maximum time to wait for database connection.
	DBConnectTimeout = 10 * time.Second
	// DBOperationTimeout is the maximum time to wait for database operations (truncate, acquire).
	DBOperationTimeout = 5 * time.Second
)

// DBConfig holds test database configuration
type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
}

// GetDBConfig returns test database configuration from environment or defaults
func GetDBConfig() DBConfig {
	return DBConfig{
		Host:     getEnv("DB_HOST", "localhost"),
		Port:     getEnv("DB_PORT", "5433"),
		User:     getEnv("DB_USER", "testuser"),
		Password: getEnv("DB_PASSWORD", "testpass"),
		Database: getEnv("DB_NAME", "webpush_test"),
	}
}

// ConnectDB connects to the test database
func ConnectDB(t *testing.T, cfg DBConfig) *pgxpool.Pool {
	t.Helper()

	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s/%s?sslmode=disable",
		cfg.User,
		cfg.Password,
		net.JoinHostPort(cfg.Host, cfg.Port),
		cfg.Database,
	)

	ctx, cancel := context.WithTimeout(context.Background(), DBConnectTimeout)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("failed to create pool: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("failed to ping database: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
	})

	return pool
}

// TruncateTables removes all data from tables but keeps schema intact
func TruncateTables(t *testing.T, pool *pgxpool.Pool, tables []string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), DBOperationTimeout)
	defer cancel()

	for _, table := range tables {
		if _, err := pool.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE %s CASCADE", table)); err != nil {
			t.Fatalf("failed to truncate table %s: %v", table, err)
		}
	}
}

// GetConnection returns a single connection from the pool
func GetConnection(t *testing.T, pool *pgxpool.Pool) *pgx.Conn {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), DBOperationTimeout)
	defer cancel()

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("failed to acquire connection: %v", err)
	}

	t.Cleanup(func() {
		conn.Release()
	})

	return conn.Conn()
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
