import { button, element, modal } from "./controls";
import type { SampleDatabase } from "./database";
import { equal, formatRows, isBlob, preview, raw, type Result, type Row, type Value } from "./rows";

type Copy = (value: Value) => Promise<boolean>;

export function inspect(root: HTMLElement, db: SampleDatabase, result: Result, row: number, col: number, copy: Copy) {
  const { dialog, heading, body, footer } = modal(root, "detail", "Row Inspector");
  body.classList.add("demo-inspector");
  const list = element("div");
  const value = element("pre");
  value.tabIndex = 0;
  const summary = element("strong");
  const panel = element("div");
  panel.append(summary, value);
  body.append(list, panel);
  let pretty = false;
  const current = () => result.rows[row][col];
  const prev = button("P  Prev row", () => move(-1, 0));
  const next = button("N  Next row", () => move(1, 0));
  const format = button("F  Pretty JSON", () => {
    pretty = !pretty;
    draw();
  });
  const copied = element("span");
  copied.role = "status";
  const copyField = async (name: boolean) => {
    const ok = await copy(name ? result.columns[col] : current());
    copied.textContent = ok ? "Copied" : "Clipboard unavailable";
  };
  footer.append(prev, next, format, button("C  Copy raw", () => void copyField(false)), copied);
  const fields = result.columns.map((name, index) => {
    const item = button(name, () => move(0, index - col));
    list.append(item);
    return item;
  });
  const draw = () => {
    const v = current();
    const formatted = db.pretty(v);
    const mode = formatted && pretty ? "Pretty JSON"
      : v === null ? "SQL NULL" : v === "" ? "Empty text"
      : isBlob(v) ? preview(v) : typeof v === "string" ? "Raw text" : "Raw number";
    heading.textContent = `Row Inspector · ${row + 1}/${result.rows.length} loaded`;
    summary.textContent = `${mode} · ${result.columns[col]}`;
    value.textContent = formatted && pretty ? formatted : v === "" ? '""' : raw(v);
    value.scrollTop = value.scrollLeft = 0;
    prev.disabled = row === 0;
    next.disabled = row + 1 === result.rows.length;
    format.disabled = formatted === undefined;
    format.textContent = formatted && pretty ? "F  Raw JSON" : "F  Pretty JSON";
    fields.forEach((item, i) => {
      item.tabIndex = i === col ? 0 : -1;
      item.toggleAttribute("data-current", i === col);
    });
    copied.textContent = "";
  };
  function move(dr: number, dc: number) {
    row = Math.min(result.rows.length - 1, Math.max(0, row + dr));
    col = Math.min(fields.length - 1, Math.max(0, col + dc));
    draw();
    if (document.activeElement !== value) fields[col].focus();
  }
  dialog.addEventListener("keydown", (event) => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const inValue = event.target === value;
    switch (event.key.toLowerCase()) {
      case "arrowup": case "arrowdown":
        if (inValue) return;
        move(0, event.key === "ArrowUp" ? -1 : 1);
        break;
      case "[": case "]": value.scrollBy(0, (event.key === "]" ? 1 : -1) * value.clientHeight); break;
      case "n": move(1, 0); break;
      case "p": move(-1, 0); break;
      case "f": format.click(); break;
      case "c": void copyField(event.shiftKey); break;
      default: return;
    }
    event.preventDefault();
  });
  draw();
  fields[col].autofocus = true;
  dialog.showModal();
}

