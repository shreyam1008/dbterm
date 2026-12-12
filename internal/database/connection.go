package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	"github.com/shreyam1008/dbterm/internal/config"
	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"
)

// Connect opens a database connection, verifies it, and configures a small pool.
func Connect(cfg *config.ConnectionConfig) (*sql.DB, error) {
	return ConnectContext(context.Background(), cfg)
}

// ConnectContext bounds the connection check by both the caller's context and
// the normal connection timeout.
func ConnectContext(ctx context.Context, cfg *config.ConnectionConfig) (*sql.DB, error) {
	if cfg.Type == config.DuckDB {
		return openDuckDB(ctx, cfg.FilePath)
	}
	driver := cfg.DriverName()
	connStr := cfg.BuildConnString()
	if cfg.Type == config.SQLite && cfg.ReadOnly {
		var err error
		connStr, err = SQLiteReadOnlyDSN(cfg.FilePath)
		if err != nil {
			return nil, err
		}
	}

	if driver == "" || connStr == "" {
		return nil, fmt.Errorf("unsupported database type: %q — supported: postgresql, mysql, sqlite, turso, d1", cfg.Type)
	}

	db, err := sql.Open(driver, connStr)
	if err != nil {
		return nil, fmt.Errorf("could not open %s connection: %w", cfg.TypeLabel(), err)
	}

	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(90 * time.Second)
	db.SetConnMaxLifetime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := CheckConnection(pingCtx, db, cfg.Type); err != nil {
		db.Close()
		if cfg.Host == "" {
			return nil, fmt.Errorf("could not reach %s: %w", cfg.TypeLabel(), err)
		}
		return nil, fmt.Errorf("could not reach %s at %s: %w", cfg.TypeLabel(), cfg.Host, err)
	}

	return db, nil
}

// CheckConnection verifies the database, not just the driver's constructor.
// The HTTP libSQL client does not implement database/sql/driver.Pinger, and
// SQLite can open a non-database file successfully until its first schema read.
func CheckConnection(ctx context.Context, db *sql.DB, engine config.DBType) error {
	var value int
	switch engine {
	case config.Turso:
		return db.QueryRowContext(ctx, "SELECT 1").Scan(&value)
	case config.SQLite:
		return db.QueryRowContext(ctx, "PRAGMA schema_version").Scan(&value)
	default:
		return db.PingContext(ctx)
	}
}

// SQLiteReadOnlyDSN applies mode=ro on every pooled connection. With modernc,
// appending a query to a plain filename is not equivalent to a file URI.
func SQLiteReadOnlyDSN(path string) (string, error) {
	return sqliteExistingDSN(path, "ro")
}

// ConnectExisting prevents a missing SQLite database from silently turning
// into an empty one. Only the interactive Create action may create the file.
func ConnectExisting(cfg *config.ConnectionConfig) (*sql.DB, error) {
	if cfg.Type != config.SQLite || cfg.ReadOnly {
		return Connect(cfg)
	}
	copy := *cfg
	dsn, err := sqliteExistingDSN(cfg.FilePath, "rw")
	if err != nil {
		return nil, err
	}
	copy.FilePath = dsn
	return Connect(&copy)
}

// SQLiteFileURL treats the complete filesystem path literally. In particular,
// a '?' in a temporary directory must never turn the suffix into DSN options.
func SQLiteFileURL(path string) (*url.URL, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve SQLite file path: %w", err)
	}
	slashed := filepath.ToSlash(absolute)
	if filepath.VolumeName(absolute) != "" && !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return &url.URL{Scheme: "file", Path: slashed}, nil
}

func sqliteExistingDSN(path, mode string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("SQLite file path is required")
	}
	if path == ":memory:" {
		return "", fmt.Errorf("SQLite requires an existing database file")
	}
	var uri *url.URL
	if strings.HasPrefix(path, "file:") {
		var err error
		uri, err = url.Parse(path)
		if err != nil {
			return "", fmt.Errorf("parse SQLite file URI: %w", err)
		}
		if (uri.Path == "" && uri.Opaque == "") || uri.Opaque == ":memory:" || uri.Query().Get("mode") == "memory" {
			return "", fmt.Errorf("SQLite requires an existing database file")
		}
		if uri.Query().Get("mode") == "ro" {
			mode = "ro"
		}
	} else {
		var err error
		uri, err = SQLiteFileURL(path)
		if err != nil {
			return "", err
		}
	}
	query := uri.Query()
	query.Set("mode", mode)
	uri.RawQuery = query.Encode()
	return uri.String(), nil
}
