import { element, get } from "./controls";
import type { SampleDatabase } from "./database";
import { browse, compareValues, findCell, pageSize, preview, type Browse, type Result, type Value } from "./rows";

export interface Position {
  row: number;
  col: number;
  top: number;
  left: number;
  marks: number[];
  find: string;
}

export const position = (row = 0, col = 0): Position =>
  ({ row, col, top: 0, left: 0, marks: [], find: "" });

export class Grid {
  private readonly scroller: HTMLElement;
  private readonly table: HTMLTableElement;
  private selected?: HTMLButtonElement;
  private widths = new Map<string, number[]>();
  private headerSearch = "";
  private headerTimer = 0;
  state = browse("");
  result: Result = { columns: [], rows: [], total: 0, truncated: false, elapsed: 0 };
  row = 0;
  col = 0;
  marks = new Set<number>();
  find = "";

  constructor(
    private root: HTMLElement,
    private database: () => SampleDatabase | undefined,
    private announce: (text: string) => void
  ) {
    this.scroller = get(root, "result-scroller");
    this.table = get(root, "result-table");
    this.table.addEventListener("click", (event) => {
      const cell = (event.target as Element).closest<HTMLElement>("[data-row]");
      if (cell) this.select(Number(cell.dataset.row), Number(cell.dataset.column));
    });
  }

  get column() { return this.result.columns[this.col]; }
  get value() { return this.result.rows[this.row]?.[this.col]; }
  get marked() { return [...this.marks].sort((a, b) => a - b); }
  get filterLabel() {
    return this.state.filters.map(({ column, operator, value }) =>
      `${column} ${operator}${operator.startsWith("IS") ? "" : " " + preview(value)}`).join(" AND ");
  }
  snapshot(): Position {
    return {
      row: this.row, col: this.col, top: this.scroller.scrollTop, left: this.scroller.scrollLeft,
      marks: this.marked, find: this.find
    };
  }

  show(result: Result, state: Browse, cursor: Position, title: string) {
    if (!state.table && result !== this.result) this.widths.delete("");
    this.state = state;
    this.result = result;
    this.find = cursor.find;
    this.marks = new Set(cursor.marks);
    this.headerSearch = "";
    this.selected = undefined;
    const { columns, rows, total, elapsed, truncated } = result;
    const head = get(this.root, "result-head");
    const body = get(this.root, "result-body");
    head.replaceChildren();
    body.replaceChildren();
    this.table.hidden = false;
    get(this.root, "empty").hidden = true;

    const links = columns.map((col) => state.table && this.database()?.links(state.table, col).length);
    const makeCell = (row: number, col: number, v: Value) => {
      const cell = element("button", row < 0 ? String(v) : preview(v));
      cell.type = "button";
      cell.dataset.row = String(row);
      cell.dataset.column = String(col);
      cell.tabIndex = -1;
      if (row < 0) {
        cell.dataset.demoHeader = "";
        if (col === state.sort) cell.append(state.ascending ? " ▲" : " ▼");
      } else {
        cell.dataset.demoCell = "";
        cell.setAttribute("aria-label", `${columns[col]}, ${cell.textContent}, row ${state.page * pageSize + row + 1}`);
        if (v === null) cell.className = "is-null";
        else if (typeof v === "number" || typeof v === "bigint") cell.className = "is-number";
      }
      if (links[col]) {
        cell.dataset.linked = "";
        cell.title = `${columns[col]} · F to explore related rows`;
      }
      return cell;
    };
    const heading = element("tr");
    columns.forEach((column, i) => {
      const th = element("th");
      th.scope = "col";
      if (state.sort === i) th.setAttribute("aria-sort", state.ascending ? "ascending" : "descending");
      th.append(makeCell(-1, i, column));
      heading.append(th);
    });
    head.append(heading);
    const fragment = document.createDocumentFragment();
    rows.forEach((row, r) => {
      const tr = element("tr");
      tr.toggleAttribute("data-marked", this.marks.has(r));
      row.forEach((v, c) => tr.insertCell().append(makeCell(r, c, v)));
      fragment.append(tr);
    });
    body.append(fragment);
    if (!rows.length) {
      const cell = this.table.tBodies[0].insertRow().insertCell();
      cell.colSpan = columns.length;
      cell.className = "demo-no-rows";
      cell.textContent = truncated ? "First row exceeds the preview size. Select fewer columns."
        : state.filters.length ? "No matching rows. Esc clears filters." : "No rows returned.";
    }
    get(this.root, "results-title").textContent = title;
    const filter = get(this.root, "filter-chip");
    filter.hidden = !state.filters.length;
    filter.textContent = `${this.filterLabel} ×`;
    filter.title = `${this.filterLabel} · Esc clears filters`;
    get(this.root, "row-count").textContent = `${rows.length}${truncated ? "+" : ""} row${rows.length === 1 ? "" : "s"}` +
      (rows.length !== total ? ` / ${total}` : "");
    get(this.root, "duration").textContent = `${elapsed.toFixed(1)} ms`;
    const pages = Math.ceil(total / pageSize);
    get(this.root, "pagination").hidden = !state.table || pages < 2;
    get(this.root, "page").textContent = `${state.page + 1} / ${pages}`;
    this.root.querySelector<HTMLButtonElement>('[data-action="previous"]')!.disabled = state.page === 0;
    this.root.querySelector<HTMLButtonElement>('[data-action="next"]')!.disabled = state.page + 1 >= pages;
    get<HTMLButtonElement>(this.root, "related").disabled = !state.table || !rows.length;
    get<HTMLButtonElement>(this.root, "open-filter").disabled = !state.table;
    this.applyWidths();
    this.scroller.scrollTo(cursor.left, cursor.top);
    this.select(cursor.row, cursor.col, false);
  }

