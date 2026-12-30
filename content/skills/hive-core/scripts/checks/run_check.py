#!/usr/bin/env python3
"""Run a check with its whole output in a capped log, then show the log's end.

Usage: run_check.py [--observe GROUP OWNER JOB TARGET ATTEMPT] [--log PATH]
                    [--max-bytes N] [--tail N | --grep REGEX] [--fresh] -- COMMAND [ARGS...]
       run_check.py --output-worktree DIR --output-root PATH [--output-root PATH]...
                    [--previous-output SHA256] [--max-bytes N] [--fresh] -- COMMAND [ARGS...]

Output supervision returns a JSON receipt. Only an executed check can
produce a new proof. A reused result leaves the previous proof unchanged.

The command runs without a shell, in its own process group, with stdin from
/dev/null and stdout and stderr in the log. The log is closed before its end
is shown, so nothing this script prints can reach the log.

In a git repository, a passing run is remembered by a fingerprint of the
command, the folder, the tree (commit, staged, unstaged and untracked files
that are not ignored) and the environment. The same command on the same
fingerprint is not run again: the helper shows the earlier log, filtered by
this call's --tail or --grep, unless --fresh is given. A run of the same
command in the same folder that is still going is not started twice. The
records hold hashes, never the command's text or the environment's values.

Exit status: the command's own; 128+n when signal n ended it; 127 when it
cannot start; 125 when the cap stopped it; 75 when the same check is already
running; 2 for a usage error.
"""

import argparse
from contextlib import contextmanager
import datetime
import errno
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import select
import signal
import stat
import subprocess
import sys
import tempfile
import time
from typing import Callable, NamedTuple, Optional, Sequence, Tuple

DEFAULT_MAX_BYTES = 64 * 1024 * 1024
SHOWN_BYTES = 16 * 1024
GRACE_SECONDS = 5.0
CHUNK = 64 * 1024
RUNNING = 75


def parse(argv):
    if "--" not in argv:
        print("run_check: put the command after --", file=sys.stderr)
        sys.exit(2)
    split = argv.index("--")
    command = argv[split + 1:]
    parser = argparse.ArgumentParser(prog="run_check.py", description=__doc__.splitlines()[0])
    parser.add_argument("--observe", nargs=5, metavar=("GROUP", "OWNER", "JOB", "TARGET", "ATTEMPT"),
                        help="reserve a local attempt and record this check's exit status")
    parser.add_argument("--log", help="log path to create; refuses an existing file or link")
    parser.add_argument("--max-bytes", type=int, default=DEFAULT_MAX_BYTES, help="stop the command past this many bytes of output")
    shown = parser.add_mutually_exclusive_group()
    shown.add_argument("--tail", type=int, help="lines of the log's end to show")
    shown.add_argument("--grep", help="show the log's lines that match this regular expression instead")
    parser.add_argument("--fresh", action="store_true", help="run even when a passing run of the same check matches this tree")
    parser.add_argument("--output-worktree", metavar="DIR", help="supervise ignored output in this absolute linked worktree")
    parser.add_argument("--output-root", action="append", metavar="PATH", help="relative disposable output path, repeatable")
    parser.add_argument("--previous-output", metavar="SHA256", help="this work's prior output proof")
    args = parser.parse_args(argv[:split])
    if args.output_worktree is not None or args.output_root or args.previous_output is not None:
        if not args.output_worktree or not args.output_root:
            parser.error("--output-worktree and --output-root must be supplied together")
        if args.observe or args.log is not None or args.tail is not None or args.grep is not None:
            parser.error("--output-worktree returns a receipt and cannot be combined with observation or log options")
    if args.tail is None:
        args.tail = 40
    if not command:
        parser.error("no command after --")
    if args.max_bytes <= 0 or args.tail <= 0:
        parser.error("--max-bytes and --tail must be positive")
    if args.grep is not None:
        try:
            args.grep = re.compile(args.grep)
        except re.error as err:
            parser.error(f"--grep: {err}")
    return args, command


def open_log(path):
    if path:
        flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0)
        return os.open(path, flags, 0o600), path
    return tempfile.mkstemp(prefix="hive-check-", suffix=".log")


def kill_group(pgid, sig):
    try:
        os.killpg(pgid, sig)
    except (ProcessLookupError, PermissionError):
        pass


