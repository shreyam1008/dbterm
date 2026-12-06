#!/usr/bin/env python3
"""Print SQL for an empty, disposable dbterm benchmark database."""

import argparse


def literal(value):
    return "'" + value.replace("'", "''") + "'"


def fixture_sql(engine):
    if engine in ("sqlite", "turso", "d1"):
        digits = "VALUES " + ", ".join(f"({number})" for number in range(10))
        integer = "INTEGER"
    else:
        digits = " UNION ALL ".join(f"SELECT {number}" for number in range(10))
        integer = "INT"
    ids = "1 + " + " + ".join(f"d{index}.n * {10**index}" for index in range(6))
    product = " CROSS JOIN ".join(f"digits d{index}" for index in range(6))
    labels = ("Standard parcel", "Brücke – Café", "日本語", "नेपाल", "👩🏽‍💻 courier", "Fragile", "[green] literal [-]")
    cases = " ".join(f"WHEN {index} THEN {literal(label)}" for index, label in enumerate(labels))
    note = literal("Use the east receiving gate; signature required at delivery. " * 3)
    wide_names = [f"field_{index:03d}" for index in range(96)]
    wide_schema = ", ".join(f"{name} VARCHAR(128)" for name in wide_names)
    wide_values = ", ".join(literal(f"Detail {index:03d} - " + "x" * 95) for index in range(96))
    blob_type = {"postgres": "BYTEA", "mysql": "MEDIUMBLOB", "maria": "MEDIUMBLOB"}.get(engine, "BLOB")
    blob = "decode('deadbeef00ff', 'hex')" if engine == "postgres" else "X'deadbeef00ff'"
    body = literal("Gate 3 · Deliver at reception [red].\n" * 800)
    statements = [
        f"CREATE TABLE orders(id {integer} PRIMARY KEY, group_id INTEGER NOT NULL, state VARCHAR(16) NOT NULL, "
        f"amount INTEGER NOT NULL, label VARCHAR(64) NOT NULL, note TEXT, created_at VARCHAR(24) NOT NULL, payload {blob_type})",
        f"INSERT INTO orders WITH digits(n) AS ({digits}), seq(id) AS (SELECT {ids} FROM {product}) "
        "SELECT id, id % 256, CASE WHEN id % 3 = 0 THEN 'ready' WHEN id % 3 = 1 THEN 'pending' ELSE 'shipped' END, "
        f"id % 250000, CASE id % 7 {cases} END, CASE WHEN id % 9 = 0 THEN NULL ELSE {note} END, "
        f"'2026-12-05T18:00:00Z', CASE WHEN id % 4 = 0 THEN {blob} END FROM seq",
        "CREATE INDEX orders_group_id ON orders(group_id, id)",
        "CREATE INDEX orders_amount ON orders(amount, id)",
        f"CREATE TABLE wide_data(id {integer} PRIMARY KEY, {wide_schema})",
        f"INSERT INTO wide_data SELECT id, {wide_values} FROM orders WHERE id <= 1000",
        f"CREATE TABLE documents(id {integer} PRIMARY KEY, body TEXT, payload {blob_type})",
        f"INSERT INTO documents SELECT id, {body}, {blob} FROM orders WHERE id <= 100",
        *preview_views(engine),
    ]
    return ";\n".join(statements) + ";\n"


def preview_views(engine):
    # A text payload makes the result shape comparable on D1's JSON API.
    hex_payload = "encode(payload, 'hex')" if engine == "postgres" else "lower(hex(payload))"
    payload = f"CASE WHEN payload IS NOT NULL THEN {hex_payload} END AS payload_hex"
    return (
        f"CREATE VIEW orders_preview AS SELECT id, group_id, state, amount, label, note, created_at, {payload} FROM orders",
        f"CREATE VIEW documents_preview AS SELECT id, body, {payload} FROM documents",
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", choices=("postgres", "mysql", "maria", "sqlite", "turso", "d1"))
    print(fixture_sql(parser.parse_args().engine), end="")
