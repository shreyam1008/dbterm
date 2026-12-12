package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	profiler "github.com/shreyam1008/dbterm/internal/changeprofiler"
)

func TestCatalogsRespectLiteralTemporaryDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not permit question marks in filenames")
	}
	dir := t.TempDir()
	sub := filepath.Join(dir, "tag?stage #100%")
	store, err := profiler.OpenStore(filepath.Join(sub, "report.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	jobs, err := OpenStore(filepath.Join(sub, "backups.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer jobs.Close()
	if _, err := os.Stat(filepath.Join(dir, "tag")); !os.IsNotExist(err) {
		t.Fatal("opened a truncated path outside the staging directory")
	}
	for _, filename := range []string{"report.db", "backups.db"} {
		if info, err := os.Stat(filepath.Join(sub, filename)); err != nil || info.Size() == 0 {
			t.Fatalf("catalog missing at exact path: %s, %v", filename, err)
		}
	}
}

func TestCompareSQLiteStorageClassesAndRawText(t *testing.T) {
	dir := t.TempDir()
	store, err := profiler.OpenStore(filepath.Join(dir, "reports.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const schema = `CREATE TABLE t(id INTEGER PRIMARY KEY, raw, msg TEXT, loose, mixed TEXT, happened TIMESTAMP, invalid TEXT, sample TEXT);`
	before, after := filepath.Join(dir, "one.db"), filepath.Join(dir, "two.db")
	createRestoreSQLiteDatabase(t, before, schema+`INSERT INTO t VALUES(1,x'ff',x'ff',x'61',x'61','2026-01-01 01:00:00',CAST(x'ff' AS TEXT),'a'||char(0)||'b');`)
	createRestoreSQLiteDatabase(t, after, schema+`INSERT INTO t VALUES(1,x'fe',x'fe','a','a','2026-01-01T01:00:00',CAST(x'fe' AS TEXT),'a'||char(0)||'c');`)
	ctx := context.Background()
	report, err := CompareImages(ctx, store, before, after, InspectOptions{}, nil)
	if err != nil || report.Updated != 1 || report.SchemaChanges != 0 {
		t.Fatalf("storage class changes missed: %+v %v", report, err)
	}
	rows, err := store.ListDiffRows(ctx, report.ID, "t", 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("changed rows: %+v %v", rows, err)
	}
	r := rows[0]
	if !slices.Equal(r.ChangedColumns, []string{"raw", "msg", "loose", "mixed", "happened", "invalid", "sample"}) ||
		r.Before["raw"].Text != "0xff" || r.After["msg"].Text != "0xfe" ||
		r.Before["mixed"].Kind != "bytes" || r.After["mixed"].Kind != "text" ||
		r.Before["happened"].Text != "2026-01-01 01:00:00" || r.After["happened"].Text != "2026-01-01T01:00:00" ||
		r.Before["invalid"].Kind != "text-bytes" || r.After["invalid"].Text != "0xfe" || r.After["sample"].Text != "a\x00c" {
		t.Fatalf("wrong storage identity or truncated data: %+v", r)
	}
}

func TestCompareSQLiteBackupsVerifiedImagesAndPortableKeys(t *testing.T) {
	dir := t.TempDir()
	store, err := profiler.OpenStore(filepath.Join(dir, "reports.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	makeImage := func(name, statements string) []byte {
		t.Helper()
		path := filepath.Join(dir, name)
		createRestoreSQLiteDatabase(t, path, statements)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	const schema = `CREATE TABLE orders(id INTEGER PRIMARY KEY, note TEXT, data BLOB);
		CREATE TABLE labels(name TEXT);`
	one := makeImage("one.db", schema+`
		INSERT INTO orders VALUES(9,NULL,x'ff'),(10,'old',NULL);
		INSERT INTO labels(rowid,name) VALUES(8,'repeat'),(20,'repeat'),(30,'keep');`)
	two := makeImage("two.db", schema+`
		INSERT INTO orders VALUES(9,'',x'00'),(12,'東京',NULL);
		INSERT INTO labels VALUES('keep'),('repeat');
		CREATE TABLE extra(id INTEGER PRIMARY KEY);`)
	before := writeInspectionFixture(t, "one.gz", gzipFixture(t, one))
	sealed, key := ageFixture(t, zstdFixture(t, two), false)
	after := writeInspectionFixture(t, "two.zst.age", sealed)
	opts := InspectOptions{AgeIdentityPath: writeInspectionFixture(t, "key", []byte(key.String()+"\n"))}
	ctx := context.Background()
	if _, err := CompareImages(ctx, store, before, after, InspectOptions{}, nil); err == nil {
		t.Fatal("locked image accepted")
	}
	checkedLock := false
	report, err := CompareImages(ctx, store, before, after, opts, func(p profiler.Progress) {
		if p.Phase == "capturing" && !checkedLock {
			checkedLock = true
			other, err := profiler.OpenStore(filepath.Join(dir, "reports.db"))
			if err == nil {
				other.Close()
				t.Fatal("second terminal ran interrupted-operation recovery during comparison")
			}
			if !strings.Contains(err.Error(), "another checkpoint operation") {
				t.Fatal(err)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !checkedLock || report.Status != profiler.StatusComplete || report.Inserted != 1 || report.Deleted != 2 || report.Updated != 1 || report.SchemaChanges != 1 {
		t.Fatalf("wrong diff, possibly paired by unstable rowids: %+v", report)
	}
	found := false
	if err := store.WalkDiffRows(ctx, report.ID, "orders", func(row profiler.DiffRow) error {
		if row.Kind == profiler.DiffUpdated {
			found = row.Before["note"].Null && !row.After["note"].Null && row.After["note"].Text == "" &&
				row.Before["data"].Text != row.After["data"].Text
		}
		return nil
	}); err != nil || !found {
		t.Fatalf("lost NULL/empty/bytes distinction: found=%t err=%v", found, err)
	}
	ctxCancel, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err = CompareImages(ctxCancel, store, before, after, opts, func(p profiler.Progress) {
		if p.Phase == "comparing" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel = %v", err)
	}
	reports, err := store.ListAnchors(ctx)
	if err != nil || len(reports) != 1 || reports[0].ID != report.ID {
		t.Fatalf("partial report left after cancellation: %+v %v", reports, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "one.db-wal"), []byte("live"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := CompareImages(ctx, store, filepath.Join(dir, "one.db"), after, opts, nil); err == nil || !strings.Contains(err.Error(), "-wal") {
		t.Fatalf("accepted an incomplete live image: %v", err)
	}
	empty := makeImage("empty.db", `CREATE TABLE t(id INTEGER); DROP TABLE t;`)
	fromEmpty, err := CompareImages(ctx, store, writeInspectionFixture(t, "empty", empty), before, opts, nil)
	if err != nil || fromEmpty.Inserted != 5 || fromEmpty.SchemaChanges != 2 {
		t.Fatalf("empty baseline: %+v, %v", fromEmpty, err)
	}
}
