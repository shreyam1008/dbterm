package changeprofiler

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shreyam1008/dbterm/internal/config"
)

// Run with -benchtime=1x for a reproducible workflow matrix. Setup and fixture
// mutation are excluded from timing; capture and scan include real disk I/O.
func BenchmarkCheckpointWorkflow(b *testing.B) {
	for _, rows := range []int{1000, 10000, 100000} {
		for _, payloadBytes := range []int{128, 4096} {
			label := fmt.Sprintf("rows=%d/payload=%d", rows, payloadBytes)
			b.Run(label, func(b *testing.B) {
				for _, operation := range []string{"capture", "scan-unchanged", "scan-one-percent", "scan-all-changed", "finish-all-deleted"} {
					b.Run(operation, func(b *testing.B) {
						benchmarkCheckpointOperation(b, rows, payloadBytes, operation)
					})
				}
			})
		}
	}
}

// Keep the expensive boundary cases opt-in. Use -benchtime=1x.
func BenchmarkCheckpointLarge(b *testing.B) {
	for _, rows := range []int{131072, 131073, 1000000, 1048576, 1048577} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			benchmarkCheckpointOperation(b, rows, 128, "scan-one-percent")
		})
	}
}

// An incompatible first key should cost the same at either end of the
// compact range. No need to materialize a million-row tail we never read.
func BenchmarkCompactRejectedKey(b *testing.B) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	for _, count := range []int64{maxIndexedRows + 1, maxCompactRows} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			ctx := b.Context()
			b.ReportAllocs()
			for b.Loop() {
				rows, err := db.QueryContext(ctx, `SELECT zeroblob(32), '{"r":{"c":[{"n":"id","k":"text","v":"abc"}]}}', zeroblob(32)`)
				if err != nil {
					b.Fatal(err)
				}
				index, err := readBaselineIndex(ctx, rows, count, true)
				rows.Close()
				if index != nil || err != nil {
					b.Fatalf("expected fallback: %v", err)
				}
			}
		})
	}
}

func BenchmarkReportPage(b *testing.B) {
	for _, size := range []int{128, 256 << 10} {
		b.Run(fmt.Sprintf("bytes=%d", size), func(b *testing.B) {
			ctx := b.Context()
			source, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				b.Fatal(err)
			}
			defer source.Close()
			if _, err := source.Exec(`CREATE TABLE docs(id INTEGER PRIMARY KEY, body TEXT)`); err != nil {
				b.Fatal(err)
			}
			store, err := OpenStore(filepath.Join(b.TempDir(), "catalog.db"))
			if err != nil {
				b.Fatal(err)
			}
			defer store.Close()
			plans, err := Preflight(ctx, source, config.SQLite)
			if err != nil {
				b.Fatal(err)
			}
			anchor, err := store.Start(ctx, source, StartRequest{Name: "pages", ConnectionKey: "benchmark", Engine: config.SQLite, Tables: plans}, nil)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := source.Exec(`WITH RECURSIVE s(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM s WHERE n<200) INSERT INTO docs SELECT n,? FROM s`, strings.Repeat("d", size)); err != nil {
				b.Fatal(err)
			}
			report, err := store.Scan(ctx, source, anchor.ID, true, nil)
			if err != nil {
				b.Fatal(err)
			}
			for _, preview := range []bool{false, true} {
				b.Run(fmt.Sprintf("preview=%v", preview), func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						if preview {
							rows, err := store.ReportPage(ctx, report, "docs", "", 0, 200, nil, false)
							if err != nil || len(rows) != 200 || rows[0].Deferred != (size > previewBytes) {
								b.Fatalf("previews: %d, %v", len(rows), err)
							}
						} else {
							rows, err := store.ListDiffRowsPage(ctx, report.ID, "docs", 0, 200)
							if err != nil || len(rows) != 200 || len(rows[0].After["body"].Text) != size {
								b.Fatalf("full: %d, %v", len(rows), err)
							}
						}
					}
				})
			}
		})
	}
}

