package changeprofiler

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

func TestReportSeekAndDeferredValues(t *testing.T) {
	ctx := t.Context()
	db := openTestDatabase(t)
	execTestSQL(t, db, `CREATE TABLE docs(id INTEGER PRIMARY KEY, body);
		INSERT INTO docs VALUES(-1,'remove'),(2,zeroblob(65536)),(3,'old'),(4,0),(5,'large');
		CREATE TABLE labels(k TEXT PRIMARY KEY NOT NULL); INSERT INTO labels VALUES(hex(zeroblob(20000)))`)
	store := openTestStore(t)
	plans, err := Preflight(ctx, db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	for i := range plans {
		plans[i].Included = true
	}
	anchor, err := store.Start(ctx, db, StartRequest{Name: "docs", ConnectionKey: "docs", Engine: config.SQLite, Tables: plans}, nil)
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, db, `DELETE FROM docs WHERE id=-1; UPDATE docs SET body='new' WHERE id IN (2,3,4);
		UPDATE docs SET body=randomblob(65536) WHERE id=5;
		INSERT INTO docs VALUES(6,''),(7,NULL); DELETE FROM labels; INSERT INTO labels VALUES(hex(zeroblob(21000)))`)
	report, err := store.Scan(ctx, db, anchor.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var stale ReportRow
	for _, table := range []string{"docs", "labels"} {
		all, err := store.ListDiffRows(ctx, report.ID, table, 100)
		if err != nil || len(all) == 0 {
			t.Fatalf("no rows: %v", err)
		}
		for _, filter := range []DiffKind{"", DiffUpdated, DiffInserted, DiffDeleted} {
			var want []DiffRow
			for _, r := range all {
				if filter == "" || filter == r.Kind {
					want = append(want, r)
				}
			}
			var edge *ReportRow
			limit := 2
			if table == "labels" {
				limit = 1
			}
			for start := 0; start < len(want); start += limit {
				page, err := store.ReportPage(ctx, report, table, filter, start, limit, edge, false)
				if err != nil || len(page) != min(limit, len(want)-start) {
					t.Fatalf("%s/%s: page %d: %v", table, filter, start, err)
				}
				for i, r := range page {
					if table == "labels" && (r.Key != "" || !r.Deferred) {
						t.Fatal("retained oversized identity")
					}
					if r.Deferred && table == "docs" {
						if r.After["id"].Text == "" || r.After["body"].Text != "" {
							t.Fatal("preview did not isolate small key")
						}
						stale = r
					}
					got, err := store.ReportDetail(ctx, report, r, filter, start+i)
					if err != nil || !reflect.DeepEqual(got, want[start+i]) {
						t.Fatalf("different row %s/%s at %d: %v", table, filter, start+i, err)
					}
				}
				if edge != nil {
					prev, err := store.ReportPage(ctx, report, table, filter, start-limit, limit, &page[0], true)
					if err != nil || len(prev) != limit || !reflect.DeepEqual(prev[limit-1], *edge) {
						t.Fatalf("failed backwards seek %s/%s at %d: %v", table, filter, start, err)
					}
				}
				edge = &page[len(page)-1]
			}
		}
	}
	if stale.Key == "" {
		t.Fatal("wide values were eagerly decoded")
	}
	if _, err := store.Scan(ctx, db, anchor.ID, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReportDetail(ctx, report, stale, "", 0); err == nil {
		t.Fatal("opened a different scan")
	}
}

func TestCompactIndexExactKeysAndMissingRows(t *testing.T) {
	store := openTestStore(t)
	ctx := t.Context()
	db := openTestDatabase(t)
	execTestSQL(t, db, `CREATE TABLE items(id INTEGER PRIMARY KEY, v);
		INSERT INTO items VALUES(-9223372036854775808,1),(-1,2),(0,3),(2,4),(9223372036854775807,5)`)
	plans, err := Preflight(ctx, db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Start(ctx, db, StartRequest{Name: "compact", ConnectionKey: "fixture", Tables: plans, Engine: config.SQLite}, nil)
	if err != nil {
		t.Fatal(err)
	}
	numbers := []int64{math.MinInt64, -1, 0, 2, math.MaxInt64}
	key := func(n int64) []byte {
		b, _, err := encodeRowKey(normalizedRow([]string{"id"}, []string{"INTEGER"}, []any{n}), []string{"id"}, KeyPrimary, 0)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, kept := range [][]int64{nil, {2}, {0, math.MaxInt64, -1, 2}, numbers} {
		tx, err := store.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		idx := &baselineIndex{compact: make([]integerEntry, 0, len(numbers)), seen: make([]uint64, 1)}
		for _, n := range numbers {
			b := key(n)
			h := sha256.Sum256(b)
			if !idx.addInteger(h[:], b, h[:]) {
				t.Fatalf("lost signed integer %d", n)
			}
		}
		for _, bad := range []string{"01", "-0", "+1", "9223372036854775808", "", `1","t":"TEXT`} {
			if _, ok := idx.number([]byte(string(idx.prefix) + bad + string(idx.suffix))); ok {
				t.Fatalf("accepted %s", bad)
			}
		}
		for _, n := range append(slices.Clone(kept), kept...) {
			b := key(n)
			h := sha256.Sum256(b)
			hash, err := idx.match(h[:], b)
			if err != nil || !slices.Equal(hash, h[:]) {
				t.Fatalf("key %d: %v", n, err)
			}
		}
		if idx.matched != len(kept) {
			t.Fatal("counted match twice")
		}
		if _, err := idx.match(nil, []byte(strings.Replace(string(key(2)), `"int"`, `"text"`, 1))); err != sql.ErrNoRows {
			t.Fatal("coerced typed key")
		}
		stmt, err := tx.Prepare(`INSERT INTO profiler_seen_rows VALUES(?,?,?,?)`)
		if err != nil {
			t.Fatal(err)
		}
		bulk, err := idx.recordDeletes(ctx, tx, stmt, anchor.ID, "items")
		if err != nil {
			t.Fatal(err)
		}
		var table string
		expect := len(numbers) - len(kept)
		if bulk {
			table = "profiler_seen_rows"
			expect = len(kept)
		} else {
			table = "profiler_diff_rows"
		}
		var count int
		if err := tx.QueryRow(fmt.Sprintf("SELECT count(*) FROM %s", table)).Scan(&count); err != nil || count != expect {
			t.Fatalf("copied %d, expected %d (%v)", count, expect, err)
		}
		stmt.Close()
		tx.Rollback()
	}
}
