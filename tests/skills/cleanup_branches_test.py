import contextlib
import hashlib
import importlib.util
import io
import json
import os
import pathlib
import shutil
import signal
import stat
import subprocess
import sys
import tempfile
import time
import unittest
import unittest.mock

from signed_commits import sign_commits

ROOT = pathlib.Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/flow-close/scripts/cleanup_branches.py"
GIT = shutil.which("git")


def load_module():
    spec = importlib.util.spec_from_file_location("cleanup_branches", SCRIPT)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class CleanupBranchesTests(unittest.TestCase):
    def setUp(self):
        self.tmpdir = tempfile.TemporaryDirectory()
        self.tmp = pathlib.Path(self.tmpdir.name)
        self.env = dict(
            os.environ,
            GIT_CONFIG_GLOBAL=os.devnull,
            GIT_CONFIG_NOSYSTEM="1",
            GIT_AUTHOR_NAME="Ana",
            GIT_AUTHOR_EMAIL="ana@example.com",
            GIT_COMMITTER_NAME="Ana",
            GIT_COMMITTER_EMAIL="ana@example.com",
        )
        self.fixture_bin = self.tmp / "fixture-bin"
        self.fixture_bin.mkdir()
        for tool in ("lsof", "docker"):
            executable = self.fixture_bin / tool
            executable.write_text("#!/bin/sh\nexit 0\n")
            executable.chmod(0o755)
        self.env["TMPDIR"] = str(self.tmp)
        self.env["PATH"] = f"{self.fixture_bin}{os.pathsep}{self.env['PATH']}"
        self.origin = self.tmp / "origin.git"
        self.main_repo = self.tmp / "main"
        self.git(self.tmp, "init", "--bare", "-b", "development", str(self.origin))
        self.git(self.tmp, "clone", "-q", str(self.origin), str(self.main_repo))
        (self.main_repo / ".gitignore").write_text(".env\n__pycache__/\n.DS_Store\n*.pyc\nnode_modules/\n")
        (self.main_repo / "app.txt").write_text("base\n")
        (self.main_repo / ".env").write_text("PORT=3000\n")
        self.git(self.main_repo, "add", ".gitignore", "app.txt")
        self.git(self.main_repo, "commit", "-q", "-m", "initial")
        self.git(self.main_repo, "push", "-q", "origin", "development")

    def tearDown(self):
        self.tmpdir.cleanup()

    def git(self, cwd, *args):
        return subprocess.run(
            [GIT, *args], cwd=cwd, env=self.env, check=True, capture_output=True, text=True
        ).stdout.strip()

    def cleanup(self, *args, selection=None, repo=None):
        result = subprocess.run(
            [sys.executable, "-I", str(SCRIPT), "--repo", str(repo or self.main_repo), "--base", "development", "--json",
             *args],
            input=json.dumps(selection) if selection is not None else "",
            env=self.env, capture_output=True, text=True,
        )
        return result.returncode, json.loads(result.stdout or result.stderr)

    def run_producer(self, wt, producer, *options):
        return subprocess.run(
            [sys.executable, "-I", str(SCRIPT), "record-output", "--repo", str(wt), *options,
             "--", sys.executable, "-I", "-c", "from pathlib import Path\n" + producer],
            cwd=self.tmp, env=self.env, capture_output=True, text=True,
        )

    def record_output(self, wt, producer, *options, expected_exit=0):
        result = self.run_producer(wt, producer, *options)
        self.assertEqual(result.returncode, expected_exit, result.stderr)
        self.assertNotIn("private producer output", result.stdout + result.stderr)
        response = json.loads(result.stdout)
        self.assertEqual(response["exit"], expected_exit)
        self.assertIs(response["started"], True)
        if expected_exit:
            self.assertIsNone(response["proof"])
        else:
            self.assertRegex(response["proof"], r"^[0-9a-f]{64}$")
        return response

    def resume(self, scope, selection, kind=None, branch=None, path=None, authorized_oid=None):
        kind = kind or selection["kind"]
        branch = branch or selection["branch"]
        paths = ("--worktree", branch, str(path)) if path else ()
        proof = ("--authorized-oid", authorized_oid) if authorized_oid else ()
        return self.cleanup(*scope, *paths, *proof, "--resume", "--resource", kind, branch, selection=selection)

    def remote_only_topic(self):
        branch = "feat/merged"
        ref = f"refs/heads/{branch}"
        oid = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.origin, "update-ref", ref, oid)
        return branch, ref, oid, ("--merged-pr", f"{branch}={oid}")

    def resources(self, output):
        return {row["kind"]: row for row in output["hygiene"]["resources"]}

    def destination(self):
        return hashlib.sha256(os.fsencode(self.origin.resolve())).hexdigest()

    def advance_when_pushing(self, ref, later):
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'for arg do\n'
            '  if [ "$arg" = push ]; then\n'
            '    "$FIXTURE_GIT" -C "$FIXTURE_ORIGIN" update-ref "$FIXTURE_REF" "$FIXTURE_LATER" || exit\n'
            '    break\n'
            '  fi\n'
            'done\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_ORIGIN=str(self.origin), FIXTURE_REF=ref, FIXTURE_LATER=later)

    def test_apply_removes_remote_only_branch_without_tracking_ref(self):
        _, ref, oid, scope = self.remote_only_topic()
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, output)
        self.assertEqual(self.git(self.origin, "ls-remote", str(self.origin), ref), "")
        resources = self.resources(output)
        self.assertEqual(resources["local_branch"]["status"], "absent")
        self.assertEqual(resources["remote_branch"]["status"], "absent")
        self.assertEqual(resources["remote_branch"]["authorized_oid"], oid)
        self.assertEqual(resources["remote_branch"]["destination"], self.destination())
        self.assertEqual(resources["worktree"]["status"], "not_applicable")

    def test_apply_preserves_same_name_and_tip_on_another_destination(self):
        branch, ref, oid, scope = self.remote_only_topic()
        self.git(self.main_repo, "branch", branch, oid)
        self.git(self.main_repo, "fetch", "-q", "origin")
        code, _ = self.cleanup(*scope, "--apply")
        self.assertNotEqual(code, 0)
        alternate = self.tmp / "alternate.git"
        self.git(self.tmp, "clone", "-q", "--bare", str(self.origin), str(alternate))
        self.git(self.main_repo, "remote", "set-url", "--push", "origin", str(alternate))
        for fetch_changed in (False, True):
            if fetch_changed:
                self.git(self.main_repo, "remote", "set-url", "origin", str(alternate))
            code, _ = self.cleanup(*scope, "--destination", self.destination(), "--apply")
            self.assertNotEqual(code, 0)
            for repo in (self.main_repo, alternate, self.origin):
                self.assertEqual(self.git(repo, "rev-parse", ref), oid)

    def test_apply_rechecks_live_worktree_use_after_planning(self):
        mod = load_module()
        branch, ref, oid, _ = self.remote_only_topic()
        wt = self.tmp / "busy"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        self.git(self.main_repo, "fetch", "-q", "origin")
        ignored = wt / ".DS_Store"
        proof = self.record_output(wt, 'Path(".DS_Store").write_text("generated\\n")', "--root", ignored.name)
        plan = mod.plan_cleanup(str(self.main_repo), merged_prs={branch: oid}, lsof_runner=lambda: (0, ""),
                                output_proofs={branch: proof["proof"]})
        self.assertEqual(plan["worktrees"][0]["action"], "remove_worktree")
        with subprocess.Popen([sys.executable, "-c", "import sys; sys.stdin.read()"], cwd=wt,
                              stdin=subprocess.PIPE) as process:
            lsof = mod.default_lsof_runner()
            self.assertTrue(mod.worktree_has_active_path(str(wt), *lsof)[0])
            try:
                result = mod.apply_cleanup(str(self.main_repo), plan)
                self.assertFalse(result["ok"], result)
                self.assertEqual(ignored.read_text(), "generated\n")
                for repo in (self.main_repo, self.origin):
                    self.assertEqual(self.git(repo, "rev-parse", ref), oid)
            finally:
                process.terminate()

    def test_apply_keeps_worktree_with_an_open_file_from_outside(self):
        mod = load_module()
        branch, ref, oid, _ = self.remote_only_topic()
        wt = self.tmp / "busy"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        plan = mod.plan_cleanup(str(self.main_repo), merged_prs={branch: oid}, lsof_runner=lambda: (0, ""))
        with subprocess.Popen(
            [sys.executable, "-c", "import sys; f = open(sys.argv[1]); print('ready', flush=True); sys.stdin.read()",
             str(wt / "app.txt")],
            cwd=self.main_repo, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True,
        ) as process:
            try:
                self.assertEqual(process.stdout.readline(), "ready\n")
                result = mod.apply_cleanup(str(self.main_repo), plan)
                self.assertFalse(result["ok"], result)
                self.assertTrue(wt.exists())
                for repo in (self.main_repo, self.origin):
                    self.assertEqual(self.git(repo, "rev-parse", ref), oid)
            finally:
                process.terminate()

    def test_squash_cleanup_cannot_delete_a_racing_local_commit(self):
        branch, ref, _, _ = self.remote_only_topic()
        self.git(self.origin, "update-ref", "-d", ref)
        self.git(self.main_repo, "switch", "-qc", branch)
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "merged by squash")
        oid = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "not merged")
        later = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "switch", "-q", "development")
        self.git(self.main_repo, "update-ref", ref, oid)
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = update-ref ] || { [ "$3" = branch ] && [ "$4" = -D ]; }; then\n'
            '  "$FIXTURE_GIT" -C "$2" update-ref "$FIXTURE_REF" "$FIXTURE_LATER" || exit\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_REF=ref, FIXTURE_LATER=later)
        code, output = self.cleanup("--apply", "--merged-pr", f"{branch}={oid}", "--destination", self.destination())
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.git(self.main_repo, "rev-parse", ref), later)
        self.assertEqual(self.resources(output)["local_branch"]["authorized_oid"], oid)

    def test_apply_keeps_branch_used_by_a_detached_bisect(self):
        branch, ref, start, _ = self.remote_only_topic()
        wt = self.tmp / "bisect"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), start)
        for i in range(3):
            self.git(wt, "commit", "--allow-empty", "-qm", f"test revision {i}")
        tip = self.git(wt, "rev-parse", "HEAD")
        self.git(wt, "push", "-q", "origin", branch)
        self.git(wt, "bisect", "start", tip, start)
        self.assertEqual(self.git(wt, "branch", "--show-current"), "")
        code, output = self.cleanup("--apply", "--merged-pr", f"{branch}={tip}", "--destination", self.destination())
        self.assertNotEqual(code, 0, output)
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", ref), tip)
        self.assertTrue(wt.exists())

    def test_apply_restores_local_ref_when_a_worktree_attaches_at_delete(self):
        branch, ref, oid, scope = self.remote_only_topic()
        self.git(self.origin, "update-ref", "-d", ref)
        self.git(self.main_repo, "branch", branch, oid)
        wt = self.tmp / "racing worktree"
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = update-ref ] && [ "$5" = -d ]; then\n'
            '  "$FIXTURE_GIT" -C "$2" worktree add -q "$FIXTURE_WORKTREE" "$FIXTURE_BRANCH" || exit\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_WORKTREE=str(wt), FIXTURE_BRANCH=branch)
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.git(self.main_repo, "rev-parse", ref), oid)
        self.assertEqual(self.git(wt, "rev-parse", "HEAD"), oid)
        self.assertEqual(self.resources(output)["local_branch"]["reason"], "worktree_ownership_changed")
        self.assertFalse(self.resources(output)["local_branch"]["absence_seen"])

    def test_apply_records_acknowledged_local_ref_deletion_even_when_recreated(self):
        branch, ref, oid, scope = self.remote_only_topic()
        self.git(self.origin, "update-ref", "-d", ref)
        self.git(self.main_repo, "branch", branch, oid)
        self.git(self.main_repo, "config", f"branch.{branch}.remote", "original")
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = update-ref ] && [ "$5" = -d ]; then\n'
            '  "$FIXTURE_GIT" "$@" && "$FIXTURE_GIT" -C "$2" update-ref "$FIXTURE_REF" "$FIXTURE_OID" &&\n'
            '    exec "$FIXTURE_GIT" -C "$2" config "$FIXTURE_BRANCH_CONFIG" recreated\n'
            '  exit 1\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        config_key = f"branch.{branch}.remote"
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_REF=ref, FIXTURE_OID=oid, FIXTURE_BRANCH_CONFIG=config_key)
        _, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        row = self.resources(output)["local_branch"]
        self.assertEqual(self.git(self.main_repo, "rev-parse", ref), oid)
        self.assertEqual(row["status"], "present")
        self.assertTrue(row["absence_seen"])
        self.assertEqual(row["reason"], "resource_reappeared")
        self.assertEqual(self.git(self.main_repo, "config", "--local", "--get", config_key), "recreated")
        self.assertIn({"branch": branch, "kind": "local_branch_config"}, output["applied"]["metadata_retained"])

    def test_apply_keeps_ignored_material_when_main_copy_links_into_worktree(self):
        branch, ref, oid, scope = self.remote_only_topic()
        wt = self.tmp / "snapshot tree"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        main_file = self.main_repo / ".env"
        main_file.unlink()
        unique = wt / ".env"
        unique.write_text("only worktree copy")
        main_file.symlink_to(unique)
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, output)
        self.assertEqual(unique.read_text(), "only worktree copy")
        self.assertEqual(self.resources(output)["worktree"]["reason"], "protected_ignored_material")
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", ref), oid)

    def test_apply_reports_a_rescue_that_would_overwrite_a_different_file(self):
        branch, _, oid, scope = self.remote_only_topic()
        wt = self.tmp / "rescue tree"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        (wt / ".env").write_text("MINE=1\n")
        secrets = self.main_repo / "_support" / "secrets"
        secrets.mkdir(parents=True)
        (self.main_repo / ".git" / "info" / "exclude").write_text("/_support/\n")
        (secrets / "feat-merged-.env").write_text("OTHER=1\n")
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(self.resources(output)["worktree"]["reason"], "rescue_target_exists", output)
        self.assertEqual(((wt / ".env").read_text(), (secrets / "feat-merged-.env").read_text()),
                         ("MINE=1\n", "OTHER=1\n"))

        remote = self.resources(output)["remote_branch"]
        dest = secrets / "feat-merged-.env"
        for condition in ("conflict", "absent", "restored"):
            with self.subTest(condition=condition):
                if condition == "absent":
                    dest.unlink()
                elif condition == "restored":
                    dest.write_text("MINE=1\n")
                    dest.chmod(0o600)
                code, retry = self.resume(scope, remote)
                row = self.resources(retry)["remote_branch"]
                self.assertEqual((wt / ".env").read_text(), "MINE=1\n")
                self.assertEqual(self.git(wt, "rev-parse", "HEAD"), oid)
                if condition == "restored":
                    self.assertEqual((code, row["status"]), (0, "absent"), retry)
                    self.assertEqual(self.git(self.origin, "ls-remote", str(self.origin), f"refs/heads/{branch}"), "")
                else:
                    self.assertEqual((code, row["status"]), (1, "present"), retry)
                    self.assertEqual(self.git(self.origin, "rev-parse", f"refs/heads/{branch}"), oid)
                    if condition == "absent":
                        self.assertFalse(dest.exists(), "a remote retry cannot create a rescue")
                    else:
                        self.assertEqual(dest.read_text(), "OTHER=1\n")

    @contextlib.contextmanager
    def running_producer(self, wt):
        ready, release = self.tmp / "ready", self.tmp / "release"
        job = (
            "import os,sys,time,pathlib\n"
            "ready,release = map(pathlib.Path, sys.argv[1:])\n"
            "ready.write_text(str(os.getppid()))\n"
            "for i in range(300):\n"
            "    if release.exists(): break\n"
            "    time.sleep(0.05)\n"
            "else: raise SystemExit(9)\n"
        )
        with subprocess.Popen([sys.executable, "-I", str(SCRIPT), "record-output", "--repo", str(wt),
                               "--root", "result.pyc", "--", sys.executable, "-I", "-c", job, str(ready), str(release)],
                              cwd=self.tmp, env=self.env, stdin=subprocess.DEVNULL,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE) as producer:
            try:
                for _ in range(150):
                    if ready.exists() or producer.poll() is not None:
                        break
                    time.sleep(0.05)
                self.assertTrue(ready.exists())
                yield producer
            finally:
                release.touch()
                producer.communicate(timeout=20)
                runner = int(ready.read_text())
                for _ in range(150):
                    try:
                        os.kill(runner, 0)
                    except ProcessLookupError:
                        break
                    time.sleep(0.05)
                else:
                    self.fail("check runner did not exit")

    def test_an_active_producer_protects_the_remote_during_a_retry(self):
        branch = "feat/running"
        wt, head = self.merged_worktree(branch, "wt-running")
        scope = ("--merged-pr", f"{branch}={head}")
        code, result = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, result)
        remote = self.resources(result)["remote_branch"]
        with self.running_producer(wt) as producer:
            refused = self.run_producer(wt, 'Path("unexpected.pyc").touch()', "--root", "unexpected.pyc")
            response = json.loads(refused.stdout)
            self.assertEqual((refused.returncode, response["reason"], response["started"]), (2, "worktree_in_use", False))
            self.assertFalse((wt / "unexpected.pyc").exists())
            code, retry = self.resume(scope, remote)
            self.assertEqual(code, 1, retry)
            self.assertEqual(self.resources(retry)["remote_branch"]["reason"], "worktree_in_use")
            self.assertEqual(self.git(self.origin, "rev-parse", f"refs/heads/{branch}"), head)
        self.assertEqual(producer.returncode, 0)

    def test_interrupted_recorder_does_not_start_a_check_after_inspection(self):
        wt, _ = self.merged_worktree("feat/inspection", "wt-inspection")
        ready, release = self.tmp / "inspecting", self.tmp / "continue"
        self.env.update(INSPECTING=str(ready), CONTINUE=str(release))
        (self.fixture_bin / "lsof").write_text(
            '#!/bin/sh\n'
            'echo "$PPID" > "$INSPECTING"\n'
            'i=0; while [ "$i" -lt 150 ]; do [ ! -e "$CONTINUE" ] || exit 0; sleep 0.04; i=$((i+1)); done\n'
            'exit 1\n'
        )
        with subprocess.Popen([sys.executable, "-I", str(SCRIPT), "record-output", "--repo", str(wt),
                               "--root", "late.pyc", "--", "touch", "late.pyc"],
                              cwd=self.tmp, env=self.env, stdin=subprocess.DEVNULL,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE) as recorder:
            try:
                deadline = time.monotonic() + 7
                while not (ready.exists() and ready.stat().st_size) and recorder.poll() is None:
                    self.assertLess(time.monotonic(), deadline)
                    time.sleep(0.04)
                supervisor = int(ready.read_text())
                recorder.kill()
                recorder.wait(timeout=5)
            finally:
                release.touch()
                recorder.communicate(timeout=8)
        deadline = time.monotonic() + 7
        while time.monotonic() < deadline:
            try:
                os.kill(supervisor, 0)
            except ProcessLookupError:
                break
            time.sleep(0.04)
        else:
            self.fail("inspection did not finish")
        self.assertFalse((wt / "late.pyc").exists())

    def test_interrupted_recorder_keeps_the_tree_until_its_check_exits(self):
        branch = "feat/interrupted"
        wt, head = self.merged_worktree(branch, "wt-interrupted")
        scope = ("--merged-pr", f"{branch}={head}", "--destination", self.destination(), "--apply")
        admin = pathlib.Path(self.git(wt, "rev-parse", "--absolute-git-dir"))
        with self.running_producer(wt) as producer:
            producer.terminate()
            self.assertNotEqual(producer.wait(timeout=5), 0)
            code, result = self.cleanup(*scope)
            self.assertEqual(code, 1, result)
            self.assertEqual({row["reason"] for row in self.resources(result).values()}, {"worktree_in_use"})
            self.assertTrue(wt.exists())
            for repo in (self.main_repo, self.origin):
                self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)
        self.assertFalse(list(admin.glob("hive-outputs-*.json")))
        code, result = self.cleanup(*scope)
        self.assertEqual(code, 0, result)
        self.assertFalse(wt.exists())

    def test_apply_keeps_original_when_only_the_final_rescue_is_ignored(self):
        branch, ref, oid, scope = self.remote_only_topic()
        wt = self.tmp / "private-copy"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        (wt / ".env").write_text("private fixture")
        with (self.main_repo / ".gitignore").open("a") as rules:
            rules.write("!/_support/secrets/\n!/_support/secrets/*\n/_support/secrets/*.env\n")
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 1, output)
        self.assertEqual(self.resources(output)["worktree"]["reason"], "rescue_failed")
        self.assertEqual((wt / ".env").read_text(), "private fixture")
        self.assertEqual(list((self.main_repo / "_support" / "secrets").glob("*")), [])
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", ref), oid)

    def test_apply_requires_a_private_independent_rescue_copy(self):
        branch, ref, oid, scope = self.remote_only_topic()
        wt = self.tmp / "shared rescue"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        source = wt / ".env"
        source.write_text("fixture")
        folder = self.main_repo / "_support" / "secrets"
        folder.mkdir(mode=0o700, parents=True)
        (self.main_repo / ".git" / "info" / "exclude").write_text("/_support/\n")
        destination = folder / "feat-merged-.env"
        external = self.tmp / "other"
        external.write_text("fixture")
        external.chmod(0o600)
        os.link(external, destination)
        for case in ("shared", "public", "private"):
            with self.subTest(case):
                if case == "public":
                    destination.unlink()
                    destination.write_text("fixture")
                    destination.chmod(0o644)
                elif case == "private":
                    destination.chmod(0o600)
                code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
                self.assertEqual(destination.read_text(), "fixture")
                if case == "private":
                    self.assertEqual(code, 0, output)
                    self.assertFalse(wt.exists())
                    continue
                self.assertEqual(code, 1, output)
                self.assertEqual(self.resources(output)["worktree"]["reason"], "rescue_target_exists")
                self.assertEqual(source.read_text(), "fixture")
                for repo in (self.main_repo, self.origin):
                    self.assertEqual(self.git(repo, "rev-parse", ref), oid)

    def test_apply_records_acknowledged_worktree_removal_even_when_recreated(self):
        branch, ref, oid, scope = self.remote_only_topic()
        wt = self.tmp / "recreated tree"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = worktree ] && [ "$4" = remove ]; then\n'
            '  "$FIXTURE_GIT" "$@" && exec "$FIXTURE_GIT" -C "$2" worktree add -q "$FIXTURE_WORKTREE" "$FIXTURE_BRANCH"\n'
            '  exit 1\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_WORKTREE=str(wt), FIXTURE_BRANCH=branch)
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.git(wt, "rev-parse", "HEAD"), oid)
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)
        row = self.resources(output)["worktree"]
        self.assertTrue(row["absence_seen"])
        self.assertEqual(row["reason"], "resource_reappeared")

    def test_apply_keeps_ignored_directory_when_main_component_links_into_worktree(self):
        branch, _, oid, scope = self.remote_only_topic()
        wt = self.tmp / "snapshot tree"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        self.git(self.main_repo, "config", "core.excludesFile", str(self.tmp / "ignores"))
        (self.tmp / "ignores").write_text("/snapshot\n")
        snapshot = wt / "snapshot"
        snapshot.mkdir()
        (snapshot / "notes").write_text("only worktree copy")
        (self.main_repo / "snapshot").symlink_to(snapshot, target_is_directory=True)
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, output)
        self.assertEqual((snapshot / "notes").read_text(), "only worktree copy")
        self.assertEqual(self.resources(output)["worktree"]["reason"], "protected_ignored_material")

    def test_apply_rejects_a_remote_tip_changed_during_push_with_local_branch(self):
        branch, ref, oid, scope = self.remote_only_topic()
        self.git(self.main_repo, "branch", branch, oid)
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "next commit")
        later = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "push", "-q", "origin", "HEAD:development")
        self.git(self.main_repo, "fetch", "-q", "origin")
        self.advance_when_pushing(ref, later)
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.git(self.main_repo, "rev-parse", ref), oid)
        self.assertEqual(self.git(self.origin, "rev-parse", ref), later)
        remote = self.resources(output)["remote_branch"]
        self.assertEqual(remote["reason"], "head_changed")
        self.assertEqual(remote["oid"], later)
        self.assertEqual(remote["authorized_oid"], oid)

    def test_apply_records_busy_resources_for_the_next_full_cleanup(self):
        branch, ref, oid, scope = self.remote_only_topic()
        wt = self.tmp / "occupied tree"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        self.git(self.origin, "update-ref", "refs/heads/another-merged", oid)
        self.git(self.origin, "update-ref", "refs/heads/protected-branch", oid)
        proof = self.record_output(wt, 'Path(".DS_Store").write_text("generated")', "--root", ".DS_Store")
        scope += ("--output-proof", f"{branch}={proof['proof']}")
        lsof = self.fixture_bin / "lsof"
        self.env["FIXTURE_CWD"] = str(wt.resolve())
        lsof.write_text('#!/bin/sh\nprintf "n%s\\000" "$FIXTURE_CWD"\n')
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, output)
        rows = self.resources(output)
        for row in rows.values():
            self.assertEqual(row["status"], "present")
            self.assertEqual(row["reason"], "worktree_in_use")
            self.assertEqual(row["authorized_oid"], oid)
            self.assertFalse(row["absence_seen"])
        self.assertEqual(rows["remote_branch"]["destination"], self.destination())
        receipt = self.tmp / "close-receipt.json"
        receipt.write_text(json.dumps(output["hygiene"]["resources"]))
        blocked = json.loads(receipt.read_text())
        remote = next(row for row in blocked if row["kind"] == "remote_branch")
        self.assertEqual((wt / ".DS_Store").read_text(), "generated")
        code, pending = self.resume(scope, remote)
        self.assertEqual(code, 1, pending)
        self.assertEqual(self.resources(pending)["remote_branch"]["reason"], "worktree_in_use")
        lsof.write_text("#!/bin/sh\nexit 0\n")

        code, result = self.cleanup(
            "--merged-pr", f"another-merged={oid}", "--active-branch", "protected-branch",
            "--merged-pr", f"protected-branch={oid}", "--merged-pr", f"{remote['branch']}={remote['authorized_oid']}",
            "--output-proof", f"{branch}={proof['proof']}", "--destination", remote["destination"], "--apply",
        )
        self.assertEqual(code, 0, result)
        old_rows = [row for row in result["hygiene"]["resources"] if row["branch"] == branch]
        self.assertEqual({row["status"] for row in old_rows}, {"absent"})
        self.assertEqual({row["repository"] for row in old_rows}, {remote["repository"]})
        self.assertEqual(self.git(self.origin, "ls-remote", str(self.origin), ref, "refs/heads/another-merged"), "")
        self.assertEqual(self.git(self.origin, "rev-parse", "refs/heads/protected-branch"), oid)
        self.assertFalse(wt.exists())

    def test_local_ancestry_cleanup_without_origin_keeps_remote_unverified(self):
        self.git(self.main_repo, "remote", "remove", "origin")
        self.git(self.main_repo, "branch", "merged-local")
        code, output = self.cleanup("--apply", "--candidate", "merged-local")
        self.assertEqual(code, 0, output)
        self.assertEqual(self.git(self.main_repo, "branch", "--list", "merged-local"), "")
        self.assertEqual(self.resources(output)["remote_branch"]["status"], "unverified")

    def test_historical_non_pr_cleanup_checks_both_tips_and_does_not_adopt_remote_only(self):
        branch, ref, oid, _ = self.remote_only_topic()
        code, output = self.cleanup("--apply", "--candidate", branch)
        self.assertEqual(code, 0, output)
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "later integrated work")
        later = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "push", "-q", "origin", "development")
        self.git(self.main_repo, "switch", "-qc", branch, oid)
        self.git(self.main_repo, "merge", "-q", "--ff-only", later)
        self.git(self.main_repo, "switch", "-q", "development")
        self.git(self.origin, "update-ref", ref, later)
        retry = ("--apply", "--candidate", branch, "--authorized-oid", oid, "--destination", self.destination())
        code, output = self.cleanup(*retry)
        self.assertEqual(code, 0, output)
        for kind, repo in (("local_branch", self.main_repo), ("remote_branch", self.origin)):
            self.assertEqual(self.git(repo, "rev-parse", ref), later)
            self.assertEqual(self.resources(output)[kind]["authorized_oid"], oid)
            self.assertEqual(self.resources(output)[kind]["reason"], "head_changed")
        self.git(self.origin, "update-ref", "-d", ref)
        _, output = self.cleanup(*retry)
        self.assertEqual(self.git(self.main_repo, "rev-parse", ref), later)
        self.assertEqual(self.resources(output)["local_branch"]["reason"], "head_changed")

    def test_a_candidate_in_a_worktree_is_reported_and_kept_when_its_remote_is_elsewhere(self):
        branch, *_ = self.remote_only_topic()
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "integrated work")
        self.git(self.main_repo, "push", "-q", "origin", "development")
        wt = self.tmp / "candidate"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), "development")
        code, output = self.cleanup("--apply", "--candidate", branch)
        self.assertEqual(code, 0, output)
        self.assertEqual(self.resources(output)["worktree"]["reason"], "head_changed")
        self.assertTrue(wt.exists())

    def test_non_pr_cleanup_keeps_branch_when_base_rewinds_after_plan(self):
        mod = load_module()
        start = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "integrated work")
        tip = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "branch", "topic", tip)
        self.git(self.main_repo, "push", "-q", "origin", "development")
        wt = self.tmp / "topic"
        self.git(self.main_repo, "worktree", "add", "-q", str(wt), "topic")
        plan = mod.plan_cleanup(str(self.main_repo), candidates=["topic"])
        self.git(self.main_repo, "reset", "--hard", start)
        self.git(self.origin, "update-ref", "refs/heads/development", start)
        result = mod.apply_cleanup(str(self.main_repo), plan)
        self.assertFalse(result["ok"], result)
        self.assertEqual(self.git(self.main_repo, "rev-parse", "refs/heads/topic"), tip)
        self.assertTrue(wt.exists())

    def test_non_pr_local_delete_verifies_base_in_same_transaction(self):
        start = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "work only integrated locally")
        tip = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "branch", "topic", tip)
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = update-ref ]; then\n'
            '  "$FIXTURE_GIT" -C "$2" update-ref refs/heads/development "$FIXTURE_BASE" || exit\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_BASE=start)
        code, output = self.cleanup("--apply", "--candidate", "topic")
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.git(self.main_repo, "rev-parse", "refs/heads/development"), start)
        self.assertEqual(self.git(self.main_repo, "rev-parse", "refs/heads/topic"), tip)

    def test_full_apply_removes_matching_tracking_ref_and_branch_config(self):
        branch, ref, oid, scope = self.remote_only_topic()
        self.git(self.main_repo, "fetch", "-q", "origin")
        self.git(self.main_repo, "branch", "--track", branch, f"origin/{branch}")
        attempt = self.tmp / "racing-branch-result"
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = config ] && [ "$5" = --remove-section ]; then\n'
            '  "$FIXTURE_GIT" -C "$2" update-ref "$FIXTURE_REF" "$FIXTURE_OID"\n'
            '  printf "%s\\n" "$?" > "$FIXTURE_ATTEMPT"\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_REF=ref, FIXTURE_OID=oid, FIXTURE_ATTEMPT=str(attempt))
        code, result = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertNotEqual(attempt.read_text().strip(), "0")
        self.assertEqual(self.git(self.origin, "ls-remote", str(self.origin), ref), "")
        self.assertEqual(self.git(self.main_repo, "branch", "--list", branch), "")
        self.assertEqual(self.git(self.main_repo, "branch", "-r", "--list", f"origin/{branch}"), "")
        configured = subprocess.run(
            [GIT, "-C", str(self.main_repo), "config", "--local", "--get", f"branch.{branch}.remote"],
            env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(configured.returncode, 1)

    def test_full_apply_preserves_symbolic_tracking_ref(self):
        branch, _, oid, scope = self.remote_only_topic()
        tracking = f"refs/remotes/origin/{branch}"
        self.git(self.main_repo, "symbolic-ref", tracking, "refs/remotes/origin/development")
        code, result = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertEqual(self.git(self.main_repo, "symbolic-ref", tracking), "refs/remotes/origin/development")
        self.assertEqual(self.git(self.main_repo, "rev-parse", tracking), oid)
        self.assertIn({"branch": branch, "kind": "remote_tracking_ref"}, result["applied"]["metadata_retained"])

    def test_full_apply_preserves_tracking_ref_that_becomes_symbolic_before_lock(self):
        branch, _, _, scope = self.remote_only_topic()
        tracking = f"refs/remotes/origin/{branch}"
        self.git(self.main_repo, "fetch", "-q", "origin")
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = update-ref ]; then\n'
            '  "$FIXTURE_GIT" -C "$2" symbolic-ref "$FIXTURE_TRACKING" refs/remotes/origin/development || exit\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_TRACKING=tracking)
        code, result = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertEqual(self.git(self.main_repo, "symbolic-ref", tracking), "refs/remotes/origin/development")
        self.assertIn({"branch": branch, "kind": "remote_tracking_ref"}, result["applied"]["metadata_retained"])

    def test_branch_config_cleanup_does_not_match_a_dotted_sibling(self):
        branch, _, oid, scope = self.remote_only_topic()
        self.git(self.main_repo, "branch", branch, oid)
        sibling_config = f"branch.{branch}.sibling.remote"
        self.git(self.main_repo, "config", sibling_config, "other")
        code, result = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertEqual(self.git(self.main_repo, "config", "--local", "--get", sibling_config), "other")
        self.assertEqual(result["applied"]["metadata_retained"], [])

    def test_non_pr_remote_cleanup_keeps_merged_worktree_and_both_refs(self):
        branch, ref, oid, _ = self.remote_only_topic()
        wt = self.tmp / "non-pr"
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), oid)
        scope = ("--candidate", branch)
        code, result = self.cleanup(*scope, "--apply")
        self.assertEqual(code, 0, result)
        resources = self.resources(result)
        for row in resources.values():
            self.assertEqual(row["status"], "present")
            self.assertEqual(row["reason"], "remote_integration_not_atomic")
        code, result = self.resume(scope, resources["remote_branch"], authorized_oid=oid)
        self.assertNotEqual(code, 0, result)
        self.assertEqual(self.resources(result)["remote_branch"]["reason"], "remote_integration_not_atomic")
        for repo in (self.origin, self.main_repo):
            self.assertEqual(self.git(repo, "rev-parse", ref), oid)
        self.assertEqual(self.git(wt, "rev-parse", "HEAD"), oid)

    def test_remote_resume_never_touches_local_branch_worktree_or_base(self):
        branch, ref, oid, scope = self.remote_only_topic()
        worktree = self.tmp / "topic-worktree"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", branch, str(worktree), "development")
        self.git(self.origin, "update-ref", "refs/heads/other", oid)
        self.git(worktree, "commit", "--allow-empty", "-qm", "next base commit")
        self.git(worktree, "push", "-q", "origin", "HEAD:development")
        self.git(worktree, "reset", "--hard", oid)
        self.git(self.main_repo, "update-ref", "-d", f"refs/remotes/origin/{branch}")
        index = pathlib.Path(self.git(worktree, "rev-parse", "--path-format=absolute", "--git-path", "index"))
        indexed = index.read_bytes()
        tracked = worktree / "app.txt"
        os.utime(tracked, ns=(tracked.stat().st_atime_ns, tracked.stat().st_mtime_ns + 2_000_000_000))
        refs_before = self.git(self.main_repo, "show-ref")
        worktrees_before = self.git(self.main_repo, "worktree", "list", "--porcelain")
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        receipt_row = self.resources(output)["remote_branch"]
        for args, selection in [(("--resume",), receipt_row), ((*scope, "--resume"), None)]:
            code, _ = self.cleanup(*args, selection=selection)
            self.assertNotEqual(code, 0)
            self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)
        code, output = self.resume(scope, receipt_row)
        self.assertEqual(code, 0, output)
        self.assertEqual(self.resources(output)["remote_branch"]["status"], "absent")
        self.assertEqual(self.git(self.origin, "ls-remote", str(self.origin), ref), "")
        self.assertEqual(self.git(self.origin, "rev-parse", "refs/heads/other"), oid)
        self.assertEqual(self.git(self.main_repo, "show-ref"), refs_before)
        self.assertEqual(self.git(self.main_repo, "worktree", "list", "--porcelain"), worktrees_before)
        self.assertEqual(index.read_bytes(), indexed)
        self.assertTrue(worktree.exists())

    def test_resume_checks_live_tip_destination_and_recorded_absence(self):
        _, ref, oid, scope = self.remote_only_topic()
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        receipt_row = self.resources(output)["remote_branch"]
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "new work")
        later = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "push", "-q", "origin", f"HEAD:{ref}")
        code, output = self.resume(scope, receipt_row)
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.git(self.origin, "rev-parse", ref), later)
        self.git(self.origin, "update-ref", ref, oid)
        alternate = self.tmp / "alternate.git"
        self.git(self.tmp, "clone", "-q", "--bare", str(self.origin), str(alternate))
        self.git(self.main_repo, "remote", "set-url", "--push", "origin", str(alternate))
        code, output = self.resume(scope, receipt_row)
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.resources(output)["remote_branch"]["status"], "unverified")
        self.assertEqual(self.git(alternate, "rev-parse", ref), oid)
        self.git(self.main_repo, "remote", "set-url", "origin", str(alternate))
        code, output = self.resume(scope, receipt_row)
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.resources(output)["remote_branch"]["status"], "unverified")
        self.assertEqual(self.git(alternate, "rev-parse", ref), oid)
        self.git(self.main_repo, "remote", "set-url", "origin", str(self.origin))
        self.git(self.main_repo, "remote", "set-url", "--push", "origin", str(self.origin))
        self.git(self.origin, "update-ref", "-d", ref)
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        absent = self.resources(output)["remote_branch"]
        self.assertEqual(absent["status"], "absent")
        self.git(self.origin, "update-ref", ref, oid)
        code, output = self.resume(scope, absent)
        self.assertNotEqual(code, 0, output)
        reappeared = self.resources(output)["remote_branch"]
        self.assertEqual(reappeared["status"], "present")
        self.git(self.main_repo, "remote", "set-url", "origin", str(self.tmp / "missing.git"))
        self.git(self.main_repo, "remote", "set-url", "--push", "origin", str(self.tmp / "missing.git"))
        code, output = self.resume(scope, reappeared)
        offline = self.resources(output)["remote_branch"]
        self.assertNotEqual(code, 0, output)
        self.assertEqual(offline["status"], "unverified")
        self.assertTrue(offline["absence_seen"])
        self.git(self.main_repo, "remote", "set-url", "origin", str(self.origin))
        self.git(self.main_repo, "remote", "set-url", "--push", "origin", str(self.origin))
        code, output = self.resume(scope, offline)
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)

    def test_remote_resume_rejects_a_tip_changed_during_push(self):
        _, ref, oid, scope = self.remote_only_topic()
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        before = self.resources(output)["remote_branch"]
        self.git(self.main_repo, "commit", "--allow-empty", "-qm", "next commit")
        later = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "push", "-q", "origin", "HEAD:development")
        self.advance_when_pushing(ref, later)
        code, output = self.resume(scope, before)
        self.assertNotEqual(code, 0, output)
        blocked = self.resources(output)["remote_branch"]
        self.assertEqual(blocked["status"], "present")
        self.assertEqual(blocked["authorized_oid"], oid)
        self.assertEqual(blocked["oid"], later)
        code, output = self.resume(scope, blocked)
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.git(self.origin, "rev-parse", ref), later)
        self.assertNotEqual(later, oid)

    def test_retry_rejects_another_selector_and_preserves_local_resources(self):
        branch, ref, oid, scope = self.remote_only_topic()
        worktree = self.tmp / "topic worktree"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", branch, str(worktree), "development")
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        resources = self.resources(output)
        code, _ = self.resume(scope, resources["remote_branch"], kind="local_branch")
        self.assertEqual(code, 2)
        code, _ = self.resume(scope, resources["worktree"], path=self.tmp / "other")
        self.assertEqual(code, 2)
        path_alias = worktree.parent / "missing" / ".." / worktree.name
        alternate_row = {**resources["worktree"], "path": str(path_alias)}
        code, output = self.resume(scope, alternate_row, path=worktree)
        self.assertEqual(code, 1, output)
        self.assertEqual(self.resources(output)["worktree"]["status"], "present")
        for selected, path in ((resources["local_branch"], None), (resources["worktree"], worktree)):
            code, output = self.resume(scope, selected, path=path)
            self.assertEqual(code, 1, output)
            self.assertEqual(self.resources(output)[selected["kind"]]["reason"], "local_retry_unsafe")
        self.assertTrue(worktree.exists())
        self.assertEqual(self.git(self.main_repo, "rev-parse", ref), oid)
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)

    def test_sweep_lists_origin_once_per_pass_whatever_the_branch_count(self):
        oid = self.git(self.main_repo, "rev-parse", "HEAD")
        scope = []
        for n in range(6):
            branch = f"feat/merged-{n}"
            if n < 2:
                self.git(self.origin, "update-ref", f"refs/heads/{branch}", oid)
            scope += ["--merged-pr", f"{branch}={oid}"]
        calls = self.tmp / "ls-remote.log"
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'for arg do\n'
            '  if [ "$arg" = ls-remote ]; then echo call >> "$FIXTURE_CALLS"; break; fi\n'
            'done\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_CALLS=str(calls))
        for mode in ((), ("--verify",)):
            calls.write_text("")
            code, output = self.cleanup(*scope, *mode)
            self.assertEqual(code, 0, output)
            self.assertEqual(len(calls.read_text().splitlines()), 1, mode)
        rows = {(row["branch"], row["kind"]): row for row in output["hygiene"]["resources"]}
        self.assertEqual(rows[("feat/merged-0", "remote_branch")]["status"], "present")
        self.assertEqual(rows[("feat/merged-5", "remote_branch")]["status"], "absent")

        wrapper.write_text(
            '#!/bin/sh\n'
            'for arg do\n'
            '  if [ "$arg" = ls-remote ]; then echo call >> "$FIXTURE_CALLS"; fi\n'
            '  if [ "$arg" = --heads ]; then exit 128; fi\n'
            'done\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        calls.write_text("")
        code, fallback = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, fallback)
        self.assertEqual(len(calls.read_text().splitlines()), 7)
        self.assertEqual(fallback["hygiene"], output["hygiene"])

    def test_default_output_is_a_summary_and_absent_merged_branches_are_dropped(self):
        branch, ref, oid, _ = self.remote_only_topic()
        rows = [{"branch": branch, "oid": oid}] + [{"branch": f"old/gone-{n}", "oid": oid} for n in range(40)]
        rows_file = self.tmp / "merged.json"
        rows_file.write_text(json.dumps(rows))
        out = self.tmp / "plan.json"
        result = subprocess.run(
            [sys.executable, "-I", str(SCRIPT), "--repo", str(self.main_repo), "--base", "development",
             "--merged-prs-file", str(rows_file), "--out", str(out)],
            env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        lines = result.stdout.splitlines()
        self.assertEqual(lines[0], "plan: 1 branches to delete, 0 worktrees to remove, 0 kept, 40 already gone")
        self.assertIn(f"- delete {branch} (origin)", lines)
        self.assertEqual(lines[-1], f"full: {out}")
        self.assertLess(len(result.stdout), 400)
        plan = json.loads(out.read_text())
        self.assertEqual(plan["swept_absent"], 40)
        self.assertEqual([b["branch"] for b in plan["branches"]], [branch])
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)
        self.assertIn(f"destination: {self.destination()}", lines)

    def run_summary(self, *args):
        return subprocess.run(
            [sys.executable, "-I", str(SCRIPT), "--repo", str(self.main_repo), "--base", "development", *args],
            env=self.env, capture_output=True, text=True,
        )

    def test_sweep_keeps_the_named_work_branch_and_hidden_remote_refs(self):
        branch, ref, oid, _ = self.remote_only_topic()
        self.git(self.origin, "config", "uploadpack.hideRefs", ref)
        rows_file = self.tmp / "merged.json"
        rows_file.write_text(json.dumps([{"branch": branch, "oid": oid}, {"branch": "old/gone", "oid": oid}]))
        code, plan = self.cleanup("--merged-prs-file", str(rows_file))
        self.assertEqual(code, 0, plan)
        self.assertEqual(plan["swept_absent"], 1)
        self.assertEqual([b["branch"] for b in plan["branches"]], [branch])

        gone = "fix/own-work"
        rows_file.write_text(json.dumps([{"branch": "old/gone", "oid": oid}]))
        code, output = self.cleanup(
            "--merged-pr", f"{gone}={oid}", "--merged-prs-file", str(rows_file),
            "--destination", self.destination(), "--apply",
        )
        self.assertEqual(output["applied"]["errors"], [])
        self.assertEqual(output["swept_absent"], 1)
        rows = {row["kind"]: row for row in output["hygiene"]["resources"] if row["branch"] == gone}
        self.assertEqual(rows["local_branch"]["status"], "absent")
        self.assertEqual(rows["remote_branch"]["status"], "absent")

    def test_out_must_name_a_new_file_before_anything_runs(self):
        existing = self.tmp / "receipt.json"
        existing.write_text("earlier rows")
        for path in (existing, self.tmp / "missing" / "plan.json"):
            result = self.run_summary("--out", str(path))
            self.assertEqual(result.returncode, 2, result.stdout)
            self.assertIn("--out must name a new file", result.stderr)
        self.assertEqual(existing.read_text(), "earlier rows")
        out = self.tmp / "plan.json"
        result = self.run_summary("--out", str(out))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(stat.S_IMODE(out.stat().st_mode), 0o600)

    def test_missing_or_hidden_remote_ref_is_not_verified_absent(self):
        branch, ref, oid, _ = self.remote_only_topic()
        scope = ("--candidate", branch)
        self.git(self.origin, "config", "uploadpack.hideRefs", ref)
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        hidden = self.resources(output)["remote_branch"]
        self.assertEqual(hidden["status"], "present")
        self.assertEqual(hidden["reason"], "remote_ref_hidden")
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)
        self.git(self.main_repo, "remote", "remove", "origin")
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        self.assertEqual(self.resources(output)["remote_branch"]["status"], "unverified")
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)

    def test_reappeared_hidden_ref_overrides_deletion_acknowledgment(self):
        _, ref, oid, scope = self.remote_only_topic()
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        receipt_row = self.resources(output)["remote_branch"]
        hook = self.origin / "hooks" / "post-receive"
        hook.write_text(
            '#!/bin/sh\n'
            '"$FIXTURE_GIT" update-ref "$FIXTURE_REF" "$FIXTURE_OID" &&\n'
            'exec "$FIXTURE_GIT" config uploadpack.hideRefs "$FIXTURE_REF"\n'
        )
        hook.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_REF=ref, FIXTURE_OID=oid)
        code, output = self.resume(scope, receipt_row)
        self.assertEqual(code, 1, output)
        current = self.resources(output)["remote_branch"]
        self.assertEqual(current["status"], "present")
        self.assertTrue(current["absence_seen"])
        self.assertEqual(current["reason"], "resource_reappeared")
        self.assertEqual(self.git(self.origin, "rev-parse", ref), oid)

    def test_scoped_http_settings_cannot_enable_redirects_for_origin(self):
        module = load_module()
        url = "https://example.invalid/repository.git"
        self.git(self.main_repo, "config", f"http.{url}.followRedirects", "true")
        code, active, _ = module.run_origin(
            str(self.main_repo), url, "config", "--get-urlmatch", "http.followRedirects", url
        )
        self.assertEqual(code, 0)
        self.assertEqual(active.strip(), "false")

    def test_verify_preserves_protected_material_and_sanitizes_diagnostics(self):
        branch, _, _, scope = self.remote_only_topic()
        worktree = self.tmp / "topic-worktree"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", branch, str(worktree), "development")
        self.git(worktree, "config", "core.excludesFile", str(self.tmp / "ignores"))
        (self.tmp / "ignores").write_text("protected-*.txt\n")
        protected_file = worktree / "protected-private-marker.txt"
        protected_file.write_text("synthetic fixture")
        gone_origin = self.tmp / "missing.git"
        self.git(self.main_repo, "remote", "set-url", "origin", str(gone_origin))
        code, output = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, output)
        resources = self.resources(output)
        self.assertEqual(resources["remote_branch"]["status"], "unverified")
        self.assertEqual(resources["worktree"]["status"], "present")
        self.assertEqual(resources["worktree"]["reason"], "protected_ignored_material")
        self.assertNotIn(protected_file.name, json.dumps(output))
        self.assertNotIn(str(gone_origin), json.dumps(output))
        self.assertTrue(protected_file.exists())
        code, output = self.resume(scope, resources["worktree"], path=worktree)
        self.assertNotEqual(code, 0, output)
        self.assertEqual(self.resources(output)["worktree"]["reason"], "protected_ignored_material")
        self.assertNotIn(protected_file.name, json.dumps(output))
        self.assertTrue(protected_file.exists())

    def checked_output(self, wt, command, *options, expected_exit=0):
        runner = ROOT / "content/skills/hive-core/scripts/checks/run_check.py"
        result = subprocess.run(
            [sys.executable, "-I", str(runner), "--output-worktree", str(wt), *options, "--", *command],
            cwd=self.main_repo, env=self.env, capture_output=True, text=True, timeout=30,
        )
        self.assertEqual(result.returncode, expected_exit, result.stderr)
        self.assertLessEqual(len(result.stdout.encode()), 8000)
        self.assertNotIn("private producer output", result.stdout + result.stderr)
        row = json.loads(result.stdout)
        self.assertEqual(row["exit"], expected_exit)
        return row

    def test_check_reuse_does_not_run_the_command_or_claim_new_files(self):
        branch = "feat/checked"
        wt, head = self.merged_worktree(branch, "wt-checked")
        counter = self.tmp / "invocations"
        checkpoint = self.tmp / "checkpoint.json"
        command = [sys.executable, "-I", "-c", """
from pathlib import Path
import sys
with Path(sys.argv[1]).open("a") as stream:
    stream.write("run\\n")
Path("output.pyc").write_text(Path("settings.pyc").read_text())
print('{"reused":true,"log":"/tmp/fake"}')
print("private producer output")
""", str(counter)]
        options = ("--output-root", "output.pyc")
        (wt / "settings.pyc").write_text("value=one\n")
        first = self.checked_output(wt, command, *options)
        self.assertEqual((first["started"], first["reused"], first["files"]), (True, False, 1))
        self.assertRegex(first["proof"], r"^[0-9a-f]{64}$")
        checkpoint.write_text(json.dumps({"branch": branch, "tree": str(wt), "proof": first["proof"]}))
        self.assertEqual(counter.read_text(), "run\n")
        saved = json.loads(checkpoint.read_text())
        prior = ("--previous-output", saved["proof"])
        extra = wt / "unexpected.pyc"
        extra.write_text("unclaimed")
        second = self.checked_output(wt, command, *options, *prior, "--output-root", extra.name)
        self.assertEqual((second["started"], second["reused"], second["files"], second["proof"]),
                         (False, True, 0, None))
        self.assertEqual(second["log"], first["log"])
        self.assertEqual(counter.read_text(), "run\n")
        scope = ("--merged-pr", f"{branch}={head}")
        code, preview = self.cleanup(*scope, "--output-proof", f"{branch}={saved['proof']}")
        self.assertEqual(code, 0, preview)
        self.assertEqual(preview["worktrees"][0]["action"], "keep")
        self.assertEqual(extra.read_text(), "unclaimed")
        extra.unlink()
        (wt / "settings.pyc").write_text("value=two\n")
        fresh = self.checked_output(wt, command, *options, *prior, "--fresh")
        self.assertEqual((fresh["started"], fresh["reused"], fresh["files"]), (True, False, 1))
        self.assertNotEqual(fresh["proof"], first["proof"])
        self.assertEqual(counter.read_text(), "run\nrun\n")
        self.assertEqual((wt / "output.pyc").read_text(), "value=two\n")
        (wt / "settings.pyc").unlink()
        code, result = self.cleanup(*scope, "--output-proof", f"{branch}={fresh['proof']}",
                                    "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertFalse(wt.exists())
        self.assertEqual({row["status"] for row in self.resources(result).values()}, {"absent"})

    def test_supervision_never_claims_a_cache_hit_from_an_ordinary_check(self):
        wt, _ = self.merged_worktree("feat/cached", "wt-cached")
        output = wt / "existing.pyc"
        command = [sys.executable, "-I", "-c", "from pathlib import Path; Path('existing.pyc').touch(exist_ok=False)"]
        runner = ROOT / "content/skills/hive-core/scripts/checks/run_check.py"
        subprocess.run([sys.executable, "-I", str(runner), "--log", "../earlier.log", "--", *command], check=True,
                       cwd=wt, env=self.env, capture_output=True)
        row = self.checked_output(wt, command, "--output-root", output.name)
        self.assertEqual((row["reused"], row["started"], row["proof"], row["files"]), (True, False, None, 0))
        self.assertTrue(output.exists())
        self.assertTrue(os.path.isabs(row["log"]))
        self.assertEqual(pathlib.Path(row["log"]).resolve(), (wt.parent / "earlier.log").resolve())

    def test_supervised_command_stops_when_its_runner_is_cancelled(self):
        runner = ROOT / "content/skills/hive-core/scripts/checks/run_check.py"
        job = """
import os, sys, time
from pathlib import Path
ready, release = map(Path, sys.argv[1:])
ready.write_text(str(os.getpid()))
for _ in range(250):
    if release.exists():
        break
    time.sleep(0.04)
Path("late.pyc").touch()
"""
        for sig in (signal.SIGTERM, signal.SIGKILL):
            with self.subTest(signal=sig.name):
                wt, _ = self.merged_worktree(f"feat/stop-{sig}", f"wt-stop-{sig}")
                admin = pathlib.Path(self.git(wt, "rev-parse", "--absolute-git-dir"))
                ready, release = self.tmp / f"ready-{sig}", self.tmp / f"release-{sig}"
                with subprocess.Popen(
                    [sys.executable, "-I", str(runner), "--output-worktree", str(wt), "--output-root", "late.pyc",
                     "--", sys.executable, "-I", "-c", job, str(ready), str(release)],
                    cwd=self.main_repo, env=self.env, stdin=subprocess.DEVNULL,
                    stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                ) as proc:
                    try:
                        deadline = time.monotonic() + 8
                        while not (ready.exists() and ready.stat().st_size) and proc.poll() is None:
                            self.assertLess(time.monotonic(), deadline)
                            time.sleep(0.04)
                        pid = int(ready.read_text())
                        proc.send_signal(sig)
                        proc.communicate(timeout=8)
                        self.assertNotEqual(proc.returncode, 0)
                        deadline = time.monotonic() + 2
                        while time.monotonic() < deadline:
                            try:
                                os.kill(pid, 0)
                            except ProcessLookupError:
                                break
                            time.sleep(0.04)
                        else:
                            self.fail("command outlived its cancelled runner")
                        self.assertFalse((wt / "late.pyc").exists())
                        self.assertFalse(list(admin.glob("hive-outputs-*.json")))
                    finally:
                        release.touch()

    def test_supervision_distinguishes_failed_commands_from_refusals(self):
        wt, _ = self.merged_worktree("feat/failure", "wt-failure")
        command = [sys.executable, "-I", "-c", "from pathlib import Path; Path('partial.pyc').touch(); raise SystemExit(7)"]
        options = ("--output-root", "partial.pyc")
        rejected = self.checked_output(wt, command, *options, "--previous-output", "0" * 64, expected_exit=2)
        self.assertEqual((rejected["started"], rejected["proof"], rejected["reason"]), (False, None, "proof_unverified"))
        self.assertFalse((wt / "partial.pyc").exists())
        failed = self.checked_output(wt, command, *options, expected_exit=7)
        self.assertEqual((failed["started"], failed["reused"], failed["proof"]), (True, False, None))
        self.assertTrue((wt / "partial.pyc").exists())
        missing = self.checked_output(wt, [str(self.tmp / "missing-tool")], *options, expected_exit=127)
        self.assertIsNone(missing["proof"])
        self.assertFalse(missing["started"])
        self.assertTrue(missing["log"] and pathlib.Path(missing["log"]).is_file())
        capped = self.checked_output(wt, [sys.executable, "-I", "-c", "print('x' * 50)"],
                                     *options, "--max-bytes", "10", expected_exit=125)
        self.assertEqual((capped["started"], capped["proof"]), (True, None))
        self.assertEqual(pathlib.Path(capped["log"]).stat().st_size, 10)

    def test_apply_removes_only_proven_outputs_and_identical_ignored_files(self):
        branch = "feat/merged"
        wt, head = self.merged_worktree(branch, "wt-merged")
        (wt / ".env").write_text("PORT=3000\n")
        first = self.record_output(wt, """
print("private producer output")
Path("__pycache__").mkdir()
Path("__pycache__/mod.pyc").write_bytes(b"123")
""", "--root", "__pycache__")
        second = self.record_output(wt, """
Path("__pycache__/mod.pyc").write_bytes(b"456")
Path(".DS_Store").write_text("generated")
""", "--root", "__pycache__", "--root", ".DS_Store", "--previous", first["proof"])
        self.assertEqual(second["files"], 2)
        scope = ("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={second['proof']}")
        code, plan = self.cleanup(*scope)
        self.assertEqual(code, 0, plan)
        self.assertEqual(plan["worktrees"][0]["action"], "remove_worktree")
        self.assertEqual(plan["branches"][0]["action"], "delete_branch")
        self.assertEqual((wt / "__pycache__/mod.pyc").read_bytes(), b"456")
        code, result = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertTrue(result["applied"]["ok"], result)
        self.assertFalse(wt.exists())
        self.assertEqual((self.main_repo / ".env").read_text(), "PORT=3000\n")
        self.assertEqual({row["status"] for row in self.resources(result).values()}, {"absent"})

    def test_apply_keeps_material_and_active_users_found_during_final_checks(self):
        for active in (False, True):
            with self.subTest(active=active):
                branch = f"feat/final-{int(active)}"
                wt, head = self.merged_worktree(branch, f"wt-final-{int(active)}")
                proof = self.record_output(wt, 'Path("out.pyc").touch()', "--root", "out.pyc")
                late = wt / "late.pyc"
                self.env.update(FIXTURE_GIT=GIT, FIXTURE_MAIN=str(self.main_repo.resolve()),
                                FIXTURE_MARKER=str(self.tmp / f"scanned-{int(active)}"),
                                FIXTURE_FILE=str(wt / "app.txt" if active else late))
                wrapper = self.fixture_bin / "git"
                wrapper.write_text(
                    '#!/bin/sh\n'
                    'if [ "$2" = "$FIXTURE_MAIN" ] && [ "$4" = ls-files ] && [ "$6" = --others ]; then\n'
                    '  if [ -e "$FIXTURE_MARKER" ]; then\n'
                    '    test -f "$FIXTURE_FILE" || echo keep > "$FIXTURE_FILE"\n'
                    '    touch "$FIXTURE_MARKER.open"\n'
                    '  else touch "$FIXTURE_MARKER"; fi\n'
                    'fi\n'
                    'exec "$FIXTURE_GIT" "$@"\n'
                )
                wrapper.chmod(0o755)
                if active:
                    (self.fixture_bin / "lsof").write_text(
                        '#!/bin/sh\n'
                        'if [ -e "$FIXTURE_MARKER.open" ]; then printf "p98\\0ceditor\\0n%s\\0" "$FIXTURE_FILE"; fi\n'
                        'exit 0\n'
                    )
                code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(),
                                            "--output-proof", f"{branch}={proof['proof']}", "--apply")
                self.assertTrue(pathlib.Path(self.env["FIXTURE_MARKER"] + ".open").exists())
                self.assertEqual(code, 1, result)
                if not active:
                    self.assertEqual(late.read_text(), "keep\n")
                    self.assertEqual(result["worktrees"][0]["exceptions"], ["late.pyc"])
                rows = self.resources(result).values()
                self.assertEqual({row["status"] for row in rows}, {"present"})
                self.assertEqual({row["reason"] for row in rows},
                                 {"worktree_in_use" if active else "protected_ignored_material"})
                for repo in (self.main_repo, self.origin):
                    self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_apply_never_deletes_a_note_written_by_the_last_git_operation(self):
        branch = "feat/final-write"
        wt, head = self.merged_worktree(branch, "wt-final-write")
        marker = self.tmp / "wrote"
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_TREE=str(wt), FIXTURE_MARKER=str(marker))
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = worktree ] && { [ "$4" = move ] || [ "$4" = remove ]; } &&\n'
            '   [ -d "$FIXTURE_TREE" ] && [ ! -e "$FIXTURE_MARKER" ]; then\n'
            '  echo note > "$FIXTURE_TREE/late.pyc" && touch "$FIXTURE_MARKER"\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(), "--apply")
        self.assertTrue(marker.exists())
        self.assertEqual(code, 1, result)
        self.assertEqual((wt / "late.pyc").read_text(), "note\n")
        self.assertEqual(self.git(wt, "rev-parse", "HEAD"), head)
        self.assertEqual({row["status"] for row in self.resources(result).values()}, {"present"})
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_interrupted_removal_never_overwrites_a_recreated_path_or_sweeps_the_parked_tree(self):
        branch = "feat/recovery"
        wt, head = self.merged_worktree(branch, "wt-recovery")
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_TREE=str(wt))
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3" = worktree ] && [ "$4" = move ]; then\n'
            '  "$FIXTURE_GIT" "$@" || exit 1\n'
            '  mkdir "$FIXTURE_TREE" && echo new > "$FIXTURE_TREE/other.txt"\n'
            '  exit 0\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        scope = ("--merged-pr", f"{branch}={head}", "--destination", self.destination(), "--apply")
        code, result = self.cleanup(*scope)
        wrapper.unlink()
        self.assertEqual(code, 1, result)
        parked = pathlib.Path(result["worktrees"][0]["recovery_path"])
        self.assertEqual(self.git(parked, "rev-parse", "HEAD"), head)
        self.assertEqual((wt / "other.txt").read_text(), "new\n")
        _, again = self.cleanup(*scope)
        self.assertEqual(again["worktrees"][0]["reason"], "worktree_recovery_required")
        self.assertEqual(self.git(parked, "rev-parse", "HEAD"), head)
        self.assertEqual((wt / "other.txt").read_text(), "new\n")
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_apply_from_the_linked_tree_removes_it_and_reads_back_from_main(self):
        branch = "feat/link-target"
        wt, head = self.merged_worktree(branch, "wt-link-target")
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(),
                                    "--apply", repo=wt)
        self.assertEqual(code, 0, result)
        self.assertFalse(wt.exists())
        self.assertFalse(list(self.tmp.glob(".hive-retire-*")))
        self.assertEqual({row["status"] for row in self.resources(result).values()}, {"absent"})

    def test_restore_cannot_enter_a_directory_or_link_recreated_by_another_writer(self):
        for kind in ("link", "directory", "empty"):
            with self.subTest(kind=kind):
                branch = f"feat/recovery-{kind}"
                wt, head = self.merged_worktree(branch, f"wt-recovery-{kind}")
                (wt / ".env").write_text("fixture")
                other = self.tmp / f"other-{kind}"
                other.mkdir()
                self.env.update(FIXTURE_GIT=GIT, FIXTURE_TREE=str(wt.resolve()), FIXTURE_OTHER=str(other),
                                FIXTURE_KIND=kind)
                wrapper = self.fixture_bin / "git"
                wrapper.write_text(
                    '#!/bin/sh\n'
                    'if [ "$3" = worktree ] && [ "$4" = move ]; then\n'
                    '  if [ "$6" = "$FIXTURE_TREE" ]; then echo note > "$FIXTURE_TREE/late.pyc";\n'
                    '  elif [ "$FIXTURE_KIND" = link ]; then ln -s "$FIXTURE_OTHER" "$FIXTURE_TREE" || exit 1;\n'
                    '  elif [ "$FIXTURE_KIND" = directory ]; then mkdir -p "$FIXTURE_TREE" && touch "$FIXTURE_TREE/other";\n'
                    '  else mkdir "$FIXTURE_TREE" && touch "$FIXTURE_OTHER/created"; fi\n'
                    'fi\n'
                    'exec "$FIXTURE_GIT" "$@"\n'
                )
                wrapper.chmod(0o755)
                scope = ("--merged-pr", f"{branch}={head}", "--destination", self.destination(), "--apply")
                code, result = self.cleanup(*scope)
                wrapper.unlink()
                self.assertEqual(code, 1, result)
                retained = next(item for item in result["worktrees"] if item["branch"] == branch)
                if kind == "empty":
                    if (other / "created").exists():
                        self.assertEqual(list(wt.iterdir()), [])
                elif kind == "directory":
                    self.assertEqual(list(wt.iterdir()), [wt / "other"])
                else:
                    self.assertEqual(list(other.iterdir()), [])
                    self.assertTrue(wt.is_symlink() or (wt / other.name).is_symlink())
                if kind == "empty" and not (other / "created").exists():
                    self.assertNotIn("recovery_path", retained)
                    parked = wt
                else:
                    parked = pathlib.Path(retained["recovery_path"])
                self.assertEqual((parked / "late.pyc").read_text(), "note\n")
                self.assertEqual((parked / ".env").read_text(), "fixture")
                self.assertEqual(self.git(parked, "rev-parse", "HEAD"), head)
                self.cleanup(*scope)
                for repo in (self.main_repo, self.origin):
                    self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_private_copy_changed_during_the_last_process_check_blocks_removal_and_retry(self):
        branch = "feat/rescue"
        wt, head = self.merged_worktree(branch, "wt-rescue")
        (wt / "node_modules").mkdir()
        source = wt / "node_modules" / ".env"
        source.write_text("fixture")
        backup = self.main_repo / "_support" / "secrets" / "feat-rescue-node_modules-.env"
        self.env.update(FIXTURE_PARENT=str(self.tmp), FIXTURE_COPY=str(backup))
        lsof = self.fixture_bin / "lsof"
        lsof.write_text(
            '#!/bin/sh\n'
            'for dir in "$FIXTURE_PARENT"/.hive-retire-*; do\n'
            '  if [ -d "$dir" ]; then echo changed > "$FIXTURE_COPY"; fi\n'
            'done\n'
            'exit 0\n'
        )
        scope = ("--merged-pr", f"{branch}={head}")
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(backup.read_text(), "changed\n")
        self.assertEqual(code, 1, output)
        self.assertEqual(source.read_text(), "fixture")
        remote = self.resources(output)["remote_branch"]
        self.assertEqual(remote["reason"], "rescue_target_exists")
        backup.write_text("fixture")
        lsof.write_text(
            '#!/bin/sh\n'
            'if [ -e "$FIXTURE_PARENT/checked" ]; then echo changed > "$FIXTURE_COPY";\n'
            'else touch "$FIXTURE_PARENT/checked"; fi\n'
            'exit 0\n'
        )
        code, retry = self.resume(scope, remote)
        self.assertEqual(backup.read_text(), "changed\n")
        self.assertEqual(code, 1, retry)
        self.assertEqual(self.resources(retry)["remote_branch"]["reason"], "rescue_target_exists")
        self.assertEqual(source.read_text(), "fixture")
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_identical_main_copy_changed_after_isolation_keeps_the_original(self):
        branch = "feat/main-copy"
        wt, head = self.merged_worktree(branch, "wt-main-copy")
        original, backup = wt / ".env", self.main_repo / ".env"
        original.write_text(backup.read_text())
        before = original.read_bytes()
        self.env.update(FIXTURE_COPY=str(backup), FIXTURE_PARENT=str(self.tmp))
        (self.fixture_bin / "lsof").write_text(
            '#!/bin/sh\n'
            'for dir in "$FIXTURE_PARENT"/.hive-retire-*; do\n'
            '  if [ -d "$dir" ]; then echo changed > "$FIXTURE_COPY"; fi\n'
            'done\n'
            'exit 0\n'
        )
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(), "--apply")
        self.assertEqual(backup.read_text(), "changed\n")
        self.assertEqual(code, 1, result)
        self.assertEqual(original.read_bytes(), before)
        self.assertEqual({row["status"] for row in self.resources(result).values()}, {"present"})
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_copy_changed_during_final_inventory_keeps_the_original(self):
        mod = load_module()
        scan = os.scandir
        for kind in ("private", "main"):
            with self.subTest(kind=kind), unittest.mock.patch.dict(os.environ, self.env):
                branch = f"feat/latest-{kind}"
                wt, head = self.merged_worktree(branch, f"wt-{kind}")
                original = wt / ".env"
                original.write_text("fixture")
                backup = self.main_repo / "_support/secrets/feat-latest-private-.env"
                if kind == "main":
                    backup = self.main_repo / ".env"
                    backup.write_text("fixture")
                proof = self.record_output(wt, 'Path("out.pyc").touch()', "--root", "out.pyc")
                identity = wt.stat()

                def change_copy(folder):
                    if isinstance(folder, int) and os.path.samestat(identity, os.fstat(folder)) and not wt.exists():
                        self.assertTrue(backup.is_file())
                        backup.write_text("changed")
                    return scan(folder)

                plan = mod.plan_cleanup(str(self.main_repo), merged_prs={branch: head},
                                        output_proofs={branch: proof["proof"]})
                with unittest.mock.patch.object(os, "scandir", change_copy):
                    result = mod.apply_cleanup(str(self.main_repo), plan)
                self.assertEqual(backup.read_text(), "changed")
                self.assertFalse(result["ok"], result)
                self.assertEqual(original.read_text(), "fixture")
                for repo in (self.main_repo, self.origin):
                    self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_apply_preserves_a_file_created_during_the_process_recheck(self):
        branch = "feat/late"
        wt, head = self.merged_worktree(branch, "wt-late")
        marker = self.tmp / "checked"
        self.env.update(FIXTURE_MARKER=str(marker), FIXTURE_LATE=str(wt / "late.pyc"))
        (self.fixture_bin / "lsof").write_text(
            '#!/bin/sh\n'
            'if [ -f "$FIXTURE_MARKER" ]; then echo late > "$FIXTURE_LATE"; else touch "$FIXTURE_MARKER"; fi\n'
            'exit 0\n'
        )
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(), "--apply")
        self.assertEqual(code, 1, result)
        self.assertEqual((wt / "late.pyc").read_text(), "late\n")
        self.assertEqual(result["worktrees"][0]["exceptions"], ["late.pyc"])
        self.assertEqual({row["reason"] for row in self.resources(result).values()}, {"protected_ignored_material"})
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_apply_keeps_tracked_edits_git_status_does_not_show(self):
        for flag in ("assume-unchanged", "skip-worktree"):
            with self.subTest(flag=flag):
                branch = f"feat/{flag}"
                wt, head = self.merged_worktree(branch, f"wt-{flag}")
                self.git(wt, "update-index", "--" + flag, "app.txt")
                (wt / "app.txt").write_text("local\n")
                self.assertEqual(self.git(wt, "status", "--porcelain"), "")
                code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(),
                                            "--apply")
                self.assertEqual(code, 0, result)
                self.assertEqual((wt / "app.txt").read_text(), "local\n")
                self.assertEqual(self.resources(result)["worktree"]["reason"], "worktree_unverified")
                for repo in (self.main_repo, self.origin):
                    self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_apply_rechecks_proven_bytes_after_planning(self):
        mod = load_module()
        branch = "feat/edited"
        wt, head = self.merged_worktree(branch, "wt-edited")
        output = wt / "result.pyc"
        proof = self.record_output(wt, 'Path("result.pyc").write_bytes(b"123")', "--root", output.name)
        plan = mod.plan_cleanup(str(self.main_repo), base="development", merged_prs={branch: head},
                                output_proofs={branch: proof["proof"]}, lsof_runner=lambda: (0, ""))
        self.assertEqual(plan["worktrees"][0]["action"], "remove_worktree")
        output.write_bytes(b"456")
        result = mod.apply_cleanup(str(self.main_repo), plan)
        self.assertFalse(result["ok"], result)
        self.assertEqual(output.read_bytes(), b"456")
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_supervised_commit_renews_output_across_one_head_advance(self):
        branch = "feat/hook-outputs"
        wt, old = self.merged_worktree(branch, "wt-hook-outputs")
        start = self.record_output(wt, 'Path("node_modules").mkdir();Path("node_modules/out").touch()',
                                   "--root", "node_modules")
        hook = self.main_repo / ".git/hooks/pre-commit"
        hook.write_text("#!/bin/sh\nset -e\necho updated > node_modules/out\nln -s out node_modules/link\n")
        hook.chmod(0o755)
        (wt / "app.txt").write_text("ready")
        result = self.commit_output(wt, start["proof"])
        self.assertEqual(result["commit_state"], "committed")
        self.assertEqual(result["output"]["files"], 2)
        head = self.git(wt, "rev-parse", "HEAD")
        self.assertEqual((result["sha"], self.git(wt, "rev-parse", "HEAD^")), (head, old))
        self.git(wt, "push", "-q", "origin", branch)
        self.git(self.main_repo, "merge", "--ff-only", branch)
        self.git(self.main_repo, "push", "-q", "origin", "development")
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(),
                                    "--output-proof", f"{branch}={result['output']['proof']}", "--apply")
        self.assertEqual(code, 0, result)
        self.assertFalse(wt.exists(), result)

    def commit_output(self, wt, proof=None, *, expected=0, extra=()):
        script = ROOT / "content/skills/git-workflow/scripts/git_state.py"
        previous = ("--previous-output", proof) if proof else ()
        result = subprocess.run([sys.executable, "-I", str(script), "commit", "--repo", str(wt),
                                 "--output-root", "node_modules", *previous, *extra,
                                 "-m", "commit subject", "--", "app.txt"], env=self.env, cwd=self.main_repo,
                                capture_output=True, text=True, timeout=30)
        self.assertEqual(result.returncode, expected, result.stderr)
        self.assertLessEqual(len(result.stdout.encode()), 8000)
        return json.loads(result.stdout)

    def test_commit_outcome_remains_visible_when_a_hook_or_receipt_fails(self):
        wt, old = self.merged_worktree("feat/hook-result", "wt-hook-result")
        (wt / "app.txt").write_text("ready")
        hook = self.main_repo / ".git/hooks/pre-commit"
        hook.write_text("#!/bin/sh\nexit 1\n")
        hook.chmod(0o755)
        result = self.commit_output(wt, expected=1)
        self.assertIsNone(result["output"]["proof"])
        self.assertEqual(result["commit_state"], "unchanged")
        self.assertEqual(self.git(wt, "rev-parse", "HEAD"), old)
        hook.write_text("#!/bin/sh\nln -s ../outside node_modules\n")
        result = self.commit_output(wt, expected=1)
        self.assertIsNone(result["output"]["proof"])
        self.assertEqual(result["commit_state"], "committed")
        self.assertIn("do not retry", result["error"])
        self.assertEqual(result["sha"], self.git(wt, "rev-parse", "HEAD"))
        self.assertEqual(self.git(wt, "rev-parse", "HEAD^"), old)

    def test_post_commit_replacing_a_staged_blob_prevents_output_proof(self):
        wt, old = self.merged_worktree("feat/staged", "wt-staged")
        (wt / "app.txt").write_text("ready")
        (wt / "other.txt").write_text("staged")
        self.git(wt, "add", "other.txt")
        hook = self.main_repo / ".git/hooks/post-commit"
        hook.write_text("#!/bin/sh\nset -e\nunset GIT_INDEX_FILE\necho later > other.txt\ngit add other.txt\n"
                        "mkdir node_modules\ntouch node_modules/generated\n")
        hook.chmod(0o755)
        result = self.commit_output(wt, expected=1)
        self.assertEqual(result["commit_state"], "committed")
        self.assertEqual(self.git(wt, "rev-parse", "HEAD^"), old)
        self.assertEqual(self.git(wt, "show", ":other.txt"), "later")
        self.assertIsNone(result["output"]["proof"])
        self.assertEqual(result["preserved_staged"], [])
        self.assertIn("do not retry", result["error"])

    def test_only_a_supervised_single_commit_can_advance_the_producer_head(self):
        wt, old = self.merged_worktree("feat/advanced", "wt-advanced")
        command = [GIT, "commit", "--allow-empty", "-m", "unexpected"]
        output = self.checked_output(wt, command, "--output-root", "node_modules", expected_exit=2)
        self.assertEqual((output["proof"], output["reason"]), (None, "output_unverified"))
        self.assertEqual(self.git(wt, "rev-parse", "HEAD^"), old)
        (wt / "app.txt").write_text("change")
        hook = self.main_repo / ".git/hooks/post-commit"
        hook.write_text("#!/bin/sh\nset -e\nmkdir node_modules\ntouch node_modules/output\n"
                        "git branch second\ngit symbolic-ref HEAD refs/heads/second\n")
        hook.chmod(0o755)
        result = self.commit_output(wt, expected=1)
        self.assertEqual(result["commit_state"], "unknown")
        self.assertIsNone(result["output"]["proof"])
        self.assertIn("do not retry", result["error"])
        self.assertEqual(self.git(wt, "branch", "--show-current"), "second")
        self.assertEqual(self.git(wt, "rev-parse", "HEAD^^"), old)

    def test_supervised_commit_timeout_has_no_receipt_or_second_commit(self):
        wt, head = self.merged_worktree("feat/late-hook", "wt-late-hook")
        (wt / "app.txt").write_text("change")
        hook = self.main_repo / ".git/hooks/post-commit"
        hook.write_text("#!/bin/sh\nmkdir node_modules\ntouch node_modules/late\nsleep 15\n")
        hook.chmod(0o755)
        result = self.commit_output(wt, expected=1, extra=("--timeout", "2"))
        self.assertEqual(result["commit_state"], "committed")
        self.assertIsNone(result["output"]["proof"])
        self.assertEqual(self.git(wt, "rev-parse", "HEAD^"), head)
        self.assertTrue((wt / "node_modules/late").exists())

    def test_checked_reinstall_preserves_owned_links_without_claiming_their_targets(self):
        branch = "feat/reinstall"
        wt, head = self.merged_worktree(branch, "wt-reinstall")
        outside = self.tmp / "outside"
        outside.write_text("preserve")
        cache = self.main_repo / "node_modules"
        cache.mkdir()
        (cache / "alias").symlink_to(outside)
        producer = [sys.executable, "-I", "-c", """
import sys
from pathlib import Path
folder = Path("node_modules")
folder.mkdir(exist_ok=True)
(folder / "bundle").write_text(sys.argv[1])
(folder / "alias").unlink(missing_ok=True)
(folder / "alias").symlink_to(sys.argv[2])
"""]
        options = ("--output-root", "node_modules", "--fresh")
        first = self.checked_output(wt, [*producer, "first", "bundle"], *options)
        self.assertEqual(first["files"], 2)
        second = self.checked_output(wt, [*producer, "second", str(outside)], *options,
                                     "--previous-output", first["proof"])
        self.assertEqual(second["files"], 2)
        admin = pathlib.Path(self.git(wt, "rev-parse", "--absolute-git-dir"))
        receipt = (admin / f"hive-outputs-{second['proof']}.json").read_text()
        self.assertNotIn(str(outside), receipt)
        self.assertEqual(json.loads(receipt)["previous"], first["proof"])
        self.assertEqual(json.loads(receipt)["version"], 2)
        scope = ("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={second['proof']}")
        code, result = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertFalse(wt.exists())
        self.assertEqual(outside.read_text(), "preserve")
        self.assertEqual((cache / "alias").read_text(), "preserve")

    def test_successor_cannot_hide_a_stale_claim_even_when_main_now_matches(self):
        branch = "feat/stale"
        wt, head = self.merged_worktree(branch, "wt-stale")
        root = ("--root", "node_modules")
        first = self.record_output(wt, """
Path("node_modules").mkdir()
Path("node_modules/old").write_text("original")
Path("node_modules/touched").write_text("first")
""", *root)
        (wt / "node_modules/old").write_text("external")
        (wt / "node_modules/touched").chmod(0o700)
        (self.main_repo / "node_modules").mkdir()
        (self.main_repo / "node_modules/old").write_text("external")
        proof = first["proof"]
        for text in ("next", "latest"):
            run = self.record_output(wt, f'Path("node_modules/generated").write_text("{text}")',
                                     *root, "--previous", proof)
            proof = run["proof"]
            self.assertEqual(run["files"], 1)
            code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={proof}")
            self.assertEqual(code, 0, result)
            row = result["worktrees"][0]
            self.assertNotIn("review_digest", row)
            self.assertEqual(row["causes"], {"changed_content": 1, "changed_identity": 1})
            self.assertCountEqual(row["exceptions"], ["node_modules/old", "node_modules/touched"])

    def test_moving_a_stale_output_cannot_clear_its_blocker(self):
        branch = "feat/moved"
        wt, head = self.merged_worktree(branch, "wt-moved")
        first = self.record_output(wt, 'Path("node_modules").mkdir(); Path("node_modules/out").touch()',
                                   "--root", "node_modules")
        (wt / "node_modules/out").write_text("external")
        (self.main_repo / "node_modules").mkdir()
        (self.main_repo / "node_modules/moved").write_text("external")
        second = self.record_output(wt, 'Path("node_modules/out").rename("node_modules/moved")',
                                    "--root", "node_modules", "--previous", first["proof"])
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={second['proof']}",
                                    "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertTrue(wt.exists(), second)
        self.assertEqual((wt / "node_modules/moved").read_text(), "external")
        self.assertEqual(second["blocked"], 1)
        row = result["worktrees"][0]
        self.assertEqual(row["causes"], {"missing_claim": 1})
        self.assertNotIn("review_digest", row)

    def test_output_missing_during_a_different_production_stays_blocked(self):
        branch = "feat/missing"
        wt, head = self.merged_worktree(branch, "wt-missing")
        first = self.record_output(wt, 'Path("old.pyc").touch()', "--root", "old.pyc")
        second = self.record_output(wt, 'Path("old.pyc").unlink(); Path("new.pyc").touch()',
                                    "--root", "new.pyc", "--previous", first["proof"])
        code, plan = self.cleanup("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={second['proof']}")
        self.assertEqual(code, 0, plan)
        self.assertEqual(plan["worktrees"][0].get("causes"), {"missing_claim": 1})
        self.assertEqual(second["blocked"], 1)
        (wt / "old.pyc").touch()
        third = self.record_output(wt, 'Path("old.pyc").touch()', "--root", "old.pyc", "--previous", second["proof"])
        self.assertEqual(third["blocked"], 1)
        self.assertEqual(third["files"], 1)

    def test_new_link_cannot_claim_a_replaced_link_or_promote_a_legacy_record(self):
        branch = "feat/links"
        wt, head = self.merged_worktree(branch, "wt-link-record")
        proof = self.record_output(wt, """
Path("node_modules").mkdir()
Path("node_modules/link").symlink_to("missing")
""", "--root", "node_modules")
        self.assertEqual(proof["files"], 1)
        admin = pathlib.Path(self.git(wt, "rev-parse", "--absolute-git-dir"))
        record = json.loads((admin / f"hive-outputs-{proof['proof']}.json").read_bytes())
        record["version"] = 1
        raw = json.dumps(record).encode()
        digest = hashlib.sha256(raw).hexdigest()
        legacy = admin / f"hive-outputs-{digest}.json"
        legacy.write_bytes(raw)
        legacy.chmod(0o600)
        scope = ("--merged-pr", f"{branch}={head}")
        _, plan = self.cleanup(*scope, "--output-proof", f"{branch}={digest}")
        self.assertEqual(plan["worktrees"][0]["causes"], {"proof_unverified": 1})
        link = wt / "node_modules/link"
        link.unlink()
        link.symlink_to("other")
        _, plan = self.cleanup(*scope, "--output-proof", f"{branch}={proof['proof']}")
        self.assertEqual(plan["worktrees"][0]["causes"], {"changed_content": 1})
        self.assertNotIn("review_digest", plan["worktrees"][0])

    def test_previous_proof_cannot_adopt_a_note_moved_over_an_output(self):
        branch = "feat/note"
        wt, head = self.merged_worktree(branch, "wt-note")
        folder = wt / "__pycache__"
        folder.mkdir()
        (folder / "note").write_text("keep")
        first = self.record_output(wt, 'Path("__pycache__/build").touch()', "--root", "__pycache__")
        second = self.record_output(wt, 'Path("__pycache__/note").replace("__pycache__/build")',
                                    "--root", "__pycache__", "--previous", first["proof"])
        self.assertEqual(second["files"], 0)
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={second['proof']}",
                                    "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertEqual(result["worktrees"][0]["exceptions"], ["__pycache__/build"])
        self.assertEqual((folder / "build").read_text(), "keep")

    def test_corrupt_or_unbound_proof_gives_no_ownership_or_retry(self):
        branch = "feat/receipt"
        wt, head = self.merged_worktree(branch, "wt-receipt")
        proof = self.record_output(wt, 'Path("made.pyc").touch()', "--root", "made.pyc")["proof"]
        admin = pathlib.Path(self.git(wt, "rev-parse", "--absolute-git-dir"))
        manifest = admin / f"hive-outputs-{proof}.json"
        self.assertEqual(stat.S_IMODE(manifest.stat().st_mode), 0o600)
        manifest.write_bytes(manifest.read_bytes() + b"\n")
        scope = ("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={proof}")
        code, result = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, result)
        resources = self.resources(result)
        self.assertEqual(resources["worktree"]["reason"], "worktree_unverified")
        self.assertEqual(resources["worktree"]["causes"], {"proof_unverified": 1})
        code, result = self.resume(scope, resources["remote_branch"])
        self.assertEqual(code, 1, result)
        self.assertEqual(self.resources(result)["remote_branch"]["reason"], "worktree_unverified")
        self.assertEqual(self.git(self.origin, "rev-parse", f"refs/heads/{branch}"), head)
        bad = self.run_producer(wt, 'Path("unexpected").touch()', "--root", "made.pyc", "--previous", proof)
        self.assertNotEqual(bad.returncode, 0, bad.stdout)
        self.assertFalse((wt / "unexpected").exists())
        refusal = json.loads(bad.stdout)
        self.assertEqual((refusal["reason"], refusal["started"]), ("proof_unverified", False))
        manifest.unlink()
        code, plan = self.cleanup(*scope)
        self.assertEqual(code, 0, plan)
        self.assertEqual(plan["worktrees"][0]["causes"], {"proof_unverified": 1})
        self.assertIn("check producer", self.run_summary(*scope, "--verify").stdout)
        code, _ = self.cleanup("--merged-pr", f"{branch}={head}", "--output-proof", f"other={proof}")
        self.assertEqual(code, 2)
        self.assertTrue((wt / "made.pyc").exists())

    def test_proof_excludes_prior_and_unexpected_files_and_secrets(self):
        branch = "feat/mixed"
        wt, head = self.merged_worktree(branch, "wt-mixed")
        cache = wt / "node_modules"
        cache.mkdir()
        (cache / "prior").write_text("old")
        proof = self.record_output(wt, """
Path("node_modules/prior").write_text("new")
Path("node_modules/owned").write_text("ok")
Path("node_modules/.env").write_text("PORT=2")
Path("outside.pyc").write_text("outside")
""", "--root", "node_modules")
        self.assertEqual(proof["files"], 1)
        (cache / "late").write_text("after")
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={proof['proof']}",
                                    "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        item = result["worktrees"][0]
        self.assertEqual(item["action"], "keep")
        self.assertCountEqual(item["exceptions"], ["node_modules/prior", "node_modules/late", "outside.pyc"])
        self.assertEqual(item["rescue"], ["node_modules/.env"])
        self.assertEqual((cache / ".env").read_text(), "PORT=2")
        self.assertEqual((cache / "owned").read_text(), "ok")

    def test_failed_producer_leaves_its_partial_output_protected(self):
        branch = "feat/failed"
        wt, head = self.merged_worktree(branch, "wt-failed")
        self.record_output(wt, """
Path("partial.pyc").write_bytes(b"partial")
print("private producer output")
raise SystemExit(7)
""", "--root", "partial.pyc", expected_exit=7)
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertEqual((wt / "partial.pyc").read_bytes(), b"partial")

    def test_producer_never_starts_without_a_verified_idle_tree_and_scoped_output(self):
        wt, _ = self.merged_worktree("feat/blocked", "wt-blocked")
        marker = wt / "started.pyc"
        for root, lsof_exit in ((".", 0), ("../outside", 0), (".git", 0), ("_support", 0), (marker.name, 1)):
            with self.subTest(root=root, lsof_exit=lsof_exit):
                (self.fixture_bin / "lsof").write_text(f"#!/bin/sh\nexit {lsof_exit}\n")
                result = self.run_producer(wt, 'Path("started.pyc").touch()', "--root", root)
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertFalse(marker.exists())
                refusal = json.loads(result.stdout)
                self.assertEqual(refusal["reason"], "worktree_unverified" if lsof_exit else "invalid_output_root")
                self.assertIs(refusal["started"], False)

    def test_unicode_paths_follow_the_filesystem_without_adopting_a_distinct_note(self):
        branch = "feat/unicode"
        wt, _ = self.merged_worktree(branch, "wt-unicode")
        self.git(wt, "config", "core.precomposeunicode", "true")
        raw, composed = "cafe\u0301.txt", "caf\u00e9.txt"
        (wt / raw).write_text("tracked")
        self.git(wt, "add", "--", raw)
        self.git(wt, "commit", "-q", "-m", "unicode")
        head = self.git(wt, "rev-parse", "HEAD")
        self.git(wt, "push", "-q", "origin", branch)
        self.git(self.main_repo, "merge", "-q", "--no-edit", branch)
        self.git(self.main_repo, "push", "-q", "origin", "development")
        self.assertEqual(self.git(wt, "status", "--porcelain"), "")
        proof = self.record_output(wt, 'Path("cafe\\u0301").mkdir();Path("cafe\\u0301/item.pyc").touch()',
                                   "--root", "cafe\u0301")
        self.assertEqual(proof["files"], 1)
        scope = ("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={proof['proof']}")
        code, result = self.cleanup(*scope)
        self.assertEqual(code, 0, result)
        self.assertEqual(result["worktrees"][0]["action"], "remove_worktree", result)
        if not (wt / composed).exists():
            (self.main_repo / ".git" / "info" / "exclude").write_text("caf*.txt\n")
            (wt / composed).write_text("private note")
            code, result = self.cleanup(*scope, "--destination", self.destination(), "--apply")
            self.assertEqual(code, 0, result)
            self.assertEqual(result["worktrees"][0]["exceptions"], [composed])
            self.assertEqual((wt / composed).read_text(), "private note")

    def test_proof_does_not_cover_a_replaced_file_with_identical_bytes(self):
        branch = "feat/replaced"
        wt, head = self.merged_worktree(branch, "wt-replaced")
        first = self.record_output(wt, 'Path("old.pyc").write_text("same")', "--root", "old.pyc")
        replacement = self.tmp / "replacement"
        replacement.write_text("same")
        replacement.replace(wt / "old.pyc")
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={first['proof']}")
        self.assertEqual(code, 0, result)
        self.assertEqual(result["worktrees"][0]["exceptions"], ["old.pyc"])

    def test_private_inventory_lists_every_exception_under_a_cache(self):
        branch = "feat/inventory"
        wt, head = self.merged_worktree(branch, "wt-inventory")
        (wt / "__pycache__").mkdir()
        paths = [f"__pycache__/private-entry-{i}" for i in range(2010)]
        for path in paths:
            (wt / path).touch()
        report = self.tmp / "inventory.json"
        result = self.run_summary("--merged-pr", f"{branch}={head}", "--out", str(report))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertLessEqual(len((result.stdout + result.stderr).encode()), 8000)
        self.assertNotIn("private-entry-", result.stdout + result.stderr)
        self.assertEqual(stat.S_IMODE(report.stat().st_mode), 0o600)
        item = json.loads(report.read_text())["worktrees"][0]
        self.assertEqual(item["action"], "keep")
        self.assertCountEqual(item["exceptions"], paths)
        self.assertRegex(item.get("review_digest", ""), r"^[0-9a-f]{64}$")
        self.assertNotIn(item["review_digest"], result.stdout)
        self.assertIn("2010 exceptions", result.stdout)

    def merged_worktree(self, branch, name):
        wt = self.tmp / name
        self.git(self.main_repo, "worktree", "add", "-q", "-b", branch, str(wt), "development")
        (wt / f"{name}.txt").write_text("done\n")
        self.git(wt, "add", f"{name}.txt")
        self.git(wt, "commit", "-q", "-m", name)
        self.git(wt, "push", "-q", "origin", branch)
        self.git(self.main_repo, "merge", "-q", "--no-edit", branch)
        self.git(self.main_repo, "push", "-q", "origin", "development")
        return wt, self.git(wt, "rev-parse", "HEAD")

    def test_a_bare_repository_lets_its_clean_worktrees_go(self):
        mod, bare = load_module(), self.tmp / "bare.git"
        self.git(self.tmp, "clone", "-q", "--bare", str(self.origin), str(bare))
        heads = {}
        for name in ("clean", "secret"):
            self.git(bare, "worktree", "add", "-q", "-b", f"feat/{name}", str(self.tmp / name), "development")
            self.git(self.tmp / name, "commit", "-q", "--allow-empty", "-m", name)
            heads[f"feat/{name}"] = self.git(self.tmp / name, "rev-parse", "HEAD")
            self.git(bare, "update-ref", "refs/heads/development", heads[f"feat/{name}"])
            self.git(bare, "push", "-q", "origin", "development", f"feat/{name}")
        (self.tmp / "secret" / ".env").write_text("PORT=1\n")
        plan = mod.plan_cleanup(str(bare), base="development", merged_prs=heads, lsof_runner=lambda: (0, ""))
        result = mod.apply_cleanup(str(bare), plan)
        self.assertFalse((self.tmp / "clean").exists(), result)
        self.assertTrue((self.tmp / "secret" / ".env").exists(), "no main checkout can keep its copy")

    def plan_for(self, mod, branch, head):
        plan = mod.plan_cleanup(str(self.main_repo), base="development", merged_prs={branch: head},
                                lsof_runner=lambda: (0, ""))
        return plan, next(item for item in plan["worktrees"] if item["branch"] == branch)

    def inventory_preview(self, branch, head, *options):
        scope = ("--merged-pr", f"{branch}={head}", *options)
        code, plan = self.cleanup(*scope)
        self.assertEqual(code, 0, plan)
        item = next(row for row in plan["worktrees"] if row.get("branch") == branch)
        self.assertEqual(item["action"], "keep")
        self.assertRegex(item.get("review_digest", ""), r"^[0-9a-f]{64}$")
        return item, (*scope, "--destination", self.destination(), "--apply",
                      "--approve-ignored", f"{branch}={item['review_digest']}")

    def test_same_path_links_need_review_but_only_real_incoming_links_block_it(self):
        branch = "feat/independent"
        wt, head = self.merged_worktree(branch, "wt-independent")
        for root in (self.main_repo, wt):
            folder = root / "node_modules"
            folder.mkdir()
            (folder / "package").write_text("original")
            (folder / "alias").symlink_to("package")
        item, apply = self.inventory_preview(branch, head)
        self.assertEqual(item["exceptions"], ["node_modules/alias"])
        self.assertEqual(item["causes"], {"unattributed": 1})
        shared = self.main_repo / "node_modules/alias"
        intermediate = self.tmp / "redirect"
        intermediate.symlink_to(wt / "node_modules")
        admin = pathlib.Path(self.git(wt, "rev-parse", "--absolute-git-dir"))
        for target in (wt / "node_modules/package", intermediate / "package", admin / "HEAD", "alias"):
            with self.subTest(target=target):
                shared.unlink()
                shared.symlink_to(target)
                code, blocked = self.cleanup(*apply[:2])
                self.assertEqual(code, 0, blocked)
                self.assertNotIn("review_digest", blocked["worktrees"][0])
                self.assertNotEqual(self.cleanup(*apply)[0], 0)
                self.assertTrue(wt.is_dir())
        shared.unlink()
        shared.symlink_to("package")
        _, fresh = self.inventory_preview(branch, head)
        code, result = self.cleanup(*fresh)
        self.assertEqual(code, 0, result)
        self.assertFalse(wt.exists())
        self.assertEqual(shared.read_text(), "original")

    def test_proven_outputs_do_not_break_another_checkouts_links(self):
        branch = "feat/consumer"
        wt, head = self.merged_worktree(branch, "wt-consumer")
        proof = self.record_output(wt, 'Path("out.pyc").touch()', "--root", "out.pyc")["proof"]
        args = ("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={proof}")
        shared = self.main_repo / "consumer"
        via = self.tmp / "redirect"
        via.symlink_to(wt)
        admin = pathlib.Path(self.git(wt, "rev-parse", "--absolute-git-dir"))
        for target, cause in ((wt / "out.pyc", "incoming_reference"), (via / "out.pyc", "incoming_reference"),
                              (admin / "HEAD", "incoming_reference"),
                              ("consumer", "reference_unverified")):
            with self.subTest(target=target):
                shared.symlink_to(target)
                code, result = self.cleanup(*args, "--destination", self.destination(), "--apply")
                self.assertEqual(code, 0, result)
                self.assertTrue((wt / "out.pyc").is_file())
                self.assertEqual(result["worktrees"][0]["causes"], {cause: 1})
                self.assertEqual(self.git(self.origin, "rev-parse", f"refs/heads/{branch}"), head)
                shared.unlink()

    def test_regular_file_in_main_cannot_be_a_parent_link(self):
        branch = "feat/regular"
        wt, head = self.merged_worktree(branch, "wt-regular")
        main = self.main_repo / "node_modules"
        main.write_text("independent")
        proof = self.record_output(wt, 'Path("node_modules").mkdir(); Path("node_modules/out").touch()',
                                   "--root", "node_modules")["proof"]
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={proof}",
                                    "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertFalse(wt.exists(), result)
        self.assertEqual(main.read_text(), "independent")

    def test_incoming_link_after_approval_replaces_the_old_cause(self):
        branch = "feat/late-consumer"
        wt, head = self.merged_worktree(branch, "wt-late-consumer")
        output = wt / "output.pyc"
        output.touch()
        _, apply = self.inventory_preview(branch, head)
        shared = self.main_repo / "consumer"
        self.env.update(OUTPUT=str(output), CONSUMER=str(shared), MARKER=str(self.tmp / "checked"))
        (self.fixture_bin / "lsof").write_text(
            '#!/bin/sh\n'
            'if [ -f "$MARKER" ]; then ln -sf "$OUTPUT" "$CONSUMER"; else touch "$MARKER"; fi\n'
            'exit 0\n')
        code, result = self.cleanup(*apply)
        self.assertEqual(code, 1, result)
        self.assertTrue(shared.is_file())
        self.assertEqual(self.resources(result)["worktree"]["causes"], {"unattributed": 1, "incoming_reference": 1})
        self.assertNotIn("reviewed", result["worktrees"][0])
        self.assertIn("check incoming links", "\n".join(load_module().summarize(result)))

    def test_changed_outputs_explain_the_blocker_without_listing_private_names(self):
        branch = "feat/diagnostics"
        wt, head = self.merged_worktree(branch, "wt-diagnostics")
        proof = self.record_output(wt, """
Path("node_modules").mkdir()
for name in ("cache", "private-output"):
    Path("node_modules", name).write_text("first")
""", "--root", "node_modules")["proof"]
        (wt / "node_modules/private-output").write_text("second")
        (wt / "node_modules/cache").chmod(0o600)
        (wt / "other.pyc").touch()
        args = ("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={proof}")
        for flag in ((), ("--verify",)):
            with self.subTest(flag=flag):
                report = self.tmp / ("verified.json" if flag else "planned.json")
                result = self.run_summary(*args, *flag, "--out", str(report))
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertLessEqual(len((result.stdout + result.stderr).encode()), 8000)
                self.assertNotIn("private-output", result.stdout + result.stderr)
                self.assertIn("changed content: 1", result.stdout)
                self.assertIn("changed identity: 1", result.stdout)
                self.assertIn("check producer", result.stdout)
                data = json.loads(report.read_text())
                item = self.resources(data)["worktree"] if flag else data["worktrees"][0]
                self.assertEqual(item["causes"], {"changed_content": 1, "changed_identity": 1, "unattributed": 1})
                self.assertNotIn("review_digest", item)

    def test_only_the_reviewed_ignored_inventory_can_be_removed(self):
        branch = "feat/outputs"
        wt, head = self.merged_worktree(branch, "wt-outputs")
        target = self.tmp / "shared-input"
        target.write_text("outside")
        cache = wt / "node_modules"
        cache.mkdir()
        (cache / "file").write_text("generated")
        (cache / "link").symlink_to(target)
        (cache / "missing").symlink_to("../absent")
        proof = self.record_output(wt, 'Path("out.pyc").touch()', "--root", "out.pyc")
        inputs = ("--output-proof", f"{branch}={proof['proof']}")
        item, apply = self.inventory_preview(branch, head, *inputs)
        self.assertEqual(item["exceptions"], ["node_modules/file", "node_modules/link", "node_modules/missing"])
        self.assertEqual(item["link_count"], 2)
        self.assertNotIn(str(target), json.dumps(item))
        code, held = self.cleanup(*apply[:-2])
        self.assertEqual(code, 0, held)
        self.assertEqual({row["status"] for row in self.resources(held).values()}, {"present"})
        code, removed = self.cleanup(*apply)
        self.assertEqual(code, 0, removed)
        self.assertFalse(wt.exists())
        self.assertEqual(target.read_text(), "outside")
        self.assertEqual({row["status"] for row in self.resources(removed).values()}, {"absent"})
        self.assertNotIn("retained files or links", "\n".join(load_module().summarize(removed)))
        self.assertEqual(self.git(self.origin, "ls-remote", str(self.origin), f"refs/heads/{branch}"), "")
        self.assertFalse(self.git(self.main_repo, "branch", "--list", branch))

    def test_an_inventory_decision_cannot_be_rebound_or_reused_for_a_retry(self):
        branch = "feat/bound"
        wt, head = self.merged_worktree(branch, "wt-bound")
        (wt / "unproven.pyc").touch()
        item, apply = self.inventory_preview(branch, head)
        scope, approval = apply[:2], apply[-2:]
        code, result = self.cleanup(*scope, "--verify")
        self.assertEqual(code, 0, result)
        remote = self.resources(result)["remote_branch"]
        sweep = self.tmp / "sweep.json"
        sweep.write_text(json.dumps([{"branch": branch, "oid": head}]))
        for args in (
            (*scope, *approval),
            (*scope, "--verify", *approval),
            (*scope, "--resume", "--resource", "remote_branch", branch, *approval),
            ("--merged-prs-file", str(sweep), *apply[2:]),
            (*apply, "--candidate", "feat/other"),
            (*apply, *approval),
            (*apply[:-1], "feat/other=" + item["review_digest"]),
            (*apply[:-1], branch + "=bad"),
        ):
            with self.subTest(arguments=args):
                code, _ = self.cleanup(*args, selection=remote)
                self.assertEqual(code, 2)
        code, result = self.cleanup(*apply, "--worktree", branch, str(self.tmp / "another-tree"))
        self.assertNotEqual(code, 0, result)
        self.assertTrue(wt.is_dir())
        (wt / "unproven.pyc").unlink()
        code, result = self.cleanup(*apply)
        self.assertNotEqual(code, 0, result)
        self.assertTrue(wt.is_dir())
        self.git(self.main_repo, "worktree", "remove", str(wt))
        code, result = self.cleanup(*apply)
        self.assertNotEqual(code, 0, result)
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_review_requires_unchanged_entries_and_independent_protections(self):
        branch = "feat/changes"
        wt, head = self.merged_worktree(branch, "wt-changes")
        file, link = wt / "data.pyc", wt / "link.pyc"
        file.write_bytes(b"a")
        link.symlink_to("one")
        for change in ("link", "same-bytes", "extra", "usage", "protected", "incoming", "destination"):
            with self.subTest(change=change):
                item, apply = self.inventory_preview(branch, head)
                extra = wt / "new.pyc"
                incoming = self.main_repo / "other-name"
                if change == "link":
                    link.unlink()
                    link.symlink_to("two")
                elif change == "same-bytes":
                    other = self.tmp / "replacement"
                    other.write_bytes(b"a")
                    other.replace(file)
                elif change == "extra":
                    extra.touch()
                elif change == "usage":
                    self.env["BUSY"] = str(wt / "app.txt")
                    (self.fixture_bin / "lsof").write_text('#!/bin/sh\nprintf "n%s\\000" "$BUSY"\n')
                elif change == "protected":
                    apply += ("--open-pr-base", branch)
                elif change == "incoming":
                    incoming.symlink_to(link)
                elif change == "destination":
                    other = self.tmp / "another.git"
                    self.git(self.tmp, "clone", "-q", "--bare", str(self.origin), str(other))
                    self.git(self.main_repo, "remote", "set-url", "origin", str(other))
                    apply = (*apply[:3], hashlib.sha256(os.fsencode(other.resolve())).hexdigest(), *apply[4:])
                code, result = self.cleanup(*apply)
                self.assertNotEqual(code, 0, result)
                self.assertTrue(link.is_symlink())
                self.assertEqual(file.read_bytes(), b"a")
                for repo in (self.main_repo, self.origin):
                    self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)
                if change in ("link", "same-bytes", "extra"):
                    current, _ = self.inventory_preview(branch, head)
                    self.assertNotEqual(current["review_digest"], item["review_digest"])
                if change == "extra":
                    extra.unlink()
                if change == "usage":
                    (self.fixture_bin / "lsof").write_text("#!/bin/sh\nexit 0\n")
                if change == "incoming":
                    incoming.unlink()
                if change == "destination":
                    self.assertEqual(self.git(other, "rev-parse", f"refs/heads/{branch}"), head)

    def test_mixed_or_uncertain_inventory_never_has_a_review_selector(self):
        branch = "feat/mixed"
        wt, head = self.merged_worktree(branch, "wt-mixed")
        cache = wt / "node_modules"
        cache.mkdir()
        (cache / "eligible").touch()
        scope = ("--merged-pr", f"{branch}={head}")

        def assert_protected(*options):
            code, plan = self.cleanup(*scope, *options)
            self.assertEqual(code, 0, plan)
            item = next(row for row in plan["worktrees"] if row.get("branch") == branch)
            self.assertEqual(item["action"], "keep")
            self.assertNotIn("review_digest", item)
            self.assertTrue((cache / "eligible").exists())

        self.inventory_preview(branch, head)
        for rel in ("untracked", "node_modules/.npmrc", "node_modules/cert.pem", "node_modules/_support/notes",
                    "node_modules/profile.key", "node_modules/.env", "node_modules/.netrc"):
            with self.subTest(path=rel):
                path = wt / rel
                path.parent.mkdir(exist_ok=True)
                path.write_text("fixture")
                assert_protected()
                path.unlink()
        hardlink = cache / "hard"
        os.link(cache / "eligible", hardlink)
        assert_protected()
        hardlink.unlink()
        neighbor = self.tmp / wt.name.upper()
        if neighbor.exists():
            neighbor = self.tmp / "neighbor"
        self.git(self.main_repo, "worktree", "add", "-q", "--detach", str(neighbor), "development")
        for incoming in (self.main_repo / "alias", self.main_repo / ".git/hooks/hook",
                         self.main_repo / "node_modules/sub/.git", neighbor / "alias"):
            with self.subTest(incoming=incoming):
                incoming.parent.mkdir(exist_ok=True, parents=True)
                incoming.symlink_to(cache)
                try:
                    assert_protected()
                finally:
                    incoming.unlink()
        assert_protected("--output-proof", f"{branch}=" + "0" * 64)
        proof = self.record_output(wt, 'Path("claimed.pyc").touch()', "--root", "claimed.pyc")
        (wt / "claimed.pyc").write_text("new owner")
        assert_protected("--output-proof", f"{branch}={proof['proof']}")
        (wt / "app.txt").write_text("edited")
        assert_protected()

    def test_review_requires_an_existing_verified_private_copy(self):
        branch = "feat/private"
        wt, head = self.merged_worktree(branch, "wt-private")
        (wt / "output.pyc").touch()
        (wt / ".env").write_text("local fixture")
        secrets = self.main_repo / "_support" / "secrets"
        secrets.mkdir(mode=0o700, parents=True)
        (self.main_repo / ".git" / "info" / "exclude").write_text("/_support/secrets/\n")
        saved = secrets / "feat-private-.env"
        saved.write_text("local fixture")
        saved.chmod(0o600)
        _, apply = self.inventory_preview(branch, head)
        saved.write_text("other fixture")
        code, result = self.cleanup(*apply)
        self.assertNotEqual(code, 0, result)
        self.assertEqual((wt / ".env").read_text(), "local fixture")
        self.assertEqual(saved.read_text(), "other fixture")
        saved.write_text("local fixture")
        _, apply = self.inventory_preview(branch, head)
        code, result = self.cleanup(*apply, "--worktree", branch, str(wt))
        self.assertEqual(code, 0, result)
        self.assertEqual(saved.read_text(), "local fixture")
        self.assertFalse(wt.exists())

    def test_review_of_a_local_candidate_does_not_adopt_a_remote_copy(self):
        branch = "feat/local"
        wt, head = self.merged_worktree(branch, "wt-local")
        (wt / "out.pyc").touch()
        scope = ("--candidate", branch)
        self.git(self.origin, "update-ref", "-d", f"refs/heads/{branch}", head)
        code, result = self.cleanup(*scope)
        self.assertEqual(code, 0, result)
        digest = result["worktrees"][0]["review_digest"]
        self.git(self.origin, "update-ref", f"refs/heads/{branch}", head)
        code, result = self.cleanup(*scope, "--apply", "--approve-ignored", f"{branch}={digest}")
        self.assertNotEqual(code, 0, result)
        self.assertTrue((wt / "out.pyc").exists())
        self.assertEqual(self.git(self.origin, "rev-parse", f"refs/heads/{branch}"), head)

    def test_nested_output_can_be_inspected_under_a_descriptor_limit(self):
        branch = "feat/nested-output"
        wt, head = self.merged_worktree(branch, "wt-nested")
        folder = wt / "node_modules" / pathlib.Path(*(["a"] * 130))
        folder.mkdir(parents=True)
        (folder / "output").touch()
        script = """
import resource, runpy, sys
sys.argv.pop(0)
resource.setrlimit(resource.RLIMIT_NOFILE, (256, 256))
runpy.run_path(sys.argv[0], run_name="__main__")
"""
        result = subprocess.run(
            [sys.executable, "-I", "-c", script, str(SCRIPT), "--repo", str(self.main_repo),
             "--base", "development", "--json", "--merged-pr", f"{branch}={head}"],
            env=self.env, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        item = json.loads(result.stdout)["worktrees"][0]
        self.assertIn("review_digest", item)

    def test_inventory_does_not_query_the_target_of_an_ignored_link(self):
        wt, _ = self.merged_worktree("feat/directory-link", "wt-directory-link")
        shared = self.tmp / "shared"
        shared.mkdir()
        (wt / "shared.pyc").symlink_to(shared)
        scan = os.scandir

        class LinkEntry:
            def __init__(self, entry):
                self.entry = entry

            def __getattr__(self, name):
                method = getattr(self.entry, name)
                if name not in ("stat", "is_file", "is_dir"):
                    return method

                def metadata(*, follow_symlinks=True):
                    if follow_symlinks:
                        raise AssertionError("queried the external link target")
                    return method(follow_symlinks=False)

                return metadata

        class CheckedScan(contextlib.AbstractContextManager):
            def __init__(self, directory):
                self.entries = scan(directory)

            def __iter__(self):
                return (LinkEntry(item) if item.name == "shared.pyc" else item for item in self.entries)

            def __exit__(self, *exc):
                self.entries.close()

        mod = load_module()
        with unittest.mock.patch.object(os, "scandir", CheckedScan):
            names = {rel for rel, *_ in mod.worktree_entries(wt)}
        self.assertIn("shared.pyc", names)

    def test_replacing_a_link_at_isolation_cancels_the_exact_removal(self):
        for change in ("link", "proof", "protection", "origin", "head", "hook", "index", "proven"):
            with self.subTest(change=change):
                self.check_change_at_isolation(change)

    def test_isolated_outputs_recheck_main_components_and_report_new_blockers(self):
        for change in ("parent-review", "parent-proof", "replaced", "missing-proof", "late-review", "late-proof",
                       "scan-review", "scan-proof", "scan-rescue", "rescue-link"):
            with self.subTest(change=change):
                self.check_change_at_isolation(change)

    def check_change_at_isolation(self, change):
        branch = "feat/isolated-" + change
        wt, head = self.merged_worktree(branch, "wt-" + change)
        target = self.tmp / ("shared-" + change)
        target.write_text("protected")
        automatic = change in ("proven", "parent-proof", "replaced", "missing-proof", "late-proof", "scan-proof",
                               "scan-rescue", "rescue-link")
        if not automatic:
            link = wt / ("node_modules/link" if change == "parent-review" else "link.pyc")
            link.parent.mkdir(exist_ok=True)
            link.symlink_to(target)
        if change.startswith("late-"):
            (self.main_repo / "node_modules").mkdir(exist_ok=True)
            (self.main_repo / "node_modules/late").symlink_to("../app.txt")
        proof = self.record_output(wt, """
Path("out.pyc").touch()
Path("node_modules").mkdir(exist_ok=True)
Path("node_modules/out").touch()
""" + ('Path("node_modules/late").symlink_to("out")' if change.startswith("late-") else ""),
            "--root", "out.pyc", "--root", "node_modules")["proof"]
        if automatic:
            if change in ("scan-rescue", "rescue-link"):
                (wt / "node_modules/.env").write_text("fixture")
            apply = ("--merged-pr", f"{branch}={head}", "--output-proof", f"{branch}={proof}",
                     "--destination", self.destination(), "--apply")
        else:
            _, apply = self.inventory_preview(branch, head, "--output-proof", f"{branch}={proof}")
        admin = pathlib.Path(self.git(wt, "rev-parse", "--absolute-git-dir"))
        marker = self.tmp / ("moved-" + change)
        alternate = self.tmp / "alternate.git"
        if change == "origin":
            self.git(self.tmp, "clone", "-q", "--bare", str(self.origin), str(alternate))
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_TREE=str(wt.resolve()), FIXTURE_MARKER=str(marker),
                        FIXTURE_BRANCH=branch, FIXTURE_CHANGE=change, FIXTURE_MAIN=str(self.main_repo),
                        FIXTURE_PROOF=str(admin / f"hive-outputs-{proof}.json"), FIXTURE_ALT=str(alternate),
                        FIXTURE_ORIGIN=str(self.origin), FIXTURE_PREVIOUS=self.git(wt, "rev-parse", "HEAD^"))
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'case "$2:$4" in */.hive-retire-*/wt-late-*:status)\n'
            '  ln -sf "$2/node_modules/late" "$FIXTURE_MAIN/node_modules/late"\n'
            '  test -e "$FIXTURE_MAIN/node_modules/late" && touch "$FIXTURE_MARKER.valid" ;;\n'
            '*/.hive-retire-*/wt-scan-*:status|*/.hive-retire-*/wt-rescue-link:status) touch "$FIXTURE_MARKER.status" ;;\n'
            '*/.hive-retire-*/wt-scan-*:list)\n'
            '  if [ -f "$FIXTURE_MARKER.status" ]; then\n'
            '    if [ "$FIXTURE_CHANGE" = scan-rescue ]; then\n'
            '      printf changed > "$FIXTURE_MAIN/_support/secrets/feat-isolated-scan-rescue-node_modules-.env"\n'
            '    else printf foreign > "$2/out.pyc" && cp "$2/out.pyc" "$FIXTURE_MARKER.written"; fi\n'
            '  fi ;;\n'
            'esac\n'
            'if [ "$FIXTURE_CHANGE" = rescue-link ] && [ "$3" = check-ignore ] && [ -f "$FIXTURE_MARKER.status" ]; then\n'
            '  ln -sf "$(dirname "$FIXTURE_PROOF")/HEAD" "$FIXTURE_MAIN/consumer"\n'
            '  test -e "$FIXTURE_MAIN/consumer" && touch "$FIXTURE_MARKER.valid"\n'
            'fi\n'
            'if [ "$3" = worktree ] && [ "$4" = move ] && [ "$6" = "$FIXTURE_TREE" ]; then\n'
            '  set -e\n'
            '  "$FIXTURE_GIT" "$@"\n'
            '  isolated="$7/$(basename "$6")"\n'
            '  case "$FIXTURE_CHANGE" in\n'
            '    link) ln -sf changed "$isolated/link.pyc" ;;\n'
            '    proof|missing-proof) mv "$FIXTURE_PROOF" "$FIXTURE_PROOF.kept" ;;\n'
            '    parent-*) ln -s "$FIXTURE_MAIN" "$FIXTURE_MAIN/node_modules" ;;\n'
            '    replaced) echo changed > "$isolated/out.pyc" ;;\n'
            '    protection) echo "- Environments: $FIXTURE_BRANCH" > "$FIXTURE_MAIN/AGENTS.md" ;;\n'
            '    origin) "$FIXTURE_GIT" -C "$FIXTURE_MAIN" remote set-url origin "$FIXTURE_ALT" ;;\n'
            '    head) "$FIXTURE_GIT" -C "$FIXTURE_ORIGIN" update-ref "refs/heads/$FIXTURE_BRANCH" "$FIXTURE_PREVIOUS" ;;\n'
            '    hook|proven) ln -s "$FIXTURE_TREE/out.pyc" "$FIXTURE_MAIN/.git/hooks/$FIXTURE_CHANGE" ;;\n'
            '    index) "$FIXTURE_GIT" -C "$isolated" update-index --assume-unchanged app.txt ;;\n'
            '  esac\n'
            '  touch "$FIXTURE_MARKER"\n'
            '  exit 0\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        try:
            code, result = self.cleanup(*apply)
        finally:
            wrapper.unlink()
            if change.startswith("parent-"):
                (self.main_repo / "node_modules").unlink(missing_ok=True)
            if change.startswith("late-"):
                (self.main_repo / "node_modules/late").unlink(missing_ok=True)
            if change == "origin":
                self.git(self.main_repo, "remote", "set-url", "origin", str(self.origin))
        self.assertTrue(marker.exists())
        if change.startswith("late-") or change == "rescue-link":
            self.assertTrue(marker.with_suffix(".valid").exists())
            self.assertEqual(self.resources(result)["worktree"].get("causes"), {"incoming_reference": 1})
            if change == "rescue-link":
                self.assertTrue((self.main_repo / "consumer").is_file())
        if change == "scan-rescue":
            self.assertEqual((self.main_repo / "_support/secrets/feat-isolated-scan-rescue-node_modules-.env").read_text(),
                             "changed")
            self.assertTrue(wt.exists())
            self.assertEqual((wt / "node_modules/.env").read_text(), "fixture")
            self.assertEqual(self.resources(result)["worktree"].get("causes"), {"rescue_unverified": 1})
            self.assertIn("check private backup", "\n".join(load_module().summarize(result)))
        elif change.startswith("scan-"):
            self.assertEqual(marker.with_suffix(".written").read_text(), "foreign")
            self.assertTrue(wt.exists())
            self.assertEqual((wt / "out.pyc").read_text(), "foreign")
        self.assertEqual(code, 1, result)
        if not automatic:
            self.assertTrue(link.is_symlink(), result)
            self.assertEqual(os.readlink(link), "changed" if change == "link" else str(target))
        if change in ("replaced", "missing-proof"):
            expected = "changed_content" if change == "replaced" else "proof_unverified"
            self.assertEqual(self.resources(result)["worktree"]["causes"], {expected: 1})
            self.assertIn("check producer", "\n".join(load_module().summarize(result)))
        self.assertEqual(target.read_text(), "protected")
        self.assertTrue((wt / "out.pyc").exists())
        self.assertEqual(self.git(self.main_repo, "rev-parse", f"refs/heads/{branch}"), head)
        remote = self.env["FIXTURE_PREVIOUS"] if change == "head" else head
        self.assertEqual(self.git(self.origin, "rev-parse", f"refs/heads/{branch}"), remote)
        if change == "origin":
            self.assertEqual(self.git(alternate, "rev-parse", f"refs/heads/{branch}"), head)
        elif change == "link":
            self.assertEqual({row["status"] for row in self.resources(result).values()}, {"present"})

    def test_a_keep_decision_protects_a_later_sweep_and_remote_retry(self):
        branch = "feat/retained"
        wt, head = self.merged_worktree(branch, "wt-retained")
        (wt / "temporary.pyc").touch()
        _, apply = self.inventory_preview(branch, head)
        protect = ("--active-branch", branch)
        code, held = self.cleanup(*apply, *protect)
        self.assertNotEqual(code, 0, held)
        (wt / "temporary.pyc").unlink()
        sweep = self.tmp / "sweep.json"
        sweep.write_text(json.dumps([{"branch": branch, "oid": head}]))
        code, later = self.cleanup("--merged-prs-file", str(sweep), "--destination", self.destination(),
                                   "--apply", *protect)
        self.assertEqual(code, 0, later)
        rows = self.resources(later)
        self.assertEqual({r["reason"] for r in rows.values()}, {"protected_branch"})
        code, retry = self.resume((*apply[:2], *protect), rows["remote_branch"])
        self.assertEqual(code, 1, retry)
        self.assertEqual(self.resources(retry)["remote_branch"]["reason"], "protected_branch")
        self.assertTrue(wt.exists())
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_apply_keeps_a_plugin_link_under_an_ignored_cache(self):
        branch = "feat/plugin"
        wt, head = self.merged_worktree(branch, "wt-plugin")
        (self.main_repo / ".git" / "info" / "exclude").write_text(".symlinks/\n")
        link = wt / "ios" / ".symlinks" / "plugins" / "camera"
        link.parent.mkdir(parents=True)
        link.symlink_to(self.tmp)
        code, result = self.cleanup("--merged-pr", f"{branch}={head}", "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, result)
        self.assertTrue(link.is_symlink(), result)
        for repo in (self.main_repo, self.origin):
            self.assertEqual(self.git(repo, "rev-parse", f"refs/heads/{branch}"), head)

    def test_ignored_material_is_deleted_rescued_or_listed_by_category(self):
        mod = load_module()
        (self.main_repo / ".git" / "info" / "exclude").write_text(
            "*.local\n.dart_tool/\n.gradle/\nstorybook-static/\n.flutter-plugins-dependencies\n"
            "**/GeneratedPluginRegistrant.java\ngradlew\nlocal.properties\n.env.*\n_support/\ndump.sql\n"
            "Pods/\n.symlinks/\nios/Flutter/ephemeral/\nGenerated.xcconfig\nflutter_export_environment.sh\n"
            "build/\nfifo/\n")
        secrets = self.main_repo / "_support" / "secrets"

        with self.subTest("familiar output names alone do not prove ownership"):
            wt, head = self.merged_worktree("feat/flutter", "wt-flutter")
            outputs = (".dart_tool/pkg", ".gradle/cache", "storybook-static/index.html",
                       ".flutter-plugins-dependencies", "android/app/src/main/java/io/GeneratedPluginRegistrant.java",
                       "android/gradlew", "ios/Pods/Manifest.lock", "ios/Flutter/ephemeral/x",
                       "ios/Flutter/Generated.xcconfig", "ios/Flutter/flutter_export_environment.sh")
            for rel in outputs:
                (wt / rel).parent.mkdir(parents=True, exist_ok=True)
                (wt / rel).write_text("generated\n")
            _, item = self.plan_for(mod, "feat/flutter", head)
            self.assertEqual(item["action"], "keep")
            self.assertCountEqual(item["exceptions"], outputs)

        with self.subTest("secrets and config are moved to the main checkout's secret folder"):
            wt, head = self.merged_worktree("feat/secrets", "wt-secrets")
            files = {".env": "PORT=9999\n", "apps/api/.env.local": "KEY=a\n", "deploy/build/.env": "B=1\n",
                     "node_modules/pkg/.env": "PORT=1\n",
                     "_support/secrets/build/token.env": "T=1\n",
                     "_support/secrets/browser-state-ana-local.json": "{}\n", "android/local.properties": "sdk=x\n"}
            for rel, text in files.items():
                (wt / rel).parent.mkdir(parents=True, exist_ok=True)
                (wt / rel).write_text(text)
            plan, item = self.plan_for(mod, "feat/secrets", head)
            self.assertEqual(item["action"], "remove_worktree")
            self.assertEqual(sorted(item["rescue"]), sorted(files))
            applied = mod.apply_cleanup(str(self.main_repo), plan)
            self.assertTrue(applied["ok"], applied)
            self.assertFalse(wt.exists())
            expected = {"feat-secrets-.env": "PORT=9999\n", "feat-secrets-apps-api-.env.local": "KEY=a\n",
                        "feat-secrets-node_modules-pkg-.env": "PORT=1\n",
                        "feat-secrets-deploy-build-.env": "B=1\n", "feat-secrets-build-token.env": "T=1\n",
                        "feat-secrets-browser-state-ana-local.json": "{}\n",
                        "feat-secrets-android-local.properties": "sdk=x\n"}
            self.assertEqual({p.name: p.read_text() for p in secrets.iterdir()}, expected)
            self.assertEqual({oct(p.stat().st_mode & 0o777) for p in secrets.iterdir()}, {"0o600"})
            self.assertEqual(oct(secrets.stat().st_mode & 0o777), "0o700")
            self.assertEqual((self.main_repo / ".env").read_text(), "PORT=3000\n")
            self.assertEqual(self.git(self.main_repo, "status", "--porcelain"), "")

        with self.subTest("a rescue never overwrites a different file"):
            wt, head = self.merged_worktree("feat/clash", "wt-clash")
            (secrets / "feat-clash-.env").write_text("OTHER=1\n")
            (wt / ".env").write_text("MINE=1\n")
            plan, item = self.plan_for(mod, "feat/clash", head)
            applied = mod.apply_cleanup(str(self.main_repo), plan)
            self.assertTrue(wt.exists())
            self.assertEqual(((wt / ".env").read_text(), (secrets / "feat-clash-.env").read_text()),
                             ("MINE=1\n", "OTHER=1\n"))
            self.assertIn("rescue_target_exists", json.dumps(applied))

        with self.subTest("any other unique entry keeps the worktree and every one is listed"):
            wt, head = self.merged_worktree("feat/notes", "wt-notes")
            (wt / "a.local").write_text("1\n")
            (wt / "db").mkdir()
            (wt / "db" / "dump.sql").write_text("2\n")
            (wt / ".env").write_text("SECRET=1\n")
            _, item = self.plan_for(mod, "feat/notes", head)
            self.assertEqual(item["action"], "keep")
            self.assertCountEqual(item["exceptions"], ["a.local", "db/dump.sql"])
            self.assertTrue((wt / ".env").exists())

        with self.subTest("a secret name that is not a regular file keeps the worktree"):
            wt, head = self.merged_worktree("feat/fifo", "wt-fifo")
            (wt / "fifo").mkdir()
            os.mkfifo(wt / "fifo" / ".env")
            _, item = self.plan_for(mod, "feat/fifo", head)
            self.assertEqual(item["action"], "keep")
            self.assertIn("fifo/.env", item["exceptions"])

        with self.subTest("a destination a negated pattern unignores is ignored before the copy"):
            (self.main_repo / ".git" / "info" / "exclude").write_text(
                "_support/secrets/*\n!_support/secrets/*.env\n")
            wt, head = self.merged_worktree("feat/negated", "wt-negated")
            (wt / ".env").write_text("NEG=1\n")
            plan, _ = self.plan_for(mod, "feat/negated", head)
            self.assertTrue(mod.apply_cleanup(str(self.main_repo), plan)["ok"])
            self.assertEqual((secrets / "feat-negated-.env").read_text(), "NEG=1\n")
            self.assertNotIn("_support", self.git(self.main_repo, "status", "--porcelain", "--untracked-files=all"))

        with self.subTest("links keep the worktree and package samples need rescue"):
            (self.main_repo / ".git" / "info" / "exclude").write_text("node_modules\nbuild/\napi/\n")
            wt, head = self.merged_worktree("feat/links", "wt-links")
            (wt / "node_modules").symlink_to(self.tmp)
            (wt / "api").mkdir()
            (wt / "api" / ".env").write_text("API=1\n")
            (self.main_repo / ".env").unlink()
            (self.main_repo / ".env").symlink_to(wt / "api" / ".env")
            _, item = self.plan_for(mod, "feat/links", head)
            self.assertEqual(item["action"], "keep")
            self.assertIn(".env (main checkout link into the worktree)", item["reason"])
            self.assertIn("node_modules", item["exceptions"])
            (self.main_repo / "api").mkdir()
            (self.main_repo / "api" / ".env").write_text("API=1\n")
            _, item = self.plan_for(mod, "feat/links", head)
            self.assertIn(".env (main checkout link into the worktree)", item["reason"], "also with nothing to rescue")
            shutil.rmtree(self.main_repo / "api")
            (self.main_repo / ".env").unlink()
            (self.main_repo / ".env").write_text("PORT=3000\n")
            (wt / "api" / ".env").unlink()
            (wt / "node_modules").unlink()
            (wt / "node_modules" / "pkg").mkdir(parents=True)
            (wt / "node_modules" / "pkg" / ".env.example").write_text("SAMPLE=1\n")
            (wt / "build").mkdir()
            (wt / "build" / ".env").write_text("BUILD=1\n")
            (self.main_repo / "build").symlink_to(self.tmp)
            _, item = self.plan_for(mod, "feat/links", head)
            self.assertEqual(item["action"], "keep")
            self.assertIn("build/.env", item["exceptions"])
            (self.main_repo / "build").unlink()
            _, item = self.plan_for(mod, "feat/links", head)
            self.assertEqual(item["action"], "remove_worktree")
            expected_rescue = ["build/.env", "node_modules/pkg/.env.example"]
            self.assertCountEqual(item["rescue"], expected_rescue)
            self.assertIsNone(mod.main_secret_link_into(None, str(wt)))
            self.assertCountEqual(mod.inspect_worktree_cleanliness(None, str(wt))[2], expected_rescue)

        with self.subTest("the secret folder is ignored before the first rescue"):
            (self.main_repo / ".git" / "info" / "exclude").write_text("")
            (self.main_repo / ".gitignore").write_text(".env\n")
            wt, head = self.merged_worktree("feat/fresh", "wt-fresh")
            (wt / ".env").write_text("FRESH=1\n")
            plan, _ = self.plan_for(mod, "feat/fresh", head)
            self.assertTrue(mod.apply_cleanup(str(self.main_repo), plan)["ok"])
            self.assertEqual((secrets / "feat-fresh-.env").read_text(), "FRESH=1\n")
            self.assertNotIn("_support", self.git(self.main_repo, "status", "--porcelain", "--untracked-files=all"))

    def test_worktree_kept_when_ignored_file_differs_or_lsof_fails_or_process_active(self):
        mod = load_module()
        wt = self.tmp / "wt-diff-env"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", "feat/diff-env", str(wt), "development")
        (self.main_repo / ".git" / "info" / "exclude").write_text("notes.local\n")
        (wt / "notes.local").write_text("only copy\n")

        plan_diff = mod.plan_cleanup(
            str(self.main_repo),
            base="development",
            merged_prs={"feat/diff-env": self.git(wt, "rev-parse", "HEAD")},
            lsof_runner=lambda: (0, ""),
        )
        wt_item = next(item for item in plan_diff["worktrees"] if item["branch"] == "feat/diff-env")
        self.assertEqual(wt_item["action"], "keep")
        self.assertIn("notes.local", wt_item["exceptions"])

        # No unique ignored material, but lsof fails (cannot be checked) -> must keep
        (wt / "notes.local").unlink()
        plan_lsof_err = mod.plan_cleanup(
            str(self.main_repo),
            base="development",
            merged_prs={"feat/diff-env": self.git(wt, "rev-parse", "HEAD")},
            lsof_runner=lambda: (1, ""),
        )
        wt_item2 = next(item for item in plan_lsof_err["worktrees"] if item["branch"] == "feat/diff-env")
        self.assertEqual(wt_item2["action"], "keep")
        self.assertIn("process check", wt_item2["reason"])

    def test_docker_vm_handle_is_ignored_unless_a_container_mounts_the_worktree(self):
        mod = load_module()
        wt = self.tmp / "wt-docker"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", "feat/docker", str(wt), "development")
        head = self.git(wt, "rev-parse", "HEAD")
        disk = os.path.expanduser("~/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw")
        docker_vm = f"p500\0ccom.apple.Virtua\0\nftxt\0n{disk}\0\nf12\0n{wt}/docker/initdb\0\n"
        other = f"p600\0cpython3\0\nfcwd\0n{wt}\0\n"
        log = os.path.expanduser("~/Library/Containers/com.docker.docker/Data/log/vm/console.log")
        docker_tool = f"p700\0cdocker-agent\0\nfcwd\0n{wt}\0\nf3\0n{log}\0\n"
        cases = {
            "stale VM handle": ((0, docker_vm, (0, [])), "remove_worktree", None),
            "VM and container mount": ((0, docker_vm, (0, [("kin-postgres", f"{wt}/docker/initdb")])), "keep",
                                       "kin-postgres"),
            "stopped container mount": ((0, "", (0, [("kin-postgres", f"{wt}/docker/initdb")])), "keep",
                                        "kin-postgres"),
            "container list unavailable": ((0, docker_vm, (1, [])), "keep", "com.apple.Virtua (500)"),
            "container mounts a parent folder": ((0, docker_vm, (0, [("dev", str(self.tmp))])), "keep",
                                                 "com.apple.Virtua (500)"),
            "container mounts a sibling folder": ((0, docker_vm, (0, [("dev", f"{wt}-other")])), "remove_worktree",
                                                  None),
            "another process": ((0, docker_vm + other, (0, [])), "keep", "python3 (600)"),
            "a Docker tool that is not the VM": ((0, docker_tool, (0, [])), "keep", "docker-agent (700)"),
        }
        for name, (state, action, reason) in cases.items():
            with self.subTest(name):
                plan = mod.plan_cleanup(str(self.main_repo), base="development", merged_prs={"feat/docker": head},
                                        lsof_runner=lambda state=state: state)
                item = next(item for item in plan["worktrees"] if item["branch"] == "feat/docker")
                self.assertEqual(item["action"], action, item)
                if reason:
                    self.assertIn(reason, item["reason"])
                    self.assertEqual(mod.safe_blocker(item["reason"]), "worktree_in_use")
        busy, reason = mod.worktree_has_active_path(str(wt), 0, "", (1, None))
        self.assertEqual((busy, mod.safe_blocker(reason)), (True, "worktree_unverified"), "mounts that docker does not say")

    def test_container_mounts_read_docker_desktop_and_bind_volumes(self):
        mod = load_module()
        bin_dir = self.tmp / "bin"
        bin_dir.mkdir()
        fake = bin_dir / "docker"
        fake.write_text(f"""#!{sys.executable}
import json, os, sys
args, mode = sys.argv[1:], os.environ.get("FAKE_DOCKER")
desktop = args[:2] == ["--context", "desktop-linux"]
args = args[2:] if desktop else args
if mode == "fail" or (desktop and mode == "no-desktop"):
    sys.exit(1)
if args[0] == "inspect" and mode == ("garbage" if desktop else "unread"):
    print("not json"); sys.exit(0)
if mode == "gone" and not desktop and args[0] == "ps" and not os.path.exists(sys.argv[0] + ".listed"):
    open(sys.argv[0] + ".listed", "w").close()
    print("c2 gone"); sys.exit(0)
if args == ["ps", "-aq"]:
    print("c1" if desktop else "c2")
elif args == ["inspect", "c1"]:
    print(json.dumps([{{"Name": "/db", "Mounts": [
        {{"Type": "bind", "Source": "/w/a\\tb/initdb"}},
        {{"Type": "volume", "Name": "pgdata", "Source": "/var/lib/docker/volumes/pgdata/_data"}}]}}]))
elif args == ["inspect", "c2"]:
    print(json.dumps([{{"Name": "/engine", "Mounts": [{{"Type": "bind", "Source": "/w/engine"}}]}}]))
elif args == ["volume", "inspect", "pgdata"]:
    print(json.dumps([{{"Name": "pgdata", "Options": {{"type": "none", "o": "bind", "device": "/w/data"}}}}]))
else:
    sys.exit(1)
""")
        fake.chmod(0o755)
        engine = ("engine", "/w/engine")
        cases = {
            "": (0, sorted([("db", "/w/a\tb/initdb"), ("db", "/w/data"), engine])),
            "no-desktop": (1, [engine]),
            "garbage": (1, None),
            "unread": (1, None),
            "gone": (0, sorted([("db", "/w/a\tb/initdb"), ("db", "/w/data"), engine])),
            "fail": (1, []),
        }
        for mode, expected in cases.items():
            with self.subTest(mode or "ok"), unittest.mock.patch.dict(
                    os.environ, {"PATH": str(bin_dir), "FAKE_DOCKER": mode}):
                self.assertEqual(mod.default_container_mounts(), expected)
        with unittest.mock.patch.dict(os.environ, {"PATH": str(self.tmp / "empty")}):
            self.assertEqual(mod.default_container_mounts(), (1, []))

    def test_Protected_or_moved_remote_branch_is_kept(self):
        mod = load_module()
        wt = self.tmp / "wt-moved"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", "feat/moved", str(wt), "development")
        (wt / "a.txt").write_text("1\n")
        self.git(wt, "add", "a.txt")
        self.git(wt, "commit", "-q", "-m", "c1")
        merged_sha = self.git(wt, "rev-parse", "HEAD")
        # Push a newer commit after the squash-merged PR headRefOid
        (wt / "a.txt").write_text("2\n")
        self.git(wt, "add", "a.txt")
        self.git(wt, "commit", "-q", "-m", "c2")
        self.git(wt, "push", "-q", "origin", "feat/moved")

        plan = mod.plan_cleanup(
            str(self.main_repo),
            base="development",
            merged_prs={"feat/moved": merged_sha},
            lsof_runner=lambda: (0, ""),
        )
        br_item = next(item for item in plan["branches"] if item["branch"] == "feat/moved")
        self.assertEqual(br_item["action"], "keep")
        self.assertIn("headRefOid", br_item["reason"])

    def fast_forwarded_worktree(self, branch, move=("merge", "-q", "--ff-only")):
        """A merged branch whose worktree moved on to its own merge, as a refresh from the worktree leaves it.
        Its reflog keeps a commit subject that is not UTF-8."""
        wt = self.tmp / branch.replace("/", "-")
        self.git(self.main_repo, "worktree", "add", "-qb", branch, str(wt), "development")
        self.git(wt, "commit", "--allow-empty", "-qm", f"work of {branch} " + os.fsdecode(b"\xe9"))
        pr_head = self.git(wt, "rev-parse", "HEAD")
        self.git(wt, "push", "-q", "origin", branch)
        self.git(self.main_repo, "merge", "-q", "--no-ff", "--no-edit", branch)
        self.git(self.main_repo, "push", "-q", "origin", "development")
        self.git(wt, *move, "origin/development")
        return wt, pr_head

    def set_fetched_base_before(self, command, oid):
        """Another session leaves the fetched base at oid right before the helper runs that Git command."""
        wrapper = self.fixture_bin / "git"
        wrapper.write_text(
            '#!/bin/sh\n'
            'if [ "$3 $4" = "$FIXTURE_COMMAND" ]; then\n'
            '  "$FIXTURE_GIT" -C "$2" update-ref refs/remotes/origin/development "$FIXTURE_BASE" || exit\n'
            'fi\n'
            'exec "$FIXTURE_GIT" "$@"\n'
        )
        wrapper.chmod(0o755)
        self.env.update(FIXTURE_GIT=GIT, FIXTURE_COMMAND=command, FIXTURE_BASE=oid)

    def test_a_merged_branch_fast_forwarded_into_the_base_is_removed_once_nothing_else_holds_it(self):
        sign_commits(self, lambda *args: self.git(self.main_repo, *args))
        wt, pr_head = self.fast_forwarded_worktree("fix/refreshed")
        scope = ("--merged-pr", f"fix/refreshed={pr_head}")
        (wt / "app.txt").write_text("unsaved\n")
        _, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual({row["reason"] for row in self.resources(output).values()}, {"uncommitted_changes"})
        _, output = self.cleanup(*scope, "--verify")
        self.assertEqual(self.resources(output)["worktree"]["reason"], "uncommitted_changes")
        self.assertEqual(self.resources(output)["local_branch"]["reason"], "remaining")
        self.git(wt, "restore", "app.txt")
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, output)
        self.assertEqual({(row["status"], row["authorized_oid"]) for row in self.resources(output).values()},
                         {("absent", pr_head)})
        self.assertFalse(wt.exists())

    def test_a_local_head_past_the_merged_pr_is_kept_unless_the_same_branch_moved_into_the_base(self):
        heads = {}
        ahead, heads["fix/unmerged-work"] = self.fast_forwarded_worktree("fix/unmerged-work")
        unmerged = self.git(ahead, "commit-tree", "-p", "HEAD", "-m", "not merged", "HEAD^{tree}")
        self.git(ahead, "merge", "-q", "--ff-only", unmerged)
        reused, heads["fix/reused-name"] = self.fast_forwarded_worktree("fix/reused-name")
        self.git(self.main_repo, "worktree", "remove", str(reused))
        self.git(self.main_repo, "branch", "-qD", "fix/reused-name")
        self.git(self.main_repo, "branch", "fix/reused-name", "development")
        _, heads["fix/recreated"] = self.fast_forwarded_worktree(
            "fix/recreated", ("switch", "-q", "--no-track", "-C", "fix/recreated"))
        dropped, heads["fix/dropped-commit"] = self.fast_forwarded_worktree("fix/dropped-commit")
        self.git(dropped, "commit", "--allow-empty", "-qm", "dropped")
        self.git(dropped, "reset", "-q", "--hard", "origin/development")
        _, heads["fix/expired-reflog"] = self.fast_forwarded_worktree("fix/expired-reflog")
        self.git(self.main_repo, "reflog", "expire", "--expire=all", "refs/heads/fix/expired-reflog")
        committed, heads["fix/committed-later"] = self.fast_forwarded_worktree("fix/committed-later")
        self.git(committed, "commit", "--allow-empty", "-qm", "note: Fast-forward")
        self.git(self.main_repo, "merge", "-q", "--ff-only", "fix/committed-later")
        self.git(self.main_repo, "switch", "-qc", "fix/squashed")
        (self.main_repo / "squashed.txt").write_text("done\n")
        self.git(self.main_repo, "add", "squashed.txt")
        self.git(self.main_repo, "commit", "-qm", "squashed work")
        heads["fix/squashed"] = self.git(self.main_repo, "rev-parse", "HEAD")
        self.git(self.main_repo, "switch", "-q", "development")
        self.git(self.main_repo, "merge", "-q", "--squash", "fix/squashed")
        self.git(self.main_repo, "commit", "-qm", "squash merge")
        self.git(self.main_repo, "push", "-q", "origin", "development")
        self.git(self.main_repo, "branch", "-f", "fix/squashed", "development")
        tips = {branch: self.git(self.main_repo, "rev-parse", branch) for branch in heads}
        scope = [arg for branch, oid in heads.items() for arg in ("--merged-pr", f"{branch}={oid}")]
        _, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        rows = {(row["branch"], row["kind"]): row for row in output["hygiene"]["resources"]}
        for branch, tip in tips.items():
            with self.subTest(branch):
                self.assertEqual(self.git(self.main_repo, "rev-parse", branch), tip)
                self.assertEqual(rows[branch, "local_branch"]["reason"], "head_changed")

    def test_a_fast_forwarded_branch_is_kept_when_the_fetched_base_rewinds_during_the_run(self):
        for command, reason in (("worktree remove", "integration_unverified"),
                                ("update-ref --no-deref", "local_delete_refused")):
            with self.subTest(command):
                branch = "fix/" + command.split()[0]
                wt, pr_head = self.fast_forwarded_worktree(branch)
                tip = self.git(wt, "rev-parse", "HEAD")
                self.git(self.origin, "update-ref", "-d", f"refs/heads/{branch}")
                self.set_fetched_base_before(command, pr_head)
                code, output = self.cleanup(
                    "--merged-pr", f"{branch}={pr_head}", "--destination", self.destination(), "--apply")
                self.assertNotEqual(code, 0, output)
                self.assertEqual(self.git(self.main_repo, "rev-parse", f"refs/heads/{branch}"), tip)
                self.assertIn((branch, reason), [(row["branch"], row["reason"]) for row in output["branches"]])

    def test_fast_forwarded_branches_are_removed_while_another_session_fetches_a_newer_base(self):
        heads = {}
        wt, heads["fix/without-worktree"] = self.fast_forwarded_worktree("fix/without-worktree")
        _, heads["fix/pulled"] = self.fast_forwarded_worktree("fix/pulled", ("pull", "-q", "--ff-only", "."))
        self.git(self.main_repo, "worktree", "remove", str(wt))
        self.git(self.main_repo, "fetch", "-q", ".", "origin/development:fix/without-worktree")
        newer = self.git(self.main_repo, "commit-tree", "-p", "development", "-m", "newer", "development^{tree}")
        self.set_fetched_base_before("worktree remove", newer)
        scope = [arg for branch, oid in heads.items() for arg in ("--merged-pr", f"{branch}={oid}")]
        code, output = self.cleanup(*scope, "--destination", self.destination(), "--apply")
        self.assertEqual(code, 0, output)
        self.assertEqual({row["status"] for row in output["hygiene"]["resources"]}, {"absent", "not_applicable"})

    def test_a_fast_forwarded_branch_is_kept_when_the_run_cannot_fetch_the_base(self):
        wt, pr_head = self.fast_forwarded_worktree("fix/refreshed")
        self.git(self.origin, "update-ref", "-d", "refs/heads/development")
        _, output = self.cleanup(
            "--merged-pr", f"fix/refreshed={pr_head}", "--destination", self.destination(), "--apply")
        self.assertEqual(self.resources(output)["local_branch"]["reason"], "head_changed")
        self.assertTrue(wt.exists())

    def test_fresh_and_environment_branches_at_base_are_never_scheduled(self):
        mod = load_module()
        wt = self.tmp / "wt-fresh"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", "feat/fresh", str(wt), "development")
        self.git(self.main_repo, "branch", "qa", "development")
        plan = mod.plan_cleanup(
            str(self.main_repo),
            base="development",
            env_branches=["qa"],
            candidates=["qa"],
            lsof_runner=lambda: (0, ""),
        )
        wt_item = next(item for item in plan["worktrees"] if item["branch"] == "feat/fresh")
        self.assertEqual(wt_item["action"], "keep")
        self.assertFalse(any(b["action"] == "delete_branch" for b in plan["branches"]), plan["branches"])

    def test_failed_worktree_removal_keeps_its_local_and_remote_branch(self):
        mod = load_module()
        wt = self.tmp / "wt-locked"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", "feat/locked", str(wt), "development")
        (wt / "l.txt").write_text("1\n")
        self.git(wt, "add", "l.txt")
        self.git(wt, "commit", "-q", "-m", "locked")
        head_sha = self.git(wt, "rev-parse", "HEAD")
        self.git(wt, "push", "-q", "origin", "feat/locked")
        plan = mod.plan_cleanup(
            str(self.main_repo),
            base="development",
            merged_prs={"feat/locked": head_sha},
            lsof_runner=lambda: (0, ""),
        )
        self.git(self.main_repo, "worktree", "lock", str(wt))
        applied = mod.apply_cleanup(str(self.main_repo), plan)
        self.assertFalse(applied["ok"])
        self.assertNotIn("feat/locked", applied["deleted_branches"])
        remote = self.git(self.main_repo, "ls-remote", "--heads", "origin", "feat/locked")
        self.assertTrue(remote, "remote branch must survive a failed worktree removal")


