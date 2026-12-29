package changeprofiler

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestSnapshotIntegerKeyMatchesCodec(t *testing.T) {
	names := []string{"v", `a "quoted" <π> & ID`}
	types := []string{"", "integer"}
	plan := TablePlan{KeyKind: KeyPrimary, KeyColumns: names[1:], rowIDPrimary: true}
	a := Anchor{Engine: config.SQLite, snapshotVersion: typedSnapshotVersion}
	k := snapshotIntegerKey(a, plan, names, types)
	if k == nil {
		t.Fatal("missed a rowid alias")
	}
	for _, value := range []any{int64(math.MinInt64), int64(0), int64(math.MaxInt64), "0", nil, sql.RawBytes("0")} {
		values := []any{"other", value}
		row := normalizedRow(names, types, values)
		_, _, key, hash, err := k.identity(row, values, plan, nil)
		want, digest, e := encodeRowKey(row, plan.KeyColumns, KeyPrimary, 0)
		if err != nil || e != nil || !bytes.Equal(key, want) || !bytes.Equal(hash, digest) {
			t.Fatalf("key for %v = %s, want %s: %v, %v", value, key, want, err, e)
		}
	}
	for _, anchor := range []Anchor{{Engine: config.SQLite}, {Engine: config.DuckDB, snapshotVersion: typedSnapshotVersion}, {Engine: config.Turso, snapshotVersion: remoteSnapshotVersion}} {
		if snapshotIntegerKey(anchor, plan, names, types) != nil {
			t.Fatal("unexpected local identity")
		}
	}
	names[1] = strings.Repeat("w", 4096)
	if snapshotIntegerKey(a, plan, names, types) != nil {
		t.Fatal("accepted oversized layout")
	}
}

func TestOrderedBaselineMatchesLookup(t *testing.T) {
	ctx := t.Context()
	db, store := openTestDatabase(t), openTestStore(t)
	execTestSQL(t, db, `CREATE TABLE t(v, "π id" INTEGER PRIMARY KEY);
		INSERT INTO t VALUES ('old',-9223372036854775808),(1,-9),(2,-1),(NULL,0),(x'',3),(4,8),(5,9223372036854775807)`)
	plans, err := Preflight(ctx, db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	p := plans[0]
	p.Included, p.EstimatedRows = true, 7
	anchor, err := store.Start(ctx, db, StartRequest{Engine: config.SQLite, Tables: []TablePlan{p}, ConnectionKey: "t", Name: "orders"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the same merge with a small fixture. A failing trigger catches
	// silent use of the lookup path, which records every matched key.
	for _, mutation := range []string{
		`UPDATE t SET v=CAST(x'ff' AS TEXT) WHERE "π id"=-9223372036854775808;
		DELETE FROM t WHERE "π id" IN (-9,0,8); INSERT INTO t VALUES (1,-8),(2,1),(3,9)`,
		`UPDATE t SET v=zeroblob(18000); DELETE FROM t WHERE "π id">=3`,
		`DELETE FROM t; INSERT INTO t VALUES (3,-12),(2,4)`,
		`DELETE FROM t`,
	} {
		execTestSQL(t, db, mutation)
		compare := func(ordered bool) []DiffRow {
			tx, err := store.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.Exec(`DELETE FROM profiler_diff_rows; DELETE FROM profiler_seen_rows`); err != nil {
				t.Fatal(err)
			}
			baseline := p
			if !ordered {
				baseline.EstimatedRows = maxCompactRows + 1
			}
			if err := compareSnapshotRows(ctx, db, tx, anchor, p, &baseline, nil, ordered); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			rows, err := store.ListDiffRows(ctx, anchor.ID, "t", 100)
			if err != nil || len(rows) == 0 {
				t.Fatalf("missing diff: %v", err)
			}
			return rows
		}
		want := compare(false)
		execTestSQL(t, store.db, `CREATE TRIGGER no_seen BEFORE INSERT ON profiler_seen_rows BEGIN SELECT RAISE(ABORT,'lookup'); END`)
		got := compare(true)
		execTestSQL(t, store.db, `DROP TRIGGER no_seen`)
		if !reflect.DeepEqual(got, want) {
			t.Fatal("ordered diff disagrees with lookup for", mutation)
		}
	}
}

func TestOrderedBaselineRollbackAndCancellation(t *testing.T) {
	ctx := t.Context()
	db, store := openTestDatabase(t), openTestStore(t)
	execTestSQL(t, db, `CREATE TABLE t(id INTEGER PRIMARY KEY,v); INSERT INTO t VALUES(1,1),(2,2),(4000000,3)`)
	plans, err := Preflight(ctx, db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	plans[0].Included = true
	a, err := store.Start(ctx, db, StartRequest{Engine: config.SQLite, Tables: plans, ConnectionKey: "t", Name: "late"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Force an end-of-stream count mismatch after writing tentative changes.
	execTestSQL(t, store.db, `UPDATE profiler_tables SET baseline_rows=1048577`)
	execTestSQL(t, db, `UPDATE t SET v=4 WHERE id=1; DELETE FROM t WHERE id=2; INSERT INTO t VALUES (3,'new')`)
	report, err := store.Scan(ctx, db, a.ID, false, nil)
	if err != nil || report.Inserted != 1 || report.Updated != 1 || report.Deleted != 1 {
		t.Fatalf("late retry: %+v, %v", report, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err = store.Scan(canceled, db, a.ID, true, func(p Progress) {
		if p.Phase == "comparing" && p.Rows == 1 {
			cancel()
		}
	})
	if err == nil || !errors.Is(canceled.Err(), context.Canceled) {
		t.Fatalf("scan completed after cancellation: %v", err)
	}
	after, err := store.GetAnchor(ctx, a.ID)
	if err != nil || after.Status != StatusActive || !after.LastScannedAt.Equal(report.LastScannedAt) {
		t.Fatalf("changed prior report: %+v, %v", after, err)
	}
	// A failed catalog write must abort, even when the count would later
	// invalidate the ordered scan. A retry could hide the original error.
	execTestSQL(t, store.db, `CREATE TRIGGER reject_change BEFORE INSERT ON profiler_diff_rows
		WHEN NOT EXISTS (SELECT 1 FROM profiler_seen_rows) BEGIN SELECT RAISE(ABORT,'catalog write failed'); END`)
	_, err = store.Scan(ctx, db, a.ID, true, nil)
	if err == nil || !strings.Contains(err.Error(), "catalog write failed") {
		t.Fatalf("expected a catalog error, got %v", err)
	}
	execTestSQL(t, store.db, `DROP TRIGGER reject_change`)
	after, err = store.GetAnchor(ctx, a.ID)
	if err != nil || after.Status != StatusActive || !after.LastScannedAt.Equal(report.LastScannedAt) {
		t.Fatalf("catalog error replaced prior report: %+v, %v", after, err)
	}
	// Even a well-hashed decimal text key must never pair with an integer.
	key, hash, err := encodeRowKey(normalizedRow([]string{"id"}, []string{"INTEGER"}, []any{"1"}), []string{"id"}, KeyPrimary, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`UPDATE profiler_baseline_rows SET key_hash=?,key_blob=? WHERE instr(key_blob,'"v":"1"')>0`, hash, key); err != nil {
		t.Fatal(err)
	}
	retry, err := store.Scan(ctx, db, a.ID, true, nil)
	if err != nil || retry.Inserted != 2 || retry.Updated != 0 || retry.Deleted != 2 {
		t.Fatalf("mixed keys: %+v, %v", retry, err)
	}
}
