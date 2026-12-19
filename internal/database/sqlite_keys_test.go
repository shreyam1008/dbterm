package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

type keyReader struct {
	*sql.DB
	singlesOnly bool
	calls       int
}

func (r *keyReader) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	r.calls++
	if r.singlesOnly && strings.HasPrefix(query, "WITH") {
		return nil, errors.New("table-valued PRAGMA unavailable")
	}
	return r.DB.QueryContext(ctx, query, args...)
}

func TestSQLiteKeyBatchScopeAndFallback(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE "Café"(a,b,PRIMARY KEY(b,a));
		CREATE TABLE "x""y"(l,r,FOREIGN KEY(l,r) REFERENCES "Café");
		CREATE TABLE partial(v REFERENCES "Café");
		CREATE TABLE other(v REFERENCES "CAFé"(a));
		CREATE TABLE "CAFÉ"(a PRIMARY KEY);
		CREATE TABLE unrelated(v REFERENCES "CAFÉ");
		CREATE TABLE excluded(v REFERENCES "Café"(b)); PRAGMA query_only=ON`); err != nil {
		t.Fatal(err)
	}
	tables := []string{"other", "partial", `x"y`, "unrelated"}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	reader := &keyReader{DB: db}
	keys, err := SQLiteForeignKeys(ctx, reader, tables, "Café")
	if err != nil || reader.calls != 2 || len(keys) != 4 || keys[0].Source != "other" ||
		keys[1].TargetColumn.Valid || keys[2].TargetColumn.String != "b" || keys[3].TargetColumn.String != "a" {
		t.Fatalf("batched keys: %+v (%d calls), %v", keys, reader.calls, err)
	}
	reader.calls, reader.singlesOnly = 0, true
	single, err := SQLiteForeignKeys(ctx, reader, tables, "Café")
	if err != nil || reader.calls != 6 || !slices.Equal(single, keys) {
		t.Fatalf("fallback: %+v (%d calls), %v", single, reader.calls, err)
	}
	cancel()
	if _, err := SQLiteForeignKeys(ctx, reader, tables, "Café"); !errors.Is(err, context.Canceled) || reader.calls != 6 {
		t.Fatalf("canceled discovery: %v, %d calls", err, reader.calls)
	}
}

func BenchmarkSQLiteIncomingKeys(b *testing.B) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	tables := make([]string, 500)
	var schema strings.Builder
	schema.WriteString(`CREATE TABLE parent (id INTEGER PRIMARY KEY);`)
	for i := range tables {
		tables[i] = fmt.Sprintf("child_%d", i)
		fmt.Fprintf(&schema, "CREATE TABLE %s (item INTEGER REFERENCES parent(id));", tables[i])
	}
	if _, err := db.Exec(schema.String()); err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"single", "batched"} {
		b.Run(mode, func(b *testing.B) {
			reader := &keyReader{DB: db}
			for b.Loop() {
				count := 0
				size := len(tables)
				if mode == "single" {
					size = 1
				}
				for group := range slices.Chunk(tables, size) {
					keys, err := SQLiteForeignKeys(b.Context(), reader, group, "parent")
					if err != nil {
						b.Fatal(err)
					}
					count += len(keys)
				}
				if count != len(tables) {
					b.Fatalf("got %d keys", count)
				}
			}
			b.ReportMetric(float64(reader.calls)/float64(b.N), "queries/op")
		})
	}
}
