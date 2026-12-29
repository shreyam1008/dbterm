# Try the dbterm explorer in a browser

Updated 29 December 2026 · [Open the SQLite demo](https://dbterm.shreyam1008.com.np/#playground)

The browser workspace uses SQLite WASM and the fictional Trailhead Supply shop from the [terminal tour](../../README.md#screenshot-tour). It starts with 340 orders, ten tables and a view. It runs against a temporary in-memory database. The browser implements a subset of the [installed workspace](../user-guide.md#navigate-the-workspace-and-command-palette); it does not run the Go binary. Connections, change tracking, scheduled backups and recovery require the installed app.

## Follow one order six hops

1. On order **1041**, `customer_id` **201** is selected. Press `F` then `Enter`, or click **Related** and choose `→ customers`. The customer is Asha Rana.
2. Repeat on `customers.id`. This time `← orders` follows the key in reverse. All 23 rows reference Asha.
3. On order 1041’s `id`, press `F`. Try `returns` (zero rows) and go back. Choose `shipments` to open shipment **7301**.
4. Select `sku` and follow `inventory`. Both warehouses stock SKU-101. Only **North depot** matches this shipment: look at the two predicates in the filter. On a small screen, **Related** on the shipment ID also lists the keys you can switch to.
5. On `inventory.sku`, choose `→ products` to see the Summit pack.
6. On `products.supplier_id`, follow `→ suppliers` to reach Ridgeline.

`Backspace` or **Back** retraces each hop. Click an earlier table in the path to return there directly. Try starting on a later page after filtering and sorting. Back restores the page, sort, filters and cell, along with the browser’s scroll position and marks.

On `orders.status`, `F` shows no declared relationship. Press `V` **in that picker** to look for the exact value in same-named table columns. The current table counts. This is a value search, not evidence that two records are related. `V` **in Results** instead applies a clipboard filter.

## Other paths

- **Inspect shipment JSON:** `F` toggles formatted and raw text, `P` / `N` step through loaded rows, `C` copies the original.
- **Compare two orders:** start on the first differing field. Use the arrows to choose a side, then `N` / `P` or the next and previous buttons to move between differences on that side. `Enter` inspects the complete value and `Esc` returns to that cell. For another pair, mark a row with `Space`, move and press `D`. Use `Y` for structured copy.
- **Try a query:** `F7` shows the `orders_by_customer` index. `F2` adds a draft, `F6` runs a selected read, `F8` toggles a favorite. `Alt+Y` recalls SQL without running it. Reset or reload clears this visit’s state.
- Table pages have 100 rows. SQL runs one read at a time, up to 4,000 characters, 100 columns, 100 loaded rows and about 2 MiB of values. Table sorting runs in SQLite; SQL result sorting and `Ctrl+F` search operate on loaded cells. CSV export can include all matching table rows. The web demo can materialize them because the sample is small.

## Implementation decisions

- Replaced a fixed set of demo jumps with [SQLite catalog discovery](../../site/src/scripts/playground/database.ts). Group `foreign_key_list` by source and constraint ID, order by `seq`, resolve omitted target columns from primary-key order and bind each component. An incomplete or NULL key must never become a broader search. Counts come from the same predicates as the grid.
- Backtracking uses a stack of visits rather than one entry per table. This matters for `orders → customers → orders`. A successful table refresh retains the path. A new sidebar table open or successful SQL read starts a new path. The sidebar remembers filters and positions, but resets paging and sorting like [the terminal](../../internal/ui/tables.go). A failed read leaves the previous results available.
- Do not split SQL on semicolons inside strings. SQLite checks statement completeness. `query_only`, the prepare-time authorizer and the prepared statement’s read-only flag protect the sample. Execution runs synchronously with a progress callback every 1,000 VM operations, interrupting at roughly 10 million operations or 500 ms. These are cooperative limits, not a hard wall-clock guarantee. `Esc` can cancel a pending load. F6 captures the original selection before startup and never falls back to running a draft.
- Keep array positions and original bytes through inspection and comparison. Raw JSON never takes a round trip through JavaScript numbers. SQL NULL, empty text, literal `NULL`, large IDs, binary data and malformed UTF-8 have separate test cases. Indexed duplicate columns receive collision-free JSON names.

## Recheck

From the repository root, with dependencies installed:

```sh
bun run --cwd site verify
bun run --cwd site verify:browser
```

The first check executes [the sample in WASM](../../site/scripts/verify-playground.mjs), including refused writes and recovery after interrupted work. The [Chrome check](../../site/scripts/verify-playground-browser.mjs) uses the built site on loopback, delays the WASM response, switches drafts mid-read, follows six hops, verifies a filtered/sorted return on page two and exercises the 320 px touch controls. It also checks editing an upper bound without losing the lower bound, and pressing Enter on an incomplete composite key. CI runs both; Chrome is only needed for the second command.

In local Chrome 159 on Linux, the [deferred loading policy](homepage-performance.md#loading-the-sqlite-demo) kept both the database module and WASM off the initial page at 1440×900, 1920×1200 and emulated 390×844. Decoded subresources at network idle totaled 349,001 bytes, excluding HTML, after [pausing the background at the demo](homepage-performance.md#pausing-at-the-playground-link). Jumping to the screenshot tour fetched no WASM; scrolling back loaded it once.

At 1280×800, after four warmups, the median of 31 runs was **7.9 ms** to open Related Data, **8.9 ms** to open Asha’s row, **5.3 ms** to open her 23 orders, **1.1 ms** to return to Asha and **8.9 ms** to restore the initial 100 orders. These measure synchronous `button.click()` handlers with `performance.now()` against the local production build, excluding download and subsequent paint. Each run checked the target and the restored order and customer.

### December 19 recheck

The [lossless image change](homepage-performance.md#smaller-screenshots-in-sunkoshi) lowered initial decoded subresources to 231,535 bytes and kept SQLite deferred. Two alternating pairs of local Chrome runs, using the same 31-sample method, showed similar interaction costs before and after: roughly 8.1 / 8.3 ms to open Related, 9.1 / 9.3 to open Asha, 5.4 / 5.5 to reach her orders and 1.1 / 1.2 then 8.9 / 9.0 to return. No browser interaction speedup claimed. A `content-visibility` experiment on rows made little difference; applying it to cell buttons broke the return check. Kept the original layout. The six-hop, delayed startup and touch suites still passed.

## Review lessons

Independent reviews and held-response tests caught problems ordinary clicks missed. The first version could execute a different F6 selection if SQLite finished loading after the cursor moved. Copying text during startup could cancel the read. Pressing the Control key alone dismissed completion before `Ctrl+P` could select the previous suggestion. The fixes capture the draft and SQL together, respect text editing and scope shortcuts to the demo. A separate scroll test found a query error hidden above the visible rows; the error now sits outside the grid scroller.

Additional checks covered cancellation, startup without `IntersectionObserver`, clipboard filtering, mobile dialogs and exports. Emulated touch and a synthetic Option-key event do not establish native phone, macOS or assistive-technology behavior.

## First deployment

[PR #27](https://github.com/shreyam1008/dbterm/pull/27) merged as `d29441a`. [Main CI](https://github.com/shreyam1008/dbterm/actions/runs/49142719068) passed, and the [website workflow](https://github.com/shreyam1008/dbterm/actions/runs/49142762295) published `347a5cf` with the existing APT tree and custom domain. Both [Cloudflare](https://github.com/shreyam1008/dbterm/runs/151171653708) and [GitHub Pages](https://github.com/shreyam1008/dbterm/actions/runs/49142816541) deployed that commit. Public Chrome checks followed all six hops and retraced them at 1440 and 390 px, including the two-component inventory key. Touch checks passed at 390 and 320 px. The website uses the existing v0.14.0 release.
