package readsql

import (
	"context"
	"database/sql"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
	_ "modernc.org/sqlite"
)

func TestSelectionGuardOnWritableSQLitePool(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("CREATE TABLE orders(id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	// Exercise the database boundary independently of the keyword policy.
	ctx, cancel := context.WithCancel(context.Background())
	q, done, err := Begin(ctx, db, config.ConnectionConfig{Type: config.SQLite})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := q.QueryContext(ctx, "INSERT INTO orders VALUES(1) RETURNING id")
	if err == nil {
		rows.Next()
		err = rows.Err()
		rows.Close()
	}
	cancel()
	done()
	if err == nil {
		t.Fatal("selected SQL bypassed read boundary")
	}
	if _, err := db.Exec("INSERT INTO orders VALUES(2)"); err != nil {
		t.Fatalf("query-only leaked to next pool user: %v", err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM orders").Scan(&count); err != nil || count != 1 {
		t.Fatalf("read-only action modified data: count=%d, err=%v", count, err)
	}
}