func benchmarkCheckpointOperation(b *testing.B, rows, payloadBytes int, operation string) {
	b.StopTimer()
	ctx := context.Background()
	directory := b.TempDir()
	source, err := sql.Open("sqlite", filepath.Join(directory, "source.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer source.Close()
	if _, err := source.Exec(`CREATE TABLE items(id INTEGER PRIMARY KEY, text_value TEXT NOT NULL, nullable TEXT, binary_value BLOB, amount REAL)`); err != nil {
		b.Fatal(err)
	}
	tx, err := source.Begin()
	if err != nil {
		b.Fatal(err)
	}
	statement, err := tx.Prepare(`INSERT INTO items VALUES(?,?,NULL,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	payload := strings.Repeat("checkpoint-data-", payloadBytes/16+1)
	payload = payload[:payloadBytes]
	for index := 1; index <= rows; index++ {
		if _, err := statement.Exec(index, payload, []byte{0, 255, byte(index)}, float64(index)/7); err != nil {
			b.Fatal(err)
		}
	}
	_ = statement.Close()
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	plans, err := Preflight(ctx, source, config.SQLite)
	if err != nil {
		b.Fatal(err)
	}
	for index := range plans {
		plans[index].Included = true
	}
	if operation == "finish-all-deleted" && b.N > 1 {
		if _, err := source.Exec(`CREATE TEMP TABLE original AS SELECT * FROM items`); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.SetBytes(int64(rows * payloadBytes))
	for iteration := 0; iteration < b.N; iteration++ {
		store, err := OpenStore(filepath.Join(directory, fmt.Sprintf("profiler-%d.db", iteration)))
		if err != nil {
			b.Fatal(err)
		}
		request := StartRequest{Name: "benchmark", ConnectionKey: "benchmark", Engine: config.SQLite, Tables: plans}
		if operation == "capture" {
			b.StartTimer()
			_, err = store.Start(ctx, source, request, nil)
			b.StopTimer()
		} else {
			anchor, startErr := store.Start(ctx, source, request, nil)
			if startErr != nil {
				b.Fatal(startErr)
			}
			switch operation {
			case "scan-one-percent":
				_, err = source.Exec(`UPDATE items SET nullable=? WHERE id%100=0`, fmt.Sprintf("change-%d", iteration))
			case "scan-all-changed":
				_, err = source.Exec(`UPDATE items SET nullable=?`, fmt.Sprintf("change-%d", iteration))
			case "finish-all-deleted":
				_, err = source.Exec(`DELETE FROM items`)
			}
			if err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
			report, scanErr := store.Scan(ctx, source, anchor.ID, operation == "finish-all-deleted", nil)
			b.StopTimer()
			err = scanErr
			wantUpdates := map[string]int{"scan-one-percent": rows / 100, "scan-all-changed": rows}[operation]
			wantDeletes := 0
			if operation == "finish-all-deleted" {
				wantDeletes = rows
			}
			if err == nil && (report.Updated != int64(wantUpdates) || report.Inserted != 0 || report.Deleted != int64(wantDeletes)) {
				b.Fatalf("wrong report: %+v", report)
			}
			if err == nil && operation == "finish-all-deleted" && iteration+1 < b.N {
				_, err = source.Exec(`INSERT INTO items SELECT * FROM original`)
			}
		}
		if err != nil {
			b.Fatal(err)
		}
		_ = store.Close()
	}
}

func BenchmarkRowIdentity(b *testing.B) {
	for _, size := range []int{128, 4096, 65536} {
		values := []any{int64(42), strings.Repeat("checkpoint data ", size/16+1)}
		for _, shared := range []bool{false, true} {
			b.Run(fmt.Sprintf("payload=%d/shared=%v", size, shared), func(b *testing.B) {
				b.ReportAllocs()
				for iteration := 0; iteration < b.N; iteration++ {
					if shared {
						if _, _, _, _, err := encodeScannedIdentity([]string{"id", "payload"}, []string{"INTEGER", "TEXT"}, values, []string{"id"}, KeyPrimary, nil); err != nil {
							b.Fatal(err)
						}
					} else {
						row, _, err := encodeScannedRow([]string{"id", "payload"}, []string{"INTEGER", "TEXT"}, values)
						if err != nil {
							b.Fatal(err)
						}
						if _, _, err := encodeKey(row, []string{"id"}, KeyPrimary, 0); err != nil {
							b.Fatal(err)
						}
					}
				}
			})
		}
	}
}