def guard_launcher(alive_fd):
    """Return a preexec hook that forks a guard into the command's new session.

    A helper killed by SIGKILL never runs its cleanup, and the host's group
    kill no longer reaches a command in its own session. The guard blocks on a
    pipe whose only writer is the helper; the kernel closes it when the helper
    dies in any way, and the guard then kills the command's group. It is forked
    twice so that init adopts it: a command that waits for all its children
    must not wait for the guard. Without a guard the check still runs.
    """

    def launch():
        try:
            middle = os.fork()
        except OSError:
            return
        if middle != 0:
            os.waitpid(middle, 0)
            return
        try:
            if os.fork() != 0:
                return
            for fd in sorted(int(name) for name in os.listdir("/dev/fd")):
                if fd > 2 and fd != alive_fd:
                    try:
                        os.close(fd)
                    except OSError:
                        pass
            null = os.open(os.devnull, os.O_RDWR)
            for fd in (0, 1, 2):
                os.dup2(null, fd)
            while os.read(alive_fd, 1):
                pass
            os.killpg(0, signal.SIGKILL)
        finally:
            os._exit(0)

    return launch


def end_of_log(path, lines):
    size = os.path.getsize(path)
    with open(path, "rb") as f:
        f.seek(max(0, size - SHOWN_BYTES))
        data = f.read()
    if size > len(data) and b"\n" in data[:-1]:
        data = data[data.index(b"\n") + 1:]
    return b"".join(data.splitlines(keepends=True)[-lines:])


def matching_lines(path, regex):
    out, total = [], 0
    with open(path, "rb") as f:
        for raw in f:
            if regex.search(raw.decode("utf-8", errors="replace")):
                piece = raw[:SHOWN_BYTES - total]
                out.append(piece)
                total += len(piece)
                if len(out) >= 40 or total >= SHOWN_BYTES:
                    break
    return b"".join(out)


def show(data):
    if data and not data.endswith(b"\n"):
        data += b"\n"
    sys.stdout.buffer.write(data)
    sys.stdout.flush()


NOFOLLOW = getattr(os, "O_NOFOLLOW", 0)
SHELL_VARIABLES = {"OLDPWD", "PWD", "SHLVL", "_"}
STALE_LOCK_SECONDS = 60
STATE_OFF = "run_check: cannot write its state; reuse and the lock are off for this run"


def git_output(args, cwd):
    try:
        done = subprocess.run(["git", *args], cwd=cwd, capture_output=True, stdin=subprocess.DEVNULL, timeout=120)
    except (OSError, subprocess.SubprocessError):
        return None
    return done.stdout if done.returncode == 0 else None


def sha(*parts):
    digest = hashlib.sha256()
    for part in parts:
        digest.update(part if isinstance(part, bytes) else str(part).encode("utf-8", "surrogateescape"))
        digest.update(b"\0")
    return digest.hexdigest()


@contextmanager
def file_parent(root, name):
    parts = name.split(b"/")
    if any(p in (b"", b".", b"..") for p in parts):
        raise ValueError("Expected a relative file path")
    flags = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW
    folder = os.open(root, flags)
    try:
        for part in parts[:-1]:
            try:
                child = os.open(part, flags, dir_fd=folder)
            except OSError as error:
                if error.errno == errno.ELOOP:
                    raise NotADirectoryError from error
                raise
            os.close(folder)
            folder = child
        yield folder, parts[-1]
    finally:
        os.close(folder)


def file_digest(folder, name, info):
    if stat.S_ISLNK(info.st_mode):
        return b"link\0" + os.readlink(name, dir_fd=folder)
    if not stat.S_ISREG(info.st_mode):
        return None
    digest = hashlib.sha256()
    fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=folder)
    with os.fdopen(fd, "rb") as f:
        if not os.path.samestat(info, os.fstat(fd)):
            return None
        for chunk in iter(lambda: f.read(CHUNK), b""):
            digest.update(chunk)
    return digest.digest()


def file_id(path):
    try:
        info = os.lstat(path)
    except OSError:
        return None
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid():
        return None
    return [info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns]


