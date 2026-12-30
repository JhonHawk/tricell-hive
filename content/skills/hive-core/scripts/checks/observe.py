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
EXIT = {"unknown": 2, "busy": 2, "failure": 1, "cancelled": 1, "success": 0, "report": 5, "diagnose": 4, "progress": 3}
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
    expires: int
    window: int = 1
    baseline: int = 0
    progress: int = 0
    stalled: bool = False
    outcome: str = "running"
    code: Optional[int] = None

    def validate(self):
        require(all(map(identifier, (self.job, self.target, self.attempt))))
        require(all(type(x) is int and 0 <= x < 2**63 for x in
                    (self.wall, self.steady, self.expires, self.window, self.baseline, self.progress)))
        require(self.window > 0 and self.progress >= self.baseline and type(self.stalled) is bool)
        require(self.expires <= self.steady + INTERVAL)
        require(self.outcome in (*OUTCOMES, "running", "busy") and self.source in ("local", "external"))
        if self.outcome == "busy":
            require(self.source == "local" and self.code is None)
        elif self.source == "local" and self.outcome != "running":
            require(type(self.code) is int and 0 <= self.code <= 255)
            require(self.outcome == ("success" if self.code == 0 else "failure"))
        else:
            require(self.code is None)

    def tighten(self, wall, steady):
        earlier = min(self.expires, steady + (self.wall + INTERVAL - wall))
        if steady < self.steady:
            earlier = 0
        previous, self.expires = self.expires, max(0, earlier)
        return previous != self.expires

    def remaining(self, wall, steady):
        if steady < self.steady:
            return 0
        return max(0, min(self.wall + INTERVAL - wall, self.expires - steady))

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
        self.wall, self.steady, self.expires = wall, steady, steady + INTERVAL


@contextmanager
def directory(path, owner):
    require(identifier(owner))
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
        yield fd, hashlib.sha256(os.fsencode(path) + b"\0" + owner.encode("ascii")).hexdigest()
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


def producer_name(attempt):
    return attempt.encode("ascii").hex() + ".producer"


def producing(folder, attempt):
    try:
        source = reader(folder, producer_name(attempt))
    except (OSError, ValueError):
        return False
    with source:
        try:
            claim(source)
        except BlockingIOError:
            return True
        return False


def create(folder, name):
    flags = os.O_RDWR | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW
    return os.fdopen(os.open(name, flags, 0o600, dir_fd=folder), "w+b")


@dataclass
class Group:
    attempts: dict
    cutoffs: dict

    def constrain(self, until, wall, steady):
        if until is None:
            return INTERVAL, False
        require(0 <= until < 2**34)
        key = str(until)
        observed = steady + max(0, until * 10**9 - wall)
        previous = self.cutoffs.get(key)
        self.cutoffs[key] = observed if previous is None else min(observed, previous)
        return self.cutoffs[key] - steady, previous != self.cutoffs[key]


def record(folder, binding, group):
    require(len(group.attempts) <= LIMIT and isinstance(group.cutoffs, dict) and len(group.cutoffs) <= 64)
    for key, expiry in group.cutoffs.items():
        require(re.fullmatch("[0-9]{1,11}", key) and type(expiry) is int and 0 <= expiry < 2**65)
    for entry in group.attempts.values():
        entry.validate()
    info = os.fstat(folder)
    data = [1, binding, info.st_dev, info.st_ino, [asdict(entry) for entry in group.attempts.values()], group.cutoffs]
    raw = json.dumps(data, separators=(",", ":")).encode()
    return hashlib.sha256(raw).hexdigest().encode() + b"\n" + raw


def load(folder, binding):
    with reader(folder, "attempts") as f:
        raw = f.read(16385)
    require(len(raw) <= 16384)
    _, _, _, _, items, cutoffs = json.loads(raw.split(b"\n", 1)[-1])
    group = Group({item["attempt"]: Attempt(**item) for item in items}, cutoffs)
    require(record(folder, binding, group) == raw)
    return group


def save(folder, binding, state):
    raw = record(folder, binding, state)
    name = secrets.token_hex(12) + ".tmp"
    with create(folder, name) as f:
        f.write(raw)
        f.flush()
        os.fsync(f.fileno())
    os.replace(name, "attempts", src_dir_fd=folder, dst_dir_fd=folder)


