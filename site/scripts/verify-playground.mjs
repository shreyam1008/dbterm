import assert from "node:assert/strict";
import { openSample } from "../src/scripts/playground/database.ts";
import { browse, compareValues, equal, findCell, formatRows, preview, raw } from "../src/scripts/playground/rows.ts";

// Use the same SQLite WASM build and seed as the page. Verify actual rows at
// each end of a relationship, not just the labels in the picker.
const db = await openSample();
const [order] = db.page(browse("orders")).rows;
const [customerKey] = db.related("orders", "customer_id", order);
const [customer] = db.page(customerKey.target).rows;
assert.deepEqual(customer.slice(0, 3), [201, "Asha Rana", "Kathmandu"]);
const [ordersKey] = db.related("customers", "id", customer);
const orders = db.page(ordersKey.target);
assert.equal(orders.total, 23);
assert(orders.rows.every((row) => row[1] === customer[0]));

const children = db.related("orders", "id", orders.rows[0]);
assert.deepEqual(children.map((hop) => hop.target.table), ["order_notes", "payments", "returns", "shipments"]);
assert.deepEqual(children.map((hop) => db.count(hop.target)), [2, 1, 0, 1]);
const [shipment] = db.page(children[3].target).rows;
assert.equal(shipment[0], 7301);
assert.equal(JSON.parse(db.pretty(shipment[5])).route.to, "Kathmandu");
assert.match(db.pretty('{"id":9007199254740993}'), /9007199254740993/);
assert.equal(db.pretty("{bad JSON"), undefined);
const deep = "[".repeat(32) + "1,".repeat(7000) + "1" + "]".repeat(32);
assert(db.pretty(deep).length > 262144);
assert.equal(db.pretty(`[${deep}]`), undefined);
assert(db.pretty(`{"${".".repeat(40)}":{"nested":true}}`));

// Both warehouses stock this SKU. A single-column hop would return two rows.
const [stockKey] = db.related("shipments", "sku", shipment);
const stock = db.page(stockKey.target);
assert.equal(stock.total, 1);
assert.deepEqual(stock.rows[0].slice(0, 2), ["SKU-101", 1]);
const stockLinks = db.related("inventory", "warehouse_id", stock.rows[0]);
assert.deepEqual(stockLinks.map((hop) => hop.target.table), ["warehouses", "shipments"]);
const parcels = db.page(stockLinks[1].target);
assert(parcels.total > 1 && parcels.rows.every((row) => row[6] === "SKU-101" && row[7] === 1));
const unassigned = db.page(browse("shipments")).rows.find((row) => row[7] === null);
assert.equal(db.related("shipments", "sku", unassigned)[0].target, undefined);
assert.deepEqual(db.related("orders", "status", order), []);
const matches = db.sameValue("orders", "status", "Shipped");
assert.deepEqual(matches.map((hop) => hop.target.table), ["orders", "shipments"]);
assert(db.page(matches[1].target).rows.every((row) => row[3] === "Shipped"));

const state = {
  ...browse("orders", [{ column: "id", operator: ">", value: 1060 }]),
  sort: 5, ascending: false
};
const pages = [0, 1, 2, 3].flatMap((page) => db.page({ ...state, page }).rows);
assert.deepEqual(pages, db.page(state, true).rows);
assert(pages.length > 300 && pages.every((row, i) => row[0] > 1060 && (!i || row[5] <= pages[i - 1][5])));
assert.equal(new Set(pages.map((row) => row[0])).size, pages.length);
assert.equal(db.count(browse("active_orders")), 91);
assert.equal(db.count(browse("orders", [{ column: "item", operator: "contains", value: "%" }])), 0);
assert.equal(db.count(browse("orders", [{ column: "status", operator: "=", value: "' OR 1; --" }])), 0);
for (const value of [null, "", "NULL"]) {
  const filter = { column: "note", operator: value === null ? "IS NULL" : "=", value };
  assert.deepEqual(db.page(browse("order_notes", [filter])).rows.map((r) => r[2]), [value]);
}

assert.match(db.query("SELECT * FROM orders WHERE customer_id = 201;", "plan").rows[0][3], /orders_by_customer/);
assert.equal(db.query("-- read\nSELECT 'a;b'; /* comment */", "selection").rows[0][0], "a;b");
assert.equal(db.query("SELECT * FROM orders").truncated, true);
assert.throws(() => db.query("", "selection"), /Select/);
for (const mode of ["run", "selection", "plan"]) {
  for (const sql of [
    "DELETE FROM orders", "PRAGMA query_only = OFF", "WITH t AS (SELECT 1) DELETE FROM orders RETURNING id",
    "SELECT 1; SELECT 2", "SELECT 1; DELETE FROM orders", "SELECT 1\0; SELECT 2"
  ]) assert.throws(() => db.query(sql, mode), /read-only|NUL/);
}
assert.throws(() => db.query("SELECT zeroblob(300000)"), /SQLITE_TOOBIG/);
assert.throws(() => db.query(`WITH RECURSIVE t(n) AS (VALUES (1) UNION ALL SELECT n+1 FROM t)
  SELECT max(n) FROM t`), /work limit/);
assert.equal(db.query("SELECT count(*) FROM orders").rows[0][0], 340);
const large = db.query("SELECT printf('%260000s','a') FROM orders");
assert.equal(large.truncated, true);
assert.equal(large.rows.length, 4);
assert.equal(db.query("PRAGMA foreign_key_list(shipments)").rows.length, 3);
const data = db.query("SELECT 9007199254740993 id, NULL id, '' id_2, x'ff00' data, printf('%250s','') || 'नेपाल.[x]' note");
const json = JSON.parse(formatRows(data.columns, data.rows, "JSON"))[0];
assert.deepEqual(Object.keys(json), ["id", "id_3", "id_2", "data", "note"]);
assert.equal(json.id, "9007199254740993");
assert.equal(json.id_2, "");
assert.equal(json.id_3, null);
assert.equal(json.data, "0xff00");
assert.deepEqual(findCell(data, 0, 1, "नेपाल.[X]", 1), { row: 0, col: 4 });
assert.equal(compareValues(9007199254740993n, 2 ** 53), 1);
assert.equal(equal(new Uint8Array([1]), new Uint8Array([2])), false);
assert.equal(equal(null, ""), false);
assert.notEqual(preview(null), preview("NULL"));
const [bytes] = db.query(`SELECT cast(x'ff' AS text), x'ff', char(65279) || 'a', char(97,0,98), -0.0, 0.0`).rows;
assert.deepEqual(bytes.map(raw), ["0xff", "0xff", "\ufeffa", "0x610062", "-0", "0"]);
assert.equal(equal(bytes[0], bytes[1]), false);
assert.equal(equal(bytes[4], bytes[5]), false);
console.log(`SQLite ${db.version}: browser sample, relationship chains, paging, read guard and row tools verified.`);
