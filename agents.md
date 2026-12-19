# dbterm MCP server

dbterm includes a local Model Context Protocol server so a trusted agent can inspect and query databases through saved dbterm connection profiles.

## Start it

```sh
dbterm mcp serve
```

The process uses MCP over standard input/output. It does not listen on a network port and dbterm does not advertise a hosted MCP endpoint.

Example client configuration:

```json
{
  "mcpServers": {
    "dbterm": {
      "command": "dbterm",
      "args": ["mcp", "serve"]
    }
  }
}
```

Restart the agent client after changing its MCP configuration. The exact configuration filename and UI vary by client.

## Tools

- `list_connections` returns safe profile metadata. It never returns passwords or tokens.
- `inspect_database` lists schemas and tables.
- `inspect_table` returns columns, primary keys, and declared foreign keys.
- `query_read_only` runs one bounded read-only SQL statement.
- `explain_query` validates a `SELECT` and asks the database for a plan without `ANALYZE`.
- `follow_record` loads one exact record and follows declared incoming and outgoing foreign keys by one hop.
- `save_connection_profile` is available only when profile writes are explicitly enabled. Password and token inputs are write-only.

The server also publishes `dbterm://mcp/instructions` as an MCP resource with the active safety contract.

## Scope and profile writes

Configure Agent Access in dbterm Settings. The safe default exposes only the active saved connection and does not expose profile writes.

Runtime options can narrow or explicitly change that choice:

```sh
dbterm mcp serve --connection active
dbterm mcp serve --connection all
dbterm mcp serve --connection CONNECTION_ID
dbterm mcp serve --deny-profile-write
```

Enabling profile writes in dbterm Settings lets an agent persist credentials into dbterm's existing local connection store. There is no command-line flag that can bypass this settings gate. It does not let the agent retrieve stored secrets. An update fully replaces non-secret profile fields; an empty `password` or `auth_token` preserves that stored secret.

## SQL safety

Database writes are not supported by this MCP server. The query surface rejects multiple statements, mutation and administration keywords, MySQL/MariaDB executable comments, unsafe SQLite pragmas, `SELECT INTO`, and `EXPLAIN ANALYZE`. It limits query size, duration, rows, columns, cell size, and total response bytes. Security-relevant audit records go to stderr and contain an audit ID, tool name, connection ID, status, and duration—not SQL text or credentials.

PostgreSQL and MySQL require a read-only transaction; an error starting it
stops the query. SQLite files open with `mode=ro`. The Turso and Cloudflare D1
drivers do not enforce a read-only transaction, so dbterm requires an
explicitly marked read-only profile and applies its SQL policy. Use
database-enforced read-only credentials where available: the profile flag is
an opt-in, and syntax checks cannot determine every function's side effects.

Results preserve duplicate column values by assigning repeated labels unique
keys such as `id_2`. The `columns` array lists the keys in result order.

`follow_record` uses validated input identifiers, parameterized values, and declared foreign keys. Give it a unique source key. For large integer IDs use a decimal string, e.g. `{"id":"9007199254740993"}`. JSON numbers outside the safe integer range are rejected to avoid selecting a neighboring row.

The tool joins on the original columns in the database, so a clipped preview, a formatted date or a binary value that looks like text cannot redirect a link. NULL components are skipped. The result covers at most 50 links, each with up to 20 rows (default 5). Check `truncated` for partial results. On remote services without a shared snapshot, records can change between reads.