def add(attempts, job, target, attempt, source):
    require(attempt not in attempts and len(attempts) < LIMIT)
    steady = time.monotonic_ns()
    entry = Attempt(job, target, attempt, source, time.time_ns(), steady, steady + INTERVAL)
    entry.validate()
    attempts[attempt] = entry


def produce(group: str, owner: str, job: str, target: str, attempt: str, operation: Callable[[], Optional[int]]) -> Optional[int]:
    code = None
    try:
        with directory(group, owner) as (folder, binding):
            with locked(folder):
                state = load(folder, binding)
                add(state.attempts, job, target, attempt, "local")
                lease = create(folder, producer_name(attempt))
                try:
                    claim(lease)
                    save(folder, binding, state)
                except BaseException:
                    lease.close()
                    raise
            with lease:
                code = operation()
                with locked(folder):
                    state = load(folder, binding)
                    entry = state.attempts[attempt]
                    require((entry.job, entry.target, entry.source, entry.outcome) == (job, target, "local", "running"))
                    entry.code = code
                    if code is None:
                        entry.outcome = "busy"
                    else:
                        entry.outcome = "success" if code == 0 else "failure"
                    save(folder, binding, state)
                return code
    except UNAVAILABLE:
        print("Observation unavailable. Check the original attempt before retrying.", file=sys.stderr)
        return code or 2


def update(folder, binding, args):
    with locked(folder):
        state = load(folder, binding)
        if args.action == "add":
            add(state.attempts, args.job, args.target, args.attempt, "external")
        else:
            entry = state.attempts[args.attempt]
            require((entry.job, entry.target, entry.outcome) == (args.job, args.target, "running"))
            if args.action == "finish":
                require(entry.source == "external")
                entry.outcome = args.outcome
            elif args.action == "progress":
                require(entry.progress < args.count)
                entry.progress = args.count
            else:
                entry.renew(folder, args.window)
        save(folder, binding, state)


def snapshot(folder, binding, args):
    with locked(folder):
        group = load(folder, binding)
        attempts = group.attempts
        require(all(attempts[key].outcome != "running" for key in args.seen))
        require(all(key in attempts for key in args.defer))
        wall, steady = time.time_ns(), time.monotonic_ns()
        rows = []
        delay, changed = group.constrain(args.until, wall, steady)
        for key, entry in attempts.items():
            if key in args.seen:
                continue
            if entry.outcome == "running":
                changed |= entry.tighten(wall, steady)
            state = entry.state(folder, wall, steady)
            if key in args.defer and state in ("unknown", "report"):
                continue
            remaining = entry.remaining(wall, steady)
            delay = min(delay, remaining)
            rows.append({"job": entry.job, "target": entry.target, "attempt": key, "source": entry.source,
                         "state": state, "code": entry.code, "window": entry.window, "progress": entry.progress,
                         "deadline": entry.wall + INTERVAL, "remaining_ms": remaining // 10**6})
        if changed:
            save(folder, binding, group)
    states = {r["state"] for r in rows}
    event = next((s for s in EXIT if s in states), "running" if rows else "pending")
    return {"event": event, "attempts": rows}, steady + delay


def watch(folder, binding, args):
    end = time.monotonic_ns() + INTERVAL
    while True:
        result, earliest = snapshot(folder, binding, args)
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
            cmd.set_defaults(until=None, defer=[])
            if name == "wait":
                cmd.add_argument("--until", type=int, help="earlier absolute cutoff in Unix seconds")
                cmd.add_argument("--defer", nargs="+", help="handled reports or lost producers")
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
            with directory(path, args.owner) as (folder, binding), create(folder, "attempts") as output:
                output.write(record(folder, binding, Group({}, {})))
            print(path)
        else:
            with directory(args.group, args.owner) as (folder, binding):
                if args.action in ("wait", "status"):
                    return watch(folder, binding, args)
                update(folder, binding, args)
        return 0
    except UNAVAILABLE:
        print('{"event":"unknown","attempts":[]}')
        return 2


if __name__ == "__main__":
    sys.exit(main())
