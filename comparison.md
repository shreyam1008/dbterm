# Choosing a terminal database explorer: dbterm, Harlequin, LazySQL, rainfrog and DBX

29 December 2026 · [Visual guide](https://dbterm.shreyam1008.com.np/features/#quick-tour) · [Earlier workbench measurements](https://github.com/shreyam1008/dbterm/blob/main/docs/reviews/read-only-workbench.md)

The feature table covers [v0.17.0 Gandaki](https://github.com/shreyam1008/dbterm/releases/tag/v0.17.0). The December 29 backup and DBX comparisons used Trishuli. The December 19 DBX comparison used the v0.15.0 release download. The December 13 results cover Arun development builds compared with [v0.13.0 Tamor](https://github.com/shreyam1008/dbterm/releases/tag/v0.13.0). DuckDB remains an optional Linux source build.

For investigating a deploy, dbterm's strongest combination is a read-only Results grid, relationship navigation, a named before/after report and independent recovery copies. For a terminal SQL IDE with lots of adapters, start with Harlequin. LazySQL and rainfrog are strong choices for Vim users. For a graphical client with a CLI, MCP, many non-SQL stores and SQL file tools, try DBX.

## Workflow comparison

This is a comparison of documented workflows, not an exhaustive list of plugins. “Not identified” means we did not find an equivalent in the cited materials. A query export, a scheduled full backup, a structural schema diff and a row-level net-change report answer different questions. No points for editing records: the dbterm grid is deliberately read-only.

| Task | dbterm 0.16.0 | Harlequin 2.18.0 | LazySQL 0.7.0 | rainfrog 0.4.7 | DBX |
| --- | --- | --- | --- | --- | --- |
| Interface | Terminal, CLI, local MCP | Terminal SQL IDE | Terminal, Vim bindings | Rust TUI, modal editing and mouse | Desktop/web, CLI, MCP |
| Scripted reads | One read-only query from an argument or stdin, bounded JSON, local MCP | SQL file and command-line entry points | Terminal workflows | Terminal workflows | Native CLI with JSON results, MCP |
| Database coverage | PostgreSQL, MySQL/MariaDB, SQLite, Turso, D1; optional Linux DuckDB | DuckDB and SQLite bundled; Python adapters including Postgres, MySQL and ODBC | Includes MySQL, PostgreSQL, MSSQL, SQLite and ClickHouse | PostgreSQL tier 1; MySQL, SQLite, Redshift and DuckDB tier 2; Oracle tier 3 | Includes SQL Server, Oracle, DuckDB, D1, Redis, MongoDB, search and vector stores |
| Find data | Server database picker, expandable columns, pins, palette, typed filters | Catalog, file picker, S3 and adapter-specific metadata | Database tree, filter, pins, table and metadata tabs | Schema switching, table filter and preview | Searchable pinned schema tree, file preview, full-text search |
| Relationships | Parent and child traversal, composite keys, Backspace to original filtered page and cell | Catalog depends on adapter | Foreign Key Jump and reverse filtered jump | Schema and table preview | Foreign-key metadata and visual schema tools |
| Editor | Local completion and templates, eight independent drafts, selected read, non-ANALYZE plan | Buffers, selection, cancellation, transaction control, file workflows | SQL editor, tabs, query preview | Vim-style editing, SQL/schema/path completion | CodeMirror, selected SQL, formatting, diagnostics, SQL files |
| Reuse | Target-specific history, persistent favorites, drafts in memory | History and buffer recovery | Query history and multiple connections | Session history and favorites | Persistent history, snippets, restored tabs |
| Inspect and share | Paged values, raw/pretty JSON, filtered CSV, loaded-text search, two-row diff, JSON/CSV/Markdown copy | Result viewer and adapter exports | JSON viewer, range and marked-row copy in several formats, full query CSV | Clipboard, CSV export documented as blocking | Virtual grid, details, filters and multiple export formats |
| Before and after | Snapshot checkpoints, keyed journals with consent, direct same-engine SQLite or optional DuckDB image pairs | Equivalent report not identified | Equivalent report not identified | Equivalent report not identified | Cross-connection schema diff; equivalent checkpoint row report not identified |
| Recovery | Native agent, full artifacts, age, manifests, local/SFTP transfers, rclone pull, guarded restore | Query export | Table and query export | Result export | Background MySQL, PostgreSQL and openGauss SQL backups |

**Sources:** [Harlequin README](https://github.com/tconbeer/harlequin/blob/v2.18.0/README.md), [editor actions](https://github.com/tconbeer/harlequin/blob/v2.18.0/src/harlequin/app.py), [adapters](https://harlequin.sh/docs/adapters), [LazySQL README and keymap](https://github.com/jorgerojas26/lazysql/blob/v0.7.0/README.md), [rainfrog features, support tiers and keys](https://github.com/achristmascarl/rainfrog/blob/v0.4.7/README.md), [DBX overview](https://github.com/t8y2/dbx#readme) and [background backup worker](https://github.com/t8y2/dbx/blob/main/docs/background-database-backups.md). DBX documentation follows its main branch. [DBX desktop v0.6.83](https://github.com/t8y2/dbx/releases/tag/v0.6.83) and its CLI/MCP packages have separate version numbers. Harlequin and rainfrog were researched, not timed.

**Open gaps:** full Vim editing, SQL formatting and diagnostics, opening SQL files in a buffer, a broader driver ecosystem, integrated SSH tunnels, analytical file preview, diagrams, multiple simultaneous result sets and full arbitrary-query exports. Loading another saved query must not discard draft state. Exporting the displayed page must not silently replay arbitrary editor SQL. Additional database adapters need real-engine coverage for metadata, precise values, backup, verification, checkpoint identity and recovery before promotion.

## Measurements

### Gandaki: live checkpoints

On a 100,000-row local SQLite table with 1,000 updates, scanning a checkpoint took 1,434 ms in Koshi, 365 ms in Trishuli and 276 ms in Gandaki. Above the 1,048,576-entry compact index limit, Gandaki can sort saved SQLite integer keys locally and compare them in order. See the [performance history since v0.12](https://github.com/shreyam1008/dbterm/blob/main/docs/reviews/performance-history.md) for reproduction steps, memory costs and cases that got slower.

### December 29: from two SQLite files to a changed field

Linux amd64, Intel Core Ultra 7 270K Plus, Go 1.27.5. Local files, three runs per release, medians. The image comparison used the checksum-verified v0.15.0 and v0.16.0 Linux downloads, each pinned to CPU 3 with an isolated profile and temporary directory. The releases ran in separate batches. Background load and the filesystem cache can affect timings. `dbterm backup compare --rows` includes inspection, hashing, staging, comparison, ordered JSON Lines output and cleanup.

| Invoices | v0.15.0 | v0.16.0 | Median peak RSS, KiB |
| ---: | ---: | ---: | ---: |
| 1,000 | 63.6 ms | 65.9 ms | 29,308 → 19,960 |
| 100,000 | 1.70 s | 132 ms | 190,828 → 32,248 |
| 131,072 | 2.10 s | 150 ms | 204,160 → 32,372 |
| 131,073 | 3.54 s | 156 ms | 177,160 → 32,500 |
| 1,000,000 | 41.56 s | 787 ms | 251,528 → 33,732 |

The million-row release runs took 807, 787 and 787 ms, close to the [development median of 815 ms](https://github.com/shreyam1008/dbterm/blob/v0.16.0/docs/reviews/terminal-explorer.md#measurements). The 1,000-row case showed no speedup.

Each invoice had an integer primary key `id` starting at zero, a client ID, a note and `balance_cents = id + 12564`. The second file reset balances to zero where `id % 1000 = 0`. The 100,000-row case reused the earlier fixture including its client table. At every size the ordered change objects matched byte for byte, totals and evidence agreed, the input hashes stayed fixed and staging was empty on return. Both builds still read both images. Most of the savings came from skipping local baseline writes for unchanged rows. Sparse changes and matching SQLite rowid aliases are favorable conditions; keyless data, changed layouts and large reports can cost much more.

For live snapshots, `BenchmarkCheckpointWorkflow` and `BenchmarkCheckpointLarge` use a disk-backed SQLite table with a 128-byte payload, nullable text, BLOB and real value. Baseline `37af9a4` versus Trishuli development, `-cpu=1 -benchtime=1x -count=3`. The larger sizes used the same benchmark helper in each build. Times exclude fixture setup and mutation.

| Operation | Baseline | Trishuli development |
| --- | ---: | ---: |
| 1,000 rows, 1% updated | 3.33 ms | 3.44 ms |
| 10,000, all updated | 316 ms | 239 ms |
| 10,000, finish after deleting all | 59.9 ms | 51.2 ms |
| 100,000, capture | 1.00 s | 1.05 s |
| 100,000, unchanged | 313 ms | 325 ms |
| 100,000, 1% updated | 345 ms | 346 ms |
| 131,072, 1% updated | 523 ms | 454 ms |
| 131,073, 1% updated | 1.70 s | 413 ms |
| 1,000,000, 1% updated | 20.90 s | 3.05 s |

Trishuli's compact index checks the full key encoding and stores signed values alongside full row hashes and a match bitmap. It handles up to 1,048,576 entries. One boundary run took 3.19 s there and 23.57 s one row above it. Trishuli used exact on-disk lookups for larger or incompatible tables. Small scans and capture showed little benefit. We kept the catalog format and declined to expand the in-memory index without a ceiling.

`BenchmarkReportPage` compared two readers of the same local report (`-benchtime=3x -count=3 -cpu=1`). For 200 inserted rows with 256 KiB of repeated text each, full decoding took 40.3 ms and allocated 106.9 MB per page. Bounded previews took 0.44 ms and allocated 0.40 MB. At 128 bytes per row both took about 0.96 ms. These measure the store reader alone. Small compressed frames can omit a size, so a bounded decoder checks them before deferring a preview. Opening a deferred row still reads its complete values.

Additional checks and design decisions:

- A 250-table comparison mixed integer and text primary keys and returned all 750 changes in the same order as the release. Separate 20,000-row cases covered identical images, updating every row, deleting 90% or 100%, disjoint keys and adding a column. All row streams matched. Changing every key produced 40,000 output rows and left little speedup (1.21 vs 1.15 s in one run).
- SQLite documents the [descending primary key exception](https://www.sqlite.org/lang_createtable.html#rowid) and [WITHOUT ROWID semantics](https://www.sqlite.org/withoutrowid.html). Check for a separate primary index on both sides. An `INTEGER` declaration alone is insufficient.
- The compact index first checks 64 keys before reserving the full slice. Every entry still has to pass. `BenchmarkCompactRejectedKey` with an incompatible first key allocated about 4.2 kB per call at both declared limits (50 iterations, three runs). This measures the decision to fall back, excluding the subsequent disk scan.
- Saved reports have a fixed ordering and an index that starts with the change kind. [SQLite row-value seeks](https://www.sqlite.org/rowvalue.html#scrolling_window_queries) let adjacent pages start at the last key. A local SQLite 3.46.1 query-plan check with 300,000 rows and one insertion per thousand showed why the filtered query specifies this index: the planner otherwise scanned through updates between insertions. An oversized key falls back to the exact offset. A fresh scan invalidates paging cursors.
- VTE reopened an older report. At 80×24, a 406-change case exercised schema-only details, live filtering, arrow navigation across the 200-row boundary, changed-field jumps and reset. A primary-key migration exposed repeated old IDs in the preview; inserted rows now use their recorded identities.

Verification also covered signed key extremes, malformed text, storage classes, duplicates, cancellation, encrypted comparison and a local encrypted copy/restore rehearsal. Disposable PostgreSQL 19, MySQL 8.4.11 and MariaDB 11.8.6 ran the journal suites. Local libSQL and D1 simulations covered reads and relationship navigation. Hosted latency and service limits remain unmeasured.

### December 29: Trishuli and DBX

Retested the [v0.16.0 release](https://github.com/shreyam1008/dbterm/releases/tag/v0.16.0) (`b560160`) against DBX CLI and MCP 0.4.154 with the same million orders, CPU affinity and three-batch protocol described below. The [harness](https://github.com/shreyam1008/dbterm/blob/v0.16.0/scripts/compare-read-only-mcp.py) checked each ordered result against SQLite. Every result matched and the database SHA-256 stayed fixed.

| 100 ordered rows, median ms | dbterm CLI | DBX CLI | dbterm MCP | DBX MCP |
| --- | ---: | ---: | ---: | ---: |
| First page | 3.224 | 9.669 | 1.789 | 6.903 |
| OFFSET 900000 | 46.107 | 49.168 | 42.672 | 46.667 |
| Indexed group 33 | 3.674 | 9.531 | 2.076 | 7.519 |

DBX sent fewer bytes on the first MCP page (48,368 vs 64,810). Both CLIs were slower on the first page than in the December 19 batches. These separate runs capture host load as well as program behavior. The cost of skipping 900,000 rows still dominates a deep page.

### December 19: dbterm and DBX, same interface on each side

One million SQLite orders on Linux amd64, Core Ultra 7 270K Plus. Timed the checksum-verified dbterm v0.15.0 executable (`f7c96f9`, Go 1.27.5) and native DBX CLI/MCP 0.4.154, using isolated saved profiles. The [harness](https://github.com/shreyam1008/dbterm/blob/v0.15.0/scripts/compare-read-only-mcp.py) checked the SELECT column list and every ordered row against Python SQLite, including warm-ups. The fixture hash below stayed unchanged. The view exposes the binary column as hex text so clients can agree on the wire value.

| 100 ordered rows, median ms | dbterm CLI | DBX CLI | dbterm MCP | DBX MCP |
| --- | ---: | ---: | ---: | ---: |
| First page | 2.775 | 8.477 | 1.730 | 7.384 |
| OFFSET 900000 | 44.002 | 48.209 | 41.084 | 45.128 |
| Indexed group 33 | 2.964 | 9.600 | 1.896 | 6.984 |

Three batches, CPU affinity 1,3,4,6, warm local file cache. Each cell is the median of the three batch medians. Alternate order within each batch, discard the first pair, then measure 15 fresh launches or 30 persistent request pairs per query. CLI time includes process launch, JSON parsing and shutdown. MCP starts once per batch and measures from sending a request until receipt of the response line, before client parsing. DBX sent fewer bytes on the first page (48,368 vs 64,810). Neither test measures desktop rendering. Deep OFFSET pays for skipping most of the table; earlier runs sometimes reversed the order. For sequential reads with a stable unique key, prefer `WHERE id > last_id ORDER BY id LIMIT 100`.

The [pre-release batches](https://github.com/shreyam1008/dbterm/blob/v0.15.0/docs/reviews/terminal-explorer.md#measurements) gave the same ordering on these six workloads. The first-page CLI medians in the three release batches ranged from 2.71 to 3.03 ms for dbterm and 8.35 to 10.67 ms for DBX.

The December 13 comparison had to start a new MCP server to read once. The dedicated CLI avoids that startup and protocol work. Its [JSON contract](https://dbterm.shreyam1008.com.np/guide/#run-a-read-only-query-from-the-shell) differs intentionally: DBX returned a large integer as a string and a BLOB as hex. dbterm uses tagged objects so these are distinguishable from ordinary text. Both preserved NULL and empty text on the SQLite fixture.

### December 19: where dbterm spent time

Compared `3ada11e` with the Sunkoshi changes on the same machine. Go 1.27.5, `-cpu=1 -benchmem`, alternating order across three batches per build. Medians in ms. Search, catalog and redraw used CPU 1 and 220 ms per benchmark. The final SQL/grid subset used 280 ms. SQL page timings include fetching and constructing the grid, separate from drawing.

| Workload | Before | After | What changed |
| --- | ---: | ---: | --- |
| Search a 9,699,328-byte cell, absent `shipment` | 16.871 | 5.727 | Single-word prefix masks for ASCII needles up to 64 bytes; zero allocations in the scan |
| Large catalog SQL completion | 0.492 | 0.161 | Skip quoting names already below the cutoff; 5,078 → 84 allocations |
| 100,000-column palette, broad / qualified | 3.081 / 1.313 | 2.795 / 0.923 | Includes rendering choices |
| Workspace redraw 80×24 / 120×34 | 0.815 / 1.590 | 0.620 / 1.221 | Larger screen: 51,476 → 24,840 allocations |
| First page / indexed filter | 0.257 / 0.292 | 0.245 / 0.281 | Repeated long notes |
| Wide page, 97 columns × 110 rows | 4.540 | 3.395 | 6.95 → 5.78 MB allocated, repeated strings down each column |
| Multiline documents / deep page | 0.947 / 41.596 | 0.856 / 41.586 | Little change on deep reads |
| First grid draw | 1.310 | 1.036 | 509,478 → 192,511 bytes allocated |

Grapheme segmentation accounted for 65.5% of sampled draw allocations. A single decoded rune has no internal boundary. Keep width calculation and multi-rune segmentation, including combining marks, emoji and CRLF. Short search still folds `K` and `ſ` and checks for cancellation; longer and Unicode patterns retain the prefix matcher. Grouping cells into contiguous rows saved allocations but slowed wide previews, so it was dropped. Instead reuse the escaped display text of one repeated long string per column, checking the entire string up to 32 KiB. Never reuse underlying result cells.

The preview gain depends on repetition. With the row ID appended to **every** long string in a copy of the fixture, three paired 280 ms runs showed no benefit: wide 4.179 → 4.253 ms, documents 0.861 → 0.908 ms. The wide page allocated one extra slice (about 3.3 KB). Longer documents skip the cache to cap the cost of comparing similar values.

In VTE, two runs per build in reverse order (same procedure as below) still took about 16.6–16.8 ms for 12 or 24 visible rows. Less CPU work did not buy a second frame. Controls in the first sweep: local numeric sort 0.185 → 0.185 ms, filtered CSV 7.21 → 7.34 ms. The export path wasn't optimized.

### December 19: snapshot and image comparisons

`BenchmarkCheckpointWorkflow`, CPU 4, three alternating batches of one iteration. A Go overlay applied the same report-checking benchmark to the original implementation. Each scan starts with a fresh capture outside the timer. The final column includes finishing and freeing the baseline.

| Rows / payload bytes | Capture ms | Unchanged ms | 1% updated ms | All updated ms | All deleted ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| 10,000 / 128 | 86 → 85 | 87 → 31 | 90 → 35 | 327 → 238 | 48 → 46 |
| 10,000 / 4,096 | 147 → 142 | 152 → 90 | 168 → 99 | 454 → 413 | 52 → 49 |
| 100,000 / 128 | 1,086 → 1,024 | — | 1,147 → 336 | — | 347 → 329 |

An ordered in-memory index avoids a SQLite lookup and a seen-row write for every unchanged record. Keep the full key, both hashes and a match flag; fetch old row data only on change. One table at a time, up to 131,072 entries, 4,096 bytes per key and 8 MiB of combined key bytes. Above those limits, on an underestimated count or a duplicate hash, use the exact SQL path. Empty tables bypass the index. Sparse deletes copy missing rows; dense deletes bulk-copy against the smaller matched set. These limits apply to the index, not total process memory.

The 100,000-invoice image test described below ran three times per binary, alternating order on CPU 2, in new private directories, including startup, staging and JSON Lines output. Times: 2.629 / 2.609 / 2.542 s before, 1.605 / 1.575 / 1.603 s after. Same 100 ordered changes and values; both input hashes unchanged, no staged SQLite files left. Median peak RSS went from 168,148 to 183,152 KiB. A separate hash map prototype used 193,788 KiB at similar speed. Keeping the store's existing sorted order saved memory. Batching 64 inserts slowed the 100,000-row capture in two paired trials, so capture keeps individual inserts and avoids a copy of compressed payloads.

A mixed pair with tables of exactly 131,072 and 131,073 rows exercised both paths in one comparison. Both binaries reported the same 22 ordered changes (1 insert, 14 updates, 7 deletes). Six more pairs with 0%, 1%, 37%, 55%, 95% and 100% of 2,000 rows deleted matched the planted change sets and the original ordered reports. Canceling a final scan after the first change preserves the previous report and allows a retry against the same baseline.

### December 19: engines and compiler

Single local runs on disposable million-row fixtures, five timed pages per case after warm-up. Other work ran on the same host. These are integration checks across different setups and development snapshots, not an engine ranking.

| Engine | First / indexed / deep ms | 20 ms cancellation / next `SELECT 1` ms |
| --- | ---: | ---: |
| PostgreSQL 19 | 0.36 / 0.35 / 124 | 32.2 / 1.65 |
| MySQL 8.4.11 | 0.38 / 0.40 / 2,342 | 20.2 / 0.42 |
| MariaDB 11.8.6 | 0.83 / 0.48 / 260 | 20.2 / 1.19 |
| Local libSQL HTTP | 3.29 / 3.79 / 41 | 21.1 / 1.54 |
| D1 via local workerd bridge | 18.05 / 15.55 / 63 | 20.8 / 4,509 |

All five returned the expected first 100 ordered IDs for group 33 with truncation on row 101. All three native servers preserved `9007199254740993.12345678` and `café`, rejected a CLI delete and passed their journal suites. Both local HTTP adapters returned two incoming child rows from an implicit `REFERENCES people`. Only the D1 test endpoint was redirected by a build overlay. The long D1 follow-up illustrates the difference between stopping a client wait and stopping server work. Neither hosted service was tested. Separately, 500 incoming SQLite constraints went from 500 calls to 8 (2.00 → 1.28 ms locally, one 400 ms batch per mode). Providers rejecting the table-valued PRAGMA fall back to one read per table.

**Deep MySQL pages.** Five alternating runs of each query through a fresh CLI, checking identical deep rows, gave medians of 2,335 ms for `OFFSET 900000`, 2,239 ms for a deferred join and 4.48 ms for `WHERE id > 900000 ORDER BY id LIMIT 100` (first page: 4.45 ms). `EXPLAIN` showed why the indexed range helped. Here IDs are contiguous and unique. In general use the last **actual** key; a page number does not identify a row. Keep OFFSET for arbitrary page jumps. Automatically converting a sort on a nullable or nonunique column could silently skip records.

**Relationship accuracy.** A BLOB `x'3031'` and text `'01'` displayed identically. Following a displayed key could return the other row; a clipped text or reformatted timestamp could miss its match. MCP now joins in the database with the source predicate still bound. For SQLite, put the parent on the left and remove the child's affinity with unary `+`. Adding a bare equality unconditionally lost valid text-parent/BLOB-child links. Limit that extra predicate to numeric parent values or confirmed text-affinity child columns on reverse lookups. The predicate matched `foreign_key_check` on 100 declared type and collation pairs.

On a million indexed children and 180 unrelated tables, the first join prototype scanned the text-key index instead of seeking it. Looking up key 999999 from each parent through persistent MCP, the original / prototype / revised medians were 1.12 / 37.30 / 0.82 ms for text and 1.08 / 0.89 / 0.91 ms for integers. Three alternating batches of 11 calls after one warmup, CPUs 1,3,4,6. A nonnumeric reverse key may cost one extra `table_info` request. The numeric path needs none.

Checked both directions through stdio with 5,001-character keys on PostgreSQL, binary keys on MySQL and MariaDB and the BLOB/text pair on local libSQL and D1 simulations. SQLite regression cases include composite keys, timestamps, mixed affinities, case-insensitive parent values and NULL. The native MySQL and MariaDB CLI checks also covered `FLOAT`, `BIT` and the maximum unsigned `BIGINT`. The text protocol delivers that integer as decimal bytes; use the same integer tag as for native 64-bit values.

The [Go download feed](https://go.dev/dl/) lists 1.27.5 as stable. Compared that pin to 1.28rc1 **on the original code**, three alternating batches, CPU 1, 150 ms UI and one-iteration scans. Workspace 120×34: 1.489 → 1.366 ms, wide page 4.796 → 4.419 ms, unchanged 10,000-row scan 94.829 → 86.843 ms, deep page 46.386 → 47.019 ms. Keep the release on the stable compiler and the module floor at 1.26.0. The homepage reads the same `toolchain` line as release CI.

Repeating the compiler comparison **on the optimized code** (three alternating batches, 220 ms UI, CPU 1) gave 1.188 → 0.987 ms for the 120×34 workspace, 3.259 → 2.973 ms for a wide page, 31.475 → 24.442 ms for an unchanged 10,000-row scan and 35.186 → 27.563 ms for 1% changes. Search was close (5.646 → 5.626 ms). Fresh CLI medians with the same 15-pair protocol were 2.774 → 2.795 ms first page, 44.829 → 45.893 ms deep and 2.970 → 3.064 ms indexed. Retest when 1.28 is stable.

```sh
go test ./internal/database -run '^$' -bench SQLiteIncomingKeys -cpu=1 -benchmem
go test ./internal/changeprofiler -run '^$' -bench 'CheckpointWorkflow/^rows=10000$/^payload=(128|4096)$' -benchtime=1x -cpu=1 -benchmem
go test ./internal/ui -run '^$' -bench 'WorkspaceDraw|SQLCompletionLargeCatalog|LoadedDocumentSearch/literal' -benchtime=220ms -cpu=1 -benchmem
```

### December 13: Arun and earlier clients

Linux amd64, Core Ultra 7 270K Plus, VTE 0.84.0, DejaVu Sans Mono 10. Local warm runs; the VTE and grid numbers include the value-preservation changes in `850df1b`. The MCP timings predate the final UI and review fixes. These are not promises for remote hosts or benchmarks of every client. The synthetic SQLite fixture has a million orders, a 97-column table and 100 multiline documents. Its main-file SHA-256 was `b3aa5b2152c8a05a028eb8c67a56c12b6cfb71ef48dd20b0abc2ecf99514a6ef` before and after.

| Terminal, default layout | 80×24 visible rows / median ms | 120×34 visible rows / median ms |
| --- | ---: | ---: |
| dbterm Tamor | 4 / 33.385 | 11 / 67.420 |
| dbterm development | 12 / 16.722 | 24 / 16.573 |
| LazySQL 0.7.0 | 4 / 16.766 | 9 / 31.999 |

Each key requests a 100-row page. Wait for its caption and **every expected visible ID** in VTE's text buffer. Pages 2–20, drop the first transition. This includes terminal scheduling; one frame should not be interpreted as a SQL latency. More visible rows also mean more terminal bytes.

The Go benchmark for SQLite query and grid construction, without terminal drawing, measured 0.287 ms first page, 0.323 ms indexed filter, 4.400 ms uncached wide page and 0.852 ms documents (median of three batches of ten, one CPU). This includes the zero-row column check used to prevent automatic date parsing.

| 100 rows, median ms | dbterm MCP persistent | DBX MCP persistent | dbterm MCP fresh | DBX CLI fresh |
| --- | ---: | ---: | ---: | ---: |
| First page | 2.237 | 6.840 | 14.543 | 10.577 |
| OFFSET 900000 | 44.714 | 60.119 | 74.284 | 67.244 |
| Indexed group 33 | 2.343 | 6.986 | 14.782 | 10.890 |

Persistent: initialize once, alternate client order, one warm-up and 30 pairs per query. Time request through response line before client parsing. Fresh: one warm-up and 15 pairs with process launch, initialization as applicable, parsing and shutdown. DBX CLI 0.4.148 started faster than a new Arun MCP process on all three. Use `--fresh-mcp` in the harness to reproduce that older comparison. This does not time desktop rendering.

**Search:** `BenchmarkLoadedDocumentSearch` searches a 9,699,328-byte document for absent `shipment`. Three batches of four iterations, one CPU, Go 1.27.5: median 137.81 ms with the original case-insensitive regexp, 16.39 ms with a streaming Unicode simple-fold prefix matcher, zero allocations per timed literal scan. Input and matcher setup excluded. Above 512 KiB of values, the UI hands off immutable string references to a cancellable worker. This avoids duplicating a document to lowercase it. The grid still has row limits rather than a hard memory ceiling.

### Reproduction

Run from a source checkout with Go 1.27.5, SQLite, Python 3 with GTK 3 and VTE bindings, and an isolated display. Use an empty working directory for output and isolated peer profiles. Configure DBX's `sqlite` profile to point only at the fixture. See [terminal harness](https://github.com/shreyam1008/dbterm/blob/main/scripts/compare-terminal-paging.py), [MCP harness](https://github.com/shreyam1008/dbterm/blob/main/scripts/compare-read-only-mcp.py) and [fixture generator](https://github.com/shreyam1008/dbterm/blob/main/scripts/large-result-fixture.py).

```sh
go build -trimpath -ldflags="-s -w" -o "$OUT/dbterm" ./cmd/dbterm
python3 scripts/large-result-fixture.py sqlite | sqlite3 "$OUT/orders.db"
python3 scripts/compare-terminal-paging.py "$OUT/orders.db" "$TAMOR" "$OUT/dbterm" --lazysql "$LAZYSQL"
python3 scripts/compare-read-only-mcp.py "$OUT/orders.db" "$OUT/dbterm" "$DBX_MCP" "$DBX_DATA" --dbx-cli "$DBX_CLI"
DBTERM_PERF_ENGINE=sqlite DBTERM_PERF_DSN="file:$OUT/orders.db?mode=ro" go test ./internal/ui -run '^$' -bench '^BenchmarkLargeResults$/browse/(first|filter_index|wide_uncached|documents)$' -benchtime=10x -count=3 -cpu=1
go test ./internal/ui -run '^$' -bench '^BenchmarkLoadedDocumentSearch' -benchtime=4x -count=3 -cpu=1
```

## Backup and checkpoint validation

- Two SQLite images, 100,000 invoices with integer primary keys 0–99,999, one client, Unicode notes, `balance_cents = 12564 + id`. In the later image set balances to zero where `id % 1000 = 0`. Three `backup compare --rows` runs found exactly 100 updates with the expected IDs, column and before/after values; hashes unchanged, no leftover staging files. Process times 2.77, 2.76 and 2.79 s; median peak RSS 151,552 KiB (maximum 151,688 KiB). This includes private staging and the disposable comparison store.
- Synthetic retail journey: two inserts, seventeen updates and two deletes in an image comparison; 21 changed rows streamed. Identical compressed snapshot: no changed rows. Guarded live checkpoint: one insert, two updates and one delete. Reopened a saved report and inspected fields. Tests cover encrypted/compressed images, keyless duplicate counts, unstable rowids, empty baselines, cancellation, sidecars and concurrent catalog recovery.
- [SQLite walkthrough](https://dbterm.shreyam1008.com.np/first-workflow/): used separate profiles in 120×34 VTE with the checksum-verified v0.13.0 Linux amd64 download and `3931e16`. Both opened a new practice file, pinned `tasks`, created `before.sqlite3`, recorded the two statements, showed `todo` → `done`, removed the journal and created `after.sqlite3`. Checked SQLite integrity, row contents and both manifest hashes in each run. The preview CLI read each pair: one summary, one inserted task (4), one updated task (1, `status` only), unchanged file hashes and empty staging. In the preview TUI, `Alt+W` → `B` reproduced the checkpoint from the two backups. Reopening the saved report showed the same values.
- Real server journals over a million pre-existing rows: PostgreSQL 19 Start/Stop 27.58/8.10 ms (one event), MySQL 8.4.11 127.26/22.04 ms and MariaDB 11.8.6 138.08/8.48 ms (three changes). Single sparse runs with consent to install source objects. Full snapshot capture reads all rows and is a different workload.
- MariaDB returned SQL NULL for `generation_expression` and a different nullable-default representation. Normalize these metadata differences while retaining object ownership proofs. Verified the native dump → inspect → restore path, including `नेपाल` over a forwarded TCP port. A second restore client must never automatically replay a failed restore.
- DuckDB: real Linux amd64 engine, standalone files, schemas/views, composite foreign keys, decimal and nested changes, reopened checkpoint, locked backup, scheduled job, compressed image comparison, writer contention and WAL rejection. Retain a separate open-file-description reader lock: on Linux, closing an unrelated descriptor can release process-scoped file locks. Copy from the exact locked descriptor. Keep the optional CGO build separate: one stripped build was about 101 MB versus 24 MB for the standard binary. No arm64 runtime claim, MCP or automated restore.
- The local libSQL checks are not hosted Turso or Cloudflare D1 coverage. Direct comparison only supports database images. Replaying SQL dumps would require trust, execution and target isolation. For other formats use a live checkpoint and a separate isolated recovery drill. A net diff does not identify writers or supply point-in-time restore.

### Many small tables: measure the time to a visible report

Each SQLite file had 100 tables named `tbl0000` through `tbl0099`, each with `(id INTEGER PRIMARY KEY, status TEXT)` and one row. ID 1 changed from `todo` to `done` in every table. In an isolated 120×34 VTE session (DejaVu Sans Mono 11), open `Alt+W` → `B` from the Dashboard, paste both paths and time **Enter on Compare** until `Changed Tables` and `status: todo → done` appear. Repeat three times in the same session. Compare the saved data separately from the screen timing.

| Path | Three runs (ms) | Median (ms) |
| --- | --- | ---: |
| TUI, `3931e16` | 6,104 / 10,216 / 9,654 | 9,654 |
| TUI, coalesced progress (`b5ccc51`) | 87 / 81 / 82 | 82 |
| TUI, coalesced progress with elapsed clock | 87 / 84 / 87 | 87 |
| CLI, `3931e16`, fresh `backup compare --rows` process | 82 / 91 / 82 | 82 |

The old worker waited for the terminal while holding a catalog transaction. The three runs showed 355–480 distinct progress states. The new worker keeps one latest sample. A separate timer allows at most one pending redraw per operation, at least 100 ms apart. When checking or decrypting a file produces no new samples, the elapsed clock still updates about once a second. A fast comparison goes straight to the report. This measures a rendering bottleneck on a many-table fixture, not a faster database scan. CLI time includes process startup and JSONL output; the TUI saves a persistent report.

All three builds used byte-identical inputs. Checked every saved table name, ID, changed column and before/after value, both SHA-256 digests, catalog integrity and empty staging. A 60×16 run with 1,000 tables kept both paths visible at confirmation and saved 1,000 correct updates. Cancelling during comparison of 4,000 tables at 80×24 left the catalog and staging empty. In a shorter 1,500-table run the operation finished before cancellation took effect; the complete report remained available with all 1,500 changes.

At 40×12, tabbing to Compare originally scrolled both names and the local-storage notice out of view. After tightening the form and progress display, repeated the 4,000-table run to completion at that size. Checked both filenames, local-save and no-restore notices, table position, percentage, elapsed time and cancel key, then opened a changed row, inspected the full cell and reopened the saved report. Verified all 4,000 changes independently in the catalog. Long paths still scroll within their fields.

Follow-up: recorded the actual terminal stream during `Esc` at 40×12. The first visible line was only “requested”; the top of the modal was off-screen. The shorter acknowledgement fits with both borders. Cancellation left all ten catalog tables empty. A subsequent completion recorded all 4,000 `status` updates and both file hashes. The narrow report now keeps both filename beginnings and the paging keys. A simulated resize from 120×34 to 40×12 while reading a cell reproduced a clipped `Esc` action. Refit the open row and cell views on draw.

### Turso and D1: verify the fields, not just totals

The original test produced the right row counts on both clients: one insert, one update and one delete. Checking the actual update exposed missing data. The seven changes were BLOB `X'61'` → text `'a'`, `X'FF'` → `X'FE'`, empty BLOB → empty text, a space → `T` in a timestamp, `9007199254740992` → `9007199254740993`, integer `42` → REAL `42.0` and `hello` → `नेपाल`. Using both `'1'` and `X'31'` as keys also caused a duplicate baseline identity.

| Changed columns recovered | Before, SQLite-backed HTTP simulation | Typed HTTP simulation | Local engine runtime |
| --- | ---: | ---: | ---: |
| D1 raw client | 2/7 | 7/7 | 7/7, Miniflare 5.20261208.1 / workerd 1.20261208.1 |
| Turso Hrana client | 3/7 | 7/7 | 7/7, libSQL `sqld` 0.24.32 |

The simulation served `cfd1` raw rows and libSQL `/v2/pipeline` from SQLite 3.46.1 in `mode=ro` with `query_only` on. A separate writer changed the fixture. The second pass used a loopback bridge from the D1 raw response format to Miniflare's D1 binding, and the real libSQL HTTP server. These tests cover the clients and local engines, not hosted credentials, quotas, replicas or Cloudflare's native export service.

- Preserve storage classes in generated reads before timestamp conversion or JSON number rounding. Escape text resembling a transport tag. Keep finite REALs numeric: decimal conversion can round adjacent values. Reading malformed `FF` → `FE` text initially failed on `sqld` and silently reported zero updates on D1. Protecting the original bytes before JSON serialization recovered both values. All 65,536 two-byte TEXT combinations round-tripped through the D1 expression on SQLite 3.46.1.
- A reviewer asked about negative zero. In an untyped column, the local D1 binding turned `-0.0` into JSON `0`: a change from `-0.0` to `0.0` disappeared. SQLite compares them equal, but the profiler hashes their different IEEE 754 bits. For D1 REAL zero only, use [D1's math functions](https://developers.cloudflare.com/d1/sql-api/sql-statements/#supported-sqlite-extensions) to distinguish `atan2(-0.0,-1)` from `atan2(0.0,-1)` before transport. Both runtime tests then preserved signed zero, the smallest positive and negative subnormals and literal text `z`, and the report showed one update. This cannot recover a sign already discarded by SQLite's column affinity.
- A 100-column table with a stable key worked. Without one, workerd rejected `SELECT rowid,*` with “too many columns in result set.” Full-row matching now reports exactly one deletion when one of two duplicate rows is removed. For 100 64-byte column names and a 64-byte table name, short internal aliases brought the longest observed page query from 94,115 to 64,293 bytes. With the signed-zero check it measured 68,983 bytes, below [D1's 100,000-byte SQL limit](https://developers.cloudflare.com/d1/platform/limits/). The trace showed one header probe before page one and none on page two. Refresh and all-matching export read the current schema.
- Reopened unversioned catalogs written by the actual v0.13.0 profiler via a Go overlay. Each engine reported zero changes on rescan and three updates after the fixture edit; all four composite-key highlight states matched. New Turso/D1 checkpoints use encoding 2. Tested signed integer limits, large implicit rowids, NULL, NUL, mixed keys, adjacent REALs, infinities, typed filters, forward/reverse relationships, End and both CSV scopes. Keep the indexed column bare and reconstruct typed keys on the parameter side.
- A volatile view could run `random()` separately for the tag and the exported value when SQLite flattened the query. `LIMIT -1 OFFSET 0` retains the whole export and evaluates the value once. A Turso logical dump replayed into an isolated SQLite database passed integrity and foreign-key checks, including malformed text, Unicode, BLOBs, integer limits, subnormal and adjacent REALs. Use 17 significant digits: SQLite 3.46.1 parsed the shorter `4.24364083789963e-147` as an adjacent double.

#### D1: three different size limits

1. **Statement size** depends on identifiers and predicates as well as the projection. The wide-table measurement above is a fixture, not a guarantee for arbitrary schemas. `EXPLAIN QUERY PLAN` still used the composite and mixed-key indexes.
2. **Value size.** A reviewer spotted that hex plus a tag takes 2,000,001 bytes for a 1,000,000-byte value. Local workerd accepted that expression, but SQLite with `SQLITE_LIMIT_LENGTH=2000000` rejected it. Pass multiline ASCII directly and check NUL separately because `GLOB` stops there. For non-ASCII or NUL-containing text and for BLOBs, use tagged hex below 1,000,000 bytes and tagged raw bytes at or above that threshold. Decode long hex parameters in two parts *before* concatenating. The constrained SQLite test passed through 1,999,971 bytes. The workerd bridge separately verified 1.0–1.1 MB values, predicates, End, page and all-matching CSV, and malformed-text changes. The same review identified a missing BLOB label on untyped SQLite cells; both table and editor regressions now pass.
3. **Response size.** The bridge simulated [Cloudflare's 50 MB query-result rejection](https://developers.cloudflare.com/changelog/post/2026-10-30-query-result-size-limit/) on a 52,801,350-byte serialized response from 30 large Unicode rows and one small row. A 100-row preview retried at 10 rows; the next page began at ID 11 and End reached ID 31. Full scans cannot share a snapshot across D1 requests. Reject an oversized table rather than stitch pages together. Failed Stop retained the active checkpoint and its previous update, all-matching CSV left no files, and Stop succeeded after the test writer removed the oversized rows. The bridge's JSON byte count is a simulation, not a measurement of Cloudflare's accounting.

**Cost of exact values.** On SQLite 3.46.1, an eight-column orders fixture included binary data, integers above 2^53, REALs, timestamps and 5% Unicode notes. Before the signed-zero fix, median query and fetch time over eight alternating warm runs in Python went from 0.045 to 0.210 ms for 100 rows and from 10.59 to 37.30 ms for 20,000. Compact JSON grew from 10,870 to 11,653 bytes and from 2,459,765 to 2,565,871 bytes respectively. These are local SQL and serialization measurements, excluding HTTP, Go decoding and terminal drawing. Ordinary previews pay a small fixed cost; large scans can pay substantially more. Generated reads take that tradeoff so different IDs and cell types stay distinct. User-entered SQL goes directly to the driver.

Run the maintained storage, transport and grid regressions without hosted access:

```sh
go test ./internal/database ./internal/d1sql ./internal/changeprofiler ./internal/ui ./internal/backup -run '^Test(D1|RemoteSQLite|LegacyRemoteSQLite|LogicalDump|Turso|SQLiteUntypedBlob|SQLiteTypedSnapshot|ResultFilterSQL)' -count=1
```

### Recovery drill: can we read the dump, and do its values match?

Used the checksum-verified v0.13.0 binary and the preview with the `sqlite3` 3.46.1 client. Inputs were a preview Turso logical dump made against local `sqld`, real SQL generated by Miniflare 5.20261208.1's D1 exporter, and synthetic completion manifests with the measured size and SHA-256. Used a fresh SQLite target per case. These are local engine and client tests, **not** hosted export tests.

| Test | Outcome |
| --- | --- |
| Replay the same Turso dump with both binaries | Both recovered Unicode, binary data, empty values, malformed and NUL text, integer limits and tested REAL values. This tests Tamor's reader, not the fidelity of its older exporter. |
| Customers, orders, a view and foreign keys | Tamor treated the ordinary D1 export as generic SQL and rejected the `sqlite_sql` sidecar. The preview recognized it with and without the sidecar and through gzip. All three recovered `नेपाल`, `O'Brien`, `00FF`, empty BLOB, empty text and NULL. |
| Add `WITHOUT ROWID` | Both recognized the file because this independently identifies SQLite. Recognition alone says nothing about fidelity. |
| Header only, generic SQL, conflicting MySQL syntax, altered bytes, read-only target, hosted target, missing `--yes`, DuckDB restore | All eight stopped without creating a target. No files remained in temporary staging. |

All six successful preview replays passed full `PRAGMA integrity_check` and `PRAGMA foreign_key_check`. Two included deliberate precision probes. Comparing `CAST(total AS TEXT)`, `typeof(total)` and `hex(note)` with the original values revealed losses **already in the native SQL**:

- `9007199254740993` became `9007199254740992`.
- `9223372036854775807` was emitted as `9223372036854776000`, then stored with SQLite type `real`.
- In a note containing both literal `\n` and a newline, the export's `replace(…, '\n', char(10))` converted both into newlines.

The [exporter source](https://github.com/cloudflare/workers-sdk/blob/e35c4a154ea16a96b47cb2e68a4930c1d833e81d/packages/miniflare/src/workers/d1/dumpSql.ts), [reported remote integer loss](https://github.com/cloudflare/workers-sdk/issues/15378#issuecomment-7116555484) and [mixed-line-break report](https://github.com/cloudflare/workers-sdk/issues/9042) explain why the preview warns during export, manifest creation, inspection and review. Do not reconstruct guessed values from the downloaded file or infer export fidelity from the separate typed query path.

**Detection choices.** Rejected trusting a manifest alone or accepting every SQL-looking download. Look for the leading `PRAGMA defer_foreign_keys=TRUE;` and a recognized body in the decoded prefix. A view-only export was recognizable. The local exporter refused FTS5; dropping the last AUTOINCREMENT table left only the header and `DELETE FROM sqlite_sequence`, which cannot initialize a fresh database. Empty or ambiguous payloads fail before publication. Tests also exercise a TLS download fixture, raw recovery copies, compressed bundles, conflicting inner and outer source declarations and staged reinspection.

Two independent reviews caught a valid multiline `delimiter` column and `engine =` expressions falsely classified as MySQL. Scanning individual lines or unquoted words was too broad. In the 256 KiB signature prefix, ignore quoted data and ordinary comments, keep executable MySQL directives, and check statement boundaries for commands such as `DELIMITER` and `COPY … FROM stdin`. Check `ENGINE=` after the closing parenthesis of a table definition. Replayed nine more local Miniflare exports, including multiline declarations, a `CHECK`, a view, a partial index, a trigger assigning `client_encoding`, a table called `stdin` and quoted SQL snippets. All nine passed SQLite integrity and foreign-key checks. Real MySQL table options, delimiter directives and PostgreSQL copy commands still blocked recognition in the conflicting fixtures.

A follow-up Miniflare export contained `FROM (SELECT * FROM cars) charset WHERE engine = 'diesel'`. The alias `charset` and keyword `WHERE` looked like a MySQL character-set option. Requiring `DEFAULT` fixed the view but let `CHARSET utf8mb4 ENGINE=…` through. Instead, look for the no-equals option after a `CREATE TABLE` column list in the same statement. The SQLite view replayed and returned `diesel`; the mixed `CHARSET`, `CHARACTER SET`, `COMMENT` and `ROW_FORMAT` fixtures remained ambiguous. This is a bounded signature check, not a parser for arbitrary SQL.

**Literal NUL.** Miniflare exported `'left'||char(0)||'right'` as an actual zero byte inside a quoted SQL string. `sqlite3 -batch -bail` failed. The source probe `instr(note,char(0))` returned 5 and `hex(note)` returned `6C656674007269676874`. A second fixture with five long rows first placed the zero at byte offset 280,482, beyond signature detection. Check the full download during streaming, and collect the same flag during existing checksum, decoding and staging passes. Both early and late zeros were refused in raw and gzip inspection and in unwrapped local and SFTP format checks. This check requires no extra full read. Keep hex-encoded BLOBs and Turso's encoded text valid. These exercises used local runtimes, not hosted accounts.

**Terminal and cancellation.** At both 40×12 and 80×24 in VTE, opened `Alt+K` → `I`, verified that generic SQL and DuckDB had no restore action, scrolled the review, pressed `Enter` on the text without starting a restore, backed out, then explicitly approved a fresh SQLite replay. Tested repeated forward and reverse Tab navigation: `tview.Form` remembered the last button, so entering the actions must explicitly select the first or last according to direction. Checked values, source hashes and staging independently. For a SQLite image at 40×12, the basename was refused, the full target path was accepted and the pre-restore snapshot retained the old tasks while the target contained the new ones. The two gallery captures use the actual gzipped Miniflare export and a separate `/recovery` directory in an isolated mount namespace.

The 40×12 consent test exposed a platform difference: Windows normalized away the fixture's trailing ASCII space, whereas Linux kept it. Check the absolute destination that the restore plan will use and reject the other spelling on each platform. Trimming the confirmation field would accept the wrong answer.

Reproduced a separate reporting bug by canceling while a failed client's last diagnostic was flushed. Both the process wrapper and the restore dispatcher were replacing the real error with `context canceled`. Track whether cancellation actually stopped the client and retain the redacted error cause. If cancellation interrupts file publication after database success, report both outcomes. Reproduce the maintained cases with:

```sh
go test -race ./internal/backup ./internal/ui -run '^Test(D1|InspectDetectsSupportedPayloads|CreateNativeBackupCloudflareD1|VerifyNativeBackupRequires|StageCopyArtifactForInspectionLocal|ExecuteExternalRestore|RestoreClientFailure|BundleRestore|BackupInspection|RestoreReview|RestoreTarget)' -count=1
```

### Failures that changed the implementation

- SQLite: the first comparison missed all six changed fields in a storage-class and timestamp fixture. Declared type alone could not identify a BLOB; driver conversion normalized date text and JSON encoding replaced invalid UTF-8. Preserve actual storage, use an expression that leaves timestamp text alone and record the snapshot encoding per anchor. A legacy baseline must still compare using its original rules. Results now match typed key hashes directly and read only the change kind and column list for highlighting.
- SQLite query plans: `SELECT +id AS id, … ORDER BY id` sorted the entire table in a temporary B-tree. Ordering by `invoices.id` instead lets SQLite use the actual key. Nine alternating warm scans of the 100,000 invoices using Python and SQLite 3.46.1 measured 33.32 vs 25.19 ms median including iteration. The separate end-to-end comparison above previously measured 2.91 s. Regression tests check actual Go-driver plans for integer, composite temporal and unique keys.
- Upgrades: both reviewers found missed legacy highlights on date keys and on a text column whose first visible value was a BLOB. Reproduced both with an old-format baseline; match the driver's original date parsing and declared type only for legacy keys. SQLite and DuckDB now record a snapshot version. Unmarked development DuckDB captures cannot be safely compared across the change in serialization; preserve their last report and require a new baseline. Never retire an unknown newer encoding.
- DuckDB: the first build returned three of five changed fields. `to_json` alone rounded nested numbers and conflated JSON `null` with SQL NULL. Preserve nested JSON as raw strings before serialization, including UNION tags. Comparing a copied list against the native column also failed; use its displayed serialization for collection predicates. Tests cover grid, End, same-value search, filtered CSV and both directions of a UUID plus 34-digit decimal foreign key.
- CLI: closing stdout terminated the original process via `SIGPIPE`, leaving a private report. Deliver the error to the comparison command so cleanup runs. A `?` in the temporary path also created a truncated catalog outside its private directory. Encode literal SQLite paths as file URLs. Rechecked closed stdout for text, JSON, and JSON Lines on both image engines, no-change JSON arrays, unsupported DuckDB staging paths, exact hashes and empty temporary directories.
- Review: two static reviewers independently confirmed the locked-descriptor copy, unwrapped DuckDB verification, selected-query routing and editor-focus fixes. Follow-ups preserved JSON field order and clarified invalid staging paths. Retain real whitespace in filenames; treat an all-whitespace optional key field as empty. Catalog-wide serialization intentionally makes a second terminal wait or retry rather than recover a comparison still in progress.

## Product boundaries and next steps

The grid stays read-only. `Enter` in the existing editor runs the whole draft and can write on writable connections. Selection and plan actions use a separate single-read policy plus engine restrictions. Future write actions belong only on the roadmap: predefined reviewed scripts, target-specific explicit permission, visible parameters and execution evidence. No inline grid mutation.

The screenshot source is `docs/screenshots.json`. Use disposable fictional data, verify keyboard paths, inspect every image for local paths and secrets, and retain original terminal dimensions. Regenerate the paired README section with `bun run site/scripts/readme-tour.mjs` and check `bun run verify` from `site`. The development tour is not evidence that a preview shipped. Review [Google's image guidance](https://developers.google.com/search/docs/appearance/google-images) and [image sitemap format](https://developers.google.com/search/docs/crawling-indexing/sitemaps/image-sitemaps) when changing asset URLs.
