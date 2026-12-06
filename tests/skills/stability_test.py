from pathlib import Path
import os
import shutil
import subprocess
import sys
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/hive-mode/scripts/stability.py"
sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder

GIT = shutil.which("git")
DAY = 86400


class Repo:
    def __init__(self, path):
        self.path = Path(path)
        self.path.mkdir(parents=True)
        self.env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
                        GIT_AUTHOR_NAME="Ana", GIT_AUTHOR_EMAIL="ana@example.com",
                        GIT_COMMITTER_NAME="Ana", GIT_COMMITTER_EMAIL="ana@example.com")
        self.git("init", "-q", "-b", "main")

    def git(self, *args, days_ago=None, stdin=None):
        env = dict(self.env)
        if days_ago is not None:
            stamp = f"@{int(time.time()) - int(days_ago * DAY)} +0000"
            env.update(GIT_AUTHOR_DATE=stamp, GIT_COMMITTER_DATE=stamp)
        out = subprocess.run([GIT, "-C", str(self.path), *args], env=env, input=stdin,
                             capture_output=True, text=True, check=True)
        return out.stdout.strip()

    def commit(self, message, files, days_ago):
        for name in files:
            target = self.path / name
            target.write_text(target.read_text() + "x\n" if target.exists() else "x\n")
            self.git("add", name)
        self.git("commit", "-q", "-m", message, days_ago=days_ago)
        return self.git("rev-parse", "HEAD")

    def merge(self, branch, commits, days_ago):
        self.git("switch", "-q", "-c", branch)
        for message, files in commits:
            if message.startswith("revert-last"):
                self.git("revert", "--no-edit", "HEAD", days_ago=days_ago + 0.5)
            else:
                self.commit(message, files, days_ago + 0.5)
        self.git("switch", "-q", "main")
        self.git("merge", "-q", "--no-ff", branch, "-m", f"Merge pull request #1 from org/{branch}",
                 days_ago=days_ago)


def run(repo, *args):
    return subprocess.run([sys.executable, "-I", str(SCRIPT), "--repo", str(repo), *args],
                          capture_output=True, text=True)


class StabilityTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)

    def known_history(self):
        repo = Repo(Path(self.tmp.name) / "known")
        repo.commit("chore: start", ["README.md"], days_ago=400)
        repo.merge("feat/one", [("feat: one", ["one.txt", "package-lock.json"])], days_ago=30)
        three = repo.commit("feat: add three", ["three.txt"], days_ago=25)
        repo.git("revert", "--no-edit", three, days_ago=20)
        repo.merge("feat/two", [("feat: extra", ["two-extra.txt"]), ("revert-last", []),
                                ("feat: two", ["two.txt"])], days_ago=15)
        repo.commit("revert: drop the old banner", ["banner.txt"], days_ago=12)
        repo.merge("fix/two-bug", [("fix: two", ["two.txt", "package-lock.json"])], days_ago=9)
        repo.merge("fix/lock", [("fix: lock", ["package-lock.json"])], days_ago=6)
        repo.commit("fix: correct a typo in the readme", ["README.md"], days_ago=3)
        return repo, three

    def test_known_history_prints_each_count(self):
        repo, _ = self.known_history()
        proc = run(repo.path, "--base", "main", "--days", "90")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(proc.stdout.strip(),
                         "Stability (90 days, main): 8 integrations · 1 reverted after merge · "
                         "1 rework (12.5%; previous 90 days: no integrations) · 1 in-branch revert · "
                         "1 unresolved revert")

    def test_full_names_each_revert_and_rework_pair(self):
        repo, three = self.known_history()
        proc = run(repo.path, "--base", "main", "--days", "90", "--full")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        out = proc.stdout
        after = out.split("Reverted after merge:")[1].split("\n\n")[0]
        self.assertIn(three[:10], after)
        self.assertIn("revert: drop the old banner", out.split("Unresolved reverts:")[1])
        in_branch = out.split("In-branch reverts:")[1].split("\n\n")[0]
        self.assertIn('Revert "feat: extra"', in_branch)
        rework = out.split("Rework:")[1]
        self.assertIn("fix/two-bug", rework)
        self.assertIn("two.txt", rework)
        self.assertNotIn("fix/lock", rework)

    def test_previous_window_is_compared(self):
        repo = Repo(Path(self.tmp.name) / "previous")
        repo.commit("chore: start", ["README.md"], days_ago=400)
        repo.merge("feat/a", [("feat: a", ["a.txt"])], days_ago=40)
        repo.merge("fix/a", [("fix: a", ["a.txt"])], days_ago=38)
        repo.merge("feat/b", [("feat: b", ["b.txt"])], days_ago=20)
        repo.merge("fix/b", [("fix: b", ["c.txt"])], days_ago=18)
        proc = run(repo.path, "--base", "main", "--days", "30")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("2 integrations", proc.stdout)
        self.assertIn("0 rework (0.0%; previous 30 days 50.0%)", proc.stdout)

    def test_rework_is_not_measured_without_a_fix_signal(self):
        repo = Repo(Path(self.tmp.name) / "nofix")
        repo.commit("chore: start", ["README.md"], days_ago=400)
        repo.merge("feat/a", [("feat: a", ["a.txt"])], days_ago=5)
        repo.merge("feat/b", [("feat: b", ["a.txt"])], days_ago=4)
        proc = run(repo.path, "--base", "main")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("rework not measured (no fix/ branch or fix: subject)", proc.stdout)

    def test_unmeasurable_repositories_exit_2(self):
        empty = Path(self.tmp.name) / "empty"
        empty.mkdir()
        repo = Repo(Path(self.tmp.name) / "origin")
        repo.commit("chore: start", ["README.md"], days_ago=3)
        repo.commit("feat: more", ["a.txt"], days_ago=2)
        shallow = Path(self.tmp.name) / "shallow"
        subprocess.run([GIT, "clone", "-q", "--depth", "1", f"file://{repo.path}", str(shallow)],
                       env=repo.env, check=True, capture_output=True)
        for path, base, reason in [(empty, "main", "not a git repository"),
                                   (repo.path, "trunk", "base branch trunk not found"),
                                   (shallow, "main", "shallow clone")]:
            proc = run(path, "--base", base)
            self.assertEqual(proc.returncode, 2, (path, proc.stdout, proc.stderr))
            self.assertEqual(proc.stdout.strip(), f"Stability: not measured ({reason})")

    def test_default_output_stays_under_the_cap_on_a_realistic_history(self):
        repo = Repo(Path(self.tmp.name) / "volume")
        now = int(time.time())
        lines, mark = [], 0

        def blob_commit(ref, when, message, files, parents):
            nonlocal mark
            mark += 1
            data = message.encode()
            lines.append(f"commit {ref}\nmark :{mark}\n"
                         f"committer Ana <ana@example.com> {when} +0000\n"
                         f"data {len(data)}\n{message}\n")
            if parents:
                lines.append(f"from :{parents[0]}\n")
                for extra in parents[1:]:
                    lines.append(f"merge :{extra}\n")
            for name in files:
                body = f"{name} {mark}\n"
                lines.append(f"M 100644 inline {name}\ndata {len(body)}\n{body}\n")
            return mark

        head = blob_commit("refs/heads/main", now - 400 * DAY, "chore: start", ["README.md"], [])
        for i in range(640):
            when = now - (89 * DAY) + i * 12000
            kind = "fix" if i % 3 == 0 else "feat"
            branch = blob_commit(f"refs/heads/{kind}/b{i}", when - 60, f"{kind}: change {i}",
                                 [f"src/m{i % 40}.txt", "package-lock.json"], [head])
            if i % 25 == 0:
                branch = blob_commit(f"refs/heads/{kind}/b{i}", when - 30,
                                     f"Revert \"{kind}: change {i - 1}\"\n\nThis reverts commit deadbeefcafe{i:04d}.",
                                     [f"src/m{i % 40}.txt"], [branch])
            head = blob_commit("refs/heads/main", when,
                               f"Merge pull request #{i} from org/{kind}/b{i}",
                               [f"src/m{i % 40}.txt", "package-lock.json"], [head, branch])
        repo.git("fast-import", "--quiet", stdin="".join(lines))
        proc = run(repo.path, "--base", "main", "--days", "90")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("640 integrations", proc.stdout)
        self.assertLessEqual(len(proc.stdout.encode()), 8192)


if __name__ == "__main__":
    unittest.main()
