from pathlib import Path
import json
import os
import shutil
import subprocess
import tempfile
import unittest

from signed_commits import sign_commits


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/monorepo/scripts/monorepo.py"
IDENTITY = {"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}
OUTPUT_CAP = 8 * 1024

FIXTURES = {
    "web": {
        "package.json": {"name": "web-root", "private": True, "workspaces": ["packages/*"], "dependencies": {"react": "^18.2.0"}},
        "pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
        "pnpm-workspace.yaml": "packages:\n  - packages/*\n",
        "packages/ui/package.json": {"name": "@org/ui", "version": "1.0.0", "dependencies": {"web-root": "workspace:*"}},
        ".github/workflows/ci.yml": "jobs:\n  t:\n    steps:\n      - run: echo ${{ secrets.NPM_TOKEN }} ${{ secrets['VERCEL_TOKEN'] }} ${{ secrets.GITHUB_TOKEN }}\n",
    },
    "admin": {
        "package.json": {"name": "@org/ui", "version": "2.0.0", "dependencies": {"react": "^19.0.0"}},
        "package-lock.json": "{}",
        "site/package.json": {"name": "admin-site", "private": True},
        "site/pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
    },
    "shop": {
        "package.json": {"name": "shop", "private": True, "packageManager": "yarn@4.5.0", "dependencies": {"react": "^18.2.0"}},
        "yarn.lock": "# yarn\n",
        ".gitlab-ci.yml": "test:\n  script: echo $DEPLOY_KEY\n",
    },
    "gosvc": {
        "go.mod": "module github.com/org/gosvc\n\ngo 1.24\n\nrequire (\n\tgithub.com/pkg/errors v0.9.1\n\tgolang.org/x/text v0.3.0 // indirect\n)\n",
    },
    "api": {
        "pyproject.toml": "[project]\nname = \"Org_API\"\ndependencies = [\"requests>=2.31\", \"pydantic==2.9.0\"]\n\n[build-system]\nrequires = [\"hatchling\"]\nbuild-backend = \"hatchling.build\"\n",
        "uv.lock": "version = 1\n",
    },
    "mobile": {
        "pubspec.yaml": "name: mobile_app # the app\npublish_to: 'none'\n\nenvironment:\n  sdk: ^3.6.0\n\ndependencies:\n  flutter:\n    sdk: flutter\n  http: ^1.2.0\n  core:\n    path: ../core\n\ndev_dependencies:\n  lints:\n    version: ^5.0.0\n",
        "packages/core/pubspec.yaml": "name: org_core\nenvironment:\n  sdk: ^3.6.0\ndependencies:\n  http: ^0.13.0\n",
    },
}


def git(path, *args, check=True):
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    env.update(IDENTITY)
    return subprocess.run(["git", "-C", str(path), *args], text=True, capture_output=True, env=env, check=check)


def snapshot(root):
    out = {}
    for dirpath, _, names in os.walk(root):
        for name in names:
            p = Path(dirpath) / name
            out[str(p.relative_to(root))] = p.read_bytes()
    return out


def make_repo(path, files, remote=""):
    path.mkdir(parents=True)
    git(path, "init", "-q", "-b", "main")
    for rel, content in files.items():
        target = path / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(json.dumps(content) if isinstance(content, dict) else content)
    git(path, "add", "-A")
    git(path, "commit", "-q", "-m", "first")
    (path / "notes.txt").write_text(f"history of {path.name}\n")
    git(path, "add", "notes.txt")
    git(path, "commit", "-q", "-m", "second")
    git(path, "tag", "v1.0.0")
    if remote:
        git(path, "remote", "add", "origin", remote)


class MonorepoPlanTest(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.base = Path(d.name)
        self.repos = {}
        for name, files in FIXTURES.items():
            folder = self.base / ("my web" if name == "web" else name)
            make_repo(folder, files, "https://user:s3cret@github.com/org/gosvc.git" if name == "gosvc" else "")
            self.repos[name] = folder

    def run_script(self, *args):
        return subprocess.run(["python3", "-I", str(SCRIPT), *args], text=True, capture_output=True)

    def repo_args(self, dests=None):
        dests = dests or {}
        args = []
        for name, folder in self.repos.items():
            args += ["--repo", f"{folder}={dests.get(name, 'apps/' + name)}"]
        return args

    def plan_json(self, *extra):
        result = self.run_script("plan", *self.repo_args(), "--json", *extra)
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def test_inventory_of_six_ecosystems_writes_nothing(self):
        before = {name: (snapshot(folder), git(folder, "for-each-ref").stdout) for name, folder in self.repos.items()}
        (self.repos["admin"] / "draft.txt").write_text("wip\n")
        before["admin"] = (snapshot(self.repos["admin"]), before["admin"][1])
        report = self.plan_json()
        after = {name: (snapshot(folder), git(folder, "for-each-ref").stdout) for name, folder in self.repos.items()}
        self.assertEqual(after, before)
        repos = {r["name"]: r for r in report["repos"]}
        self.assertEqual({n: r["ecosystems"] for n, r in repos.items()}, {
            "web": ["pnpm"], "admin": ["npm", "pnpm"], "shop": ["yarn"], "gosvc": ["go"], "api": ["uv"], "mobile": ["dart", "flutter"]})
        self.assertTrue(repos["web"]["workspace"])
        self.assertEqual(repos["admin"]["uncommitted"], 1)
        self.assertEqual(repos["web"]["tags"], ["v1.0.0"])
        self.assertEqual(repos["web"]["ci"]["secret_names"], ["NPM_TOKEN", "VERCEL_TOKEN"])
        self.assertEqual(repos["shop"]["ci"]["gitlab"], [".gitlab-ci.yml"])
        self.assertEqual(repos["gosvc"]["remote"], "https://github.com/org/gosvc.git")
        self.assertNotIn("s3cret", json.dumps(report))
        self.assertEqual(repos["gosvc"]["packages"][0]["deps"], {"github.com/pkg/errors": "v0.9.1"})
        publishes = {p["name"]: p["publishes"] for r in report["repos"] for p in r["packages"]}
        self.assertEqual(publishes, {"web-root": "", "@org/ui": "npm", "admin-site": "", "shop": "", "github.com/org/gosvc": "Go module path",
                                     "org-api": "PyPI", "mobile_app": "", "org_core": "pub.dev"})

    def test_collisions_between_repositories(self):
        shared = self.plan_json()["across"]
        self.assertEqual(shared["package_names"], [{"registry": "npm", "name": "@org/ui", "repos": ["admin", "web"]}])
        self.assertEqual(shared["tags"], ["v1.0.0"])
        ranges = {c["name"]: c["specs"] for c in shared["dependency_ranges"]}
        self.assertEqual(ranges, {"react": {"admin": ["^19.0.0"], "shop": ["^18.2.0"], "web": ["^18.2.0"]}})

    def test_viability_asks_what_files_cannot_show(self):
        viability = self.plan_json()["viability"]
        self.assertTrue(viability["same_writers"].startswith("ask the user"))
        self.assertTrue(viability["path_deploys"].startswith("ask the user"))
        self.assertIn("web 1", viability["path_deploys"])
        self.assertTrue(viability["no_publication_contract"].startswith("fails"))
        self.assertIn("not decided", viability["verdict"])
        for name in ("web", "admin", "gosvc", "api", "mobile"):
            shutil.rmtree(self.repos.pop(name))
        clean = self.plan_json()["viability"]
        self.assertTrue(clean["no_publication_contract"].startswith("no publication signal"))

    def run_commands(self, report, target, scratch):
        script = "set -euo pipefail\n" + "\n".join(report["commands"][1:]) + "\n"
        env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        env.update(IDENTITY, MONO=str(target), SCRATCH=str(scratch))
        return subprocess.run(["bash", "-c", script], text=True, capture_output=True, env=env)

    def new_target(self):
        target = self.base / "mono repo"
        target.mkdir()
        git(target, "init", "-q", "-b", "main")
        git(target, "commit", "-q", "--allow-empty", "-m", "start")
        return target

    def test_keep_commands_import_history_with_prefixed_tags(self):
        if not shutil.which("git-filter-repo"):
            self.skipTest("git-filter-repo is not installed; keep walk skipped")
        target, scratch = self.new_target(), self.base / "scratch"
        report = self.plan_json("--history", "keep", "--target", str(target), "--scratch", str(scratch))
        self.assertIn('MONO=', report["commands"][0])
        result = self.run_commands(report, target, scratch)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        log = git(target, "log", "--follow", "--format=%s", "--", "apps/gosvc/notes.txt").stdout.split()
        self.assertEqual(log, ["second"])
        tags = git(target, "tag").stdout.split()
        self.assertEqual(sorted(tags), sorted(f"{n}-v1.0.0" for n in FIXTURES))
        self.assertTrue((target / "apps/web/packages/ui/package.json").exists())

    def test_copy_commands_extract_tree_and_print_provenance(self):
        target = self.new_target()
        report = self.plan_json("--history", "copy", "--target", str(target))
        result = self.run_commands(report, target, self.base)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        for name, folder in self.repos.items():
            tracked = sorted(git(folder, "ls-files").stdout.split("\n")[:-1])
            copied = sorted(str(p.relative_to(target / "apps" / name)) for p in (target / "apps" / name).rglob("*") if p.is_file())
            self.assertEqual(copied, tracked)
        commit = git(self.repos["gosvc"], "rev-parse", "HEAD").stdout.strip()
        self.assertIn(f"- `apps/gosvc`: copied from https://github.com/org/gosvc.git at {commit}", "\n".join(report["provenance"]))

    def test_default_output_fits_the_cap_at_realistic_volume(self):
        for name, folder in self.repos.items():
            head = git(folder, "rev-parse", "HEAD").stdout.strip()
            refs = "".join(f"create refs/tags/{name}/v{i}.0.0 {head}\n" for i in range(300))
            refs += "".join(f"create refs/heads/feature/{name}-{i} {head}\n" for i in range(40))
            subprocess.run(["git", "-C", str(folder), "update-ref", "--stdin"], input=refs, text=True, check=True)
        out = self.base / "full.json"
        for history in ("keep", "copy"):
            result = self.run_script("plan", *self.repo_args(), "--history", history, "--target", str(self.base / "mono"),
                                     "--scratch", str(self.base / "scratch"), "--out", str(out))
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertLessEqual(len(result.stdout.encode()), OUTPUT_CAP, result.stdout)
            self.assertIn("other branches 40", result.stdout)
            full = json.loads(out.read_text())
            self.assertEqual(len(full["repos"][0]["tags"]), 301)
            self.assertEqual(len(full["repos"][0]["other_branches"]), 40)

    def test_bad_destinations_are_refused(self):
        folder = str(self.repos["admin"])
        cases = {"../out": "destination must be", "-x": "destination must be", "a/.git": "destination must be"}
        for dest, message in cases.items():
            result = self.run_script("plan", "--repo", f"{folder}={dest}")
            self.assertEqual(result.returncode, 1, dest)
            self.assertIn(message, result.stderr)
        same = self.run_script("plan", "--repo", f"{folder}=apps/x", "--repo", f"{self.repos['shop']}=packages/x")
        self.assertIn("same name", same.stderr)
        nested = self.run_script("plan", "--repo", f"{folder}=apps", "--repo", f"{self.repos['shop']}=apps/shop")
        self.assertIn("overlap", nested.stderr)
        default = self.run_script("plan", "--repo", str(self.repos["web"]))
        self.assertEqual(default.returncode, 1)
        self.assertIn("destination must be", default.stderr)


class HostileOriginTest(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.base = Path(os.path.realpath(d.name))

    def run_script(self, *args):
        return subprocess.run(["python3", "-I", str(SCRIPT), *args], text=True, capture_output=True)

    def origin(self, name, files, remote=""):
        folder = self.base / name
        make_repo(folder, files, remote)
        return folder

    def test_a_base_branch_that_reads_as_an_option_is_refused(self):
        upstream = self.origin("up", {"a.txt": "a\n"})
        branch = "--upload-pack=touch${IFS}PWNED;git-upload-pack"
        git(upstream, "update-ref", f"refs/heads/{branch}", "HEAD")
        git(upstream, "symbolic-ref", "HEAD", f"refs/heads/{branch}")
        subprocess.run(["git", "clone", "-q", str(upstream), str(self.base / "o")], check=True, capture_output=True)
        result = self.run_script("plan", "--repo", f"{self.base / 'o'}=apps/o", "--history", "keep")
        self.assertEqual(result.returncode, 1, result.stdout)
        self.assertIn("base branch", result.stderr)

    def test_inventory_reads_the_base_commit_not_the_checkout(self):
        outside = self.base / "outside.yaml"
        outside.write_text("name: TOPSECRET-OUTSIDE-VALUE\n")
        folder = self.origin("r", {"package.json": {"name": "on-main", "private": True}})
        os.symlink(outside, folder / "pubspec.yaml")
        sign_commits(self, lambda *args: git(folder, *args))
        git(folder, "add", "pubspec.yaml")
        git(folder, "commit", "-q", "-m", "link")
        git(folder, "checkout", "-q", "-b", "feature")
        (folder / "x").mkdir()
        (folder / "x/package.json").write_text(json.dumps({"name": "feature-only"}))
        git(folder, "add", "x/package.json")
        git(folder, "commit", "-q", "-m", "feature")
        result = self.run_script("plan", "--repo", f"{folder}=apps/r", "--json")
        self.assertEqual(result.returncode, 0, result.stderr)
        report = json.loads(result.stdout)
        names = [p["name"] for p in report["repos"][0]["packages"]]
        self.assertEqual(names, ["on-main"])
        self.assertNotIn("TOPSECRET", result.stdout)
        self.assertRegex(report["repos"][0]["commit_date"], r"^\d{4}-\d{2}-\d{2}$", "a signature that git log prints")
        self.assertTrue(any("checked-out" in w for w in report["repos"][0]["warnings"]), report["repos"][0]["warnings"])

    def test_origin_text_cannot_add_lines_and_secrets_in_urls_are_dropped(self):
        a = self.origin("a", {"package.json": {"name": "a\ngit push --force origin main", "dependencies": {"lib": "git+https://bob:FAKE_TOKEN_123@example.com/o/lib.git"}}})
        b = self.origin("b", {"package.json": {"name": "b", "dependencies": {"lib": "^1.0.0"}}},
                        "https://user:p@ss@example.com/o/b.git?view=QUERY_VALUE_456")
        result = self.run_script("plan", "--repo", f"{a}=apps/a", "--repo", f"{b}=apps/b", "--history", "copy")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertFalse(any(line.lstrip().startswith("git push") for line in result.stdout.splitlines()), result.stdout)
        for fragment in ("FAKE_TOKEN", "bob", "ss@", "QUERY_VALUE"):
            self.assertNotIn(fragment, result.stdout)
        self.assertIn("https://example.com/o/b.git", result.stdout)

    def test_unpushed_base_commits_are_warned(self):
        upstream = self.origin("up", {"a.txt": "a\n"})
        subprocess.run(["git", "clone", "-q", str(upstream), str(self.base / "o")], check=True, capture_output=True)
        (self.base / "o/b.txt").write_text("b\n")
        git(self.base / "o", "add", "b.txt")
        git(self.base / "o", "commit", "-q", "-m", "local only")
        result = self.run_script("plan", "--repo", f"{self.base / 'o'}=apps/o")
        self.assertIn("ahead of origin/main", result.stdout)

    def test_names_that_collide_after_the_prefix_or_by_case_are_refused(self):
        api = self.origin("api", {"a.txt": "a\n"})
        git(api, "tag", "v2-1.0")
        api_v2 = self.origin("api-v2", {"b.txt": "b\n"})
        git(api_v2, "tag", "1.0")
        result = self.run_script("plan", "--repo", f"{api}=apps/api", "--repo", f"{api_v2}=apps/api-v2", "--history", "keep")
        self.assertEqual(result.returncode, 1, result.stdout)
        self.assertIn("api-v2-1.0", result.stderr)
        cased = self.run_script("plan", "--repo", f"{api}=apps/Web", "--repo", f"{api_v2}=apps/web")
        self.assertEqual(cased.returncode, 1, cased.stdout)

    def test_target_and_out_inside_an_origin_are_refused_through_a_symlink(self):
        folder = self.origin("r", {"a.txt": "a\n"})
        link = self.base / "link"
        os.symlink(folder, link)
        target = self.run_script("plan", "--repo", f"{folder}=apps/r", "--target", str(link / "sub"))
        self.assertEqual(target.returncode, 1, target.stdout)
        out = self.run_script("plan", "--repo", f"{folder}=apps/r", "--out", str(link / "plan.json"))
        self.assertEqual(out.returncode, 1, out.stdout)
        self.assertFalse((folder / "plan.json").exists())

    def test_c1_and_bidi_controls_cannot_split_or_reorder_summary_lines(self):
        a = self.origin("a", {"package.json": {"name": "a\u0085git push --force origin main\u202e"}})
        result = self.run_script("plan", "--repo", f"{a}=apps/a")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertFalse(any(line.lstrip().startswith("git push") for line in result.stdout.splitlines()), result.stdout)
        self.assertNotIn("\u202e", result.stdout)

    def test_a_lockfile_over_the_read_limit_still_names_the_manager(self):
        big = self.origin("big", {"package.json": {"name": "big"}, "pnpm-lock.yaml": "x" * (1 << 20 + 1)})
        result = self.run_script("plan", "--repo", f"{big}=apps/big", "--json")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout)["repos"][0]["ecosystems"], ["pnpm"])

    def test_import_loss_warnings_survive_the_cap_and_reach_the_json(self):
        folder = self.origin("cp", {".gitattributes": "x export-ignore\n", "x": "x\n"})
        git(folder, "switch", "-q", "-c", "feature")
        (folder / "u").write_text("u\n")
        (folder / "v").write_text("v\n")
        out = self.base / "plan.json"
        result = self.run_script("plan", "--repo", f"{folder}=apps/cp", "--history", "copy", "--out", str(out))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("export-ignore", result.stdout)
        self.assertTrue(any("export-ignore" in w for w in json.loads(out.read_text())["repos"][0]["warnings"]))

    def test_json_output_escapes_c1_and_bidi_controls(self):
        a = self.origin("a", {"package.json": {"name": "a\u0085git push --force origin main\u202e"}})
        out = self.base / "plan.json"
        result = self.run_script("plan", "--repo", f"{a}=apps/a", "--json", "--out", str(out))
        self.assertEqual(result.returncode, 0, result.stderr)
        for text in (result.stdout, out.read_text(encoding="utf-8")):
            self.assertFalse(any(line.lstrip().startswith("git push") for line in text.splitlines()), text)
            self.assertNotIn("\u202e", text)

    def test_files_over_the_read_limit_are_named_not_read_as_empty(self):
        over = "x" * ((1 << 20) + 1)
        big = self.origin("big", {"go.mod": "module example.com/big\n// " + over + "\n",
                                  ".gitattributes": "*.bin filter=lfs\n#" + over + "\n",
                                  ".github/workflows/ci.yml": "k: ${{ secrets.DEPLOY_KEY }}\n#" + over + "\n"})
        result = self.run_script("plan", "--repo", f"{big}=apps/big", "--json")
        self.assertEqual(result.returncode, 0, result.stderr)
        repo = json.loads(result.stdout)["repos"][0]
        self.assertEqual(repo["packages"], [])
        unread = [w for w in repo["warnings"] if "not read" in w]
        self.assertEqual(len(unread), 1, repo["warnings"])
        for rel in (".gitattributes", ".github/workflows/ci.yml", "go.mod"):
            self.assertIn(rel, unread[0])


if __name__ == "__main__":
    unittest.main()
