import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest
from unittest.mock import patch


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/hive-core/scripts/checks/observe.py"
RUNNER = SCRIPT.with_name("run_check.py")


class ObservationTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.env = {**os.environ, "TMPDIR": str(self.root)}
        created = self.call("init", "review")
        self.assertEqual(created.returncode, 0, created.stderr)
        self.group = Path(created.stdout.strip())
        self.assertEqual(self.group.parent, self.root)
        self.owner = [str(self.group), "review"]
        self.job = ["suite", "candidate", "try1"]

    def call(self, *args):
        return subprocess.run([sys.executable, "-I", SCRIPT, *args], cwd=self.root, env=self.env,
                              capture_output=True, text=True, timeout=6)

    def test_observer_does_not_launch_work_or_accept_a_different_attempt(self):
        register = ["add", *self.owner, *self.job]
        self.assertEqual(self.call(*register).returncode, 0)
        self.assertEqual(self.call(*register).returncode, 2)
        for wrong in (["suite", "new", "try1"], ["suite", "candidate", "try2"], ["ci", "candidate", "try1"]):
            with self.subTest(binding=wrong):
                self.assertEqual(self.call("finish", *self.owner, *wrong, "success").returncode, 2)
        self.assertEqual(self.call("finish", self.group, "other", *self.job, "success").returncode, 2)
        self.assertEqual(self.call("finish", *self.owner, *self.job, "failure").returncode, 0)
        self.assertEqual(self.call("finish", *self.owner, *self.job, "success").returncode, 2)
        result = self.call("wait", *self.owner)
        self.assertEqual(result.returncode, 1, result.stderr)
        row, = json.loads(result.stdout)["attempts"]
        self.assertEqual((row["source"], row["attempt"], row["state"]), ("external", "try1", "failure"))

    def clock(self, stack=None):
        if stack is None:
            stack = contextlib.ExitStack()
            self.addCleanup(stack.close)
        spec = importlib.util.spec_from_file_location("observer", SCRIPT)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        self.elapsed = 0
        self.wall = time.time_ns() // 10**9 * 10**9
        self.steady = time.monotonic_ns()

        def advance(delay):
            self.elapsed += delay
            if self.elapsed > 1500:
                self.fail("unbounded observer")

        stack.enter_context(patch("time.monotonic_ns", lambda: self.steady + int(self.elapsed * 1e9)))
        stack.enter_context(patch("time.time_ns", lambda: self.wall + int(self.elapsed * 1e9)))
        stack.enter_context(patch("time.sleep", advance))

        def invoke(action, *args, code=0):
            with contextlib.redirect_stdout(io.StringIO()) as out, contextlib.redirect_stderr(io.StringIO()):
                result = module.main([action, *self.owner, *args])
            self.assertEqual(result, code, (action, args, out.getvalue()))
            return json.loads(out.getvalue()) if out.getvalue() else {}

        return invoke

    def test_deadlines_survive_interrupted_wait_and_sibling_completion(self):
        call = self.clock()
        call("add", *self.job)
        self.elapsed = 120
        other = ["unit", "candidate", "try2"]
        call("add", *other)
        with patch("time.sleep", side_effect=KeyboardInterrupt):
            with self.assertRaises(KeyboardInterrupt):
                call("wait")
        self.elapsed = 280
        call("finish", *other, "success")
        self.assertEqual(call("wait")["event"], "success")
        self.assertEqual(self.elapsed, 280)
        self.assertEqual(call("wait", "--seen", "try2", code=4)["event"], "diagnose")
        self.assertAlmostEqual(self.elapsed, 300)
        self.assertEqual(call("wait", "--seen", "try2", code=4)["event"], "diagnose")
        self.assertAlmostEqual(self.elapsed, 300)
        call("renew", *self.job, "1")
        call("renew", *self.job, "1", code=2)
        self.assertEqual(call("wait", "--seen", "try2", code=5)["event"], "report")
        self.assertAlmostEqual(self.elapsed, 600)
        call("renew", *self.job, "2", code=2)
        call("finish", *self.job, "cancelled")
        self.assertEqual(call("wait", code=1)["event"], "cancelled")

    def test_progress_does_not_move_the_current_deadline_or_count_twice(self):
        call = self.clock()
        call("add", *self.job)
        call("renew", *self.job, "1", code=2)
        self.elapsed = 290
        call("progress", *self.job, "4")
        self.assertEqual(call("wait", code=3)["event"], "progress")
        self.assertAlmostEqual(self.elapsed, 300)
        call("renew", *self.job, "1")
        call("progress", *self.job, "4", code=2)
        call("progress", *self.job, "2", code=2)
        self.assertEqual(call("wait", code=4)["event"], "diagnose")
        call("renew", *self.job, "2")
        self.elapsed = 900
        call("finish", *self.job, "success")
        self.assertEqual(call("wait")["event"], "success")

    def test_earliest_open_attempt_wins_even_if_a_sibling_made_progress(self):
        call = self.clock()
        call("add", *self.job)
        self.elapsed = 200
        other = ["lint", "candidate", "try2"]
        call("add", *other)
        call("progress", *other, "3")
        result = call("wait", code=4)
        self.assertAlmostEqual(self.elapsed, 300)
        self.assertEqual([row["state"] for row in result["attempts"]], ["diagnose", "running"])
        call("renew", *self.job, "1")
        self.assertEqual(call("wait", code=3)["event"], "progress")
        self.assertAlmostEqual(self.elapsed, 500)

    def test_empty_missing_or_untrusted_group_gives_no_result(self):
        self.assertEqual(self.call("wait", *self.owner).returncode, 2)
        self.assertEqual(self.call("wait", self.group / "missing", "review").returncode, 2)
        self.assertEqual(self.call("add", *self.owner, *self.job).returncode, 0)
        self.assertEqual(self.call("wait", *self.owner, "--seen", "try1").returncode, 2)
        link = self.root / "wrong"
        link.symlink_to(self.group, target_is_directory=True)
        self.assertEqual(self.call("status", link, "review").returncode, 2)
        self.group.chmod(0o755)
        self.assertEqual(self.call("status", *self.owner).returncode, 2)

    def test_deadline_only_releases_the_observer_with_the_original_process_alive(self):
        runner = [sys.executable, "-I", RUNNER, "--observe", *self.owner, *self.job, "--",
                  sys.executable, "-c", """from pathlib import Path
import sys, time
with open("executions", "a") as record:
    record.write("X")
for _ in range(200):
    if Path("done").exists():
        sys.exit(9)
    time.sleep(0.05)
sys.exit(11)
"""]
        with subprocess.Popen(runner, cwd=self.root, env=self.env, stdout=subprocess.PIPE, stderr=subprocess.PIPE) as process:
            try:
                end = time.monotonic() + 4
                while not (self.root / "executions").exists():
                    if process.poll() is not None or time.monotonic() > end:
                        self.fail("producer failed to start")
                    time.sleep(0.025)
                duplicate = subprocess.run(runner, cwd=self.root, env=self.env, capture_output=True, timeout=3)
                self.assertEqual(duplicate.returncode, 2)
                self.assertEqual(self.call("finish", *self.owner, *self.job, "success").returncode, 2)
                with contextlib.ExitStack() as patches:
                    call = self.clock(patches)
                    self.assertEqual(call("wait", code=4)["event"], "diagnose")
                    self.assertGreater(self.elapsed, 290)
                    self.assertLessEqual(self.elapsed, 300)
                self.assertIsNone(process.poll())
            finally:
                (self.root / "done").touch()
            result = self.call("wait", *self.owner)
            self.assertEqual(result.returncode, 1, result.stderr)
            self.assertEqual(json.loads(result.stdout)["attempts"][0]["code"], 9)
            process.communicate(timeout=3)
            self.assertEqual(process.returncode, 9)
            self.assertEqual((self.root / "executions").read_text(), "X")

    def test_output_stays_bounded_for_a_full_group(self):
        call = self.clock()
        for i in range(16):
            call("add", "a" * 48, "b" * 48, f"{i:048d}")
        self.assertLessEqual(len(json.dumps(call("status")).encode()), 8192)
        call("add", *self.job, code=2)
        for i in range(64):
            self.assertEqual(call("wait", "--until", str(i), code=2)["event"], "limit")
        self.assertEqual(call("wait", "--until", "64", code=2)["event"], "unknown")
        self.assertEqual(len(call("status")["attempts"]), 16)

    def test_an_earlier_limit_interrupts_only_the_watch(self):
        call = self.clock()
        call("add", *self.job)
        self.assertEqual(call("wait", "--until", str(self.wall // 10**9 + 7), code=2)["event"], "limit")
        self.assertEqual(self.elapsed, 7)
        self.assertEqual(call("wait", code=4)["event"], "diagnose")
        self.assertEqual(self.elapsed, 300)

    def test_another_observer_cannot_extend_a_wait_in_progress(self):
        call = self.clock()
        call("add", *self.job)
        self.elapsed = 299

        def concurrent_observer(delay):
            self.elapsed += delay
            if self.elapsed == 300:
                call("renew", *self.job, "1")

        with patch("time.sleep", concurrent_observer):
            self.assertEqual(call("wait", code=2)["event"], "limit")
        self.assertEqual(self.elapsed, 300)

    def test_terminal_result_at_wakeup_wins_over_the_watch_limit(self):
        call = self.clock()
        call("add", *self.job)
        self.elapsed = 299

        def complete(delay):
            self.elapsed += delay
            call("finish", *self.job, "success")

        with patch("time.sleep", complete):
            self.assertEqual(call("wait", "--until", str(self.wall // 10**9 + 300))["event"], "success")
        self.assertAlmostEqual(self.elapsed, 300)

    def test_time_change_cannot_postpone_a_check(self):
        call = self.clock()
        call("add", *self.job)
        self.wall -= 500 * 10**9
        self.assertEqual(call("wait", code=4)["event"], "diagnose")
        self.assertEqual(self.elapsed, 300)

    def test_lost_local_producer_is_unknown_not_a_success_or_a_restart(self):
        script = """import os, runpy, sys
module = runpy.run_path(sys.argv[1])
module["produce"](*sys.argv[2:], lambda: os._exit(12))
"""
        result = subprocess.run([sys.executable, "-I", "-c", script, SCRIPT, *self.owner, *self.job],
                                cwd=self.root, env=self.env, capture_output=True, timeout=3)
        self.assertEqual(result.returncode, 12, result.stderr)
        lost = self.call("wait", *self.owner)
        self.assertEqual(lost.returncode, 2)
        self.assertEqual(json.loads(lost.stdout)["attempts"][0]["state"], "unknown")
        self.assertEqual(self.call("add", *self.owner, *self.job).returncode, 2)
        self.assertEqual(self.call("renew", *self.owner, *self.job, "1").returncode, 2)
        other = ["suite", "candidate", "other"]
        self.assertEqual(self.call("add", *self.owner, *other).returncode, 0)
        self.assertEqual(self.call("finish", *self.owner, *other, "success").returncode, 0)
        self.assertEqual(self.call("wait", *self.owner, "--defer", "try1").returncode, 0)
        for lease in self.group.glob("*.producer"):
            lease.unlink()
        result = self.call("wait", *self.owner, "--defer", "try1")
        self.assertEqual(result.returncode, 0)
        self.assertEqual(json.loads(result.stdout)["attempts"][0]["attempt"], "other")

    def test_corrupt_or_replaced_state_cannot_supply_another_groups_result(self):
        self.assertEqual(self.call("add", *self.owner, *self.job).returncode, 0)
        self.assertEqual(self.call("finish", *self.owner, *self.job, "success").returncode, 0)
        other = Path(self.call("init", "review").stdout.strip())
        state = self.group / "attempts"
        backup = state.read_bytes()
        (other / state.name).write_bytes(backup)
        self.assertEqual(self.call("wait", other, "review").returncode, 2)
        state.write_bytes(backup.replace(b"success", b"failure"))
        self.assertEqual(self.call("wait", *self.owner).returncode, 2)
        state.unlink()
        state.symlink_to(other / state.name)
        self.assertEqual(self.call("wait", *self.owner).returncode, 2)
        self.assertEqual((other / state.name).read_bytes(), backup)

    def test_exchanging_whole_directories_cannot_change_the_answer(self):
        other = Path(self.call("init", "review").stdout.strip())
        for group, outcome in ((self.group, "failure"), (other, "success")):
            self.assertEqual(self.call("add", group, "review", *self.job).returncode, 0)
            self.assertEqual(self.call("finish", group, "review", *self.job, outcome).returncode, 0)
        self.assertEqual(self.call("wait", *self.owner).returncode, 1)
        self.group.rename(self.root / "original")
        other.rename(self.group)
        self.assertEqual(self.call("wait", *self.owner).returncode, 2)

    def test_a_handled_stall_allows_its_sibling_to_keep_its_deadline(self):
        call = self.clock()
        call("add", *self.job)
        self.elapsed = 300
        call("renew", *self.job, "1")
        self.elapsed = 500
        call("add", "tests", "candidate", "next")
        self.assertEqual(call("wait", code=5)["event"], "report")
        self.assertEqual(self.elapsed, 600)
        self.assertEqual(call("wait", "--defer", "try1", code=4)["event"], "diagnose")
        self.assertEqual(self.elapsed, 800)
        call("finish", *self.job, "success")
        self.assertEqual(call("wait", "--defer", "try1")["event"], "success")

    def test_clock_correction_across_interruption_preserves_the_shortest_observed_wait(self):
        call = self.clock()
        call("add", *self.job)
        self.elapsed = 100
        self.wall += 190 * 10**9
        self.assertEqual(call("status")["attempts"][0]["remaining_ms"], 10000)
        with patch("time.sleep", side_effect=KeyboardInterrupt):
            with self.assertRaises(KeyboardInterrupt):
                call("wait")
        self.elapsed = 105
        self.wall -= 190 * 10**9
        self.assertEqual(call("status")["attempts"][0]["remaining_ms"], 5000)
        self.assertEqual(call("wait", code=4)["event"], "diagnose")
        self.assertEqual(self.elapsed, 110)

    def test_earlier_limit_survives_a_sibling_waking_the_observer(self):
        call = self.clock()
        call("add", *self.job)
        other = ["unit", "candidate", "other"]
        call("add", *other)

        def advance(delay):
            self.elapsed += delay
            if self.elapsed == 20:
                call("finish", *other, "success")

        with patch("time.sleep", advance):
            until = str(self.wall // 10**9 + 30)
            self.assertEqual(call("wait", "--until", until)["event"], "success")
        self.assertEqual(self.elapsed, 20)
        self.assertEqual(call("wait", "--until", until, "--seen", "other", code=2)["event"], "limit")
        self.assertEqual(self.elapsed, 30)

    def test_case_distinguishes_attempts_even_on_a_case_insensitive_volume(self):
        for name in ("Build", "build"):
            result = subprocess.run([sys.executable, "-I", RUNNER, "--observe", *self.owner,
                                     "build", "candidate", name, "--", "true"], cwd=self.root,
                                    env=self.env, capture_output=True, timeout=4)
            self.assertEqual(result.returncode, 0, result.stderr)
        status = self.call("status", *self.owner)
        self.assertEqual([a["attempt"] for a in json.loads(status.stdout)["attempts"]], ["Build", "build"])

    def test_an_absolute_limit_also_honors_a_wall_clock_jump(self):
        call = self.clock()
        call("add", *self.job)
        until = str(self.wall // 10**9 + 30)

        def jump(delay):
            self.elapsed += delay
            self.wall += 100 * 10**9

        with patch("time.sleep", jump):
            self.assertEqual(call("wait", "--until", until, code=2)["event"], "limit")
        self.assertEqual(self.elapsed, 1)
        self.wall -= 100 * 10**9
        self.assertEqual(call("wait", "--until", until, code=2)["event"], "limit")
        self.assertEqual(self.elapsed, 1)

    def test_first_cutoff_uses_the_clock_at_receipt(self):
        call = self.clock()
        self.wall = 1000 * 10**9
        self.steady = 0
        call("add", *self.job)
        self.wall = 900 * 10**9
        self.assertEqual(call("wait", "--until", "930", code=2)["event"], "limit")
        self.assertEqual(self.elapsed, 30)

    def test_group_limit_outlives_the_early_attempt_after_clock_correction(self):
        call = self.clock()
        self.wall = 1000 * 10**9
        self.steady = 0
        call("add", *self.job)

        def tick(delay):
            self.elapsed += delay
            if self.elapsed == 10:
                self.wall -= 100 * 10**9
            elif self.elapsed == 15:
                call("add", "tests", "candidate", "other")
            elif self.elapsed == 20:
                call("finish", *self.job, "success")

        with patch("time.sleep", tick):
            self.assertEqual(call("wait", "--until", "1030")["event"], "success")
        self.assertEqual(self.elapsed, 20)
        self.assertEqual(call("wait", "--seen", "try1", "--until", "1030", code=2)["event"], "limit")
        self.assertEqual(self.elapsed, 30)
