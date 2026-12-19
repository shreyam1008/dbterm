# Change Profiler checkpoints

A checkpoint answers **“what changed between Start and Stop?”** Open `Alt+W`, press `N`, choose a capture mode, review the tables, then start. Perform your operation and press `F` to stop and inspect the net diff. The saved report contains inserted, updated and deleted rows with exact before/after values. Changes that cancel out disappear; a primary-key move appears as a deletion and insertion. Rolled-back writes are excluded.

## Incremental journal

This mode installs private journal tables and triggers after an explicit confirmation. Start reads only metadata. On each write, the source database keeps the first before-image and latest after-image for each touched key in the same transaction as the change. Stop freezes the journal and streams net changes to the local report before removing the source objects. SQLite uses indexed point lookups to resolve possible replacement conflicts at Stop.

The journal has at most one entry per touched key, and the report writer keeps only the current entry in memory. Writes still pay for trigger execution and complete row images. A bulk operation can create a large journal and report; physical disk use also depends on the engine's transaction logs and storage reclamation. Keep checkpoints short and stop or discard them when finished. Checkpoints created by v0.12.0 still use their original event-stream reader when you finish or clean them up.

| Engine | Capture and continuity | Limits |
| --- | --- | --- |
| SQLite | Transactional row triggers; writer transactions establish Start/Stop boundaries. Schema version and exact source objects are checked. Recording survives closing dbterm. | Requires stable indexed keys. Virtual tables and partial/expression/custom-collation unique indexes are rejected. Schema changes invalidate coverage. Replacement conflicts are handled even with recursive triggers disabled. Tables with application triggers recheck their touched keys at Stop. |
| Turso/libSQL | Uses the SQLite SQL-journal route, subject to server capabilities and permissions. | Hosted Turso was not exercised in this review; Start must succeed with the actual service. |
| PostgreSQL | Transactional row triggers and a gate drain in-flight writers at Start/Stop. A retained connection holds `SHARE UPDATE EXCLUSIVE` locks to prevent capture gaps from schema/trigger changes. | Keep dbterm's connection open. Requires at least two pool connections. Locks block DDL, `TRUNCATE`, and autovacuum/ANALYZE on tracked tables until Stop/discard. Repeatable-read/serializable writers may need transaction retries at boundaries. Requires an immediately enforced unique identity; partitions, inheritance and row-level security are unsupported. |
| MySQL / MariaDB | Transactional row triggers and a gate drain in-flight writers; a retained metadata transaction protects table/trigger definitions. | Keep dbterm's connection open; at least two pool connections are needed. InnoDB only. DDL/`TRUNCATE` wait until Stop/discard. Cascading foreign-key writes are rejected because MySQL does not fire row triggers for them. Tested against MySQL 8.4.11 and, with the development metadata fixes, MariaDB 11.8.6. |
| Cloudflare D1 | Snapshot comparison only. | No supported incremental SQL-journal adapter. |
| DuckDB (Preview) | Snapshot comparison only, optional Linux build. | Disconnect before an external writer updates the file. Reopen the same target once the writer closes. |

Installation permissions are engine-specific: SQLite needs writable schema access, PostgreSQL needs schema/table/trigger/function privileges, and MySQL needs table/trigger privileges and any server-required routine permissions. Installation failure is visible; dbterm does not silently switch to a full scan. A read-only connection defaults to snapshot mode.

These are SQL change journals, not PostgreSQL WAL consumers or MySQL binlog consumers. dbterm does not enable replication, create replication slots, or change server logging configuration. The source's transactional guarantees and ordinary privileged-administrator trust still apply; a database administrator can alter the database or terminate guards. Missing continuity evidence causes Stop to refuse a complete report. PostgreSQL/MySQL checkpoints cannot resume guaranteed recording after a process or guard-connection loss; discard their retained source journal and start a new checkpoint.

### Million-row measurements

One local run per mode on disposable PostgreSQL 19, MySQL 8.4.11 and the bundled SQLite engine. Each table had 1,000,000 rows with an integer primary key and a 128-byte text payload. Start and Stop include the local store and source journal setup/cleanup. Server connections were local; timings are observations, not limits.

