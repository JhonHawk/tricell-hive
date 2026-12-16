from pathlib import Path
import json
import os
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/jetbrains-inspect/scripts/jetbrains_inspect.py"
sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder

GIT = shutil.which("git")
SUMMARY_CAP = 8 * 1024

# Stands in for the IDE's inspect.sh: records what it was given and what the clone held,
# then writes the findings its fake.json names into the output folder, or hangs.
FAKE_INSPECT = """#!{python}
import json, os, signal, subprocess, sys, time
from pathlib import Path
here = Path(__file__).resolve().parent
spec = json.loads((here / "fake.json").read_text())
if spec.get("ignore_term"):
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
clone, out = Path(sys.argv[1]), Path(sys.argv[3])
props = {{key: value for key, value in os.environ.items() if key.endswith("_PROPERTIES")}}
config = {{}}
for value in props.values():
    for line in Path(value).read_text().splitlines():
        key, _, path = line.partition("=")
        config[key] = path
record = {{
    "argv": sys.argv[1:], "pid": os.getpid(), "properties": props, "paths": config,
    "config_files": sorted(p.name for p in Path(config.get("idea.config.path", "/nonexistent")).glob("*")),
    "clone_files": sorted(str(p.relative_to(clone)) for p in clone.rglob("*")
                          if ".git" not in p.relative_to(clone).parts),
    "profile": Path(sys.argv[2]).read_text() if sys.argv[2].endswith(".xml") else None,
    "clone_diff": subprocess.run(["git", "-C", str(clone), "diff", "--name-only"],
                                 capture_output=True, text=True).stdout.split(),
    "log_ok": subprocess.run(["git", "-C", str(clone), "log", "--oneline"],
                             capture_output=True).returncode == 0,
}}
with open(here / "calls.jsonl", "a") as log:
    log.write(json.dumps(record) + "\\n")
if spec.get("git_write"):
    for args in (["add", "-A"], ["commit", "-q", "-m", "ide"], ["gc", "-q", "--prune=now"]):
        subprocess.run(["git", "-C", sys.argv[1], *args], capture_output=True,
                       env=dict(os.environ, GIT_AUTHOR_NAME="I", GIT_AUTHOR_EMAIL="i@example.com",
                                GIT_COMMITTER_NAME="I", GIT_COMMITTER_EMAIL="i@example.com"))
for name in spec.get("create", []):
    (clone / name).parent.mkdir(parents=True, exist_ok=True)
    (clone / name).write_text("generated\\n")
if spec.get("hang"):
    child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(600)"])
    with open(here / "calls.jsonl", "a") as log:
        log.write(json.dumps({{"child": child.pid}}) + "\\n")
    time.sleep(600)
for inspection, problems in spec.get("findings", {{}}).items():
    (out / (inspection + ".json")).write_text(json.dumps({{"version": "3", "problems": [
        {{"file": "$PROJECT_DIR$/" + p["file"], "line": p["line"],
          "description": p.get("description", "Problem <code>#ref</code> found #loc"),
          "highlighted_element": p.get("element", "x"),
          "problem_class": {{"id": inspection, "name": inspection, "severity": p.get("severity", "WARNING")}}}}
        for p in problems]}}))
(out / ".descriptions.json").write_text("{{}}")
sys.exit(spec.get("exit", 0))
"""


def problem(file, line, severity="WARNING", description=None):
    item = {"file": file, "line": line, "severity": severity}
    if description:
        item["description"] = description
    return item


class Ide:
    def __init__(self, apps, name, code, env_base, data_dir, findings=None, **behavior):
        self.app = apps / f"{name}.app"
        self.bin = self.app / "Contents" / "bin"
        self.bin.mkdir(parents=True)
        (self.app / "Contents" / "Resources").mkdir()
        (self.app / "Contents" / "Resources" / "product-info.json").write_text(json.dumps({
            "name": name, "version": "2026.3.1", "productCode": code,
            "envVarBaseName": env_base, "dataDirectoryName": data_dir}))
        inspect = self.bin / "inspect.sh"
        inspect.write_text(FAKE_INSPECT.format(python=sys.executable))
        inspect.chmod(0o755)
        (self.bin / "fake.json").write_text(json.dumps({"findings": findings or {}, **behavior}))

    def calls(self):
        log = self.bin / "calls.jsonl"
        if not log.exists():
            return []
        return [json.loads(line) for line in log.read_text().splitlines()]


