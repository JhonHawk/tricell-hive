from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import importlib.util
import json
import os
import shutil
import subprocess
import sys
import tempfile
import textwrap
import threading
import time
import unittest

from signed_commits import sign_commits


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/git-workflow/scripts/git_state.py"
sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder

GIT = shutil.which("git")
OLD = "1" * 40

FAKE_GH = textwrap.dedent("""\
    #!/usr/bin/env python3
    import json, os, sys, time
    if os.environ.get("FAKE_GH_SLEEP"):
        time.sleep(float(os.environ["FAKE_GH_SLEEP"]))
    with open(os.environ["FAKE_GH_FIXTURE"]) as f:
        fixture = json.load(f)
    path = sys.argv[-1]
    if path not in fixture:
        sys.stderr.write("HTTP 404: Not Found (" + path + ")\\n")
        sys.exit(1)
    reply = fixture[path]
    if isinstance(reply, dict) and "__fail__" in reply:
        sys.stderr.write(reply["__fail__"] + "\\n")
        sys.exit(1)
    if "--slurp" in sys.argv:
        reply = [reply]
    print(json.dumps(reply))
""")


class Repos:
    """A bare origin, a work clone on a feature branch, and a second clone
    that moves the base, all isolated from the user's Git configuration."""

    def __init__(self, tmp):
        self.tmp = Path(tmp)
        self.env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
                        GIT_AUTHOR_NAME="Ana", GIT_AUTHOR_EMAIL="ana@example.com",
                        GIT_COMMITTER_NAME="Ana", GIT_COMMITTER_EMAIL="ana@example.com")
        self.origin = self.tmp / "origin.git"
        self.work = self.tmp / "work"
        self.other = self.tmp / "other"
        self.git(self.tmp, "init", "--bare", "-b", "main", str(self.origin))
        self.git(self.tmp, "clone", "-q", str(self.origin), str(self.work))
        self.commit(self.work, "base")
        self.git(self.work, "push", "-q", "origin", "main")
        self.git(self.tmp, "clone", "-q", str(self.origin), str(self.other))

    def git(self, cwd, *args):
        return subprocess.run([GIT, *args], cwd=cwd, env=self.env, check=True,
                              capture_output=True, text=True).stdout.strip()

    def commit(self, repo, name):
        (repo / f"{name}.txt").write_text(name)
        self.git(repo, "add", f"{name}.txt")
        self.git(repo, "commit", "-q", "-m", name)
        return self.git(repo, "rev-parse", "HEAD")

    def snapshot(self, repo):
        return (self.git(repo, "status", "--porcelain=v1", "--untracked-files=all"),
                self.git(repo, "for-each-ref", "refs/heads", "refs/tags"),
                self.git(repo, "config", "--local", "--list"),
                (repo / ".git/index").read_bytes())


def run(repo, *args, env=None, path=None, summary=False):
    env = dict(env or os.environ)
    if path is not None:
        env["PATH"] = path
    started = time.monotonic()
    proc = subprocess.run([sys.executable, "-I", str(SCRIPT), "--repo", str(repo), *args,
                           *([] if summary or args[:1] == ("commit",) else ["--full"])],
                          env=env, capture_output=True, text=True, timeout=60)
    elapsed = time.monotonic() - started
    data = json.loads(proc.stdout) if proc.stdout.strip() else None
    return proc.returncode, data, elapsed, proc.stderr