| Engine | Sparse: snapshot Start / Stop | Sparse: incremental Start / Stop | Repeated: Stop, v0.12.0 → v0.13.0 | Broad: Stop heap growth, v0.12.0 → v0.13.0 |
| --- | ---: | ---: | ---: | ---: |
| PostgreSQL | 17.3 s / 22.4 s | 22 ms / 26 ms | 2.98 s → 0.40 s | 288 MiB → 3.01 MiB |
| MySQL | 17.4 s / 22.0 s | 89 ms / 59 ms | 2.99 s → 0.42 s | 271 MiB → 2.80 MiB |
| SQLite | 19.0 s / 23.2 s | 6 ms / 1 ms | 2.66 s → 0.40 s | 285 MiB → 2.95 MiB |

The sparse run saved three changed rows. The repeated run issued 240,000 updates over 20,000 keys, reducing the number of journal entries from 240,000 to 20,000. Trigger-side write time increased from 3.70 to 3.90 seconds on PostgreSQL, 4.45 to 5.04 seconds on MySQL, and 0.96 to 1.25 seconds on SQLite; total write-plus-Stop time fell on all three. The broad run saved 150,000 updates across distinct keys; Stop heap growth measures dbterm's sampled Go heap above its pre-Stop baseline, excluding the database server and disk caches.

## Recovery and source ownership

Source object identities are saved locally before installation. Each recorder verifies its reserved namespace and source-object ownership before cleanup. Stop saves the report before deleting source journal objects; a failed cleanup leaves the report and a visible **source journal retained** state. Press `F` to retry Stop/cleanup. Press `D` to discard a journal and delete its report; this needs the original database connection. Local recovery metadata is retained until source cleanup succeeds.

**Upgrading a relative SQLite path:** open the original file, review the absolute path, and save it. For a journal, use a writable connection. In `Alt+W`, select the old checkpoint and press `F` (finish), `D` (discard a journal) or `S` (scan a snapshot). Check both paths before choosing **Link file**. A journal must match its source ownership receipt or, for a missing journal table, a surviving trigger's exact name and definition. A copy taken during capture can contain the same receipt: choose the original. A snapshot has no receipt, so launch dbterm from the same directory as before. Linking updates the local checkpoint identity; it does not replay SQL or backfill the optional activity list. Journal triggers continue to record committed changes even before linking.

For PostgreSQL and MySQL, reopen the same database and login with the original spelling. New checkpoints bind to the exact user and database. Older checkpoints stored the literal database name but only a case-insensitive user key. The shared lock still prevents two captures on names differing only by case.

Finish or discard checkpoints and complete source cleanup before taking a dbterm backup. Backup capture refuses journal objects in the source or captured artifact, since restoring active recorder triggers would create an orphan journal. PostgreSQL backup validation also needs the matching `pg_restore` client.

Do not manually delete individual journal objects: orphaned triggers can make application writes fail. Do not delete dbterm's local profile while it owns a journal. Private objects use the `__dbterm_cp_…` namespace on SQLite, `_dbterm_cp_…` on MySQL, and a `dbterm_cp_…` schema on PostgreSQL; dbterm hides these exact reserved names from its normal table list. Journal contents include changed row data and inherit source database storage/access rules. The local report also contains row data in dbterm's private profiler store.

The report is the authoritative journal diff. Ordinary Results-cell highlighting is disabled for journal reports because driver-returned value representations can differ from journal encodings; table change counts remain visible. Writer identity remains **Unknown** without a separate database audit trail.

## Snapshot comparison

Choose **Snapshot comparison (full reads)** for read-only connections, unsupported schemas/engines, or schema-change comparisons. This mode installs no source objects and remains compatible with existing saved anchors. Guarded profiles only offer this mode for new captures.

1. Preflight discovers tables, stable keys and inexpensive size/row estimates. Risky tables begin excluded; `A` explicitly includes the whole database.
2. Capture streams the selected tables into the private local store. Stable key/row hashes and adaptively compressed exact before-values form the baseline.
3. `S` reads selected tables again and updates the report. `F` performs a final comparison and removes the full baseline while preserving the report.

PostgreSQL/MySQL use a consistent repeatable-read snapshot, SQLite/Turso use a transaction, and D1 is best-effort. Capture and every comparison still read all selected rows. Progress shows phase, table, rows, bytes, elapsed time and estimates when available. SQLite estimates use existing statistics or indexed rowid ranges rather than a preliminary full `COUNT(*)`.