class Repo:
    def __init__(self, path):
        self.path = Path(path)
        self.path.mkdir(parents=True)
        self.git("init", "-q", "-b", "main")

    def git(self, *args):
        return subprocess.run([GIT, "-C", str(self.path), *args], env=git_env(), capture_output=True,
                              text=True, check=True).stdout

    def write(self, name, text="x\n"):
        target = self.path / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def commit(self, *names):
        for name in names:
            self.write(name)
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "start")

    def state(self):
        index = (self.path / ".git" / "index").read_bytes() if (self.path / ".git").is_dir() else b""
        return self.git("status", "--porcelain", "--untracked-files=all"), index


def git_env():
    return dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
                GIT_AUTHOR_NAME="Ana", GIT_AUTHOR_EMAIL="ana@example.com",
                GIT_COMMITTER_NAME="Ana", GIT_COMMITTER_EMAIL="ana@example.com")


ON_MACOS = unittest.skipUnless(sys.platform == "darwin", "the run command needs macOS and cp -c")


class JetBrainsInspectTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(os.path.realpath(tmp.name))
        self.apps = self.root / "apps"
        self.apps.mkdir()
        self.home = self.root / "home"
        self.user_config = self.home / "Library/Application Support/JetBrains/WebStorm2026.3"
        self.user_config.mkdir(parents=True)
        (self.user_config / "webstorm.key").write_text("licence")
        self.temp = self.root / "temp"
        self.temp.mkdir()
        self.env = dict(git_env(), HOME=str(self.home), TMPDIR=str(self.temp))

    def webstorm(self, findings=None, **behavior):
        return Ide(self.apps, "WebStorm", "WS", "WEBIDE", "WebStorm2026.3", findings, **behavior)

    def goland(self, findings=None, **behavior):
        return Ide(self.apps, "GoLand", "GO", "GOLAND", "GoLand2026.3", findings, **behavior)

    def repo(self, name="repo"):
        repo = Repo(self.root / name)
        repo.commit("src/app.ts", "tools/main.go", "README.md")
        return repo

    def script(self, *args, timeout=60):
        return subprocess.run([sys.executable, "-I", str(SCRIPT), *args, "--apps-dir", str(self.apps)],
                              capture_output=True, text=True, env=self.env, timeout=timeout)

    def run_on(self, repo, *args):
        return self.script("run", "--repo", str(repo.path), *args)

    def report_dir(self, out):
        last = out.stdout.strip().splitlines()[-1]
        self.assertTrue(last.startswith("Full report: "), out.stdout)
        return Path(last[len("Full report: "):])

    def assert_only_report_left(self):
        left = [p.name for p in self.temp.iterdir()]
        self.assertTrue(all(name.startswith("jetbrains-inspect-report-") for name in left), left)

    def test_ides_lists_each_ide_that_has_inspect(self):
        self.webstorm()
        self.goland()
        (self.apps / "Notes.app" / "Contents").mkdir(parents=True)
        no_inspect = Ide(self.apps, "Android Studio", "AI", "STUDIO", "AndroidStudio2026.2")
        (no_inspect.bin / "inspect.sh").unlink()

        out = self.script("ides")

        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertEqual(out.stdout.splitlines(), [
            "GoLand 2026.3.1 · GO · Go",
            "WebStorm 2026.3.1 · WS · TypeScript, JavaScript"])

    def test_ides_without_any_ide_exits_1_with_one_line(self):
        out = self.script("ides")

        self.assertEqual(out.returncode, 1)
        self.assertEqual(len(out.stdout.splitlines()), 1)
        self.assertIn("No JetBrains IDE", out.stdout)

    @ON_MACOS
    def test_run_inspects_changes_with_one_run_per_ide_on_an_isolated_clone(self):
        webstorm = self.webstorm({"JSUnusedLocalSymbols": [problem("src/app.ts", 3),
                                                           problem("src/new/widget.ts", 1)]})
        goland = self.goland({"GoUnusedVariable": [problem("tools/main.go", 7)],
                              "JSUnusedLocalSymbols": [problem("src/app.ts", 3)]})
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")
        repo.write("tools/main.go", "changed\n")
        repo.write("src/new/widget.ts")
        before = repo.state()

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        [ws_call], [go_call] = webstorm.calls(), goland.calls()
        self.assertEqual(ws_call["argv"][3:], ["-changes", "-format", "json", "-v0"])
        clone = ws_call["argv"][0]
        self.assertTrue(clone.startswith(str(self.temp)))
        self.assertIn("src/new/widget.ts", ws_call["clone_diff"])
        self.assertEqual(list(ws_call["properties"]), ["WEBIDE_PROPERTIES"])
        self.assertEqual(list(go_call["properties"]), ["GOLAND_PROPERTIES"])
        paths = ws_call["paths"]
        self.assertEqual(sorted(paths), ["idea.config.path", "idea.log.path", "idea.plugins.path",
                                         "idea.system.path"])
        self.assertTrue(all(value.startswith(str(self.temp)) for value in paths.values()), paths)
        self.assertIn("webstorm.key", ws_call["config_files"])
        self.assertEqual(repo.state(), before)
        self.assertFalse((repo.path / ".idea").exists())
        self.assertEqual(sorted(p.name for p in self.user_config.iterdir()), ["webstorm.key"])
        self.assert_only_report_left()
        lines = out.stdout.splitlines()
        self.assertIn("  src/app.ts:3 — Problem x found", lines)
        self.assertIn("  src/new/widget.ts:1 — Problem x found", lines)
        self.assertIn("  tools/main.go:7 — Problem x found", lines)
        self.assertEqual(sum("src/app.ts:3" in line for line in lines), 1)
        self.assertTrue((self.report_dir(out) / "findings.txt").is_file())

    @ON_MACOS
    def test_ide_option_forces_one_ide_for_the_whole_scope(self):
        webstorm = self.webstorm()
        goland = self.goland({"JSUnusedLocalSymbols": [problem("src/app.ts", 3)]})
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo, "--ide", "go")

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertEqual(webstorm.calls(), [])
        self.assertEqual(len(goland.calls()), 1)
        self.assertIn("  src/app.ts:3 — Problem x found", out.stdout.splitlines())

    @ON_MACOS
    def test_path_inspects_the_folder_in_the_clone(self):
        webstorm = self.webstorm()
        repo = self.repo()

        out = self.run_on(repo, "--path", "src")

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        [call] = webstorm.calls()
        self.assertEqual(call["argv"][3:5], ["-d", call["argv"][0] + "/src"])

    @ON_MACOS
    def test_path_outside_the_repository_is_refused(self):
        webstorm = self.webstorm()
        repo = self.repo()

        out = self.run_on(repo, "--path", "../")

        self.assertEqual(out.returncode, 2)
        self.assertEqual(webstorm.calls(), [])

    @ON_MACOS
    def test_clone_leaves_out_env_files_and_support_secrets(self):
        webstorm = self.webstorm()
        repo = self.repo()
        repo.write(".env", "TOKEN=1\n")
        repo.write("apps/web/.env.local", "TOKEN=2\n")
        repo.write("_support/secrets/api.key", "3\n")
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        files = webstorm.calls()[0]["clone_files"]
        self.assertIn("src/app.ts", files)
        self.assertFalse([f for f in files if f.endswith((".env", ".env.local")) or "secrets" in f], files)
        self.assertTrue((repo.path / "_support/secrets/api.key").exists())
        self.assertTrue((repo.path / ".env").exists())

    @ON_MACOS
    def test_worktree_clone_keeps_git_writes_out_of_the_original(self):
        webstorm = self.webstorm(git_write=True)
        main = self.repo("main")
        worktree = self.root / "feature"
        main.git("worktree", "add", "-q", "-b", "feature", str(worktree))
        (main.path / ".git" / "worktrees" / "feature" / "refs").mkdir(exist_ok=True)
        (worktree / "src" / "fresh.ts").write_text("x\n")
        before = subprocess.run([GIT, "-C", str(worktree), "status", "--porcelain"], env=git_env(),
                                capture_output=True, text=True).stdout
        shared = main.path / ".git"
        shared_before = sorted(str(p.relative_to(shared)) for p in shared.rglob("*")
                               if not str(p.relative_to(shared)).startswith("worktrees/"))
        refs_before = main.git("for-each-ref")

        out = self.script("run", "--repo", str(worktree))

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertEqual(webstorm.calls()[0]["clone_diff"], ["src/fresh.ts"])
        after = subprocess.run([GIT, "-C", str(worktree), "status", "--porcelain"], env=git_env(),
                               capture_output=True, text=True).stdout
        self.assertEqual(after, before)
        self.assertEqual(main.git("for-each-ref"), refs_before)
        self.assertEqual(sorted(str(p.relative_to(shared)) for p in shared.rglob("*")
                                if not str(p.relative_to(shared)).startswith("worktrees/")), shared_before)

    @ON_MACOS
    def test_worktree_of_a_shallow_clone_keeps_its_history_readable(self):
        webstorm = self.webstorm()
        source = self.repo("source")
        source.write("src/app.ts", "second\n")
        source.git("commit", "-q", "-am", "second")
        main = self.root / "shallow"
        subprocess.run([GIT, "clone", "-q", "--depth", "1", f"file://{source.path}", str(main)],
                       env=git_env(), check=True)
        worktree = self.root / "shallow-feature"
        subprocess.run([GIT, "-C", str(main), "worktree", "add", "-q", "-b", "feature", str(worktree)],
                       env=git_env(), check=True)
        (worktree / "src" / "app.ts").write_text("changed\n")

        out = self.script("run", "--repo", str(worktree))

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        [call] = webstorm.calls()
        self.assertTrue(call["log_ok"])
        self.assertEqual(call["clone_diff"], ["src/app.ts"])

    @ON_MACOS
    def test_own_profile_drops_grammar_and_project_profile_keeps_it(self):
        findings = {"GrazieInspection": [problem("src/app.ts", 1, "TYPO")],
                    "SpellCheckingInspection": [problem("src/app.ts", 2, "TYPO")],
                    "JSUnusedLocalSymbols": [problem("src/app.ts", 3)]}
        webstorm = self.webstorm(findings)
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")

        own = self.run_on(repo)
        repo.write(".idea/inspectionProfiles/Project_Default.xml", "<component/>\n")
        project = self.run_on(repo)

        self.assertEqual(own.returncode, 0, own.stdout + own.stderr)
        self.assertEqual(project.returncode, 0, project.stdout + project.stderr)
        own_call, project_call = webstorm.calls()
        self.assertTrue(own_call["argv"][1].endswith(".xml"), own_call["argv"])
        self.assertIn("GrazieInspection", own_call["profile"])
        self.assertEqual(project_call["argv"][1], "-e")
        self.assertNotIn("src/app.ts:1 ", own.stdout)
        self.assertNotIn("src/app.ts:2 ", own.stdout)
        self.assertIn("src/app.ts:3 ", own.stdout)
        self.assertIn("src/app.ts:1 ", project.stdout)
        self.assertIn("src/app.ts:2 ", project.stdout)

    @ON_MACOS
    def test_summary_drops_duplicated_code_in_tests_and_repeated_findings(self):
        self.webstorm({"DuplicatedCode": [problem("src/app.test.ts", 4), problem("src/__tests__/a.ts", 5),
                                          problem("src/app.ts", 6)],
                       "JSUnusedLocalSymbols": [problem("src/app.ts", 9), problem("src/app.ts", 9)]})
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        lines = out.stdout.splitlines()
        self.assertFalse([line for line in lines if "app.test.ts:" in line or "__tests__/a.ts:" in line])
        self.assertIn("  src/app.ts:6 — Problem x found", lines)
        self.assertEqual(lines.count("  src/app.ts:9 — Problem x found"), 1)

    @ON_MACOS
    def test_findings_in_files_git_ignores_are_left_out_and_counted(self):
        self.webstorm({"JSUnusedGlobalSymbols": [
            problem("src/app.ts", 2), problem("src/new.ts", 3), problem("dist/bundle.js", 4),
            problem("node_modules/lib/index.js", 5)]})
        repo = self.repo()
        repo.write(".gitignore", "dist/\nnode_modules/\n")
        repo.git("add", ".gitignore")
        repo.git("commit", "-q", "-m", "ignore")
        repo.write("src/new.ts")
        repo.write("dist/bundle.js")
        repo.write("node_modules/lib/index.js")

        out = self.run_on(repo, "--path", ".")

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        lines = out.stdout.splitlines()
        self.assertIn("  src/app.ts:2 — Problem x found", lines)
        self.assertIn("  src/new.ts:3 — Problem x found", lines)
        self.assertFalse([line for line in lines if "dist/" in line or "node_modules/" in line])
        self.assertIn("left out by filter: 2 in files Git ignores", out.stdout)
        findings = (self.report_dir(out) / "findings.txt").read_text()
        self.assertNotIn("dist/bundle.js", findings)
        self.assertIn("src/new.ts", findings)

    @ON_MACOS
    def test_findings_git_does_not_list_as_ignored_are_kept(self):
        self.webstorm({"JSUnusedGlobalSymbols": [
            problem("vendor/lib/a.ts", 1), problem("src", 2), problem("$MODULE_DIR$/src/Main.kt", 3),
            problem("dist/bundle.js", 4)]})
        repo = self.repo()
        repo.write(".gitignore", "dist/\n")
        repo.git("add", ".gitignore")
        repo.git("commit", "-q", "-m", "ignore")
        nested = Repo(repo.path / "vendor" / "lib")
        nested.commit("a.ts")
        repo.write("dist/bundle.js")

        out = self.run_on(repo, "--path", ".")

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        lines = out.stdout.splitlines()
        self.assertIn("  vendor/lib/a.ts:1 — Problem x found", lines)
        self.assertIn("  src:2 — Problem x found", lines)
        self.assertIn("  $MODULE_DIR$/src/Main.kt:3 — Problem x found", lines)
        self.assertIn("left out by filter: 1 in files Git ignores", out.stdout)

    @ON_MACOS
    def test_findings_in_ignored_output_the_run_creates_are_left_out(self):
        self.webstorm({"JSUnusedGlobalSymbols": [problem("src/app.ts", 2), problem("out/gen.js", 3)]},
                      create=["out/gen.js"])
        repo = self.repo()
        repo.write(".gitignore", "out/\n")
        repo.git("add", ".gitignore")
        repo.git("commit", "-q", "-m", "ignore")

        out = self.run_on(repo, "--path", ".")

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertNotIn("out/gen.js", out.stdout)
        self.assertIn("left out by filter: 1 in files Git ignores", out.stdout)

    @ON_MACOS
    def test_description_html_is_stripped(self):
        self.webstorm({"JSUnresolvedReference": [problem(
            "src/app.ts", 2, "ERROR", "Unresolved <code>#ref</code> &amp; <b>more</b> #loc")]})
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo)

        self.assertIn("  src/app.ts:2 — Unresolved x & more", out.stdout.splitlines())

    @ON_MACOS
    def test_open_ide_does_not_stop_the_run(self):
        webstorm = self.webstorm()
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")
        ide_args = str(webstorm.app / "Contents" / "MacOS" / "webstorm")
        running = subprocess.Popen(["/bin/bash", "-c", 'exec -a "$0" /bin/sleep 30', ide_args])
        self.addCleanup(running.wait)
        self.addCleanup(running.kill)

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout)
        self.assertEqual(len(webstorm.calls()), 1)
        self.assertNotIn("Refused", out.stdout)

    @ON_MACOS
    def test_technology_without_installed_ide_is_refused(self):
        webstorm = self.webstorm()
        repo = self.repo()
        repo.write("scripts/tool.py")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 2, out.stdout)
        self.assertIn("PyCharm", out.stdout)
        self.assertEqual(webstorm.calls(), [])

    @ON_MACOS
    def test_folder_that_is_not_a_repository_is_refused(self):
        self.webstorm()
        plain = self.root / "plain"
        plain.mkdir()

        out = self.script("run", "--repo", str(plain))

        self.assertEqual(out.returncode, 2)
        self.assertEqual(len(out.stdout.splitlines()), 1)

    @ON_MACOS
    def test_failed_ide_run_exits_1_and_cleans_up(self):
        self.webstorm(exit=3)
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 1)
        self.assertIn("exited with code 3", out.stdout)
        self.assert_only_report_left()

    @ON_MACOS
    def test_sigterm_stops_the_ide_group_and_deletes_the_temporary_folders(self):
        webstorm = self.webstorm(hang=True)
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")
        before = repo.state()
        process = subprocess.Popen([sys.executable, "-I", str(SCRIPT), "run", "--repo", str(repo.path),
                                    "--apps-dir", str(self.apps)],
                                   stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.env)
        self.addCleanup(lambda: process.poll() is None and process.kill())
        deadline = time.monotonic() + 30
        while len(webstorm.calls()) < 2 and time.monotonic() < deadline:
            time.sleep(0.1)
        calls = webstorm.calls()
        self.assertEqual(len(calls), 2, calls)

        process.send_signal(signal.SIGTERM)
        stdout, _ = process.communicate(timeout=30)

        self.assertEqual(process.returncode, 1, stdout)
        self.assertIn("Interrupted by SIGTERM", stdout)
        for pid in (calls[0]["pid"], calls[1]["child"]):
            with self.assertRaises(ProcessLookupError):
                os.kill(pid, 0)
        self.assert_only_report_left()
        self.assertEqual(repo.state(), before)

    @ON_MACOS
    def test_second_signal_during_the_stop_still_kills_the_ide(self):
        webstorm = self.webstorm(hang=True, ignore_term=True)
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")
        process = subprocess.Popen([sys.executable, "-I", str(SCRIPT), "run", "--repo", str(repo.path),
                                    "--apps-dir", str(self.apps)],
                                   stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.env)
        self.addCleanup(lambda: process.poll() is None and process.kill())
        deadline = time.monotonic() + 30
        while len(webstorm.calls()) < 2 and time.monotonic() < deadline:
            time.sleep(0.1)
        calls = webstorm.calls()
        self.assertEqual(len(calls), 2, calls)

        process.send_signal(signal.SIGINT)
        time.sleep(1)
        process.send_signal(signal.SIGINT)
        stdout, _ = process.communicate(timeout=60)

        self.assertEqual(process.returncode, 1, stdout)
        for pid in (calls[0]["pid"], calls[1]["child"]):
            with self.assertRaises(ProcessLookupError):
                os.kill(pid, 0)
        self.assert_only_report_left()

    @ON_MACOS
    def test_distinct_problems_on_one_line_are_kept_and_exact_repeats_dropped(self):
        self.webstorm({"TypeScriptUnresolvedReference": [
            problem("src/app.ts", 3, "ERROR", "alpha"), problem("src/app.ts", 3, "ERROR", "beta"),
            problem("src/app.ts", 3, "ERROR", "beta")]})
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertIn("  src/app.ts:3 — alpha", out.stdout.splitlines())
        self.assertIn("  src/app.ts:3 — beta", out.stdout.splitlines())
        self.assertIn("1 duplicates", out.stdout)

    @ON_MACOS
    def test_control_characters_from_the_repository_do_not_reach_the_summary(self):
        self.webstorm({"JSUnusedLocalSymbols": [
            problem("src/app.ts", 3, description="Unused \x1b[2J<code>#ref</code>\x07")]})
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertNotRegex(out.stdout, "[\x00-\x08\x0b-\x1f\x7f]")
        self.assertIn("  src/app.ts:3 — Unused ?[2Jx?", out.stdout.splitlines())

    @ON_MACOS
    def test_secrets_folders_and_links_to_them_stay_out_of_the_clone(self):
        webstorm = self.webstorm()
        outside = self.root / "outside"
        outside.mkdir(mode=0o755)
        (outside / "token").write_text("t")
        repo = self.repo()
        repo.write("secrets/api.key")
        (repo.path / "_support").mkdir()
        (repo.path / "_support" / "secrets").symlink_to(outside)
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        [call] = webstorm.calls()
        self.assertFalse([f for f in call["clone_files"] if "secrets" in f], call["clone_files"])
        self.assertEqual(outside.stat().st_mode & 0o777, 0o755)
        self.assertTrue((repo.path / "_support" / "secrets").is_symlink())

    @ON_MACOS
    def test_refusal_after_an_earlier_ide_ran_is_a_failure(self):
        webstorm = self.webstorm()
        self.goland()
        go_config = self.home / "Library/Application Support/JetBrains/GoLand2026.3"
        go_config.mkdir(parents=True)
        locked = go_config / "locked.xml"
        locked.write_text("x")
        locked.chmod(0)
        self.addCleanup(locked.chmod, 0o600)
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")
        repo.write("tools/main.go", "changed\n")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 1, out.stdout)
        self.assertEqual(len(webstorm.calls()), 1)
        self.assertIn("An earlier IDE had already run", out.stdout)
        self.assertIn("Report folder:", out.stdout)
        self.assert_only_report_left()

    @ON_MACOS
    def test_ide_can_be_named_by_its_name(self):
        webstorm = self.webstorm()
        goland = self.goland()
        repo = self.repo()
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo, "--ide", "GoLand")

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertEqual((len(webstorm.calls()), len(goland.calls())), (0, 1))

    @ON_MACOS
    def test_env_folders_and_credential_files_leave_the_clone_but_virtual_environments_stay(self):
        webstorm = self.webstorm()
        repo = self.repo()
        repo.write(".envs/.production/.django", "SECRET=x\n")
        for name in (".npmrc", "config/credentials.json", "certs/server.pem", "deploy/id_ed25519"):
            repo.write(name, "secret\n")
        repo.write(".env/pyvenv.cfg", "home = /usr/bin\n")
        repo.write("src/app.ts", "changed\n")

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        [call] = webstorm.calls()
        self.assertFalse([f for f in call["clone_files"] if f.startswith(".envs")], call["clone_files"])
        self.assertIn(".env/pyvenv.cfg", call["clone_files"])
        for name in (".npmrc", "config/credentials.json", "certs/server.pem", "deploy/id_ed25519"):
            self.assertNotIn(name, call["clone_files"])

    @ON_MACOS
    def test_summary_stays_under_8_kb_on_a_realistic_report(self):
        files = [f"src/module{n}/component{n}.ts" for n in range(40)]
        findings = {}
        for n in range(35):
            findings[f"Inspection{n:02d}"] = [
                problem(files[(n + k) % len(files)], k + 1, ("ERROR", "WARNING", "WEAK WARNING")[k % 3],
                        "Unused <code>#ref</code> could be removed or replaced with a simpler form "
                        "that the surrounding code already uses")
                for k in range(60)]
        self.webstorm(findings)
        repo = self.repo()
        for name in files:
            repo.write(name)

        out = self.run_on(repo)

        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertLessEqual(len(out.stdout.encode("utf-8")), SUMMARY_CAP)
        self.assertIn("findings left out of this summary", out.stdout)
        report = self.report_dir(out)
        self.assertEqual(len((report / "findings.txt").read_text().splitlines()), 35 * 60)


if __name__ == "__main__":
    unittest.main()