class Store:
    """Where the records and locks of one check live, or why there is none."""

    def __init__(self, command):
        self.cwd = os.path.realpath(os.getcwd())
        self.top = None
        self.dir = None
        self.locked = None
        found = git_output(["rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir"], self.cwd)
        lines = found.decode("utf-8", "surrogateescape").splitlines() if found else []
        if len(lines) == 2:
            self.top = lines[0]
            target = os.path.join(os.path.realpath(lines[1]), "hive", "checks")
        else:
            target = os.path.join(os.path.realpath(tempfile.gettempdir()), f"hive-checks-{os.getuid()}")
        self.key = sha(*command, "", self.cwd, self.top or "")
        if private_dir(target):
            self.dir = target
        else:
            self.off()

    def off(self):
        self.dir = None
        print(STATE_OFF, file=sys.stderr)

    def path(self, suffix):
        return os.path.join(self.dir, self.key + suffix)

    def earlier(self):
        return read_json(self.path(".json")) if self.dir else None

    def inside(self, log):
        """The path of log relative to the work tree, when it lies inside it."""
        if not isinstance(log, str) or not log or self.top is None:
            return None
        rel = os.path.relpath(os.path.realpath(log), self.top)
        return None if rel.startswith(os.pardir) else os.fsencode(rel)

    def fingerprint(self, skip):
        """The index, the work tree and the environment a run saw; None when they cannot be pinned."""
        if self.top is None:
            return None
        head = git_output(["rev-parse", "--verify", "-q", "HEAD"], self.top) or b"unborn"
        index = git_output(["ls-files", "-s", "-z"], self.top)
        tags = git_output(["ls-files", "-v", "-z"], self.top)
        diff = git_output(["diff", "--binary", "--no-ext-diff", "--no-textconv", "--no-color",
                           "--ignore-submodules=none"], self.top)
        others = git_output(["ls-files", "--others", "--exclude-standard", "-z"], self.top)
        if None in (index, tags, diff, others) or any(e.startswith(b"160000 ") for e in index.split(b"\0")):
            return None
        hidden = [e[2:] for e in tags.split(b"\0") if e[:1].islower() or e[:1] == b"S"]
        root = os.fsencode(self.top)
        files = []
        for name in sorted(set(hidden) | {n for n in others.split(b"\0") if n}):
            if name in skip:
                continue
            try:
                with file_parent(root, name) as (folder, leaf):
                    digest = file_digest(folder, leaf, os.lstat(leaf, dir_fd=folder))
            except (FileNotFoundError, NotADirectoryError):
                digest = b"missing"
            except (OSError, ValueError):
                return None
            if digest is None:
                return None
            files.append(name + b"\0" + digest)
        env = sha(*sorted(f"{k}={v}" for k, v in os.environ.items() if k not in SHELL_VARIABLES))
        return sha(head.strip(), index, diff, *files, env)

    def reusable(self, record, fingerprint):
        if not record or fingerprint is None or record.get("state") != fingerprint:
            return None
        if type(record.get("exit")) is not int or record["exit"] != 0:
            return None
        log = record.get("log")
        if not isinstance(log, str) or file_id(log) is None or file_id(log) != record.get("log_id"):
            return None
        return record

    def record(self, fingerprint, code, log):
        if self.dir is None or self.top is None:
            return
        data = {"state": fingerprint or "changed", "exit": code, "log": log, "log_id": file_id(log), "finished": now()}
        write_json(self.path(".json"), data)

    def lock(self, log):
        """Take the lock; return the holder's record when another live run has it."""
        if self.dir is None:
            return None
        path = self.path(".lock")
        data = json.dumps({"pid": os.getpid(), "start": process_start(os.getpid()), "log": log, "started": now()})
        for _ in range(3):
            try:
                fd, tmp = tempfile.mkstemp(dir=self.dir, suffix=".tmp")
                try:
                    with os.fdopen(fd, "w") as f:
                        f.write(data)
                    os.link(tmp, path)
                finally:
                    os.unlink(tmp)
            except FileExistsError:
                if not os.path.isfile(path) or os.path.islink(path):
                    break
                holder = self.holder(path)
                if holder is not None:
                    return holder
                continue
            except OSError:
                self.off()
                return None
            self.locked = path
            return None
        self.off()
        return None

    def holder(self, path):
        """The live run that holds the lock at path, or None after removing a stale one."""
        try:
            info = os.lstat(path)
        except FileNotFoundError:
            return None
        holder = read_json(path)
        if holder is None and time.time() - info.st_mtime < STALE_LOCK_SECONDS:
            return {"pid": "?", "log": None}
        if holder is not None and holder_alive(holder):
            return holder
        try:
            if os.lstat(path).st_ino == info.st_ino:
                os.unlink(path)
        except OSError:
            pass
        return None

    def unlock(self):
        if self.locked and (read_json(self.locked) or {}).get("pid") == os.getpid():
            try:
                os.unlink(self.locked)
            except OSError:
                pass
        self.locked = None


