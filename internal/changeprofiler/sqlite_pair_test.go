package changeprofiler

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestOrderedBackupTablesMatchSequentialReport(t *testing.T) {
	ctx := t.Context()
	before, after := openTestDatabase(t), openTestDatabase(t)
	for _, db := range []*sql.DB{before, after} {
		db.SetMaxOpenConns(1)
		execTestSQL(t, db, `CREATE TABLE orders(note, "order id" INTEGER PRIMARY KEY NOT NULL, other TEXT, gen AS (typeof(note)));
			INSERT INTO orders(note,"order id",other) VALUES
			('left',-9223372036854775808,'drop'),(NULL,-9,''),(1,-1,'a'),(1,0,'b'),
			(1.0,2,'a'),(x'',3,'x'),(CAST(x'ff' AS TEXT),5,'A'||char(0)||'B'),
			('same',7,'stay'),('end',9223372036854775807,NULL);
			CREATE TABLE down(k INTEGER PRIMARY KEY DESC NOT NULL, note);
			CREATE TABLE wo(k INTEGER PRIMARY KEY, note) WITHOUT ROWID;
			CREATE TABLE narrow(k INT PRIMARY KEY NOT NULL, note);
			CREATE TABLE implicit(note); INSERT INTO implicit VALUES('one'),('one');
			CREATE TABLE layout(id INTEGER PRIMARY KEY,n); INSERT INTO layout VALUES(1,'one');
			CREATE TABLE empty(id INTEGER PRIMARY KEY);
			CREATE TABLE strict_table(id INTEGER PRIMARY KEY, note TEXT) STRICT;
			INSERT INTO strict_table VALUES (1,'hello');
			CREATE TABLE mixed(id INTEGER PRIMARY KEY, note);
			INSERT INTO mixed VALUES(1,'same');
			INSERT INTO down VALUES ('text','old'); INSERT INTO wo VALUES ('text','old');
			INSERT INTO narrow VALUES ('text','old')`)
	}
	execTestSQL(t, before, `CREATE TABLE dropped(id INTEGER PRIMARY KEY); INSERT INTO dropped VALUES (9)`)
	execTestSQL(t, after, `CREATE TABLE added(id INTEGER PRIMARY KEY); INSERT INTO added VALUES (33);
		DELETE FROM orders WHERE "order id" IN (-9223372036854775808,2);
		INSERT INTO orders(note,"order id") VALUES('first',-100),('extra',4);
		UPDATE orders SET note='' WHERE "order id"=-9;
		UPDATE orders SET note=1.0 WHERE "order id"=-1;
		UPDATE orders SET note='1',other=x'62' WHERE "order id"=0;
		UPDATE orders SET note=CAST(x'fe' AS TEXT),other='A'||char(0)||'C' WHERE "order id"=5;
		UPDATE orders SET other='' WHERE "order id"=9223372036854775807;
		DELETE FROM implicit WHERE rowid=1; UPDATE down SET note='changed'; UPDATE wo SET note='changed'; UPDATE narrow SET note='changed';
		ALTER TABLE layout ADD COLUMN another;
		DROP TABLE mixed; CREATE TABLE mixed(id INTEGER PRIMARY KEY DESC NOT NULL, note);
		INSERT INTO mixed VALUES ('also text','other');
		INSERT INTO empty VALUES(1); DELETE FROM strict_table`)
	plans, err := Preflight(ctx, before, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	for i := range plans {
		plans[i].Included = true
	}
	store := openTestStore(t)
	old, err := store.Start(ctx, before, StartRequest{Name: "sequential", Engine: config.SQLite, ConnectionKey: backupPairPrefix + "old", Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	old, err = store.scanSnapshotLocked(ctx, after, old, true, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Fail if any eligible table silently falls back to copying every row.
	execTestSQL(t, store.db, `CREATE TRIGGER skip_baseline BEFORE INSERT ON profiler_baseline_rows WHEN NEW.table_name IN ('orders','empty','strict_table') BEGIN SELECT RAISE(ABORT,'unexpected baseline'); END`)
	got, err := store.CompareBackups(ctx, before, after, config.SQLite, "ordered", "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := store.TableSummaries(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	summaries, err := store.TableSummaries(ctx, got.ID)
	if err != nil || !reflect.DeepEqual(want, summaries) || len(want) != 11 {
		t.Fatalf("summaries: %+v vs %+v (%v)", summaries, want, err)
	}
	for _, s := range summaries {
		if s.SchemaChanged && s.SchemaDetails == "" {
			t.Errorf("%s: schema change missing", s.Name)
		}
		left, err := store.ListDiffRows(ctx, old.ID, s.Name, 100)
		if err != nil {
			t.Fatal(err)
		}
		right, err := store.ListDiffRows(ctx, got.ID, s.Name, 100)
		if err != nil || !reflect.DeepEqual(left, right) {
			t.Fatalf("%s: ordered %+v, sequential %+v, err %v", s.Name, right, left, err)
		}
	}
	if sameSQLiteValue(0.0, math.Copysign(0, -1)) || sameSQLiteValue("a", sql.RawBytes("a")) || sameSQLiteValue(int64(1), 1.0) {
		t.Fatal("coerced distinct storage values")
	}
}

func TestOrderedBackupCancelAndRetry(t *testing.T) {
	before, after := openTestDatabase(t), openTestDatabase(t)
	for _, db := range []*sql.DB{before, after} {
		db.SetMaxOpenConns(1)
		execTestSQL(t, db, `CREATE TABLE records(id INTEGER PRIMARY KEY);INSERT INTO records VALUES(-5),(0),(12)`)
	}
	execTestSQL(t, after, `DELETE FROM records; INSERT INTO records VALUES(-8),(14)`)
	store := openTestStore(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := store.CompareBackups(ctx, before, after, config.SQLite, "cancel", "", func(p Progress) {
		if p.Phase == "comparing" && p.Rows > 0 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if anchors, err := store.ListAnchors(t.Context()); err != nil || len(anchors) != 0 {
		t.Fatalf("incomplete report: %+v %v", anchors, err)
	}
	result, err := store.CompareBackups(t.Context(), before, after, config.SQLite, "retry", "", nil)
	if err != nil || result.Inserted != 2 || result.Deleted != 3 {
		t.Fatalf("retry: %+v %v", result, err)
	}
}
