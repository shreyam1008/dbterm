import { button, element, get, modal, picker, type Choice } from "./playground/controls";
import type { Hop, SampleDatabase } from "./playground/database";
import { Editor, type RunMode } from "./playground/editor";
import { Grid, position, type Position } from "./playground/grid";
import { compare, copyRows, inspect } from "./playground/inspect";
import { browse, equal, formatRows, pageSize, preview, raw, type Browse, type Filter, type Row, type Value } from "./playground/rows";
import { Tree } from "./playground/tree";

type Panel = "tables" | "query" | "results";
type Visit = { state: Browse; cursor: Position; selected?: Row };
type Command = [label: string, shortcut: string, run: () => void];

class DbtermDemo {
  private terminal: HTMLElement;
  private tree: Tree;
  private editor: Editor;
  private grid: Grid;
  private db?: SampleDatabase;
  private pending?: Promise<SampleDatabase>;
  private cancelLazyBoot?: () => void;
  private request = 0;
  private loadingTimer = 0;
  private messageTimer = 0;
  private trail: Visit[] = [];
  private visits = new Map<string, Visit>();
  private copied?: { value: Value; localOnly: boolean };
  private commands: Record<string, Command>;

  constructor(private root: HTMLElement) {
    this.terminal = get(root, "terminal");
    const tables = () => this.db ? [...this.db.tables.values()] : [];
    this.tree = new Tree(root, tables, () => this.bootIfIdle(), (name, col) => this.open(name, col), this.copy, this.announce);
    this.editor = new Editor(root, tables, this.announce);
    this.grid = new Grid(root, () => this.db, this.announce);
    this.commands = this.createCommands();
    this.bind();
    this.armLazyBoot();
  }

  private bind() {
    const root = this.root;
    get(root, "reset").addEventListener("click", () => this.reset());
    get(root, "dismiss-error").addEventListener("click", () => {
      get(root, "empty").hidden = true;
      this.focus("query");
    });
    root.querySelectorAll<HTMLButtonElement>("[data-example]").forEach((node) => {
      node.addEventListener("click", () => this.example(node.dataset.example!));
    });
    this.terminal.addEventListener("click", (event) => {
      const action = (event.target as Element).closest<HTMLElement>("[data-action]")?.dataset.action;
      if (action === "tables" && this.root.dataset.tree === "open" && matchMedia("(max-width: 760px)").matches) {
        this.focus("results");
      } else if (action) this.command(action);
    });
    this.terminal.addEventListener("focusin", (event) => {
      const target = event.target as HTMLElement;
      const panel = target.closest<HTMLElement>("[data-demo-panel]")?.dataset.demoPanel;
      if (!panel) return;
      this.terminal.dataset.focus = panel;
      if (panel !== "tables") this.root.dataset.tree = "closed";
      if (!this.messageTimer) this.hints();
    });
    get(root, "result-table").addEventListener("dblclick", (event) => {
      const target = event.target as HTMLElement;
      if (target.hasAttribute("data-demo-header")) this.sort();
      else if (target.hasAttribute("data-demo-cell")) this.inspect();
    });
    get(root, "result-table").addEventListener("contextmenu", (event) => {
      const cell = (event.target as Element).closest<HTMLElement>("[data-row]");
      if (!cell) return;
      event.preventDefault();
      this.grid.select(Number(cell.dataset.row), Number(cell.dataset.column));
      this.copyCell(this.grid.row < 0);
    });
    root.addEventListener("click", (event) => {
      const target = event.target as HTMLElement;
      if (target instanceof HTMLDialogElement) target.close();
      if (target.closest("[data-close]")) target.closest("dialog")?.close();
    });
    root.addEventListener("keydown", (event) => this.onKey(event));
    get<HTMLFormElement>(root, "find-form").addEventListener("submit", (event) => {
      event.preventDefault();
      const dialog = get<HTMLDialogElement>(root, "find-dialog");
      this.grid.find = dialog.querySelector("input")!.value;
      dialog.close();
      this.focus("results");
      if (this.grid.find) this.grid.findNext();
      else {
        this.grid.select(this.grid.row, this.grid.col);
        this.announce("Search cleared.");
      }
    });
    this.bindFilter();
  }

