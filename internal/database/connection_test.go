package database

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestSQLiteExistingFileModesApplyToWholePool(t *testing.T) {
	path := filepath.Join(t.TempDir(), "café #1 [red] 50%.db")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.ConnectionConfig{Type: config.SQLite, FilePath: path}
	writer, err := ConnectExisting(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err := writer.Exec(`CREATE TABLE records(id INTEGER); INSERT INTO records VALUES(19)`); err != nil {
		t.Fatal(err)
	}
	cfg.ReadOnly = true
	reader, err := ConnectExisting(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	// Pin both connections. A PRAGMA applied just once at startup would
	// leave the second one unprotected.
	for range 2 {
		conn, err := reader.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		var id int
		if err := conn.QueryRowContext(t.Context(), "SELECT id FROM records").Scan(&id); err != nil || id != 19 {
			t.Fatalf("opened wrong database: id=%d, err=%v", id, err)
		}
		if _, err := conn.ExecContext(t.Context(), "WITH n AS (SELECT 20) INSERT INTO records SELECT * FROM n"); err == nil {
			t.Fatal("read-only connection accepted a write through a CTE")
		}
	}
	if cfg.FilePath != path {
		t.Fatalf("opening a pool modified saved path: %q", cfg.FilePath)
	}
}

func TestSQLiteInspectionRejectsMissingAndInvalidFiles(t *testing.T) {
	dir := t.TempDir()
	for _, readOnly := range []bool{true, false} {
		cfg := &config.ConnectionConfig{Type: config.SQLite, FilePath: filepath.Join(dir, "missing.db"), ReadOnly: readOnly}
		if db, err := ConnectExisting(cfg); err == nil {
			db.Close()
			t.Fatalf("missing file opened (guard=%t)", readOnly)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("unexpected files after connection check: %v (%v)", files, err)
	}
	cfg := &config.ConnectionConfig{Type: config.SQLite, FilePath: filepath.Join(dir, "invalid.db"), ReadOnly: true}
	if err := os.WriteFile(cfg.FilePath, []byte("this is definitely not a sqlite database"), 0600); err != nil {
		t.Fatal(err)
	}
	if db, err := Connect(cfg); err == nil {
		db.Close()
		t.Fatal("accepted a non-database after a transport-only ping")
	}
}

func TestLibSQLCheckActuallyContactsServer(t *testing.T) {
	var contacted atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contacted.Store(true)
		http.Error(w, "offline", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	db, err := ConnectContext(t.Context(), &config.ConnectionConfig{Type: config.Turso, Host: server.URL})
	if err == nil {
		db.Close()
		t.Fatal("libSQL check reported a failed service as online")
	}
	if !contacted.Load() {
		t.Fatalf("check did not reach the libSQL service: %v", err)
	}
}
