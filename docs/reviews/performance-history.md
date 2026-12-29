# dbterm performance since v0.12.0 Koshi

29 December 2026 · [Checkpoint guide](../change-profiler.md) · [Explorer comparison](terminal-explorer.md)

What gets faster depends on the job. On a local SQLite table with 100,000 rows, scanning a saved checkpoint after 1,000 updates went from **1.43 s in Koshi to 276 ms in Gandaki**. Capturing the baseline still took 1.16 s. If you need two existing backup files compared, skip capture and use `dbterm backup compare --rows` instead.

## Same SQLite workload across versions

Median milliseconds, three runs per version. Ratios divide the earlier time by the Gandaki time before rounding. Each row measures one operation. Keep these ratios separate from the terminal, journal and backup measurements below.

| Rows and operation | v0.12.0 Koshi | v0.16.0 Trishuli | v0.17.0 Gandaki | Since Koshi | Since Trishuli |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1,000 · capture | 9.615 | 9.460 | 8.558 | 1.12× | 1.11× |
| 1,000 · unchanged | 9.941 | 3.908 | 3.137 | 3.17× | 1.25× |
| 1,000 · 1% updated | 9.172 | 4.489 | 4.051 | 2.26× | 1.11× |
| 100,000 · capture | 1,385.23 | 1,352.37 | 1,156.77 | 1.20× | 1.17× |
| 100,000 · unchanged | 1,422.04 | 338.42 | 246.58 | 5.77× | 1.37× |
| 100,000 · 1% updated | 1,433.51 | 364.91 | 276.01 | 5.19× | 1.32× |

At 100,000 rows and 1% updated, Go allocated 308.49 → 177.63 → 122.50 MB per scan. This adds up allocations across the whole operation. Peak resident memory is a separate measurement.

## Crossing the compact index limit

Trishuli can hold 1,048,576 compact entries. One more row used to switch the whole table to individual catalog lookups. Gandaki keeps the same cap. For eligible live SQLite checkpoints, SQLite sorts saved identities and full fingerprints locally. dbterm reads them alongside the source in signed key order and fetches the complete saved images for changes. A scan still reads every selected source row.

**Fresh catalogs, 1% updated.** Three runs each using `BenchmarkCheckpointLarge`. The machine was busy with other builds and tests. The 1,000,000-row Gandaki samples varied from 2.58 to 13.38 s, enough to reverse the apparent direction of the result.

| Rows | Trishuli median | Gandaki median | Go allocation per scan |
| ---: | ---: | ---: | ---: |
| 1,000,000 | 3.76 s | 8.44 s | 1,659 → 1,227 MB |
| 1,048,577 | 28.25 s | 4.41 s | 3,251 → 1,379 MB |

**Rescans of one saved baseline per size.** To check that reversal, capture once with Trishuli, update the source once and open it with `PRAGMA query_only=ON` for every scan. Alternate which build goes first in each pair. Discard one warmup pair and take the median of five further pairs, each in fresh processes. Time only `Store.Scan` with `finish=false`. Measure process CPU across the same call. After each scan, hash the ordered JSON Lines from `WalkDiffRows`. All 12 streams matched at each size, including the warmup.

| Rows | Updates | Wall time, Trishuli → Gandaki | Ratio | Process CPU |
| ---: | ---: | ---: | ---: | ---: |
| 1,000,000 | 10,000 | 3.006 → 2.655 s | 1.13× | 2.945 → 2.593 s |
| 1,048,577 | 10,485 | 27.962 → 4.120 s | 6.79× | 25.603 → 3.926 s |

To check the shared results, send each `items` row from `WalkDiffRows` to Go's `json.NewEncoder(hash).Encode(row)` in order, including each trailing newline. Exclude the summary. The SHA-256 values were:

- 1,000,000 rows: `6008dd461280b6e821ff0b336dfb4ceeafe09a08e475cf8ed45a8b33dc7bd77c`
- 1,048,577 rows: `967c75e53c9fce82ad110a5be0d2cea8a2130e376369051baf71f00b185151c4`

At 1,048,577 rows, process peak RSS **increased** from 234,768 to 287,480 KiB (22.5%, `/usr/bin/time`, includes opening the catalog and hashing the result). The sort also needs temporary space proportional to the keys and fingerprints. A Linux trace on a separate mixed fixture showed two unnamed `0600` temporary files. Allow room on the temporary volume and protect it like the saved reports. The Go index limit excludes SQLite caches, sort buffers, the current row and the report.

### Which tables benefit?

- The ordered scan needs a typed local SQLite snapshot and a single `INTEGER PRIMARY KEY` that aliases the rowid. It derives the identity layout from the current projection. It checks canonical signed integers, key bytes, SHA-256 key digests, fingerprint lengths, ordering and counts. Layout mismatches roll back that table and retry exact lookup within the pinned read transaction. Cancellation and database errors abort the comparison.
- A separate baseline made with Trishuli contained 1,048,577 signed integer keys plus a text-key table. The new scan matched **11,633** ordered changes byte for byte, including both signed extrema, Unicode, BLOBs and 1,049 deletions. An independent check computed the expected identities and values from the mutations. Canceling a finish preserved the prior report and the active baseline.
- At 10,000 rows with 128-byte text, changing every row took 324 → 290 ms. Finishing after deleting every row took **85 → 105 ms**. With 4,096-byte text, capture took **167 → 178 ms**, updating every row 413 → 406 ms and finishing after deletion **71 → 80 ms**. These three-run medians include noisy results. Empty tables already use a bulk copy. Wide captures and dense changes still pay for encoding, compression and catalog writes.
- Reusing normalized cells and the common integer key layout reduced allocation. We tried inserting 16 baseline rows per statement and dropped the change: timings were inconsistent, system CPU rose and allocation savings were small. Expanding the in-memory index would move the same slowdown to a larger table.