  private createCommands(): Record<string, Command> {
    return {
      related: ["Explore related rows · foreign keys", "F", () => this.related()],
      back: ["Back one relationship", "Backspace", () => this.back()],
      inspect: ["Row Inspector", "Enter", () => this.inspect()],
      find: ["Find in loaded cells", "Ctrl+F", () => this.find()],
      filter: ["Filter selected column", "/", () => this.filter()],
      paste: ["Filter from clipboard", "V", () => void this.paste()],
      clear: ["Clear filters", "Esc", () => this.apply([])],
      sort: ["Sort selected column", "S", () => this.sort()],
      fit: ["Save fitted column widths", "A", () => this.grid.fit()],
      mark: ["Mark or unmark row", "Space", () => this.grid.mark()],
      markAll: ["Mark the loaded page", "Alt+A", () => this.grid.mark("all")],
      unmark: ["Clear marks", "Alt+C", () => this.grid.mark("none")],
      compare: ["Compare rows", "D", () => this.compare()],
      copy: ["Copy selected cell", "C", () => this.copyCell(false)],
      copyRows: ["Copy rows as JSON, CSV or Markdown", "Y", () => this.copyRows()],
      export: ["Export CSV", "Alt+E", () => this.export()],
      previous: ["Previous page", "PgUp", () => this.page(-1)],
      next: ["Next page", "PgDn", () => this.page(1)],
      refresh: ["Refresh table", "F5", () => this.refresh()],
      expand: ["Expand or restore Results", "Alt+F", () => this.expand()],
      tables: ["Focus Tables", "Alt+T", () => this.focus("tables")],
      query: ["Focus Query", "Alt+Q", () => this.focus("query")],
      results: ["Focus Results", "Alt+R", () => this.focus("results")],
      schema: ["Show table schema and indexes", "Alt+M", () => this.schema()],
      pin: ["Pin or unpin table", "Space in Tables", () => this.tree.pin()],
      run: ["Run current SQL", "Enter in Query", () => this.run("run")],
      selection: ["Run selected SQL", "F6", () => this.run("selection")],
      plan: ["Explain query plan", "F7", () => this.run("plan")],
      new: ["New SQL draft", "F2", () => this.editor.add()],
      close: ["Close SQL draft", "F4", () => this.editor.close()],
      favorite: ["Save or remove favorite SQL", "F8", () => this.editor.favorite()],
      history: ["Favorites & query history", "Alt+Y", () => this.editor.showHistory()],
      suggest: ["Suggest SQL", "Ctrl+Space", () => { this.focus("query"); this.editor.suggest(); }],
      help: ["Browser shortcuts", "Alt+H", () => get<HTMLDialogElement>(this.root, "help-dialog").showModal()]
    };
  }

  private command(action: string) {
    if (action === "palette") return this.palette();
    if (action === "cancel") return this.cancel();
    const run = this.commands[action]?.[2];
    if (!run) return;
    if (["run", "plan", "selection"].includes(action)) return run();
    if (["tables", "query", "results", "expand", "help", "pin", "new", "close", "history", "favorite"].includes(action)) {
      if (action !== "expand" && !["results", "help"].includes(action)) this.setExpanded(false);
      run();
    } else this.ready(run);
  }

  private palette() {
    const choices: Choice[] = [];
    for (const [id, [label, detail]] of Object.entries(this.commands)) {
      choices.push({ label, detail, run: () => this.command(id) });
    }
    const catalog = () => {
      const matches = [...choices];
      for (const table of this.db?.tables.values() ?? []) {
        matches.push({ label: table.name, detail: table.view ? "View" : "Table", run: () => this.open(table.name) });
        table.columns.forEach((column, i) => matches.push({
          label: `${table.name}.${column.name}`, detail: `Column · ${column.type}`,
          run: () => this.open(table.name, i)
        }));
      }
      for (const entry of this.editor.saved()) {
        matches.push({ ...entry, run: () => { this.setExpanded(false); entry.run?.(); } });
      }
      return matches;
    };
    const update = picker(this.root, "palette", "Command & Object Palette", catalog(), {
      search: "Search commands, tables, columns and SQL…"
    });
    if (!this.db) this.ready(() => update(catalog()));
  }

