import { button, get, picker, type Choice } from "./controls";
import type { Table } from "./database";

export type RunMode = "run" | "selection" | "plan";

const keywords = [
  "SELECT", "SELECT * FROM", "FROM", "WHERE", "ORDER BY", "GROUP BY", "HAVING", "JOIN", "LEFT JOIN",
  "LIMIT", "OFFSET", "DISTINCT", "DESC", "ASC", "AS", "IS NOT NULL", "COUNT(*)", "SUM(", "AVG(", "WITH"
];

export class Editor {
  private readonly tabs: HTMLElement;
  private readonly suggestions: HTMLElement;
  private drafts: HTMLTextAreaElement[];
  private lastId = 1;
  private favorites: string[] = [];
  private history: string[] = [];
  private suggestion = 0;
  active: HTMLTextAreaElement;

  constructor(
    private root: HTMLElement,
    private catalog: () => Table[],
    private announce: (message: string) => void
  ) {
    this.tabs = get(root, "drafts");
    this.suggestions = get(root, "suggestions");
    this.active = get(root, "editor");
    this.active.dataset.id = "1";
    this.drafts = [this.active];
    this.render();
    get(root, "inputs").addEventListener("input", () => {
      this.updateFavorite();
      this.suggest(false);
    });
    get(root, "inputs").addEventListener("focusout", () => this.dismiss());
    this.suggestions.addEventListener("mousedown", (event) => event.preventDefault());
    get(root, "inputs").addEventListener("click", () => this.dismiss());
  }

  get label() { return `SQL ${this.active.dataset.id}`; }

  private updateFavorite() {
    const tab = this.tabs.querySelector('[aria-pressed="true"]')!;
    tab.textContent = this.label + (this.favorites.includes(this.active.value) ? " ★" : "");
  }

  reset() {
    for (const draft of this.drafts.slice(1)) draft.remove();
    this.active = this.drafts[0];
    this.active.value = "";
    this.active.dataset.id = "1";
    this.lastId = 1;
    this.drafts = [this.active];
    this.favorites = [];
    this.history = [];
    this.render();
  }

  private render() {
    this.dismiss();
    this.tabs.replaceChildren();
    this.drafts.forEach((draft) => {
      const current = draft === this.active;
      draft.hidden = !current;
      draft.toggleAttribute("data-demo-editor", current);
      const tab = button(`SQL ${draft.dataset.id}`, () => this.activate(draft));
      tab.setAttribute("aria-pressed", String(current));
      if (this.favorites.includes(draft.value)) tab.append(" ★");
      this.tabs.append(tab);
    });
    const selected = this.tabs.querySelector<HTMLElement>('[aria-pressed="true"]')!;
    this.tabs.scrollLeft = selected.offsetLeft - this.tabs.offsetLeft;
  }

  private activate(draft: HTMLTextAreaElement) {
    this.active = draft;
    this.render();
    this.active.focus();
  }

  add(value = "") {
    if (this.drafts.length === 8) return this.announce("Eight drafts open. Close one with F4 first.");
    // Keep the native selection, scroll and undo stack on the original element.
    const draft = this.active.cloneNode(false) as HTMLTextAreaElement;
    draft.dataset.id = String(++this.lastId);
    draft.value = value;
    this.drafts.push(draft);
    get(this.root, "inputs").append(draft);
    this.activate(draft);
  }

  cycle(step: number) {
    const size = this.drafts.length;
    this.activate(this.drafts[(this.drafts.indexOf(this.active) + step + size) % size]);
  }

  close() {
    const close = () => {
      if (this.drafts.length === 1) {
        this.active.value = "";
        this.activate(this.active);
        return;
      }
      const i = this.drafts.indexOf(this.active);
      this.drafts.splice(i, 1);
      this.active.remove();
      this.activate(this.drafts[Math.max(i - 1, 0)]);
    };
    if (!this.active.value) return close();
    picker(this.root, "discard", `Close ${this.label}?`, [
      { label: "Keep editing", run: () => this.active.focus() },
      { label: "Discard draft", run: close }
    ]);
  }

  load(sql: string) {
    const existing = this.drafts.find((draft) => draft.value === sql);
    if (existing) return this.activate(existing);
    if (this.active.value.length) return this.add(sql);
    this.active.value = sql;
    this.activate(this.active);
  }

