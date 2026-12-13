#!/usr/bin/env python3
"""Measure next-page input to visible row IDs in VTE on the SQLite large-result fixture."""

import argparse
import hashlib
import json
import statistics
import tempfile
import time
from contextlib import contextmanager
from pathlib import Path

import gi

gi.require_version("Gtk", "3.0")
gi.require_version("Vte", "2.91")
from gi.repository import GLib, Gtk, Pango, Vte


def checksum(path):
    with path.open("rb") as file:
        return hashlib.file_digest(file, "sha256").hexdigest()


@contextmanager
def terminal(binary, fixture, width, height, lazy):
    with tempfile.TemporaryDirectory(dir=fixture.parent) as directory:
        home = Path(directory)
        config = home / "config"
        config.mkdir()
        env = dict(HOME=home, XDG_CONFIG_HOME=config, TERM="xterm-256color", COLORTERM="truecolor",
                   DBTERM_CONFIG_DIR=config, DBTERM_STATE_DIR=home / "state", DBTERM_LOG_DIR=home / "logs",
                   LAZYSQL_NO_UPDATE_CHECK=1)
        if lazy:
            settings = config / "config.toml"
            settings.write_text("[application]\nDefaultPageSize = 100\nDisableUpdateCheck = true\n")
            argv = [str(binary), "--no-telemetry", "--read-only", "--config", str(settings),
                    fixture.as_uri() + "?mode=ro"]
        else:
            (config / "connections.json").write_text(json.dumps([
                dict(id="review-a", type="sqlite", name="Review database A", read_only=True, file_path=str(fixture))
            ]))
            argv = [str(binary)]

        window = Gtk.Window()
        window.set_decorated(False)
        term = Vte.Terminal()
        term.set_font(Pango.FontDescription("DejaVu Sans Mono 10"))
        term.set_size(width, height)
        term.set_scrollback_lines(0)
        window.add(term)
        window.show_all()
        term.grab_focus()
        errors = []

        def spawned(_term, _pid, error, *_):
            if error:
                errors.append(error)

        term.spawn_async(Vte.PtyFlags.DEFAULT, directory, argv, [f"{k}={v}" for k, v in env.items()],
                         GLib.SpawnFlags.DEFAULT, None, None, -1, None, spawned)

        def step(key, *tokens):
            start = time.perf_counter()
            if key:
                term.feed_child(key)
            while time.perf_counter() - start < 5:
                while Gtk.events_pending():
                    Gtk.main_iteration_do(False)
                if errors:
                    raise errors[0]
                screen = term.get_text_format(Vte.Format.TEXT)
                if all(token in screen for token in tokens):
                    return (time.perf_counter() - start) * 1000, screen
                time.sleep(0.001)
            raise TimeoutError(f"{binary.name}: expected {tokens}\n{screen}")

        try:
            yield step
            if (term.get_column_count(), term.get_row_count()) != (width, height):
                raise RuntimeError("terminal size changed during measurement")
        finally:
            window.destroy()  # Close the child's pty before removing its temporary profile.
            while Gtk.events_pending():
                Gtk.main_iteration_do(False)


def measure(step, width, lazy):
    # Check the full expected viewport. Counting whatever was painted when
    # the caption arrived can silently time a partially updated frame.
    compact = False
    if lazy:
        step(b"", "[READ-ONLY]", "Search:")
        step(b"e", "orders", "wide_data")
        step(b"/orders\r", "[1/1]")
        step(b"\r", "1-100 of 1000000 rows", "║║│1 ")
        visible, prefix = (4 if width == 80 else 9), "║║│"
    else:
        step(b"", "Review database A")
        step(b"\r", "Write SQL here", "orders")
        step(b"\x10", "Command & Object Palette")
        step(b"orders", "TABLE  orders")
        _, screen = step(b"\r", "page 1 ", "100 rows", "GROUP_ID")
        compact = "║│ID" not in screen
        if compact:
            visible, prefix = (12 if width == 80 else 24), "║"
            step(b"", "Row 1 ·", f"║{visible} ")
        else:
            visible, prefix = (4 if width == 80 else 11), "║│"
            step(b"", f"║│{visible} ")

    frames = []
    for page in range(2, 21):
        first = (page - 1) * 100 + 1
        tokens = [f"{first}-{first+99} of 1000000 rows" if lazy else f"page {page} "]
        if compact:
            tokens.append(f"Row {first} ·")
        for row in range(first, first + visible):
            tokens.append(f"{prefix}{row}" + ("│" if lazy else " "))
        elapsed, _ = step(b">" if lazy else b"]", *tokens)
        frames.append(elapsed)
    return visible, statistics.median(frames[1:])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("fixture", type=Path)
    parser.add_argument("dbterm", nargs="+", type=Path, help="dbterm binary or binaries, including v0.13.0")
    parser.add_argument("--lazysql", type=Path, help="optional LazySQL v0.7.0 binary")
    args = parser.parse_args()
    fixture = args.fixture.resolve(strict=True)
    before = checksum(fixture)
    clients = [(binary, False) for binary in args.dbterm]
    if args.lazysql:
        clients.append((args.lazysql, True))
    for width, height in [(80, 24), (120, 34)]:
        for binary, lazy in clients:
            with terminal(binary.resolve(strict=True), fixture, width, height, lazy) as step:
                count, ms = measure(step, width, lazy)
            print(f"{binary.name:24} {width:3}x{height}  {count:2} visible rows  {ms:7.3f} ms", flush=True)
    if checksum(fixture) != before:
        raise RuntimeError("fixture changed during benchmark")
    print(f"All visible IDs matched. Fixture SHA-256: {before}")


if __name__ == "__main__":
    main()
