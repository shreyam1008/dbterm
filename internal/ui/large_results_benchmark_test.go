package ui

import (
	"context"
	"database/sql"
	"encoding/csv"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/shreyam1008/dbterm/internal/config"
)

// BenchmarkLargeResults uses the fixture from scripts/large-result-fixture.py.
// Browse timers cover request preparation, fetching and grid construction.
// Drawing, SQL scans, exact counts and CSV serialization are measured separately.
func BenchmarkLargeResults(b *testing.B) {
	db, dbType := largeResultBenchmarkDB(b)
	ctx := b.Context()
	countExpression := "count(*)"
	if dbType == config.CloudflareD1 {
		countExpression = "CAST(count(*) AS TEXT)"
	}
	scan := func(query string, want int) func(*testing.B) {
		return func(b *testing.B) {
			rows, err := db.QueryContext(b.Context(), query)
			if err != nil {
				b.Fatal(err)
			}
			defer rows.Close()
			names, err := rows.Columns()
			if err != nil {
				b.Fatal(err)
			}
			values := make([]any, len(names))
			dest := make([]any, len(names))
			for i := range dest {
				dest[i] = &values[i]
			}
			count := 0
			for rows.Next() {
				if err := rows.Scan(dest...); err != nil {
					b.Fatal(err)
				}
				count++
			}
			if err := rows.Err(); err != nil {
				b.Fatal(err)
			}
			if count != want {
				b.Fatalf("rows = %d, want %d", count, want)
			}
		}
	}
	count := func(query string, want int) func(*testing.B) {
		return func(b *testing.B) {
			var got int
			if err := db.QueryRowContext(b.Context(), query).Scan(&got); err != nil {
				b.Fatal(err)
			}
			if got != want {
				b.Fatalf("count = %d, want %d", got, want)
			}
		}
	}
	for _, tc := range []struct {
		name string
		run  func(*testing.B)
	}{
		{"driver/first", scan("SELECT * FROM orders_preview ORDER BY id LIMIT 100", 100)},
		{"driver/deep", scan("SELECT * FROM orders_preview ORDER BY id LIMIT 100 OFFSET 900000", 100)},
		{"driver/count", count("SELECT "+countExpression+" FROM orders_preview", 1000000)},
		{"driver/count_filtered", count("SELECT "+countExpression+" FROM orders_preview WHERE state = 'ready'", 333333)},
		{"driver/ping", func(b *testing.B) {
			if err := db.PingContext(b.Context()); err != nil {
				b.Fatal(err)
			}
		}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			tc.run(b) // Warm the connection and this exact query.
			b.ReportAllocs()
			for b.Loop() {
				tc.run(b)
			}
		})
	}

	for _, tc := range []struct {
		name, table, sortColumn, filterColumn string
		filterValue                           any
		pageOffset, limit, want, steps        int
		knownColumns                          bool
	}{
		{name: "first", sortColumn: "id", limit: 100, want: 100},
		{name: "next_8", sortColumn: "id", limit: 100, want: 100, steps: 8},
		{name: "deep", sortColumn: "id", limit: 100, want: 100, pageOffset: 900000},
		{name: "filter_index", sortColumn: "id", filterColumn: "group_id", filterValue: 33, limit: 100, want: 100},
		{name: "filter_scan", sortColumn: "id", filterColumn: "state", filterValue: "ready", limit: 100, want: 100, pageOffset: 250000},
		{name: "sort_index", sortColumn: "amount", limit: 100, want: 100},
		{name: "sort_scan", sortColumn: "state", limit: 100, want: 100},
		{name: "wide_known", table: "wide_data", limit: adaptiveTablePreviewLimit, want: 110, knownColumns: true},
		{name: "wide_uncached", table: "wide_data", limit: adaptiveTablePreviewLimit, want: 110},
		{name: "documents", table: "documents_preview", limit: 100, want: 100},
	} {
		b.Run("browse/"+tc.name, func(b *testing.B) {
			table := tc.table
			if table == "" {
				table = "orders_preview"
			}
			grid := newResultTable()
			app := &App{db: db, dbType: dbType, selectedTable: table, results: grid, resultLimit: tc.limit, sortColumn: -1}
			if tc.sortColumn != "" {
				grid.SetCell(0, 0, tview.NewTableCell(tc.sortColumn).SetReference(tc.sortColumn))
				app.sortMode = "server"
				app.sortColumn = 0
				app.sortAsc = true
			}
			if tc.knownColumns {
				rows, err := db.QueryContext(ctx, "SELECT * FROM wide_data LIMIT 0")
				if err != nil {
					b.Fatal(err)
				}
				columns, err := rows.Columns()
				rows.Close()
				if err != nil {
					b.Fatal(err)
				}
				app.sqlCompletionCatalog.relations = []sqlCompletionRelation{{name: table, columns: columns}}
			}
			if tc.filterColumn != "" {
				app.resultFilter = newResultValueFilter(table, []resultFilterPredicate{
					{column: tc.filterColumn, operator: resultFilterEqual, value: tc.filterValue},
				})
			}
			run := func() {
				for page := 0; page < max(tc.steps, 1); page++ {
					app.pageOffset = tc.pageOffset + page*tc.limit
					request, err := app.prepareTableResultRequest()
					if err != nil {
						b.Fatal(err)
					}
					snapshot, err := fetchTableResultSnapshot(ctx, request)
					if err != nil {
						b.Fatal(err)
					}
					if snapshot.rowCount != tc.want {
						b.Fatalf("rows = %d, want %d", snapshot.rowCount, tc.want)
					}
				}
			}
			run()
			b.ReportAllocs()
			for b.Loop() {
				run()
			}
		})
	}

	b.Run("export/filtered", func(b *testing.B) {
		benchmarkResultCSV(b, db, "SELECT * FROM orders_preview WHERE group_id = 33 ORDER BY id", 3907)
	})
	if dbType == config.SQLite || dbType == config.PostgreSQL || dbType == config.MySQL {
		b.Run("export/million", func(b *testing.B) {
			benchmarkResultCSV(b, db, "SELECT * FROM orders_preview ORDER BY id", 1000000)
		})
	}
	b.Run("draw/first", func(b *testing.B) {
		app := &App{db: db, dbType: dbType, selectedTable: "orders_preview", results: newResultTable(), resultLimit: 100, sortColumn: -1}
		request, err := app.prepareTableResultRequest()
		if err != nil {
			b.Fatal(err)
		}
		snapshot, err := fetchTableResultSnapshot(ctx, request)
		if err != nil {
			b.Fatal(err)
		}
		app.results = snapshot.results
		app.lastScreenW, app.lastScreenH = 120, 36
		app.applyColumnWidths()
		app.results.SetRect(0, 0, 120, 36)
		screen := tcell.NewSimulationScreen("UTF-8")
		if err := screen.Init(); err != nil {
			b.Fatal(err)
		}
		defer screen.Fini()
		screen.SetSize(120, 36)
		b.ReportAllocs()
		for b.Loop() {
			app.results.Draw(screen)
		}
	})
}

