package changeprofiler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestIndexedAndStreamingScansAgree(t *testing.T) {
	ctx := t.Context()
	source := openTestDatabase(t)
	execTestSQL(t, source,
		`CREATE TABLE items (id INTEGER PRIMARY KEY, payload BLOB)`,
		`INSERT INTO items VALUES (1,x'00ff'),(2,NULL),(3,x''),(4,x'aa'),(5,x'bb')`)
	store := openTestStore(t)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	plans[0].Included = true
	anchor, err := store.Start(ctx, source, StartRequest{Name: "parity", ConnectionKey: "scan", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		`UPDATE items SET payload=x'fe' WHERE id=1; DELETE FROM items WHERE id=4; INSERT INTO items VALUES (9,NULL)`,
		`DELETE FROM items WHERE id>1`,
		`DELETE FROM items`,
	} {
		execTestSQL(t, source, change)
		var expected []DiffRow
		for _, count := range []int{5, 1, maxIndexedRows + 1, maxCompactRows + 1} {
			// A stale low count exhausts the budget partway through loading;
			// a stale high count must discard the partial compact index. The
			// last case bypasses both indexes. None may lose rows.
			if _, err := store.db.Exec("UPDATE profiler_tables SET baseline_rows=?", count); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Scan(ctx, source, anchor.ID, false, nil); err != nil {
				t.Fatal(err)
			}
			got, err := store.ListDiffRows(ctx, anchor.ID, "items", 100)
			if err != nil || len(got) == 0 {
				t.Fatalf("missing changes: %v", err)
			}
			if count == 5 {
				expected = got
			} else if !reflect.DeepEqual(got, expected) {
				t.Fatalf("count %d: %+v, want %+v", count, got, expected)
			}
		}
	}
}

func TestBackupCompareOversizedDuplicateKeys(t *testing.T) {
	before, after := openTestDatabase(t), openTestDatabase(t)
	for _, db := range []*sql.DB{before, after} {
		execTestSQL(t, db, `CREATE TABLE copies (payload BLOB)`, `INSERT INTO copies VALUES(zeroblob(5000)),(x'ff'),(x'ff')`)
	}
	execTestSQL(t, after, `DELETE FROM copies WHERE rowid=2`)
	store := openTestStore(t)
	report, err := store.CompareBackups(t.Context(), before, after, config.SQLite, "duplicates", "test", nil)
	if err != nil || report.Deleted != 1 || report.Inserted != 0 || report.Updated != 0 {
		t.Fatalf("backup changes = %+v, err = %v", report, err)
	}
	rows, err := store.ListDiffRows(t.Context(), report.ID, "copies", 10)
	if err != nil || len(rows) != 1 || rows[0].Before["payload"].Text != "0xff" {
		t.Fatalf("wrong duplicate removed: %+v, %v", rows, err)
	}
}

func TestRepeatedScansCompareCreatedTablesAgainstOriginalBaseline(t *testing.T) {
	ctx := context.Background()
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE original(id INTEGER PRIMARY KEY)`)
	store := openTestStore(t)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, source, StartRequest{Name: "repeat", ConnectionKey: "repeat", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, source, `CREATE TABLE later(id INTEGER PRIMARY KEY, value TEXT)`, `INSERT INTO later VALUES(1,'first')`)
	for scan := 0; scan < 3; scan++ {
		anchor, err = store.Scan(ctx, source, anchor.ID, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if anchor.Inserted != 1 || anchor.SchemaChanges != 1 || anchor.Deleted != 0 {
			t.Fatalf("scan %d lost original baseline: %#v", scan, anchor)
		}
		var event string
		if err := store.db.QueryRow(`SELECT kind FROM profiler_schema_events WHERE anchor_id=? AND table_name='later'`, anchor.ID).Scan(&event); err != nil || event != "table_created" {
			t.Fatalf("scan %d event = %q, err = %v", scan, event, err)
		}
	}
	execTestSQL(t, source, `DROP TABLE later`)
	anchor, err = store.Scan(ctx, source, anchor.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if anchor.Inserted != 0 || anchor.Deleted != 0 || anchor.SchemaChanges != 0 {
		t.Fatalf("table created and removed after the baseline should leave no diff: %#v", anchor)
	}
	// Reusing the same name is another creation, not a conflict with stale report metadata.
	execTestSQL(t, source, `CREATE TABLE later(id INTEGER PRIMARY KEY, note BLOB)`, `INSERT INTO later VALUES(2,X'00FF')`)
	anchor, err = store.Scan(ctx, source, anchor.ID, true, nil)
	if err != nil || anchor.SchemaChanges != 1 || anchor.Inserted != 1 {
		t.Fatalf("recreated table: %#v, err = %v", anchor, err)
	}
}

func TestDeleteAnchorRemovesSavedValuesActivityAndSchema(t *testing.T) {
	ctx := context.Background()
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE items(id INTEGER PRIMARY KEY, value TEXT)`, `INSERT INTO items VALUES(1,'private before value')`)
	store := openTestStore(t)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, source, StartRequest{Name: "delete", ConnectionKey: "delete", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordActivity(ctx, Target{ConnectionKey: "delete"}, "test", "UPDATE private data", 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, source, `UPDATE items SET value='private after value'`, `ALTER TABLE items ADD COLUMN extra TEXT`)
	if _, err := store.Scan(ctx, source, anchor.ID, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteAnchor(ctx, anchor.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"profiler_anchors", "profiler_snapshot_encodings", "profiler_tables", "profiler_baseline_rows", "profiler_seen_rows", "profiler_diff_rows", "profiler_schema_events", "profiler_activity"} {
		var count int
		key := "anchor_id"
		if table == "profiler_anchors" {
			key = "id"
		}
		if err := store.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+key+`=?`, anchor.ID).Scan(&count); err != nil || count != 0 {
			t.Errorf("%s retains %d rows, err = %v", table, count, err)
		}
	}
}

func TestDiffPagesReachEverySavedChangeOnce(t *testing.T) {
	ctx := context.Background()
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE items(id INTEGER PRIMARY KEY, value TEXT)`)
	store := openTestStore(t)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, source, StartRequest{Name: "pages", ConnectionKey: "pages", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, source, `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<1234) INSERT INTO items SELECT i, 'value-' || i FROM n`)
	anchor, err = store.Scan(ctx, source, anchor.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for offset := 0; offset < 1400; offset += 137 {
		page, err := store.ListDiffRowsPage(ctx, anchor.ID, "items", offset, 137)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) > 137 {
			t.Fatalf("unbounded page: %d rows", len(page))
		}
		for _, row := range page {
			if seen[row.Key] {
				t.Fatalf("row repeated across pages: %s", row.Key)
			}
			seen[row.Key] = true
		}
	}
	if len(seen) != 1234 || anchor.Inserted != 1234 {
		t.Fatalf("pages returned %d of %d rows", len(seen), anchor.Inserted)
	}
	// Fetch the actual last key in the saved ordering. This proves highlighting
	// can retrieve visible changes beyond an arbitrary first-page cap.
	lastPage, err := store.ListDiffRowsPage(ctx, anchor.ID, "items", 1233, 1)
	if err != nil || len(lastPage) != 1 {
		t.Fatalf("last page = %#v, err = %v", lastPage, err)
	}
	var lastID int64
	if err := source.QueryRow(`SELECT id FROM items WHERE CAST(id AS TEXT)=?`, lastPage[0].After["id"].Text).Scan(&lastID); err != nil {
		t.Fatal(err)
	}
	visible, err := store.HighlightsForValues(ctx, anchor.ID, "items", []string{"id"}, []string{"INTEGER"}, [][]any{{int64(-1)}, {lastID}})
	if err != nil || len(visible) != 1 || visible[0].Index != 1 || visible[0].Kind != DiffInserted {
		t.Fatalf("late visible change = %#v, err = %v", visible, err)
	}
	legacy, err := store.HighlightsForValues(ctx, anchor.ID, "items", []string{"id"}, nil, [][]any{{lastID}})
	if err != nil || len(legacy) != 1 || legacy[0].Index != 0 || legacy[0].Kind != DiffInserted {
		t.Fatalf("legacy result without driver types = %#v, err = %v", legacy, err)
	}
	// Ensure SQLite can serve a report page without sorting every saved diff.
	rows, err := store.db.Query(`EXPLAIN QUERY PLAN SELECT kind, key_blob, before_blob, after_blob, changed_columns_json FROM profiler_diff_rows WHERE anchor_id=? AND table_name=? ORDER BY kind,key_hash,key_blob LIMIT ? OFFSET ?`, anchor.ID, "items", 100, 1000)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToUpper(detail), "TEMP B-TREE") {
			t.Fatalf("report page sorts the full diff: %s", detail)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestVisibleCompositeKeysUseBaselineOrderAndExactValues(t *testing.T) {
	ctx := context.Background()
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE items(first BLOB NOT NULL, second TEXT NOT NULL, value TEXT, PRIMARY KEY(second,first))`, `INSERT INTO items VALUES(X'00FF','தமிழ்','before')`)
	store := openTestStore(t)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, source, StartRequest{Name: "composite", ConnectionKey: "composite", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, source, `UPDATE items SET value='after'`)
	if _, err := store.Scan(ctx, source, anchor.ID, false, nil); err != nil {
		t.Fatal(err)
	}
	// Display order, primary-key order, and physical column order all differ.
	rows, err := store.HighlightsForValues(ctx, anchor.ID, "items", []string{"value", "second", "first"}, []string{"TEXT", "TEXT", "BLOB"}, [][]any{{"after", "தமிழ்", []byte{0, 255}}})
	if err != nil || len(rows) != 1 || rows[0].Kind != DiffUpdated || len(rows[0].ChangedColumns) != 1 || rows[0].ChangedColumns[0] != "value" {
		t.Fatalf("composite visible change = %#v, err = %v", rows, err)
	}
	report, err := store.ListDiffRowsPage(ctx, anchor.ID, "items", 0, 1)
	if err != nil || len(report) != 1 || report[0].Before["value"].Text != "before" {
		t.Fatalf("composite before-image = %#v, err = %v", report, err)
	}
	rows, err = store.HighlightsForValues(ctx, anchor.ID, "items", []string{"value"}, []string{"TEXT"}, [][]any{{"after"}})
	if err != nil || len(rows) != 0 {
		t.Fatalf("projection without a stable key was paired: %#v, err = %v", rows, err)
	}
}

