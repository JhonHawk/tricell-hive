#!/usr/bin/env python3
"""Run a check with its whole output in a capped log, then show the log's end.

Usage: run_check.py [--log PATH] [--max-bytes N] [--tail N | --grep REGEX] [--fresh] -- COMMAND [ARGS...]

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
import datetime
import hashlib
import json
import os
import re
import select
import signal
import stat
import subprocess
import sys
import tempfile
import time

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
    parser.add_argument("--log", help="log path to create; refuses an existing file or link")
    parser.add_argument("--max-bytes", type=int, default=DEFAULT_MAX_BYTES, help="stop the command past this many bytes of output")
    shown = parser.add_mutually_exclusive_group()
    shown.add_argument("--tail", type=int, default=40, help="lines of the log's end to show")
    shown.add_argument("--grep", help="show the log's lines that match this regular expression instead")
    parser.add_argument("--fresh", action="store_true", help="run even when a passing run of the same check matches this tree")
    args = parser.parse_args(argv[:split])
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


class Store:
    """Where the records and locks of one check live, or why there is none."""

    def __init__(self, command):
        self.cwd = os.path.realpath(os.getcwd())
        self.top = None
        self.dir = None
        found = git_output(["rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir"], self.cwd)
        lines = found.decode("utf-8", "surrogateescape").splitlines() if found else []
        if len(lines) == 2:
            self.top = lines[0]
            target = os.path.join(lines[1], "hive", "checks")
        else:
            target = os.path.join(tempfile.gettempdir(), f"hive-checks-{os.getuid()}")
        self.key = sha(*command, "", self.cwd, self.top or "")
        if private_dir(target):
            self.dir = target
        else:
            print("run_check: cannot write its state; reuse and the lock are off for this run", file=sys.stderr)

    def path(self, suffix):
        return os.path.join(self.dir, self.key + suffix)

    def fingerprint(self):
        """The tree and environment a run saw, or None outside git."""
        if self.top is None:
            return None
        head = git_output(["rev-parse", "--verify", "-q", "HEAD"], self.top)
        if head:
            diff = git_output(["diff", "HEAD", "--binary", "--no-ext-diff", "--no-color"], self.top)
        else:
            staged = git_output(["diff", "--cached", "--binary", "--no-ext-diff", "--no-color"], self.top)
            unstaged = git_output(["diff", "--binary", "--no-ext-diff", "--no-color"], self.top)
            diff = None if staged is None or unstaged is None else staged + b"\0" + unstaged
            head = b"unborn"
        others = git_output(["ls-files", "--others", "--exclude-standard", "-z"], self.top)
        if diff is None or others is None:
            return None
        files = []
        for name in sorted(n for n in others.split(b"\0") if n):
            try:
                with open(os.path.join(self.top.encode("utf-8", "surrogateescape"), name), "rb") as f:
                    files.append(name + b"\0" + hashlib.sha256(f.read()).digest())
            except OSError:
                files.append(name + b"\0unreadable")
        env = sha(*sorted(f"{k}={v}" for k, v in os.environ.items()))
        return sha(head.strip(), diff, *files, env)

    def reusable(self, fingerprint):
        if self.dir is None or fingerprint is None:
            return None
        record = read_json(self.path(".json"))
        if record and record.get("state") == fingerprint and record.get("exit") == 0 and os.path.isfile(record.get("log", "")):
            return record
        return None

    def record(self, fingerprint, code, log):
        if self.dir is None or self.top is None:
            return
        data = {"state": fingerprint or "changed", "exit": code, "log": log, "finished": now()}
        write_json(self.path(".json"), data)

    def lock(self, log):
        """Take the lock; return the holder's record when another live run has it."""
        if self.dir is None:
            return None
        path = self.path(".lock")
        data = {"pid": os.getpid(), "start": process_start(os.getpid()), "log": log, "started": now()}
        for _ in range(2):
            try:
                fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0), 0o600)
            except FileExistsError:
                holder = read_json(path) or {}
                if holder_alive(holder):
                    return holder
                try:
                    os.unlink(path)
                except OSError:
                    pass
                continue
            except OSError:
                self.dir = None
                print("run_check: cannot write its state; reuse and the lock are off for this run", file=sys.stderr)
                return None
            with os.fdopen(fd, "w") as f:
                json.dump(data, f)
            self.locked = path
            return None
        return None

    def unlock(self):
        path = getattr(self, "locked", None)
        if path:
            try:
                os.unlink(path)
            except OSError:
                pass


