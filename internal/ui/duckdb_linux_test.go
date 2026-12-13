//go:build duckdb && cgo && (amd64 || arm64)

package ui

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/backup"
	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
	"github.com/shreyam1008/dbterm/internal/config"
	"github.com/shreyam1008/dbterm/internal/database"
	"golang.org/x/sys/unix"
)

func TestDuckDBGridAndCSVPreserveSourceValues(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "typed.duckdb")
	writer, err := sql.Open("duckdb", path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err := writer.Exec(`CREATE TABLE "a.b" (id INTEGER PRIMARY KEY, "raw""json" JSON,
		uid UUID, labels VARCHAR[], amount DECIMAL(34,4), seen TIMESTAMP_NS, tags JSON[], pair STRUCT(item JSON), choice UNION(i JSON, j JSON));
		INSERT INTO "a.b" VALUES
		(10, NULL, NULL, ['a','b'], 10, NULL, ['null'::JSON], {'item': NULL}, union_value(j := 'null'::JSON)),
		(2, '123456789.0123456789', 'f47ac10b-58cc-4372-a567-0e02b2c3d479', ['a b'], 12345678901234567890.1234,
		 '2001-01-01 00:00:00.000000087', [NULL::JSON], {'item': '123456789.0123456789'::JSON}, union_value(i := 'null'::JSON)),
		(1, NULL, NULL, NULL, 1, NULL, NULL, NULL, NULL);
		CREATE VIEW packing AS SELECT * FROM "a.b"`); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := database.Connect(&config.ConnectionConfig{Type: config.DuckDB, FilePath: path, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, table := range []string{"main.a.b", "main.packing"} {
		a := &App{db: db, dbType: config.DuckDB, selectedTable: table, results: newResultTable(), sortColumn: -1,
			resultFilter: newResultValueFilter(table, []resultFilterPredicate{{column: "id", operator: resultFilterGreater, value: 1}})}
		load := func() {
			t.Helper()
			request, err := a.prepareTableResultRequest()
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err := fetchTableResultSnapshot(ctx, request)
			if err != nil || snapshot.rowCount != 2 {
				t.Fatalf("loading %s: %+v, %v", table, snapshot, err)
			}
			a.results, a.activeTable, a.tableResultsActive = snapshot.results, table, true
		}
		load()
		a.sortMode, a.sortColumn, a.sortAsc = "server", 0, true
		load()
		want := []string{"2", "123456789.0123456789", "f47ac10b-58cc-4372-a567-0e02b2c3d479", `["a b"]`,
			"12345678901234567890.1234", "2001-01-01 00:00:00.000000087", `[null]`, `{"item":"123456789.0123456789"}`, `{"i":"null"}`}
		for i, expected := range want {
			cell := a.results.GetCell(1, i).GetReference().(resultCellReference)
			if cell.value != expected || i == 1 && cell.databaseType != "JSON" {
				t.Fatalf("%s column %d = %+v, want %s", table, i, cell, expected)
			}
		}
		if !a.resultCellIsSQLNull(2, 1) || resultCellIdentity(a.results.GetCell(2, 6)).value != `["null"]` {
			t.Fatal("JSON null confused with SQL NULL")
		}
		a.results.Select(1, 0)
		copied, err := a.rowCopySnapshot()
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := copied.format("JSON")
		var objects []map[string]string
		if err != nil || json.Unmarshal([]byte(encoded), &objects) != nil || len(objects) != 1 || objects[0][`raw"json`] != want[1] || objects[0]["pair"] != want[7] {
			t.Fatalf("clipboard lost precision: %s, %v", encoded, err)
		}
		for _, scope := range []resultExportScope{resultExportCurrentPage, resultExportAllMatching} {
			plan, err := a.prepareResultExportPlan(resultExportScopeOption{scope: scope}, "")
			if err != nil {
				t.Fatal(err)
			}
			var csvText strings.Builder
			w := csv.NewWriter(&csvText)
			n, err := plan.csvProducer()(ctx, w, nil)
			w.Flush()
			records, parseErr := csv.NewReader(strings.NewReader(csvText.String())).ReadAll()
			if err != nil || parseErr != nil || n != 2 || len(records) != 3 || !slices.Equal(records[1], want) || records[2][0] != "10" {
				t.Fatalf("scope %d: %q %v %v", scope, records, err, parseErr)
			}
		}
		// Implicit conversion from VARCHAR back to a collection can confuse
		// JSON null and SQL NULL, or discard a UNION tag. Check all columns
		// with one set of copied values through both End and streaming export.
		var filters []resultFilterPredicate
		for i, value := range want {
			filters = append(filters, resultFilterPredicate{column: a.resultColumnName(i), operator: resultFilterEqual, value: value})
		}
		a.resultFilter = newResultValueFilter(table, filters)
		request, err := a.prepareTableResultRequest()
		if err != nil {
			t.Fatal(err)
		}
		request.lastPage = true
		page, err := fetchTableResultSnapshot(ctx, request)
		if err != nil || page.rowCount != 1 || resultCellIdentity(page.results.GetCell(1, 0)).value != "2" {
			t.Fatalf("copied filters on %s: %+v, %v", table, page, err)
		}
		plan, err := a.prepareResultExportPlan(resultExportScopeOption{scope: resultExportAllMatching}, "")
		if err != nil {
			t.Fatal(err)
		}
		a.resultFilter = nil
		var buf strings.Builder
		writer := csv.NewWriter(&buf)
		n, err := plan.csvProducer()(ctx, writer, nil)
		writer.Flush()
		if err != nil || n != 1 || !strings.Contains(buf.String(), want[2]) {
			t.Fatalf("filtered CSV: %d %s %v", n, buf.String(), err)
		}
	}
	locations, err := loadSameNamedColumnLocations(ctx, db, config.DuckDB, "tags", nil)
	if err != nil || len(locations) != 1 {
		t.Fatalf("same-name lookup: %+v %v", locations, err)
	}
	matches, err := filterSameValueMatches(ctx, db, config.DuckDB, locations, foreignKeyRowValue{value: `["null"]`})
	if err != nil || len(matches) != 1 || matches[0].table != "main.a.b" {
		t.Fatalf("same-value lookup: %+v %v", matches, err)
	}
}

func TestDuckDBCompositeKeyFromGrid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.duckdb")
	writer, err := sql.Open("duckdb", path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err := writer.Exec(`CREATE TABLE parent (uid UUID, amount DECIMAL(34,4), PRIMARY KEY(uid,amount));
		CREATE TABLE child (owner UUID, total DECIMAL(34,4), FOREIGN KEY(owner,total) REFERENCES parent(uid,amount));
		INSERT INTO parent VALUES
			('f47ac10b-58cc-4372-a567-0e02b2c3d479',12345678901234567890.1234),
			('f47ac10b-58cc-4372-a567-0e02b2c3d479',12345678901234567890.1235),
			('f47ac10b-58cc-4372-a567-0e02b2c3d478',12345678901234567890.1234);
		INSERT INTO child SELECT * FROM parent`); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := database.Connect(&config.ConnectionConfig{Type: config.DuckDB, FilePath: path, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db, dbType: config.DuckDB, selectedTable: "main.child", results: newResultTable(), sortColumn: -1}
	if err := a.LoadResults(); err != nil {
		t.Fatal(err)
	}
	refs, err := loadForeignKeyReferences(t.Context(), db, a.dbType, a.selectedTable, "main")
	if err != nil || len(refs) != 1 {
		t.Fatalf("relationships: %+v, %v", refs, err)
	}
	original := a.captureForeignKeyRowValues(1)
	parents, err := foreignKeyTargetPredicates(refs[0], original)
	if err != nil {
		t.Fatal(err)
	}
	a.selectedTable = refs[0].targetTable
	a.resultFilter = newResultValueFilter(a.selectedTable, parents)
	if err := a.LoadResults(); err != nil || a.currentResultRowCount() != 1 {
		t.Fatalf("parent lookup: %d rows %v", a.currentResultRowCount(), err)
	}
	incoming, err := loadIncomingForeignKeyReferences(t.Context(), db, a.dbType, a.selectedTable, "main", nil)
	if err != nil || len(incoming) != 1 {
		t.Fatalf("incoming relationships: %+v, %v", incoming, err)
	}
	children, err := incomingForeignKeyPredicates(incoming[0], a.captureForeignKeyRowValues(1))
	if err != nil {
		t.Fatal(err)
	}
	a.selectedTable = incoming[0].sourceTable
	a.resultFilter = newResultValueFilter(a.selectedTable, children)
	if err := a.LoadResults(); err != nil || a.currentResultRowCount() != 1 {
		t.Fatalf("child lookup: %d rows %v", a.currentResultRowCount(), err)
	}
	got := a.captureForeignKeyRowValues(1)
	if got["owner"] != original["owner"] || got["total"] != original["total"] {
		t.Fatalf("changed composite key: %+v vs %+v", got, original)
	}
}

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
 total DECIMAL(34,4), labels VARCHAR[], data BLOB, tags JSON[], pair STRUCT(item JSON), choice UNION(i INTEGER, j INTEGER),
 FOREIGN KEY(region,buyer) REFERENCES sales.customers(tenant,id));
INSERT INTO sales.customers VALUES(1,2);
INSERT INTO sales."line.items" VALUES (3,1,2,12345678901234567890.1234,['a b'],from_hex('FF00'),
 [NULL::JSON], {'item': '123456789.0123456780'::JSON}, union_value(i := 1));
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
	if err != nil || len(columns) != 9 || !columns[0].primaryKey || columns[2].target != "sales.customers.id" {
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
	if view, ok := findSQLCompletionRelation(catalog, "sales.packing"); !ok || len(view.columns) != 9 {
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
	write(`UPDATE sales."line.items" SET total=total+0.0001,labels=['a','b'],tags=['null'::JSON],
		pair={'item': '123456789.0123456781'::JSON}, choice=union_value(j := 1); INSERT INTO sales.customers VALUES (1,3)`)
	db = read()
	after := snapshot("after.duckdb")
	report, err := store.Scan(ctx, db, anchor.ID, true, nil)
	if err != nil || report.Updated != 1 || report.Inserted != 1 {
		t.Fatalf("live report = %+v, %v", report, err)
	}
	// The grid reads BIGINT as text. Only the matching source key should
	// receive the stored change, even if a different type prints identically.
	highlights, err := store.HighlightsForValues(ctx, report.ID, table, []string{"id"}, []string{"BIGINT"}, [][]any{{"30"}, {"3"}, {int64(3)}})
	if err != nil || len(highlights) != 1 || highlights[0].Index != 1 || highlights[0].Kind != profiler.DiffUpdated {
		t.Fatalf("live row highlights: %+v %v", highlights, err)
	}
	report, err = backup.CompareImages(ctx, store, before, after, backup.InspectOptions{}, nil)
	if err != nil || report.Engine != cfg.Type || report.Updated != 1 || report.Inserted != 1 {
		t.Fatalf("backup report = %+v, %v", report, err)
	}
	var changed bool
	err = store.WalkDiffRows(ctx, report.ID, table, func(row profiler.DiffRow) error {
		changed = row.Before["total"].Text == "12345678901234567890.1234" && row.Before["total"].Type == "DECIMAL(34,4)" &&
			row.After["total"].Text == "12345678901234567890.1235" && row.Before["labels"] != row.After["labels"] &&
			row.Before["tags"].Text == `[null]` && row.After["tags"].Text == `["null"]` &&
			row.After["pair"].Text == `{"item":"123456789.0123456781"}` &&
			slices.Equal(row.ChangedColumns, []string{"total", "labels", "tags", "pair", "choice"})
		if !changed {
			t.Errorf("incomplete changes: %+v", row)
		}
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