func TestSQLiteUnusualKeysAndIdentifiersPreserveExactRows(t *testing.T) {
	ctx := context.Background()
	source := openTestDatabase(t)
	execTestSQL(t, source,
		`CREATE TABLE nullable_primary(key TEXT PRIMARY KEY, value TEXT)`,
		`INSERT INTO nullable_primary VALUES(NULL,'first'),(NULL,'second')`,
		`CREATE TABLE descending_primary(key INTEGER PRIMARY KEY DESC, value TEXT)`,
		`INSERT INTO descending_primary VALUES(NULL,'first'),(NULL,'second')`,
		`CREATE TABLE shadowed(rowid TEXT, value TEXT)`,
		`INSERT INTO shadowed VALUES('duplicate','first'),('duplicate','second')`,
		`CREATE TABLE "table.with.dot" ("id.key" INTEGER PRIMARY KEY, "value.with.dot" TEXT, blob BLOB)`,
		`INSERT INTO "table.with.dot" VALUES(1,'தமிழ் 日本語 👩🏽‍💻' || char(10) || 'line two',X'00FF80')`,
	)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	for index := range plans {
		plan := &plans[index]
		if plan.Name != "table.with.dot" && plan.KeyKind != KeyRowID {
			t.Fatalf("%s selected an unsafe key: %#v", plan.Name, plan)
		}
		plan.Included = true
	}
	store := openTestStore(t)
	anchor, err := store.Start(ctx, source, StartRequest{Name: "unusual", ConnectionKey: "unusual", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, source,
		`UPDATE nullable_primary SET value='updated' WHERE rowid=1`,
		`UPDATE descending_primary SET value='updated' WHERE rowid=1`,
		`UPDATE shadowed SET value='updated' WHERE _rowid_=1`,
		`UPDATE "table.with.dot" SET "value.with.dot"='changed' WHERE "id.key"=1`,
	)
	anchor, err = store.Scan(ctx, source, anchor.ID, false, nil)
	if err != nil || anchor.Updated != 4 || anchor.Inserted != 0 || anchor.Deleted != 0 {
		t.Fatalf("unusual row identities: %#v, err = %v", anchor, err)
	}
	rows, err := store.ListDiffRows(ctx, anchor.ID, "table.with.dot", 10)
	if err != nil || len(rows) != 1 || rows[0].Before["blob"].Text != "0x00ff80" || !strings.Contains(rows[0].Before["value.with.dot"].Text, "👩🏽‍💻\nline two") {
		t.Fatalf("exact unusual values lost: %#v, err = %v", rows, err)
	}
}

func TestSharedIdentityEncodingMatchesExistingAnchors(t *testing.T) {
	names := []string{"id", "text", "blob", "empty", "null", "float", "bool", "time"}
	types := []string{"INTEGER", "TEXT", "BLOB", "TEXT", "TEXT", "REAL", "BOOLEAN", "TIMESTAMP"}
	values := []any{int64(42), "தமிழ் 日本語 👩🏽‍💻\n\t" + strings.Repeat("wide row", 1000), []byte{0, 255, 128}, "", nil, -0.125, true, time.Unix(0, 123456).UTC()}
	for _, kind := range []KeyKind{KeyPrimary, KeyUnique, KeyFullRow} {
		for duplicate := 0; duplicate < 3; duplicate++ {
			rowBlob, rowHash, keyBlob, keyHash, err := encodeScannedIdentity(names, types, values, []string{"id", "text"}, kind, duplicateOccurrences(kind, duplicate, names, types, values))
			if err != nil {
				t.Fatal(err)
			}
			oldRow, oldHash, err := encodeScannedRow(names, types, values)
			if err != nil {
				t.Fatal(err)
			}
			occurrence := 0
			if kind == KeyFullRow {
				occurrence = duplicate
			}
			oldKey, oldKeyHash, err := encodeKey(oldRow, []string{"id", "text"}, kind, occurrence)
			if err != nil || !bytes.Equal(oldRow, rowBlob) || !bytes.Equal(oldHash, rowHash) || !bytes.Equal(oldKey, keyBlob) || !bytes.Equal(oldKeyHash, keyHash) {
				t.Fatalf("%s encoding changed existing identity, err = %v", kind, err)
			}
		}
	}
}

func TestExistingProfilerStoreMigratesBaselineMetadata(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE original(id INTEGER PRIMARY KEY)`)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, source, StartRequest{Name: "migration", ConnectionKey: "migration", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, source, `CREATE TABLE later(id INTEGER PRIMARY KEY)`, `INSERT INTO later VALUES(1)`)
	if _, err := store.Scan(ctx, source, anchor.ID, false, nil); err != nil {
		t.Fatal(err)
	}
	// SQLite supports dropping the new column; this reproduces a store schema
	// created by the previous dbterm version without a separate fixture binary.
	if _, err := store.db.Exec(`ALTER TABLE profiler_tables DROP COLUMN baseline_present`); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var columns int
	if err := store.db.QueryRow(`SELECT count(*) FROM pragma_table_info('profiler_tables') WHERE name='baseline_present'`).Scan(&columns); err != nil || columns != 1 {
		t.Fatalf("store upgrade missing baseline flag: %d, err = %v", columns, err)
	}
	anchor, err = store.Scan(ctx, source, anchor.ID, false, nil)
	if err != nil || anchor.SchemaChanges != 1 || anchor.Inserted != 1 {
		t.Fatalf("migrated anchor lost its original baseline: %#v, err = %v", anchor, err)
	}
}

func TestInterruptedBackupPairCannotBecomeLiveAfterReopen(t *testing.T) {
	ctx := t.Context()
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE t(id INTEGER PRIMARY KEY)`, `INSERT INTO t VALUES(1)`)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "report.db")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate exit after the baseline commit and before scanning the second
	// image. A resumable live snapshot in the same store must stay active.
	var ids []string
	for _, key := range []string{backupPairPrefix + "interrupted", "live"} {
		a, err := store.Start(ctx, source, StartRequest{Engine: config.SQLite, Name: key, ConnectionKey: key, Tables: plans}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	failed, err := reopened.GetAnchor(ctx, ids[0])
	if err != nil || failed.Status != StatusFailed || failed.Error == "" {
		t.Fatalf("interrupted pair: %+v %v", failed, err)
	}
	if _, err := reopened.Scan(ctx, source, failed.ID, true, nil); err == nil || !strings.Contains(err.Error(), "live connection") {
		t.Fatalf("pair was eligible for live scan: %v", err)
	}
	if err := reopened.DeleteAnchor(ctx, failed.ID); err != nil {
		t.Fatal(err)
	}
	if live, err := reopened.Scan(ctx, source, ids[1], true, nil); err != nil || live.Status != StatusComplete {
		t.Fatalf("unrelated resumable snapshot was lost: %+v %v", live, err)
	}
}

func TestSQLiteTypedSnapshotKeepsIndexOrder(t *testing.T) {
	ctx := t.Context()
	source := openTestDatabase(t)
	execTestSQL(t, source,
		`CREATE TABLE invoices(id INTEGER PRIMARY KEY, note TEXT)`,
		`CREATE TABLE "events.v2" ("key""part" TEXT NOT NULL, stamp TIMESTAMP NOT NULL, note TEXT, PRIMARY KEY(stamp,"key""part"))`,
		`CREATE TABLE unique_key(code TEXT NOT NULL UNIQUE, amount INTEGER)`)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil || len(plans) != 3 {
		t.Fatalf("plans: %+v, %v", plans, err)
	}
	for _, plan := range plans {
		for _, engine := range []config.DBType{config.SQLite, config.Turso, config.CloudflareD1} {
			query := snapshotQuery(Anchor{Engine: engine, snapshotVersion: snapshotVersionFor(engine)}, plan)
			rows, err := source.QueryContext(ctx, "EXPLAIN QUERY PLAN "+query)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var id, parent, unused int
				var detail string
				if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(detail, "TEMP B-TREE") {
					t.Errorf("snapshot sorts the entire table: %s (%s)", query, detail)
				}
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestSQLiteSnapshotReadsItsOriginalEncodingAfterReopen(t *testing.T) {
	ctx := context.Background()
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE events(id INTEGER PRIMARY KEY, stamp TIMESTAMP, payload TEXT)`,
		`INSERT INTO events VALUES(1,'2026-12-13 01:02:03', x'61')`)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "catalog.db")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	legacy := Anchor{ID: "legacy", Name: "legacy", ConnectionKey: "legacy", Engine: config.SQLite, Status: StatusActive, Consistency: ConsistencySnapshot, StartedAt: time.Now()}
	if err := store.insertAnchor(ctx, legacy, plans); err != nil {
		t.Fatal(err)
	}
	if _, err := store.captureBaselineTable(ctx, source, legacy, plans[0], nil); err != nil {
		t.Fatal(err)
	}
	fresh, err := store.Start(ctx, source, StartRequest{Engine: config.SQLite, Name: "fresh", ConnectionKey: "fresh", Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an upgrade from the development build with a SQLite-only marker.
	execTestSQL(t, store.db, `CREATE TABLE profiler_sqlite_storage_snapshots AS SELECT anchor_id FROM profiler_snapshot_encodings`,
		`DROP TABLE profiler_snapshot_encodings`)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for _, id := range []string{legacy.ID, fresh.ID} {
		a, err := reopened.Scan(ctx, source, id, false, nil)
		if err != nil || a.Inserted+a.Updated+a.Deleted+a.SchemaChanges != 0 {
			t.Fatalf("%s: unchanged snapshot reported changes: %+v %v", id, a, err)
		}
	}
	execTestSQL(t, source, `UPDATE events SET stamp='2026-12-13T01:02:03', payload='a'`)
	a, err := reopened.Scan(ctx, source, fresh.ID, true, nil)
	if err != nil || a.Updated != 1 {
		t.Fatalf("storage changes lost after reopen: %+v %v", a, err)
	}
}

func TestSnapshotEncodingMismatchPreservesReports(t *testing.T) {
	ctx := t.Context()
	store := openTestStore(t)
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE items(id INTEGER PRIMARY KEY, v TEXT)`, `INSERT INTO items VALUES(1,'before')`)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	a, err := store.Start(ctx, source, StartRequest{Engine: config.SQLite, Name: "preview", ConnectionKey: "preview", Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, source, `UPDATE items SET v='after'`)
	if report, err := store.Scan(ctx, source, a.ID, false, nil); err != nil || report.Updated != 1 {
		t.Fatalf("setup: %+v %v", report, err)
	}
	// An older reader must not overwrite or retire a newer active capture.
	execTestSQL(t, store.db, `UPDATE profiler_snapshot_encodings SET version=999`)
	if _, err := store.Scan(ctx, source, a.ID, true, nil); err == nil || !strings.Contains(err.Error(), "unsupported snapshot encoding") {
		t.Fatalf("future encoding accepted: %v", err)
	}
	if current, err := store.GetAnchor(ctx, a.ID); err != nil || current.Status != StatusActive {
		t.Fatalf("future capture retired: %+v %v", current, err)
	}
	// An unversioned DuckDB preview is known to be incompatible. Reject it
	// before reading the source rather than publishing a false mass change.
	execTestSQL(t, store.db, `DELETE FROM profiler_snapshot_encodings`)
	if _, err := store.db.Exec(`UPDATE profiler_anchors SET engine=? WHERE id=?`, config.DuckDB, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(ctx, source, a.ID, true, nil); err == nil || !strings.Contains(err.Error(), "obsolete DuckDB") {
		t.Fatalf("unmarked DuckDB snapshot accepted: %v", err)
	}
	if current, err := store.GetAnchor(ctx, a.ID); err != nil || current.Status != StatusFailed {
		t.Fatalf("obsolete capture still active: %+v %v", current, err)
	}
	rows, err := store.ListDiffRows(ctx, a.ID, "items", 10)
	if err != nil || len(rows) != 1 || rows[0].Before["v"].Text != "before" || rows[0].After["v"].Text != "after" {
		t.Fatalf("saved report lost: %+v %v", rows, err)
	}
	if h, err := store.HighlightsForValues(ctx, a.ID, "items", []string{"id"}, nil, [][]any{{int64(1)}}); err != nil || len(h) != 0 {
		t.Fatalf("guessed highlights for incompatible keys: %+v, %v", h, err)
	}
}

func TestLegacySQLiteHighlightsUseOriginalDriverKeys(t *testing.T) {
	ctx := t.Context()
	source := openTestDatabase(t)
	execTestSQL(t, source,
		`CREATE TABLE items(k text PRIMARY KEY NOT NULL, v TEXT)`,
		`INSERT INTO items VALUES(x'61','old'), ('b','old'), ('c','unchanged')`,
		`CREATE TABLE events(day DATE NOT NULL, stamp timestamp NOT NULL, v TEXT, PRIMARY KEY(day,stamp))`,
		`INSERT INTO events VALUES('2026-12-13','2026-12-13 01:02:03.123456789+05:45','old'),
			('2026-12-14','2026-12-14T01:02:03Z','old'), ('not a date','not a time','old')`)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	store := openTestStore(t)
	legacy := Anchor{ID: "old", Name: "old", ConnectionKey: "old", Engine: config.SQLite, Status: StatusActive, Consistency: ConsistencySnapshot, StartedAt: time.Now()}
	if err := store.insertAnchor(ctx, legacy, plans); err != nil {
		t.Fatal(err)
	}
	for _, plan := range plans {
		if _, err := store.captureBaselineTable(ctx, source, legacy, plan, nil); err != nil {
			t.Fatal(err)
		}
	}
	execTestSQL(t, source, `UPDATE items SET v='new' WHERE v='old'`, `UPDATE events SET v='new'`)
	if report, err := store.Scan(ctx, source, legacy.ID, true, nil); err != nil || report.Updated != 5 {
		t.Fatalf("legacy report: %+v %v", report, err)
	}
	// The first visible BLOB sets the grid type, but the legacy snapshot
	// used the declared type for both the BLOB and the following text.
	for _, tc := range []struct {
		table        string
		names, types []string
		rows         [][]any
		want         int
	}{
		{"items", []string{"k"}, []string{"BLOB"}, [][]any{{[]byte("a")}, {"b"}, {"c"}}, 2},
		{"events", []string{"day", "stamp"}, []string{"DATE", "TIMESTAMP"}, [][]any{
			{"2026-12-13", "2026-12-13 01:02:03.123456789+05:45"},
			{"2026-12-14", "2026-12-14T01:02:03Z"},
			{"not a date", "not a time"},
			{"2026-12-13", "2026-12-13 01:02:03.123456788+05:45"},
		}, 3},
	} {
		highlights, err := store.HighlightsForValues(ctx, legacy.ID, tc.table, tc.names, tc.types, tc.rows)
		if err != nil || len(highlights) != tc.want {
			t.Errorf("%s highlights: %+v, %v", tc.table, highlights, err)
		}
		for i, h := range highlights {
			if h.Index != i || h.Kind != DiffUpdated || len(h.ChangedColumns) != 1 || h.ChangedColumns[0] != "v" {
				t.Errorf("%s wrong highlight: %+v", tc.table, h)
			}
		}
	}
}

func TestLegacyNullableSQLitePrimaryKeyRequiresFreshAnchorAndPreservesReport(t *testing.T) {
	ctx := context.Background()
	source := openTestDatabase(t)
	execTestSQL(t, source, `CREATE TABLE items(code TEXT PRIMARY KEY, value TEXT)`, `INSERT INTO items VALUES('a','before'),('b','untouched')`)
	store := openTestStore(t)
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	legacy := plans[0]
	legacy.KeyKind, legacy.KeyColumns, legacy.Included = KeyPrimary, []string{"code"}, true
	for index := range legacy.Columns {
		if legacy.Columns[index].PrimaryPos > 0 {
			legacy.Columns[index].Nullable = false
		}
	}
	anchor := Anchor{ID: "legacy-anchor", Name: "old capture", ConnectionKey: "legacy", Engine: config.SQLite, Status: StatusActive, Consistency: ConsistencySnapshot, StartedAt: time.Now()}
	if err := store.insertAnchor(ctx, anchor, []TablePlan{legacy}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.captureBaselineTable(ctx, source, anchor, legacy, nil); err != nil {
		t.Fatal(err)
	}
	// Retain a previous successful report, as an upgraded user's store would.
	if _, err := store.db.Exec(`INSERT INTO profiler_diff_rows(anchor_id,table_name,key_hash,key_blob,kind,before_blob,after_blob,changed_columns_json)
		SELECT anchor_id,table_name,key_hash,key_blob,'updated',row_blob,row_blob,'[]' FROM profiler_baseline_rows WHERE anchor_id=? LIMIT 1`, anchor.ID); err != nil {
		t.Fatal(err)
	}
	before, err := store.ListDiffRows(ctx, anchor.ID, "items", 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(ctx, source, anchor.ID, false, nil); err == nil || !strings.Contains(err.Error(), "Create a new anchor") {
		t.Fatalf("legacy identity was silently replaced: %v", err)
	}
	after, err := store.ListDiffRows(ctx, anchor.ID, "items", 10)
	if err != nil {
		t.Fatal(err)
	}
	beforeJSON, _ := json.Marshal(before)
	afterJSON, _ := json.Marshal(after)
	if len(before) != 1 || !bytes.Equal(beforeJSON, afterJSON) {
		t.Fatalf("legacy report changed: before=%s after=%s", beforeJSON, afterJSON)
	}
	restored, err := store.GetAnchor(ctx, anchor.ID)
	if err != nil || restored.Status != StatusFailed {
		t.Fatalf("legacy anchor status was lost: %#v, err = %v", restored, err)
	}
	var baselineRows int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM profiler_baseline_rows WHERE anchor_id=?`, anchor.ID).Scan(&baselineRows); err != nil || baselineRows != 2 {
		t.Fatalf("legacy baseline changed: rows=%d, err=%v", baselineRows, err)
	}
	replacement, err := store.Start(ctx, source, StartRequest{Name: "new capture", ConnectionKey: anchor.ConnectionKey, Engine: config.SQLite, Tables: plans}, nil)
	if err != nil || replacement.Status != StatusActive {
		t.Fatalf("legacy anchor blocks replacement capture: %#v, err = %v", replacement, err)
	}
	retained, err := store.ListDiffRows(ctx, anchor.ID, "items", 10)
	if err != nil {
		t.Fatal(err)
	}
	retainedJSON, _ := json.Marshal(retained)
	if !bytes.Equal(beforeJSON, retainedJSON) {
		t.Fatal("replacement capture changed the legacy anchor's saved report")
	}
}

// Duplicate counts are supplied separately so this compatibility check uses
// the legacy encoding as its oracle rather than duplicating its implementation.
func duplicateOccurrences(kind KeyKind, occurrence int, names, types []string, values []any) map[[32]byte]int {
	counts := make(map[[32]byte]int)
	if kind == KeyFullRow {
		_, hash, _ := encodeScannedRow(names, types, values)
		var key [32]byte
		copy(key[:], hash)
		counts[key] = occurrence
	}
	return counts
}