def private_dir(path):
    """Create path, and its parent when missing, with no link on the way; only this user may own path."""
    try:
        for part in (os.path.dirname(path), path):
            if not os.path.lexists(part):
                os.mkdir(part, 0o700)
            info = os.lstat(part)
            if os.path.realpath(part) != part or not stat.S_ISDIR(info.st_mode):
                return False
        if info.st_uid != os.getuid():
            return False
    except OSError:
        return False
    return os.access(path, os.W_OK | os.X_OK)


def read_json(path):
    try:
        fd = os.open(path, os.O_RDONLY | NOFOLLOW)
        with os.fdopen(fd) as f:
            data = json.load(f)
    except (OSError, ValueError):
        return None
    return data if isinstance(data, dict) else None


def write_json(path, data):
    try:
        fd, tmp = tempfile.mkstemp(dir=os.path.dirname(path), suffix=".tmp")
        with os.fdopen(fd, "w") as f:
            json.dump(data, f)
        os.replace(tmp, path)
    except OSError:
        pass


def now():
    return datetime.datetime.now().astimezone().isoformat(timespec="seconds")


def process_start(pid):
    """The start time of pid as the system reports it, or None when it cannot be read."""
    try:
        with open(f"/proc/{pid}/stat", "rb") as f:
            return f.read().rsplit(b")", 1)[1].split()[19].decode()
    except (OSError, IndexError):
        pass
    try:
        done = subprocess.run(["ps", "-o", "lstart=", "-p", str(pid)], capture_output=True, text=True,
                              env={**os.environ, "LC_ALL": "C"}, stdin=subprocess.DEVNULL, timeout=10)
    except (OSError, subprocess.SubprocessError):
        return None
    return done.stdout.strip() or None


def holder_alive(holder):
    pid = holder.get("pid")
    if type(pid) is not int or pid <= 0:
        return False
    try:
        os.kill(pid, 0)
    except PermissionError:
        pass
    except (OSError, OverflowError, ValueError):
        return False
    recorded = holder.get("start")
    start = process_start(pid)
    return recorded is None or start is None or start == recorded


class CheckResult(NamedTuple):
    code: Optional[int]
    log: Optional[str]
    source: str


def show_result(args, path):
    if args.grep is not None:
        show(matching_lines(path, args.grep))
    else:
        show(end_of_log(path, args.tail))


def run(args, command):
    store = Store(command)
    holder = store.lock(args.log or "")
    if holder:
        if not args.output_worktree:
            print(f"run_check: already running as pid {holder.get('pid')}; log: {holder.get('log') or '?'}; "
                  "wait for it and read that log", file=sys.stderr)
        return CheckResult(None, None, "running")
    try:
        earlier = store.earlier()
        skip = {p for p in (store.inside(args.log), store.inside((earlier or {}).get("log"))) if p}
        before = store.fingerprint(skip)
        reused = None if args.fresh else store.reusable(earlier, before)
        if reused:
            if not args.output_worktree:
                print(f"log: {reused['log']}")
                print(f"reused: passed at {reused.get('finished', '?')} on this tree; pass --fresh to run it again", flush=True)
                if args.log:
                    print(f"run_check: --log {args.log} unused: the earlier result was reused", file=sys.stderr)
                show_result(args, reused["log"])
            log = reused["log"]
            return CheckResult(0, log if os.path.isabs(log) else os.path.realpath(log), "cached")
        result = execute(args, command, store)
        if result.log is not None:
            after = store.fingerprint(skip | {p for p in (store.inside(result.log),) if p})
            store.record(before if before is not None and before == after else None, result.code, result.log)
        return result
    finally:
        store.unlock()


def execute(args, command, store):
    try:
        log_fd, log_path = open_log(args.log)
    except OSError as err:
        print(f"run_check: cannot create the log {args.log}: {err.strerror}", file=sys.stderr)
        return CheckResult(2, None, "not_started")
    if store.locked:
        lock = read_json(store.locked) or {}
        lock["log"] = log_path
        write_json(store.locked, lock)
    return run_logged(args, command, log_fd, log_path)


