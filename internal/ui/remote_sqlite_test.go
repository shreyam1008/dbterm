package ui

import (
	"encoding/csv"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestRemoteSQLiteRelationshipsAndExport(t *testing.T) {
	const stamp = "2026-12-13T01:02:03.000"
	db := openRelationshipSQLite(t, `
CREATE TABLE "parent.v2"("acct""id" NOT NULL, k NOT NULL, stamp TIMESTAMP NOT NULL, label TEXT, PRIMARY KEY(k,stamp,"acct""id"));
INSERT INTO "parent.v2" VALUES
 (9007199254740993,x'31','2026-12-13T01:02:03.000','i123'),
 ('9007199254740993',x'31','2026-12-13T01:02:03.000','wrong type'),
 (9007199254740992,x'31','2026-12-13T01:02:03.000','rounded'),
 (9007199254740993,'1','2026-12-13T01:02:03.000','text'),
 (9007199254740993,x'31','2026-12-13 01:02:03','normalized');
CREATE TABLE child(id INTEGER PRIMARY KEY, acct, bin, stamp TIMESTAMP, FOREIGN KEY(bin,stamp,acct) REFERENCES "parent.v2");
INSERT INTO child VALUES
 (2,9007199254740993,x'31','2026-12-13T01:02:03.000'),
 (10,9007199254740993,x'31','2026-12-13T01:02:03.000'),
 (11,9007199254740992,x'31','2026-12-13T01:02:03.000');`)
	ctx := t.Context()
	for _, engine := range []config.DBType{config.Turso, config.CloudflareD1} {
		t.Run(string(engine), func(t *testing.T) {
			a := &App{db: db, dbType: engine, selectedTable: "child", results: newResultTable(), sortColumn: -1}
			if err := a.LoadResults(); err != nil {
				t.Fatal(err)
			}
			refs, err := loadForeignKeyReferences(ctx, db, engine, "child", "")
			if err != nil || len(refs) != 1 {
				t.Fatalf("outgoing references: %+v %v", refs, err)
			}
			predicates, err := foreignKeyTargetPredicates(refs[0], a.captureForeignKeyRowValues(1))
			if err != nil {
				t.Fatal(err)
			}
			a.selectedTable = refs[0].targetTable
			a.resultFilter = newResultValueFilter(a.selectedTable, predicates)
			if err := a.LoadResults(); err != nil {
				t.Fatal(err)
			}
			if a.currentResultRowCount() != 1 || a.results.GetCell(1, 3).Text != "i123" {
				t.Fatalf("matched %d parents, first label %q", a.currentResultRowCount(), a.results.GetCell(1, 3).Text)
			}
			for _, scope := range []resultExportScope{resultExportCurrentPage, resultExportAllMatching} {
				plan, err := a.prepareResultExportPlan(resultExportScopeOption{scope: scope}, "")
				if err != nil {
					t.Fatal(err)
				}
				var buf strings.Builder
				writer := csv.NewWriter(&buf)
				n, err := plan.csvProducer()(ctx, writer, nil)
				writer.Flush()
				if err != nil || n != 1 || !strings.HasSuffix(buf.String(), "\n9007199254740993,1,"+stamp+",i123\n") {
					t.Fatalf("scope %d: %q %v", scope, buf.String(), err)
				}
			}
			refs, err = loadIncomingForeignKeyReferences(ctx, db, engine, a.selectedTable, "", []string{"child"})
			if err != nil || len(refs) != 1 {
				t.Fatalf("incoming references: %+v %v", refs, err)
			}
			predicates, err = incomingForeignKeyPredicates(refs[0], a.captureForeignKeyRowValues(1))
			if err != nil {
				t.Fatal(err)
			}
			request := &tableResultRequest{tableQuerySpec: tableQuerySpec{db: db, dbType: engine, selectedTable: "child",
				filter: newResultValueFilter("child", predicates), sortColumnName: "id", sortAsc: true},
				lastPage: true, requestedLimit: 1, pageLimit: 1}
			page, err := fetchTableResultSnapshot(ctx, request)
			if err != nil || page.pageOffset != 1 || page.rowCount != 1 || page.results.GetCell(1, 0).Text != "10" {
				t.Fatalf("filtered final page: %+v %v", page, err)
			}
		})
	}
}

func TestD1EditorLeavesTagLookalikesAlone(t *testing.T) {
	db := openRelationshipSQLite(t, "")
	rows, err := db.QueryContext(t.Context(), `SELECT 'i123', 't', '', NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	grid := newResultTable()
	n, _, err := populateTableWithLimit(grid, rows, 100, config.CloudflareD1, tableProjection{})
	if err != nil || n != 1 || grid.GetCell(1, 0).Text != "i123" || grid.GetCell(1, 1).Text != "t" {
		t.Fatalf("editor values reinterpreted: %d %v", n, err)
	}
}

func TestSQLiteUntypedBlobHasTypeInGridAndEditor(t *testing.T) {
	db := openRelationshipSQLite(t, `CREATE TABLE data(v); INSERT INTO data VALUES(X'00ff');`)
	a := &App{db: db, dbType: config.SQLite, selectedTable: "data", results: newResultTable(), sortColumn: -1}
	if err := a.LoadResults(); err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryContext(t.Context(), `SELECT X'00ff'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	editor := newResultTable()
	if _, _, err := populateTableWithLimit(editor, rows, 100, config.SQLite, tableProjection{}); err != nil {
		t.Fatal(err)
	}
	for _, cell := range []resultCellReference{
		a.results.GetCell(1, 0).GetReference().(resultCellReference),
		editor.GetCell(1, 0).GetReference().(resultCellReference),
	} {
		if cell.databaseType != "BLOB" || cell.value != "\x00\xff" {
			t.Errorf("untyped binary cell: type %q, value %q", cell.databaseType, cell.value)
		}
	}
}

func TestRemoteSQLitePageRefreshAndExport(t *testing.T) {
	for _, engine := range []config.DBType{config.CloudflareD1, config.Turso} {
		t.Run(string(engine), func(t *testing.T) {
			db := openRelationshipSQLite(t, `CREATE TABLE data (id INTEGER PRIMARY KEY, caption TEXT);
				INSERT INTO data VALUES (1,'first'),(2,'second');`)
			a := &App{db: db, dbType: engine, selectedTable: "data", results: newResultTable(), resultLimit: 1, sortColumn: -1}
			if err := a.LoadResults(); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`PRAGMA query_only=OFF; ALTER TABLE data ADD COLUMN extra TEXT DEFAULT 'i34'; PRAGMA query_only=ON;`); err != nil {
				t.Fatal(err)
			}
			// A page turn reuses the active column set. A fresh export and a
			// refresh must show the new column, even on the same connection.
			next := &tableResultRequest{tableQuerySpec: a.currentTableQuery(), requestedLimit: 1, pageOffset: 1}
			next.pageProjection = a.pageProjection
			page, err := fetchTableResultSnapshot(t.Context(), next)
			if err != nil || len(page.columnNames) != 2 || page.results.GetCell(1, 1).Text != "second" {
				t.Fatalf("next page: %+v %v", page, err)
			}
			plan, err := a.prepareResultExportPlan(resultExportScopeOption{scope: resultExportAllMatching}, "")
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			w := csv.NewWriter(&out)
			n, err := plan.csvProducer()(t.Context(), w, nil)
			w.Flush()
			if err != nil || n != 2 || out.String() != "id,caption,extra\n1,first,i34\n2,second,i34\n" {
				t.Fatalf("fresh export: %q %v", out.String(), err)
			}
			if _, err := db.Exec(`PRAGMA query_only=OFF; ALTER TABLE data RENAME COLUMN caption TO name; PRAGMA query_only=ON;`); err != nil {
				t.Fatal(err)
			}
			if _, err := fetchTableResultSnapshot(t.Context(), next); err == nil {
				t.Fatal("read a renamed column as a literal")
			}
			if err := a.LoadResults(); err != nil || a.resultColumnName(1) != "name" || a.results.GetCell(1, 2).Text != "i34" {
				t.Fatalf("refresh after rename: %v", err)
			}
		})
	}
}

func TestRemoteSQLiteExportEvaluatesViewValuesOnce(t *testing.T) {
	// A flattened SELECT can call random() again between typeof(v) and
	// the payload, producing e.g. text '42' or treating 'hello' as an int.
	db := openRelationshipSQLite(t, `CREATE TABLE seq(n INTEGER);
		WITH RECURSIVE ids(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM ids WHERE i<200)
		INSERT INTO seq SELECT * FROM ids;
		CREATE VIEW v AS SELECT CASE WHEN random() < 0 THEN 42 ELSE 'hello' END AS value FROM seq;`)
	plan := resultExportPlan{scope: resultExportAllMatching, source: tableQuerySpec{
		db: db, dbType: config.CloudflareD1, selectedTable: "v",
	}}
	var out strings.Builder
	w := csv.NewWriter(&out)
	n, err := plan.csvProducer()(t.Context(), w, nil)
	w.Flush()
	if err != nil || n != 200 || strings.Count(out.String(), "42\n")+strings.Count(out.String(), "hello\n") != n {
		t.Fatalf("volatile view export: %d rows, %v", n, err)
	}
}
