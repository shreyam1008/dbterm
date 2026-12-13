import { button, element, get } from "./controls";
import type { Table } from "./database";

// The sidebar stays usable while SQLite is downloading. After startup every
// object, column, badge and row count comes from SQLite's catalog.
const initialNames = [
  "customers", "inventory", "order_notes", "orders", "payments", "products",
  "returns", "shipments", "suppliers", "warehouses", "active_orders"
];

export class Tree {
  private list: HTMLElement;
  private pins = new Set<string>();
  private expanded = "orders";
  private column = -1;
  private search = "";
  current = "orders";

  constructor(
    private root: HTMLElement,
    private catalog: () => Table[],
    private ensureCatalog: () => void,
    private open: (name: string, column: number) => void,
    private copy: (name: string) => void,
    private announce: (message: string) => void
  ) {
    this.list = get(root, "objects");
    this.render(false);
  }

  private names() {
    const tables = this.catalog();
    const names = tables.length ? tables.map((t) => t.name) : initialNames;
    return [...this.pins, ...names.filter((name) => !this.pins.has(name))];
  }

  private get table() { return this.catalog().find((t) => t.name === this.current); }

  select(name: string) {
    this.current = name;
    this.column = -1;
    this.search = "";
    this.render(false);
  }

  reset() {
    this.pins.clear();
    this.expanded = "orders";
    this.select("orders");
  }

  pin() {
    const pinned = this.pins.has(this.current);
    if (pinned) this.pins.delete(this.current);
    else this.pins.add(this.current);
    this.render(true);
    this.announce(`${pinned ? "Unpinned" : "Pinned"} ${this.current}.`);
  }

  focus() {
    if (!this.catalog().length) this.ensureCatalog();
    this.root.dataset.tree = "open";
    const selected = this.list.querySelector<HTMLElement>('[aria-current="true"]');
    selected?.focus({ preventScroll: true });
    selected?.scrollIntoView({ block: "nearest", behavior: "instant" });
  }

  private expand(name: string) {
    this.current = name;
    this.column = -1;
    this.search = "";
    this.expanded = this.expanded === name ? "" : name;
    this.render(true);
  }

  private matches() {
    return this.names().filter((name) => name.includes(this.search.toLowerCase()));
  }

  render(focus = this.list.contains(document.activeElement)) {
    const tables = this.catalog();
    const names = this.names();
    const matches = this.matches();
    const title = get(this.root, "tables-title");
    title.textContent = this.search
      ? `${this.search} · ${matches.indexOf(this.current) + 1}/${matches.length}`
      : `Tables (${tables.length ? tables.filter((t) => !t.view).length : names.length - 1})`;
    this.list.replaceChildren();
    let viewsHeading = false;
    for (const name of names) {
      const table = tables.find((t) => t.name === name);
      const open = this.expanded === name;
      if (table?.view && !viewsHeading && !this.pins.has(name)) {
        this.list.append(element("small", "─ Views ─"));
        viewsHeading = true;
      }
      const row = element("div");
      const toggle = button(open ? "▾" : "▸", () => this.expand(name));
      toggle.setAttribute("aria-label", `${open ? "Collapse" : "Expand"} ${name}`);
      toggle.setAttribute("aria-expanded", String(open));
      toggle.tabIndex = -1;
      const item = button("", () => this.open(name, -1));
      item.dataset.demoTable = name;
      item.append(element("span", (this.pins.has(name) ? "★ " : "") + name));
      if (table) item.append(element("small", String(table.count)));
      const decorate = (node: HTMLButtonElement, i: number, text: string) => {
        const current = name === this.current && this.column === i;
        node.setAttribute("aria-current", String(current));
        node.tabIndex = current ? 0 : -1;
        node.addEventListener("contextmenu", (event) => {
          event.preventDefault();
          this.copy(text);
        });
      };
      decorate(item, -1, name);
      row.toggleAttribute("data-match", Boolean(this.search) && matches.includes(name));
      row.append(toggle, item);
      this.list.append(row);
      if (!open || !table || this.search) continue;
      table.columns.forEach((col, i) => {
        const field = button("", () => this.open(name, i));
        field.dataset.demoColumn = col.name;
        const badges = [col.pk ? "PK" : "", col.fk ? "FK" : "", col.required ? "NN" : ""];
        field.append(element("span", col.name), element("em", badges.filter(Boolean).join(" ")),
          element("small", col.type.toLowerCase()));
        decorate(field, i, col.name);
        this.list.append(field);
      });
    }
    if (focus) this.focus();
  }

  handle(event: KeyboardEvent) {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const { key } = event;
    const columns = this.table?.columns ?? [];
    const search = (term: string) => {
      this.search = term;
      this.current = (term && this.matches()[0]) || this.current;
      this.column = -1;
    };
    if (key === "Enter") {
      if (this.matches().length) this.open(this.current, this.column);
      else this.announce("No matching table. Esc clears the search.");
    } else if (key === " " && !this.search) {
      event.preventDefault();
      this.pin();
      return;
    } else if (key === "ArrowRight" && !this.search) {
      if (this.expanded === this.current && columns.length) this.column = 0;
      this.expanded = this.current;
    } else if (key === "ArrowLeft") {
      if (this.column < 0) this.expanded = "";
      this.column = -1;
    } else if (key === "ArrowUp" || key === "ArrowDown") {
      const rows = this.matches().flatMap((name) => {
        const items = [{ name, column: -1 }];
        if (!this.search && name === this.expanded) {
          this.catalog().find((t) => t.name === name)?.columns.forEach((_, column) => items.push({ name, column }));
        }
        return items;
      });
      const i = rows.findIndex((row) => row.name === this.current && row.column === this.column);
      const next = rows[(i + (key === "ArrowDown" ? 1 : -1) + rows.length) % rows.length];
      if (next) {
        this.current = next.name;
        this.column = next.column;
      }
    } else if (key === "Backspace" && this.search) search(this.search.slice(0, -1));
    else if (key === "Escape" && this.search) search("");
    else if (event.shiftKey && key === "C") this.copy(columns[this.column]?.name ?? this.current);
    else if (key.length === 1) search(this.search + key);
    else return;
    event.preventDefault();
    if (key !== "Enter") this.render(true);
  }
}