## Earlier milestones

| Release and workload | Measured change | Scope and tradeoff |
| --- | --- | --- |
| [v0.13 Tamor · journal Stop](../change-profiler.md#million-row-measurements) | SQLite 2.66 → 0.40 s (6.65×), PostgreSQL 2.98 → 0.40 s, MySQL 2.99 → 0.42 s | One run per mode, 240,000 writes to 20,000 keys. Coalescing changes increased trigger-side write time. Journals require permission to install objects. |
| [v0.14 Arun development · paging](read-only-workbench.md#terminal-measurements) | 67.805 → 16.843 ms (4.03×); 11 → 24 visible rows | Tamor vs `4d35e4b`, 120×34 VTE, 18 page transitions. The test waited for visible IDs and cursor position. |
| [v0.15 Sunkoshi · reading](terminal-explorer.md#december-19-where-dbterm-spent-time) | Document search 16.871 → 5.727 ms (2.95×); completion 0.492 → 0.161 ms; redraw 1.590 → 1.221 ms | Separate local benchmarks: missing search term in 9.7 MB, large SQL catalog, 120×34 screen. Discovering 500 incoming SQLite references takes 8 queries instead of 500. |
| [v0.16 Trishuli · two backup files](terminal-explorer.md#december-29-from-two-sqlite-files-to-a-changed-field) | 41.56 → 0.787 s (52.82×); peak RSS 251,528 → 33,732 KiB | v0.15 and v0.16 Linux **release downloads**. One million integer-keyed SQLite invoices, 1,000 changes. Includes staging, hashing and JSON Lines. At 1,000 rows: 63.6 → 65.9 ms. |
| [v0.16 · report previews](terminal-explorer.md#december-29-from-two-sqlite-files-to-a-changed-field) | 40.3 → 0.44 ms; 106.9 → 0.40 MB allocated | Store reader only. 200 rows with 256 KiB of text each. Opening a deferred row still loads the full image. |

The [website measurements](homepage-performance.md) cover a different workload. On one Intel GPU the animated background used 54% less Chrome CPU time and 52% less GPU render time. Deferring the SQLite demo and other resources reduced initial decoded subresources from 1,450,677 to 355,550 bytes. The demo still downloads SQLite when opened.

## Reproduce the fresh-catalog tables

Linux amd64, Intel Core Ultra 7 270K Plus, Go 1.27.5, CPU 3, one benchmark CPU, local files, 29 December 2026. These are source benchmarks. Koshi `52e43bb` used a Go overlay with the common workflow and report assertions, retaining the current toolchain and module graph. Trishuli `67fd508` has the same internal Go code as v0.16.0 `b560160`. Gandaki used `1342843`'s snapshot implementation. Concurrent work and warm filesystem caches affect these local observations.

Run from a clean Gandaki checkout with the two historical tags available. Choose a CPU allowed on your machine or omit `--cpu`. Put `TMPDIR` on a local volume with several GiB free for the large case. The `large` command creates fresh catalogs. For the shared-baseline timings, reuse one catalog per size as described [above](#crossing-the-compact-index-limit).

```sh
python3 scripts/compare-snapshots.py common --cpu 3
python3 scripts/compare-snapshots.py large --cpu 3
python3 scripts/compare-snapshots.py dense --cpu 3
go test ./internal/database -run '^$' -bench '^BenchmarkSQLiteIncomingKeys$' -benchtime=3x -cpu=1
go test ./internal/changeprofiler -run '^$' -bench '^BenchmarkReportPage$' -benchtime=3x -count=3 -cpu=1 -benchmem
```

The [runner](../../scripts/compare-snapshots.py) rotates the first version over three rounds without discarding a warmup, using `-test.cpu=1 -test.benchtime=1x -test.count=1 -test.benchmem`. The [fixture](../../internal/changeprofiler/performance_test.go) creates `items(id INTEGER PRIMARY KEY, text_value TEXT NOT NULL, nullable TEXT, binary_value BLOB, amount REAL)` with IDs from 1, repeating 128-byte text unless specified, NULL, three binary bytes and `id/7.0`. The sparse update sets `nullable='change-0'` where `id%100=0`. Setup and mutations are excluded; database I/O and saving the report are included. Compare like operations, check counts and keep the raw samples when investigating a regression.

### Check against the published runner

We repeated the three Python benchmark sets with the same Gandaki implementation. `common` and `dense` used `d500af1`; `large` used `94a7724`, merged as `ffde2ee`. The 100,000-row sparse medians were 1,314, 380 and 280 ms for Koshi, Trishuli and Gandaki.

At one million rows the fresh-catalog Trishuli and Gandaki medians were 3.01 and 2.94 s. At 1,048,577 rows they were 33.82 and 3.99 s. Finishing after deleting every row remained slower for 128-byte text (69 → 80 ms), while the 4,096-byte case switched direction (77 → 69 ms). This variation is why the original results, repeat runs and shared-baseline measurements are reported separately.
