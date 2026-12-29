#!/usr/bin/env python3
"""Run the Gandaki checkpoint fixture against historical Go sources."""

import argparse
import json
import os
from pathlib import Path
import statistics
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]
BENCH = ROOT / "internal/changeprofiler/performance_test.go"
CASES = {
    "common": "Workflow$/^rows=(1000|100000)$/^payload=128$/^(capture|scan-unchanged|scan-one-percent)$",
    "large": "Large$/^rows=(1000000|1048577)$",
    "dense": "Workflow$/^rows=10000$/^payload=(128|4096)$/^(capture|scan-all-changed|finish-all-deleted)$",
}


def build(version, directory):
    """Keep the checkout and module graph fixed. Replace internal Go files only."""
    directory.mkdir()
    binary = directory / (version + ".test")
    flags = []
    if version != "HEAD":
        changes = subprocess.check_output(
            ["git", "diff", "--no-renames", "--name-status", version, "HEAD", "--", "internal/**/*.go"],
            text=True,
        )
        overlay = {}
        for line in changes.splitlines():
            status, path = line.split("\t")
            target = directory / path
            if status != "A":
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(subprocess.check_output(["git", "show", version + ":" + path]))
            overlay[str(ROOT / path)] = "" if status == "A" else str(target)
        if version == "v0.12.0":
            # Later microbenchmarks reference types Koshi did not yet have.
            # Keep the common fixture, mutations and report assertions identical.
            source = BENCH.read_text()
            common = directory / "common.go"
            common.write_text(
                source[:source.index("// Keep the expensive")]
                + source[source.index("func benchmarkCheckpointOperation"):source.index("func BenchmarkRowIdentity")]
            )
            overlay[str(BENCH)] = str(common)
        manifest = directory / "overlay.json"
        manifest.write_text(json.dumps({"Replace": overlay}))
        flags = ["-overlay", manifest]
    subprocess.run(["go", "test", "-c", *flags, "-o", binary, "./internal/changeprofiler"], check=True)
    return binary


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("case", choices=CASES)
    parser.add_argument("--cpu", type=int, help="pin test processes to a single Linux CPU using taskset")
    args = parser.parse_args()
    os.chdir(ROOT)
    if subprocess.check_output(["git", "status", "--porcelain", "--", "internal", "go.mod", "go.sum"]):
        parser.error("use a clean internal/ tree and module files")
    versions = ["v0.16.0", "HEAD"]
    if args.case == "common":
        versions.insert(0, "v0.12.0")
    prefix = [] if args.cpu is None else ["taskset", "-c", str(args.cpu)]
    samples = {}
    print("HEAD:", subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip(), flush=True)
    with tempfile.TemporaryDirectory() as work:
        binaries = {v: build(v, Path(work) / v) for v in versions}
        for i in range(3):
            start = i % len(versions)
            for version in versions[start:] + versions[:start]:
                cmd = [*prefix, binaries[version], "-test.run=^$", "-test.bench=^BenchmarkCheckpoint" + CASES[args.case],
                       "-test.cpu=1", "-test.benchtime=1x", "-test.count=1", "-test.benchmem"]
                print(version, "round", i + 1, flush=True)
                data = subprocess.check_output(cmd, text=True, env=dict(os.environ, TMPDIR=work))
                print(data, end="", flush=True)
                for line in data.splitlines():
                    if line.startswith("BenchmarkCheckpoint"):
                        name, _, ns, _, *rest = line.split()
                        samples.setdefault((name, version), []).append((int(ns), int(rest[-4])))
    if not samples or any(len(values) != 3 for values in samples.values()):
        raise SystemExit("incomplete benchmark output")
    for (name, version), values in sorted(samples.items()):
        times, sizes = zip(*values)
        print(f"{name} {version}: {statistics.median(times)/1e6:.3f} ms, {statistics.median(sizes):,} B/op")


if __name__ == "__main__":
    main()
