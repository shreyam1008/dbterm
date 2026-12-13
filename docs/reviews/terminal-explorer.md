# Choosing a terminal database explorer: dbterm, Harlequin, LazySQL, rainfrog and DBX

13 December 2026 · [Visual guide](https://dbterm.shreyam1008.com.np/features/#quick-tour) · [Earlier workbench measurements](https://github.com/shreyam1008/dbterm/blob/main/docs/reviews/read-only-workbench.md)

The comparison describes [v0.14.0 Arun](https://github.com/shreyam1008/dbterm/releases/tag/v0.14.0). Measurements below refer to the development builds tested against [v0.13.0 Tamor](https://github.com/shreyam1008/dbterm/releases/tag/v0.13.0). DuckDB remains an optional Linux source build.

For investigating a deploy, dbterm's strongest combination is a read-only Results grid, relationship navigation, a named before/after report and independent recovery copies. For a terminal SQL IDE with lots of adapters, start with Harlequin. LazySQL and rainfrog are strong choices for Vim users. For a graphical client with a CLI, MCP, many non-SQL stores and SQL file tools, try DBX.

## Workflow comparison

This is a comparison of documented workflows, not an exhaustive list of plugins. “Not identified” means we did not find an equivalent in the cited materials. A query export, a scheduled full backup, a structural schema diff and a row-level net-change report answer different questions. No points for editing records: the dbterm grid is deliberately read-only.

| Task | dbterm 0.14.0 | Harlequin 2.18.0 | LazySQL 0.7.0 | rainfrog 0.4.7 | DBX |
| --- | --- | --- | --- | --- | --- |
| Interface | Terminal, CLI, local MCP | Terminal SQL IDE | Terminal, Vim bindings | Rust TUI, modal editing and mouse | Desktop/web, CLI, MCP |
| Database coverage | PostgreSQL, MySQL/MariaDB, SQLite, Turso, D1; optional Linux DuckDB | DuckDB and SQLite bundled; Python adapters including Postgres, MySQL and ODBC | Includes MySQL, PostgreSQL, MSSQL, SQLite and ClickHouse | PostgreSQL tier 1; MySQL, SQLite, Redshift and DuckDB tier 2; Oracle tier 3 | Includes SQL Server, Oracle, DuckDB, D1, Redis, MongoDB, search and vector stores |
| Find data | Server database picker, expandable columns, pins, palette, typed filters | Catalog, file picker, S3 and adapter-specific metadata | Database tree, filter, pins, table and metadata tabs | Schema switching, table filter and preview | Searchable pinned schema tree, file preview, full-text search |
| Relationships | Parent and child traversal, composite keys, Backspace to original filtered page and cell | Catalog depends on adapter | Foreign Key Jump and reverse filtered jump | Schema and table preview | Foreign-key metadata and visual schema tools |
| Editor | Local completion and templates, eight independent drafts, selected read, non-ANALYZE plan | Buffers, selection, cancellation, transaction control, file workflows | SQL editor, tabs, query preview | Vim-style editing, SQL/schema/path completion | CodeMirror, selected SQL, formatting, diagnostics, SQL files |
| Reuse | Target-specific history, persistent favorites, drafts in memory | History and buffer recovery | Query history and multiple connections | Session history and favorites | Persistent history, snippets, restored tabs |
| Inspect and share | Paged values, raw/pretty JSON, filtered CSV, loaded-text search, two-row diff, JSON/CSV/Markdown copy | Result viewer and adapter exports | JSON viewer, range and marked-row copy in several formats, full query CSV | Clipboard, CSV export documented as blocking | Virtual grid, details, filters and multiple export formats |
| Before and after | Snapshot checkpoints, keyed journals with consent, direct same-engine SQLite or optional DuckDB image pairs | Equivalent report not identified | Equivalent report not identified | Equivalent report not identified | Cross-connection schema diff; equivalent checkpoint row report not identified |
| Recovery | Native agent, full artifacts, age, manifests, local/SFTP transfers, rclone pull, guarded restore | Query export | Table and query export | Result export | Background MySQL, PostgreSQL and openGauss SQL backups |

**Sources:** [Harlequin README](https://github.com/tconbeer/harlequin/blob/v2.18.0/README.md), [editor actions](https://github.com/tconbeer/harlequin/blob/v2.18.0/src/harlequin/app.py), [adapters](https://harlequin.sh/docs/adapters), [LazySQL README and keymap](https://github.com/jorgerojas26/lazysql/blob/v0.7.0/README.md), [rainfrog features, support tiers and keys](https://github.com/achristmascarl/rainfrog/blob/v0.4.7/README.md), [DBX overview](https://github.com/t8y2/dbx#readme) and [background backup worker](https://github.com/t8y2/dbx/blob/main/docs/background-database-backups.md). DBX documentation follows its main branch. The DBX executable measurements below use 0.4.148. Harlequin and rainfrog were researched, not timed.

**Open gaps:** full Vim editing, SQL formatting and diagnostics, opening SQL files in a buffer, a broader driver ecosystem, integrated SSH tunnels, analytical file preview, diagrams, multiple simultaneous result sets and full arbitrary-query exports. Loading another saved query must not discard draft state. Exporting the displayed page must not silently replay arbitrary editor SQL. Additional database adapters need real-engine coverage for metadata, precise values, backup, verification, checkpoint identity and recovery before promotion.

## Measurements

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

Persistent: initialize once, alternate client order, one warm-up and 30 pairs per query. Time request through response line before client parsing. Fresh: one warm-up and 15 pairs with process launch, initialization as applicable, parsing and shutdown. DBX CLI started faster on all three. Persistent results favored dbterm here, but the deep-offset order reversed on an earlier run. This does not time desktop rendering. Compare every result against Python SQLite, including order. Use the actual native DBX CLI package, not a desktop executable with the same name.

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