class StrayClonesTests(unittest.TestCase):
    """Full clones under worktree folders are reported, never removed."""

    tearDown = CleanupBranchesTests.tearDown
    git = CleanupBranchesTests.git

    def setUp(self):
        CleanupBranchesTests.setUp(self)
        self.inside = self.main_repo / ".worktrees" / "x"
        self.git(self.tmp, "clone", "-q", str(self.origin), str(self.inside))
        self.outside = self.tmp / ".worktrees" / "y"
        self.git(self.tmp, "clone", "-q", "file://" + str(self.origin), str(self.outside))
        self.git(self.outside, "switch", "-q", "-c", "fix/local-only")
        (self.outside / "local.txt").write_text("local\n")
        self.git(self.outside, "add", "local.txt")
        self.git(self.outside, "commit", "-q", "-m", "local only")
        foreign_origin = self.tmp / "foreign.git"
        self.git(self.tmp, "init", "--bare", "-b", "development", str(foreign_origin))
        self.foreign = self.tmp / ".worktrees" / "z"
        self.git(self.tmp, "clone", "-q", str(foreign_origin), str(self.foreign))

    def plan(self, *args):
        mod = load_module()
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = mod.main(["--repo", str(self.main_repo), "--base", "development", "--json", *args])
        return code, json.loads(out.getvalue())

    def test_clones_of_the_same_origin_are_listed_and_kept(self):
        for args in ((), ("--apply",)):
            code, plan = self.plan(*args)
            self.assertEqual(code, 0, plan)
            clones = {pathlib.Path(c["path"]).resolve(): c for c in plan["stray_clones"]}
            self.assertEqual(set(clones), {self.inside.resolve(), self.outside.resolve()}, plan["stray_clones"])
            inside, outside = clones[self.inside.resolve()], clones[self.outside.resolve()]
            self.assertEqual((inside["branch"], inside["dirty"], inside["unpushed"]), ("development", False, 0))
            self.assertEqual((outside["branch"], outside["dirty"], outside["unpushed"]), ("fix/local-only", False, 1))
            for path in (self.inside, self.outside, self.foreign):
                self.assertTrue(path.exists(), path)

    def test_ssh_and_https_forms_of_one_remote_match(self):
        mod = load_module()
        forms = [
            "git@github.com:org/repo.git",
            "https://github.com/org/repo",
            "ssh://git@github.com/org/repo.git",
            "https://user@GitHub.com/org/repo.git/",
        ]
        self.assertEqual(len({mod.normalize_remote(f) for f in forms}), 1)
        self.assertNotEqual(mod.normalize_remote("https://github.com/org/other"), mod.normalize_remote(forms[0]))

    def test_unreadable_worktree_folder_is_reported_without_aborting_apply(self):
        blocked = self.tmp / ".worktrees"
        blocked.chmod(0)
        try:
            code, plan = self.plan("--apply")
        finally:
            blocked.chmod(0o755)
        self.assertEqual(code, 0, plan)
        errors = [c for c in plan["stray_clones"] if "error" in c]
        self.assertEqual([pathlib.Path(c["path"]).resolve() for c in errors], [blocked.resolve()])
        self.assertIn("applied", plan)

    def test_untracked_file_marks_a_clone_dirty(self):
        (self.inside / "notes.md").write_text("draft\n")
        _, plan = self.plan()
        inside = next(c for c in plan["stray_clones"] if pathlib.Path(c["path"]).resolve() == self.inside.resolve())
        self.assertTrue(inside["dirty"])


