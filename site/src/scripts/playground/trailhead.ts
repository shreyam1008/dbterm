// The screenshot tour's fictional shop. Generate the longer pages in SQLite
// so the website doesn't have to ship hundreds of rows of fixture JSON.
export const trailhead = `
PRAGMA foreign_keys = ON;
BEGIN;
CREATE TABLE customers (id INTEGER PRIMARY KEY, name TEXT NOT NULL, city TEXT, joined TEXT, tier TEXT);
CREATE TABLE suppliers (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE warehouses (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE products (
  sku TEXT PRIMARY KEY NOT NULL, name TEXT NOT NULL UNIQUE, price INTEGER,
  supplier_id INTEGER REFERENCES suppliers
);
CREATE TABLE inventory (
  sku TEXT NOT NULL REFERENCES products(sku), warehouse_id INTEGER NOT NULL REFERENCES warehouses(id),
  stock INTEGER, reserved INTEGER, PRIMARY KEY (sku, warehouse_id)
);
CREATE TABLE orders (
  id INTEGER PRIMARY KEY, customer_id INTEGER NOT NULL REFERENCES customers(id),
  status TEXT, item TEXT REFERENCES products(name), units INTEGER, total INTEGER,
  destination TEXT, placed TEXT
);
CREATE INDEX orders_by_customer ON orders(customer_id);
CREATE VIEW active_orders AS SELECT * FROM orders WHERE status = 'Packing';
CREATE TABLE shipments (
  id INTEGER PRIMARY KEY, order_id INTEGER NOT NULL REFERENCES orders(id),
  carrier TEXT, status TEXT, tracking TEXT, metadata TEXT, sku TEXT, warehouse_id INTEGER,
  FOREIGN KEY (sku, warehouse_id) REFERENCES inventory
);
CREATE TABLE payments (id INTEGER PRIMARY KEY, order_id INTEGER REFERENCES orders(id), amount INTEGER, method TEXT);
CREATE TABLE returns (id INTEGER PRIMARY KEY, order_id INTEGER REFERENCES orders(id), reason TEXT);
CREATE TABLE order_notes (id INTEGER PRIMARY KEY, order_id INTEGER REFERENCES orders(id), note TEXT);

INSERT INTO suppliers VALUES (1,'Ridgeline'), (2,'Peak Works'), (3,'Daybreak');
INSERT INTO warehouses VALUES (1,'North depot'), (2,'South depot');
INSERT INTO customers VALUES
  (201,'Asha Rana','Kathmandu','2025-04-01','Gold'),
  (202,'Lars Holm','Oslo','2025-04-02','Silver'),
  (203,'Mika Ito','Kyoto','2025-04-03','Standard'),
  (204,'Min Lee','Seoul','2025-04-04','Gold'),
  (205,'Inez Soto','Lima','2025-04-05','Silver'),
  (206,'Leo Silva','Lisbon','2025-04-06','Standard'),
  (207,'Sara Musa','Nairobi','2025-04-07','Gold'),
  (208,'Eeva Aho','Helsinki','2025-04-08','Silver'),
  (209,'Jo Lin','Taipei','2025-04-09','Standard'),
  (210,'Owen Cook','Toronto','2025-04-10','Gold'),
  (211,'Noa Costa','Porto','2025-04-11','Silver'),
  (212,'Ian Nolan','Dublin','2025-04-12','Standard'),
  (213,'Nisha Gurung','Pokhara','2025-04-13','Gold'),
  (214,'Emi Mori','Tokyo','2025-04-14','Silver'),
  (215,'Jae Park','Austin','2025-04-15','Standard');

INSERT INTO products
SELECT 'SKU-' || (101 + key), value, 29 + key * 3, 1 + key % 3 FROM json_each(
  '["Summit pack","Trail pole","Camp kettle","Map case","Headlamp","Dry bag","Compass","Fleece jacket",
    "Rain shell","Chalk bag","Hiking boots","Bottle","Trail shoes","Beanie","Climbing rope","Field notes","Camp stove"]'
);
INSERT INTO inventory
SELECT p.sku, w.id, 62 + p.rowid * 3 + w.id, 2 + p.rowid FROM products p CROSS JOIN warehouses w;

WITH RECURSIVE series(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM series WHERE n < 339),
sample AS (
  SELECT n, 1041+n AS id, 201+n%15 AS customer, 1+n%17 AS product,
         CASE WHEN n=0 THEN 2 ELSE 1+n%4 END AS units FROM series WHERE n NOT IN (129,130)
)
INSERT INTO orders
SELECT s.id, c.id,
  CASE WHEN s.id IN (1041,1046,1048,1054,1055,1060,1067,1076,1090,1100,1112,1130,1142) THEN 'Shipped'
       ELSE json_extract('["Packing","Shipped","Delivered","In transit","Delivered","Paid","Packing"]',
                         '$[' || (n%7) || ']') END,
  p.name, s.units, s.units*p.price, c.city, printf('2026-12-%02d',12-n/30)
FROM sample s JOIN customers c ON c.id=s.customer JOIN products p ON p.rowid=s.product;
INSERT INTO orders VALUES (1381,204,'Paid','Rain shell',2,106,'Seoul','2026-12-12'),
                          (1382,209,'Paid','Dry bag',2,88,'Taipei','2026-12-12');

INSERT INTO shipments
SELECT o.id+6260, o.id,
  CASE (o.id-1041)%3 WHEN 0 THEN 'Alpine' WHEN 1 THEN 'Skyline' ELSE 'Swift' END,
  o.status, 'TH-' || (o.id+50041),
  json_object('route', json_object('from', w.name, 'to', o.destination),
              'priority', json(CASE WHEN o.id%3=0 THEN 'true' ELSE 'false' END),
              'parcels', json_array(json_object('sku',p.sku,'qty',o.units)),
              'instructions', 'Leave at the front desk'),
  p.sku, CASE WHEN o.status='Paid' THEN NULL ELSE w.id END
FROM orders o JOIN products p ON o.item=p.name JOIN warehouses w ON w.id=1+(o.id-1041)%2;
INSERT INTO payments
SELECT id+8000, id, total, CASE id%2 WHEN 1 THEN 'card' ELSE 'bank' END FROM orders;
INSERT INTO returns SELECT id+9000, id, 'Wrong size' FROM orders WHERE status='Delivered' AND id%5=0;
INSERT INTO order_notes VALUES (1,1041,'Deliver before noon'), (2,1041,'Gate code confirmed'),
  (3,1042,NULL), (4,1042,''), (5,1042,'NULL'), (6,1053,'पोखरा, नेपाल');
COMMIT;
PRAGMA query_only = ON;
`;