export function compare(root: HTMLElement, db: SampleDatabase, result: Result, a: number, b: number, offset: number, copy: Copy) {
  const { dialog, heading, body, footer } = modal(root, "compare", "Compare");
  const table = element("table");
  const header = table.createTHead().insertRow();
  for (const label of ["Column", `Row ${offset + a + 1}`, `Row ${offset + b + 1}`]) header.append(element("th", label));
  const rows = table.createTBody();
  const differences: number[] = [];
  const cells: HTMLButtonElement[] = [];
  result.columns.forEach((column, i) => {
    const row = rows.insertRow();
    const changed = !equal(result.rows[a][i], result.rows[b][i]);
    if (changed) {
      differences.push(i);
      row.dataset.changed = "";
    }
    row.append(element("th", `${changed ? "≠" : "="} ${column}`));
    for (const index of [a, b]) {
      const cell = button(preview(result.rows[index][i]), () => inspect(root, db, result, index, i, copy));
      row.insertCell().append(cell);
      cells.push(cell);
    }
  });
  heading.textContent = `Compare · ${differences.length}/${result.columns.length} different`;
  footer.textContent = "↑ ↓ ← → Choose · Enter Inspect full value · Esc Back";
  if (differences.length) {
    let side = 0;
    let field = differences[0];
    table.addEventListener("focusin", (event) => {
      const i = cells.indexOf(event.target as HTMLButtonElement);
      if (i < 0) return;
      side = i % 2;
      field = Math.floor(i / 2);
    });
    const jump = (forward: boolean) => {
      const target = forward
        ? differences.find(i => i > field) ?? differences[0]
        : differences.findLast(i => i < field) ?? differences[differences.length - 1];
      cells[2 * target + side].focus();
    };
    if (differences.length > 1) {
      footer.prepend(button("P  Prev change", () => jump(false)), button("N  Next change", () => jump(true)));
    }
    dialog.addEventListener("keydown", (event) => {
      if (event.altKey || event.ctrlKey || event.metaKey) return;
      const key = event.key.toLowerCase();
      if (key !== "n" && key !== "p") return;
      event.preventDefault();
      jump(key === "n");
    });
  }
  table.addEventListener("keydown", (event) => {
    const i = cells.indexOf(event.target as HTMLButtonElement);
    if (i < 0) return;
    const step = { ArrowDown: 2, ArrowUp: -2, ArrowLeft: -(i % 2), ArrowRight: 1 - i % 2 }[event.key];
    if (!step) return;
    event.preventDefault();
    cells[i + step]?.focus();
  });
  cells[(differences[0] ?? 0) * 2].autofocus = true;
  body.append(table);
  dialog.showModal();
}

export function copyRows(root: HTMLElement, columns: string[], rows: Row[], copy: Copy) {
  const { dialog, body, footer } = modal(root, "copy", `Copy rows · ${rows.length}`);
  const formats = ["JSON", "CSV", "Markdown"] as const;
  let index = 0;
  const preview = element("pre");
  preview.tabIndex = 0;
  const options = element("div");
  options.className = "demo-options";
  const info = element("span");
  info.role = "status";
  const submit = button("Enter  Copy", async () => {
    if (await copy(preview.textContent ?? "")) dialog.close();
    else info.textContent = "Clipboard unavailable. Select and copy the preview.";
  });
  const buttons = formats.map((format, i) => button(format, () => select(i)));
  function select(i: number) {
    index = i;
    buttons.forEach((item, j) => item.setAttribute("aria-pressed", String(j === i)));
    const text = formatRows(columns, rows, formats[i]);
    const size = new TextEncoder().encode(text).length;
    submit.disabled = size > 1024 * 1024;
    preview.textContent = submit.disabled ? "Over 1 MiB. Mark fewer rows or use CSV export." : text;
    info.textContent = `${size} bytes · ↑ ↓ Format`;
    preview.scrollTop = 0;
  }
  buttons[0].autofocus = true;
  options.append(...buttons);
  body.append(options, preview);
  footer.append(submit, info);
  select(0);
  dialog.addEventListener("keydown", (event) => {
    if (event.target === preview || (event.target as Element).closest("header")) return;
    if (event.key === "Enter") submit.click();
    else if (["ArrowDown", "ArrowRight", "ArrowUp", "ArrowLeft"].includes(event.key)) {
      const step = event.key === "ArrowDown" || event.key === "ArrowRight" ? 1 : -1;
      select((index + step + formats.length) % formats.length);
      buttons[index].focus();
    } else return;
    event.preventDefault();
  });
  dialog.showModal();
}
