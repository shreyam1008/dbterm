# Large-result performance

This comparison starts at `893d80d`, the previous head of PR #20. It uses
disposable data and the same dbterm drivers, Go 1.27.4, and Linux x86-64 host
(Intel Core Ultra 7 270K Plus) on both sides. The earlier renderer optimization
is already in the baseline.

## Fixtures and measurement

- PostgreSQL 18.7, MySQL Community 8.4.11, and MariaDB 11.8.6 ran as local
  servers over TCP. SQLite used dbterm's embedded `modernc.org/sqlite` driver.
- Turso used `sqld` 0.24.32 over its real libSQL HTTP protocol. D1 used
  Miniflare 4.20260730/workerd behind a loopback implementation of the REST
  `/raw` response shape. Both revisions used the same test-only D1 endpoint
  override. The hosted services, network latency, quotas, and service costs
  were not measured.
- `orders` has 1,000,000 rows with primary-key, `(group_id, id)`, and
  `(amount, id)` indexes. The dataset mixes numbers, Unicode, markup, NULLs,
  and short byte values. The comparison queries a shared `orders_preview`
  view with byte values projected as hex text. `wide_data` has 1,000 rows
  and 97 columns. `documents_preview` has 100 rows with 29,600 bytes of
  multiline Unicode text per row.
- Driver timings consume all rows from a bounded statement without building a
  grid. Browse timings cover the result request, SQL and grid construction;
  they exclude any background count and terminal draw. Sorting distinguishes
  indexed order from a sort on the unindexed `state` column. The deep page
  has `OFFSET 900000`; the unindexed filter skips 250,000 matching rows.
- Allocation measurements are Go bytes allocated per operation. Isolated
  process RSS includes the client and test runtime, and excludes server
  processes. CSV writes to `io.Discard` to remove filesystem write latency;
  full million-row exports exercise the streaming drivers. Deadline tests
  time the client and then check that a new `SELECT 1` works.

## Before → after

Times are milliseconds, median of three warmed batches of eight operations
(four on MySQL and MariaDB). An eight-page operation fetches eight consecutive
100-row pages. This table measures SQL and grid construction; it does not
include terminal paint or the baseline's background count.

| Engine | First 100, ordered by ID | Eight pages | 97 columns, 110 displayed rows | 100 long documents |
| --- | ---: | ---: | ---: | ---: |
| SQLite | 5.88 → 0.29 | 64.9 → 2.10 | 237 → 4.19 | 27.5 → 18.4 |
| PostgreSQL | 8.48 → 0.39 | 42.2 → 3.04 | 293 → 5.90 | 47.3 → 15.7 |
| MySQL | 6.71 → 0.39 | 75.3 → 2.87 | 1,468 → 4.71 | 49.3 → 24.8 |
| MariaDB | 9.74 → 0.28 | 61.6 → 3.36 | 1,189 → 5.34 | 34.4 → 14.6 |
| Turso protocol (local) | 9.97 → 2.19 | 66.7 → 17.1 | rejected → 25.2 | 65.8 → 46.0 |
| D1 `/raw` (local) | 17.7 → 7.62 | 121 → 63.3 | 356 → 26.9 | 90.1 → 59.8 |

The wide preview previously sent `LIMIT 1000` and kept only 110 rows. It now
asks for `LIMIT 111`. With no cached column metadata, it first asks for
`LIMIT 0`; the cold preview took 23.4 ms on libSQL and 32.3 ms on local D1.
libSQL previously returned `Response is too large` in both metadata cases.
Local D1 allocated 113.9 → 14.5 MB per warm wide preview; PostgreSQL
73.8 → 10.8 MB and SQLite 62.8 → 9.6 MB.

The SQLite wide-preview CPU profile attributed 92% of baseline samples to
grapheme segmentation and its callees. In the isolated row-selection test
(100 rows with a large document column), restoring the selected row took
375 → 0.38 µs and allocated 4.14 MB → 48 bytes. Drawing an already populated
100-row grid took about 1.7–2.2 ms per frame on both revisions.

| Engine | Indexed filter | Indexed sort | Unindexed filter, deep | Unindexed sort | Exact count / filtered count, baseline |
| --- | ---: | ---: | ---: | ---: | ---: |
| SQLite | 6.30 → 0.25 | 4.91 → 0.28 | 61 → 57 | 93 → 88 | 2.3 / 73 |
| PostgreSQL | 5.66 → 0.44 | 5.38 → 0.52 | 105 → 100 | 68 → 64 | 16 / 24 |
| MySQL | 5.63 → 0.45 | 6.28 → 0.53 | 163 → 161 | 223 → 219 | 29 / 83 |
| MariaDB | 7.66 → 1.09 | 5.54 → 0.39 | 114 → 112 | 277 → 356 | 38 / 238 |
| Turso protocol (local) | 11.8 → 2.30 | 10.3 → 2.42 | 47 → 43 | 71 → 64 | 2.9 / 55 |
| D1 `/raw` (local) | 17.1 → 7.86 | 14.8 → 7.54 | 54 → 49 | 75 → 67 | 15 / 64 |

Deep paging is dominated by the database engine. At offset 900,000, end-to-end
snapshot building went 48 → 41 ms (SQLite), 135 → 127 ms (PostgreSQL),
176 → 171 ms (MySQL), 126 → 440 ms (MariaDB), 53 → 52 ms (libSQL), and
56 → 44 ms (D1). MariaDB also varied from 120 to 443 ms on the unchanged
driver-only query. A focused rerun alternating revisions measured 125 → 117 ms
for the snapshot; `EXPLAIN` showed the same primary-index scan with limits of
100 and 101. The D1 count benchmarks cast to decimal text on both revisions
to measure the SQL cost independently of the original integer scan failure.

