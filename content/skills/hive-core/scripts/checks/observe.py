"""Wait for existing attempts without stopping, restarting or signalling their producers."""
import argparse
from contextlib import contextmanager
from dataclasses import asdict, dataclass
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import stat
import sys
import tempfile
import time
from typing import Callable, Optional


INTERVAL = 300 * 10**9
LIMIT = 16
OUTCOMES = ("success", "failure", "cancelled")
EXIT = {"unknown": 2, "failure": 1, "cancelled": 1, "success": 0, "report": 5, "diagnose": 4, "progress": 3}
UNAVAILABLE = (OSError, TypeError, ValueError, KeyError, OverflowError, RecursionError)


def require(valid):
    if not valid:
        raise ValueError("Unknown observation")


def identifier(value):
    return isinstance(value, str) and re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,47}", value)


@dataclass
class Attempt:
    job: str
    target: str
    attempt: str
    source: str
    wall: int
    steady: int
    window: int = 1
    baseline: int = 0
    progress: int = 0
    stalled: bool = False
    outcome: str = "running"
    code: Optional[int] = None

    def validate(self):
        require(all(map(identifier, (self.job, self.target, self.attempt))))
        require(all(type(x) is int and 0 <= x < 2**63 for x in
                    (self.wall, self.steady, self.window, self.baseline, self.progress)))
        require(self.window > 0 and self.progress >= self.baseline and type(self.stalled) is bool)
        require(self.outcome in (*OUTCOMES, "running") and self.source in ("local", "external"))
        if self.source == "local" and self.outcome != "running":
            require(type(self.code) is int and 0 <= self.code <= 255)
            require(self.outcome == ("success" if self.code == 0 else "failure"))
        else:
            require(self.code is None)

    def remaining(self, wall, steady):
        if steady < self.steady:
            return 0
        return max(0, INTERVAL - max(wall - self.wall, steady - self.steady))

    def state(self, folder, wall, steady):
        if self.outcome != "running":
            return self.outcome
        if self.source == "local" and not producing(folder, self.attempt):
            return "unknown"
        if self.remaining(wall, steady):
            return "running"
        if self.progress > self.baseline:
            return "progress"
        return "report" if self.stalled else "diagnose"

    def renew(self, folder, window):
        wall, steady = time.time_ns(), time.monotonic_ns()
        state = self.state(folder, wall, steady)
        require(self.window == window and state in ("progress", "diagnose"))
        self.stalled = state == "diagnose"
        self.baseline = self.progress
        self.window += 1
        self.wall, self.steady = wall, steady


@contextmanager
def directory(path):
    require(os.path.isabs(path) and os.path.basename(path).startswith("hive-observe-"))
    require(os.path.realpath(path) == path)
    fd = os.open("/", os.O_DIRECTORY)
    try:
        for part in Path(path).parts[1:]:
            child = os.open(part, os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
            os.close(fd)
            fd = child
        info = os.fstat(fd)
        require(info.st_uid == os.getuid() and stat.S_IMODE(info.st_mode) == 0o700)
        yield fd
    finally:
        os.close(fd)


def claim(fd):
    fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)


@contextmanager
def locked(fd):
    for _ in range(50):
        try:
            claim(fd)
            break
        except BlockingIOError:
            time.sleep(0.01)
    else:
        raise BlockingIOError
    try:
        yield
    finally:
        fcntl.flock(fd, fcntl.LOCK_UN)


def reader(folder, name):
    fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=folder)
    info = os.fstat(fd)
    if not (stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid()
            and info.st_nlink == 1 and not info.st_mode & 0o077):
        os.close(fd)
        raise ValueError("Invalid source")
    return os.fdopen(fd, "rb")


def producing(folder, attempt):
    with reader(folder, attempt + ".producer") as source:
        try:
            claim(source)
        except BlockingIOError:
            return True
        return False


def create(folder, name):
    flags = os.O_RDWR | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW
    return os.fdopen(os.open(name, flags, 0o600, dir_fd=folder), "w+b")


def record(folder, owner, attempts):
    require(identifier(owner) and len(attempts) <= LIMIT)
    for entry in attempts.values():
        entry.validate()
    info = os.fstat(folder)
    data = [1, owner, info.st_dev, info.st_ino, [asdict(entry) for entry in attempts.values()]]
    raw = json.dumps(data, separators=(",", ":")).encode()
    return hashlib.sha256(raw).hexdigest().encode() + b"\n" + raw


def load(folder, owner):
    with reader(folder, "attempts") as f:
        raw = f.read(16385)
    require(len(raw) <= 16384)
    _, _, _, _, items = json.loads(raw.split(b"\n", 1)[-1])
    attempts = {item["attempt"]: Attempt(**item) for item in items}
    require(record(folder, owner, attempts) == raw)
    return attempts


def save(folder, owner, attempts):
    raw = record(folder, owner, attempts)
    name = secrets.token_hex(12) + ".tmp"
    with create(folder, name) as f:
        f.write(raw)
        f.flush()
        os.fsync(f.fileno())
    os.replace(name, "attempts", src_dir_fd=folder, dst_dir_fd=folder)