  sql(mode: RunMode) {
    const { selectionStart, selectionEnd, value } = this.active;
    return mode === "run" || (mode === "plan" && selectionStart === selectionEnd)
      ? value : value.slice(selectionStart, selectionEnd);
  }

  remember(sql: string) {
    this.history = [sql, ...this.history.filter((entry) => entry !== sql)].slice(0, 50);
  }

  favorite() {
    const sql = this.active.value;
    if (!sql.trim()) return this.announce("Type SQL before saving a favorite.");
    if (this.favorites.includes(sql)) {
      this.favorites = this.favorites.filter((item) => item !== sql);
      this.announce("Favorite removed.");
    } else {
      if (sql.length > 4000 || this.favorites.length >= 50) {
        return this.announce("This demo keeps 50 favorites of up to 4,000 characters each.");
      }
      this.favorites.unshift(sql);
      this.announce("Favorite saved for this visit. Alt+Y to recall.");
    }
    this.render();
  }

  saved(): Choice[] {
    const recent = this.history.filter((sql) => !this.favorites.includes(sql));
    return [...this.favorites, ...recent].map((sql) => ({
      label: sql, detail: this.favorites.includes(sql) ? "★ Favorite" : "Recent SQL", run: () => this.load(sql)
    }));
  }

  showHistory() {
    picker(this.root, "history", "Favorites & recent SQL · Enter loads without running", this.saved(), {
      empty: "Run a query or save a favorite with F8 to see it here."
    });
  }

  dismiss() {
    this.suggestions.hidden = true;
    this.suggestions.replaceChildren();
  }

  suggest(manual = true) {
    this.dismiss();
    const editor = this.active;
    const end = editor.selectionStart;
    const before = editor.value.slice(0, end);
    const prefix = before.match(/\w+$/)?.[0] ?? "";
    if (!manual && (prefix.length < 2 || end !== editor.value.length)) return;
    const tables = this.catalog();
    const names = tables.map((table) => table.name).sort((a, b) => a.length - b.length);
    const columns = tables.flatMap((table) => table.columns.map((col) => col.name));
    const templates = !before.trim() ? [
      "SELECT * FROM orders WHERE customer_id = 201;",
      "SELECT status, count(*) AS orders, sum(total) AS sales FROM orders GROUP BY status;"
    ] : [];
    const matches = [...new Set([...templates, ...names, ...columns, ...keywords])]
      .filter((text) => text.toLowerCase().startsWith(prefix.toLowerCase()) && text.toLowerCase() !== prefix.toLowerCase())
      .slice(0, 8);
    if (!matches.length) return;
    this.suggestion = 0;
    matches.forEach((text, i) => {
      const option = button(text, () => {
        editor.setRangeText(text, end - prefix.length, end, "end");
        this.updateFavorite();
        this.dismiss();
        editor.focus();
      });
      option.toggleAttribute("data-current", i === 0);
      this.suggestions.append(option);
    });
    this.suggestions.hidden = false;
  }

  handleKeys(event: KeyboardEvent) {
    if (event.target !== this.active) return;
    const plain = !event.altKey && !event.metaKey && !event.ctrlKey && !event.shiftKey;
    const control = event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey;
    if (control && event.code === "Space") {
      event.preventDefault();
      this.suggest();
      return;
    }
    if (event.altKey && event.key === "Enter") {
      event.preventDefault();
      this.dismiss();
      this.active.setRangeText("\n", this.active.selectionStart, this.active.selectionEnd, "end");
      this.updateFavorite();
      return;
    }
    if (this.suggestions.hidden) return;
    if (["Shift", "Control", "Alt", "Meta", "CapsLock"].includes(event.key)) return;
    const options = Array.from(this.suggestions.querySelectorAll("button"));
    const current = options[this.suggestion];
    const key = event.key.toLowerCase();
    if ((plain && (event.key === "ArrowDown" || event.key === "ArrowUp")) ||
        (control && ["p", "n"].includes(key))) {
      const delta = event.key === "ArrowDown" || key === "n" ? 1 : -1;
      current.removeAttribute("data-current");
      this.suggestion = (this.suggestion + delta + options.length) % options.length;
      options[this.suggestion].dataset.current = "";
    } else if (plain && (event.key === "Enter" || event.key === "Tab")) {
      current.click();
    } else if (event.key === "Escape") this.dismiss();
    else {
      this.dismiss();
      return;
    }
    event.preventDefault();
  }
}
