# Read-only workbench: design, measurements and upgrade checks

12–13 December 2026 · Linux amd64 · [User guide](../user-guide.md#browse-a-database) · [Whole-app audit](whole-app-audit.md) · [Reproduce the measurements](#reproduction)

At 80×24, the same `orders` page now shows **12 records instead of 4** with
Tables and Query still available. At 120×34 it shows **24 instead of 11**.
On the test machine, the median wait for the new page's visible IDs at
120×34 fell from **67.8 to 16.8 ms**. Opening a row always inspects it.
The grid has no edit, commit or write-back action.

## The same page, before and after

These are VTE captures of page 20 on a disposable SQLite database. The
highlight is on ID 1901. The time inside the panel is the fetch time; it
doesn't include rendering. The [terminal measurements](#terminal-measurements)
include the trip through the terminal.

| 80×24 · v0.13.0 (Tamor) | 80×24 · workbench |
| --- | --- |
| ![Four rows and three column headers with a border between records](assets/workbench-tamor-80x24.png) | ![Twelve rows, six headers, connection guard, cell location and actions](assets/workbench-after-80x24.png) |

| 120×34 · Tamor | 120×34 · workbench |
| --- | --- |
| ![Wide view with eleven rows; the Tables title is clipped](assets/workbench-tamor-120x34.png) | ![Wide view with twenty-four rows, active database, cursor type and contextual shortcuts](assets/workbench-after-120x34.png) |

### A short acceptance walk

1. Press `O` on the Dashboard. Choose an existing SQLite file and keep **Open file read-only** checked. **Test** should reject a missing file without creating one.
2. In Tables, click the disclosure arrow to examine columns without fetching data. Use `Ctrl+P` to find a table, view or `table.column`. `PgUp` and `PgDn` move through matches. Open a table and start moving in Results immediately.
3. Press `↑` from the first row and type part of a column name. Press `↓` to return to data. Press `/` to filter, `S` to sort, and `PgDn` to move a page. A declared relationship opens with `F`; Backspace restores the previous filter, order, page and cell.
4. Press `Enter` or double-click a value. Compare the same field across loaded rows with `P` and `N`. `Tab` focuses its value; `[` and `]` page through long content. `Esc` returns to the inspected cell.
5. Try `SELECT '{"k":2,"info":[11,12]}' AS doc;` in Query. In the inspector, `F` indents the JSON, `C` copies the original, and `Shift+C` copies the column name. No query is rerun. Formatting is limited to valid text objects and arrays up to 16 KiB and 32 levels. Indenting the source preserves number spelling, ordering and duplicate keys.

![Row Inspector showing indented JSON, loaded-row count, byte range and clickable shortcuts](assets/workbench-inspector-80x24.png)

## What informed the design

| Reference and feature | Decision for dbterm |
| --- | --- |
| [DBX grid and query editor](https://github.com/t8y2/dbx), [CLI](https://github.com/t8y2/dbx/tree/main/packages/cli) and [MCP](https://github.com/t8y2/dbx/tree/main/packages/mcp-server) | Compared the desktop's grid, filtering and object navigation with a real terminal. Keep order, filter, connection and guard visible. Use bounded pages instead of emulating a desktop scrollbar. Keep editing out of Results. Compare query paths separately below. |
| [LazySQL v0.7.0](https://github.com/jorgerojas26/lazysql/tree/v0.7.0) | Its schema tree, row selection, foreign-key jumps, count policy and JSON viewer are useful keyboard benchmarks. Let users inspect without losing the cursor. Show the full value on demand rather than reserving a permanent side panel. Tested its read-only mode below. |
| [Harlequin catalog and palette](https://github.com/tconbeer/harlequin/blob/main/src/harlequin/app.py) | Make objects and commands searchable together, including columns under collapsed tables. Show current key bindings. Rank locally and build highlights only for the top results. |
| [rainfrog navigation and history](https://github.com/achristmascarl/rainfrog) | Keep keyboard and mouse focus in sync, show the current panel with a double border, and return to the right draft when switching databases. Avoid a new editing mode. |
| [DataGrip server/client sorting](https://www.jetbrains.com/help/datagrip/tables-sort.html) | Explicitly separate table order, which belongs in SQL before paging, from stable sorting of a loaded manual result. A sort arrow must describe the rows actually returned. |
| [DBeaver Value Panel](https://dbeaver.com/docs/dbeaver/Value-Panel/) | Separate a compact preview from full text, binary and JSON inspection. Formatting and control-character escapes must never become the copied or exported value. |
| [SQLite URI modes](https://www.sqlite.org/uri.html) and [read-only WAL behavior](https://www.sqlite.org/wal.html#read_only_databases) | Use an engine-enforced read-only main file for inspection, with explicit creation for a new file. A live WAL database may still need sidecars. |

The product and source comparisons informed individual decisions. Only
LazySQL, DBX and the dbterm revisions have measurements here. The earlier
[LazySQL roadmap](../lazysql-research-dbterm-roadmap.md) is historical.

## Workflows that changed

- **Finding the next action.** Quick Start offers SQLite, a server/cloud connection and the guide. Dashboard shortcuts are clickable; double-click connects. Health precedes long paths. The active marker reflects a live pool rather than the last profile used. At narrower sizes, short text labels and whole shortcuts take priority over ornaments. Tables, Query and Results stack. Clicking the edge of a modal cannot activate controls behind it.
- **Reading dense data.** The header stays fixed. One line per record, muted separators and alternating backgrounds replace rows of box drawing. Fit widths once per page, so scrolling doesn't move columns. `A` saves the fitted widths; `0` restores automatic sizing. The border reports row, column, field and type where space permits. A SQL NULL, empty text and the string `NULL` have distinct inspection states. Empty-state guidance is drawn outside the data model: it cannot be selected, sorted, copied or exported.
- **Keeping results honest.** The initiating UI action captures a generation, requested limit, page, target and sort. Only the current request publishes rows. When refresh moves a column, resolve the order by name; a manual sort cannot leave a false server-order indicator. **More available** persists when a manual preview is truncated. Changing the limit does not execute SQL. A fast browse skips the loading overlay for 100 ms; it can still be canceled immediately.
- **Returning to work.** A connection/database switch parks the current draft in memory and drops the old undo stack. Drafts disappear at exit. A completed or interrupted write still reports its outcome against the initiating connection even if a later request owns Results. Cancellation is a request to the driver, not a guarantee of rollback.
- **Connecting to the intended database.** Parse a masked DSN once; later form edits win. Reject conflicting targets and unsupported transports without quoting secrets. Preserve forwarded ports, exact database/user spelling and PostgreSQL SSL mode through discovery and native tools. `D` in the database picker changes the next default. The Dashboard identifies a different live target with **Open:**; `W` resumes it. A deleted, retargeted or recredentialed login cannot silently reopen the old pool after reload. A stale connect cannot mark a replacement profile active.

### Read-only and upgrade boundaries

Results is always read-only. The SQL editor, restore and maintenance workflows
remain separate, deliberate operations. For servers, use read-only grants for
inspection: the editor's first-token guard cannot establish that a `WITH`,
`PRAGMA` or `EXPLAIN` has no side effects. The [MCP controls](../mcp.md) have
their own restrictions.

New SQLite profiles start guarded. Test, health and guarded connections use
`mode=ro` on the main file; opening an existing writable file uses `mode=rw`.
Only the explicit **Create** action creates a missing file in the connection
flow. Checking SQLite reads the schema; checking libSQL makes a real request.
In a WAL trial the main SHA-256 stayed unchanged and SQLite created `-shm`
and `-wal` files. `immutable=1` would be a poor substitute on a live database:
it asserts that the file cannot change.

| Upgrade case | Rule and reason |
| --- | --- |
| PostgreSQL/MySQL `Reports` vs `reports`, edge spaces, or a literal `\|user=` | New history hashes independently quoted target fields. Old folded history may mix users or databases. `Alt+Y` → `End` → **Browse earlier history** explicitly opens it; it is excluded from recent palette items. Ordinary lowercase pins and widths keep their old keys. |
| Existing server checkpoint | Keep the v1 lock to exclude competing captures across versions. Match the exact database label and persist an additional exact target for new checkpoints in `profiler_targets`. Legacy data cannot independently establish exact username case. Never infer that from a display label. Advisory activity also checks the original anchor ID. |
| Saved relative SQLite path | Review and save the absolute target. Select the old checkpoint in `Alt+W`, then `F`, `D` or `S` as appropriate. **Link file** defaults to Cancel. Verify the journal's table definition and owner receipt, or a surviving owned trigger if the table is gone. Recheck and bind under the catalog lock. Snapshots lack a receipt and require the original working directory. [Recovery instructions](../change-profiler.md). |
| Concurrent settings or profile writers | Re-read under an interprocess lock. Compare profile edits to the original ID and values. Merge changed settings, pins and widths without overwriting unrelated edits. Recovery copies for overridden directories are scoped by config path. Preserve evidence of a corrupt primary before repair. |

A filename match alone could let cleanup discard the only record of a journal
on another file. If no owned object survives, linking refuses and retains
the recovery record. A byte copy can contain the same receipt: select the
original. Linking does not backfill advisory activity. Physical journal
objects, including orphaned triggers, block a second capture through an alias.

## Terminal measurements

Linux x86-64, Intel Core Ultra 7 270K Plus, VTE 0.84.0, DejaVu Sans Mono 10,
isolated X display, 100 rows per page. `v0.13.0` is the release. `7ee2103`
is the [audited intermediate build](whole-app-audit.md), including the bounded
Unicode cache. Both used Go 1.27.4. The workbench (`4d35e4b`) used Go 1.27.5.
LazySQL used its checksum-verified Linux x86-64 release with its usual
panels, read-only connection, update check and telemetry disabled.

| Client | 80×24 visible rows | 80×24 ms | 120×34 visible rows | 120×34 ms |
| --- | ---: | ---: | ---: | ---: |
| dbterm v0.13.0 | 4 | 33.243 | 11 | 67.805 |
| dbterm `7ee2103` | 4 | 16.524 | 11 | 33.458 |
| dbterm workbench | **12** | 16.936 | **24** | 16.843 |
| LazySQL v0.7.0 | 4 | 16.808 | 9 | 32.866 |

The [VTE script](../../scripts/compare-terminal-paging.py) sends next-page
input on `orders` for pages 2–20. It waits for the page or range, **every
expected visible ID**, and the new dbterm cursor position. A caption alone
can appear before the rows. Discard page 2 and take the median of 18 samples.
Both clients used the same mode-0400 fixture; its SHA-256 was unchanged.
This measures the terminal's text buffer, not physical display latency.
VTE updates often cluster around 16.7 ms. Treat the 80-column peer times
as tied. LazySQL also displays a value pane and a count; this compares the
default browsing experience, not identical rendering work or SQL.

An earlier independent pass without LazySQL gave 33.210/67.113 ms for Tamor,
16.482/33.311 ms for the audit and 16.652/16.779 ms for the workbench.
For that pass we also removed VTE and drained a direct pseudoterminal:

| Median per page, 80×24 / 120×34 | Input → last output (ms) | Bytes emitted | Sampled process RSS (KiB) |
| --- | ---: | ---: | ---: |
| Tamor | 27.921 / 57.072 | 14,811 / 29,512 | 29,004 / 30,024 |
| Audit | 7.258 / 26.995 | 14,818 / 29,185 | 29,338 / 31,522 |
| Workbench | 3.178 / 5.469 | 24,044 / 46,965 | 28,770 / 30,100 |

For PTY timing, timestamp the key write and each subsequent read. Stop after
100 ms of quiet, excluding the quiet period. Sample `/proc/<pid>/status` after
the page. Check the page captions separately. The denser grid emits more
bytes; on a slow remote link that cost matters. `BenchmarkWorkspaceDraw`,
which runs the whole UI on a simulated screen with no SQL, took 0.807 and
1.515 ms respectively. These three measurements answer different questions.

The stripped Linux amd64 package build was 24,088,700 bytes (22.97 MiB).
Quick Start with a fresh home, config, state and log directory at 120×34
used 19,692, 20,584, 20,780, 20,248 and 19,768 KiB RSS, sampled after the
first screen went quiet for 250 ms. Median: **19.8 MiB**. This replaces
older README estimates; it is neither peak memory nor a hard limit.

## DBX comparisons

Native DBX CLI and MCP **0.4.148**, same host and SQLite fixture. Both
clients returned 100 rows for each query. `orders_preview` renders the
binary field as hex, so JSON shape differences need no lossy BLOB conversion.

```sql
SELECT * FROM orders_preview ORDER BY id LIMIT 100;
SELECT * FROM orders_preview ORDER BY id LIMIT 100 OFFSET 900000;
SELECT * FROM orders_preview WHERE group_id=33 ORDER BY id LIMIT 100;
```

| Median ms | dbterm persistent MCP | DBX persistent MCP | dbterm fresh MCP | DBX fresh CLI |
| --- | ---: | ---: | ---: | ---: |
| First page | 2.216 | 6.669 | 14.510 | 11.748 |
| Offset 900,000 | 59.837 | 60.181 | 75.343 | 69.107 |
| Indexed filter | 2.344 | 6.888 | 15.254 | 12.743 |

- **Same protocol:** initialize both native stdio servers once. Time the
  request write through receipt of the response line, before client JSON
  parsing. Compare `query_read_only` and `dbx_query`, one warm-up pair plus
  30 timed pairs per query, alternating first client. Median response bytes
  for dbterm/DBX: 64,810/48,368, 66,646/50,206 and 65,308/48,966.
- **Fresh processes:** one warm-up and 15 timed pairs per query, alternating
  order. Launch `dbx query sqlite … --limit 100 --json` or start dbterm
  `mcp serve`, initialize, run the tool, parse and shut down. DBX CLI was
  faster on all three. These are different interfaces and startup costs.
- **Correctness:** the [comparison script](../../scripts/compare-read-only-mcp.py)
  checks both sets of rows against Python SQLite, in order, on every call.
  All 9,300 persistent and 4,800 fresh-process row pairs including warm-ups
  matched; the main-file hash stayed unchanged.

An earlier persistent run measured 2.099/6.656, 64.261/63.530 and
2.317/6.840 ms (dbterm/DBX). The small difference at a deep offset reversed;
there is no consistent winner there. Neither benchmark times DBX's desktop UI.

## Where the time went

### SQL and grid construction

The [fixture](../../scripts/large-result-fixture.py) contains 1,000,000
orders, Unicode, literal markup, NULLs and binary values; 1,000 rows with
97 columns; and 100 multiline documents. The engine benchmark uses
`orders_preview` and `documents_preview`. It checks row counts and excludes
background counts, sidebar publication and terminal paint. CSV streams 3,907
matches to `io.Discard`. The isolated draw case uses an existing grid.

All three benchmark binaries used Go 1.27.4, `GOMAXPROCS=4` and the same
read-only file. Medians of six warmed batches of 20 operations in ms, rotating
all six permutations of revision order. The performance build preceded the
last checkpoint recovery and wording fixes; the terminal and DBX tables above
use the later binary.

| Operation | Tamor | Audit | Workbench |
| --- | ---: | ---: | ---: |
| First 100 rows | 0.294 | 0.324 | 0.262 |
| Eight consecutive 100-row pages, total | 2.330 | 2.385 | 2.319 |
| Indexed filter | 0.316 | 0.343 | 0.271 |
| Offset 900,000 | 43.446 | 41.879 | 43.812 |
| Wide preview, known columns, 110 rows | 5.395 | 6.347 | 4.692 |
| 100 multiline documents | 22.498 | 24.722 | 1.201 |
| Grid-only draw, 120×36 | 2.100 | 1.659 | 1.538 |
| Filtered CSV | 8.694 | 7.822 | 8.397 |

The wide preview fell from 9,559,402 bytes and 86,859 allocations per
operation at the audit to 6,969,729 and 54,847. Grid-only draw allocated
more bytes (458,256 → 520,410) while drawing more cells. The driver alone
spent 41.469 ms on the workbench deep query. A separate non-interleaved
batch put deep browse at 55.954 ms. Avoid claiming a deep-page speedup.

Filtered CSV varied from 7.186 to 9.633 ms with roughly 1.24 MB and 46,056
allocations on all revisions. In a profile, 67.68% of CPU samples were under
`database/sql.(*Rows).Next`; 88.54% of sampled allocation objects came
from the SQLite driver. Changing CSV semantics for this variance was not
justified. See the [earlier multi-engine results](large-result-performance.md)
for broader driver and export context.

### Interactive hot paths

Five-run medians, one benchmark CPU. The audit and workbench ran equivalent
fixtures; new benchmark cases were also exercised against the old algorithms.
The baseline commit itself does not contain all the new harnesses.

| Operation | Audit | Workbench |
| --- | ---: | ---: |
| Palette: broad keystroke and redraw, 5,000 tables × 20 columns | 38.553 ms | 2.927 ms |
| Same, qualified / miss | 2.050 / 6.426 ms | 1.251 / 3.315 ms |
| Publish a page with 10,000 sidebar entries | 5.949 ms | 0.0246 ms |
| Find first / next sidebar match | 1.321 / 0.486 ms | 0.458 / 0.114 ms |
| Stable local sort, 1,000 large IDs / names / decimals | 1.048 / 2.061 / 0.691 ms | 0.169 / 0.182 / 0.182 ms |
| Preview one multiline document after scan | 131.429 µs | 0.532 µs |
| Preview ~1 MiB CJK / 1 MiB BLOB after scan | 374.903 / 81.811 µs | 0.431 / 0.056 µs |

- **Palette:** rank lightweight references, reject worse hits once the top
  80 fill, then format and highlight winners. Broad input dropped from
  546,836 to 47,185 allocations. Differential checks matched prior ranking
  across 74 searches × 6 limits, including Unicode and punctuation.
- **Catalog:** update indexed sidebar markers instead of rebuilding the list.
  Publishing a page dropped from 150,617 to 319 allocations. Cache folded
  search text. Next-match allocations increased from 232 to 413, but bytes
  fell from about 698 KB to 31 KB.
- **Manual sorting:** compute one key per row; stably sort indices and move
  cells with one column of scratch space. Compare decimal magnitude and
  significant digits instead of rounding via `float64`. A fixed NULL,
  numeric, text order avoids comparison cycles. Preserve duplicate marks and
  profiler styles. Tests include adjacent IDs above 2⁵³, exponents, opposite
  directions and moved columns.
- **Previews:** bound work to the visible prefix where safe. Fall back to
  full grapheme rules for complex boundaries and preserve malformed-byte
  behavior. Share only immutable, owned `Rows.Scan` bytes with the lossless
  string (`unsafe.String`); clone writable parameters. Do not borrow
  `sql.RawBytes`. Avoid tag regexes when no `[` is present. A differential
  run checked 84,696 previews, including 766 Unicode corpus cases. Mixed
  CRLF allocations rose from 28 to 53 despite reduced bytes and time.
  The microbenchmarks exclude fetching and retaining the full value.

### A regression the grid benchmark missed

An intermediate compact build took **63.06 ms** to emit the next 120×34 page
and **67.91 ms** in VTE. Removing emoji, Indic text, or all non-ASCII fixture
values did not solve it. Neither did delaying the loader or changing screen
synchronization. About 86% of a CPU profile led to `tview.TextView.Draw`:
long styled, clickable bars were repeatedly segmented. Caching separate
short action views brought the same trial to **5.93 / 16.86 ms**. Keep the
whole-workspace benchmark alongside grid-only measurements.

Screenshots also caught adjacent text corruption next to `नेपाल`. Direct
VTE advances some Indic clusters differently. Adjust the cell advance there
without changing the grapheme boundaries. Do not assume those widths inside
tmux or screen. Font fallback and complex emoji presentation still depend on
the terminal; raw values stay intact.

## Reliability evidence and open questions

- Tested keyboard onboarding, failed-connection retry, explicit file creation,
  inspection and navigation at 80×24 and 120×34. Mouse checks included
  60×16, 80×18 and live resizes. Wait for the inspector footer, not just its
  title, before clicking **Next row**.
- Exercised PostgreSQL 19 and MySQL 8.4.11 with disposable databases:
  metadata, read-only MCP tools, Unicode backup → inspect → restore, native
  import, cancellation and superseded writes. Checked PostgreSQL default
  changes, `Reports`/`reports` history and names containing edge spaces,
  slash, equals, apostrophe and backslash against the live server.
- Changed a saved profile from another process while its old workspace was
  open. Before the fix `W` could show the old file under a new name. Verified
  rejection of a stale login and retirement of the retargeted pool. Seven
  concurrent settings writers retained unrelated edits.
- Started a relative `source.db` checkpoint in the actual Tamor binary,
  exited, changed a row externally, reviewed the absolute path in the new
  binary, linked and stopped. Verified the one-row diff, application data
  and removal of recorder objects. Also exercised discard and snapshot scan.
  Both independent source reviewers (Claude Fable 5.2 and Gemini Neon)
  identified a stale retry after linking. Reproduced with a schema change:
  after failed Stop, `D` now goes straight to removal confirmation. Tests
  cover wrong files, no surviving proof, orphan triggers, frozen journals,
  competing snapshots, stale links and catalog restart.
- Verified backup from a mode-0400 guarded SQLite source, inspect, and
  explicit clean restore with exact Unicode data and unchanged source hash.
  Go race/vet passed including the nested Unicode module. Go 1.27.5 resolved
  the standard-library findings from `govulncheck`. Built Linux, Darwin and
  Windows for amd64 and arm64 and verified both Debian packages.

Production Go grew from 68,966 lines in Tamor to 69,076 at audit and 70,575
here; test Go from 33,430 to 33,985 to 36,450. These are physical lines
including the nested module. Shared connection, recovery and action paths
were preferable to a file split solely to lower line counts.

**Still open:** a display budget is not a hard ceiling on retained raw
bytes. A single large value can dominate memory. Seek pagination would need
a stable unique order and correct NULL, direction, filter and Back semantics
before replacing arbitrary offsets. Literal dots in PostgreSQL schema names,
parenthesized queries and `RETURNING` routing, and opt-in spreadsheet formula
protection need separate coverage. The local runs do not establish hosted
D1/Turso behavior, MariaDB journal behavior, terminal screen-reader support,
installed MSIX behavior or release signing. See the [audit](whole-app-audit.md)
for the broader validation limits.

## Reproduction

Use a fresh output directory and a disposable database. From the repository
root, with Python 3.11+ and Go:

```sh
out="$PWD/.artifacts/workbench-refinement/$(date +%F)"
mkdir -p "$out"
fixture="$out/fixture.db"
python3 - "$fixture" <<'PY'
import pathlib, sqlite3, subprocess, sys
path = pathlib.Path(sys.argv[1])
path.touch(mode=0o600, exist_ok=False)
sql = subprocess.check_output(["python3", "scripts/large-result-fixture.py", "sqlite"], text=True)
with sqlite3.connect(path) as db:
    db.executescript(sql)
path.chmod(0o400)
PY
make build BINARY_NAME="$out/workbench"
export DBTERM_PERF_ENGINE=sqlite DBTERM_PERF_DSN="file:$fixture?mode=ro"
pattern='^BenchmarkLargeResults$/./^(first|deep|next_8|filter_index|wide_known|documents|filtered)$'
GOMAXPROCS=4 go test ./internal/ui -run '^$' -bench "$pattern" -benchtime=20x -benchmem -count=6
```

The test file here was 302,800,896 bytes, SHA-256
`b3aa5b2152c8a05a028eb8c67a56c12b6cfb71ef48dd20b0abc2ecf99514a6ef`.
Different SQLite versions can produce different files. Compare hashes before
and after the same run. For an interleaved comparison, build each revision
(`A` = `v0.13.0`, `B` = `7ee2103`, `C` = `4d35e4b` or the new candidate)
in its own checkout with `GOTOOLCHAIN=go1.27.4 go test -c -o "$out/NAME.test" ./internal/ui`.
Run each once per round in `ABC ACB BAC BCA CAB CBA` order. Replace `NAME`
with the revision label. The remaining commands run the focused benchmarks
from the workbench checkout.

```sh
GOMAXPROCS=4 "$out/NAME.test" -test.run '^$' -test.bench "$pattern" -test.benchtime=20x -test.benchmem
go test ./internal/ui -run '^$' -bench '^BenchmarkWorkspace(Catalog|Draw)$' -cpu=1 -count=5 -benchtime=300ms -benchmem
go test ./internal/ui -run '^$' -bench '^BenchmarkLocalResultSort$' -cpu=1 -count=5 -benchtime=500ms -benchmem
go test ./internal/ui -run '^$' -bench '^BenchmarkCommandPalette.*LargeSchema$' -cpu=1 -count=5 -benchtime=1s -benchmem
go test ./internal/ui -run '^$' -bench '^BenchmarkResultCellDocumentPreview$' -cpu=1 -count=5 -benchtime=200ms -benchmem
```

For terminal runs use PyGObject, GTK 3, VTE 2.91 with `get_text_format`,
DejaVu Sans Mono and an X display. Pass one or more dbterm binaries; the
LazySQL argument is optional. The harness checks the known panel geometry,
so an intentional layout change needs a new visual check and row counts.

```sh
GDK_BACKEND=x11 xvfb-run -a python3 scripts/compare-terminal-paging.py \
  "$fixture" "$out/workbench" --lazysql /path/to/lazysql
```

For DBX, use a **separate test data directory** with just a saved SQLite
connection named `sqlite` pointing at the absolute fixture path. Use that
directory as `DBX_DATA_DIR` for the test profile, and check the name, engine
and path with `connections list` before timing. Use the native executables
from `@dbx-app/mcp-linux-x64-gnu@0.4.148` and
`@dbx-app/cli-linux-x64-gnu@0.4.148`, without an npm launcher. The script
creates a temporary guarded dbterm profile, sets `DBX_MCP_ALLOW_WRITES=0`
and scopes DBX MCP to `sqlite`. Omit `--dbx-cli` for only the matched protocol.

```sh
DBX_DATA_DIR="$out/dbx-data" /path/to/dbx connections list --json
python3 scripts/compare-read-only-mcp.py "$fixture" "$out/workbench" \
  /path/to/dbx-mcp "$out/dbx-data" --dbx-cli /path/to/dbx 2>"$out/mcp.log"
```

For regression checks, run `make test-race`, `govulncheck ./...`, and
`make deb VERSION=0.0.0-ci COMMIT=workbench-qa` on Linux. From `site/`, run
`bun ci` and `bun run verify`. These checks do not publish a release.
