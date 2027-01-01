# dbterm complete user guide

## Start here

dbterm is a keyboard-first terminal database explorer and SQL client for PostgreSQL, MySQL/MariaDB, SQLite, Turso/LibSQL, and Cloudflare D1. It combines server discovery, relationship navigation, SQL, checkpoints, local service controls, import/export, and verified backups in one binary.

This manual covers v0.17.0 Gandaki. The DuckDB preview requires a separate Linux build. The [visual guide](https://dbterm.shreyam1008.com.np/features/#quick-tour) shows real sessions. The Results grid is read-only; the separate SQL editor and maintenance tools can write to writable targets.

The normal first session is:

1. Install dbterm and run `dbterm`.
2. Press `N` on the Dashboard.
3. Choose a database type, enter the connection details, and select **Save & Connect**.
4. For PostgreSQL or MySQL, leave **Default Database** empty if you want dbterm to show every database visible to that server login.
5. Select a table, use `Alt+Q` to focus Query, and press `Ctrl+Space` for local suggestions and safe selected-table templates.
6. Press `Alt+H` at any time for the offline Guide & SQL Reference.

dbterm is local software. It connects directly from your computer to your databases; it does not send connection data through a hosted dbterm control plane.

### Database capability matrix

| Database | Query and schema | Backup | Restore | Local service controls |
| --- | --- | --- | --- | --- |
| PostgreSQL | Yes | Custom `pg_dump` archive | Yes, content-detected | Yes |
| MySQL / MariaDB | Yes | Single-database SQL dump | Yes, content-detected | Yes |
| SQLite | Yes | Consistent built-in snapshot | Snapshot or streamed SQL | No service required |
| Turso / LibSQL | Yes | Transaction-backed logical SQL | Recognized SQL → local SQLite | No |
| Cloudflare D1 | Yes | Cloudflare native SQL export | Recognized SQL → local SQLite | No |
| DuckDB (Preview, optional build) | Standalone files, read-only | Locked native image | No automated restore | No |

## Install, verify, update, and uninstall

Release binaries are available for Linux, macOS, and Windows on amd64 and arm64. The direct installers download the matching release artifact and verify it against the published checksums.

### Linux and macOS installer

```bash
curl -fsSL https://raw.githubusercontent.com/shreyam1008/dbterm/main/install.sh | bash
```

### Windows PowerShell installer

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/shreyam1008/dbterm/main/install.ps1 | iex"
```

### Go toolchain

```bash
git clone --depth 1 https://github.com/shreyam1008/dbterm.git
cd dbterm
go install ./cmd/dbterm
```

Build from a checkout so Go can use the local Unicode layout module. `go.mod`
pins Go 1.27.5 for release builds. You don't need Go to run a downloaded binary.

### Homebrew tap

```bash
brew tap shreyam1008/tap
brew install shreyam1008/tap/dbterm
```

### Scoop bucket

```powershell
scoop bucket add shreyam1008 https://github.com/shreyam1008/scoop-bucket
scoop install dbterm
```

### WinGet

Check the version offered by the community repository before installing:

```powershell
winget show --id Shreyam1008.dbterm --exact --source winget
winget install --id Shreyam1008.dbterm --exact --source winget
```

The [Microsoft Store](https://apps.microsoft.com/detail/9P0RG2ZJ47M8) has its own review cycle. [Compare package versions](https://dbterm.shreyam1008.com.np/#package-versions) if a command or shortcut is missing. In PowerShell, `Get-Command dbterm -All` shows which copies are on your path. Use the channel that installed your copy to update it.

### Signed APT

Follow the [APT setup instructions](https://github.com/shreyam1008/dbterm/blob/main/docs/apt-signing.md), then run `sudo apt install dbterm` on Debian or Ubuntu.

Package-manager versions can lag behind GitHub Releases. Check the installed build and resolved paths:

```bash
dbterm --version
dbterm --info
```

For a direct installation, update to the newest release or a specific version:

```bash
dbterm --update
dbterm --update 0.11.2
```

The Dashboard `U` action opens the same Version & Update workflow. Updates verify the release checksum and replace only the executable. Saved connections, settings, query history, backup plans and history, completed artifacts, and Change Profiler anchors remain in the invoking user's profile. If a system-owned binary needs elevation, `sudo dbterm --update` preserves the invoking user's data rather than switching to a root profile.

Uninstall options:

```bash
dbterm --uninstall
dbterm --uninstall --yes
dbterm --uninstall --purge
```

Normal uninstall removes the binary. `--purge` also removes dbterm-owned config, state, and logs, but never removes backup artifacts written to a destination you chose. Purge refuses to remove a discovered private age identity or backup-like file from dbterm's directories; move the recovery key somewhere safe or delete it explicitly before retrying. If a package manager owns the binary, uninstall through that package manager.

## Create and manage connections

Press `N` on the Dashboard to open the connection form. Every connection has a display name and a database type. **Read-Only Guard** checks the first SQL token in Query and blocks obvious writes such as `INSERT`, `UPDATE`, `DELETE`, and `CREATE`. SQLite's **Open file read-only** also opens the main file in SQLite's own read-only mode.

The first-token check is not a database security boundary. It allows `WITH`, `EXPLAIN` and `PRAGMA` even though a data-changing CTE, `EXPLAIN ANALYZE` of a write, or a writable pragma can have side effects. For enforced protection, use database credentials or grants that cannot write and the engine's read-only mode where available.

### PostgreSQL

Provide either a PostgreSQL connection string or the structured fields:

- Host and port; the default port is `5432`.
- Database user and password.
- Optional default database.
- PostgreSQL SSL mode when required by the server.

The form can parse URL and key/value PostgreSQL DSNs. Check **SSL Mode** before connecting: a blank mode defaults to `disable`. Leave the database empty to save a server-level login and browse accessible databases.

### MySQL and MariaDB

Provide either a MySQL DSN or the structured fields:

- Host and port; the default port is `3306`.
- Database user and password.
- Optional default database.

Ubuntu's MySQL `root` account often uses socket authentication and may not work over TCP. Create or use a TCP-capable MySQL account; the Linux sudo password is not a database password.

On Windows, **Services** detects MySQL/MariaDB and PostgreSQL through the Windows service manager, including versioned and custom service names. Client tools do not need to be on PATH for service detection. Start and stop use the detected Windows service; if Windows denies access, use **Services** (`services.msc`) with administrator approval. Servers in Docker, WSL or started manually can still be connected through **Services → Connect** by entering their endpoint and database credentials.

### SQLite

Press `O` on the Dashboard, select **Connect a SQLite file** in Quick Start, or press `N` and choose **SQLite**. Name the connection, check the filesystem path and guard settings below, then choose **Save & Connect**. The grid is always a viewer.

New SQLite connections start with **Open file read-only** checked. If you used v0.13.0 or earlier, review the setting on existing profiles before inspecting a file.

- **Inspect an existing file:** leave the box checked. SQLite opens the main database with `mode=ro` on every pooled connection. The engine may still create `-shm` and `-wal` sidecars for a WAL database. A missing file, invalid database or a file requiring recovery can fail the check.
- **Create a practice file:** uncheck the box, enter a new path in an existing directory and choose **Save & Connect**. Check the full path and choose **Create**. The default button is **Cancel**. The profile is saved before connecting; canceling creation leaves the profile available to edit.
- **Allow SQL writes:** edit the profile, uncheck the box and reconnect. Turning a guard off in a saved profile never silently removes it from an open session.

**Test**, Dashboard health checks and **Save Only** do not create the main database. Paths are saved as absolute paths. When opening a legacy relative path, review the resolved location before saving.

If an older version started a checkpoint using a relative path, open the original file and press `Alt+W`. Select the checkpoint, press `F` to finish or `D` to discard a journal, then check both paths before choosing **Link file**. Journals require a writable connection for cleanup. For an old snapshot, launch dbterm from the same directory you used for capture.

### DuckDB (Preview)

Build on Linux amd64 or arm64 with a C/C++ toolchain and `CGO_ENABLED=1 go build -tags duckdb -o dbterm-duck ./cmd/dbterm`. The normal downloads omit the native driver. From Dashboard, add a connection, choose **DuckDB** in the engine list, and select an existing local database file. The read-only setting is mandatory. Use the same build for the backup agent.

Close the writer first. A `.wal` means the file may be incomplete: reopen it in the originating application, checkpoint and close it cleanly. Do not discard the WAL. Use a regular file, not a symlink, with no `?`, `#`, `%` or surrounding whitespace in its absolute path. Schema names containing dots are unsupported. External file access and automatic extension loading are disabled. Queries requiring them will fail. The reader holds a shared lock; disconnect before letting an external writer update the file, then reconnect to compare snapshots. DuckDB profiles are not available through MCP.

The table browser, its CSV exports and checkpoint reads preserve decimal digits, UUIDs, timestamp precision and raw JSON. Nested collections are displayed as JSON, with embedded JSON values represented as strings: `[null]` is a list containing SQL NULL, while `["null"]` contains JSON text `null`. Filters on collections compare the displayed serialization. Sorting and scalar filters use the native columns. Editor SQL goes directly to the driver; for exact JSON spelling or a UUID in your own query, select `CAST(column_name AS VARCHAR)` explicitly. For DuckDB backup comparison the temporary directory must also meet the path requirements above.

### Turso / LibSQL

Provide the database URL, such as `libsql://database-owner.turso.io`, and its auth token.

### Cloudflare D1

Provide the Cloudflare account ID, D1 database ID, and API token. dbterm uses the D1 API for queries and native exports.

### Connection form actions

- **Save & Connect** stores the profile, tests the selected database when appropriate, and opens it. A server-level PostgreSQL/MySQL profile opens the database picker.
- **Save Only** stores the profile without leaving the Dashboard.
- **Find DBs** lists databases visible to the entered PostgreSQL/MySQL login.
- **Test** checks the current fields without saving them.
- **Parse DSN** imports the masked PostgreSQL/MySQL string into editable fields and clears the string on success. **Test**, **Find DBs** and Save do the same if a string is waiting. Later changes to the database, password or port take precedence. Unsupported transports such as Unix sockets and MySQL TLS are rejected. Check the fields before saving.
- `Esc` closes the form. If **Save & Connect** already saved the profile but the connection failed, correct it and use **Update & Connect** to retry.

Connection secrets are stored in a private per-user `connections.json` file so unattended jobs can reuse them. They are not stored in an OS keyring. Protect the OS account and dbterm directories, use narrowly privileged database accounts, and never paste credentials into issue reports.

## Dashboard and database discovery

The Dashboard lists saved logins and their health. Use the arrow keys and `Enter` to choose a Quick Start action or open a profile. You can also double-click a saved login or click a shortcut. **ACTIVE** identifies the workspace open in this process; an online check only shows that the connection responded.

| Key | Dashboard action |
| --- | --- |
| `Enter` | Connect to the highlighted profile or its default database |
| `A` | Browse every database visible through the highlighted PostgreSQL/MySQL server login |
| `N` / `E` / `D` | New, edit, or delete a connection |
| `O` | Connect a SQLite file using the preselected form |
| `R` | Reload saved profiles and run fresh health checks. |
| `Ctrl+B` | Create a scheduled backup plan with the highlighted connection preselected |
| `B` | Open Backup Center |
| `I` | Import SQL into the highlighted PostgreSQL/MySQL connection |
| `G` | Open Settings |
| `H` | Open the offline guide |
| `S` | Open local database services |
| `U` | Open Version & Update |
| `W` or `Esc` | Return to an already-open workspace |
| `Q` | Quit |
| `1`–`9`, `0` | Select one of the first ten saved connections |

Inside the server database picker, `Enter` opens a database temporarily, `D` sets the default, and `N` saves a separate connection, useful when a backup job needs one specific database.

A temporary connection keeps the original login, guard and PostgreSQL SSL mode, even when another profile names that database. Changing the default takes effect on the next connection. The Dashboard shows **Open:** if your running workspace is on a different database; `W` resumes it.

Dashboard health checks can run automatically or only when `R` is pressed. Change this in Settings if startup checks are slow. Press `R` after editing profiles elsewhere. Reloading or saving profiles can close a workspace whose saved target or transport changed, whose profile was deleted or whose SQLite file must be reopened read-only. Review the target before reconnecting.

## Browse a database

1. Press `O` on the Dashboard for SQLite or `N` to choose a server or cloud connection. For inspection, use read-only file permissions or database-enforced read-only credentials. Leave SQLite's **Open file read-only** checked.
2. Press `Ctrl+P` and search for a table, view, or a qualified column such as `orders.total`. Open the match to start in Results. You can also press `Alt+T` and type in the Tables sidebar; `→` expands a table's columns and `Alt+M` shows its schema details.
3. In Results, press `Enter` to inspect a row and `Esc` to return to the grid. Press `/` on a cell or header to filter. Use `PgDn` and `PgUp` to page. Press `F` on a related value to explore declared foreign keys, then Backspace to return.
4. For a read-only SQL starting point, press `Alt+Q` and `Ctrl+Space` to see templates for the selected table. Press `Ctrl+P` from any panel for shortcuts in context, or `Alt+H` for the offline guide.

Tables, views, and their data are browsable. Schema details include columns, types, keys and indexes where the engine exposes them. Supported function, procedure, and trigger definitions open as separate read-only views.

## Navigate the workspace and command palette

The workspace contains Tables, Query and Results. The grid is read-only, including on writable connections. The panels stack on narrow screens. The focused panel has a double border. The bottom bar changes with focus; click a visible shortcut or press its key.

- `Alt+T`, `Alt+Q`, and `Alt+R` focus Tables, Query, and Results.
- `Tab` and `Shift+Tab` cycle the three panels.
- `Alt+F` toggles fullscreen Results.
- `Alt+D` returns to the Dashboard.
- `Esc` closes a completion or active filter first, then moves out of Query or returns to the Dashboard.
- `Ctrl+C` cancels an active query, import, export, or cancellable loader before it quits the app.

`Ctrl+P` opens the command palette. With an empty search it starts with actions for the Dashboard or the focused workspace panel. Type to search actions, tables, collapsed columns, views, functions, procedures, triggers, recent successful SQL, and backup jobs. Use Up/Down to navigate, `Enter` to open, and `Esc` to close. Palette searches use the local catalog as it loads in the background. Use `PgUp` / `PgDn` to page or click a match. Narrow the search if the top 80 don't include your match.

## Browse tables, columns, and database objects

The Tables panel is a searchable schema tree rather than a flat table list.

- Type to search tables, views, and other database objects without mixing in columns. Up/Down cycles through matches; the counter shows your position.
- On wide terminal layouts, drag the Tables panel's right border to resize the sidebar.
- Right expands a table and then enters its children. Left returns to the parent and then collapses it.
- Clicking `▸` or `▾` expands or collapses without opening rows.
- `Enter` opens a table or view and focuses Results; on a child column it opens the table and selects that Results header. `Alt+R` focuses Results. `Alt+T` returns to Tables.
- `Space` pins or unpins a table at the top for the current database connection.
- `Shift+C` or right-click copies the complete table or column name.
- Backspace edits the active search; `Esc` clears it, then returns to the Dashboard on a second press.
- `Alt+M` opens the selected table's columns, primary keys, foreign keys, and indexes.

Expanded columns show `PK`, `FK`, `NN`, and data-type metadata. Names appear first; additional metadata loads asynchronously so large schemas remain responsive. Only one branch stays expanded at a time.

Views can be opened as row data. Functions, procedures, triggers, and extensions open read-only definition/details pages when the engine exposes them.

## Run a read-only query from the shell

Use an existing SQLite file or an explicit saved connection ID. Omit the SQL argument to read one statement from standard input. Put flags before the SQL. If the SQL starts with a dash (for example, a `--` comment), put `--` before the quoted argument or use stdin.

```sh
dbterm query --sqlite shop.db 'SELECT 42 AS id, NULL AS note'
# {"columns":["id","note"],"rows":[{"id":42,"note":null}],"row_count":1,"truncated":false}
dbterm connections list
dbterm query --connection PROFILE_ID --limit 20 --timeout 5s < report.sql
```

`connections list` prints the ID, display name, engine and read-only setting for each local profile. `query` never selects a profile implicitly. SQLite opens with `mode=ro`; supply a filesystem path to `--sqlite`, not a URI. Use read-only credentials on servers. PostgreSQL and MySQL/MariaDB use read-only transactions. Turso and D1 also require a profile marked read-only because they cannot enforce such a transaction here. Use `--sqlite` for local libSQL files. The optional DuckDB reader is available in the terminal and backup workflows.

The same conservative read policy as `F6` rejects writes and multiple statements. Try `SELECT`, `WITH … SELECT`, `VALUES`, `EXPLAIN SELECT` or a metadata read such as `PRAGMA table_info(orders)`. Invoked functions can have side effects beyond what syntax checks can detect.

- **Defaults:** 100 rows and an 8-second database deadline. `--limit` accepts 1–200, `--timeout` a positive Go duration up to `30s`. One extra row detects truncation. Set `LIMIT` in SQL as well: the preview limit does not rewrite SQL, bound the engine's work or prevent a driver from buffering the response. Some drivers drain rows on close. A deadline error at that point discards the preview. Cancellation can return before a remote query stops.
- **Limits:** 32 KiB of UTF-8 SQL, 128 columns, 64 KiB per alias or cell and 2 MiB of encoded JSON. A size or encoding error exits nonzero without emitting a partial document. Row truncation is explicit. Check `truncated` even if you requested exactly 100 rows.
- **Fields:** `columns` records selection order. Duplicate labels get free suffixes: `a, a, a_2` becomes `a, a_3, a_2`. SQL NULL is `null`, empty text is `""`, binary is `{"base64":"…"}` and invalid UTF-8 text received from the driver is `{"text_base64":"…"}`.
- **Numbers and dates:** native integers outside ±9,007,199,254,740,991 use `{"integer":"…"}`. Decimal values returned as text stay strings. Nonfinite floats are rejected. Driver-parsed dates and times use `{"time":"…"}` in RFC 3339 form. For the original SQLite timestamp text, use `SELECT +placed AS placed FROM orders`. For remote JSON transports, select large IDs as `CAST(id AS TEXT)` and binary or malformed text as `hex(value)` before transport. D1 numbers outside the safe integer range are rejected; arbitrary SQL cannot recover precision or bytes lost by a driver.

## Write SQL, use autocomplete, and query history

In Query, `Enter` executes the entire draft and `Shift+Enter` or `Alt+Enter` inserts a newline. `Ctrl+L` selects all the SQL so you can replace it. Queries have a 30-second execution timeout. Press `Esc` or `Ctrl+C` to request cancellation; dbterm keeps the interface responsive while the driver finishes the safe cancellation path.

`Ctrl+Space` opens local SQL suggestions. Up/Down or `Ctrl+P`/`Ctrl+N` changes the selection; `Tab` or `Enter` inserts it; `Esc` dismisses suggestions. Completions include:

- SQL keywords, clauses, functions, and routines.
- Live tables, views, columns, schemas, and databases from the local catalog.
- Alias-aware columns and relation-context ranking.
- Typo-tolerant table and keyword recovery.
- Ready read-only templates for the selected table: preview, row count, named-column, newest-row, and useful grouped summaries when matching columns exist.
- Safe next clauses after a complete table name, including limits, recent-first ordering, and non-NULL filters.

Metadata is refreshed away from the typing path, so opening or accepting a suggestion never performs a network or database query.

### Multiple drafts, read queries and favorites

Switching databases keeps separate SQL drafts in memory for each connection and database. Reconnect in the same session to resume typing. Closing dbterm discards drafts.

- `F2` opens another draft (up to eight per target). Use `F3` / `Shift+F3` or click a tab to switch. `F4` closes the current tab after confirmation for a nonempty draft. Each tab owns its cursor, undo and selection. Results is a shared, bounded grid labeled with the originating tab.
- Highlight a single read statement with Shift+arrows or a mouse drag and press `F6`. An empty selection never falls back to the rest of the draft. `Enter` still runs **all** of it.
- `F7` explains the selection or one complete read draft. SQLite-family queries use `EXPLAIN QUERY PLAN`; other engines use `EXPLAIN`. It does not request `ANALYZE`. Try `SELECT * FROM orders WHERE customer_id = 201;` and inspect the chosen index.
- `F8` saves the **whole** draft to local `favorites.json` or removes the same text. Favorites are plaintext like history, including literals and comments. Up to 50 per target, 64 KiB each. Recall with `Alt+Y` or `Ctrl+P`. Loading never runs the SQL: it reuses an exact match, fills an empty current tab or opens a new one. At the limit, close a tab first.

F6 and F7 enforce the conservative single-statement policy shared with MCP (1 MiB in the editor). Use `SELECT`, `WITH … SELECT` or `VALUES`. Some otherwise valid queries are rejected. PostgreSQL uses a prepared query inside a read-only transaction. MySQL/MariaDB use read-only transactions. SQLite uses a read-only file or temporarily sets `query_only` on a pinned connection. Turso and D1 require the guard and actual read-only credentials. A SQL parser cannot guarantee that an invoked function has no side effects.

### Query history and execution

Successful queries are stored per connection. `Alt+Y` opens newest-first history; `Enter` loads one into Query and `Esc` or Backspace closes the list. Failed and canceled statements are not presented as successful history.

PostgreSQL and MySQL history distinguishes database and user names exactly. Older versions grouped names such as `Reports` and `reports`. If you have older entries, use `Alt+Y` → `End` → **Browse earlier history** to review them before loading a query. They stay out of the recent SQL palette. Mixed-case or space-padded names may need their pins and column widths set again.

The full query editor can execute writes. A saved profile's **Read-Only Guard** blocks only obvious write-leading tokens; `WITH`, `EXPLAIN`, and `PRAGMA` are bypass classes and may still change data. Review destructive SQL carefully and use database-enforced read-only credentials or grants whenever writes must be impossible.

## Work with result rows and columns

Table browsing uses bounded server-side pages. The fixed header stays visible while scrolling. Row position, column position, name and type appear along the grid border when space permits. **More available** on a SQL result means the grid contains only the first rows. Change the preview size and run the SQL again; changing the limit alone never re-executes a statement.

### Navigate, find, and inspect

- Arrow keys move through cells.
- From the first data row, press Up to enter the selectable header row. Type a column name to jump, Left/Right to move, and Down or `Enter` to return to that column's data.
- `Shift+C` on a header copies the complete column name.
- `C` on data copies the complete cell value even when its display preview is shortened.
- Press `Enter` to open **Row Inspector**. Use `↑` and `↓` to choose a column, `Tab` to focus the scrollable value, and `[` / `]` to read a long value in byte ranges. The inspector distinguishes SQL NULL and empty text and displays BLOBs as hex. `C` copies the complete underlying value; `Shift+C` copies the column name. `Esc` returns to the grid.
- Double-click a data cell to inspect it. `P` / `N` steps through loaded rows without changing fields. `F` switches between raw and indented JSON for valid text objects or arrays up to 16 KiB and 32 levels deep. `C` copies the original even in formatted view. In the grid, right-click copies a value or header name.
- `Space` toggles the current row selection. `Alt+A` selects every displayed row and `Alt+C` clears the selection.
- `Ctrl+F` finds literal text in full loaded values, ignoring case. `n` / `N` repeat forward / backward with wraparound. Empty the search to clear it. `Esc` cancels a large search. To find rows outside the page, use a database filter.
- Mark one row, move to another and press `D`, or mark exactly two. Compare values in column order, including duplicate labels, then use `Enter` on a value to read or copy it. `[` / `]` page through long cells. A live BLOB appears in hex, 128 bytes at a time; `C` copies the original value.
- `Y` previews the marked rows, or the current row, as JSON, CSV or Markdown. Use arrows then `Enter` to copy up to 1 MiB. JSON follows grid column order, uses strings for numbers and `null` for SQL NULL, and adds numbered suffixes to duplicate keys. CSV and Markdown print `NULL`; binary, NUL-containing and invalid UTF-8 values become hex. Use `Alt+E` for larger CSV exports.

### Filter

Press `/` to build typed predicates. Supported operators are `=`, `!=`, `>`, `>=`, `<`, `<=`, contains, starts-with, `IS NULL`, and `IS NOT NULL`. **Add AND** composes predicates; Apply updates the query; Remove Last and Clear All back out safely. Tab and Shift+Tab move between form fields.

For a deep page sorted by a unique, indexed `id`, use the last ID you actually saw. Filter `id > 900000` and sort ascending, or use `SELECT * FROM orders WHERE id > 900000 ORDER BY id LIMIT 100`. This lets the database seek past earlier rows. Use `<` for descending order. A nonunique sort needs a tie-breaker to avoid skipping rows.

Press `V` to apply or update equality for the selected column from the clipboard or the last cell copied inside dbterm. A real SQL `NULL` becomes `IS NULL`; the text `"NULL"` remains text. Table filters are remembered for the active connection and table during the session. The first `Esc` clears filters and resets to the first page; the next returns to the Dashboard.

### Follow relationships and values

Press `F` on a key cell to see declared outgoing parent and incoming child relationships. Composite-key relationships use every declared component. Open a related row and repeat to build a chain; Backspace returns one hop at a time.

Inside Related Data, `V` searches exact values across same-named columns in other tables and opens a match as a typed filter. This is an explicit value search, not proof of a foreign-key relationship.

### Sort, page, and size

- Press `S` on a data row or double-click a header to toggle sorting. Table results use server-side order; ad-hoc query results sort only the loaded rows.
- `PgDn` or `]` loads the next page; `PgUp` or `[` loads the previous page. Home jumps to the first page. End counts rows matching the current filters and jumps to the last page; press Esc to cancel. The exact total appears on the last page.
- Columns fit each page automatically until you override them. `A` saves the current fit.
- `+` and `-` resize the selected column.
- `Ctrl++` and `Ctrl+-`, or the terminal-safe `>` and `<`, resize all columns.
- `0` or `Ctrl+0` clears the current table's remembered widths, restoring automatic sizing.
- `Alt++` and `Alt+-` step through 50, 100, 250, 500, 1,000, and safe-maximum preview sizes. `Alt+0` toggles 100 rows and safe maximum.
- `F5` refreshes the current table. `Ctrl+F5` refreshes schema objects and current data.

The default preview is 100 rows. Rendering is bounded to 1,000 rows, 12,000 cells, and approximately 2 MiB of estimated display data; safe maximum chooses the largest size that stays inside those ceilings. Column widths are persisted per connection/table/column. Table pins persist per database connection. Result row and header positions are remembered per table in the current connection.

**Cloudflare D1.** If Cloudflare rejects a generated table page for exceeding its [50 MB response limit](https://developers.cloudflare.com/changelog/post/2026-10-30-query-result-size-limit/), dbterm retries with 10 rows, then one row if needed. Paging continues at the smaller size. Change the preview setting to try a larger page again. Queries you enter in the SQL editor are never retried this way.

## Import SQL and export CSV

`Alt+I` imports a trusted PostgreSQL or MySQL SQL dump into the active connection. Dashboard `I` performs the same operation for the highlighted saved connection. Import streams client output, supports stop-on-error behavior, has a 30-minute operation timeout, and can be canceled with `Esc` or `Ctrl+C`. SQLite, Turso, and D1 do not use this SQL-import screen.

dbterm blocks imports on profiles marked read-only. In v0.13.0 the editor guard did not protect the import path.

`Alt+E` exports one of three scopes:

- Explicitly selected displayed rows.
- The current displayed page.
- Every table row matching the active filters and sort.

All-matching export writes CSV without loading rows into the TUI. The Turso and D1 HTTP drivers may still buffer the database response. Publication is atomic; cancellation or failure does not leave a completed-looking partial CSV.

For an oversized D1 export, narrow the filter or export the current page. All-matching export uses one query so concurrent changes cannot introduce gaps between separate requests.

## Compare changes with Change Profiler

Press `Alt+W` to open Change Profiler and create a named checkpoint. Choose **Incremental journal** to record committed row changes without copying existing rows, or **Snapshot comparison (full reads)** for the portable baseline workflow. [Try the SQLite walkthrough](https://dbterm.shreyam1008.com.np/first-workflow/#walkthrough) with a disposable file.

Guarded profiles offer snapshot capture only. To compare backups without connecting, press `B` here, enter the earlier and later standalone images, and choose **Compare**. Use two SQLite images, or two DuckDB images in the optional build. A completed comparison is saved locally. `Enter` reopens it; `D` deletes the local report. See the [comparison procedure and limits](https://dbterm.shreyam1008.com.np/backup/#compare-images).

1. Press `N`, name the checkpoint, choose its capture mode, and review the table plan.
2. Use Space to toggle one table or `A` to explicitly include/exclude the whole database.
3. For journal mode, confirm installation of private source tables/triggers. Perform your operation, then press `F` to stop and build the net diff. Snapshot mode captures a baseline and supports `S` to scan repeatedly or `F` to finish.
4. A successful scan opens its report. Press `Esc` for the checkpoint list and `Enter` to reopen a saved report.
5. `E` renames and `D` deletes a checkpoint/report. A retained source journal must be removed successfully on the original connection before its local recovery metadata can be deleted.

**Reading a report.** The top line counts the whole operation. Type `/orders` and press `Enter` to find tables containing “orders”. `F` cycles through available row kinds across matching tables: updates, inserts, deletions and all rows. `A` clears both filters. `S` opens the full schema explanation for a table marked Δ. In the checkpoint list those same `F` and `S` keys finish and scan.

`Tab` switches between tables and rows. In the row grid, use the arrows to cross page boundaries, `[` and `]` to turn pages of 200 changes, or `Home` and `End` to jump to the first and last matching change. Each table and change kind remembers its own selection. On narrow terminals the table list sits above the rows.

`Enter` opens the row at its first changed field. In detail, `N` and `P` jump between changed fields, and `[` and `]` step between rows. SQL NULL, empty text and absent columns have distinct labels. Open a value with `Enter`, page through its contents with `[` and `]`, and press `C` to copy the complete value. `Esc` goes back one level.

Journal mode needs stable keys and source-object permissions. It captures external writers too, excludes rollbacks, and cancels changes that leave a row unchanged at Stop. Storage depends on recorded writes and row-image sizes; keep checkpoints short. PostgreSQL/MySQL require the connection to stay open and block DDL/`TRUNCATE`; PostgreSQL also blocks autovacuum/ANALYZE on tracked tables and may require repeatable-read/serializable writers to retry at Start/Stop. A lost guard prevents a complete report. SQLite recording can continue while dbterm is closed, but schema changes invalidate coverage. `F` retries a failed Stop/cleanup; `D` discards a journal. See the [engine and recovery details](https://dbterm.shreyam1008.com.np/change-profiler.md).

Snapshot mode installs no source objects. Risky, keyless, or very large tables start excluded until explicitly selected. PostgreSQL/MySQL use a consistent repeatable-read snapshot; SQLite/Turso use a transaction; D1 is best-effort. Capture and comparison read all selected rows, with progress estimates and compressed local baselines. Existing anchors retain this behavior. Both modes require the original connection to finish; cancellation preserves the last successful report and any recovery state still needed.

Change Profiler shows observed differences; the writer remains **Unknown** without a database audit trail. Journal mode uses transactional SQL triggers, not native WAL/binlog streaming. Backups remain separate recovery artifacts. Finish/discard checkpoints and complete source cleanup before backing up; dbterm refuses captured recorder objects to prevent orphan triggers after restore. Journal reports and sidebar counts are authoritative; ordinary Results-cell highlighting is disabled for this mode because source/driver value encodings can differ.

## Operate local PostgreSQL and MySQL services

Press `Alt+S` or Dashboard `S` to inspect supported local PostgreSQL/MySQL services. On supported Linux systems the page shows detected status, version, port, PID, and resident memory.

- `1` toggles MySQL and `2` toggles PostgreSQL.
- `C` or `Enter` connects through a saved login or manually entered database credentials.
- Leave Database blank to browse everything visible to that login.
- `R` refreshes service state and `Esc` returns.

Starting/stopping a service may require a system authentication prompt. dbterm distinguishes that OS privilege from the database username/password and gives install guidance when a supported service is absent.

## Back up and restore databases

The same backup engine serves instant TUI backups, durable Backup Center jobs, the CLI, and the background agent. The complete field-by-field operator handbook is available at [the Backup Center documentation](https://dbterm.shreyam1008.com.np/backup.md).

### Required tools and agent PATH

Install only the native tools required by the databases and destinations you use:

- PostgreSQL backup requires `pg_dump`; import, inspection, and restore can require `pg_restore` and `psql`.
- MySQL backup uses `mysqldump`; import and restore use `mysql`. MariaDB dumps and restores prefer `mariadb-dump` and `mariadb` respectively. Install clients matched to your server.
- SQLite snapshot backup and snapshot restore are built in. Restoring a streamed SQLite SQL dump requires `sqlite3`.
- Turso/LibSQL logical export and Cloudflare D1 native export need no database CLI. Replaying recognized SQLite SQL locally requires `sqlite3`.
- New backup-generation jobs require an absolute local or OS-mounted destination. Legacy `rclone://...` records remain visible, but new rclone generation and remote retention fail closed.
- SFTP push/pull is built into dbterm; it requires a dedicated unencrypted private key and a pinned SHA-256 server host-key fingerprint, not an external `scp` command.
- A `rclone://remote/path` copy source requires `rclone` in the backup agent account's `PATH`. rclone push is not supported.

Install the matching packages:

- Ubuntu: `sudo apt install postgresql-client mysql-client sqlite3`
- Debian: `sudo apt install postgresql-client default-mysql-client sqlite3`
- macOS with Homebrew: `brew install libpq mysql-client sqlite`
- Windows: install the PostgreSQL and MySQL command-line clients when those engines are used, and install `sqlite3` from the [official SQLite tools downloads](https://sqlite.org/download.html). Add their executable directories to the PATH of the user or system account that runs the backup agent.

Verify the relevant tools from that same account:

```text
pg_dump --version
pg_restore --version
psql --version
mysqldump --version
mysql --version
sqlite3 --version
```

Homebrew's `libpq` and `mysql-client` formulae may be keg-only, so make their `bin` directories available to the agent rather than relying only on an interactive shell profile. A Windows system task cannot use a per-user mapped-drive letter; use a local path or UNC/mounted path available to that account.

### Instant backup

Press `Alt+B` from Tables, Query, or Results. Choose an absolute local or OS-mounted folder; `F2` opens the native folder chooser and `F3` refreshes destination and private-staging capacity. dbterm creates a full engine-native database recovery point, refuses to overwrite an existing file, cancels safely, and publishes only a finished artifact with an adjacent portable manifest. The default folder is `~/dbterm-backups`.

The portable `.dbterm.json` sidecar is the completion signal for independent copy jobs. It records a stable artifact/run/job identity, producer, UTC creation time, engine and format, exact byte size, SHA-256, verification state, file-set summary, and warnings. It excludes credentials and connection strings. A filename or modification time alone is never proof that a recovery point is complete.

### Durable plans

The selected plan panel shows local recovery evidence, copy health, schedule and policy. `Tab` focuses its scrollable details. `H` opens combined Activity with search and a failure filter; `L` opens agent logs with filtering and follow. Creation forms provide **Browse…** for desktop folder selection and keep paths editable for headless use. `F4` opens one advanced category at a time, including retries and timeout. Database plans default to one attempt; enable additional attempts explicitly. The [backup guide](https://dbterm.shreyam1008.com.np/backup.md) explains retry limits and available controls.

Open Backup Center with `Alt+K` or Dashboard `B`. Press `N` to select a saved database or add one; Dashboard `Ctrl+B` starts with its highlighted connection, and `Ctrl+N` adds another connection from inside the plan form.

A plan configures:

- Manual, interval, daily, or weekly scheduling with timezone, weekdays, catch-up behavior, enabled state, and multiple wall-clock times on one daily or weekly plan.
- Absolute local or OS-mounted destinations.
- Filename tokens: `{job}`, `{connection}`, `{database}`, `{engine}`, `{date}`, `{time}`, `{timestamp}`, and `{run}`.
- Count, maximum-age, and total-size retention ceilings. The newest verified artifact is always preserved.
- Timeout and compression: none, gzip, ZIP, or Zstandard with a chosen level.
- Optional age X25519 public recipient.
- Zero or more required/optional application-folder file sets with include/exclude patterns.
- Email policy: never, failure, success, or both; Gmail STARTTLS defaults or custom SMTP/TLS, recipients, sender, username, and app password.

Backup Center actions include run now, enable/disable schedule, add/edit/remove included folders, apply retention, history, inspect/restore, independent copy policies, desktop/server agent status and controls, age key generation, edit, and delete. Deleting a job keeps its history and files.

Database-only plans retain their engine-native artifact. When file sets are configured, dbterm creates a self-contained bundle with that native database artifact plus relative file trees. Producer roots are not written into the bundle. Symlinks, reparse points, path escapes, and non-regular files are refused; files are rechecked after capture. Live folders are recorded as `best-effort` consistency with change detection, not as an atomic application or filesystem snapshot. A required file set fails the backup if a safe capture cannot be completed. An optional set is omitted atomically and leaves a visible warning in the manifest and run.

These are full database snapshots by default. Copying only artifacts absent at a vault is incremental transfer work, not database-native incremental backup, WAL/binlog retention, or point-in-time recovery.

### Local, push, and pull copies

Backup generation and artifact copying are separate jobs with separate histories, leases, retries, retention, and health. A verified local backup remains successful if its extra copy fails; Backup Center reports the degraded protection state without relabeling the database artifact as corrupt.

Choose one transfer owner for each artifact stream:

| Topology | Agent that initiates it | Implemented endpoints |
| --- | --- | --- |
| Local copy | Producer or vault | Absolute local/OS-mounted source to local destination |
| Push | Producer | Local published source to local or pinned SFTP destination |
| Pull | Vault | Local, pinned SFTP, or `rclone://` source to a local destination |

Push can run after a bound backup succeeds, manually, or on its own schedule. Pull is normally timed so a vault or DMZ-facing collector owns credentials and destination retention. The scanner accepts only complete manifests, discovers every missing artifact, transfers oldest-first into a private partial, verifies exact size, SHA-256, and format, then publishes artifact and manifest without replacement. A matching filename is never used as deduplication proof.

SFTP locations use `sftp://user@host/absolute/path`; `ssh://` is an alias for the same SFTP subsystem. Supply an absolute dedicated unencrypted key with `--identity` and a pre-verified `SHA256:...` host fingerprint with `--host-key`. Password authentication, trust-on-first-use, SCP, and remote shell commands are not used. rclone is read-only in this layer and can be a pull source; rclone push remains disabled because create-only publication cannot be guaranteed uniformly across backends.

New copy jobs are disabled by default. Run `dbterm backup copy test <copy>`, then a supervised `dbterm backup copy run <copy>`, before enabling an automatic trigger. The endpoint test is read-only and reports transport timing or local capacity where supported; only a successful manual run that transfers and verifies a real artifact proves the current transport settings and unlocks timed or after-success enablement. `copy inspect` privately stages the newest completed, unpruned recovery copy (or an exact `--artifact`), rechecks its manifest binding and checksum, inspects content, then removes the temporary stage. In Backup Center, `I` shows every retained recovery point owned by the selected copy job so an older exact artifact can enter the same guarded restore flow.

Copy retention belongs to the destination copy job. Preview it with `dbterm backup copy prune --dry-run <copy>` and apply exactly that plan with `--yes`. It does not prune producer history or unrelated destination files.

The copy add/edit wizard can send failure, success, or both kinds of email through Gmail defaults or custom SMTP/TLS settings. SMTP fields stay hidden while delivery is set to **Never**. Use **Send Test Email** before depending on unattended delivery; testing sends mail only and does not run a backup or copy. Existing app passwords remain masked and are preserved unless deliberately replaced. There is intentionally no CLI password flag.

For a local copy destination, volume checks are an explicit opt-in. `already-mounted` and `os-managed` require a sentinel identity at the configured mount root but never mount it. `managed-linux-block-device` additionally verifies the filesystem UUID/type, mounts only for the owned run, syncs, unmounts, and can request power-off. It never formats or repairs a disk. Linux device behavior and narrow mount/unmount/sync/power privileges are deployment- and hardware-specific; configure and test them outside dbterm before enabling a schedule. `copy test` performs only a read-only identity proof and does not claim to exercise mount, unmount, sync, or power-off.

### Agents, inspection, and restore

Desktop/user mode requires no administrator access and starts at login. Server/system mode is an explicit elevated installation that starts at machine boot and requires existing config/state/log paths plus a chosen runtime user. Start/stop changes runtime; enable/disable changes startup policy independently. The status screen separates registration, startup, manager runtime, process lock, heartbeat, PID, uptime, memory, and current phase. Logs can be refreshed and copied.

Inspection unwraps at most three gzip, Zstandard, single-entry ZIP, or age layers in private OS temporary files, with a 1 GiB decoded limit per layer by default. It recognizes a dbterm bundle, validates its internal manifest and database payload, lists included file sets, identifies the database format from content, checks SHA-256 history when available, and warns about misleading extensions. Increase **Max Decoded GiB** only for a trusted larger artifact and provide enough temporary disk space.

Restore is preview-first and always requires explicit consent. The detected engine must match the saved target. Merge is the default; clean restore is a separate destructive choice and requires the exact database name or normalized SQLite path. Bundle file sets are restored only when each label is explicitly mapped to an absolute target; database-only restore is the default, existing files are preserved unless overwrite is selected, and independent count/byte limits apply. Valid SQL can still perform any server-side action allowed to the selected database account, so restore only trusted files.

**Review a recovery point.** Press `Alt+K` → `I`. Scroll the inspection with the arrow keys or `PgUp`/`PgDn`, then `Tab` to **Restore…** for a supported format. Choose a writable, isolated target. Tab to the target text to scroll a long path. Choose **Review Restore** and read the plan. `Enter` on the explanation never starts a restore. Tab to **Restore now** to approve or press `Esc` to back out. During execution, `Esc` requests cancellation. Check the outcome before retrying: the database can finish before the request or before bundled files are published.

**Turso and D1 recovery.** A dump identified as `sqlite_sql` can be tested in a separate local SQLite file. dbterm recognizes D1's leading `PRAGMA defer_foreign_keys=TRUE;` with a schema or data body. It rejects downloads with literal NUL bytes that `sqlite3` cannot replay. To locate affected source text, use `instr(column, char(0)) > 0`. A D1 export may already have rounded large integers or changed text mixing literal `\n` or `\r` with real line breaks. Compare values with the source even when the checksum and database checks pass. See the [illustrated recovery drill](https://dbterm.shreyam1008.com.np/backup/#tour-recovery).

Generate one age X25519 identity with `dbterm backup keygen`, store it separately from encrypted backups, and place only the public recipient in unattended jobs. Before relying on it, run `dbterm backup keycheck --identity <identity.txt> --recipient <age1...>`; the command proves the pair with a disposable in-memory encrypt/decrypt challenge and does not create or modify a backup.

## Configure Settings and shortcuts

Open Settings with Dashboard `G`, `Alt+,`, or `Alt+G`. Settings owns:

- Dashboard health checks: `auto` or `manual`.
- Agent connection scope: only the active saved profile (default) or all saved profiles.
- **Allow Agent Profile Writes**, disabled by default because profiles can contain credentials.
- Every configurable global key binding.

Settings validates names, modifier requirements, duplicates, and reserved contextual keys before saving. `Ctrl+S` saves the form; Reset Defaults restores the built-in bindings. `Ctrl+Space`, Tab, Esc, Backspace, `F5`, `Ctrl+C`, and result-sizing keys remain context-owned and cannot be reassigned as unsafe global plain-letter shortcuts.

Default configurable actions:

| Default | Action |
| --- | --- |
| `Alt+T` / `Alt+Q` / `Alt+R` | Focus Tables / Query / Results |
| `Alt+D` | Dashboard |
| `Alt+H` | Guide & SQL Reference |
| `Alt+S` | Database services |
| `Alt+F` | Fullscreen Results |
| `Alt+B` / `Alt+K` | Instant backup / Backup Center |
| `Alt+W` | Change Profiler |
| `Alt+E` | CSV export |
| `Alt+Y` | Query history |
| `Alt+,` / `Alt+G` | Settings |
| `Alt+I` | SQL import |
| `Alt+M` | Schema inspection |
| `Alt+A` / `Alt+C` | Select all displayed rows / clear selection |
| `Ctrl+P` | Command palette |

The **Keyboard & workflows** section of the in-app guide renders effective configured shortcuts, not stale defaults.

## Connect trusted AI agents through MCP

`dbterm mcp serve` starts a local Model Context Protocol server over standard input/output. It opens no network port and does not require a hosted dbterm account. The complete agent guide is available at [dbterm for agents](https://dbterm.shreyam1008.com.np/agents/) and as [agent-readable Markdown](https://dbterm.shreyam1008.com.np/agents.md).

Register it with Codex:

```bash
codex mcp add dbterm -- dbterm mcp serve
```

Or configure any MCP client with command `dbterm` and arguments `mcp`, `serve`.

Available tools are `list_connections`, `inspect_database`, `inspect_table`, `query_read_only`, `explain_query`, `follow_record`, and—only after explicit Settings opt-in—`save_connection_profile`. The server also exposes `dbterm://mcp/instructions`.

Runtime options:

```text
--connection active|all|ID
--max-rows N              default 50, range 1–200
--timeout 8s              maximum 30s
--deny-profile-write
```

Database execution is always read-only, one statement at a time, and bounded by query size, time, rows, columns, cell size, and response bytes. Stored passwords/tokens are never returned. Calls are audited to stderr without SQL text or credentials. Profile writes remain behind the Settings gate and secret inputs are write-only. A SELECT-only database account is still recommended because syntax checks cannot prove that every database-specific function is free of side effects.

## Database SQL reference

These examples are starting points, not a substitute for reviewing the target database and account privileges. Replace placeholder table names and add a narrow `WHERE` clause before running writes.

### PostgreSQL

```sql
-- Schema and server
SELECT table_name FROM information_schema.tables WHERE table_schema = 'public';
SELECT column_name, data_type, is_nullable
  FROM information_schema.columns WHERE table_name = 'TABLE';
SELECT indexname, indexdef FROM pg_indexes WHERE tablename = 'TABLE';
SELECT version(), current_database(), current_user;
SELECT pg_size_pretty(pg_database_size(current_database()));

-- Data and performance
SELECT * FROM TABLE LIMIT 100;
SELECT COUNT(*) FROM TABLE;
EXPLAIN ANALYZE SELECT * FROM TABLE WHERE id = 1;
SELECT pg_size_pretty(pg_total_relation_size('TABLE'));
SELECT * FROM pg_stat_activity;
```

### MySQL and MariaDB

```sql
-- Schema and server
SHOW TABLES;
DESCRIBE TABLE_NAME;
SHOW CREATE TABLE TABLE_NAME;
SHOW INDEX FROM TABLE_NAME;
SELECT VERSION(), DATABASE(), USER();
SHOW DATABASES;

-- Data and performance
SELECT * FROM TABLE_NAME LIMIT 100;
SELECT COUNT(*) FROM TABLE_NAME;
EXPLAIN SELECT * FROM TABLE_NAME WHERE id = 1;
SHOW TABLE STATUS;
SHOW PROCESSLIST;
```

### SQLite

```sql
-- Schema and database
SELECT name FROM sqlite_master WHERE type = 'table';
PRAGMA table_info(TABLE_NAME);
SELECT sql FROM sqlite_master WHERE name = 'TABLE_NAME';
SELECT sqlite_version();
PRAGMA database_list;
PRAGMA integrity_check;

-- Data and performance
SELECT * FROM TABLE_NAME LIMIT 100;
SELECT COUNT(*) FROM TABLE_NAME;
EXPLAIN QUERY PLAN SELECT * FROM TABLE_NAME WHERE id = 1;
PRAGMA optimize;
ANALYZE;
```

### Turso / LibSQL

Turso uses SQLite-compatible catalog and query syntax through LibSQL. Start with `sqlite_master`, `PRAGMA table_info(TABLE_NAME)`, `SELECT sqlite_version()`, bounded `SELECT` queries, and `EXPLAIN QUERY PLAN`. Availability of individual pragmas can depend on the remote service.

### Cloudflare D1

D1 also uses SQLite-compatible SQL through the Cloudflare API. Use `sqlite_master`, `PRAGMA table_info(TABLE_NAME)`, bounded `SELECT` queries, and D1-supported pragmas. Account ID, database ID, and token are connection metadata, not SQL values.

## CLI reference

### Top-level commands

| Command | Purpose |
| --- | --- |
| `dbterm` | Launch the TUI |
| `dbterm --help` | Print command and shortcut help |
| `dbterm --version` | Print version and build information |
| `dbterm --info` | Print executable, config, state, and runtime information |
| `sudo dbterm connections recover-sudo` | Merge unique connections saved by older sudo-launched versions |
| `dbterm mcp serve [options]` | Start the local read-only MCP server |
| `dbterm --update [X.Y.Z]` | Install the latest or requested release |
| `dbterm --uninstall [--yes] [--purge]` | Remove the binary and optionally dbterm-owned data |

Common `help`, `version`, `info`, `update`, and `remove` aliases are accepted, but scripts should use the documented forms.

### Backup CLI

`dbterm backup compare` is available from v0.14.0. Use `dbterm backup --help` to check the commands in your installed version.

```text
dbterm backup list|jobs [--json]
dbterm backup create --connection <id|name> --destination <absolute-local-or-mounted-folder>
  [--name LABEL] [--filename TEMPLATE]
  [--compression none|gzip|zip|zstd] [--level N]
  [--age-recipient AGE1...] [--timeout MINUTES]
dbterm backup run <job-id|name>
dbterm backup files list [--json] <job-id|name>
dbterm backup files add --label NAME --root ABSOLUTE_FOLDER
  [--include GLOB]... [--exclude GLOB]... [--optional] [--replace] <job-id|name>
dbterm backup files remove --yes <job-id|name> <label>
dbterm backup copy list [--json]
dbterm backup copy create --name NAME --mode push|pull
  (--source LOCATION | --source-job <job-id|name>) --destination LOCATION
  [--identity ABSOLUTE_KEY_PATH] [--host-key SHA256:FINGERPRINT]
  [--trigger manual|after-success|timed] [--every DURATION]
  [--at HH:MM]... [--timezone IANA_NAME] [--expected-freshness DURATION]
  [--format FORMAT]... [--keep-last N] [--max-age-days N] [--max-total-gib N]
  [--timeout MINUTES] [--attempts N] [--retry-initial DURATION]
  [--retry-max DURATION] [--enable]
  [--volume-mode already-mounted|os-managed|managed-linux-block-device]
  [--volume-mount-point ABSOLUTE_PATH] [--volume-id SENTINEL_VALUE]
  [--volume-sentinel-file NAME] [--volume-uuid UUID]
  [--volume-filesystem TYPE] [--volume-label LABEL]
  [--volume-mount-option OPTION]... [--volume-warmup DURATION]
  [--volume-cooldown DURATION] [--volume-spindown]
dbterm backup copy test|run|enable|disable <copy-id|name>
dbterm backup copy status [--json] [copy-id|name]
dbterm backup copy inspect <copy-id|name> [--artifact ARTIFACT_ID]
  [--identity PATH] [--max-decoded-gib N] [--json]
dbterm backup copy prune [--dry-run|--yes] <copy-id|name>
dbterm backup copy delete --yes <copy-id|name>
dbterm backup prune --yes <job-id|name>
dbterm backup inspect [--identity key.txt] [--max-decoded-gib N] [--json] <file>
dbterm backup compare [--identity key.txt] [--max-decoded-gib N] [--json | --rows] <before-image> <after-image>
dbterm backup restore --connection <id|name> [--identity key.txt]
  [--mode merge|clean] [--stop-on-error=true|false]
  [--single-transaction=true|false] [--max-decoded-gib N]
  [--restore-files LABEL=ABSOLUTE_FOLDER]... [--overwrite-files]
  [--max-file-set-files N] [--max-file-set-gib N]
  [--timeout DURATION] [--confirm-clean EXACT_TARGET] --yes <file>
dbterm backup status [--json]
dbterm backup service <install|uninstall|start|stop|restart|enable|disable|status>
  [--user|--system|--scope user|system]
  [--run-as USER] [--config-dir PATH] [--state-dir PATH] [--log-dir PATH]
dbterm backup service status --all
dbterm backup keygen [--output identity.txt]
dbterm backup keycheck --identity identity.txt --recipient age1...
dbterm backup notify-test <job-id|name>
dbterm backup paths [--json]
dbterm backup logs|log [--lines 1..5000] [--previous]
dbterm backup agent [--poll 30s]
dbterm backup run-due
```

`backup create --timeout` and copy `--timeout` are measured in minutes; restore `--timeout` accepts a Go duration such as `45m` and `0` disables that optional timeout. A copy `LOCATION` is an absolute local path, `sftp://user@host/absolute/path` (`ssh://` is its SFTP alias), or—for a pull source only—`rclone://remote/path`. Use either `--every` or repeated `--at`, never both. Destination-volume flags apply only to local destinations; every volume mode requires `--volume-mount-point` and `--volume-id`, while managed Linux mode also requires `--volume-uuid` and `--volume-filesystem`.

Clean restore requires `--confirm-clean` with the exact target database name or normalized absolute SQLite path. Repeat `--restore-files LABEL=ABSOLUTE_FOLDER` only for bundle trees you intend to publish; without it, restore changes only the database. `--run-as` applies only to system service installation, which also requires explicit config, state, and log directories. `service status --all` is the only action that accepts `--all`. `backup agent` and `backup run-due` are headless/internal execution paths for containers and the native scheduler.

Run `dbterm backup --help` for the exact flags accepted by the installed version.

## Files, profiles, and recovery

Use these commands instead of guessing paths:

```bash
dbterm --info
dbterm backup paths
```

Typical roots are:

| OS | Config | State/logs |
| --- | --- | --- |
| Linux | `${XDG_CONFIG_HOME:-~/.config}/dbterm` | `${XDG_STATE_HOME:-~/.local/state}/dbterm` |
| macOS | `~/Library/Application Support/dbterm` | `~/Library/Logs/dbterm` plus application state |
| Windows | `%AppData%\dbterm` | `%LocalAppData%\dbterm` |

dbterm keeps one stable profile for the signed-in OS user. If `sudo dbterm` is launched accidentally, the interactive app hands control back to the invoking user before reading or writing connections, settings, backup plans, or profiler state. Explicit elevated service, update, uninstall, and sudo-recovery operations retain their requested privilege.

Connections have a private primary file, current recovery mirror, previous generation, and state-directory vault. Settings are mirrored to the recovery vault. Missing or unreadable primary data can be restored automatically while a corrupt original is preserved for diagnosis. With `DBTERM_CONFIG_DIR` or `DBTERM_STATE_DIR` set, the vault is scoped to the resolved configuration path. Use consistent overrides for the TUI and agents. Overridden profiles do not automatically import an old unscoped vault, which could belong to a different profile.

Older releases could save connections under root. When detected, recover them non-destructively:

```bash
sudo dbterm connections recover-sudo
```

The command merges only unique profiles, backs up the existing user file, restores user ownership, and leaves the older root file unchanged.

## Troubleshooting

### dbterm is not found after install

Open a new terminal, inspect the installer's reported directory, and confirm it is on `PATH`. Run the binary by its full path once, then use `dbterm --info`.

### Connection fails

Check host, port, database credentials, SSL mode, firewall/VPN reachability, and whether the service is running. Use the form's **Test** action. For a PostgreSQL/MySQL server login, leave the database empty and use **Find DBs** to separate server access from a wrong database name.

### MySQL root works with sudo but not dbterm

The account probably uses local socket authentication. Use a TCP-capable MySQL account with the required database grants; do not enter the Linux sudo password as the MySQL password.

### A query is stuck or the UI is busy

Press `Esc` or `Ctrl+C`. Query, import, export, refresh, backup, and profiler loaders expose safe cancellation. Wait for the final outcome before assuming the database stopped the operation.

### Results are too large

Use filters, a narrower query, or the default bounded preview. For a complete table export, choose **All matching** in `Alt+E`; it streams filtered rows without rendering them all.

### A table or column seems missing

Press `Ctrl+F5` to refresh schema objects. Clear Tables type-ahead with `Esc`, expand the correct schema branch, or search through `Ctrl+P`.

### A scheduled backup did not run

Open Backup Center → `A`, or run:

```bash
dbterm backup service status --all
dbterm backup status
dbterm backup logs --lines 200
```

Confirm registration, startup policy, manager runtime, heartbeat, job/copy enabled state, next run, destination capacity, and that the native clients or `rclone` required by that policy are in the agent account's `PATH`. SQLite snapshot jobs need no `sqlite3`. For a copy failure, use `dbterm backup copy status <copy>` and rerun its read-only endpoint test.

### Server agent installation fails

Run `dbterm backup paths` as the intended user, create and verify the exact directories, then use the elevated command printed by Backup Center. Server mode never silently falls back to desktop mode. On Windows, a system task cannot rely on a user's mapped drive.

### An encrypted backup is locked

Select the matching age identity during inspection or pass `--identity`. Jobs store the public recipient, not the private key. Verify a suspected pair with `dbterm backup keycheck --identity <identity.txt> --recipient <age1...>`. Without the matching identity the encrypted contents cannot be restored.

### A managed copy volume is refused

Do not bypass the check or write into the bare mount-point directory. Confirm the exact sentinel value, filesystem UUID/type, label when configured, and the narrow privileges assigned to the agent account. Mount and power-off behavior differs by Linux host and disk hardware; test `dbterm backup copy test <copy>` and one manual run before enabling the schedule.

### Restore reports the wrong or ambiguous engine

dbterm trusts file contents, not extensions. Generic SQL that cannot be identified safely is inspectable but blocked from restore. Choose an artifact created by the matching engine and review every warning.

### Update or uninstall reports a permission error

Use the package manager that owns the binary or elevate only the executable replacement/removal. Keep normal app and backup operations in the signed-in user's profile.

### Settings or connections were recovered

Read the startup notice and `dbterm --info`. dbterm preserves the unreadable original when possible and identifies the recovery source. Do not delete recovery generations until the restored profiles have been checked.

## Security, privacy, and deliberate limits

- dbterm has no hosted database proxy, remote MCP endpoint, OAuth service, or autonomous agent service.
- Connection and SMTP secrets remain local but are stored as private plaintext files/catalog fields so the app and unattended agent can use them. Use dedicated, revocable, least-privilege credentials.
- MCP database execution uses a separate read-only policy. In Query, **Read-Only Guard** checks only the first token. `WITH`, `EXPLAIN`, and `PRAGMA` can have side effects. Use database-enforced read-only credentials or grants for servers. Guarded SQLite connections also open the main file read-only.
- SQL import and restore can perform changes allowed by the target database account. Content detection and command guards do not make untrusted SQL safe.
- Change Profiler reports differences, not an authenticated writer identity.
- Direct restore targets are PostgreSQL, MySQL/MariaDB and local SQLite. Turso and D1 exports must be recognized as SQLite SQL to replay locally. There is no hosted write-back.
- The TUI prioritizes bounded previews and keyboard workflows. Use a desktop workbench when you need visual modeling, broad driver ecosystems, or GUI-heavy administration.

Report vulnerabilities privately through the repository's [security advisory flow](https://github.com/shreyam1008/dbterm/security/advisories/new). Remove credentials, SQL data, paths, tokens, and encryption identities from diagnostics.

## Current release and change history

Run `dbterm --version` for the installed build and open Dashboard `U` for its release notes and checksum-verified updater. The repository's [release manifest](https://github.com/shreyam1008/dbterm/blob/main/cmd/dbterm/releases.txt) is the version source used by builds, while [GitHub Releases](https://github.com/shreyam1008/dbterm/releases) provides immutable artifacts, checksums, and historical notes. When an installed version differs from this page, prefer that binary's `--help`, `backup --help`, and offline Guide for exact accepted flags.

## Develop, contribute, and get help

Source, issues, releases, and the MIT license live at [github.com/shreyam1008/dbterm](https://github.com/shreyam1008/dbterm). Read `CONTRIBUTING.md` before opening a pull request.

Run the checkout:

```bash
go run ./cmd/dbterm
```

Build and test:

```bash
make build
make test
```

Verify the website:

```bash
cd site
bun install
bun run verify
```

For architecture and module ownership, read [the project reference](https://github.com/shreyam1008/dbterm/blob/main/docs/project-reference.md). For a bug, include the dbterm version, OS, database type, exact action, expected result, actual result, and a redacted reproduction.
