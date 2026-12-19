#!/usr/bin/env python3
"""Compare persistent native stdio servers and optionally time separate process launches."""

import argparse
import hashlib
import json
import os
import sqlite3
import statistics
import subprocess
import tempfile
import time
from contextlib import ExitStack, contextmanager
from pathlib import Path


QUERIES = {
    "first": "SELECT * FROM orders_preview ORDER BY id LIMIT 100",
    "deep": "SELECT * FROM orders_preview ORDER BY id LIMIT 100 OFFSET 900000",
    "indexed": "SELECT * FROM orders_preview WHERE group_id=33 ORDER BY id LIMIT 100",
}


def checksum(path):
    with path.open("rb") as file:
        return hashlib.file_digest(file, "sha256").hexdigest()


@contextmanager
def server(command, env):
    with subprocess.Popen(command, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as process:
        def call(request_id, method, params):
            message = dict(jsonrpc="2.0", method=method, params=params)
            if request_id:
                message["id"] = request_id
            wire = json.dumps(message).encode() + b"\n"
            start = time.perf_counter_ns()
            process.stdin.write(wire)
            process.stdin.flush()
            if not request_id:
                return
            line = process.stdout.readline()
            elapsed = (time.perf_counter_ns() - start) / 1e6
            response = json.loads(line)
            if response.get("id") != request_id or "error" in response or response["result"].get("isError"):
                raise RuntimeError(f"{command[0]} failed {method} (request {request_id})")
            return response["result"], elapsed, len(line)

        try:
            call(1, "initialize", dict(protocolVersion="2025-06-18", capabilities={},
                                       clientInfo=dict(name="dbterm-benchmark", version="1")))
            call(None, "notifications/initialized", {})
            yield call
        finally:
            process.stdin.close()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                raise


def launch_once(command, env, sql):
    start = time.perf_counter_ns()
    if "query" in command:
        argv = [sql, "--limit", "100", "--json"] if command[-1] == "sqlite" else ["--limit", "100", sql]
        data = json.loads(subprocess.check_output([*command, *argv], env=env, timeout=30))
    else:
        with server(command, env) as call:
            result, _, _ = call(2, "tools/call", dict(name="query_read_only", arguments=dict(
                connection_id="review-a", sql=sql, max_rows=100)))
            data = result["structuredContent"]
    return data, (time.perf_counter_ns() - start) / 1e6


def compare_launches(fixture, dbterm_command, dbx_cli, env, fresh_mcp):
    # Include startup, parsing and shutdown. Use saved profiles on both sides.
    with sqlite3.connect(fixture.as_uri() + "?mode=ro", uri=True) as db:
        db.row_factory = sqlite3.Row
        for name, sql in QUERIES.items():
            cursor = db.execute(sql)
            columns = [column[0] for column in cursor.description]
            expected = [dict(row) for row in cursor]
            clients = {"DBX CLI": [dbx_cli, "query", "sqlite"]}
            if fresh_mcp:
                clients["dbterm MCP"] = dbterm_command
            else:
                clients["dbterm CLI"] = [dbterm_command[0], "query", "--connection", "review-a"]
            samples = {client: [] for client in clients}
            for index in range(16):
                for client in (reversed(clients) if index % 2 else clients):
                    data, ms = launch_once(clients[client], env, sql)
                    if data["rows"] != expected or data["columns"] != columns:
                        raise ValueError(f"{name}: {client} returned different rows")
                    if index:
                        samples[client].append(ms)
            for client, measurements in samples.items():
                print(f"{name:8} {client:10} {statistics.median(measurements):8.3f} ms")


def compare(fixture, dbterm, dbx):
    samples = {}
    with sqlite3.connect(fixture.as_uri() + "?mode=ro", uri=True) as db:
        db.row_factory = sqlite3.Row
        request = 1
        for name, sql in QUERIES.items():
            cursor = db.execute(sql)
            columns = [column[0] for column in cursor.description]
            expected = [dict(row) for row in cursor]
            if len(expected) != 100:
                raise ValueError("expected the complete large-result SQLite fixture")
            clients = {
                "dbterm": (dbterm, "query_read_only", dict(connection_id="review-a")),
                "dbx": (dbx, "dbx_query", dict(connection_name="sqlite")),
            }
            samples[name] = {client: [] for client in clients}
            for index in range(31):  # One warm-up pair, then 15 pairs in each order.
                request += 1
                for client in (reversed(clients) if index % 2 else clients):
                    call, tool, target = clients[client]
                    result, elapsed, size = call(request, "tools/call", dict(
                        name=tool, arguments=dict(**target, sql=sql, max_rows=100)))
                    data = result["structuredContent"]
                    if client == "dbx":
                        data = data["result"]
                        rows = [dict(zip(data["columns"], row, strict=True)) for row in data["rows"]]
                    else:
                        rows = data["rows"]
                    if rows != expected or data["columns"] != columns:
                        raise ValueError(f"{name}: {client} returned different rows")
                    if index:
                        samples[name][client].append((elapsed, size))
    return samples


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("fixture", type=Path)
    parser.add_argument("dbterm", type=Path)
    parser.add_argument("dbx_mcp", type=Path)
    parser.add_argument("dbx_data_dir", type=Path, help="isolated DBX directory with a 'sqlite' fixture profile")
    parser.add_argument("--dbx-cli", type=Path, help="also compare fresh native CLI launches")
    parser.add_argument("--fresh-mcp", action="store_true", help="use fresh dbterm MCP instead, e.g. before v0.15")
    args = parser.parse_args()
    fixture = args.fixture.resolve(strict=True)
    before = checksum(fixture)
    with tempfile.TemporaryDirectory(dir=fixture.parent) as directory:
        home = Path(directory)
        config = home / "config"
        config.mkdir()
        (config / "connections.json").write_text(json.dumps([
            dict(id="review-a", type="sqlite", name="Review database A", read_only=True, file_path=str(fixture))
        ]))
        env = dict(PATH=os.environ["PATH"], HOME=directory, DBTERM_CONFIG_DIR=str(config),
                   DBTERM_STATE_DIR=str(home / "state"), DBTERM_LOG_DIR=str(home / "logs"),
                   DBX_DATA_DIR=str(args.dbx_data_dir.resolve(strict=True)),
                   DBX_MCP_ALLOW_WRITES="0", DBX_MCP_SCOPE_CONNECTION_NAME="sqlite")
        command = [args.dbterm.resolve(), "mcp", "serve", "--connection", "review-a", "--max-rows", "100"]
        with ExitStack() as stack:
            dbterm = stack.enter_context(server(command, env))
            dbx = stack.enter_context(server([args.dbx_mcp.resolve()], env))
            samples = compare(fixture, dbterm, dbx)
        if args.dbx_cli:
            print("Fresh processes (different interfaces):" if args.fresh_mcp else "Fresh CLIs:")
            compare_launches(fixture, command, args.dbx_cli.resolve(strict=True), env, args.fresh_mcp)
    if checksum(fixture) != before:
        raise RuntimeError("fixture changed during benchmark")
    print("Persistent MCP servers:")
    for name, clients in samples.items():
        for client, measurements in clients.items():
            ms, size = map(statistics.median, zip(*measurements))
            print(f"{name:8} {client:7} {ms:8.3f} ms  {size:7.0f} response bytes")
    print(f"All rows matched. Fixture SHA-256: {before}")


if __name__ == "__main__":
    main()
