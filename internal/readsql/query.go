package readsql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"

	"github.com/shreyam1008/dbterm/internal/config"
)

type Queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	PrepareContext(context.Context, string) (*sql.Stmt, error)
}

// Begin returns the engine-specific read boundary. A failed transaction
// must never fall back to using the unrestricted pool.
func Begin(ctx context.Context, db *sql.DB, cfg config.ConnectionConfig) (Queryer, func(), error) {
	switch cfg.Type {
	case config.Turso, config.CloudflareD1:
		// D1 and libSQL over HTTP cannot enforce a read-only transaction,
		// and the libSQL WebSocket driver ignores TxOptions.ReadOnly.
		if !cfg.ReadOnly {
			return nil, nil, fmt.Errorf("%s cannot enforce a read-only transaction; use read-only credentials and mark profile %q read-only", cfg.TypeLabel(), cfg.ID)
		}
		return db, func() {}, nil
	case config.DuckDB:
		// The native connector always opens with access_mode=read_only.
		return db, func() {}, nil
	case config.SQLite:
		if !cfg.ReadOnly {
			return sqliteQueryOnly(ctx, db)
		}
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, fmt.Errorf("start read-only transaction: %w", err)
	}
	return tx, func() { _ = tx.Rollback() }, nil
}

// modernc's TxOptions.ReadOnly alone doesn't prevent SQLite writes. On
// writable editor pools, pin one connection and restore its original state
// before returning it, including after a canceled query.
func sqliteQueryOnly(ctx context.Context, db *sql.DB) (Queryer, func(), error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	var enabled bool
	if err := conn.QueryRowContext(ctx, "PRAGMA query_only").Scan(&enabled); err != nil {
		conn.Close()
		return nil, nil, err
	}
	release := func() {
		if !enabled {
			if _, err := conn.ExecContext(context.Background(), "PRAGMA query_only=OFF"); err != nil {
				_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			}
		}
		conn.Close()
	}
	if !enabled {
		if _, err := conn.ExecContext(ctx, "PRAGMA query_only=ON"); err != nil {
			release()
			return nil, nil, err
		}
	}
	return conn, release, nil
}

// Query runs already validated SQL (or a generated query plan). Close the
// returned rows before calling finish.
func Query(ctx context.Context, db *sql.DB, cfg config.ConnectionConfig, query string) (*sql.Rows, func(), error) {
	q, finish, err := Begin(ctx, db, cfg)
	if err != nil {
		return nil, nil, err
	}
	var rows *sql.Rows
	if cfg.Type == config.PostgreSQL {
		// lib/pq uses the simple protocol for argument-less queries, but
		// PostgreSQL accepts only one statement in a prepared query.
		stmt, err := q.PrepareContext(ctx, query)
		if err != nil {
			finish()
			return nil, nil, err
		}
		rows, err = stmt.QueryContext(ctx)
		if err != nil {
			stmt.Close()
			finish()
			return nil, nil, err
		}
		return rows, func() { stmt.Close(); finish() }, nil
	}
	rows, err = q.QueryContext(ctx, query)
	if err != nil {
		finish()
		return nil, nil, err
	}
	return rows, finish, nil
}