  private updatePosition() {
    const type = this.database()?.tables.get(this.state.table)?.columns[this.col]?.type;
    const row = this.row < 0 ? "Header" : `Row ${this.row + 1 + this.state.page * pageSize}`;
    get(this.root, "position").textContent = [
      this.marks.size ? `${this.marks.size} marked` : "", row, `${this.col + 1}/${this.result.columns.length}`,
      this.column, type, this.find ? `find: ${this.find}` : ""
    ].filter(Boolean).join(" · ");
  }

  select(row: number, col: number, focus = true) {
    if (!this.result.columns.length) return;
    this.row = Math.min(this.result.rows.length - 1, Math.max(-1, row));
    this.col = Math.min(this.result.columns.length - 1, Math.max(0, col));
    const cell = this.table.querySelector<HTMLButtonElement>(`[data-row="${this.row}"][data-column="${this.col}"]`)!;
    if (this.selected) {
      this.selected.tabIndex = -1;
      delete this.selected.dataset.selected;
    }
    this.selected = cell;
    cell.tabIndex = 0;
    cell.dataset.selected = "true";
    this.updatePosition();
    if (focus) this.focus();
  }

  focus(keepScroll = false) {
    if (!this.selected) {
      this.root.querySelector<HTMLElement>('[data-demo-panel="results"]')!.focus();
      return;
    }
    const cell = this.selected;
    cell.focus({ preventScroll: true });
    if (keepScroll) return;
    const box = this.scroller.getBoundingClientRect();
    const rect = cell.getBoundingClientRect();
    // The individual th elements are sticky; the thead scrolls away.
    const top = this.table.tHead!.rows[0].cells[0].getBoundingClientRect().bottom;
    if (this.row >= 0 && rect.top < top) this.scroller.scrollTop -= Math.ceil(top - rect.top);
    else if (rect.bottom > box.top + this.scroller.clientHeight) {
      this.scroller.scrollTop += Math.ceil(rect.bottom - box.top - this.scroller.clientHeight);
    }
    if (rect.left < box.left) this.scroller.scrollLeft -= Math.ceil(box.left - rect.left);
    else if (rect.right > box.left + this.scroller.clientWidth) {
      this.scroller.scrollLeft += Math.ceil(rect.right - box.left - this.scroller.clientWidth);
    }
    if (box.top > innerHeight - 60 || box.bottom < 120) {
      this.scroller.scrollIntoView({ block: "center", behavior: "instant" });
    }
  }

  jumpToColumn(char: string) {
    this.headerSearch += char.toLowerCase();
    window.clearTimeout(this.headerTimer);
    this.headerTimer = window.setTimeout(() => { this.headerSearch = ""; }, 1200);
    const index = this.result.columns.findIndex((c) => c.toLowerCase().includes(this.headerSearch));
    if (index >= 0) this.select(-1, index);
    this.announce(`Column: ${this.headerSearch}${index < 0 ? " · no match" : ""}`);
  }

  findNext(direction = 1) {
    if (!this.find) return this.announce("Ctrl+F searches loaded values.");
    const match = findCell(this.result, this.row, this.col, this.find, direction);
    if (!match) return this.announce(`No matches on this page for “${this.find}”.`);
    this.select(match.row, match.col);
    this.announce(`Found “${this.find}” · n / N repeat`);
  }

  mark(scope: "all" | "none" | "current" = "current") {
    if (scope === "all") this.marks = new Set(this.result.rows.keys());
    else if (scope === "none") this.marks.clear();
    else if (this.row >= 0 && !this.marks.delete(this.row)) this.marks.add(this.row);
    Array.from(this.table.tBodies[0].rows).forEach((tr, i) => tr.toggleAttribute("data-marked", this.marks.has(i)));
    this.updatePosition();
    this.focus();
    this.announce(this.marks.size === 1 ? "Move to another row and press D to compare." : `${this.marks.size} marked`);
  }

  sortQuery(state: Browse) {
    const { rows } = this.result;
    const marked = new Set(this.marked.map((i) => rows[i]));
    const selected = rows[this.row];
    const sign = state.ascending ? 1 : -1;
    rows.sort((a, b) => compareValues(a[state.sort], b[state.sort]) * sign);
    const cursor = position(rows.indexOf(selected), this.col);
    cursor.find = this.find;
    rows.forEach((row, i) => { if (marked.has(row)) cursor.marks.push(i); });
    this.show(this.result, state, cursor, get(this.root, "results-title").textContent!);
    this.focus();
  }

  resize(delta: number, all = false) {
    if (!this.result.columns.length) return;
    const key = this.state.table;
    if (delta === 0) this.widths.delete(key);
    else {
      const widths = Array.from(this.table.tHead!.rows[0].cells, (cell, i) =>
        all || i === this.col ? Math.max(48, Math.min(800, cell.offsetWidth + delta)) : cell.offsetWidth);
      this.widths.set(key, widths);
    }
    this.applyWidths();
    this.focus();
  }

  resetWidths() { this.widths.clear(); }

  fit() {
    this.widths.delete(this.state.table);
    this.applyWidths();
    this.widths.set(this.state.table, Array.from(this.table.tHead!.rows[0].cells, (cell) => cell.offsetWidth));
    this.applyWidths();
    this.focus();
    this.announce("Saved this page’s fit. 0 restores automatic sizing.");
  }

  private applyWidths() {
    const widths = this.widths.get(this.state.table);
    this.table.toggleAttribute("data-sized", Boolean(widths));
    this.table.style.width = widths ? `${widths.reduce((sum, width) => sum + width, 0)}px` : "";
    Array.from(this.table.tHead!.rows[0].cells).forEach((cell, i) => {
      cell.style.width = widths ? `${widths[i]}px` : "";
    });
  }
}
