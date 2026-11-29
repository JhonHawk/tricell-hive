import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/hive-core/scripts/checks/run_check.py"
sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder


def alive(pid):
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    return True


class RunCheckTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = Path(self.tmp.name)
        self.log = self.dir / "check.log"

    def tearDown(self):
        self.tmp.cleanup()

    def run_check(self, *args, timeout=60):
        return subprocess.run(
            [sys.executable, "-I", str(SCRIPT), "--log", str(self.log), *args],
            capture_output=True,
            timeout=timeout,
            cwd=self.dir,
        )

    def test_success_prints_the_log_path_first_and_keeps_the_output(self):
        result = self.run_check("--", "sh", "-c", "echo one; echo two")
        self.assertEqual(result.returncode, 0, result.stderr)
        lines = result.stdout.decode().splitlines()
        self.assertEqual(lines[0], f"log: {self.log}")
        self.assertEqual(lines[1:], ["one", "two"])
        self.assertEqual(self.log.read_bytes(), b"one\ntwo\n")

    def test_failure_returns_the_command_status(self):
        result = self.run_check("--", "sh", "-c", "echo broken; exit 3")
        self.assertEqual(result.returncode, 3)

    def test_log_holds_only_the_command_output(self):
        script = "i=1; while [ $i -le 1000 ]; do echo line$i; i=$((i+1)); done; exit 1"
        result = self.run_check("--", "sh", "-c", script)
        self.assertEqual(result.returncode, 1)
        expected = "".join(f"line{i}\n" for i in range(1, 1001)).encode()
        self.assertEqual(self.log.read_bytes(), expected)
        shown = result.stdout.decode().splitlines()[1:]
        self.assertEqual(shown, [f"line{i}" for i in range(961, 1001)])

    def test_stderr_goes_to_the_log(self):
        result = self.run_check("--", "sh", "-c", "echo out; echo err >&2")
        self.assertEqual(result.returncode, 0)
        self.assertIn(b"err\n", self.log.read_bytes())

    def test_last_line_without_newline_and_invalid_utf8_are_shown(self):
        result = self.run_check("--", "printf", "first\\nlast\\377")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(result.stdout.endswith(b"last\xff\n") or result.stdout.endswith(b"last\xff"))

    def test_shown_tail_is_bounded(self):
        result = self.run_check("--", sys.executable, "-c", "print('x' * 200000)")
        self.assertEqual(result.returncode, 0)
        self.assertLess(len(result.stdout), 17 * 1024)
        self.assertEqual(self.log.stat().st_size, 200001)

    def test_grep_shows_matching_lines(self):
        result = self.run_check("--grep", "FAIL", "--", "sh", "-c", "echo ok a; echo FAIL b; echo ok c; echo FAIL d")
        self.assertEqual(result.stdout.decode().splitlines()[1:], ["FAIL b", "FAIL d"])

    def test_missing_command_exits_127(self):
        result = self.run_check("--", str(self.dir / "no-such-command"))
        self.assertEqual(result.returncode, 127)
        self.assertIn(b"run_check:", result.stderr)

    def test_command_killed_by_a_signal_exits_128_plus_signal(self):
        result = self.run_check("--", "sh", "-c", "kill -TERM $$")
        self.assertEqual(result.returncode, 128 + signal.SIGTERM)

    def test_cap_stops_a_runaway_output(self):
        cap = 1024 * 1024
        result = self.run_check("--max-bytes", str(cap), "--", "yes")
        self.assertEqual(result.returncode, 125)
        self.assertIn(str(self.log).encode(), result.stderr)
        self.assertIn(str(cap).encode(), result.stderr)
        self.assertLessEqual(self.log.stat().st_size, cap)
        self.assertGreater(self.log.stat().st_size, cap // 2)

    def test_cap_escalates_to_kill_when_term_is_ignored(self):
        cap = 64 * 1024
        start = time.monotonic()
        result = self.run_check("--max-bytes", str(cap), "--", "sh", "-c", "trap '' TERM; yes")
        self.assertEqual(result.returncode, 125)
        self.assertLess(time.monotonic() - start, 30)

    def test_background_grandchild_does_not_survive(self):
        pidfile = self.dir / "pid"
        result = self.run_check("--", "sh", "-c", f"sleep 60 & echo $! > {pidfile}; echo done")
        self.assertEqual(result.returncode, 0)
        pid = int(pidfile.read_text())
        self.assertFalse(alive(pid), "background grandchild still running")

    def test_existing_log_or_symlink_is_refused(self):
        self.log.write_text("keep\n")
        result = self.run_check("--", "true")
        self.assertEqual(result.returncode, 2)
        self.assertEqual(self.log.read_text(), "keep\n")
        self.log.unlink()
        target = self.dir / "target"
        target.write_text("keep\n")
        self.log.symlink_to(target)
        result = self.run_check("--", "true")
        self.assertEqual(result.returncode, 2)
        self.assertEqual(target.read_text(), "keep\n")

    def test_term_to_the_helper_stops_the_command_group(self):
        pidfile = self.dir / "pid"
        proc = subprocess.Popen(
            [sys.executable, "-I", str(SCRIPT), "--log", str(self.log), "--", "sh", "-c", f"echo $$ > {pidfile}; sleep 60"],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            cwd=self.dir,
        )
        deadline = time.monotonic() + 10
        while not (pidfile.exists() and pidfile.read_text().strip()):
            self.assertLess(time.monotonic(), deadline, "command never started")
            time.sleep(0.05)
        pid = int(pidfile.read_text())
        proc.send_signal(signal.SIGTERM)
        proc.communicate(timeout=30)
        self.assertNotEqual(proc.returncode, 0)
        deadline = time.monotonic() + 5
        while alive(pid) and time.monotonic() < deadline:
            time.sleep(0.05)
        self.assertFalse(alive(pid), "command survived the helper")

    def test_invalid_grep_is_refused_before_the_command_runs(self):
        marker = self.dir / "ran"
        result = self.run_check("--grep", "FAIL[", "--", "sh", "-c", f"touch {marker}")
        self.assertEqual(result.returncode, 2)
        self.assertFalse(marker.exists(), "the command ran despite the invalid pattern")

    def test_command_dies_when_the_helper_is_killed(self):
        pidfile = self.dir / "pid"
        proc = subprocess.Popen(
            [sys.executable, "-I", str(SCRIPT), "--log", str(self.log), "--", "sh", "-c", f"echo $$ > {pidfile}; exec sleep 60"],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            cwd=self.dir,
        )
        deadline = time.monotonic() + 10
        while not (pidfile.exists() and pidfile.read_text().strip()):
            self.assertLess(time.monotonic(), deadline, "command never started")
            time.sleep(0.05)
        pid = int(pidfile.read_text())
        proc.kill()
        proc.wait(timeout=10)
        deadline = time.monotonic() + 10
        while alive(pid) and time.monotonic() < deadline:
            time.sleep(0.1)
        self.assertFalse(alive(pid), "command outlived a killed helper")

    def test_command_that_reaps_all_its_children_finishes(self):
        reaper = (
            "import os, subprocess\n"
            "subprocess.Popen(['true'])\n"
            "while True:\n"
            "    try:\n"
            "        os.wait()\n"
            "    except ChildProcessError:\n"
            "        break\n"
            "print('reaped')\n"
        )
        result = self.run_check("--", sys.executable, "-c", reaper, timeout=30)
        self.assertEqual(result.returncode, 0)
        self.assertIn(b"reaped", result.stdout)

    def test_default_log_is_created_in_the_temp_dir(self):
        result = subprocess.run(
            [sys.executable, "-I", str(SCRIPT), "--", "true"],
            capture_output=True,
            timeout=60,
            env={**os.environ, "TMPDIR": str(self.dir)},
        )
        self.assertEqual(result.returncode, 0)
        path = Path(result.stdout.decode().splitlines()[0].removeprefix("log: "))
        self.assertEqual(path.parent.resolve(), self.dir.resolve())
        self.assertTrue(path.name.startswith("hive-check-"))


def git(repo, *args):
    subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True)