func benchmarkResultCSV(b *testing.B, db *sql.DB, query string, want int) {
	b.Helper()
	run := func() {
		writer := csv.NewWriter(io.Discard)
		count, err := (tableProjection{}).streamAllMatchingResultCSV(b.Context(), writer, db, query, nil, nil)
		if err != nil {
			b.Fatal(err)
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			b.Fatal(err)
		}
		if count != want {
			b.Fatalf("exported %d rows, want %d", count, want)
		}
	}
	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}

func BenchmarkLargeResultSelection(b *testing.B) {
	const rowCount = 100
	table := newResultTable()
	body := strings.Repeat("Acceptance document.\n", 1600)
	for row := 1; row <= rowCount; row++ {
		id := strconv.Itoa(row)
		table.SetCell(row, 0, tview.NewTableCell(id).SetReference(resultCellReference{value: id}))
		table.SetCell(row, 1, tview.NewTableCell("Acceptance document...").SetReference(resultCellReference{value: body}))
	}
	table.Select(rowCount, 0)
	app := &App{results: table}
	b.ReportAllocs()
	for b.Loop() {
		selection := app.captureResultSelection()
		if row := findMatchingRow(table, selection.selectedRowText, rowCount, 2); row != rowCount {
			b.Fatalf("matched row %d, want %d", row, rowCount)
		}
	}
}

func largeResultBenchmarkDB(tb testing.TB) (*sql.DB, config.DBType) {
	tb.Helper()
	dsn := os.Getenv("DBTERM_PERF_DSN")
	if dsn == "" {
		tb.Skip("set DBTERM_PERF_DSN and DBTERM_PERF_ENGINE for a disposable fixture")
	}
	engine := os.Getenv("DBTERM_PERF_ENGINE")
	dbType := map[string]config.DBType{
		"sqlite": config.SQLite, "postgres": config.PostgreSQL, "mysql": config.MySQL,
		"maria": config.MySQL, "turso": config.Turso, "d1": config.CloudflareD1,
	}[engine]
	if dbType == "" {
		tb.Fatalf("unknown benchmark engine %q", engine)
	}
	connection := config.ConnectionConfig{Type: dbType}
	db, err := sql.Open(connection.DriverName(), dsn)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(90 * time.Second)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.PingContext(tb.Context()); err != nil {
		tb.Fatal(err)
	}
	return db, dbType
}

// Opt-in: this deliberately times out a scan on the large disposable fixture.
func TestLargeResultDeadline(t *testing.T) {
	if os.Getenv("DBTERM_PERF_CANCEL") != "1" {
		t.Skip("set DBTERM_PERF_CANCEL=1 to exercise a deadline on a disposable fixture")
	}
	db, dbType := largeResultBenchmarkDB(t)
	const deadline = 20 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), deadline)
	defer cancel()
	start := time.Now()
	// A cross join makes the work exceed the deadline even with warm caches.
	query := `SELECT sum(a.id % 37 + b.id % 13) FROM orders a CROSS JOIN orders b
		WHERE a.id <= 800 AND b.id <= 100000`
	var sum int64
	err := db.QueryRowContext(ctx, query).Scan(&sum)
	elapsed := time.Since(start)
	if err == nil || ctx.Err() == nil {
		t.Fatalf("expected a client deadline, got %v (context %v)", err, ctx.Err())
	}
	start = time.Now()
	var one int
	probe, stop := context.WithTimeout(t.Context(), 15*time.Second)
	defer stop()
	if err := db.QueryRowContext(probe, "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("follow-up probe = %d, %v", one, err)
	}
	t.Logf("%s: deadline=%s, client returned in %s, subsequent SELECT 1 took %s", dbType, deadline, elapsed, time.Since(start))
}
