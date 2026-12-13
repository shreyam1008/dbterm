import initialize, { type Database, type Sqlite3Static } from "@sqlite.org/sqlite-wasm";
import { browse, InvalidText, pageSize, type Browse, type Filter, type Result, type Row, type Value } from "./rows";
import { trailhead } from "./trailhead";

export interface Column {
  name: string;
  type: string;
  pk: number;
  required: boolean;
  fk: boolean;
}

export interface Relation {
  source: string;
  target: string;
  from: string[];
  to: string[];
}

export interface Table {
  name: string;
  view: boolean;
  columns: Column[];
  count: number;
  ddl: string;
}

export interface Hop {
  label: string;
  detail: string;
  target?: Browse;
}

export const mapping = (key: Relation) => key.from.map((column, i) =>
  `${key.source}.${column} → ${key.target}.${key.to[i]}`).join(", ");

const quote = (name: string) => `"${name.replaceAll('"', '""')}"`;
const utf8 = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });

function where(filters: Filter[]) {
  const args: Row = [];
  const parts = filters.map(({ column, operator, value }) => {
    const name = quote(column);
    switch (operator) {
      case "IS NULL": case "IS NOT NULL": return `${name} ${operator}`;
      case "contains": case "starts with": {
        const literal = String(value).replace(/[\\%_]/g, "\\$&");
        args.push(`${operator === "contains" ? "%" : ""}${literal}%`);
        return `CAST(${name} AS TEXT) LIKE ? ESCAPE '\\'`;
      }
      case "=": case "!=": case ">": case ">=": case "<": case "<=":
        args.push(value);
        return `${name} ${operator} ?`;
      default: throw new Error("Unknown filter operator.");
    }
  });
  return { sql: parts.length ? ` WHERE ${parts.join(" AND ")}` : "", args: args.length ? args : undefined };
}

const readPragmas = new Set([
  "collation_list", "compile_options", "database_list", "foreign_key_list",
  "function_list", "index_info", "index_list", "index_xinfo", "module_list",
  "pragma_list", "table_info", "table_list", "table_xinfo"
]);
const skipComments = (sql: string) =>
  sql.replace(/^(?:\s+|--[^\n]*(?:\n|$)|\/\*[\s\S]*?\*\/)*/, "");

export class SampleDatabase {
  readonly tables = new Map<string, Table>();
  readonly keys: Relation[] = [];
  readonly version: string;
  private readonly db: Database;

  constructor(private sqlite: Sqlite3Static) {
    this.version = sqlite.version.libVersion;
    const db = this.db = new sqlite.oo1.DB(":memory:", "c");
    const api = sqlite.capi;
    try {
      db.exec(trailhead);
      api.sqlite3_limit(db, api.SQLITE_LIMIT_LENGTH, 262144);
      api.sqlite3_limit(db, api.SQLITE_LIMIT_COLUMN, 100);
      api.sqlite3_limit(db, api.SQLITE_LIMIT_ATTACHED, 0);
      this.readCatalog();
      // Also guard PRAGMAs that can change connection state during prepare.
      api.sqlite3_set_authorizer(db, (_, action, arg) => {
        if (action === api.SQLITE_PRAGMA) {
          return readPragmas.has(String(arg).toLowerCase()) ? api.SQLITE_OK : api.SQLITE_DENY;
        }
        return [api.SQLITE_READ, api.SQLITE_SELECT, api.SQLITE_FUNCTION, api.SQLITE_RECURSIVE]
          .some((code) => action === code) ? api.SQLITE_OK : api.SQLITE_DENY;
      }, 0 as never);
    } catch (error) {
      db.close();
      throw error;
    }
  }

