export function get<T extends HTMLElement = HTMLElement>(root: ParentNode, name: string): T {
  const node = root.querySelector<T>(`[data-demo-${name}]`);
  if (!node) throw new Error(`Missing demo control: ${name}`);
  return node;
}

export function element<K extends keyof HTMLElementTagNameMap>(tag: K, text?: string) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  return node;
}

export function button(label: string, click: () => void, title?: string) {
  const node = element("button", label);
  node.type = "button";
  if (title) node.title = title;
  node.addEventListener("click", click);
  return node;
}

export function modal(root: HTMLElement, name: string, title: string) {
  // Native close events are queued. A fast Esc → Enter can reopen an
  // inspector before the old one releases its accessible label's id.
  root.querySelector(`dialog[data-demo-${name}-dialog]:not([open])`)?.remove();
  const dialog = element("dialog");
  dialog.setAttribute(`data-demo-${name}-dialog`, "");
  const header = element("header");
  const heading = element("h3", title);
  heading.id = `demo-${name}-title`;
  dialog.setAttribute("aria-labelledby", heading.id);
  header.append(heading, button("Close ×", () => dialog.close()));
  const body = element("div");
  body.className = "demo-modal-body";
  const footer = element("footer");
  dialog.append(header, body, footer);
  dialog.addEventListener("close", () => dialog.remove(), { once: true });
  root.append(dialog);
  return { dialog, heading, body, footer };
}

export interface Choice {
  label: string;
  detail?: string;
  keywords?: string;
  run?: () => void;
}

function score(choice: Choice, term: string) {
  if (!term) return 0;
  const label = choice.label.toLowerCase();
  if (label === term) return 500;
  const pos = label.indexOf(term);
  if (pos >= 0) return 300 - Math.min(pos, 100);
  if (`${choice.keywords ?? ""} ${choice.detail ?? ""}`.toLowerCase().includes(term)) return 150;
  let cursor = 0;
  for (const char of term) {
    const index = label.indexOf(char, cursor);
    if (index < 0) return -1;
    cursor = index + char.length;
  }
  return Math.max(0, 100 - cursor);
}

export function picker(root: HTMLElement, name: string, title: string, choices: Choice[], options: {
  search?: string;
  empty?: string;
  path?: string;
  sameValue?: () => void;
  otherKeys?: Choice[];
} = {}) {
  const { dialog, body, footer } = modal(root, name, title);
  const list = element("div");
  list.className = "demo-choices";
  const input = element("input");
  if (options.search) {
    list.id = `demo-${name}-list`;
    list.setAttribute("role", "listbox");
    list.setAttribute("aria-label", title);
    input.setAttribute("role", "combobox");
    input.setAttribute("aria-expanded", "true");
    input.setAttribute("aria-controls", list.id);
    input.placeholder = options.search;
    input.setAttribute("aria-label", options.search);
    input.setAttribute(`data-demo-${name}-input`, "");
    input.autocomplete = "off";
    body.append(input);
  }
  body.append(list);
  let index = 0;
  let buttons: HTMLButtonElement[] = [];
  const select = (next: number, scroll = true) => {
    buttons[index]?.removeAttribute("data-current");
    if (options.search) buttons[index]?.setAttribute("aria-selected", "false");
    index = Math.min(buttons.length - 1, Math.max(0, next));
    const current = buttons[index];
    if (!current) return;
    current.dataset.current = "";
    if (options.search) {
      input.setAttribute("aria-activedescendant", current.id);
      current.setAttribute("aria-selected", "true");
    }
    if (scroll) {
      if (options.search) input.focus({ preventScroll: true });
      else current.focus({ preventScroll: true });
      current.scrollIntoView({ block: "nearest" });
    }
  };
  const render = () => {
    const term = input.value.trim().toLowerCase();
    const matches = choices.map((choice) => ({ choice, score: score(choice, term) }))
      .filter((item) => item.score >= 0).sort((a, b) => b.score - a.score);
    list.replaceChildren();
    input.removeAttribute("aria-activedescendant");
    buttons = [];
    for (const { choice } of matches) {
      const option = button("", () => {
        dialog.close();
        choice.run?.();
      });
      option.append(element("strong", choice.label));
      if (choice.detail) option.append(element("small", choice.detail));
      option.disabled = !choice.run;
      if (options.search) {
        option.setAttribute("role", "option");
        option.tabIndex = -1;
      }
      if (choice.run) {
        const i = buttons.length;
        option.id = `demo-${name}-choice-${i}`;
        option.addEventListener("focus", () => select(i, false));
        buttons.push(option);
      }
      list.append(option);
    }
    if (!matches.length) {
      const empty = element("p", options.empty ?? "No matches. Try a shorter search.");
      if (options.search) {
        empty.setAttribute("role", "option");
        empty.setAttribute("aria-disabled", "true");
      }
      list.append(empty);
    }
    list.scrollTop = 0;
    select(0, false);
  };
  input.addEventListener("input", render);
  render();
  if (options.otherKeys?.length) {
    const links = element("div");
    links.className = "demo-options";
    links.append(element("span", "Keys in this row:"));
    for (const choice of options.otherKeys) {
      links.append(button(choice.label, () => {
        dialog.close();
        choice.run?.();
      }, choice.detail));
    }
    body.append(links);
  }
  if (options.path) footer.append(element("p", options.path));
  const sameValue = options.sameValue;
  const searchValue = () => {
    dialog.close();
    sameValue?.();
  };
  if (sameValue) footer.append(button("V  Same value across tables", searchValue));
  footer.append(options.search || buttons.length ? "↑ ↓ Choose · Enter Open · Esc Back" : "Esc Back");
  dialog.addEventListener("keydown", (event) => {
    if (event.ctrlKey || event.metaKey || event.altKey || event.isComposing) return;
    switch (event.key) {
      case "ArrowDown": select(index + 1); break;
      case "ArrowUp": select(index - 1); break;
      case "PageDown": select(index + 6); break;
      case "PageUp": select(index - 6); break;
      case "Enter":
        if (event.target !== input) return;
        buttons[index]?.click();
        break;
      case "v": case "V":
        if (!sameValue) return;
        searchValue();
        break;
      case "Backspace":
        if (name !== "history") return;
        dialog.close();
        break;
      default: return;
    }
    event.preventDefault();
  });
  // With no usable key, Enter must not trigger the separate value search.
  if (!options.search && !buttons.length) list.tabIndex = -1;
  (options.search ? input : buttons[0] ?? list).autofocus = true;
  dialog.showModal();
  return (next: Choice[]) => {
    if (!dialog.open) return;
    choices = next;
    render();
  };
}