class GitStateTest(unittest.TestCase):
    def setUp(self):
        self.tmpdir = tempfile.TemporaryDirectory()
        self.r = Repos(self.tmpdir.name)
        self.bin = Path(self.tmpdir.name) / "bin"
        self.bin.mkdir()
        os.symlink(GIT, self.bin / "git")

    def tearDown(self):
        self.tmpdir.cleanup()

    def fake_gh(self, fixture):
        gh = self.bin / "gh"
        gh.write_text(FAKE_GH.replace("/usr/bin/env python3", sys.executable))
        gh.chmod(0o755)
        path = Path(self.tmpdir.name) / "fixture.json"
        path.write_text(json.dumps(fixture))
        return dict(self.r.env, FAKE_GH_FIXTURE=str(path), PATH=str(self.bin))

    def feature_two_ahead_one_behind(self):
        r = self.r
        r.git(r.work, "switch", "-q", "-c", "feature")
        r.commit(r.work, "f1")
        r.commit(r.work, "f2")
        r.git(r.work, "push", "-q", "-u", "origin", "feature")
        r.commit(r.other, "moved")
        r.git(r.other, "push", "-q", "origin", "main")

    def test_ahead_behind_and_base_containment(self):
        r = self.r
        self.feature_two_ahead_one_behind()

        code, data, _, _ = run(r.work, "--base", "main", "--fetch", "--no-pr", env=r.env)
        self.assertEqual(code, 0)
        self.assertEqual((data["ahead"], data["behind"]), (2, 1))
        self.assertEqual([c["subject"] for c in data["commits_ahead"]], ["f2", "f1"])
        self.assertEqual(data["commits_ahead"][0]["author"], "Ana <ana@example.com>")
        self.assertIs(data["base_in_head"], False)
        self.assertIs(data["base_in_pushed_head"], False)

        r.git(r.work, "merge", "-q", "--no-edit", "origin/main")
        code, data, _, _ = run(r.work, "--base", "main", "--no-pr", env=r.env)
        self.assertIs(data["base_in_head"], True)
        self.assertIs(data["base_in_pushed_head"], False, "integrated locally but not pushed")

        r.git(r.work, "push", "-q", "origin", "feature")
        code, data, _, _ = run(r.work, "--base", "main", "--no-pr", env=r.env)
        self.assertIs(data["base_in_pushed_head"], True)

    def test_a_signature_that_git_log_prints_is_no_part_of_a_commit(self):
        r = self.r
        r.git(r.work, "switch", "-q", "-c", "feature")
        sign_commits(self, lambda *args: r.git(r.work, *args))
        sha = r.commit(r.work, "signed")
        _, data, _, _ = run(r.work, "--base", "main", "--no-pr", env=r.env)
        self.assertEqual([(c["sha"], c["subject"]) for c in data["commits_ahead"]], [(sha, "signed")])

    def test_default_output_caps_commits_and_keeps_the_fields_rules_read(self):
        r = self.r
        r.git(r.work, "switch", "-q", "-c", "feature")
        for n in range(42):
            r.commit(r.work, f"change-{n:02d}-" + "x" * 60)
        r.git(r.work, "push", "-q", "-u", "origin", "feature")

        proc = subprocess.run([sys.executable, "-I", str(SCRIPT), "--repo", str(r.work), "--base", "main",
                               "--no-pr"], env=r.env, capture_output=True, text=True, timeout=60)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertLessEqual(len(proc.stdout.encode()), 8192)
        data = json.loads(proc.stdout)
        self.assertEqual(data["ahead"], 42)
        self.assertEqual(len(data["commits_ahead"]), 20)
        self.assertIs(data["commits_ahead_truncated"], True)
        newest = data["commits_ahead"][0]
        self.assertEqual(newest, {"sha": r.git(r.work, "rev-parse", "HEAD")[:12],
                                  "subject": newest["subject"], "author": "Ana"})
        for field in ("base_in_head", "base_in_pushed_head", "branch", "dirty", "errors"):
            self.assertIn(field, data)

        code, full, _, _ = run(r.work, "--base", "main", "--no-pr", env=r.env)
        self.assertEqual(len(full["commits_ahead"]), 42)
        self.assertEqual(full["commits_ahead"][0]["author"], "Ana <ana@example.com>")

    def test_default_output_drops_passing_checks_and_settled_comment_bodies(self):
        r = self.r
        self.feature_two_ahead_one_behind()
        r.git(r.work, "remote", "set-url", "origin", "https://github.com/acme/widget.git")
        head = r.git(r.work, "rev-parse", "HEAD")
        repo = "repos/acme/widget"
        person = {"login": "maria", "type": "User"}
        bot = {"login": "review-bot[bot]", "type": "Bot"}
        author = {"login": "dev", "type": "User"}
        env = self.fake_gh({
            f"{repo}/pulls/7": {"number": 7, "state": "open", "merged_at": None, "head": {"sha": head},
                                "user": author},
            f"{repo}/commits/{head}/check-runs?per_page=100": {"check_runs": [
                {"name": f"unit-{n}", "status": "completed", "conclusion": "success"} for n in range(30)]
                + [{"name": "lint", "status": "completed", "conclusion": "failure"}]},
            f"{repo}/commits/{head}/status?per_page=100": {"statuses": []},
            f"{repo}/pulls/7/reviews?per_page=100": [],
            f"{repo}/pulls/7/comments?per_page=100": [
                {"id": 10, "user": person, "original_commit_id": OLD, "body": "old root",
                 "created_at": "2026-11-08T07:00:00Z", "updated_at": "2026-11-08T07:00:00Z"},
                {"id": 11, "user": author, "original_commit_id": OLD, "in_reply_to_id": 10, "body": "fresh reply",
                 "created_at": "2026-11-08T10:00:00Z", "updated_at": "2026-11-08T10:00:00Z"},
                {"id": 15, "user": person, "original_commit_id": OLD, "body": "open request",
                 "created_at": "2026-11-08T07:00:00Z", "updated_at": "2026-11-08T07:00:00Z"},
                {"id": 16, "user": bot, "original_commit_id": OLD, "in_reply_to_id": 15, "body": "bot follow-up",
                 "created_at": "2026-11-08T07:10:00Z", "updated_at": "2026-11-08T07:10:00Z"},
                {"id": 12, "user": person, "original_commit_id": OLD, "body": "unreplied old",
                 "created_at": "2026-11-08T07:00:00Z", "updated_at": "2026-11-08T07:00:00Z"},
                {"id": 13, "user": person, "original_commit_id": OLD, "body": "replied but new",
                 "created_at": "2026-11-08T09:30:00Z", "updated_at": "2026-11-08T09:30:00Z"},
                {"id": 14, "user": bot, "original_commit_id": OLD, "in_reply_to_id": 13, "body": "answer",
                 "created_at": "2026-11-08T09:40:00Z", "updated_at": "2026-11-08T09:40:00Z"}],
            f"{repo}/issues/7/comments?per_page=100": [],
        })

        code, data, _, stderr = run(r.work, "--base", "main", "--pr", "7", "--since", "2026-11-08T09:00:00Z",
                                    env=env, summary=True)
        self.assertEqual(code, 0, stderr)
        pr = data["pr"]
        self.assertEqual([c["name"] for c in pr["checks"]], ["lint"])
        self.assertEqual(pr["checks_count"], 31)
        bodies = {c["id"]: c.get("body") for c in pr["review_comments"]}
        self.assertEqual(bodies, {10: None, 11: "fresh reply", 12: "unreplied old",
                                  13: "replied but new", 14: "answer", 15: "open request",
                                  16: "bot follow-up"})
        self.assertEqual(pr["bodies_omitted"], 1)
        for c in pr["review_comments"]:
            self.assertIn("user_type", c)
            self.assertIn("on_head", c)
            self.assertIn("after_since", c)

    def test_default_output_cuts_long_bodies_and_stays_under_the_cap(self):
        r = self.r
        self.feature_two_ahead_one_behind()
        r.git(r.work, "remote", "set-url", "origin", "https://github.com/acme/widget.git")
        head = r.git(r.work, "rev-parse", "HEAD")
        repo = "repos/acme/widget"
        bot = {"login": "review-bot[bot]", "type": "Bot"}
        long_body = "finding " * 3000
        stamp = "2026-11-08T10:00:00Z"
        env = self.fake_gh({
            f"{repo}/pulls/7": {"number": 7, "state": "open", "merged_at": None, "head": {"sha": head}},
            f"{repo}/commits/{head}/check-runs?per_page=100": {"check_runs": []},
            f"{repo}/commits/{head}/status?per_page=100": {"statuses": []},
            f"{repo}/pulls/7/reviews?per_page=100": [
                {"id": n, "user": bot, "state": "COMMENTED", "commit_id": head, "body": long_body,
                 "submitted_at": stamp} for n in range(3)],
            f"{repo}/pulls/7/comments?per_page=100": [
                {"id": 20 + n, "user": bot, "original_commit_id": head, "body": "short " * 30,
                 "created_at": stamp, "updated_at": stamp} for n in range(2)],
            f"{repo}/issues/7/comments?per_page=100": [
                {"id": 30, "user": bot, "body": long_body, "created_at": stamp, "updated_at": stamp}],
        })
        proc = subprocess.run([sys.executable, "-I", str(SCRIPT), "--repo", str(r.work), "--base", "main",
                               "--pr", "7"], env=env, capture_output=True, text=True, timeout=60)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertLessEqual(len(proc.stdout.encode()), 8192)
        pr = json.loads(proc.stdout)["pr"]
        self.assertIn(f"{len(long_body)} chars; --full", pr["reviews"][0]["body"])
        self.assertEqual(pr["review_comments"][0]["body"], "short " * 30)

        code, full, _, _ = run(r.work, "--base", "main", "--pr", "7", env=env)
        self.assertEqual(full["pr"]["reviews"][0]["body"], long_body)

    def test_default_output_caps_the_number_of_open_comments(self):
        r = self.r
        self.feature_two_ahead_one_behind()
        r.git(r.work, "remote", "set-url", "origin", "https://github.com/acme/widget.git")
        head = r.git(r.work, "rev-parse", "HEAD")
        repo = "repos/acme/widget"
        bot = {"login": "review-bot[bot]", "type": "Bot"}
        env = self.fake_gh({
            f"{repo}/pulls/7": {"number": 7, "state": "open", "merged_at": None, "head": {"sha": head},
                                "user": {"login": "dev", "type": "User"}},
            f"{repo}/commits/{head}/check-runs?per_page=100": {"check_runs": []},
            f"{repo}/commits/{head}/status?per_page=100": {"statuses": []},
            f"{repo}/pulls/7/reviews?per_page=100": [],
            f"{repo}/pulls/7/comments?per_page=100": [
                {"id": 100 + n, "user": bot, "original_commit_id": head, "commit_id": head,
                 "path": f"src/module_{n}.py", "body": f"finding {n} " + "detail " * 170,
                 "html_url": f"https://github.com/acme/widget/pull/7#discussion_r{100 + n}",
                 "created_at": f"2026-11-08T10:{n:02d}:00Z", "updated_at": f"2026-11-08T10:{n:02d}:00Z"}
                for n in range(12)],
            f"{repo}/issues/7/comments?per_page=100": [],
        })
        proc = subprocess.run([sys.executable, "-I", str(SCRIPT), "--repo", str(r.work), "--base", "main",
                               "--pr", "7"], env=env, capture_output=True, text=True, timeout=60)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertLessEqual(len(proc.stdout.encode()), 8192)
        pr = json.loads(proc.stdout)["pr"]
        shown = [c["id"] for c in pr["review_comments"]]
        self.assertGreater(len(shown), 0)
        self.assertEqual(pr["review_comments_omitted"], 12 - len(shown))
        self.assertIn(111, shown, "the newest open comment is kept")
        self.assertEqual(shown, sorted(shown), "kept comments stay in their original order")

        code, full, _, _ = run(r.work, "--base", "main", "--pr", "7", env=env)
        self.assertEqual(len(full["pr"]["review_comments"]), 12)
        self.assertNotIn("review_comments_omitted", full["pr"])

    def test_default_output_keeps_open_comments_before_the_authors_replies(self):
        r = self.r
        self.feature_two_ahead_one_behind()
        r.git(r.work, "remote", "set-url", "origin", "https://github.com/acme/widget.git")
        head = r.git(r.work, "rev-parse", "HEAD")
        repo = "repos/acme/widget"
        bot = {"login": "review-bot[bot]", "type": "Bot"}
        author = {"login": "dev", "type": "User"}

        def comment(cid, user, minute, reply_to=None):
            return {"id": cid, "user": user, "original_commit_id": head, "in_reply_to_id": reply_to,
                    "body": f"text {cid} " + "word " * 230,
                    "created_at": f"2026-11-08T{minute // 60:02d}:{minute % 60:02d}:00Z",
                    "updated_at": f"2026-11-08T{minute // 60:02d}:{minute % 60:02d}:00Z"}

        open_ids = [200 + n for n in range(4)]
        answered = [comment(300 + n, bot, 60 + n) for n in range(6)]
        replies = [comment(400 + n, author, 600 + n, reply_to=300 + n) for n in range(6)]
        env = self.fake_gh({
            f"{repo}/pulls/7": {"number": 7, "state": "open", "merged_at": None, "head": {"sha": head},
                                "user": author},
            f"{repo}/commits/{head}/check-runs?per_page=100": {"check_runs": []},
            f"{repo}/commits/{head}/status?per_page=100": {"statuses": []},
            f"{repo}/pulls/7/reviews?per_page=100": [
                {"id": 500, "user": bot, "state": "APPROVED", "commit_id": head, "body": None,
                 "submitted_at": "2026-11-08T23:00:00Z"}],
            f"{repo}/pulls/7/comments?per_page=100":
                [comment(cid, bot, n) for n, cid in enumerate(open_ids)] + answered + replies,
            f"{repo}/issues/7/comments?per_page=100": [],
        })
        proc = subprocess.run([sys.executable, "-I", str(SCRIPT), "--repo", str(r.work), "--base", "main",
                               "--pr", "7"], env=env, capture_output=True, text=True, timeout=60)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertLessEqual(len(proc.stdout.encode()), 8192)
        pr = json.loads(proc.stdout)["pr"]
        shown = {c["id"] for c in pr["review_comments"]}
        self.assertTrue(set(open_ids) <= shown, f"open comments dropped: {set(open_ids) - shown}")
        self.assertGreater(pr["review_comments_omitted"], 0)

    def test_failed_fetch_reports_no_comparison(self):
        r = self.r
        self.feature_two_ahead_one_behind()
        r.git(r.work, "remote", "set-url", "origin", str(Path(self.tmpdir.name) / "gone.git"))

        code, data, _, _ = run(r.work, "--base", "main", "--fetch", "--no-pr", env=r.env)
        self.assertEqual(code, 1)
        self.assertIs(data["fetch"]["ok"], False)
        self.assertTrue(data["fetch"]["error"])
        for field in ("ahead", "behind", "commits_ahead", "base_in_head", "base_in_pushed_head"):
            self.assertIsNone(data[field], field)
        self.assertEqual(data["branch"], "feature", "the other Git fields are kept")

    def test_http_remote_asking_for_credentials_does_not_wait(self):
        class Deny(BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_response(401)
                self.send_header("WWW-Authenticate", 'Basic realm="x"')
                self.end_headers()

            def log_message(self, *args):
                pass

        server = HTTPServer(("127.0.0.1", 0), Deny)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        r = self.r
        r.git(r.work, "remote", "set-url", "origin", f"http://127.0.0.1:{server.server_port}/repo.git")

        code, data, elapsed, _ = run(r.work, "--base", "main", "--fetch", "--no-pr", env=r.env)
        self.assertEqual(code, 1)
        self.assertIs(data["fetch"]["ok"], False)
        self.assertLess(elapsed, 30, "a credential prompt would block until the fetch timeout")

    def test_reviews_and_comments_carry_facts_not_verdicts(self):
        r = self.r
        self.feature_two_ahead_one_behind()
        r.git(r.work, "remote", "set-url", "origin", "https://github.com/acme/widget.git")
        head = r.git(r.work, "rev-parse", "HEAD")
        repo = "repos/acme/widget"
        bot = {"login": "review-bot[bot]", "type": "Bot"}
        person = {"login": "maria", "type": "User"}
        env = self.fake_gh({
            f"{repo}/pulls/7": {"number": 7, "state": "open", "merged_at": None, "head": {"sha": head}},
            f"{repo}/commits/{head}/check-runs?per_page=100": {"check_runs": [
                {"name": "unit", "status": "completed", "conclusion": "success"}]},
            f"{repo}/commits/{head}/status?per_page=100": {"statuses": [{"context": "legacy", "state": "pending"}]},
            f"{repo}/pulls/7/reviews?per_page=100": [
                {"id": 1, "user": bot, "commit_id": OLD, "state": "COMMENTED", "submitted_at": "2026-11-08T08:00:00Z"},
                {"id": 2, "user": bot, "commit_id": head, "state": "COMMENTED", "submitted_at": "2026-11-08T10:00:00Z"}],
            f"{repo}/pulls/7/comments?per_page=100": [
                {"id": 10, "user": person, "original_commit_id": OLD, "commit_id": head,
                 "created_at": "2026-11-08T07:00:00Z", "updated_at": "2026-11-08T07:00:00Z", "body": "rename this"},
                {"id": 11, "user": bot, "original_commit_id": OLD, "in_reply_to_id": 10,
                 "created_at": "2026-11-08T10:00:00Z", "updated_at": "2026-11-08T10:00:00Z"},
                {"id": 12, "user": bot, "original_commit_id": OLD, "in_reply_to_id": 10,
                 "created_at": "2026-11-08T08:00:00Z", "updated_at": "2026-11-08T11:00:00Z"}],
            f"{repo}/issues/7/comments?per_page=100": [
                {"id": 20, "user": bot, "created_at": "2026-11-08T07:00:00Z", "updated_at": "2026-11-08T07:30:00Z"},
                {"id": 21, "user": bot, "created_at": "2026-11-08T07:00:00Z", "updated_at": "2026-11-08T10:30:00Z"}],
        })

        code, data, _, stderr = run(r.work, "--base", "main", "--pr", "7", "--since", "2026-11-08T09:00:00Z", env=env)
        self.assertEqual(code, 0, stderr)
        pr = data["pr"]
        self.assertEqual(pr["head_ref_oid"], head)
        self.assertTrue(pr["head_matches_local"] and pr["head_matches_pushed"])
        self.assertEqual({c["name"]: c["conclusion"] for c in pr["checks"]}, {"unit": "success", "legacy": "pending"})
        self.assertEqual([(x["on_head"], x["user_type"]) for x in pr["reviews"]], [(False, "Bot"), (True, "Bot")])

        comments = {c["id"]: c for c in pr["review_comments"]}
        human = comments[10]
        self.assertEqual((human["user_type"], human["on_head"]), ("User", False))
        self.assertNotIn("current", human, "the script must not rule out a human thread")
        self.assertIs(comments[11]["after_since"], True, "a reply compares its creation time")
        self.assertIs(comments[12]["after_since"], False, "an edit does not make an old reply new")
        self.assertEqual([c["after_since"] for c in pr["comments"]], [False, True])

        for same_instant in ("2026-11-08t09:00:00z", "2026-11-08T10:00:00+0100"):
            code, other, _, stderr = run(r.work, "--base", "main", "--pr", "7", "--since", same_instant, env=env)
            self.assertEqual(code, 0, stderr)
            self.assertEqual(other["pr"], pr, same_instant)

    def test_without_since_after_since_is_undecided(self):
        r = self.r
        r.git(r.work, "remote", "set-url", "origin", "git@github.com:acme/widget.git")
        head = r.git(r.work, "rev-parse", "HEAD")
        repo = "repos/acme/widget"
        env = self.fake_gh({
            f"{repo}/pulls?state=open&head=acme%3Amain": [{"number": 3, "state": "open", "head": {"sha": head}}],
            f"{repo}/commits/{head}/check-runs?per_page=100": {"check_runs": []},
            f"{repo}/commits/{head}/status?per_page=100": {"statuses": []},
            f"{repo}/pulls/3/reviews?per_page=100": [],
            f"{repo}/pulls/3/comments?per_page=100": [],
            f"{repo}/issues/3/comments?per_page=100": [{"id": 1, "user": {"login": "x", "type": "User"},
                                                       "updated_at": "2026-11-08T07:00:00Z"}],
        })
        code, data, _, stderr = run(r.work, "--base", "main", env=env)
        self.assertEqual(code, 0, stderr)
        self.assertEqual(data["pr"]["number"], 3, "found by the branch's open pull request")
        self.assertIsNone(data["pr"]["comments"][0]["after_since"])

    def test_pull_request_source_failures_keep_git_fields(self):
        r = self.r
        r.git(r.work, "remote", "set-url", "origin", "https://github.com/acme/widget.git")

        code, data, _, _ = run(r.work, "--base", "main", "--pr", "7", path=str(self.bin), env=r.env)
        self.assertEqual(code, 1)
        self.assertEqual(data["pr"], {"available": False, "reason": "gh not found"})
        self.assertEqual(data["branch"], "main")

        env = self.fake_gh({"repos/acme/widget/pulls/7": {"__fail__": "HTTP 502: Bad Gateway"}})
        code, data, _, _ = run(r.work, "--base", "main", "--pr", "7", env=env)
        self.assertEqual(code, 1)
        self.assertIs(data["pr"]["available"], False)
        self.assertIn("502", data["pr"]["reason"])
        self.assertIs(data["base_in_head"], True)

    def gate(self, pull=None, behind=0, merged_tree="merged", merged_base="b" * 40, runs=None, statuses=(),
             suites=(), reviews=(), broken=()):
        """Run merge-gate on pull request 7 of a fake GitHub and return its
        exit status and its JSON. GitHub's test merge joins `merged_base` and
        the head, whose tree is "tested", and holds `merged_tree`."""
        repo, head, test_merge = "repos/acme/widget", "a" * 40, "c" * 40
        self.r.git(self.r.work, "remote", "set-url", "origin", "https://github.com/acme/widget.git")
        runs = [{"name": "unit", "status": "completed", "conclusion": "success"}] if runs is None else runs
        fixture = {
            f"{repo}/pulls/7": dict({
                "number": 7, "state": "open", "merged_at": None, "draft": False, "mergeable": True,
                "mergeable_state": "clean", "auto_merge": None, "user": {"login": "ana", "type": "User"},
                "head": {"sha": head}, "base": {"ref": "release/1.0"}, "merge_commit_sha": test_merge,
                "requested_reviewers": [], "requested_teams": []}, **(pull or {})),
            f"{repo}/compare/release/1.0...{head}?per_page=1&page=2": {
                "behind_by": behind, "base_commit": {"sha": "b" * 40}},
            f"{repo}/git/commits/{head}": {"tree": {"sha": "tested"}, "parents": [{"sha": "d" * 40}]},
            f"{repo}/git/commits/{test_merge}": {
                "tree": {"sha": merged_tree}, "parents": [{"sha": merged_base}, {"sha": head}]},
            f"{repo}/commits/{head}/check-runs?per_page=100": {"check_runs": runs},
            f"{repo}/commits/{head}/status?per_page=100": {"statuses": list(statuses)},
            f"{repo}/commits/{head}/check-suites?per_page=100": {"check_suites": list(suites)},
            f"{repo}/pulls/7/reviews?per_page=100": [
                {"id": n, "user": {"login": login, "type": kind} if login else None, "state": state,
                 "commit_id": head if on_head else OLD}
                for n, (login, kind, state, on_head) in enumerate(reviews)],
            f"{repo}/pulls/7/comments?per_page=100": [],
            f"{repo}/issues/7/comments?per_page=100": [{"id": 1}],
        }
        for path in fixture:
            if any(part in path for part in broken):
                fixture[path] = {"__fail__": "HTTP 502: Bad Gateway"}
        proc = subprocess.run([sys.executable, "-I", str(SCRIPT), "merge-gate", "--repo", str(self.r.work),
                               "--pr", "7"], env=self.fake_gh(fixture), capture_output=True, text=True, timeout=60)
        self.assertEqual(proc.stdout.count("\n"), 1, proc.stdout + proc.stderr)
        return proc.returncode, json.loads(proc.stdout)

    def test_merge_gate_is_clear_only_when_nothing_holds(self):
        code, gate = self.gate(suites=[{"app": {"slug": "idle-app"}, "status": "queued", "conclusion": None,
                                        "latest_check_runs_count": 0}],
                               reviews=[("maria", "User", "CHANGES_REQUESTED", False),
                                        ("maria", "User", "APPROVED", True),
                                        ("maria", "User", "COMMENTED", True),
                                        ("ana", "User", "COMMENTED", True),
                                        ("review-bot[bot]", "Bot", "CHANGES_REQUESTED", True),
                                        (None, None, "COMMENTED", True), (None, None, "DISMISSED", True)],
                               pull={"requested_reviewers": [{"login": "slow-bot[bot]", "type": "Bot"}]})
        self.assertEqual((code, gate["verdict"], gate["holds"], gate["to_check"]), (0, "clear", [], []))
        self.assertIs(gate["base_current"], True)
        self.assertEqual((gate["repo"], gate["head"]), ("acme/widget", "a" * 40))
        self.assertEqual(gate["pending_bots"], ["slow-bot[bot]"])
        self.assertEqual((gate["checks_count"], gate["reviews_count"], gate["comments_count"]), (1, 7, 1))

    def test_merge_gate_accepts_a_base_whose_missing_commits_change_nothing(self):
        # Each promotion leaves a merge commit on the environment branch that
        # the branch it came from never holds.
        code, gate = self.gate(behind=2, merged_tree="tested")
        self.assertEqual((code, gate["verdict"], gate["holds"]), (0, "clear", []))
        self.assertIs(gate["base_current"], True)

    def test_merge_gate_holds_a_base_that_changes_files_or_must_be_in_the_head(self):
        cases = {
            "the base changes files": {},
            "GitHub requires the head to hold the base": {
                "merged_tree": "tested", "pull": {"mergeable_state": "behind"}},
        }
        for case, setup in cases.items():
            with self.subTest(case):
                code, gate = self.gate(behind=2, **setup)
                self.assertEqual((code, gate["verdict"]), (3, "hold"))
                self.assertEqual(gate["holds"], ["base: 2 commits of release/1.0 are missing from the head"])
                self.assertIs(gate["base_current"], False)

    def test_merge_gate_asks_for_another_read_without_a_current_test_merge(self):
        cases = {
            "it is of an earlier base": {"merged_base": "e" * 40},
            "GitHub has none": {"pull": {"merge_commit_sha": None}},
        }
        for case, setup in cases.items():
            with self.subTest(case):
                code, gate = self.gate(behind=2, merged_tree="tested", **setup)
                self.assertEqual((code, gate["verdict"], gate["holds"]), (3, "check", []))
                self.assertIsNone(gate["base_current"])
                self.assertIn("release/1.0", gate["to_check"][0])

    def test_merge_gate_names_each_hold(self):
        cases = {
            "already merged": {"pull": {"state": "closed", "merged_at": "2026-11-08T08:00:00Z"}},
            "closed": {"pull": {"state": "closed"}},
            "base: 2 commits of release/1.0 are missing from the head": {"behind": 2},
            "draft": {"pull": {"draft": True}},
            "conflicts with the base": {"pull": {"mergeable": False}},
            "blocked by a branch protection or ruleset requirement": {"pull": {"mergeable_state": "blocked"}},
            "review requested from: maria": {
                "pull": {"requested_reviewers": [{"login": "maria", "type": "User"}]}},
            "review requested from teams: core": {"pull": {"requested_teams": [{"slug": "core"}]}},
            "reviewed without a standing approval: maria": {"reviews": [("maria", "User", "COMMENTED", True)]},
            "reviewed without a standing approval: luis": {"reviews": [("luis", "User", "APPROVED", True),
                                                                       ("luis", "User", "DISMISSED", True)]},
            "reviewed without a standing approval: a deleted account (review 0)": {
                "reviews": [(None, None, "CHANGES_REQUESTED", True), (None, None, "APPROVED", True)]},
        }
        for hold, setup in cases.items():
            with self.subTest(hold):
                code, gate = self.gate(**setup)
                self.assertEqual((code, gate["verdict"], gate["holds"]), (3, "hold", [hold]))

    def test_merge_gate_leaves_judgment_to_the_reader(self):
        failed = [{"name": "bot-lint", "status": "completed", "conclusion": "failure"}]
        running = [{"name": "e2e", "status": "in_progress", "conclusion": None}]
        unapproved = [{"app": {"slug": "github-actions"}, "status": "completed", "conclusion": "action_required",
                       "latest_check_runs_count": 0}]
        cases = {
            "checks running: e2e": {"runs": running},
            "checks running: legacy": {"statuses": [{"context": "legacy", "state": "pending"}]},
            "check suites that ran nothing: github-actions (action_required)": {"suites": unapproved},
            "GitHub reports the merge state unstable": {"pull": {"mergeable_state": "unstable"}},
            "checks failed: bot-lint": {"runs": failed},
            "no check reported on the head": {"runs": []},
            "approved an earlier commit: maria": {"reviews": [("maria", "User", "APPROVED", False)]},
            "GitHub is still computing conflicts; run it again": {"pull": {"mergeable": None}},
        }
        for item, setup in cases.items():
            with self.subTest(item):
                code, gate = self.gate(**setup)
                self.assertEqual((code, gate["verdict"], gate["holds"], gate["to_check"]), (3, "check", [], [item]))

    def test_merge_gate_is_never_clear_when_a_source_fails(self):
        for part in ("pulls/7", "compare", "check-runs", "/status", "check-suites", "reviews", "pulls/7/comments", "issues"):
            with self.subTest(part):
                code, gate = self.gate(broken=[part])
                self.assertEqual((code, gate["verdict"]), (1, "unknown"))
                self.assertIn("502", gate["errors"][0])
        with self.subTest("the test merge"):
            code, gate = self.gate(behind=2, broken=["git/commits"])
            self.assertEqual((code, gate["verdict"]), (1, "unknown"))
            self.assertIn("502", gate["errors"][0])

    def test_merge_gate_output_stays_small_on_a_large_pull_request(self):
        runs = [{"name": f"job-{n:03}\u202e\u2028 " + "x" * 2000, "status": "completed", "conclusion": "failure"} for n in range(300)]
        _, gate = self.gate(runs=runs)
        self.assertIn("and 290 more", gate["to_check"][0])
        self.assertTrue(gate["to_check"][0].isprintable())
        self.assertLess(len(json.dumps(gate)), 8192)

    def test_a_slow_gh_is_cut_at_its_time_limit(self):
        r = self.r
        r.git(r.work, "remote", "set-url", "origin", "https://github.com/acme/widget.git")
        env = dict(self.fake_gh({}), FAKE_GH_SLEEP="30")

        code, data, elapsed, _ = run(r.work, "--base", "main", "--pr", "7", "--timeout", "1", env=env)
        self.assertEqual(code, 1)
        self.assertIn("timed out", data["pr"]["reason"])
        self.assertLess(elapsed, 10)

    def test_reading_changes_only_remote_tracking_refs(self):
        r = self.r
        self.feature_two_ahead_one_behind()
        (r.work / "f1.txt").write_text("edited")
        (r.work / "new.txt").write_text("untracked")
        r.git(r.work, "add", "new.txt")
        before = r.snapshot(r.work)

        code, data, _, _ = run(r.work, "--base", "main", "--fetch", "--no-pr", env=r.env)
        self.assertEqual(code, 0)
        self.assertEqual(data["dirty"], {"staged": 1, "unstaged": 1, "untracked": 0})
        self.assertEqual(r.snapshot(r.work), before)
        self.assertFalse((r.work / ".git/FETCH_HEAD").exists())

    def test_invalid_usage_and_non_repository(self):
        code, _, _, _ = run(self.r.work, "--base", "--upload-pack=x", env=self.r.env)
        self.assertEqual(code, 2)
        code, _, _, _ = run(self.r.work, "--base", "main", "--since", "yesterday", env=self.r.env)
        self.assertEqual(code, 2)
        code, _, _, _ = run(self.r.work, "--base", "main", "--since", "", env=self.r.env)
        self.assertEqual(code, 2, "an empty push time must not pass as no push time")
        code, _, _, _ = run(self.r.work, "--base", "main", "--since", "2026-11-08T10:00:00", "--no-pr", env=self.r.env)
        self.assertEqual(code, 0, "a push time without a zone is read as local time")
        code, _, _, _ = run(self.r.work, "--base", "main", "--pr", "0", env=self.r.env)
        self.assertEqual(code, 2)
        code, _, _, _ = run(Path(self.tmpdir.name) / "bin", "--base", "main", "--no-pr", env=self.r.env)
        self.assertEqual(code, 2)

    def test_commit_preserves_unrelated_staged_files_and_handles_untracked(self):
        r = self.r
        kept, new, staged = 'señal "1".txt', 'señal "2".txt', 'señal "3".txt'  # names that Git quotes in its lists
        for name in (kept, staged):
            (r.work / name).write_text("staged earlier\n")
        r.git(r.work, "add", kept, staged)
        (r.work / "base.txt").write_text("updated base\n")
        (r.work / new).write_text("brand new file\n")

        code, data, _, stderr = run(
            r.work,
            "commit",
            "-m",
            "feat: update base and newfile",
            "--unreviewed-fix",
            "minor lint adjustment",
            "--",
            "base.txt",
            new,
            staged,
            env=r.env,
        )
        self.assertEqual(code, 0, stderr)
        self.assertTrue(data["ok"])
        self.assertEqual(sorted(data["paths"]), ["base.txt", new, staged])
        self.assertEqual(data["preserved_staged"], [kept])
        self.assertEqual(r.git(r.work, "diff", "--cached", "--name-only", "-z"), kept + "\0")
        msg = r.git(r.work, "log", "-1", "--format=%B")
        self.assertIn("Unreviewed: minor lint adjustment", msg)

    def test_timeout_after_head_advanced_does_not_reset_another_staged_edit(self):
        r = self.r
        old = r.git(r.work, "rev-parse", "HEAD")
        hook = r.work / ".git/hooks/post-commit"
        hook.write_text("#!/bin/sh\nset -e\nunset GIT_INDEX_FILE\necho later > fresh.txt\n"
                        "git add fresh.txt\nsleep 15\n")
        hook.chmod(0o755)
        (r.work / "fresh.txt").write_text("initial")
        code, data, _, _ = run(r.work, "commit", "--timeout", "2", "-m", "new file", "--", "fresh.txt", env=r.env)
        self.assertEqual(code, 1, data)
        self.assertEqual(r.git(r.work, "rev-parse", "HEAD^"), old)
        self.assertEqual(r.git(r.work, "show", "HEAD:fresh.txt"), "initial")
        self.assertEqual(r.git(r.work, "show", ":fresh.txt"), "later")
        self.assertEqual(data["sha"], r.git(r.work, "rev-parse", "HEAD"))
        self.assertEqual(data["commit_state"], "committed")
        self.assertIn("do not retry", data["error"])

    def linked_commit(self):
        for tool in ("lsof", "docker"):
            stub = self.bin / tool
            stub.write_text("#!/bin/sh\nexit 0\n")
            stub.chmod(0o755)
        wt = self.bin.parent / "isolated"
        self.r.git(self.r.work, "worktree", "add", "-qb", "isolated", str(wt))
        return wt, dict(self.r.env, WORK=str(wt), REAL_GIT=GIT, MARKER=str(self.bin / "changed"),
                        PATH=str(self.bin) + os.pathsep + os.environ["PATH"])

    def test_supervised_commit_and_scan_select_only_literal_files(self):
        wt, env = self.linked_commit()
        candidate, sibling = "demo[1].txt", "demo1.txt"
        (wt / sibling).write_text("staged")
        self.r.git(wt, "add", sibling)
        (wt / sibling).write_text("later")
        (wt / candidate).write_text("target")
        code, data, _, err = run(wt, "commit", "--output-root", "build", "-m", "one file",
                                 "--", candidate, env=env)
        self.assertEqual(code, 0, (data, err))
        self.assertEqual(self.r.git(wt, "diff-tree", "-r", "--no-commit-id", "--name-only", "HEAD"), candidate)
        self.assertEqual(self.r.git(wt, "show", ":" + sibling), "staged")
        self.assertEqual((wt / sibling).read_text(), "later")
        self.assertIsNotNone(data["output"]["proof"])

    def test_deleted_directory_cannot_select_its_descendants_for_commit(self):
        r = self.r
        directory = r.work / "former"
        directory.mkdir()
        (directory / "file").touch()
        r.git(r.work, "add", "former/file")
        r.git(r.work, "commit", "-q", "-m", "nested file")
        r.git(r.work, "rm", "-qr", "former")
        old = r.git(r.work, "rev-parse", "HEAD")
        code, _, _, _ = run(r.work, "commit", "-m", "directory", "--", "former", env=r.env)
        self.assertEqual(code, 2)
        self.assertEqual(r.git(r.work, "rev-parse", "HEAD"), old)
        self.assertEqual(r.git(r.work, "diff", "--cached", "--name-only"), "former/file")

    def test_missing_directory_does_not_discard_a_staged_new_descendant(self):
        wt, env = self.linked_commit()
        directory = wt / "former"
        directory.mkdir()
        (directory / "file").write_text("staged")
        self.r.git(wt, "add", "--", "former/file")
        (directory / "file").unlink()
        directory.rmdir()
        (wt / "base.txt").write_text("authorized")
        old = self.r.git(wt, "rev-parse", "HEAD")
        code, _, _, _ = run(wt, "commit", "--output-root", "build", "-m", "files",
                            "--", "former", "base.txt", env=env)
        self.assertEqual(self.r.git(wt, "rev-parse", "HEAD"), old)
        self.assertEqual(self.r.git(wt, "show", ":former/file"), "staged")
        self.assertEqual(code, 2)

    def test_intent_rollback_cannot_unstage_a_concurrent_add(self):
        wt, env = self.linked_commit()
        (wt / "fresh.txt").write_text("new")
        wrapper = self.bin / "git"
        wrapper.unlink()
        wrapper.write_text(
            '#!/bin/sh\nset -e\n'
            'case " $* " in *" reset -q "*)\n'
            '  (unset GIT_INDEX_FILE; "$REAL_GIT" -C "$WORK" add fresh.txt && touch "$MARKER") ;;\n'
            'esac\nexec "$REAL_GIT" "$@"\n')
        wrapper.chmod(0o755)
        code, data, _, _ = run(wt, "commit", "--output-root", "build", "--previous-output", "0" * 64,
                               "-m", "refused", "--", "fresh.txt", env=env)
        self.assertEqual(code, 1, data)
        self.assertIs(data["output"]["started"], False)
        self.assertTrue(Path(env["MARKER"]).exists())
        self.assertEqual(self.r.git(wt, "diff", "--cached", "--name-only"), "fresh.txt")
        self.assertEqual(self.r.git(wt, "show", ":fresh.txt"), "new")

    def test_supervisor_does_not_credit_a_competing_commit_on_the_same_path(self):
        wt, env = self.linked_commit()
        (wt / "base.txt").write_text("changed")
        (self.bin / "lsof").write_text(
            '#!/bin/sh\nset -e\n'
            'if [ ! -f "$MARKER" ]; then\n'
            '  "$REAL_GIT" -C "$WORK" commit -q --only -m competing -- base.txt\n'
            '  touch "$MARKER"\nfi\n')
        code, data, _, _ = run(wt, "commit", "--output-root", "build", "-m", "original", "--", "base.txt", env=env)
        self.assertEqual(code, 1, data)
        self.assertTrue(Path(env["MARKER"]).exists())
        self.assertEqual(self.r.git(wt, "log", "-1", "--format=%s"), "competing")
        self.assertIsNone(data["output"]["proof"])
        self.assertEqual(data["commit_state"], "unknown")
        self.assertIn("do not retry", data["error"])

    def test_supervised_commit_requires_every_expected_change(self):
        wt, env = self.linked_commit()
        (wt / "added.txt").write_text("new")
        (wt / "base.txt").write_text("changed")
        hook = self.r.work / ".git/hooks/pre-commit"
        hook.write_text('#!/bin/sh\ngit restore --staged -- base.txt\n')
        hook.chmod(0o755)
        code, data, _, _ = run(wt, "commit", "--output-root", "build", "-m", "both",
                               "--", "base.txt", "added.txt", env=env)
        self.assertEqual(self.r.git(wt, "diff-tree", "-r", "--no-commit-id", "--name-only", "HEAD"), "added.txt")
        self.assertEqual(code, 1, data)
        self.assertEqual(data["commit_state"], "unknown")
        self.assertIsNone(data["output"]["proof"])

    def test_supervisor_does_not_attribute_a_replacement_on_the_same_parent(self):
        wt, env = self.linked_commit()
        (wt / "base.txt").write_text("requested")
        hook = self.r.work / ".git/hooks/post-commit"
        hook.write_text('#!/bin/sh\nset -e\nif [ -f "$MARKER" ]; then exit 0; fi\ntouch "$MARKER"\n'
                        "unset GIT_INDEX_FILE\necho later > base.txt\n"
                        "git commit --amend -q --only -m replacement -- base.txt\n")
        hook.chmod(0o755)
        code, data, _, _ = run(wt, "commit", "--output-root", "build", "-m", "mine", "--", "base.txt", env=env)
        self.assertEqual(self.r.git(wt, "log", "-1", "--format=%s"), "replacement")
        self.assertEqual(code, 1, data)
        self.assertEqual(data["commit_state"], "unknown")
        self.assertIsNone(data["output"]["proof"])

    def test_supervised_refusal_keeps_the_staged_inventory_private_and_bounded(self):
        wt, env = self.linked_commit()
        names = [f"other-work-{i:04d}-a-file-with-a-detailed-name.txt" for i in range(200)]
        for name in names:
            (wt / name).touch()
        self.r.git(wt, "add", "--", *names)
        (wt / "base.txt").write_text("new")
        args = ("commit", "--output-root", "build", "--previous-output", "0" * 64, "-m", "fixture")
        code, data, _, err = run(wt, *args, "--", "base.txt", env=env)
        self.assertEqual(code, 1, err)
        self.assertLessEqual(len(json.dumps(data).encode()) + len(err.encode()), 8000)
        self.assertNotIn(names[0], json.dumps(data))
        self.assertEqual(data["preserved_staged_omitted"], len(names))
        code, full, _, _ = run(wt, *args, "--full", "--", "base.txt", env=env)
        self.assertEqual(code, 1)
        self.assertEqual(full["preserved_staged"], names)

    def test_uncertain_intent_check_preserves_a_later_staged_empty_file(self):
        r = self.r
        (r.work / "empty.txt").touch()
        wrapper = self.bin / "git"
        wrapper.unlink()
        wrapper.write_text(
            "#!/bin/sh\nset -e\n"
            'case " $* " in\n'
            '  *" commit --only "*) "$REAL_GIT" -C "$WORK" add empty.txt; touch "$MARKER"; exit 1 ;;\n'
            '  *" --ita-invisible-in-index "*) if [ -f "$MARKER" ]; then sleep 10; fi ;;\n'
            'esac\nexec "$REAL_GIT" "$@"\n')
        wrapper.chmod(0o755)
        env = dict(r.env, WORK=str(r.work), REAL_GIT=GIT, MARKER=str(self.bin / "failed"))
        code, data, _, _ = run(r.work, "commit", "--timeout", "1", "-m", "empty", "--", "empty.txt", env=env,
                               path=str(self.bin) + os.pathsep + os.environ["PATH"])
        self.assertEqual(code, 1, data)
        self.assertEqual(data["commit_state"], "unchanged")
        self.assertEqual(r.git(r.work, "diff", "--cached", "--name-only"), "empty.txt")

    def test_output_supervision_requires_a_linked_tree_and_valid_previous_proof(self):
        r = self.r
        wt, env = self.linked_commit()
        for tree, options, reason in ((r.work, [], "worktree_unverified"),
                                      (wt, ["--previous-output", "0" * 64], "proof_unverified")):
            with self.subTest(reason=reason):
                (tree / "candidate").write_text("file")
                old = r.git(tree, "rev-parse", "HEAD")
                code, data, _, _ = run(tree, "commit", "--output-root", "build", *options,
                                        "-m", "unverified", "--", "candidate", env=env)
                self.assertNotEqual(code, 0)
                self.assertEqual(r.git(tree, "rev-parse", "HEAD"), old)
                self.assertEqual(r.git(tree, "status", "--porcelain"), "?? candidate")
                self.assertEqual(data["output"]["reason"], reason)
                self.assertIs(data["output"]["started"], False)

    def test_commit_makes_the_first_commit_of_a_new_repository(self):
        r = self.r
        fresh = Path(self.tmpdir.name) / "fresh"
        r.git(self.tmpdir.name, "init", "-q", "-b", "main", str(fresh))
        token = "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
        (fresh / "leaked.txt").write_text(f"API_TOKEN={token}\n")
        (fresh / "README.md").write_text("first\n")

        code, data, _, stderr = run(fresh, "commit", "-m", "leak", "--", "leaked.txt", env=r.env)
        self.assertEqual(code, 1, stderr)
        self.assertTrue(data["secret_findings"])
        self.assertTrue(r.git(fresh, "status", "--porcelain=v1", "--", "leaked.txt").startswith("??"))

        code, data, _, stderr = run(fresh, "commit", "-m", "chore: start", "--", "README.md", env=r.env)
        self.assertEqual(code, 0, stderr)
        self.assertTrue(data["ok"])
        self.assertEqual(r.git(fresh, "ls-tree", "--name-only", "HEAD"), "README.md")

    def test_commit_refuses_when_gitleaks_cannot_finish(self):
        r = self.r
        gitleaks = self.bin / "gitleaks"
        gitleaks.write_text("#!/bin/sh\nexit 2\n")
        gitleaks.chmod(0o755)
        (r.work / "plain.txt").write_text("nothing secret here\n")
        code, data, _, _ = run(r.work, "commit", "-m", "plain", "--", "plain.txt",
                               env=dict(r.env, PATH=str(self.bin)))
        self.assertEqual(code, 1, "a gitleaks error must not count as a clean scan")
        self.assertEqual(data["secret_findings"], [{"path": "plain.txt", "rule": "gitleaks-failed"}])
        self.assertTrue(r.git(r.work, "status", "--porcelain=v1", "--", "plain.txt").startswith("??"))

    def test_commit_scans_what_it_adds_to_a_path_without_a_text_diff(self):
        r = self.r
        gitleaks, leak = self.bin / "gitleaks", b"only gitleaks knows this\n"
        gitleaks.write_text(f"#!{sys.executable}\nimport sys\nread = sys.stdin.buffer.read()\n"
                            f"sys.exit(not read.startswith(b'PK') and {leak!r} in read)\n")  # it skips an archive
        gitleaks.chmod(0o755)
        env = dict(r.env, PATH=str(self.bin))
        (r.work / ".gitattributes").write_text("*.lock -diff\n")
        for name, start in (("known.lock", b""), ("known.bin", b"\0")):
            (r.work / name).write_bytes(start + b"api_token=" + b"Abc1" * 6 + b"\n")
        r.git(r.work, "add", ".")
        r.git(r.work, "commit", "-q", "-m", "files without a text diff")
        filler = b"\1\2" * (5 * 1024 * 1024) + b"\n"
        for name, content in (("new.lock", leak), ('señal "1".bin', b"\0" + leak), ("small.zip", b"PK\3\4\0" + leak),
                              ("large.zip", b"PK\3\4\0" + filler + leak)):
            with self.subTest(name):
                (r.work / name).write_bytes(content)
                code, data, _, _ = run(r.work, "commit", "-m", "leak", "--", name, env=env)
                self.assertEqual((code, data["secret_findings"]), (1, [{"path": name, "rule": "gitleaks"}]))
        for name in ("known.lock", "known.bin"):
            for more, expected in ((b"harmless\n", 0), (b"password=" + b"Zx9!" * 3 + b"\n", 1)):
                with self.subTest(name, more=more):
                    with (r.work / name).open("ab") as handle:
                        handle.write(more)
                    code, data, _, _ = run(r.work, "commit", "-m", "grow", "--", name, env=env)
                    self.assertEqual(code, expected, data)

    def test_commit_rejects_wildcards_directories_and_hook_bypass(self):
        r = self.r
        sub = r.work / "subdir"
        sub.mkdir()
        (sub / "inside.txt").write_text("hello\n")
        for bad in (
            ["commit", "-m", "bad", "--", "."],
            ["commit", "-m", "bad", "-a", "--", "base.txt"],
            ["commit", "-m", "bad", "--no-verify", "--", "base.txt"],
            ["commit", "-m", "bad", "--", "subdir"],
        ):
            code, _, _, _ = run(r.work, *bad, env=r.env)
            self.assertEqual(code, 2, f"expected rejection for {bad}")

    def test_commit_refuses_new_work_material_unless_the_project_unignores_it(self):
        r = self.r
        (r.work / ".gitignore").write_text("_support/workspace/\nbuild/\n!apps/\n!_support/evidence/kept/\n")
        legacy = r.work / "evidence/old/shot.png"
        legacy.parent.mkdir(parents=True)
        legacy.write_bytes(b"old")
        r.git(r.work, "add", ".gitignore", "evidence/old/shot.png")
        r.git(r.work, "commit", "-q", "-m", "legacy evidence")
        files = {
            "_support/workspace/2026-12-02-cut/frame.png": b"frame",
            "apps/web/_support/evidence/run/capture.webp": b"capture",
            "evidence/TRI-1/walk.png": b"walk",
            "build/clave-ñ.png": b"forced",
            "_support/evidence/kept/approved.png": b"approved",
        }
        for rel, data in files.items():
            (r.work / rel).parent.mkdir(parents=True, exist_ok=True)
            (r.work / rel).write_bytes(data)
        r.git(r.work, "add", "-f", "_support/workspace/2026-12-02-cut/frame.png", "build/clave-ñ.png")

        for rel in list(files)[:4]:
            code, _, _, stderr = run(r.work, "commit", "-m", "add capture", "--", rel, env=r.env)
            self.assertEqual(code, 2, f"{rel} must be refused")
            self.assertIn(rel, stderr)
            self.assertIn("un-ignores its folder in .gitignore", stderr)
        self.assertEqual(r.git(r.work, "log", "-1", "--format=%s"), "legacy evidence")

        legacy.write_bytes(b"retaken")
        for args in (["_support/evidence/kept/approved.png"], ["evidence/old/shot.png"]):
            code, data, _, stderr = run(r.work, "commit", "-m", "keep", "--", *args, env=r.env)
            self.assertEqual(code, 0, stderr)
            self.assertTrue(data["ok"])
        legacy.unlink()
        code, _, _, stderr = run(r.work, "commit", "-m", "drop legacy", "--", "evidence/old/shot.png", env=r.env)
        self.assertEqual(code, 0, stderr)

    def test_commit_blocks_secret_and_restores_untracked_index_state(self):
        r = self.r
        (r.work / "kept.txt").write_text("staged earlier\n")
        r.git(r.work, "add", "kept.txt")
        token = "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
        (r.work / "leaked.txt").write_text(f"API_TOKEN={token}\n")

        code, data, _, _ = run(r.work, "commit", "-m", "leak", "--", "leaked.txt", env=r.env)
        self.assertEqual(code, 1)
        self.assertFalse(data["ok"])
        self.assertTrue(data["secret_findings"])
        self.assertEqual(r.git(r.work, "diff", "--cached", "--name-only"), "kept.txt")
        status = r.git(r.work, "status", "--porcelain=v1", "--", "leaked.txt")
        self.assertTrue(status.startswith("??"), f"expected untracked restoration, got {status!r}")

        r.git(r.work, "config", "color.diff", "always")
        r.git(r.work, "config", "diff.noprefix", "true")
        code, data, _, _ = run(r.work, "commit", "-m", "leak", "--", "leaked.txt", env=r.env)
        self.assertEqual(code, 1, "the user's diff settings must not hide added lines")
        self.assertTrue(data["secret_findings"])

        (r.work / "leaked.bin").write_bytes(f"API_TOKEN={token}\n".encode() + b"\0")
        code, data, _, _ = run(r.work, "commit", "-m", "leak", "--", "leaked.bin", env=r.env)
        self.assertEqual(code, 1, "a secret in a binary file must be scanned")
        self.assertTrue(data["secret_findings"])

        (r.work / "leaked.bin").write_bytes(b"\0hdr\x0c" + f"API_TOKEN={token}\n".encode())
        code, data, _, _ = run(r.work, "commit", "-m", "leak", "--", "leaked.bin", env=r.env)
        self.assertEqual(code, 1, "a control byte must not split a secret off its line")
        self.assertTrue(data["secret_findings"])

        value = "Zx9!kQ2" + "#mP7@abc"
        (r.work / "plus.txt").write_text(f"++ b/other.txt\n++API_KEY={value}\n")
        code, data, _, _ = run(r.work, "commit", "-m", "leak", "--", "plus.txt", env=r.env)
        self.assertEqual(code, 1, "an added line starting with '++' is content, not a header")
        self.assertEqual(data["secret_findings"], [{"path": "plus.txt", "rule": "secret-assignment"}])

        r.git(r.work, "config", "diff.suppressBlankEmpty", "true")
        (r.work / "blanks.txt").write_text("a\n\nb\n" + "keep\n" * 8 + "c\n\nd\n")
        r.git(r.work, "add", "blanks.txt")
        r.git(r.work, "commit", "-q", "-m", "blanks")
        (r.work / "blanks.txt").write_text("a\n\nB\n" + "keep\n" * 8 + "c\n\nD\n" + f"API_KEY={value}\n")
        code, data, _, _ = run(r.work, "commit", "-m", "leak", "--", "blanks.txt", env=r.env)
        self.assertEqual(code, 1, "blank context lines must not end a hunk early")
        self.assertTrue(data["secret_findings"])
        r.git(r.work, "checkout", "-q", "--", "blanks.txt")

        spec = importlib.util.spec_from_file_location("git_state", SCRIPT)
        git_state = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(git_state)
        for broken in ("@@ -1,2 +1,2 @@\n+x\n", "@@ -1 +1 @@\n?odd\n+API_KEY=hidden\n"):
            self.assertIn({"path": "a.txt", "rule": "diff-unparsed"}, git_state.scan_diff_secrets("a.txt", broken))

        (r.work / "cr.txt").write_text(f"a\rAPI_TOKEN={token}\r", newline="")
        code, data, _, _ = run(r.work, "commit", "-m", "leak", "--", "cr.txt", env=r.env)
        self.assertEqual(code, 1, "a secret on a CR-only line must be scanned")
        self.assertTrue(data["secret_findings"])

        head = r.git(r.work, "rev-parse", "HEAD")
        (r.work / "big.txt").write_text(("x" * 79 + "\n") * 110000)
        code, _, _, stderr = run(r.work, "commit", "-m", "big", "--", "big.txt", env=r.env)
        self.assertEqual(code, 1, "a diff past the output cap must fail closed")
        self.assertIn("too large to scan", stderr)
        self.assertEqual(r.git(r.work, "rev-parse", "HEAD"), head)

        (r.work / "asset.bin").write_bytes(b"\0" + b"\x01\x02" * (5 * 1024 * 1024))
        code, data, _, stderr = run(r.work, "commit", "-m", "chore: add asset", "--", "asset.bin", env=r.env)
        self.assertEqual(code, 0, f"a large binary without a secret must commit: {stderr}")
        self.assertTrue(data["ok"])

    def test_commit_supports_symlink_to_directory_and_blocks_short_password_secret(self):
        r = self.r
        target_dir = r.work / "realdir"
        target_dir.mkdir()
        (target_dir / "file.txt").write_text("ok\n")
        link_path = r.work / "dirlink"
        link_path.symlink_to("realdir")

        code, data, _, stderr = run(
            r.work,
            "commit",
            "-m",
            "chore: add symlink to directory",
            "--unreviewed-fix",
            "symlink support",
            "--",
            "dirlink",
            env=r.env,
        )
        self.assertEqual(code, 0, stderr)
        self.assertTrue(data["ok"])
        self.assertEqual(data["paths"], ["dirlink"])

        # Short secret assignment with mixed classes (< 20 chars) must still be blocked
        secret_assign = "DB_" + "PASSWORD=" + "P@ssw0rd!987"
        (r.work / "db.env").write_text(f"{secret_assign}\n")
        code2, data2, _, _ = run(r.work, "commit", "-m", "leak short", "--", "db.env", env=r.env)
        self.assertEqual(code2, 1)
        self.assertFalse(data2["ok"])
        self.assertTrue(data2["secret_findings"])


if __name__ == "__main__":
    unittest.main()