  private readCatalog() {
    const db = this.db;
    const objects = db.selectObjects(`SELECT name, type, sql FROM sqlite_schema
      WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY type, name`);
    for (const object of objects) {
      const name = String(object.name);
      const columns = db.selectObjects(`PRAGMA table_info(${quote(name)})`).map((col) => ({
        name: String(col.name), type: String(col.type), pk: Number(col.pk), required: Boolean(col.notnull), fk: false
      }));
      const indexes = db.selectValues(
        "SELECT sql FROM sqlite_schema WHERE type='index' AND tbl_name=? AND sql IS NOT NULL", [name]
      );
      this.tables.set(name, {
        name, columns, view: object.type === "view",
        count: Number(db.selectValue(`SELECT count(*) FROM ${quote(name)}`)),
        ddl: [object.sql, ...indexes].join(";\n\n") + ";"
      });
    }
    // SQLite numbers constraints per source table. Components sharing an id
    // must be followed together, including when REFERENCES omits its key list.
    for (const { name, view } of this.tables.values()) {
      if (view) continue;
      const groups = new Map<number, Relation>();
      for (const row of db.selectObjects(`PRAGMA foreign_key_list(${quote(name)})`)) {
        const id = Number(row.id);
        const key: Relation = groups.get(id) ?? { source: name, target: String(row.table), from: [], to: [] };
        key.from[Number(row.seq)] = String(row.from);
        if (row.to !== null) key.to[Number(row.seq)] = String(row.to);
        groups.set(id, key);
      }
      for (const key of groups.values()) {
        if (!key.to.length) key.to = this.primaryKey(key.target);
        if (key.from.length !== key.to.length) throw new Error(`Incomplete foreign key in ${name}.`);
        for (const column of this.tables.get(name)!.columns) {
          if (key.from.includes(column.name)) column.fk = true;
        }
        this.keys.push(key);
      }
    }
  }

  private primaryKey(name: string) {
    return this.tables.get(name)!.columns.filter((c) => c.pk).sort((a, b) => a.pk - b.pk).map((c) => c.name);
  }

  links(name: string, column: string) {
    const outgoing = this.keys.filter((k) => k.source === name && k.from.includes(column));
    const incoming = this.keys.filter((k) => k.target === name && k.to.includes(column));
    return [
      ...outgoing.map((key) => ({ key, incoming: false })),
      ...incoming.map((key) => ({ key, incoming: true }))
    ];
  }

  schema(name: string) {
    const table = this.tables.get(name)!;
    const links = this.keys.filter((key) => key.source === name || key.target === name);
    return [table.ddl, ...links.map(mapping)].join("\n\n");
  }

  related(table: string, column: string, row: Row): Hop[] {
    const columns = this.tables.get(table)!.columns;
    return this.links(table, column).map(({ key, incoming }) => {
      const name = incoming ? key.source : key.target;
      const local = incoming ? key.to : key.from;
      const remote = incoming ? key.from : key.to;
      const filters = remote.map((column, i): Filter => ({
        column, operator: "=", value: row[columns.findIndex((c) => c.name === local[i])]
      }));
      const label = `${incoming ? "←" : "→"} ${name}`;
      if (filters.some((f) => f.value == null)) {
        return { label, detail: `${mapping(key)} · NULL key, no row to follow` };
      }
      const target = browse(name, filters);
      const count = this.count(target);
      const direction = incoming ? "referencing this row" : "referenced";
      return { label, detail: `${mapping(key)} · ${count} row${count === 1 ? "" : "s"} ${direction}`, target };
    });
  }

  sameValue(source: string, column: string, value: Value): Hop[] {
    const matches: Hop[] = [];
    for (const { name, columns, view } of this.tables.values()) {
      if (view || !columns.some((c) => c.name === column)) continue;
      const target = browse(name, [{ column, operator: "=", value }]);
      const count = this.count(target);
      if (count) matches.push({
        label: `${name}.${column}`,
        detail: `${count} exact match${count === 1 ? "" : "es"} · ${source === name ? "current table" : "value match only"}`,
        target
      });
    }
    return matches;
  }

  count(state: Browse): number {
    const { sql, args } = where(state.filters);
    return Number(this.db.selectValue(`SELECT count(*) FROM ${quote(state.table)}${sql}`, args));
  }

  page(state: Browse, all = false): Result {
    const started = performance.now();
    const { table, filters, sort, ascending, page } = state;
    const { columns } = this.tables.get(table)!;
    const { sql, args } = where(filters);
    const keys = this.primaryKey(table);
    const order = (keys.length ? keys : [columns[0].name]).map(quote);
    if (sort >= 0) order.unshift(`${quote(columns[sort].name)} ${ascending ? "ASC" : "DESC"}`);
    const limit = all ? "" : ` LIMIT ${pageSize} OFFSET ${page * pageSize}`;
    const rows = this.db.selectArrays(
      `SELECT * FROM ${quote(table)}${sql} ORDER BY ${order.join(", ")}${limit}`, args
    );
    const total = all ? rows.length : this.count(state);
    return {
      columns: columns.map((c) => c.name), rows, total, truncated: false, elapsed: performance.now() - started
    };
  }