def add(attempts, job, target, attempt, source):
    require(attempt not in attempts and len(attempts) < LIMIT)
    entry = Attempt(job, target, attempt, source, time.time_ns(), time.monotonic_ns())
    entry.validate()
    attempts[attempt] = entry


def produce(group: str, owner: str, job: str, target: str, attempt: str, operation: Callable[[], int]) -> int:
    code = None
    try:
        with directory(group) as folder:
            with locked(folder):
                attempts = load(folder, owner)
                add(attempts, job, target, attempt, "local")
                lease = create(folder, attempt + ".producer")
                try:
                    claim(lease)
                    save(folder, owner, attempts)
                except BaseException:
                    lease.close()
                    raise
            with lease:
                code = operation()
                with locked(folder):
                    attempts = load(folder, owner)
                    entry = attempts[attempt]
                    require((entry.job, entry.target, entry.source, entry.outcome) == (job, target, "local", "running"))
                    entry.code = code
                    entry.outcome = "success" if code == 0 else "failure"
                    save(folder, owner, attempts)
                return code
    except UNAVAILABLE:
        print("Observation unavailable. Check the original attempt before retrying.", file=sys.stderr)
        return code or 2


def update(folder, args):
    with locked(folder):
        attempts = load(folder, args.owner)
        if args.action == "add":
            add(attempts, args.job, args.target, args.attempt, "external")
        else:
            entry = attempts[args.attempt]
            require((entry.job, entry.target, entry.outcome) == (args.job, args.target, "running"))
            if args.action == "finish":
                require(entry.source == "external")
                entry.outcome = args.outcome
            elif args.action == "progress":
                require(entry.progress < args.count)
                entry.progress = args.count
            else:
                entry.renew(folder, args.window)
        save(folder, args.owner, attempts)


def snapshot(folder, owner, seen):
    with locked(folder):
        attempts = load(folder, owner)
        require(all(attempts[key].outcome in OUTCOMES for key in seen))
        wall, steady = time.time_ns(), time.monotonic_ns()
        rows, delay = [], INTERVAL
        for key, entry in attempts.items():
            if key in seen:
                continue
            state = entry.state(folder, wall, steady)
            remaining = entry.remaining(wall, steady)
            delay = min(delay, remaining)
            rows.append({"job": entry.job, "target": entry.target, "attempt": key, "source": entry.source,
                         "state": state, "code": entry.code, "window": entry.window, "progress": entry.progress,
                         "deadline": entry.wall + INTERVAL, "remaining_ms": remaining // 10**6})
    states = {r["state"] for r in rows}
    event = next((s for s in EXIT if s in states), "running" if rows else "pending")
    return {"event": event, "attempts": rows}, steady + delay


def watch(folder, args):
    require(0 < args.within <= 300)
    end = time.monotonic_ns() + args.within * 10**9
    while True:
        result, earliest = snapshot(folder, args.owner, args.seen)
        end = min(end, earliest)
        remaining = end - time.monotonic_ns()
        if args.action == "status" or result["event"] != "running":
            break
        if remaining <= 0:
            result["event"] = "limit"
            break
        time.sleep(min(1, remaining / 10**9))
    print(json.dumps(result, separators=(",", ":")))
    return 0 if args.action == "status" else EXIT.get(result["event"], 2)


def parse(argv):
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    commands = parser.add_subparsers(dest="action", required=True)
    for name in ("init", "wait", "status", "add", "progress", "finish", "renew"):
        cmd = commands.add_parser(name, allow_abbrev=False)
        if name != "init":
            cmd.add_argument("group")
        cmd.add_argument("owner")
        if name in ("wait", "status"):
            cmd.add_argument("--seen", nargs="+", default=[])
            if name == "wait":
                cmd.add_argument("--within", type=int, default=300, help="earlier return in 1 to 300 seconds")
            else:
                cmd.set_defaults(within=300)
        elif name != "init":
            cmd.add_argument("job")
            cmd.add_argument("target")
            cmd.add_argument("attempt")
            if name == "progress":
                cmd.add_argument("count", type=int)
            elif name == "finish":
                cmd.add_argument("outcome", choices=OUTCOMES)
            elif name == "renew":
                cmd.add_argument("window", type=int)
    return parser.parse_args(argv)


def main(argv=None):
    args = parse(argv)
    try:
        if args.action == "init":
            require(identifier(args.owner))
            path = tempfile.mkdtemp(prefix="hive-observe-", dir=os.path.realpath(tempfile.gettempdir()))
            with directory(path) as folder, create(folder, "attempts") as output:
                output.write(record(folder, args.owner, {}))
            print(path)
        else:
            with directory(args.group) as folder:
                if args.action in ("wait", "status"):
                    return watch(folder, args)
                update(folder, args)
        return 0
    except UNAVAILABLE:
        print('{"event":"unknown","attempts":[]}')
        return 2


if __name__ == "__main__":
    sys.exit(main())
