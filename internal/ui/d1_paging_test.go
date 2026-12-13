package ui

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/d1sql"
	"modernc.org/sqlite"
)

// Stand in for the D1 response cap without building 50 MB responses in CI.
// SQLite still executes the real filters, ordering, offsets and projections.
type cappedD1Connector struct {
	driver.Connector
	maxRows, rejected int
}

type cappedD1Conn struct {
	driver.Conn
	cap *cappedD1Connector
}

func (c *cappedD1Connector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &cappedD1Conn{conn, c}, nil
}

func (c *cappedD1Conn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if i := strings.LastIndex(query, " LIMIT "); i >= 0 {
		var limit int
		if _, err := fmt.Sscanf(query[i:], " LIMIT %d", &limit); err != nil {
			return nil, err
		}
		if limit < 0 || limit > c.cap.maxRows {
			c.cap.rejected++
			return nil, d1sql.ErrResultTooLarge
		}
	}
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
}

func TestD1OversizedPageKeepsNavigationAndRejectsPartialCSV(t *testing.T) {
	base, err := sqlite.NewConnector(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	cap := &cappedD1Connector{Connector: base, maxRows: 11}
	db := sql.OpenDB(cap)
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE books(id INTEGER PRIMARY KEY);
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<237)
		INSERT INTO books SELECT i FROM n; PRAGMA query_only=ON;`); err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, dbType: config.CloudflareD1, selectedTable: "books", results: newResultTable(), sortColumn: -1}
	if err := a.LoadResults(); err != nil {
		t.Fatal(err)
	}
	if a.pageSize != 10 || a.currentResultRowCount() != 10 || a.totalRowCount != -1 || cap.rejected != 1 {
		t.Fatalf("first page: size %d, rows %d, total %d, rejections %d", a.pageSize, a.currentResultRowCount(), a.totalRowCount, cap.rejected)
	}
	a.pageOffset = a.currentPageLimit()
	if err := a.LoadResults(); err != nil || a.results.GetCell(1, 0).Text != "11" || cap.rejected != 1 {
		t.Fatalf("second page repeated the oversized request or skipped a row: %v", err)
	}
	for _, tc := range []struct {
		name                  string
		offset, before, limit int
		last                  bool
		first, end            string
	}{
		{"forward", 100, 0, 11, false, "101", "110"},
		{"backward", 100, 200, 11, false, "191", "200"},
		{"end", 0, 0, 11, true, "231", "237"},
		{"single", 100, 200, 2, false, "200", "200"},
		{"unaligned", 107, 0, 11, false, "108", "108"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cap.maxRows = tc.limit
			request := &tableResultRequest{tableQuerySpec: a.currentTableQuery(), pageOffset: tc.offset,
				previousEnd: tc.before, lastPage: tc.last, requestedLimit: 100}
			request.pageProjection = a.pageProjection
			page, err := fetchTableResultSnapshot(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			if first, end := page.results.GetCell(1, 0).Text, page.results.GetCell(page.rowCount, 0).Text; first != tc.first || end != tc.end {
				t.Fatalf("got %s…%s, want %s…%s", first, end, tc.first, tc.end)
			}
		})
	}
	dir := t.TempDir()
	plan := resultExportPlan{scope: resultExportAllMatching, source: a.currentTableQuery()}
	before := cap.rejected
	_, err = writeResultExportCSVAtomic(t.Context(), filepath.Join(dir, "all.csv"), plan.csvProducer(), nil)
	if !errors.Is(err, d1sql.ErrResultTooLarge) || cap.rejected != before+1 {
		t.Fatalf("expected one rejected full export: %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("partial CSV files: %v (%v)", files, err)
	}
}
