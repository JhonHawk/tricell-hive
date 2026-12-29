import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/hive-core/scripts/checks/measurements.py"
PRODUCER = """
import json, sys, time
from pathlib import Path
folder = Path(sys.argv[1])
with (folder / "calls").open("a") as calls:
    calls.write("x")
message = json.loads((folder / "next").read_bytes())
if message == "fail":
    sys.exit(9)
if message == "wait":
    (folder / "ready").touch()
    for _ in range(200):
        if (folder / "finish").exists():
            break
        time.sleep(0.05)
    else:
        sys.exit(11)
    message = {"run": "wait", "fresh": True, "value": 7}
print(json.dumps(message))
"""


class MeasurementTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.home = Path(folder.name).resolve()
        self.repo = self.home / "repo"
        self.repo.mkdir()
        self.git("init", "-q")
        (self.repo / "bench.py").write_text(PRODUCER)
        (self.repo / ".gitignore").write_text("load\ntool\n")
        self.git("add", ".gitignore", "bench.py")
        self.git("-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "initial")
        self.load = self.repo / "load"
        self.load.write_text("small")
        self.command = [sys.executable, "-I", "bench.py", str(self.home)]
        self.env = {**os.environ, "TMPDIR": str(self.home)}

    def git(self, *args):
        subprocess.run(["git", "-C", self.repo, *args], check=True, capture_output=True)

    def args(self, attempt=None, *, target="desktop", required=3, unit="ms", inputs=("load",), extra=()):
        args = [sys.executable, "-I", str(SCRIPT), "run" if attempt else "status",
                "--series", "checkout", "--target", target, "--required", str(required), "--unit", unit]
        for path in inputs:
            args.extend(["--input", str(path)])
        if attempt:
            args.extend(["--attempt", attempt])
        return [*args, *extra, "--", *self.command]

    def call(self, attempt=None, *, code=0, **kwargs):
        result = subprocess.run(self.args(attempt, **kwargs), capture_output=True, cwd=self.repo,
                                env=self.env, timeout=20)
        self.assertEqual(result.returncode, code, result)
        self.assertLess(len(result.stdout + result.stderr), 8000)
        return json.loads(result.stdout)

    def feed(self, message):
        (self.home / "next").write_text(json.dumps(message))

    def sample(self, attempt, value=1, *, source=None, fresh=True, **kwargs):
        self.feed({"value": value, "fresh": fresh, "run": source or attempt})
        return self.call(attempt, **kwargs)

    def pending(self, count, **kwargs):
        result = self.call(code=1, **kwargs)
        self.assertEqual((result["status"], result["count"]), ("pending", count))
        self.assertNotIn("median", result)

    def test_distinct_fresh_runs_only_and_no_execution_at_delivery(self):
        self.pending(0)
        self.assertEqual(self.sample("one", 5)["count"], 1)
        self.assertEqual(self.sample("one", 8)["result"], "duplicate")
        self.assertEqual(self.sample("two", 20, source="one")["count"], 1)
        self.assertEqual(self.sample("cached", 15, fresh=False)["count"], 1)
        self.pending(1)
        self.assertEqual(self.sample("three", 3)["count"], 2)
        self.pending(2)
        self.assertEqual(self.sample("four", 12)["status"], "complete")
        final = self.call()
        self.assertEqual((final["count"], final["median"], final["min"], final["max"]), (3, 5, 3, 12))
        self.assertEqual((self.home / "calls").read_text(), "xxxxx")

    def test_a_failure_breaks_only_its_targets_streak(self):
        self.sample("one")
        self.sample("one", target="mobile")
        self.feed("fail")
        self.assertEqual(self.call("broken", code=9)["count"], 0)
        self.pending(1, target="mobile")
        self.pending(0)
        self.assertEqual(self.sample("two")["count"], 1)
        self.assertEqual(self.sample("three")["count"], 2)
        self.pending(2)
        self.sample("four")
        self.assertEqual(self.call()["count"], 3)

    def test_final_candidate_needs_its_own_complete_series(self):
        for attempt in ("a", "b", "c"):
            self.sample(attempt, 40)
        self.assertEqual(self.call()["median"], 40)
        (self.repo / "test.py").write_text("assert True")
        self.pending(0)
        self.sample("d", 9)
        self.pending(1)
        self.sample("e", 15)
        self.pending(2)
        self.sample("f", 17)
        self.assertEqual(self.call()["median"], 15)
        self.git("add", "test.py")
        self.pending(0)

    def test_ignored_files_and_live_revisions_invalidate_only_their_series(self):
        tool = self.repo / "tool"
        tool.write_text("version one")
        self.sample("a", target="tablet", inputs=(tool,))
        self.sample("a")
        self.load.write_text("large")
        self.git("diff", "--exit-code")
        self.pending(0)
        self.pending(1, target="tablet", inputs=(tool,))
        tool.write_text("version two")
        self.pending(0, target="tablet", inputs=(tool,))
        self.feed({"run": "b", "value": 2, "fresh": True, "revisions": ["service-v4"]})
        self.call("b", extra=("--revision", "service-v4"))
        self.pending(1, extra=("--revision", "service-v4"))
        self.pending(0, extra=("--revision", "service-v5"))

    def test_method_unit_environment_executable_and_count_match_the_measure(self):
        self.sample("a")
        self.pending(0, required=1)
        self.sample("b")
        self.pending(0, unit="bytes")
        self.sample("c")
        self.env["HIVE_FIXTURE_SETTING"] = "new"
        self.pending(0)
        self.sample("d")
        self.command.append("variant")
        self.pending(0)
        tool = self.home / "runner"
        tool.write_text('#!/bin/sh\nexec "$@"\n')
        tool.chmod(0o700)
        self.command.insert(0, str(tool))
        self.sample("e")
        self.pending(1)
        tool.write_text('#!/bin/sh\nexec "$@"\n\n')
        self.pending(0)

    def test_missing_or_indirect_input_cannot_keep_a_pass(self):
        self.sample("a", required=1)
        self.load.rename(self.home / "missing")
        self.assertEqual(self.call(code=2, required=1)["status"], "pending")
        self.load.symlink_to(self.home / "missing")
        self.assertEqual(self.call(code=2, required=1)["status"], "pending")
        self.load.unlink()
        (self.home / "missing").rename(self.load)
        self.pending(0, required=1)

    def start_slow(self):
        self.feed("wait")
        return self.launch_slow(self.args("slow"))

    def launch_slow(self, command):
        process = subprocess.Popen(command, cwd=self.repo, env=self.env,
                                   stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self.addCleanup(self.stop, process)
        deadline = time.monotonic() + 8
        while not (self.home / "ready").exists():
            if process.poll() is not None or time.monotonic() >= deadline:
                self.fail("The measurement did not reach its ready signal.")
            time.sleep(0.01)
        return process

    def stop(self, process):
        if process.poll() is None:
            process.kill()
        process.communicate(timeout=5)

    def test_concurrent_attempt_and_input_changed_during_execution(self):
        self.sample("one")
        process = self.start_slow()
        self.assertEqual(self.call("other", code=75)["result"], "busy")
        self.load.write_text("large")
        (self.home / "finish").touch()
        out, err = process.communicate(timeout=8)
        self.assertEqual(process.returncode, 1, err)
        self.assertEqual(json.loads(out)["result"], "changed")
        self.pending(0)

    def test_duplicate_after_interruption_cannot_replay_an_effect(self):
        self.sample("one")
        process = self.start_slow()
        self.stop(process)
        self.pending(0)
        self.assertEqual(self.sample("slow")["result"], "duplicate")
        self.assertEqual((self.home / "calls").read_text(), "xx")

    def test_unverified_producer_output_gives_no_credit_or_durable_text(self):
        private = "fixture-private-value"
        self.env["FIXTURE_PRIVATE"] = private
        self.command.append(private)
        for index, malformed in enumerate((
            {"value": True, "fresh": True, "run": "bool"},
            {"value": float("nan"), "fresh": True, "run": "nan"},
            {"value": 9, "run": "missing"},
            {"value": 1, "fresh": 1, "run": "invalid"},
            {"value": 1, "fresh": True, "run": ""},
            {"value": 5, "fresh": True, "run": "extra", "detail": private},
        )):
            self.sample(f"real-{index}")
            self.feed(malformed)
            self.assertEqual(self.call(f"bad-{index}", code=2)["status"], "pending")
            self.pending(0)
        self.assertNotIn(private, json.dumps(self.sample("last", source=private)))
        self.feed(private * 1000)
        self.assertEqual(self.call("large", code=125)["count"], 0)
        for file in (self.repo / ".git" / "hive").rglob("*"):
            if file.is_file():
                self.assertNotIn(private.encode(), file.read_bytes())
                self.assertFalse(file.stat().st_mode & 0o077)

    def test_duplicate_flags_or_mismatched_external_provenance_are_not_samples(self):
        self.command = [sys.executable, "-c", 'print(\'{"run":"x","fresh":false,"fresh":true,"value":1}\')']
        self.assertEqual(self.call("x", code=2)["status"], "pending")
        self.command = [sys.executable, "-I", "bench.py", str(self.home)]
        flags = ("--revision", "service-v5")
        self.assertEqual(self.sample("stale", extra=flags, code=2)["status"], "pending")
        self.feed({"run": "changed", "value": 2, "fresh": True, "revisions": ["service-v6"]})
        self.assertEqual(self.call("change", extra=flags, code=2)["status"], "pending")
        self.feed({"run": "valid", "value": 4, "fresh": True, "revisions": ["service-v5"]})
        self.assertEqual(self.call("known", extra=flags)["count"], 1)

    def test_measurement_does_not_consume_or_replace_the_cached_check(self):
        args = [sys.executable, "-I", str(SCRIPT.with_name("run_check.py")), "--", *self.command]
        self.feed({"run": "ordinary", "value": 8, "fresh": True})
        first = subprocess.run(args, capture_output=True, cwd=self.repo, env=self.env, check=True, timeout=20)
        self.assertNotIn(b"reused:", first.stdout)
        self.assertEqual(self.sample("real", 3)["count"], 1)
        again = subprocess.run(args, capture_output=True, cwd=self.repo, env=self.env, check=True, timeout=20)
        self.assertIn(b"reused:", again.stdout)
        self.assertIn(b"ordinary", again.stdout)
        self.pending(1)
        self.assertEqual((self.home / "calls").read_text(), "xx")

    def test_a_damaged_record_or_symlink_stops_before_execution(self):
        first = self.sample("one")
        path = self.repo / ".git" / "hive" / "checks" / ("series-" + first["record"] + ".json")
        original = path.read_bytes()
        path.write_bytes(original[:len(original) // 2])
        self.assertEqual(self.sample("two", code=2)["status"], "pending")
        path.unlink()
        other = self.home / "other"
        other.write_bytes(original)
        path.symlink_to(other)
        self.assertEqual(self.sample("three", code=2)["status"], "pending")
        self.assertEqual((self.home / "calls").read_text(), "x")
        self.assertEqual(other.read_bytes(), original)

    def test_a_self_contained_run_can_have_one_sample_and_a_large_private_source_id(self):
        options = {"required": 1, "inputs": (), "extra": ("--self-contained",)}
        self.assertEqual(self.sample("one", 2, source="x" * 3500, **options)["median"], 2)
        self.assertEqual(self.call(**options)["count"], 1)

    def test_ordinary_and_measured_calls_do_not_overlap(self):
        process = self.start_slow()
        ordinary = [sys.executable, "-I", str(SCRIPT.with_name("run_check.py")), "--fresh", "--", *self.command]
        self.feed({"run": "sibling", "fresh": True, "value": 9})
        rival = subprocess.run(ordinary, cwd=self.repo, env=self.env, capture_output=True, timeout=10)
        self.assertEqual(rival.returncode, 75, rival)
        (self.home / "finish").touch()
        self.assertEqual(process.wait(timeout=8), 0)
        self.pending(1)
        self.assertEqual((self.home / "calls").read_text(), "x")

    def test_an_ordinary_run_in_progress_does_not_spend_a_measurement_attempt(self):
        self.feed("wait")
        ordinary = [sys.executable, "-I", str(SCRIPT.with_name("run_check.py")), "--", *self.command]
        process = self.launch_slow(ordinary)
        self.assertEqual(self.sample("next", code=75)["result"], "busy")
        (self.home / "finish").touch()
        self.assertEqual(process.wait(timeout=8), 0)
        self.assertEqual(self.sample("next")["count"], 1)
        self.assertEqual((self.home / "calls").read_text(), "xx")

    def test_help_needs_no_criterion_command_or_execution(self):
        help_text = subprocess.run([sys.executable, "-I", str(SCRIPT), "--help"],
                                   cwd=self.repo, timeout=10, capture_output=True)
        self.assertEqual(help_text.returncode, 0, help_text.stderr)
        self.assertIn(b"--attempt", help_text.stdout)
        self.assertIn(b"--revision", help_text.stdout)
        self.assertFalse((self.home / "calls").exists())

    def test_tool_mode_matters_even_when_git_does_not_report_a_change(self):
        tool = self.repo / "helper"
        tool.write_text("#!/bin/sh\nexit 0\n")
        self.git("config", "core.fileMode", "false")
        self.command = [sys.executable, "-I", "-c", """
import json, os, uuid
print(json.dumps({"run": uuid.uuid4().hex, "fresh": True, "value": 1 if os.access("helper", os.X_OK) else 40}))
"""]
        for kind in ("untracked", "tracked", "assumed"):
            with self.subTest(kind=kind):
                tool.chmod(0o755)
                if kind == "tracked":
                    self.git("add", "helper")
                if kind == "assumed":
                    self.git("update-index", "--assume-unchanged", "helper")
                self.assertEqual(self.call(kind, required=1)["median"], 1)
                tool.chmod(0o644)
                self.git("diff", "--exit-code")
                self.pending(0, required=1)
                self.assertEqual(self.call(kind + "-after", required=1)["median"], 40)

    def test_git_normalization_cannot_mask_the_working_bytes(self):
        payload = self.repo / "payload.txt"
        (self.repo / ".gitattributes").write_text("payload.txt text eol=lf\n")
        payload.write_bytes(b"a\nb\n")
        self.git("add", ".gitattributes", "payload.txt")
        self.command = [sys.executable, "-I", "-c", """
import json, pathlib, uuid
print(json.dumps({"run": uuid.uuid4().hex, "fresh": True, "value": len(pathlib.Path("payload.txt").read_bytes())}))
"""]
        for attempt in ("one", "two", "three"):
            self.call(attempt)
        self.assertEqual(self.call()["median"], 4)
        payload.write_bytes(b"a\r\nb\r\n")
        self.git("diff", "--exit-code")
        self.pending(0)
        self.assertEqual(self.call("new", required=1)["median"], 6)

    def test_restored_workload_still_invalidates_a_sample(self):
        payload = self.repo / "payload"
        payload.write_bytes(b"a")
        self.command = [sys.executable, "-I", "-c", """
import pathlib, json, uuid
p = pathlib.Path("payload")
p.write_bytes(b"abcd")
value = len(p.read_bytes())
p.write_bytes(b"a")
print(json.dumps({"value": value, "run": uuid.uuid4().hex, "fresh": True}))
"""]
        for name in ("untracked", "tracked"):
            with self.subTest(name=name):
                if name == "tracked":
                    self.git("add", "payload")
                self.assertEqual(self.call(name, required=1, code=1)["result"], "changed")
                self.pending(0, required=1)

    def test_receipts_from_discarded_attempts_cannot_be_replayed(self):
        self.command = [sys.executable, "-I", "-c", """
import json, pathlib, sys
run, action = json.loads((pathlib.Path(sys.argv[1]) / "next").read_text())
print(json.dumps({"value": 1, "fresh": True, "run": run}))
if action == "mutate":
    pathlib.Path("load").write_text("changed")
sys.exit(9 if action == "fail" else 0)
""", str(self.home)]
        for action, code in (("fail", 9), ("mutate", 1)):
            with self.subTest(action=action):
                self.feed([action, action])
                self.call("first-" + action, code=code)
                for index, run in enumerate((action, action + "-2", action + "-3")):
                    self.feed([run, "success"])
                    self.call(action + str(index))
                self.pending(2)

    def test_the_midpoint_of_large_finite_measurements_remains_finite(self):
        self.sample("first", 1e308, required=2)
        self.sample("second", 1e308, required=2)
        self.assertEqual(self.call(required=2)["median"], 1e308)

    def test_unusable_producer_id_does_not_hide_failure(self):
        self.command = [sys.executable, "-I", "-c", """
import json
print(json.dumps({"run": chr(0xd800), "fresh": True, "value": 1}))
raise SystemExit(9)
"""]
        self.assertEqual(self.call("failed", code=9)["result"], "failed")
        self.pending(0)

    def test_tracked_descendants_of_a_directory_link_cannot_read_outside_inputs(self):
        folder = self.repo / "dataset"
        folder.mkdir()
        (folder / "payload").write_text("first")
        self.git("add", "dataset")
        external = self.home / "other"
        folder.rename(external)
        folder.symlink_to(external, target_is_directory=True)
        for assumed in (False, True):
            with self.subTest(assumed=assumed):
                if assumed:
                    self.git("update-index", "--assume-unchanged", "dataset/payload")
                self.sample("link-" + str(assumed), required=1)
                (external / "payload").write_text("second" + str(assumed))
                self.assertEqual(self.call(required=1)["count"], 1)
