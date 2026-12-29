#!/usr/bin/env python3
"""Run the skill tests in several processes, or only those that cover some paths.

Usage: run_parallel.py [PATH...]

Without a path it runs every *_test.py file next to this script. With paths it
runs the test files that name each script, or name a script that reaches it.
A path whose tests cannot be told apart runs the whole suite, and says so.

Exit status: 0 when every discovered test ran or was skipped and none failed;
1 when a test failed, or a process ended without accounting for its tests.
"""

from collections import Counter
from concurrent.futures import ThreadPoolExecutor, as_completed
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time
import unittest

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SKILLS = ROOT / "content" / "skills"
PATTERN = "*_test.py"
WORKERS = max(1, min(8, (os.cpu_count() or 2) // 2))
BLOCK = 6
SCRIPT_SUFFIXES = {".py", ".mjs", ".js", ".sh"}


def flatten(suite):
    for item in suite:
        if isinstance(item, unittest.TestSuite):
            yield from flatten(item)
        else:
            yield item


def shares_a_fixture(cls):
    return any(getattr(cls, name).__func__ is not getattr(unittest.TestCase, name).__func__
               for name in ("setUpClass", "tearDownClass"))


def blocks_of(tests):
    """Group the test IDs into units that can run apart, shared fixtures first."""
    classes = {}
    for test in tests:
        classes.setdefault(type(test), []).append(test.id())
    whole, split = [], []
    for cls, ids in classes.items():
        module = sys.modules[cls.__module__]
        if shares_a_fixture(cls) or hasattr(module, "setUpModule"):
            whole.append(ids)
        else:
            split += [ids[i:i + BLOCK] for i in range(0, len(ids), BLOCK)]
    return sorted(whole, key=len, reverse=True) + split


class Accounted(unittest.TextTestResult):
    """Records which tests started and which a skipped class never starts."""

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.started = []
        self.skipped_groups = []

    def startTest(self, test):
        self.started.append(test.id())
        super().startTest(test)

    def addSkip(self, test, reason):
        if not isinstance(test, unittest.TestCase):
            self.skipped_groups.append(re.sub(r"^\w+ \((.+)\)$", r"\1", test.id()))
        super().addSkip(test, reason)


def work(report, ids):
    suite = unittest.defaultTestLoader.loadTestsFromNames(ids)
    result = unittest.TextTestRunner(stream=sys.stdout, resultclass=Accounted).run(suite)
    skipped = [i for i in ids if i not in result.started
               and any(i.startswith(group + ".") for group in result.skipped_groups)]
    Path(report).write_text(json.dumps({
        "started": result.started, "class_skipped": skipped, "skipped": len(result.skipped),
        "passed": result.wasSuccessful(),
    }))
    return 0 if result.wasSuccessful() else 1


def run_block(ids, folder, number):
    report, log = Path(folder) / f"{number}.json", Path(folder) / f"{number}.log"
    # A file, not a pipe: a process that a test left behind would hold a pipe open.
    with open(log, "wb") as out:
        status = subprocess.run([sys.executable, str(Path(__file__).resolve()), "--worker", str(report), *ids],
                                cwd=ROOT, stdin=subprocess.DEVNULL, stdout=out,
                                stderr=subprocess.STDOUT).returncode
    try:
        told = json.loads(report.read_text())
    except (OSError, ValueError):
        told = {"started": [], "class_skipped": [], "skipped": 0, "passed": False}
    missing = sorted((Counter(ids) - Counter(told["started"]) - Counter(told["class_skipped"])).elements())
    problem = ""
    if missing:
        problem = (f"a test process ended with exit {status} without accounting for "
                   f"{len(missing)} of its {len(ids)} tests:\n  " + "\n  ".join(missing))
    elif told["passed"] and status:
        problem = f"a test process ended with exit {status} after its tests passed:\n  " + "\n  ".join(ids)
    return told, log.read_text(errors="replace"), problem


def names(text, path):
    """Whether text names the file, or loads it as a module by its bare name."""
    if re.search(rf"(?<![\w.-]){re.escape(path.name)}(?!\w)", text):
        return True
    stem = re.escape(path.stem)
    return path.suffix == ".py" and bool(
        re.search(rf"""["']{stem}["']|^\s*(?:import|from)\s+{stem}\b""", text, re.M))


def tests_for(path):
    """The test files that cover a script or test file; none when it cannot tell."""
    path = path if path.is_absolute() else ROOT / path
    tests = {p: p.read_text(errors="replace") for p in sorted(HERE.glob(PATTERN))}
    if path in tests:
        return {path}
    helpers = [p for p in HERE.glob("*.py") if p not in tests]
    scripts = [p for p in SKILLS.glob("*/scripts/**/*") if p.suffix in SCRIPT_SUFFIXES and p.is_file()]
    if path not in helpers and not (path.is_relative_to(SKILLS) and "scripts" in path.relative_to(SKILLS).parts):
        return set()
    sources = {p: p.read_text(errors="replace") for p in helpers + scripts}
    reached, queue = {path}, [path]
    while queue:
        current = queue.pop()
        for other, text in sources.items():
            if other not in reached and names(text, current):
                reached.add(other)
                queue.append(other)
    return {test for test, text in tests.items() if any(names(text, p) for p in reached)}


def select(paths):
    """The test file names to run, or None for the whole suite."""
    chosen = set()
    for path in paths:
        found = tests_for(Path(path))
        if not found:
            print(f"Whole suite: no test file can be tied to {path}")
            return None
        chosen |= found
    picked = sorted(p.name for p in chosen)
    print(f"Selected {len(picked)} test files: {', '.join(picked)}")
    return picked


def main(paths):
    picked = select(paths) if paths else None
    loader = unittest.TestLoader()
    tests = []
    for pattern in picked or [PATTERN]:
        tests += flatten(loader.discover(str(HERE), pattern=pattern))
    if loader.errors:
        print("\n".join(loader.errors))
        print("FAILED: some test files could not be loaded")
        return 1
    if not tests:
        print("FAILED: no test was discovered")
        return 1
    began = time.monotonic()
    blocks = blocks_of(tests)
    ran = skipped = failed = 0
    with tempfile.TemporaryDirectory(prefix="hive-skill-tests-") as folder, \
            ThreadPoolExecutor(WORKERS) as pool:
        running = [pool.submit(run_block, ids, folder, n) for n, ids in enumerate(blocks)]
        try:
            for future in as_completed(running):
                told, output, problem = future.result()
                ran += len(told["started"])
                skipped += told["skipped"]
                if problem or not told["passed"]:
                    failed += 1
                    print(output.rstrip())
                    if problem:
                        print(problem)
                    sys.stdout.flush()
        except BaseException:
            pool.shutdown(cancel_futures=True)
            raise
    print(f"\nRan {ran} tests in {time.monotonic() - began:.3f}s "
          f"({len(tests)} discovered, {WORKERS} processes)")
    if failed:
        print(f"FAILED ({failed} of {len(blocks)} test processes)")
        return 1
    print(f"OK (skipped={skipped})" if skipped else "OK")
    return 0


if __name__ == "__main__":
    if sys.argv[1:2] == ["--worker"]:
        sys.exit(work(sys.argv[2], sys.argv[3:]))
    sys.exit(main(sys.argv[1:]))