  pretty(value: Value): string | undefined {
    if (typeof value !== "string" || !/^\s*[[{]/.test(value) || value.length > 16384) return;
    if (value.includes("\0") || !this.db.selectValue("SELECT octet_length(?1)<=16384 AND json_valid(?1)", [value])) return;
    // Count structural delimiters only. JSON paths can contain dots or
    // brackets in property names, and JS object conversion rounds big IDs.
    let depth = 0;
    for (const [token] of value.matchAll(/"(?:[^"\\]|\\.)*"|[[\]{}]/g)) {
      if (token === "[" || token === "{") depth++;
      else if (token === "]" || token === "}") depth--;
      if (depth > 32) return;
    }
    // A valid 16 KiB array indented at 32 levels can expand past the
    // interactive query's per-value limit. Only the formatter needs more.
    const api = this.sqlite.capi;
    const limit = api.sqlite3_limit(this.db, api.SQLITE_LIMIT_LENGTH, 1024 * 1024);
    try {
      return String(this.db.selectValue("SELECT json_pretty(?1, '  ')", [value]));
    } finally {
      api.sqlite3_limit(this.db, api.SQLITE_LIMIT_LENGTH, limit);
    }
  }

  query(input: string, mode: "run" | "selection" | "plan" = "run"): Result {
    const sql = input.trim();
    if (!sql) throw new Error(mode === "selection" ? "Select a read statement for F6." : "Enter SQL first.");
    if (sql.length > 4000 || sql.includes("\0")) throw new Error("Use up to 4,000 characters without NUL bytes.");
    const api = this.sqlite.capi;
    // prepare() would silently ignore trailing statements. Ask SQLite where
    // the first statement ends so quoted semicolons and comments still work.
    for (let i = sql.indexOf(";"); i !== -1; i = sql.indexOf(";", i + 1)) {
      if (api.sqlite3_complete(sql.slice(0, i + 1)) && skipComments(sql.slice(i + 1))) {
        throw new Error("Run one read-only statement at a time. Select one and press F6.");
      }
    }
    const head = skipComments(sql);
    const read = /^(?:select|with|values)\b/i.test(head);
    if (!read && (mode !== "run" || !/^(?:pragma|explain)\b/i.test(head))) {
      throw new Error("This product tour is read-only. Try SELECT, WITH … SELECT or VALUES.");
    }
    const started = performance.now();
    let checks = 0;
    const rows: Row[] = [];
    api.sqlite3_progress_handler(this.db, 1000,
      () => ++checks > 10000 || performance.now() - started > 500 ? 1 : 0, 0 as never);
    try {
      const statement = this.db.prepare(mode === "plan" ? `EXPLAIN QUERY PLAN ${sql}` : sql);
      try {
        if (!api.sqlite3_stmt_readonly(statement) || !statement.columnCount) {
          throw new Error("Use a read-only statement that returns rows.");
        }
        const columns = statement.getColumnNames([]);
        let bytes = 0;
        let truncated = false;
        readRows: while (statement.step()) {
          if (rows.length === pageSize) { truncated = true; break; }
          const row: Row = [];
          for (let i = 0; i < columns.length; i++) {
            let v: Value;
            if (api.sqlite3_column_type(statement, i) === api.SQLITE_TEXT) {
              // The WASM string getter strips a leading BOM and replaces
              // malformed UTF-8, potentially hiding a real difference.
              const data = statement.getBlob(i)!;
              try { v = utf8.decode(data); }
              catch { v = new InvalidText(data); }
            } else v = statement.get(i);
            bytes += typeof v === "string" ? v.length * 2 : v && typeof v === "object" ? v.byteLength : 8;
            if (bytes > 2 * 1024 * 1024) { truncated = true; break readRows; }
            row.push(v);
          }
          rows.push(row);
        }
        return { columns, rows, total: rows.length, truncated, elapsed: performance.now() - started };
      } finally {
        statement.finalize();
      }
    } catch (error) {
      if (error instanceof Error && /SQLITE_INTERRUPT/.test(error.message)) {
        throw new Error("This read exceeded the demo's work limit. Try filtering before joining or sorting.");
      }
      if (error instanceof Error && /not authorized|authorization denied/i.test(error.message)) {
        throw new Error("This product tour is read-only. Only data reads and schema PRAGMAs are allowed.");
      }
      throw error;
    } finally {
      api.sqlite3_progress_handler(this.db, 0, 0 as never, 0 as never);
    }
  }
}

export const openSample = async () => new SampleDatabase(await initialize());
