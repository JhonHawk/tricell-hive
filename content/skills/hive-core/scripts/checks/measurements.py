"""Run one fresh measurement or validate the current series without running it."""
import argparse
from contextlib import contextmanager
from dataclasses import asdict, dataclass, field
import fcntl
import importlib.util
import json
import math
import os
from pathlib import Path
import re
import shutil
import stat
import statistics
import subprocess
import sys
import tempfile


def runner():
    spec = importlib.util.spec_from_file_location("run_check", Path(__file__).resolve().with_name("run_check.py"))
    module = importlib.util.module_from_spec(spec)
    sys.dont_write_bytecode = True
    spec.loader.exec_module(module)
    return module


checks = runner()
DIGEST = r"[0-9a-f]{64}"


def require(condition):
    if not condition:
        raise ValueError("Unverifiable measurement")


def token(value):
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}", value):
        raise argparse.ArgumentTypeError("Use a short identifier without spaces.")
    return value


def parse(argv):
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("action", choices=["run", "status"])
    for flag in ("series", "target", "unit"):
        parser.add_argument("--" + flag, required=True, type=token)
    parser.add_argument("--required", required=True, type=int)
    parser.add_argument("--attempt", type=token, help="Unique invocation ID, only for run")
    parser.add_argument("--revision", action="append", type=token, help="Verified live revision (repeatable)")
    parser.add_argument("--input", action="append", type=Path, help="Material file outside Git (repeatable)")
    parser.add_argument("--self-contained", action="store_true", help="Only Git, the environment and the executable")
    if "--" not in argv:
        parser.parse_args(argv)
        parser.error("Supply the measurement command after --, including for status.")
    split = argv.index("--")
    args, command = parser.parse_args(argv[:split]), argv[split + 1:]
    if not command or args.required < 1 or bool(args.attempt) != (args.action == "run"):
        parser.error("Use a positive count, a command and, only for run, an attempt ID.")
    if bool(args.input or args.revision) == args.self_contained:
        parser.error("Declare material inputs or explicitly mark the command self-contained.")
    return args, command


def unique(pairs):
    data = dict(pairs)
    require(len(data) == len(pairs))
    return data


def number(value):
    return type(value) in (float, int) and math.isfinite(value)


@dataclass
class Series:
    key: str
    state: str = ""
    attempts: list = field(default_factory=list)
    sources: list = field(default_factory=list)
    samples: list = field(default_factory=list)

    def validate(self, key):
        require(self.key == key and (self.state == "" or re.fullmatch(DIGEST, self.state)))
        for items in (self.attempts, self.sources):
            require(isinstance(items, list) and len(items) == len(set(items)))
            require(all(re.fullmatch(DIGEST, item) for item in items))
        require(isinstance(self.samples, list) and len(self.samples) <= len(self.sources) <= len(self.attempts))
        require(all(number(value) for value in self.samples))

    def observe(self, raw):
        try:
            item = json.loads(raw, object_pairs_hook=unique)
        except (ValueError, RecursionError):
            return None, False
        run = item.get("run") if isinstance(item, dict) else None
        if not isinstance(run, str) or not run.strip():
            return None, False
        try:
            source = checks.sha(run.encode("utf-8"))
        except UnicodeError:
            return None, False
        if source in self.sources:
            return item, True
        self.sources.append(source)
        return item, False

    def record(self, item, revisions, duplicate):
        require(item is not None)
        if revisions:
            require(item.pop("revisions", None) == revisions)
        require(set(item) == {"run", "fresh", "value"})
        require(type(item["fresh"]) is bool and number(item["value"]))
        if duplicate:
            return "duplicate"
        if not item["fresh"]:
            return "cached"
        self.samples.append(item["value"])
        return "recorded"

    def report(self, required, result):
        values = self.samples[-required:]
        complete = len(values) == required
        data = {"result": result, "status": "complete" if complete else "pending", "count": len(values),
                "required": required, "record": self.key, "state": self.state}
        if complete:
            ordered = sorted(values)
            middle = ordered[(required - 1) // 2:required // 2 + 1]
            data.update(median=statistics.mean(middle), min=ordered[0], max=ordered[-1])
        print(json.dumps(data, allow_nan=False))
        return 0 if complete else 1


def owned(fd):
    info = os.fstat(fd)
    require(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid()
            and info.st_nlink == 1 and not info.st_mode & 0o077)


@contextmanager
def exclusive(path):
    flags = os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW | os.O_NONBLOCK
    with os.fdopen(os.open(path.with_suffix(".lock"), flags, 0o600), "r+b") as lock:
        owned(lock.fileno())
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        yield


def encode(series):
    return json.dumps(asdict(series), sort_keys=True, allow_nan=False, separators=(",", ":"))


def read(path, key):
    try:
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except FileNotFoundError:
        return Series(key)
    with os.fdopen(fd) as stream:
        owned(fd)
        data = json.load(stream, object_pairs_hook=unique)
    require(isinstance(data, dict) and set(data) == {"record", "digest"})
    series = Series(**data["record"])
    series.validate(key)
    require(data["digest"] == checks.sha(encode(series)))
    return series


def save(path, series):
    fd, tmp = tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd, "w") as stream:
            json.dump({"record": asdict(series), "digest": checks.sha(encode(series))}, stream, allow_nan=False)
            stream.flush()
            os.fsync(fd)
        os.replace(tmp, path)
    finally:
        Path(tmp).unlink(missing_ok=True)


