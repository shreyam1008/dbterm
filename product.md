---
agent:
  instructions: Search public dbterm guides by keyword. Database connections and queries stay local.
  endpoint: "https://dbterm.shreyam1008.com.np/.well-known/search?q={query}"
  method: GET
  documentation: https://dbterm.shreyam1008.com.np/openapi.json
---

# dbterm: terminal database explorer, SQL client and backup agent

dbterm is a keyboard-first database workbench created by [Shreyam Adhikari](https://shreyam1008.com.np/) (`shreyam1008`). The canonical product site is [dbterm.shreyam1008.com.np](https://dbterm.shreyam1008.com.np/) and the MIT-licensed source is on [GitHub](https://github.com/shreyam1008/dbterm).

## Useful daily database work

- Discover PostgreSQL and MySQL/MariaDB databases available to one saved server login.
- Inspect tables and rows without opening a heavyweight graphical client.
- Sort, refresh and apply typed filters.
- Copy identifiers and follow declared relationships in either direction across table chains.
- Run SQL and use import, export and local-service workflows.
- Use [dbterm query](https://dbterm.shreyam1008.com.np/guide/#run-a-read-only-query-from-the-shell) for bounded, read-only JSON from an existing SQLite file or a saved connection.
- Work with PostgreSQL, MySQL/MariaDB, SQLite, Turso/LibSQL and Cloudflare D1.
- Compare checkpoints with Change Profiler. Snapshot comparison uses full reads; journals require source objects and explicit consent on supported engines.

The [screenshot tour](https://dbterm.shreyam1008.com.np/features/#quick-tour) shows SQL tabs, selected read queries, query plans, favorites, loaded-cell search, two-row comparison, JSON and Markdown copy, and direct SQLite backup comparison. DuckDB requires an optional Linux build. Results are read-only; the separate editor can write on writable connections.

## Local access for AI agents

`dbterm mcp serve` starts a local STDIO Model Context Protocol server. An MCP-capable agent can list allowed saved profiles, inspect schemas and tables, run bounded read-only SQL, explain a query, and follow one record across declared foreign keys. Saved passwords and tokens are never returned.

Access defaults to the active connection. Database mutation is not exposed. Creating or updating a connection profile is a separate Settings opt-in because profiles can contain credentials.

## Verified backup routes

dbterm separates the database source from the artifact destination. A local or reachable remote database can publish to an absolute local folder or OS-mounted volume. New `rclone://...` generation jobs fail closed because generic rclone finalization cannot guarantee atomic create-only publication across backends; existing rclone history remains visible for migration.

The backup pipeline stages an engine-native dump or snapshot, verifies it, applies optional gzip/ZIP/zstd compression and age X25519 encryption, calculates SHA-256 and publishes without overwriting an existing artifact. Jobs can run through systemd, launchd or Windows Task Scheduler.

Backup covers PostgreSQL, MySQL/MariaDB, SQLite, Turso and Cloudflare D1. Restore targets PostgreSQL, MySQL/MariaDB and local SQLite. Test recognized Turso or D1 SQL with `sqlite3` in an isolated SQLite file. There is no hosted write-back. Check large integers and mixed line breaks against the source, even when the artifact checksum matches. See the [recovery drill](https://dbterm.shreyam1008.com.np/backup/#tour-recovery).

## Read more

- [Feature map](https://dbterm.shreyam1008.com.np/features/)
- [Complete user guide](https://dbterm.shreyam1008.com.np/guide/)
- [Backup Center](https://dbterm.shreyam1008.com.np/backup/)
- [AI agent and MCP guide](https://dbterm.shreyam1008.com.np/agents/)
- [Source code](https://github.com/shreyam1008/dbterm)
- [Go package](https://pkg.go.dev/github.com/shreyam1008/dbterm)

## Machine-readable documentation

- [Complete user guide (Markdown)](https://dbterm.shreyam1008.com.np/guide.md)
- [Backup and restore handbook (Markdown)](https://dbterm.shreyam1008.com.np/backup.md)
- [AI agent and MCP guide (Markdown)](https://dbterm.shreyam1008.com.np/agents.md)
- [Change Profiler guide (Markdown)](https://dbterm.shreyam1008.com.np/change-profiler.md)
- [Full documentation corpus](https://dbterm.shreyam1008.com.np/llms-full.txt)
- [Structured product metadata (JSON)](https://dbterm.shreyam1008.com.np/product.json)
