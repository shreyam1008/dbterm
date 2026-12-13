package changeprofiler

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestD1FullWidthKeylessSnapshot(t *testing.T) {
	ctx := t.Context()
	source := openTestDatabase(t)
	store := openTestStore(t)
	// D1 limits both the table and the result set to 100 columns, and SQL
	// text to 100,000 bytes. Long identifiers matter in a typed projection.
	table := strings.Repeat("a", 64)
	var fields []string
	for i := range 100 {
		fields = append(fields, fmt.Sprintf("c%063d", i))
	}
	execTestSQL(t, source,
		`CREATE TABLE `+table+` (`+strings.Join(fields, ",")+`)`,
		`INSERT INTO `+table+` (`+fields[99]+`) VALUES(1),(1),(2)`)
	plans, err := Preflight(ctx, source, config.CloudflareD1)
	if err != nil || len(plans) != 1 || plans[0].KeyKind != KeyFullRow || !slices.Contains(plans[0].Risks, RiskKeyless) {
		t.Fatalf("keyless preflight: %+v %v", plans, err)
	}
	plans[0].Included = true
	a, err := store.Start(ctx, source, StartRequest{Engine: config.CloudflareD1, ConnectionKey: "d1", Name: "wide", Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if size := len(snapshotQuery(a, plans[0])); size > 100_000 {
		t.Fatalf("D1 projection exceeds SQL limit: %d bytes", size)
	}
	execTestSQL(t, source, `DELETE FROM `+table+` WHERE rowid=1`)
	report, err := store.Scan(ctx, source, a.ID, true, nil)
	if err != nil || report.Deleted != 1 || report.Updated+report.Inserted+report.SchemaChanges != 0 {
		t.Fatalf("duplicate count: %+v %v", report, err)
	}
}

// Keys recorded by the v0.13.0 profiler with the D1 raw and libSQL HTTP
// clients. There is no driver type metadata; Hrana parsed only some dates.
func TestLegacyRemoteSQLiteHighlights(t *testing.T) {
	ctx := t.Context()
	values := [][]any{
		{"2026-12-12 14:02:58.1234+05:45", int64(1), "2026-12-12"},
		{"2026-12-13T15:12:00Z", int64(2), "2026-12-13"},
		{"2026-12-14T15:12:00", int64(3), "2026-12-14"},
		{"2026-12-12 14:02:58.1234+05:45", int64(9007199254740993), "2026-12-12"},
	}
	for engine, keys := range map[config.DBType][]string{
		config.CloudflareD1: {
			`{"r":{"c":[{"n":"id","k":"float","v":"3ff0000000000000"},{"n":"day","k":"text","v":"2026-12-12"},{"n":"ts","k":"text","v":"2026-12-12 14:02:58.1234+05:45"}]}}`,
			`{"r":{"c":[{"n":"id","k":"float","v":"4000000000000000"},{"n":"day","k":"text","v":"2026-12-13"},{"n":"ts","k":"text","v":"2026-12-13T15:12:00Z"}]}}`,
			// 2^53 and 2^53+1 would both map to this legacy key.
			`{"r":{"c":[{"n":"id","k":"float","v":"4340000000000000"},{"n":"day","k":"text","v":"2026-12-12"},{"n":"ts","k":"text","v":"2026-12-12 14:02:58.1234+05:45"}]}}`,
		},
		config.Turso: {
			`{"r":{"c":[{"n":"id","k":"int","v":"1"},{"n":"day","k":"text","v":"2026-12-12"},{"n":"ts","k":"time","v":"2026-12-12T14:02:58.1234+05:45"}]}}`,
			`{"r":{"c":[{"n":"id","k":"int","v":"2"},{"n":"day","k":"text","v":"2026-12-13"},{"n":"ts","k":"text","v":"2026-12-13T15:12:00Z"}]}}`,
		},
	} {
		t.Run(string(engine), func(t *testing.T) {
			store := openTestStore(t)
			plan := TablePlan{Name: "legacy", KeyKind: KeyPrimary, KeyColumns: []string{"ts", "day", "id"},
				Columns: []Column{{Name: "id", Type: "INTEGER"}, {Name: "day", Type: "DATE"}, {Name: "ts", Type: "TIMESTAMP"}}}
			anchor := Anchor{ID: "old", Engine: engine, Status: StatusComplete}
			if err := store.insertAnchor(ctx, anchor, []TablePlan{plan}); err != nil {
				t.Fatal(err)
			}
			for _, key := range keys {
				hash := sha256.Sum256([]byte(key))
				if _, err := store.db.ExecContext(ctx, `INSERT INTO profiler_diff_rows
					(anchor_id,table_name,key_hash,key_blob,kind,changed_columns_json)
					VALUES('old','legacy',?,?,'updated','["msg"]')`, hash[:], []byte(key)); err != nil {
					t.Fatal(err)
				}
			}
			h, err := store.HighlightsForValues(ctx, "old", "legacy", []string{"ts", "id", "day"}, nil, values)
			if err != nil || len(h) != 2 || h[0].Index != 0 || h[1].Index != 1 {
				t.Fatalf("legacy highlights: %+v %v", h, err)
			}
		})
	}
}

func TestRemoteSQLiteSnapshotPreservesStorageAndKeys(t *testing.T) {
	for _, engine := range []config.DBType{config.Turso, config.CloudflareD1} {
		t.Run(string(engine), func(t *testing.T) {
			ctx := t.Context()
			source := openTestDatabase(t)
			execTestSQL(t, source,
				`CREATE TABLE events(id PRIMARY KEY NOT NULL, payload TEXT, binarydata BLOB, zero TEXT, stamp TIMESTAMP, amount INTEGER, untyped, note TEXT)`,
				`INSERT INTO events VALUES(1,x'61',x'ff',x'','2026-12-13 01:02:03',9007199254740992,42,'hello')`,
				`INSERT INTO events(id,note) VALUES ('1','untouched'),(x'31','untouched'),(2,'remove')`,
				`CREATE TABLE "un.keyed"("i""d" TEXT)`,
				`INSERT INTO "un.keyed"(rowid,"i""d") VALUES (9007199254740993,'i123')`)
			plans, err := Preflight(ctx, source, engine)
			if err != nil || len(plans) != 2 {
				t.Fatalf("preflight: %+v %v", plans, err)
			}
			for i := range plans {
				plans[i].Included = true
			}
			path := filepath.Join(t.TempDir(), "catalog.db")
			store, err := OpenStore(path)
			if err != nil {
				t.Fatal(err)
			}
			a, err := store.Start(ctx, source, StartRequest{Engine: engine, Name: "remote", ConnectionKey: "remote", Tables: plans}, nil)
			if err != nil {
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
			if initial, err := store.Scan(ctx, source, a.ID, false, nil); err != nil || initial.Inserted+initial.Updated+initial.Deleted != 0 {
				t.Fatalf("unchanged scan: %+v %v", initial, err)
			}
			execTestSQL(t, source,
				`UPDATE events SET payload='a', binarydata=x'fe', zero='', stamp='2026-12-13T01:02:03', amount=9007199254740993, untyped=42.0, note='नेपाल' WHERE id=1`,
				`DELETE FROM events WHERE id=2`,
				`INSERT INTO events(id,note) VALUES (9007199254740993,'new')`,
				`UPDATE "un.keyed" SET "i""d"='t'`)
			final, err := store.Scan(ctx, source, a.ID, true, nil)
			if err != nil || final.Inserted != 1 || final.Deleted != 1 || final.Updated != 2 {
				t.Fatalf("wrong row counts: %+v, %v", final, err)
			}
			rows, err := store.ListDiffRows(ctx, a.ID, "events", 10)
			if err != nil || len(rows) != 3 {
				t.Fatalf("report: %+v %v", rows, err)
			}
			found := false
			for _, row := range rows {
				if row.Kind != DiffUpdated {
					continue
				}
				found = true
				want := []string{"payload", "binarydata", "zero", "stamp", "amount", "untyped", "note"}
				if !slices.Equal(row.ChangedColumns, want) || row.Before["zero"].Kind != "bytes" ||
					row.After["zero"].Kind != "text" || row.After["amount"].Text != "9007199254740993" ||
					row.After["binarydata"].Text != "0xfe" || row.After["stamp"].Text != "2026-12-13T01:02:03" {
					t.Fatalf("changed values: %+v", row)
				}
			}
			if !found {
				t.Fatal("expected an update in events")
			}
			rows, err = store.ListDiffRows(ctx, a.ID, "un.keyed", 10)
			if err != nil || len(rows) != 1 || rows[0].Before["__dbterm_rowid"].Text != "9007199254740993" ||
				rows[0].Before[`i"d`].Text != "i123" || rows[0].After[`i"d`].Text != "t" {
				t.Fatalf("rowid changes: %+v %v", rows, err)
			}
			values := [][]any{{[]byte("1")}, {int64(1)}, {"1"}, {int64(9007199254740993)}}
			h, err := store.HighlightsForValues(ctx, a.ID, "events", []string{"id"}, []string{""}, values)
			if err != nil || len(h) != 2 || h[0].Index != 1 || h[1].Index != 3 {
				t.Fatalf("highlights: %+v %v", h, err)
			}
		})
	}
}