class BaseFastForwardTests(unittest.TestCase):
    """The close brings the main checkout's base up to origin when that is safe."""

    tearDown = CleanupBranchesTests.tearDown
    git = CleanupBranchesTests.git
    destination = CleanupBranchesTests.destination

    def setUp(self):
        CleanupBranchesTests.setUp(self)
        self.other = self.tmp / "other"
        self.git(self.tmp, "clone", "-q", str(self.origin), str(self.other))

    def push_upstream(self, path, text):
        target = self.other / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)
        self.git(self.other, "add", "-f", path)
        self.git(self.other, "commit", "-q", "-m", f"upstream {path}")
        self.git(self.other, "push", "-q", "origin", "HEAD:refs/heads/development")
        return self.git(self.other, "rev-parse", "HEAD")

    def run_main(self, *args):
        mod = load_module()
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = mod.main(["--repo", str(self.main_repo), "--base", "development", "--json", *args])
        return code, json.loads(out.getvalue())

    def head(self):
        return self.git(self.main_repo, "rev-parse", "HEAD")

    def test_base_behind_and_clean_is_fast_forwarded(self):
        before = self.head()
        self.push_upstream("one.txt", "1\n")
        tip = self.push_upstream("two.txt", "2\n")
        code, plan = self.run_main("--apply")
        self.assertEqual(code, 0, plan)
        self.assertEqual(plan["base_update"]["action"], "fast_forward", plan["base_update"])
        self.assertEqual(plan["base_update"]["commits"], 2)
        self.assertEqual(plan["base_update"]["from"], before)
        self.assertEqual(plan["base_update"]["to"], tip)
        self.assertEqual(self.head(), tip)

    def test_base_already_current(self):
        code, plan = self.run_main("--apply")
        self.assertEqual(code, 0, plan)
        self.assertEqual(plan["base_update"]["action"], "current", plan["base_update"])

    def test_incoming_change_to_a_modified_file_keeps_the_base(self):
        before = self.head()
        self.push_upstream("app.txt", "upstream\n")
        (self.main_repo / "app.txt").write_text("local\n")
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "keep", plan["base_update"])
        self.assertIn("app.txt", plan["base_update"]["paths"])
        self.assertEqual(self.head(), before)
        self.assertEqual((self.main_repo / "app.txt").read_text(), "local\n")

    def test_incoming_file_matching_an_untracked_file_keeps_the_base(self):
        before = self.head()
        self.push_upstream("notes.txt", "upstream\n")
        (self.main_repo / "notes.txt").write_text("mine\n")
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "keep", plan["base_update"])
        self.assertIn("notes.txt", plan["base_update"]["paths"])
        self.assertEqual(self.head(), before)
        self.assertEqual((self.main_repo / "notes.txt").read_text(), "mine\n")

    def test_incoming_file_that_is_ignored_locally_keeps_the_base(self):
        before = self.head()
        self.push_upstream(".env", "PORT=1\n")
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "keep", plan["base_update"])
        self.assertIn(".env", plan["base_update"]["paths"])
        self.assertEqual(self.head(), before)
        self.assertEqual((self.main_repo / ".env").read_text(), "PORT=3000\n")

    def test_incoming_file_inside_an_ignored_local_folder_keeps_the_base(self):
        before = self.head()
        self.push_upstream("node_modules/pkg.js", "upstream\n")
        (self.main_repo / "node_modules").mkdir()
        (self.main_repo / "node_modules" / "pkg.js").write_text("local\n")
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "keep", plan["base_update"])
        self.assertIn("node_modules/pkg.js", plan["base_update"]["paths"])
        self.assertEqual(self.head(), before)
        self.assertEqual((self.main_repo / "node_modules" / "pkg.js").read_text(), "local\n")

    def test_unrelated_local_change_survives_the_fast_forward(self):
        tip = self.push_upstream("one.txt", "1\n")
        (self.main_repo / "app.txt").write_text("local\n")
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "fast_forward", plan["base_update"])
        self.assertEqual(self.head(), tip)
        self.assertEqual((self.main_repo / "app.txt").read_text(), "local\n")

    def test_local_base_with_own_commits_is_kept(self):
        self.push_upstream("one.txt", "1\n")
        (self.main_repo / "mine.txt").write_text("x\n")
        self.git(self.main_repo, "add", "mine.txt")
        self.git(self.main_repo, "commit", "-q", "-m", "local only")
        before = self.head()
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "keep", plan["base_update"])
        self.assertIn("not on origin", plan["base_update"]["reason"])
        self.assertEqual(self.head(), before)

    def test_main_checkout_on_another_branch_is_kept(self):
        self.push_upstream("one.txt", "1\n")
        self.git(self.main_repo, "switch", "-q", "-c", "feat/elsewhere")
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "keep", plan["base_update"])
        self.assertIn("feat/elsewhere", plan["base_update"]["reason"])
        self.assertEqual(self.git(self.main_repo, "branch", "--show-current"), "feat/elsewhere")

    def test_repo_given_as_linked_worktree_moves_the_main_checkout(self):
        wt = self.tmp / "wt-linked"
        self.git(self.main_repo, "worktree", "add", "-q", "-b", "feat/linked", str(wt), "development")
        wt_head = self.git(wt, "rev-parse", "HEAD")
        tip = self.push_upstream("one.txt", "1\n")
        mod = load_module()
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            mod.main(["--repo", str(wt), "--base", "development", "--json", "--apply"])
        plan = json.loads(out.getvalue())
        self.assertEqual(plan["base_update"]["action"], "fast_forward", plan["base_update"])
        self.assertEqual(self.head(), tip)
        self.assertEqual(self.git(wt, "rev-parse", "HEAD"), wt_head)

    def test_branch_merged_only_upstream_is_deleted_after_the_fast_forward(self):
        self.git(self.other, "switch", "-q", "-c", "feat/up")
        (self.other / "up.txt").write_text("u\n")
        self.git(self.other, "add", "up.txt")
        self.git(self.other, "commit", "-q", "-m", "up")
        topic = self.git(self.other, "rev-parse", "HEAD")
        self.git(self.other, "switch", "-q", "development")
        self.git(self.other, "merge", "-q", "--no-ff", "--no-edit", "feat/up")
        self.git(self.other, "push", "-q", "origin", "development")
        self.git(self.main_repo, "fetch", "-q", "origin", "development")
        self.git(self.main_repo, "branch", "feat/up", topic)
        code, plan = self.run_main("--apply", "--candidate", "feat/up")
        self.assertEqual(plan["base_update"]["action"], "fast_forward", plan["base_update"])
        self.assertIn("feat/up", plan["applied"]["deleted_branches"], plan)

    def test_base_missing_on_origin_is_kept_without_an_error(self):
        mod = load_module()
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = mod.main(["--repo", str(self.main_repo), "--base", "trunk", "--json", "--apply"])
        plan = json.loads(out.getvalue())
        self.assertEqual(code, 0, plan)
        self.assertEqual(plan["base_update"]["action"], "keep", plan["base_update"])
        self.assertIn("no origin/trunk", plan["base_update"]["reason"])
        self.assertTrue(plan["applied"]["ok"], plan["applied"])

    def test_tag_named_like_the_remote_base_does_not_redirect_the_fast_forward(self):
        self.git(self.other, "switch", "-q", "-c", "side")
        (self.other / "side.txt").write_text("side\n")
        self.git(self.other, "add", "side.txt")
        self.git(self.other, "commit", "-q", "-m", "side")
        side = self.git(self.other, "rev-parse", "HEAD")
        self.git(self.other, "switch", "-q", "development")
        self.git(self.main_repo, "fetch", "-q", str(self.other), "side")
        self.git(self.main_repo, "tag", "origin/development", side)
        tip = self.push_upstream("one.txt", "1\n")
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "fast_forward", plan["base_update"])
        self.assertEqual(self.head(), tip)
        self.assertFalse((self.main_repo / "side.txt").exists())

    def test_environment_branches_are_read_before_the_fast_forward(self):
        agents = self.main_repo / "AGENTS.md"
        agents.write_text("## Hive\n\n- Base branch: development\n- Environments: development \u2192 qa\n")
        self.git(self.main_repo, "add", "AGENTS.md")
        self.git(self.main_repo, "commit", "-q", "-m", "hive settings")
        self.git(self.main_repo, "push", "-q", "origin", "development")
        self.git(self.main_repo, "branch", "qa", "development")
        self.git(self.main_repo, "push", "-q", "origin", "qa")
        qa = self.git(self.main_repo, "rev-parse", "qa")
        self.git(self.other, "pull", "-q", "--ff-only", "origin", "development")
        (self.other / "AGENTS.md").write_text("## Hive\n\n- Base branch: development\n")
        self.git(self.other, "commit", "-q", "-am", "drop environments")
        self.git(self.other, "push", "-q", "origin", "development")
        code, plan = self.run_main("--apply", "--merged-pr", f"qa={qa}", "--destination", self.destination())
        self.assertEqual(plan["base_update"]["action"], "fast_forward", plan["base_update"])
        self.assertNotIn("qa", plan["applied"]["deleted_branches"], plan)
        self.assertTrue(self.git(self.main_repo, "ls-remote", "--heads", "origin", "qa"))

    def test_base_missing_on_origin_with_a_branch_ending_in_its_name_is_kept(self):
        self.git(self.main_repo, "push", "-q", "origin", "development:refs/heads/release/trunk")
        mod = load_module()
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = mod.main(["--repo", str(self.main_repo), "--base", "trunk", "--json", "--apply"])
        plan = json.loads(out.getvalue())
        self.assertEqual(code, 0, plan)
        self.assertIn("no origin/trunk", plan["base_update"]["reason"])

    def test_remote_tag_named_like_the_base_does_not_hide_the_branch(self):
        self.git(self.other, "tag", "development")
        self.git(self.other, "push", "-q", "origin", "refs/tags/development")
        tip = self.push_upstream("one.txt", "1\n")
        code, plan = self.run_main("--apply")
        self.assertEqual(plan["base_update"]["action"], "fast_forward", plan["base_update"])
        self.assertEqual(self.head(), tip)

    def test_dry_run_neither_fetches_nor_moves(self):
        before = self.head()
        self.push_upstream("one.txt", "1\n")
        code, plan = self.run_main()
        self.assertEqual(code, 0, plan)
        self.assertEqual(plan["base_update"]["action"], "current", plan["base_update"])
        self.assertEqual(self.head(), before)
        self.assertEqual(self.git(self.main_repo, "rev-parse", "origin/development"), before)


if __name__ == "__main__":
    unittest.main()