class RunCheckReuseTest(unittest.TestCase):
    """A passing check is reused on the same tree; a running one is not started twice."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        base = Path(self.tmp.name).resolve()
        self.repo = base / "repo"
        self.repo.mkdir()
        self.counter = base / "counter"
        self.logs = base / "logs"
        self.logs.mkdir()
        git(self.repo, "init", "-q")
        git(self.repo, "config", "user.email", "test@example.com")
        git(self.repo, "config", "user.name", "Test")
        (self.repo / "tracked.txt").write_text("one\n")
        (self.repo / ".gitignore").write_text("ignored.txt\n")
        git(self.repo, "add", "tracked.txt", ".gitignore")
        git(self.repo, "commit", "-q", "-m", "init")
        self.env = {**os.environ, "TMPDIR": str(base)}
        self.check = ["sh", "-c", f"echo x >> {self.counter}; echo ran; exit ${{CODE:-0}}"]

    def tearDown(self):
        state = self.repo / ".git" / "hive" / "checks"
        if state.exists():
            state.chmod(0o700)
        self.tmp.cleanup()

    def call(self, *args, cwd=None, env=None, command=None):
        return subprocess.run(
            [sys.executable, "-I", str(SCRIPT), *args, "--", *(command or self.check)],
            capture_output=True,
            timeout=60,
            cwd=cwd or self.repo,
            env=env or self.env,
        )

    def runs(self):
        return len(self.counter.read_text().splitlines()) if self.counter.exists() else 0

    def state_dir(self):
        return self.repo / ".git" / "hive" / "checks"

    def test_unchanged_tree_reuses_the_passing_run_and_shows_its_log(self):
        first = self.call()
        self.assertEqual(first.returncode, 0, first.stderr)
        first_log = first.stdout.decode().splitlines()[0]
        second = self.call("--grep", "ran")
        self.assertEqual(second.returncode, 0, second.stderr)
        lines = second.stdout.decode().splitlines()
        self.assertEqual(lines[0], first_log)
        self.assertTrue(lines[1].startswith("reused: "), lines)
        self.assertEqual(lines[2:], ["ran"])
        self.assertEqual(self.runs(), 1)

    def test_a_log_given_to_a_reused_call_is_reported_unused(self):
        self.call()
        unused = self.logs / "second.log"
        second = self.call("--log", str(unused))
        self.assertEqual(second.returncode, 0)
        self.assertIn(b"unused", second.stderr)
        self.assertFalse(unused.exists())
        self.assertEqual(self.runs(), 1)

    def test_any_change_runs_the_check_again(self):
        sub = self.repo / "sub"
        sub.mkdir()
        changes = {
            "tracked edit": lambda: (self.repo / "tracked.txt").write_text("two\n"),
            "staged change": lambda: ((self.repo / "tracked.txt").write_text("three\n"), git(self.repo, "add", "tracked.txt")),
            "untracked file seen from a subfolder": lambda: (self.repo / "new.txt").write_text("new\n"),
        }
        self.call(cwd=sub)
        expected = 1
        for name, change in changes.items():
            with self.subTest(name):
                change()
                self.call(cwd=sub)
                expected += 1
                self.assertEqual(self.runs(), expected)
        with self.subTest("environment value"):
            self.call(cwd=sub, env={**self.env, "SOME_SETTING": "b"})
            expected += 1
            self.assertEqual(self.runs(), expected)
        with self.subTest("another cwd"):
            self.call(cwd=self.repo)
            expected += 1
            self.assertEqual(self.runs(), expected)
        with self.subTest("another command"):
            self.call(cwd=self.repo, command=[*self.check, "extra"])
            expected += 1
            self.assertEqual(self.runs(), expected)
        with self.subTest("an ignored file does not count"):
            (self.repo / "ignored.txt").write_text("x\n")
            self.call(cwd=self.repo)
            self.assertEqual(self.runs(), expected)

    def test_a_failed_run_is_never_reused(self):
        env = {**self.env, "CODE": "3"}
        self.assertEqual(self.call(env=env).returncode, 3)
        self.assertEqual(self.call(env=env).returncode, 3)
        self.assertEqual(self.runs(), 2)

    def test_a_failure_invalidates_an_earlier_pass(self):
        self.call()
        (self.repo / "tracked.txt").write_text("two\n")
        self.call(env={**self.env, "CODE": "1"})
        self.call(env={**self.env, "CODE": "1"})
        self.assertEqual(self.runs(), 3)

    def test_fresh_runs_even_when_a_pass_matches(self):
        self.call()
        result = self.call("--fresh")
        self.assertEqual(result.returncode, 0)
        self.assertNotIn(b"reused:", result.stdout)
        self.assertEqual(self.runs(), 2)

    def test_a_check_that_changes_the_tree_is_not_reused(self):
        command = ["sh", "-c", f"echo x >> {self.counter}; echo more >> tracked.txt"]
        self.call(command=command)
        self.call(command=command)
        self.assertEqual(self.runs(), 2)

    def test_a_running_duplicate_is_refused_with_its_pid_and_log(self):
        started = self.counter
        slow = ["sh", "-c", f"echo x >> {started}; sleep 3"]
        first = subprocess.Popen(
            [sys.executable, "-I", str(SCRIPT), "--", *slow],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, cwd=self.repo, env=self.env,
        )
        deadline = time.monotonic() + 10
        while self.runs() == 0:
            self.assertLess(time.monotonic(), deadline, "first check never started")
            time.sleep(0.05)
        second = self.call(command=slow)
        out, _ = first.communicate(timeout=30)
        first_log = out.decode().splitlines()[0].removeprefix("log: ")
        self.assertEqual(second.returncode, 75)
        self.assertIn(f"pid {first.pid}".encode(), second.stderr)
        self.assertIn(first_log.encode(), second.stderr)
        self.assertEqual(self.runs(), 1)
        third = self.call(command=slow)
        self.assertEqual(third.returncode, 0)
        self.assertIn(b"reused:", third.stdout)

    def test_a_run_in_progress_is_refused_even_when_an_earlier_pass_matches(self):
        slow = ["sh", "-c", f"echo x >> {self.counter}; sleep 3"]
        self.call(command=slow)
        fresh = subprocess.Popen(
            [sys.executable, "-I", str(SCRIPT), "--fresh", "--", *slow],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, cwd=self.repo, env=self.env,
        )
        deadline = time.monotonic() + 10
        while self.runs() < 2:
            self.assertLess(time.monotonic(), deadline, "fresh check never started")
            time.sleep(0.05)
        second = self.call(command=slow)
        fresh.communicate(timeout=30)
        self.assertEqual(second.returncode, 75, second.stdout)
        self.assertNotIn(b"reused:", second.stdout)

    def write_lock(self, pid, start):
        self.call("--fresh")
        locks = list(self.state_dir().glob("*.json"))
        self.assertEqual(len(locks), 1)
        lock = locks[0].with_suffix(".lock")
        lock.write_text(json.dumps({"pid": pid, "start": start, "log": "elsewhere", "started": "then"}))
        return lock

    def test_a_lock_left_by_a_dead_process_is_taken_over(self):
        dead = subprocess.Popen(["true"])
        dead.wait()
        self.write_lock(dead.pid, "whenever")
        result = self.call("--fresh")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.runs(), 2)

    def test_a_lock_whose_pid_now_belongs_to_another_process_is_taken_over(self):
        self.write_lock(os.getpid(), "not this process start")
        result = self.call("--fresh")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.runs(), 2)

    def test_a_live_pid_whose_start_cannot_be_read_counts_as_running(self):
        bare = Path(self.tmp.name) / "bin"
        bare.mkdir()
        (bare / "sh").symlink_to("/bin/sh")
        (bare / "git").symlink_to(subprocess.run(["sh", "-c", "command -v git"], capture_output=True, text=True).stdout.strip())
        self.write_lock(os.getpid(), "not this process start")
        result = self.call("--fresh", env={**self.env, "PATH": str(bare)})
        if Path("/proc/self/stat").exists():
            self.skipTest("/proc gives the start time on this system")
        self.assertEqual(result.returncode, 75, result.stderr)

    def test_state_holds_no_environment_value_or_argument_text(self):
        env = {**self.env, "SENTINEL_SECRET": "zx9-sentinel"}
        self.call(env=env, command=[*self.check, "--marker-zx9"])
        state = self.state_dir()
        self.assertEqual(state.stat().st_mode & 0o777, 0o700)
        for path in state.iterdir():
            self.assertEqual(path.stat().st_mode & 0o777, 0o600, path)
            self.assertNotIn(b"zx9", path.read_bytes(), path)

    def test_outside_git_there_is_no_reuse_and_the_lock_dir_is_private(self):
        plain = Path(self.tmp.name) / "plain"
        plain.mkdir()
        self.call(cwd=plain)
        self.call(cwd=plain)
        self.assertEqual(self.runs(), 2)
        lock_dir = Path(self.tmp.name) / f"hive-checks-{os.getuid()}"
        self.assertTrue(lock_dir.is_dir())
        self.assertFalse(lock_dir.is_symlink())
        self.assertEqual(lock_dir.stat().st_mode & 0o777, 0o700)

    def test_an_unwritable_state_runs_the_check_and_warns_once(self):
        self.call()
        self.state_dir().chmod(0o500)
        result = self.call("--fresh", env={**self.env, "CODE": "4"})
        self.assertEqual(result.returncode, 4)
        self.assertEqual(result.stderr.count(b"reuse and the lock are off"), 1, result.stderr)
        self.assertEqual(self.runs(), 2)

    def test_an_unborn_head_is_fingerprinted_with_staged_and_unstaged_changes(self):
        fresh = Path(self.tmp.name) / "unborn"
        fresh.mkdir()
        git(fresh, "init", "-q")
        (fresh / "a.txt").write_text("a\n")
        git(fresh, "add", "a.txt")
        self.call(cwd=fresh)
        self.call(cwd=fresh)
        self.assertEqual(self.runs(), 1)
        (fresh / "a.txt").write_text("b\n")
        self.call(cwd=fresh)
        self.assertEqual(self.runs(), 2)


if __name__ == "__main__":
    unittest.main()