  private armLazyBoot() {
    if (!window.IntersectionObserver) return this.ready();
    let timer = 0;
    const open = () => { if (this.cancelLazyBoot) this.ready(); };
    const afterScroll = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(open, 120);
    };
    const clear = () => {
      window.clearTimeout(timer);
      window.removeEventListener("scroll", afterScroll);
    };
    const observer = new IntersectionObserver((entries) => {
      clear();
      if (!this.cancelLazyBoot || entries[entries.length - 1].intersectionRatio < 0.05) return;
      if (location.hash === "#playground") return open();
      window.addEventListener("scroll", afterScroll, { passive: true });
      afterScroll();
    }, { threshold: 0.05 });
    this.cancelLazyBoot = () => {
      observer.disconnect();
      clear();
      this.cancelLazyBoot = undefined;
    };
    observer.observe(get(this.root, "workspace"));
  }

  // Only startup is asynchronous. An explicit request supersedes the default
  // view. Resolve the engine once, including across cancels and sample resets.
  private ready(action?: () => void) {
    this.cancelLazyBoot?.();
    const id = ++this.request;
    const render = () => {
      if (id !== this.request) return;
      this.loading(false);
      try {
        if (!this.grid.result.columns.length) {
          const waiting = document.activeElement === this.root.querySelector('[data-demo-panel="results"]');
          this.show(browse("orders"), position(0, 1), false);
          if (waiting) this.grid.focus();
        }
        action?.();
      } catch (error) {
        this.error(error);
      }
    };
    if (this.db) return render();
    this.loading(true);
    this.pending ??= import("./playground/database").then(({ openSample }) => openSample()).then((db) => {
      this.db = db;
      const badge = get(this.root, "engine");
      badge.dataset.state = "ready";
      badge.title = `SQLite ${db.version} · in memory`;
      this.tree.render();
      return db;
    });
    void this.pending.then(render, (error) => {
      this.pending = undefined;
      if (id !== this.request) return;
      this.loading(false);
      get(this.root, "engine").dataset.state = "error";
      this.error(error);
    });
  }

  private loading(active: boolean) {
    if (this.root.getAttribute("aria-busy") === String(active)) return;
    this.root.setAttribute("aria-busy", String(active));
    window.clearTimeout(this.loadingTimer);
    const overlay = get(this.root, "loading");
    if (active) {
      get(this.root, "engine").dataset.state = "loading";
      this.loadingTimer = window.setTimeout(() => { overlay.hidden = false; }, 120);
    } else overlay.hidden = true;
  }

  private cancel() {
    this.request++;
    this.loading(false);
    get(this.root, "engine").dataset.state = "idle";
    const message = "Opening cancelled. Select a table or run a query to retry.";
    get(this.root, "empty-message").textContent = message;
    this.announce(message);
  }

  private error(error: unknown) {
    const message = error instanceof Error ? error.message : "SQLite could not complete the request.";
    const empty = get(this.root, "empty");
    empty.hidden = false;
    empty.dataset.state = "error";
    get(this.root, "empty-title").textContent = this.db ? "Query error · previous results below" : "Could not load SQLite";
    get(this.root, "dismiss-error").hidden = !this.grid.result.columns.length;
    get(this.root, "empty-message").textContent = message;
    this.announce(message.slice(0, 150));
  }

  private reset() {
    this.ready(() => {
      this.trail = [];
      this.visits.clear();
      this.copied = undefined;
      this.editor.reset();
      this.tree.reset();
      this.grid.resetWidths();
      this.setExpanded(false);
      this.show(browse("orders"), position(0, 1));
      this.announce("Sample reset. F opens the customer relationship.");
    });
  }

  private example(name: string) {
    this.ready(() => {
      if (name === "query") {
        this.setExpanded(false);
        this.editor.load("SELECT id, item, total FROM orders WHERE customer_id = 201;");
        this.announce("Enter runs the query · F7 shows the index SQLite uses.");
        return;
      }
      const table = name === "json" ? "shipments" : "orders";
      const col = name === "json" ? "metadata" : name === "related" ? "customer_id" : "id";
      const index = this.db!.tables.get(table)!.columns.findIndex((c) => c.name === col);
      const cursor = position(name === "compare" ? 1 : 0, index);
      if (name === "compare") cursor.marks = [0];
      this.show(browse(table), cursor, true, []);
      if (name === "related") this.related();
      if (name === "compare") this.compare();
      if (name === "json") this.inspect();
    });
  }

  private remember(): Visit {
    const visit = { state: this.grid.state, cursor: this.grid.snapshot(), selected: this.grid.result.rows[this.grid.row] };
    if (visit.state.table) this.visits.set(visit.state.table, visit);
    return visit;
  }

  private open(name: string, col = -1) {
    this.ready(() => {
      if (col >= 0 && this.grid.state.table === name) {
        this.grid.select(-1, col);
        return;
      }
      this.remember();
      const visit = this.visits.get(name);
      const cursor = col >= 0 ? position(-1, col) : position(visit?.cursor.row, visit?.cursor.col);
      // The terminal resets sorting and pagination on a sidebar open. Prefer
      // the remembered record if it still appears on the first page.
      this.show(browse(name, visit?.state.filters), cursor, true, [], col < 0 ? visit?.selected : undefined);
    });
  }

  private show(state: Browse, cursor = position(), focus = true, trail = this.trail, selected?: Row) {
    // Fetch before committing the path, cursor, or filters. A failed hop
    // must leave both the displayed rows and the return stack intact.
    const result = this.db!.page(state);
    if (selected) {
      const index = result.rows.findIndex((row) => row.every((v, i) => equal(v, selected[i])));
      if (index !== -1) cursor.row = index;
    }
    this.trail = trail;
    if (focus) this.tree.select(state.table);
    this.renderPath(state.table);
    this.grid.show(result, state, cursor, state.table);
    if (focus) this.grid.focus(cursor.top !== 0 || cursor.left !== 0);
  }

  private path(table = this.grid.state.table) {
    return [...this.trail.map((v) => v.state.table), table].join(" → ");
  }

  private renderPath(table: string) {
    const path = get(this.root, "path");
    const empty = this.trail.length === 0;
    path.hidden = empty;
    get<HTMLButtonElement>(this.root, "back").disabled = empty;
    path.replaceChildren();
    if (empty) return;
    this.trail.forEach((visit, i) => {
      const name = visit.state.table;
      const row = visit.state.page * pageSize + visit.cursor.row + 1;
      path.append(button(name, () => this.back(i), `Return to ${name} · row ${row}`), " → ");
    });
    path.append(element("strong", table));
    path.scrollLeft = path.scrollWidth;
  }

  private related(sameValue = false) {
    const { state, result, column, value, row } = this.grid;
    if (!state.table || value === undefined) return this.announce("Select a table data cell to explore relationships.");
    if (value === null) return this.announce("NULL has no related row.");
    const hops = sameValue ? this.db!.sameValue(state.table, column, value)
      : this.db!.related(state.table, column, result.rows[row]);
    const otherKeys: Choice[] = [];
    if (!sameValue && !hops.some((hop) => hop.target)) {
      // The next key might be off screen, particularly in shipments on a
      // phone. Name the actual columns and let the user select one directly.
      result.columns.forEach((name, col) => {
        if (name === column || result.rows[row][col] === null || !this.db!.links(state.table, name).length) return;
        otherKeys.push({
          label: name, detail: `Explore ${state.table}.${name}`,
          run: () => { this.grid.select(row, col); this.related(); }
        });
      });
    }
    const choice = ({ label, detail, target }: Hop) => ({
      label, detail, run: target ? () => this.ready(() => {
        this.show(target, position(), true, [...this.trail, this.remember()]);
        const keys = this.grid.result.columns.filter((name) => this.db!.links(target.table, name).length);
        this.announce(this.grid.result.rows.length && keys.length
          ? `F Related on ${keys.join(", ")} · Backspace returns`
          : "Backspace returns one hop.");
      }) : undefined
    });
    const name = sameValue ? "Same Value" : "Related Data";
    picker(this.root, sameValue ? "matches" : "related", `${name} · ${state.table}.${column} = ${preview(value)}`,
      hops.map(choice), {
        path: sameValue ? "Same name and value only · not a declared key" : this.trail.length ? this.path() : undefined,
        sameValue: sameValue ? undefined : () => this.related(true), otherKeys,
        empty: sameValue ? "No exact matches." : "No declared relationships for this column. Try V to match the value."
      });
  }

  private back(index = this.trail.length - 1) {
    const prior = this.trail[index];
    if (!prior) return this.announce("Follow a relationship with F first.");
    this.remember();
    this.show(prior.state, prior.cursor, true, this.trail.slice(0, index));
  }

  private page(step: number) {
    const { state, result, col } = this.grid;
    if (!state.table) return this.announce("Use LIMIT and OFFSET in your SQL to read another page.");
    const last = Math.max(0, Math.ceil(result.total / pageSize) - 1);
    const page = Math.max(0, Math.min(last, state.page + step));
    if (page !== state.page) this.show({ ...state, page }, position(0, col));
    else this.focus("results");
  }

  private refresh() {
    if (this.grid.state.table) this.show(this.grid.state, this.grid.snapshot());
    else this.announce("Use Enter in Query to run SQL again.");
  }

  private sort() {
    const { state, col } = this.grid;
    const sorted = { ...state, sort: col, ascending: state.sort !== col || !state.ascending, page: 0 };
    if (state.table) this.show(sorted, position(0, col));
    else this.grid.sortQuery(sorted);
  }

  private run(mode: RunMode) {
    // Capture at keydown: SQLite may still be downloading while the user
    // changes the selection, edits the draft or switches to a new one.
    const sql = this.editor.sql(mode);
    const label = this.editor.label;
    const draft = this.editor.active;
    this.ready(() => {
      if (!draft.isConnected) return;
      const active = draft === this.editor.active && this.root.contains(document.activeElement);
      if (active && this.terminal.dataset.focus === "query") draft.focus({ preventScroll: true });
      const result = this.db!.query(sql, mode);
      this.remember();
      this.trail = [];
      this.renderPath("");
      this.grid.show(result, browse(""), position(), `${label}${mode === "plan" ? " · Query plan" : ""}`);
      if (mode !== "plan") this.editor.remember(sql);
      if (active) this.focus("results");
      if (result.truncated) this.announce("More available · only loaded rows are shown. Refine the query to see more.");
    });
  }

  private schema() {
    const name = this.tree.current;
    const { dialog, body, footer } = modal(this.root, "schema", `Schema · ${name}`);
    body.append(element("pre", this.db!.schema(name)));
    footer.textContent = "Declared keys: source → target · Esc Back";
    dialog.showModal();
  }

  private find() {
    const dialog = get<HTMLDialogElement>(this.root, "find-dialog");
    const input = dialog.querySelector("input")!;
    input.value = this.grid.find;
    dialog.showModal();
    input.select();
  }

  private inspect() {
    const { result, row, col } = this.grid;
    if (!result.rows[row]) return this.announce("Select a data row to inspect.");
    inspect(this.root, this.db!, result, row, col, this.copy);
  }

  private compare() {
    const { marked, row, result } = this.grid;
    if (marked.length === 1 && row >= 0 && marked[0] !== row) marked.push(row);
    if (marked.length !== 2) return this.announce("Mark one row with Space, move to another and press D.");
    compare(this.root, this.db!, result, marked[0], marked[1], this.grid.state.page * pageSize, this.copy);
  }

  private copy = async (value: Value) => {
    const copy = { value, localOnly: true };
    this.copied = copy;
    try {
      await navigator.clipboard.writeText(raw(value));
      copy.localOnly = false;
      this.announce("Copied to clipboard.");
      return true;
    } catch {
      this.announce("Clipboard unavailable. V can still use the last value copied here.");
      return false;
    }
  };

  private copyCell(header: boolean) {
    const v = header ? this.grid.column : this.grid.value;
    if (v !== undefined) void this.copy(v);
  }

  private copyRows() {
    const { marked, row, result } = this.grid;
    if (!marked.length && row >= 0) marked.push(row);
    if (!marked.length) return this.announce("Choose a data row first.");
    copyRows(this.root, result.columns, marked.map((i) => result.rows[i]), this.copy);
  }

  private export() {
    const { result, state, marked } = this.grid;
    const download = (rows: Row[]) => {
      const blob = new Blob([formatRows(result.columns, rows, "CSV")], { type: "text/csv;charset=utf-8" });
      const link = element("a");
      link.href = URL.createObjectURL(blob);
      link.download = `dbterm-${state.table || "query"}.csv`;
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(link.href), 1000);
      this.announce(`Exported ${rows.length} rows as CSV.`);
    };
    const choices: Choice[] = [];
    if (marked.length) choices.push({
      label: `Marked rows · ${marked.length}`, run: () => download(marked.map((i) => result.rows[i]))
    });
    choices.push({ label: `Loaded page · ${result.rows.length}`, run: () => download(result.rows) });
    if (state.table) choices.push({
      label: `All matching rows · ${result.total}`, detail: this.grid.filterLabel || state.table,
      run: () => download(this.db!.page(state, true).rows)
    });
    picker(this.root, "export", "Export CSV", choices);
  }

  private filter() {
    const { state, col, result, filterLabel } = this.grid;
    if (!state.table) return this.announce("Column filters are available when browsing a table.");
    const dialog = get<HTMLDialogElement>(this.root, "filter-dialog");
    const column = get<HTMLSelectElement>(dialog, "filter-column");
    column.replaceChildren(...result.columns.map((name) => new Option(name, name)));
    column.selectedIndex = col;
    column.dispatchEvent(new Event("change"));
    get(dialog, "active-filters").textContent = `Active: ${filterLabel || "none"}`;
    dialog.showModal();
    const input = get<HTMLInputElement>(dialog, "filter-value");
    if (input.disabled) get(dialog, "filter-operator").focus();
    else input.select();
  }

  private bindFilter() {
    const dialog = get<HTMLDialogElement>(this.root, "filter-dialog");
    const column = get<HTMLSelectElement>(dialog, "filter-column");
    const operator = get<HTMLSelectElement>(dialog, "filter-operator");
    const value = get<HTMLInputElement>(dialog, "filter-value");
    const update = () => { value.disabled = operator.value.startsWith("IS"); };
    operator.addEventListener("change", update);
    column.addEventListener("change", () => {
      const f = this.grid.state.filters.findLast((f) => f.column === column.value);
      operator.value = f?.operator ?? "=";
      value.value = f && !f.operator.startsWith("IS") ? raw(f.value) : "";
      update();
    });
    get(dialog, "filter-form").addEventListener("submit", (event) => {
      event.preventDefault();
      const action = ((event as SubmitEvent).submitter as HTMLButtonElement)?.value;
      const filter = { column: column.value, operator: operator.value as Filter["operator"], value: value.value };
      dialog.close();
      switch (action) {
        case "paste": void this.paste(filter.column, filter.operator); break;
        case "clear": this.apply([]); break;
        case "undo": this.apply(this.grid.state.filters.slice(0, -1)); break;
        default: this.addFilter(filter, action === "add");
      }
    });
  }

  private async paste(column = this.grid.column, operator: Filter["operator"] = "=") {
    const state = this.grid.state;
    if (!state.table) return this.announce("Open a table to filter from the clipboard.");
    if (operator.startsWith("IS")) return this.addFilter({ column, operator, value: null }, false);
    const copy = this.copied;
    let value = copy?.value;
    if (!copy?.localOnly) {
      try {
        const clipboard = await navigator.clipboard.readText();
        if (value === undefined || clipboard !== raw(value)) value = clipboard;
      } catch { /* The last local copy works without clipboard permissions. */ }
    }
    if (this.grid.state !== state || this.copied !== copy) return;
    if (value === undefined) return this.announce("Copy a cell with C first.");
    if (copy && value !== copy.value) this.copied = undefined;
    if (value === null && operator === "=") operator = "IS NULL";
    else if (value === null && operator === "!=") operator = "IS NOT NULL";
    else if (value === null) value = "NULL";
    this.addFilter({ column, operator, value }, false);
  }

  private addFilter(filter: Filter, append: boolean) {
    const filters = [...this.grid.state.filters];
    // Like the terminal, update the most recent matching operator first,
    // so editing an upper bound leaves a lower bound in place.
    let index = filters.findLastIndex((f) => f.column === filter.column && f.operator === filter.operator);
    if (index < 0) index = filters.findLastIndex((f) => f.column === filter.column);
    if (index < 0 || append) filters.push(filter);
    else filters[index] = filter;
    this.apply(filters, this.grid.result.columns.indexOf(filter.column));
  }

  private apply(filters: Filter[], col = this.grid.col) {
    if (!this.grid.state.table) return;
    if (filters.length > 32) return this.announce("This demo supports 32 filters at once.");
    this.ready(() => this.show({ ...this.grid.state, filters, page: 0 }, position(0, col)));
  }

  private focus(panel: Panel) {
    if (panel !== "results") this.setExpanded(false);
    if (panel === "query") this.editor.active.focus();
    if (panel === "tables") this.tree.focus();
    if (panel === "results") this.grid.focus();
    this.bootIfIdle();
  }

  private bootIfIdle() {
    if (!this.grid.result.columns.length && this.root.getAttribute("aria-busy") !== "true") this.ready();
  }

  private setExpanded(expanded: boolean) {
    this.root.dataset.fullscreen = String(expanded);
    get(this.root, "expand").textContent = expanded ? "Restore" : "Expand";
  }

  private expand() {
    this.setExpanded(this.root.dataset.fullscreen !== "true");
    this.focus("results");
  }

  private onKey(event: KeyboardEvent) {
    if (event.defaultPrevented || event.isComposing || !event.key) return;
    const target = event.target as HTMLElement;
    let key = event.key.toLowerCase();
    const ctrl = event.ctrlKey || event.metaKey;
    if (ctrl && (event.altKey || event.shiftKey)) return;
    if (event.altKey && !/^[a-z]$/.test(key) && /^Key[A-Z]$/.test(event.code)) {
      // Option can produce a character or dead key on macOS. Preserve
      // text entry in editable fields; use the physical key elsewhere.
      if (target.matches("textarea,input,select")) return;
      key = event.code.slice(3).toLowerCase();
    }
    if (document.querySelector("dialog[open]")) {
      const dialog = target.closest("dialog");
      if ((ctrl && key === "p" && dialog?.hasAttribute("data-demo-palette-dialog")) ||
          (event.altKey && key === "h" && dialog?.hasAttribute("data-demo-help-dialog"))) {
        event.preventDefault();
        dialog.close();
      }
      return;
    }
    const cancelKey = key === "escape" ||
      (ctrl && key === "c" && target !== this.editor.active && window.getSelection()?.isCollapsed);
    if (this.root.getAttribute("aria-busy") === "true" && cancelKey) {
      event.preventDefault();
      this.cancel();
      return;
    }
    this.editor.handleKeys(event);
    if (event.defaultPrevented) return;
    const alt: Record<string, string> = {
      t: "tables", q: "query", r: "results", f: "expand", h: "help", e: "export", y: "history", m: "schema"
    };
    if (event.altKey && alt[key]) {
      event.preventDefault();
      this.command(alt[key]);
      return;
    }
    if (ctrl && key === "p") {
      event.preventDefault();
      this.palette();
      return;
    }
    if (target === this.root && key === "f" && !ctrl && !event.altKey) {
      event.preventDefault();
      this.focus("results");
      this.command("related");
      return;
    }
    if (!this.terminal.contains(target)) return;
    const panel = this.terminal.dataset.focus as Panel;
    const nativeButton = target.closest("[data-action],[data-demo-path],[data-demo-drafts],[data-demo-dismiss-error]");
    if (nativeButton && ["enter", " ", "tab"].includes(key)) return;
    if (event.key === "Tab" && !ctrl && !event.altKey) {
      event.preventDefault();
      const panels: Panel[] = ["tables", "query", "results"];
      this.focus(panels[(panels.indexOf(panel) + (event.shiftKey ? 2 : 1)) % 3]);
      return;
    }
    if (panel === "tables") {
      this.tree.handle(event);
      if (!event.defaultPrevented && key === "escape") {
        event.preventDefault();
        this.root.dataset.tree = "closed";
        this.root.querySelector<HTMLAnchorElement>(".demo-aftercare a")?.focus();
      }
      return;
    }
    if (panel === "query") {
      if (event.altKey || ctrl) return;
      if (key === "escape" && !get(this.root, "empty").hidden && this.grid.result.columns.length) {
        get(this.root, "empty").hidden = true;
      } else if (key === "escape") this.focus("tables");
      else if (key === "enter" && !event.shiftKey) this.command("run");
      else if (key === "f2") this.editor.add();
      else if (key === "f3") this.editor.cycle(event.shiftKey ? -1 : 1);
      else if (key === "f4") this.editor.close();
      else if (key === "f6") this.command("selection");
      else if (key === "f7") this.command("plan");
      else if (key === "f8") this.editor.favorite();
      else return;
      event.preventDefault();
      return;
    }
    const grid = this.grid;
    if (ctrl || event.altKey) {
      if (ctrl && key === "f") this.command("find");
      else if (event.altKey && key === "a") this.command("markAll");
      else if (event.altKey && key === "c") this.command("unmark");
      else return;
    } else if (key === "escape") {
      if (!get(this.root, "empty").hidden && grid.result.columns.length) get(this.root, "empty").hidden = true;
      else if (this.root.dataset.fullscreen === "true") this.expand();
      else if (grid.state.filters.length) this.apply([]);
      else this.focus("tables");
    } else if (key === "backspace") this.back();
    else if (key === "arrowup") grid.select(grid.row - 1, grid.col);
    else if (key === "arrowdown") grid.select(grid.row + 1, grid.col);
    else if (key === "arrowleft") grid.select(grid.row, grid.col - 1);
    else if (key === "arrowright") grid.select(grid.row, grid.col + 1);
    else if (key === "enter" && grid.row < 0) grid.select(0, grid.col);
    else if (key === "c" && event.shiftKey) this.copyCell(true);
    else if (grid.row < 0 && /^[a-z_]$/.test(key)) grid.jumpToColumn(key);
    else if (key === "n") grid.findNext(event.shiftKey ? -1 : 1);
    else if (key === "home" || key === "end") this.page(key === "home" ? -Infinity : Infinity);
    else if (["+", "-", "0", ">", "<"].includes(key)) {
      grid.resize(key === "0" ? 0 : key === "+" || key === ">" ? 16 : -16, key === ">" || key === "<");
    } else {
      const actions: Record<string, string> = {
        f: "related", enter: "inspect", c: "copy", v: "paste", "/": "filter", " ": "mark",
        s: "sort", a: "fit", d: "compare", y: "copyRows", f5: "refresh", "]": "next", "[": "previous",
        pagedown: "next", pageup: "previous"
      };
      if (!actions[key]) return;
      this.command(actions[key]);
    }
    event.preventDefault();
  }

  private announce = (message: string) => {
    window.clearTimeout(this.messageTimer);
    get(this.root, "status").textContent = message;
    this.messageTimer = window.setTimeout(() => {
      this.messageTimer = 0;
      this.hints();
    }, 3500);
  };

  private hints() {
    const panel = this.terminal.dataset.focus;
    get(this.root, "status").textContent = panel === "query"
      ? "Enter Run · Shift+Enter Newline · F2 New · F6 Selection · F8 Favorite · Esc Tables"
      : panel === "tables" ? "Type to find · ← → Schema · Space Pin · Enter Open · Esc Leave"
      : this.trail.length ? "F Related · Backspace Return · Esc Clear filters · C Copy · V Filter by clipboard"
      : "↑ ↓ ← → Move · F Related · C Copy · V Filter by clipboard · Esc Tables";
  }
}

export const mountInteractiveDemo = (root: HTMLElement): void => {
  if (root.dataset.demoMounted === "true") return;
  root.dataset.demoMounted = "true";
  new DbtermDemo(root);
};
