//go:build duckdb && cgo && (amd64 || arm64)

package ui

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/backup"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
	"golang.org/x/sys/unix"
)

// Exercise the real native engine, the UI catalog, and a reopened checkpoint
// against an intervening external write. No writable dbterm profile is used.
func TestDuckDBExplorerAndSnapshots(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "sales 東京.duckdb")
	cfg := &config.ConnectionConfig{Type: config.DuckDB, FilePath: path}
	if _, err := database.Connect(cfg); err == nil {
		t.Fatal("created a missing DuckDB file")
	}
	write := func(query string) {
		t.Helper()
		writer, err := sql.Open("duckdb", path)
		if err != nil {
			t.Fatal(err)
		}
		defer writer.Close()
		if _, err := writer.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	write(`CREATE SCHEMA sales;
CREATE TABLE sales.customers(tenant INTEGER, id INTEGER, PRIMARY KEY(tenant,id));
CREATE TABLE sales."line.items"(id BIGINT PRIMARY KEY, region INTEGER, buyer INTEGER,
 total DECIMAL(34,4), labels VARCHAR[], data BLOB,
 FOREIGN KEY(region,buyer) REFERENCES sales.customers(tenant,id));
INSERT INTO sales.customers VALUES(1,2);
INSERT INTO sales."line.items" VALUES (3,1,2,12345678901234567890.1234,['a b'],from_hex('FF00'));
CREATE VIEW sales.packing AS SELECT * FROM sales."line.items";`)
	read := func() *sql.DB {
		t.Helper()
		db, err := database.Connect(cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := read()
	for _, query := range []string{`CREATE TABLE bad(id INT)`, `UPDATE sales.customers SET id=5`,
		`SELECT * FROM read_csv('/not-a-file')`, `SET enable_external_access = true`} {
		if _, err := db.Exec(query); err == nil {
			t.Fatalf("expected guard for %s", query)
		}
	}
	var external bool
	if err := db.QueryRow("SELECT current_setting('enable_external_access')").Scan(&external); err != nil || external {
		t.Fatalf("external access = %t, %v", external, err)
	}
	table := "sales.line.items"
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + quoteRelationIdentifier(cfg.Type, table)).Scan(&count); err != nil || count != 1 {
		t.Fatalf("query: count=%d err=%v", count, err)
	}
	columns, err := loadSidebarColumnMetadata(ctx, db, cfg.Type, table, "main")
	if err != nil || len(columns) != 6 || !columns[0].primaryKey || columns[2].target != "sales.customers.id" {
		t.Fatalf("columns = %+v, %v", columns, err)
	}
	refs, err := loadIncomingForeignKeyReferences(ctx, db, cfg.Type, "sales.customers", "main", nil)
	if err != nil || len(refs) != 1 || len(refs[0].columns) != 2 || refs[0].sourceTable != table || refs[0].columns[0].localColumn != "region" {
		t.Fatalf("reverse relationships = %+v, %v", refs, err)
	}
	meta, err := (metadataSource{db: db, dbType: cfg.Type}).buildSelectedTableMetadata(ctx, table)
	if err != nil || !strings.Contains(meta, "FOREIGN KEY") || !strings.Contains(meta, "DECIMAL(34,4)") {
		t.Fatalf("metadata = %s, %v", meta, err)
	}
	catalog := loadSQLCompletionCatalog(ctx, db, cfg.Type, nil, "")
	if view, ok := findSQLCompletionRelation(catalog, "sales.packing"); !ok || len(view.columns) != 6 {
		t.Fatalf("catalog: %+v", catalog)
	}
	store, err := profiler.OpenStore(filepath.Join(dir, "checkpoints.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	plans, err := profiler.Preflight(ctx, db, cfg.Type)
	if err != nil || len(plans) != 2 || len(plans[0].KeyColumns) != 2 {
		t.Fatalf("preflight: %+v %v", plans, err)
	}
	anchor, err := store.Start(ctx, db, profiler.StartRequest{Engine: cfg.Type, Tables: plans, Name: "sales", ConnectionKey: "sales"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func(name string) string {
		t.Helper()
		out := filepath.Join(dir, name)
		if err := backup.CreateNativeBackup(ctx, cfg, out, backup.NativeOptions{}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		src, srcErr := os.ReadFile(path)
		if err != nil || srcErr != nil || !bytes.Equal(data, src) {
			t.Fatal("backup differs from source")
		}
		return out
	}
	before := snapshot("before.duckdb")
	writer, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if unix.FcntlFlock(writer.Fd(), unix.F_SETLK, &unix.Flock_t{Type: unix.F_WRLCK}) == nil {
		t.Fatal("reading and backing up released the open workspace lock")
	}
	writer.Close()
	db.Close()
	write(`UPDATE sales."line.items" SET total=total+0.0001,labels=['a','b']; INSERT INTO sales.customers VALUES (1,3)`)
	db = read()
	after := snapshot("after.duckdb")
	report, err := store.Scan(ctx, db, anchor.ID, true, nil)
	if err != nil || report.Updated != 1 || report.Inserted != 1 {
		t.Fatalf("live report = %+v, %v", report, err)
	}
	report, err = backup.CompareImages(ctx, store, before, after, backup.InspectOptions{}, nil)
	if err != nil || report.Engine != cfg.Type || report.Updated != 1 || report.Inserted != 1 {
		t.Fatalf("backup report = %+v, %v", report, err)
	}
	var changed bool
	err = store.WalkDiffRows(ctx, report.ID, table, func(row profiler.DiffRow) error {
		changed = row.Before["total"].Text == "12345678901234567890.1234" &&
			row.After["total"].Text == "12345678901234567890.1235" && row.Before["labels"] != row.After["labels"]
		return nil
	})
	if err != nil || !changed {
		t.Fatalf("decimal or nested changes lost: %v", err)
	}
	db.Close()
	if err := os.WriteFile(path+".wal", []byte("pending"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Connect(cfg); err == nil || !strings.Contains(err.Error(), ".wal") {
		t.Fatalf("opened file with pending WAL: %v", err)
	}
}