def run_logged(args, command, log_fd, log_path):
    if not args.output_worktree:
        print(f"log: {log_path}", flush=True)

    def write(data: bytes) -> None:
        os.write(log_fd, data)

    try:
        code, capped = run_process(command, write, args.max_bytes)
    except subprocess.SubprocessError as err:
        if not args.output_worktree:
            print(f"run_check: cannot run {command[0]}: {err}", file=sys.stderr)
        return CheckResult(127, log_path, "not_started")
    finally:
        try:
            os.close(log_fd)
        except OSError:
            pass
    if not args.output_worktree:
        show_result(args, log_path)
        if capped:
            print(f"run_check: stopped at {args.max_bytes} bytes; log: {log_path}", file=sys.stderr)
    return CheckResult(code, log_path, "executed")


def run_process(command: Sequence[str], write: Callable[[bytes], None], max_bytes: int) -> Tuple[int, bool]:
    """Stream bounded, combined output on the main thread and return (exit code, capped)."""
    received = []

    def forward(signum, _frame):
        received.append(signum)
        if proc is not None:
            kill_group(proc.pid, signum)

    proc = None
    alive_read, alive_write = os.pipe()
    handlers = {}
    try:
        try:
            for sig in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
                handlers[sig] = signal.signal(sig, forward)
            proc = subprocess.Popen(
                command,
                stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                start_new_session=True,
                preexec_fn=guard_launcher(alive_read),
            )
        except OSError as err:
            raise subprocess.SubprocessError(err.strerror or str(err)) from err
        finally:
            os.close(alive_read)
        if received:
            kill_group(proc.pid, received[0])

        pipe = proc.stdout.fileno()
        written, capped, term_at, exited_at = 0, False, None, None
        while True:
            ready, _, _ = select.select([pipe], [], [], 0.2)
            if ready:
                data = os.read(pipe, CHUNK)
                if not data:
                    break
                if not capped:
                    room = max_bytes - written
                    if len(data) > room:
                        data = data[:room]
                        capped, term_at = True, time.monotonic()
                        kill_group(proc.pid, signal.SIGTERM)
                    write(data)
                    written += len(data)
            now = time.monotonic()
            if capped and now - term_at > GRACE_SECONDS:
                kill_group(proc.pid, signal.SIGKILL)
            if proc.poll() is not None:
                if exited_at is None:
                    exited_at = now
                elif now - exited_at > GRACE_SECONDS:
                    break
        proc.wait()
    finally:
        if proc is not None:
            kill_group(proc.pid, signal.SIGKILL)
            proc.stdout.close()
        try:
            os.close(alive_write)
        except OSError:
            pass
        for sig, handler in handlers.items():
            signal.signal(sig, handler)

    if capped:
        return 125, True
    if received:
        return 128 + received[0], False
    if proc.returncode < 0:
        return 128 - proc.returncode, False
    return proc.returncode, False


def checked_output(args, command):
    path = Path(__file__).resolve().parents[3] / "flow-close/scripts/cleanup_branches.py"
    spec = importlib.util.spec_from_file_location("cleanup_branches", path)
    cleanup = importlib.util.module_from_spec(spec)
    sys.dont_write_bytecode = True
    try:
        spec.loader.exec_module(cleanup)
    except (OSError, ImportError):
        print("run_check: cannot load the output supervisor", file=sys.stderr)
        return 2

    def produce(tree, _folder):
        original = os.open(".", os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.chdir(tree)
            return run(args, command)
        finally:
            try:
                os.fchdir(original)
            finally:
                os.close(original)

    return cleanup.supervise_output(args.output_worktree, args.output_root, args.previous_output, command, produce)


def main(argv=None):
    args, command = parse(sys.argv[1:] if argv is None else argv)
    if args.output_worktree:
        return checked_output(args, command)
    if args.observe is None:
        code = run(args, command).code
    else:
        code = observed_check(args, command)
    return RUNNING if code is None else code


def observed_check(args, command):
    spec = importlib.util.spec_from_file_location("observe", Path(__file__).resolve().with_name("observe.py"))
    observer = importlib.util.module_from_spec(spec)
    sys.dont_write_bytecode = True
    try:
        spec.loader.exec_module(observer)
    except (OSError, ImportError):
        print("run_check: cannot load observe.py", file=sys.stderr)
        return 2
    return observer.produce(*args.observe, lambda: run(args, command).code)


if __name__ == "__main__":
    sys.exit(main())
