import type { SqlValue } from "@sqlite.org/sqlite-wasm";

export type Value = SqlValue;
export type Row = Value[];
export interface Result {
  columns: string[];
  rows: Row[];
  total: number;
  truncated: boolean;
  elapsed: number;
}

export interface Filter {
  column: string;
  operator: "=" | "!=" | ">" | ">=" | "<" | "<=" | "contains" | "starts with" | "IS NULL" | "IS NOT NULL";
  value: Value;
}

export interface Browse {
  table: string;
  filters: Filter[];
  page: number;
  sort: number;
  ascending: boolean;
}

export const pageSize = 100;
export const browse = (table: string, filters: Filter[] = []): Browse =>
  ({ table, filters, page: 0, sort: -1, ascending: true });

// TEXT may contain arbitrary bytes in SQLite. Keep undecodable values
// inspectable without making them equal to BLOBs with the same bytes.
export class InvalidText extends Uint8Array {}

export const isBlob = (v: Value): v is Uint8Array | Int8Array | ArrayBuffer =>
  v instanceof ArrayBuffer || ArrayBuffer.isView(v);

const hex = (bytes: Uint8Array) => {
  let text = "0x";
  for (const b of bytes) text += b.toString(16).padStart(2, "0");
  return text;
};

export function raw(v: Value): string {
  if (v === null) return "NULL";
  if (Object.is(v, -0)) return "-0";
  if (isBlob(v)) return hex(new Uint8Array(v));
  if (typeof v === "string" && v.includes("\0")) return hex(new TextEncoder().encode(v));
  return String(v);
}

export function preview(v: Value): string {
  if (v instanceof InvalidText) return `Invalid UTF-8 · ${v.byteLength} B`;
  if (isBlob(v)) return `BLOB · ${v.byteLength} B`;
  if (v === "" || v === "NULL" || v === '""') return JSON.stringify(v);
  const text = raw(v);
  return text.length > 160 ? text.slice(0, 160) + "…" : text;
}

export function equal(a: Value, b: Value) {
  if (!isBlob(a) || !isBlob(b)) return Object.is(a, b);
  if ((a instanceof InvalidText) !== (b instanceof InvalidText) || a.byteLength !== b.byteLength) return false;
  const bytes = new Uint8Array(b);
  return new Uint8Array(a).every((byte, i) => byte === bytes[i]);
}

export function compareValues(a: Value, b: Value): number {
  if (a === b) return 0;
  if (a === null || b === null) return a === null ? -1 : 1;
  const numeric = (n: Value): n is number | bigint => typeof n === "number" || typeof n === "bigint";
  if (numeric(a) && numeric(b)) return a < b ? -1 : a > b ? 1 : 0;
  if (numeric(a) || numeric(b)) return numeric(a) ? -1 : 1;
  if (isBlob(a) !== isBlob(b)) return isBlob(a) ? 1 : -1;
  return raw(a).localeCompare(raw(b), undefined, { numeric: true });
}

// A literal Unicode search, including the part clipped in the grid.
export function findCell(result: Result, row: number, col: number, text: string, step: number) {
  const width = result.columns.length;
  const size = result.rows.length * width;
  const pattern = new RegExp(text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "iu");
  let index = row < 0 ? (step < 0 ? 0 : -1) : row * width + col;
  for (let i = 0; i < size; i++) {
    index = (index + step + size) % size;
    const r = Math.floor(index / width);
    const c = index % width;
    if (pattern.test(raw(result.rows[r][c]))) return { row: r, col: c };
  }
}

// Preserve both an alias repeated by a join and any real "..._2" column.
function uniqueKeys(columns: string[]) {
  const reserved = new Set(columns);
  const used = new Set<string>();
  return columns.map((column) => {
    let key = column;
    if (used.has(key)) {
      let n = 2;
      do key = `${column}_${n++}`; while (reserved.has(key) || used.has(key));
    }
    used.add(key);
    return key;
  });
}

export function formatRows(columns: string[], rows: Row[], format: "JSON" | "CSV" | "Markdown"): string {
  if (format === "JSON") {
    const keys = uniqueKeys(columns);
    // Serializing an object would reorder integer-like aliases.
    const objects = rows.map((row) => row.map((v, i) =>
      `    ${JSON.stringify(keys[i])}: ${JSON.stringify(v === null ? null : raw(v))}`
    ).join(",\n"));
    return "[\n" + objects.map((body) => `  {\n${body}\n  }`).join(",\n") + "\n]";
  }
  const lines = [columns, ...rows.map((row) => row.map(raw))];
  if (format === "CSV") {
    const quote = (s: string) => /[",\r\n]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
    return lines.map((row) => row.map(quote).join(",")).join("\r\n");
  }
  const escape = (s: string) => s.replaceAll("\\", "\\\\").replaceAll("|", "\\|").replace(/\r\n?|\n/g, "<br>");
  lines.splice(1, 0, columns.map(() => "---"));
  return lines.map((row) => `| ${row.map(escape).join(" | ")} |`).join("\n");
}