def private_dir(path):
    """Create path as a directory only this user can use; False when it cannot be written."""
    try:
        os.makedirs(path, mode=0o700, exist_ok=True)
        info = os.lstat(path)
    except OSError:
        return False
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid():
        return False
    return os.access(path, os.W_OK | os.X_OK)


def read_json(path):
    try:
        fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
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
    if not isinstance(pid, int) or pid <= 0:
        return False
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        pass
    start = process_start(pid)
    return start is None or start == holder.get("start")


def show_result(args, path):
    if args.grep is not None:
        show(matching_lines(path, args.grep))
    else:
        show(end_of_log(path, args.tail))


def run(args, command):
    store = Store(command)
    holder = store.lock(args.log or "")
    if holder:
        print(f"run_check: already running as pid {holder.get('pid')}; log: {holder.get('log') or '?'}; "
              "wait for it and read that log", file=sys.stderr)
        return RUNNING
    before = store.fingerprint()
    earlier = None if args.fresh else store.reusable(before)
    if earlier:
        store.unlock()
        print(f"log: {earlier['log']}")
        print(f"reused: passed at {earlier.get('finished', '?')} on this tree; pass --fresh to run it again", flush=True)
        if args.log:
            print(f"run_check: --log {args.log} unused: the earlier result was reused", file=sys.stderr)
        show_result(args, earlier["log"])
        return 0
    try:
        code, log_path = execute(args, command, store)
    finally:
        store.unlock()
    if log_path is not None:
        after = store.fingerprint()
        store.record(before if before == after else None, code, log_path)
    return code


def execute(args, command, store):
    try:
        log_fd, log_path = open_log(args.log)
    except OSError as err:
        print(f"run_check: cannot create the log {args.log}: {err.strerror}", file=sys.stderr)
        return 2, None
    if getattr(store, "locked", None):
        lock = read_json(store.locked) or {}
        lock["log"] = log_path
        write_json(store.locked, lock)
    code = run_logged(args, command, log_fd, log_path)
    return code, log_path


def run_logged(args, command, log_fd, log_path):
    print(f"log: {log_path}", flush=True)

    received = []

    def forward(signum, _frame):
        received.append(signum)
        if proc is not None:
            kill_group(proc.pid, signum)

    proc = None
    for sig in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, forward)

    alive_read, alive_write = os.pipe()
    try:
        try:
            proc = subprocess.Popen(
                command,
                stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                start_new_session=True,
                preexec_fn=guard_launcher(alive_read),
            )
        except (OSError, subprocess.SubprocessError) as err:
            os.close(log_fd)
            reason = getattr(err, "strerror", None) or str(err)
            print(f"run_check: cannot run {command[0]}: {reason}", file=sys.stderr)
            return 127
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
                    room = args.max_bytes - written
                    if len(data) > room:
                        data = data[:room]
                        capped, term_at = True, time.monotonic()
                        kill_group(proc.pid, signal.SIGTERM)
                    os.write(log_fd, data)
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
        for fd in (log_fd, alive_write):
            try:
                os.close(fd)
            except OSError:
                pass

    show_result(args, log_path)

    if capped:
        print(f"run_check: stopped at {args.max_bytes} bytes; log: {log_path}", file=sys.stderr)
        return 125
    if received:
        return 128 + received[0]
    if proc.returncode < 0:
        return 128 - proc.returncode
    return proc.returncode


def main(argv=None):
    args, command = parse(sys.argv[1:] if argv is None else argv)
    return run(args, command)


if __name__ == "__main__":
    sys.exit(main())