### Request counts and terminal behavior

The request trace from the real TUI on local D1 showed one background count
on every baseline page. The revised TUI sent no count during ordinary paging
and one count per End action. It showed `page 10000/10000, 1000000 total`
unfiltered and `page 40/40, 3907 total` when filtering on the indexed
`group_id`. The trace also confirmed one fewer HTTP request when running the
same manual SQL. The baseline could not jump to the last page on D1 at the
million-row count.

In a real 144×37 VTE session, median key-to-visible time over eight next-page
actions was 85 → 68 ms (SQLite), 100 → 68 ms (PostgreSQL), 93 → 69 ms
(MySQL), 119 → 68 ms (MariaDB), 76 → 82 ms (libSQL), and 67 → 67 ms
(D1). These are one paired session per engine; the terminal has a separate
paint and event-loop cost. End on PostgreSQL and MySQL took longer in this
session because it did the count when requested.

### Memory, export, and cancellation

In an isolated 20-operation wide-preview process, peak client RSS fell
78.5 → 30.6 MiB on D1 and 38.3 → 30.9 MiB on PostgreSQL. LibSQL's
baseline aborted during the preview, so it has no comparable peak.

| Engine | Million rows to CSV, seconds | Total allocated, MB |
| --- | ---: | ---: |
| SQLite | 0.877 → 0.854 | 454 → 326 |
| PostgreSQL | 0.613 → 0.567 | 454 → 326 |
| MySQL | 0.694 → 0.649 | 709 → 581 |
| MariaDB | 0.903 → 0.864 | 709 → 581 |

The million-row tests each saved about 128 MB of allocations; peak client RSS
was roughly 22–28 MiB on both revisions. The all-engine 3,907-row filtered
export saved about 0.50 MB per run, with mixed latency results. The HTTP
engines were tested with this bounded export only.

With a 20 ms deadline on an expensive scan, the revised client returned
in 20–21 ms on SQLite, MySQL, MariaDB, libSQL, and D1, and 55–60 ms on
PostgreSQL. The follow-up query completed within 2.2 ms except on local D1,
where the worker was still busy for about 4.2 s. This is a client deadline
and recovery measurement; the shim does not establish hosted cancellation
behavior.

### DBX reference

DBX CLI 0.4.148 returned the same 100 rows on the same fixture, ordered by
ID. The median standalone-process times (nine samples after a warm-up)
for the first page / offset 900,000 were 11 / 68 ms (SQLite), 14 / 178 ms
(PostgreSQL), 12 / 700 ms (MySQL), and 12 / 581 ms (MariaDB). These include
launching the CLI, connecting, and writing JSON. They are a separate
reference from dbterm's persistent connection and terminal render path.

## Implementation

Ordinary table pages ask the server for one extra row. A full final page is
recognized without a follow-up query. End runs a cancellable exact count with
the active filter and loads the last page with the active sort. D1 reads that
count as decimal text: the previous JSON `float64` value became `1e+06` and
failed to scan into an integer. A fresh page at the end reports its exact
total; other pages show a page number.

The SQL limit uses the live grid or catalog column count when available. An
expanded preview with unknown columns first uses `LIMIT 0` to get the shape.
Cell preparation reuses the raw value owned by `Rows.Scan` and formats its
preview once. Cursor restoration compares full cell identities and stops at the
first mismatch in each row. Ad-hoc SQL uses the driver call directly, saving
one preflight ping; streaming CSV reuses its row buffer.

The underlying offset scan, unindexed filter and unindexed sort still cost
database work. The preview budget bounds grid shape; large raw values remain
available for inspection, copying, and CSV. HTTP drivers can buffer full
responses, including manual SQL and all-matching export. Local D1 also exposed
a separate BLOB decode gap: the Worker API returned an array of bytes that the
dbterm adapter rejected. This report compares hex-text projections on all
engines and does not report D1 binary performance.

## Reproduction

The SQL generator targets an empty database and writes SQL to stdout:

```sh
out=".artifacts/large-result-perf/$(date +%F)"
mkdir -p "$out"
python3 - "$out/fixture.db" <<'PY'
import sqlite3
import subprocess
import sys

sql = subprocess.check_output(["python3", "scripts/large-result-fixture.py", "sqlite"], text=True)
with sqlite3.connect(sys.argv[1]) as db:
    db.executescript(sql)
PY
DBTERM_PERF_ENGINE=sqlite \
DBTERM_PERF_DSN="$PWD/$out/fixture.db" GOMAXPROCS=4 \
  go test ./internal/ui -run '^$' \
  -bench '^BenchmarkLargeResults$/./^(first|deep|count|count_filtered|ping|next_8|filter_index|filter_scan|sort_index|sort_scan|wide_known|wide_uncached|documents|filtered)$' \
  -benchmem -benchtime=8x -count=3
```

Use `postgres`, `mysql`, `maria`, `turso` or `d1` as the generator and
benchmark engine for a corresponding isolated fixture. The DSN is the driver's
native DSN. For the local D1 run, a Worker used `prepare(sql).bind(...params)`
and `raw({columnNames: true})`, then wrapped the column names and data rows in
the REST `/raw` envelope. The test build used a Go overlay to pass
`cfd1.WithEndpoint` to the existing driver.

Copy `internal/ui/large_results_benchmark_test.go` to the same path in a clean
checkout of `893d80d` for the before run. Run the `export/million`
sub-benchmark separately. For standalone
client RSS, build the test binary with `go test -c`, then run it under
`/usr/bin/time -v` with one workload selected. Use
`DBTERM_PERF_CANCEL=1 ... go test ./internal/ui -run '^TestLargeResultDeadline$' -count=5 -v`
only with the disposable fixture.
