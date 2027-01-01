import assert from "node:assert/strict";
import { chromium } from "playwright-core";
import { preview } from "vite";

// Use the production chunks, the runner's installed Chrome, and no public
// network. Keep this separate from the portable WASM/build checks.
const server = await preview({ configFile: false, preview: { host: "127.0.0.1", port: 0 } });
const url = server.resolvedUrls.local[0];
const errors = [];
let browser;
try {
  browser = await chromium.launch({ channel: "chrome" });
  const installer = await browser.newPage({ javaScriptEnabled: false, viewport: { width: 320, height: 844 } });
  await installer.goto(url + "#package-versions");
  assert.ok(await installer.locator("#package-versions").isVisible());
  assert.equal(await installer.locator("#package-versions li").count(), 5);
  assert.ok(await installer.locator("#install-unix").isVisible());
  await installer.getByText("Windows", { exact: true }).click();
  assert.match(await installer.locator("#install-windows:visible").innerText(), /install\.ps1/);
  assert.ok(await installer.locator("#install-unix").isHidden());
  assert.equal(await installer.locator("#install button:visible").count(), 0);
  await installer.getByRole("radio", { name: "Windows" }).press("ArrowLeft");
  assert.ok(await installer.locator("#install-unix").isVisible());
  assert.ok(await installer.locator("#install-windows").isHidden());
  await installer.close();
  const open = async (width, touch = false) => {
    const page = await browser.newPage({
      viewport: { width, height: 844 }, reducedMotion: "reduce", hasTouch: touch, isMobile: touch
    });
    page.on("pageerror", (e) => errors.push(e.message));
    page.setDefaultTimeout(12_000);
    return page;
  };
  const page = await open(1440);
  const press = async (...keys) => { for (const key of keys) await page.keyboard.press(key); };
  const cell = (r, c) => page.locator(`[data-demo-cell][data-row="${r}"][data-column="${c}"]`);
  const focus = () => page.evaluate(() => {
    const cell = document.activeElement;
    return [cell.getAttribute("data-row"), cell.getAttribute("data-column"), cell.textContent];
  });

  // A selection made before WASM arrives must never turn into an entire
  // draft, use the new selection, or take focus from a second draft.
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  await page.route("**/*.wasm", async (route) => { await gate; await route.continue(); });
  await page.goto(url);
  await page.locator("[data-demo-mounted]").waitFor({ state: "attached" });
  await press("Alt+t");
  assert.equal(await page.evaluate(() => scrollY), 0, "page shortcuts escaped the playground");
  const request = page.waitForRequest("**/*.wasm");
  await page.locator('main a[href="#playground"]').first().click();
  await request;
  await press("Alt+r", "Escape", "+", "Alt+a");
  assert.doesNotMatch(await page.locator("[data-demo-position]").innerText(), /1\/0/);
  await press("Alt+q");
  const editor = page.locator("[data-demo-editor]");
  await editor.fill("SELECT 42; SELECT 77;");
  await editor.evaluate((e) => e.setSelectionRange(0, 10));
  await press("F6", "Control+c");
  assert.equal(await page.locator("#playground").getAttribute("aria-busy"), "true");
  await editor.evaluate((e) => e.setSelectionRange(11, 21));
  await press("F2");
  release();
  await cell(0, 0).waitFor();
  assert.equal(await cell(0, 0).innerText(), "42");
  assert.equal(await page.locator("[data-demo-results-title]").innerText(), "SQL 1");
  assert(await editor.evaluate((e) => document.activeElement === e));
  await press("Control+Space", "Shift+Tab");
  assert.equal(await editor.inputValue(), "");
  await press("Alt+q", "Control+Space", "Control+n", "Control+p", "Tab");
  assert.match(await editor.inputValue(), /customer_id = 201/);

  await page.locator("[data-demo-reset]").click();
  assert.deepEqual(await focus(), ["0", "1", "201"]);
  await press("f", "Enter");
  assert.equal(await cell(0, 1).innerText(), "Asha Rana");
  await press("f", "Enter");
  assert.equal(await page.locator("[data-demo-row-count]").innerText(), "23 rows");
  await press("f", "ArrowDown", "ArrowDown", "ArrowDown", "Enter");
  assert.deepEqual(await focus(), ["0", "0", "7301"]);
  await cell(0, 6).click();
  await press("f", "Enter");
  assert.equal(await page.locator("[data-demo-row-count]").innerText(), "1 row");
  await press("f", "Enter");
  await cell(0, 3).click();
  await press("f", "Enter", "F5");
  assert.equal(await cell(0, 1).innerText(), "Ridgeline");
  assert.equal(await page.locator("[data-demo-path]").innerText(),
    "orders → customers → orders → shipments → inventory → products → suppliers");
  await press("Backspace", "Backspace", "Backspace");
  assert.deepEqual(await focus(), ["0", "6", "SKU-101"]);
  await press("Backspace", "Backspace", "Backspace");
  assert.deepEqual(await focus(), ["0", "1", "201"]);

  await press("ArrowRight", "f", "Enter");
  assert(await page.locator("[data-demo-related-dialog]").isVisible(), "Enter followed an undeclared key");
  await press("v", "ArrowDown", "Enter");
  assert.equal(await page.locator("[data-demo-results-title]").innerText(), "shipments");
  await press("Backspace", "/");
  await page.locator("[data-demo-filter-operator]").selectOption("!=");
  await page.locator("[data-demo-filter-value]").fill("Paid");
  await press("Enter", "ArrowLeft", "s", "s", "PageDown");
  await cell(65, 1).click();
  await press("Space", "ArrowDown");
  const previous = await focus();
  await press("f", "Enter");
  assert.equal(await page.locator("[data-demo-path] button").getAttribute("title"), "Return to orders · row 167");
  await press("Backspace");
  assert.deepEqual(await focus(), previous);
  assert.match(await page.locator("[data-demo-page]").innerText(), /^2 \//);
  assert.match(await page.locator("[data-demo-filter-chip]").innerText(), /status != Paid/);
  assert.equal(await page.locator('th[aria-sort="descending"] button').getAttribute("data-column"), "1");
  assert.equal(await page.locator("[data-marked]").count(), 1);
  await press("d", "ArrowRight");
  const comparison = page.locator("[data-demo-compare-dialog]");
  const changed = comparison.locator("tr[data-changed]");
  const count = await changed.count();
  assert(count > 1);
  const atChange = async (index) => assert(await changed.nth(index).locator("button").nth(1).evaluate(e => e === document.activeElement));
  await atChange(0);
  await press("p");
  await atChange(count - 1);
  await press("n", "n", "Enter");
  assert(await page.locator("[data-demo-detail-dialog]").isVisible());
  await press("Escape");
  await atChange(1);
  await comparison.getByRole("button", { name: /Prev change/ }).click();
  await atChange(0);
  await press("Escape");
  assert.deepEqual(await focus(), previous);

  await page.locator("[data-demo-reset]").click();
  await press("ArrowLeft");
  const filter = async (operator, value, action = "apply") => {
    await press("/");
    await page.locator("[data-demo-filter-operator]").selectOption(operator);
    await page.locator("[data-demo-filter-value]").fill(value);
    await page.locator(`[data-demo-filter-form] [value="${action}"]`).click();
  };
  await filter(">", "1100");
  await filter("<", "1110", "add");
  await filter("<", "1105");
  assert.deepEqual(await page.locator('[data-demo-cell][data-column="0"]').allInnerTexts(),
    ["1101", "1102", "1103", "1104"]);
  await page.close();

  const phone = await open(320, true);
  await phone.goto(`${url}#playground`);
  await phone.locator("[data-demo-cell]").first().waitFor();
  await phone.locator('[data-example="related"]').tap();
  await phone.getByRole("button", { name: /→ customers/ }).tap();
  await phone.locator("[data-demo-related]").tap();
  await phone.getByRole("button", { name: /← orders/ }).tap();
  await phone.locator("[data-demo-back]").tap();
  assert.equal(await phone.locator("[data-selected]").innerText(), "201");
  await phone.locator('[data-action="tables"]').tap();
  await phone.locator('[data-demo-table="shipments"]').tap();
  await phone.locator('[data-demo-cell][data-row="12"][data-column="6"]').tap();
  await phone.locator("[data-demo-related]").tap();
  await phone.keyboard.press("Enter");
  assert.match(await phone.locator("[data-demo-related-dialog]").innerText(), /NULL key/);
  await phone.keyboard.press("Escape");
  assert(await phone.evaluate(() => [document.documentElement, document.querySelector(".demo-actions")]
    .every((e) => e.scrollWidth <= e.clientWidth)));
  assert.deepEqual(errors, []);
  console.log(`Chrome ${browser.version()}: delayed startup, SQL selection, six hops, return state and touch verified.`);
} finally {
  await browser?.close();
  await server.close();
}