def file_state(root, name):
    with checks.file_parent(root, name) as (folder, leaf):
        info = os.lstat(leaf, dir_fd=folder)
        digest = checks.file_digest(folder, leaf, info)
        end = os.lstat(leaf, dir_fd=folder)
    require(digest and os.path.samestat(info, end) and info.st_ctime_ns == end.st_ctime_ns
            and info.st_mtime_ns == end.st_mtime_ns and info.st_size == end.st_size and info.st_mode == end.st_mode)
    return checks.sha(name, info.st_dev, info.st_ino, info.st_mode, info.st_ctime_ns, info.st_mtime_ns, digest)


def artifact(path):
    path = path.absolute()
    require(path.resolve(strict=True) == path and stat.S_ISREG(path.lstat().st_mode))
    return file_state(b"/", os.fsencode(path).lstrip(b"/"))


def working_files(store):
    names = checks.git_output(["ls-files", "--cached", "--others", "--exclude-standard", "-z"], store.top)
    require(names is not None)
    root = os.fsencode(store.top)
    files = []
    for name in names.split(b"\0"):
        if not name:
            continue
        try:
            files.append(file_state(root, name))
        except (FileNotFoundError, NotADirectoryError):
            files.append(checks.sha(name, "absent"))
    return checks.sha(*files)


def fingerprint(store, args, command):
    tool = shutil.which(command[0])
    require(tool)
    files = [artifact(Path(tool).resolve(strict=True))]
    files.extend(artifact(p) for p in args.input or [])
    tree = store.fingerprint(set())
    require(tree is not None)
    return checks.sha(store.key, tree, working_files(store), args.unit, args.required, *files, "", *(args.revision or []))


def measure(path, series, store, args, command):
    attempt = checks.sha(args.attempt)
    if attempt in series.attempts:
        series.report(args.required, "duplicate")
        return 0
    series.attempts.append(attempt)
    streak, series.samples = series.samples, []
    save(path, series)
    output = bytearray()
    code, _ = checks.run_process(command, output.extend, 4096)
    item, duplicate = series.observe(output)
    if item is not None and not duplicate:
        save(path, series)
    if code:
        series.report(args.required, "failed")
        return code
    if fingerprint(store, args, command) != series.state:
        series.report(args.required, "changed")
        return 1
    series.samples = streak
    result = series.record(item, args.revision, duplicate)
    save(path, series)
    series.report(args.required, result)
    return 0


def main(argv):
    args, command = parse(argv)
    try:
        store = checks.Store(command)
        require(store.top and store.dir and not Path(store.dir).stat().st_mode & 0o077)
        key = checks.sha(store.cwd, args.series, args.target)
        path = Path(store.dir) / ("series-" + key + ".json")
        with exclusive(path):
            series = read(path, key)
            try:
                state = fingerprint(store, args, command)
            except (OSError, ValueError):
                series.state, series.samples = "", []
                save(path, series)
                raise
            if series.state != state:
                series.state, series.samples = state, []
                save(path, series)
            if args.action == "status":
                return series.report(args.required, "checked")
            if store.lock("") or not store.locked:
                raise BlockingIOError
            try:
                return measure(path, series, store, args, command)
            finally:
                store.unlock()
    except BlockingIOError:
        print('{"status":"pending","result":"busy"}')
        return 75
    except (OSError, ValueError, TypeError, OverflowError, RecursionError, subprocess.SubprocessError):
        print('{"status":"pending","result":"unverified"}')
        return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