Sunkoshi can keep one table's sorted baseline keys and fingerprints in memory during comparison. The index stops at 131,072 entries, 8 MiB of key data or 4,096 bytes for one key. Larger inputs use the existing on-disk lookup. Neither path samples rows. A canceled comparison keeps the last successful report and the original baseline for retry.

**SQLite, Turso and D1 value identity.** New snapshots preserve the actual storage class, even for a BLOB in a `TEXT` column. The integer `1`, text `'1'` and BLOB `X'31'` are different keys. Timestamp text keeps its original spelling. In the report, binary data and malformed UTF-8 text use hex, with separate `bytes` and `text-bytes` kinds. Generated Turso and D1 reads protect large integers and text before JSON transport. The SQL editor uses native driver results, so a query there can still round a D1 integer or convert a timestamp.

**Upgrades.** The local catalog records encoding 1 for new SQLite and DuckDB snapshots and 2 for Turso and D1. Existing unversioned SQLite-family checkpoints keep their original driver conversions. The new build cannot recover precision already lost in an older report. In particular, it skips legacy D1 integer highlights at or beyond ±2^53, where distinct IDs can share a JSON number. Start a fresh snapshot to get the new comparisons. Finish it with a build that understands its encoding.

**Remote limits.** D1 reads each selected table independently. Avoid concurrent writes when comparing related tables. At [D1's 100-column limit](https://developers.cloudflare.com/d1/platform/limits/), a table without a stable declared key cannot fit an extra rowid in the result. The review marks it keyless; if included, it compares complete rows and duplicate counts. An edit then appears as a deletion and an insertion.

Both remote clients can buffer a table response. D1 [limits query results to 50 MB](https://developers.cloudflare.com/changelog/post/2026-10-30-query-result-size-limit/); encoding can increase response size. A table preview can retry with smaller pages, but separate D1 requests cannot share a snapshot. If a table exceeds the limit during a scan or Stop, the checkpoint stays active and keeps the last completed report. Retry when the table fits, exclude it from a new checkpoint, or use D1's native backup export, which is exempt from this query-result limit.

**DuckDB preview upgrades.** If an early development build saved a checkpoint without an encoding version, scanning it marks it failed and keeps its baseline and any prior report. Create a new anchor. Older builds converted some values differently, so comparing across those formats could report changes to untouched rows.

An older SQLite anchor that used a nullable declared primary key is marked failed while preserving its baseline and last report. Start a new anchor with corrected row identity; deleting the old anchor later removes its local data.

## Backup pairs

`Alt+W` → `B` reads two independent SQLite images or, in a DuckDB build, two DuckDB images. Each pair has its own identity and file digests. It cannot be resumed against a live connection. An interrupted pair is marked failed on reopening the catalog; delete that local record and rerun the comparison. The same catalog lock protects snapshot capture, comparison and crash recovery across terminal processes. Wait for an active operation to finish before opening the catalog in a second terminal.

Implicit SQLite rowids may change during backup. These comparisons therefore use full-row matching with duplicate counts when a stable key is unavailable. Memory use can grow with the number of distinct keyless rows. See [backup comparison](https://dbterm.shreyam1008.com.np/backup/#compare-images) for the CLI and file requirements.

## Browsing the report

Reports page through 200 changes at a time with `[` and `]`. `Tab` switches table/row focus; `Enter` opens row details, and `Enter` on a value opens a bounded viewer. `C` copies that complete value. NULL, empty text and absent columns have distinct labels. See the [synthetic-data review](https://github.com/shreyam1008/dbterm/blob/main/docs/reviews/scalability-and-tui.md) for test scope, timings and remaining rendering limitations.

## Future native-log adapters

Native replication feeds could avoid source triggers and retained schema guards, but require separate capability checks and lifecycle management:

- [PostgreSQL logical decoding](https://www.postgresql.org/docs/current/logicaldecoding.html) needs logical WAL, replication privileges and slot-retention management.
- [MySQL binary logs](https://dev.mysql.com/doc/refman/8.0/en/binary-log.html) need accessible row logs, durable cursors and gap handling.
- [SQLite's session extension](https://sqlite.org/sessionintro.html) observes only writes on its attached connection and is not enabled in default builds.
- [D1 Time Travel](https://developers.cloudflare.com/d1/reference/time-travel/) supplies restore bookmarks rather than row-change events.

Snapshot comparison remains the compatibility fallback and a correctness oracle for incremental diff tests.
