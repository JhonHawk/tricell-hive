#!/usr/bin/env python3
"""Run the code inspections of installed JetBrains IDEs without their interface.

Usage:
  python3 -I jetbrains_inspect.py ides [--apps-dir DIR]...
  python3 -I jetbrains_inspect.py run --repo PATH [--path DIR] [--ide CODE] [--apps-dir DIR]...

`ides` prints one line per installed IntelliJ-platform IDE that has
Contents/bin/inspect.sh: "<name> <version> · <productCode> · <technologies>".
It exits 0, or 1 with one line when none is found. Without --apps-dir it
searches /Applications and ~/Applications.

`run` inspects the uncommitted changes of the repository, new untracked files
included, or the folder --path names relative to it (inspect.sh -d). Each file's
extension names its technology, each technology picks one installed IDE, and
each IDE runs once.

WebStorm and DataGrip open a project this script generates in the temporary
folder, whose one content root is the repository: it excludes the folders Git
ignores (node_modules stays: without it imports do not resolve), the
repository's .idea, the secrets folder at the top and every _support/secrets,
each linked folder, and the names in CREDENTIAL_NAMES, .env* included, and of
each linked file that points outside the repository, wherever they are. It has no
vcs.xml, so the IDE runs no git; the uncommitted changes are passed as a -scope
file pattern, and the repository's .idea/inspectionProfiles, .idea/scopes and
.idea/sqldialects.xml are copied into it. The IDE writes nothing in the repository or its Git directory.

IntelliJ IDEA, Android Studio, GoLand and PyCharm, which can import a Gradle or
Maven build, sync Go modules or set up an interpreter that writes into the
tree, run on a copy-on-write clone of the repository instead (inspect.sh
-changes for the changes). The clone leaves out the .env* files and folders
other than Python virtual environments, the credential names and the secrets
folders, and marks its untracked files with git add -N; it is made only when
one of them runs.

Each IDE runs with its own temporary configuration
(a copy of the user's, which carries the licence), system, log and plugin
paths, passed through <envVarBaseName>_PROPERTIES, so it leaves no trace in
the user's settings or caches and runs while the same IDE is open. The
repository's .idea/inspectionProfiles is
used when present (-e); otherwise a profile this script writes to the
temporary folder, the IDE defaults with grammar and spelling inspections off.

It leaves out and counts the findings in files Git ignores, such as dependencies,
and, for the changes, the findings outside the changed files, which a widened
-scope pattern or -changes can report. A finding whose path does not map to the
repository is kept as the IDE wrote it and counted. It prints a summary
of at most 8,000 bytes: counts per inspection and severity, then the findings as "path:line — description", then how many were
left out, then "Full report: <dir>", the folder that keeps the raw JSON, each
IDE's log and findings.txt with every finding the filters keep. Exit codes:
0 when the inspection ran, whatever it found; 2 for a refusal, with one line naming the
cause and what to do, nothing run; 1 when an IDE run fails, times out or is
interrupted, a refusal after an earlier IDE ran included. The generated
project, the clone and the IDE's temporary folders are deleted in every case except a SIGKILL of this
script.
"""

import argparse
import fnmatch
import html
import json
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import unicodedata
from pathlib import Path

SUMMARY_LIMIT = 8000
COUNTS_LIMIT = SUMMARY_LIMIT // 2
DESCRIPTION_LIMIT = 300
TOTAL_SECONDS = 540
KILL_GRACE_SECONDS = 10

TECHNOLOGIES = {
    "TypeScript": (".ts", ".tsx", ".mts", ".cts"),
    "JavaScript": (".js", ".jsx", ".mjs", ".cjs"),
    "Go": (".go",),
    "Java": (".java",),
    "Kotlin": (".kt", ".kts"),
    "SQL": (".sql",),
    "Python": (".py",),
}
# Product codes from product-info.json, in order of preference per technology.
IDE_CHOICE = {
    "TypeScript": ("WS", "IU"),
    "JavaScript": ("WS", "IU"),
    "Go": ("GO",),
    "Java": ("IU", "AI"),
    "Kotlin": ("IU", "AI"),
    "SQL": ("DB",),
    "Python": ("PY",),
}
# These IDEs open a generated project on the repository; the others, which can import a build, sync Go
# modules (GoLand 2026.3.1 wrote a missing go.sum entry into the tree) or set up an interpreter, open a copy.
PROJECT_CODES = ("WS", "DB")
# A folder below the root holding one of these files is a project the user can name with --path.
PROJECT_MANIFESTS = {"package.json", "go.mod", "pyproject.toml", "setup.py", "pom.xml", "build.gradle",
                     "build.gradle.kts"}
FOLDER_LIST_LIMIT = 40
PRODUCT_NAMES = {"WS": "WebStorm", "IU": "IntelliJ IDEA", "GO": "GoLand", "DB": "DataGrip",
                 "PY": "PyCharm", "AI": "Android Studio"}
CONFIG_VENDOR = {"AI": "Google"}
GRAMMAR_INSPECTIONS = {"GrazieInspection", "GrazieStyle", "LanguageDetectionInspection",
                       "SpellCheckingInspection"}
SEVERITY_ORDER = ["ERROR", "WARNING", "WEAK WARNING", "INFORMATION", "INFO", "TYPO"]
TEST_DIRS = {"test", "tests", "__tests__", "spec", "specs", "testdata", "e2e"}
TEST_FILE = re.compile(r"(\.(test|spec)\.[^.]+$|_test\.(go|py)$|^test_[^/]*\.py$|Tests?\.(java|kt)$)")
HTML_TAG = re.compile(r"<[^>]+>")
# File names that usually hold credentials, as IntelliJ exclude patterns (* and ? wildcards on the name).
CREDENTIAL_NAMES = (".npmrc", ".netrc", ".pypirc", ".git-credentials", "credentials.json",
                    "id_rsa", "id_rsa.pub", "id_ed25519", "id_ed25519.pub", "id_ecdsa", "id_ecdsa.pub",
                    "id_dsa", "id_dsa.pub", "*.pem", "*.key", "*.p12", "*.pfx", "*.keystore", "*.jks")
SECRET_FOLDERS = ("secrets", "_support/secrets")
# The repository's .idea entries that set what the inspections report, copied into the generated project:
# the profile, the scopes it names and the SQL dialect of each file. Nothing that connects or runs.
PROJECT_SETTINGS = ("inspectionProfiles", "scopes", "sqldialects.xml")
# Characters a -scope file pattern takes as they are (FilePackageSetParserExtension of 2026.3.1);
# any other one becomes *, which matches any run of characters.
SCOPE_UNSAFE = re.compile(r"[^A-Za-z0-9_./~#-]|(?<![A-Za-z0-9_])[0-9]+")
# Above this size the changes run as one -d on the repository, filtered to the changed files, since
# macOS refuses a command over ARG_MAX (1 MiB).
SCOPE_LIMIT = 256 * 1024
XML_UNSAFE = re.compile(r"[\x00-\x08\x0b\x0c\x0e-\x1f\ud800-\udfff\ufffe\uffff]")
CONTROL_CHARS = re.compile(r"[\x00-\x1f\x7f-\x9f]")
GIT_LOCATION_VARIABLES = ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
                          "GIT_OBJECT_DIRECTORY")
OWN_PROFILE = """<component name="InspectionProjectProfileManager">
  <profile version="1.0">
    <option name="myName" value="jetbrains-inspect" />
""" + "".join(f'    <inspection_tool class="{name}" enabled="false" level="WARNING" enabled_by_default="false" />\n'
              for name in sorted(GRAMMAR_INSPECTIONS)) + """  </profile>
</component>
"""


class Refusal(Exception):
    """A reason not to run, raised before anything runs."""


class RunFailure(Exception):
    """An IDE run that failed, timed out or was interrupted."""


STOP_SIGNALS = (signal.SIGTERM, signal.SIGINT, signal.SIGHUP, signal.SIGQUIT)


class Interrupted(Exception):
    def __init__(self, signum):
        super().__init__(signal.Signals(signum).name)


class Ide:
    def __init__(self, app, info):
        self.app = app
        self.name = info.get("name") or app.stem
        self.version = info.get("version") or "?"
        self.code = info.get("productCode") or "?"
        self.env_base = info.get("envVarBaseName")
        self.data_dir = info.get("dataDirectoryName")
        self.inspect = app / "Contents" / "bin" / "inspect.sh"

    @property
    def technologies(self):
        return [tech for tech, codes in IDE_CHOICE.items() if self.code in codes]

    @property
    def label(self):
        return f"{self.name} {self.version}"


def find_ides(apps_dirs):
    ides, seen = [], set()
    for folder in apps_dirs:
        if not folder.is_dir():
            continue
        for app in sorted(folder.glob("*.app")):
            info_file = app / "Contents" / "Resources" / "product-info.json"
            if not (app / "Contents" / "bin" / "inspect.sh").is_file() or not info_file.is_file():
                continue
            try:
                info = json.loads(info_file.read_text(encoding="utf-8"))
            except (OSError, ValueError):
                continue
            real = os.path.realpath(app)
            if isinstance(info, dict) and real not in seen:
                seen.add(real)
                ides.append(Ide(app, info))
    return ides


def default_apps_dirs():
    return [Path("/Applications"), Path.home() / "Applications"]


def command_ides(args):
    ides = find_ides(args.apps_dirs)
    if not ides:
        print("No JetBrains IDE with bin/inspect.sh found in " + ", ".join(map(str, args.apps_dirs))
              + "; install one from JetBrains Toolbox or pass --apps-dir.")
        return 1
    for ide in ides:
        technologies = ", ".join(ide.technologies) or "no technology mapped yet"
        print(f"{ide.label} · {ide.code} · {technologies}")
    return 0


def git_env():
    env = {key: value for key, value in os.environ.items() if key not in GIT_LOCATION_VARIABLES}
    env["GIT_OPTIONAL_LOCKS"] = "0"
    return env


def git(repo, *args, stdin=None):
    out = subprocess.run(["git", "-C", str(repo), *args], env=git_env(), input=stdin,
                         capture_output=True)
    if out.returncode != 0:
        cause = out.stderr.decode("utf-8", "replace").strip().splitlines()
        raise Refusal(f"Refused: git {args[0]} failed in {repo}"
                      + (f" ({cause[-1]})" if cause else "") + "; check the repository with git status.")
    return out.stdout


def nul_list(raw):
    return [item for item in raw.decode("utf-8", "surrogateescape").split("\0") if item]


def changed_files(repo):
    entries = nul_list(git(repo, "status", "--porcelain=v1", "-z", "--untracked-files=all"))
    files, skip_next = [], False
    for entry in entries:
        if skip_next:
            skip_next = False
            continue
        status, path = entry[:2], entry[3:]
        if "R" in status or "C" in status:
            skip_next = True
        if (repo / path).is_file():
            files.append(path)
    return files


def folder_files(repo, folder):
    return nul_list(git(repo, "ls-files", "-z", "--cached", "--others", "--exclude-standard",
                        "--", folder))


def technology_of(path):
    suffix = os.path.splitext(path)[1].lower()
    for tech, suffixes in TECHNOLOGIES.items():
        if suffix in suffixes:
            return tech
    return None


def plan_runs(files, ides, forced_code):
    """Return [(ide, technologies)], the technologies no installed IDE covers, and the owner of each technology."""
    by_code = {}
    for ide in ides:
        by_code.setdefault(ide.code, ide)
    technologies = sorted({tech for tech in map(technology_of, files) if tech})
    if forced_code:
        wanted = forced_code.replace(" ", "").upper()
        ide = by_code.get(wanted) or next(
            (ide for ide in ides if ide.name.replace(" ", "").upper() == wanted), None)
        if ide is None:
            raise Refusal(f"Refused: no installed IDE named or with product code {forced_code} has bin/inspect.sh;"
                          " the ides command lists the installed ones.")
        return [(ide, technologies)], [], {tech: ide.code for tech in technologies}
    runs, uncovered, owner = {}, [], {}
    for tech in technologies:
        ide = next((by_code[code] for code in IDE_CHOICE[tech] if code in by_code), None)
        if ide is None:
            uncovered.append(tech)
            continue
        owner[tech] = ide.code
        runs.setdefault(ide.code, (ide, []))[1].append(tech)
    order = [code for tech in IDE_CHOICE for code in IDE_CHOICE[tech]]
    ordered = sorted(runs.values(), key=lambda run: order.index(run[0].code))
    return ordered, uncovered, owner


def inspectable_folders(repo, files, ides, forced_code):
    """Return [(folder, technologies, IDE names)] for the folders an installed IDE inspects.

    The folders are the outermost projects below the root, found by their manifest, or the
    top-level folders when the repository holds no such project."""
    roots = sorted({os.path.dirname(path) for path in files
                    if os.path.basename(path) in PROJECT_MANIFESTS} - {""})
    roots = [root for root in roots if not any(root.startswith(other + "/") for other in roots)]
    if not roots:
        roots = sorted({path.split("/")[0] for path in files if "/" in path})
    known, by_root = set(roots), {}
    for path in files:
        parts = path.split("/")
        root = next((prefix for prefix in ("/".join(parts[:end]) for end in range(1, len(parts)))
                     if prefix in known), None)
        if root is not None:
            by_root.setdefault(root, []).append(path)
    folders = []
    for root in roots:
        runs, _, _ = plan_runs(by_root.get(root, []), ides, forced_code)
        technologies = sorted({tech for _, techs in runs for tech in techs})
        if technologies:
            folders.append((root, technologies, [ide.name for ide, _ in runs]))
    return folders


def install_hint(technologies):
    products = sorted({PRODUCT_NAMES[IDE_CHOICE[tech][0]] for tech in technologies})
    return " or ".join(products)


def remove_tree(path):
    def retry(function, target, _error):
        try:
            if os.path.islink(target):
                os.unlink(target)
                return
            os.chmod(os.path.dirname(target), 0o700)
            os.chmod(target, 0o700)
            function(target)
        except OSError:
            pass

    if sys.version_info >= (3, 12):
        shutil.rmtree(path, onexc=retry)
    else:
        shutil.rmtree(path, onerror=retry)


def copy_tree(source, target, what):
    out = subprocess.run(["cp", "-cR", str(source), str(target)], capture_output=True, text=True)
    if out.returncode != 0:
        cause = out.stderr.strip().splitlines()[-1] if out.stderr.strip() else f"cp exit {out.returncode}"
        raise Refusal(f"Refused: could not copy {what} to {target} ({cause}); free disk space "
                      "or check the folder, then run again.")


def is_credential_file(name):
    return any(fnmatch.fnmatchcase(name, pattern) for pattern in CREDENTIAL_NAMES)


def drop_secrets(clone):
    for folder, dirs, files in os.walk(clone):
        here = Path(folder)
        for name in list(dirs):
            if name in (".git", "node_modules"):
                dirs.remove(name)
            elif name.startswith(".env") and not (here / name / "pyvenv.cfg").exists():
                if (here / name).is_symlink():
                    (here / name).unlink()
                else:
                    remove_tree(here / name)
                dirs.remove(name)
            elif name == "secrets" and (here == clone or here.name == "_support"):
                if (here / name).is_symlink():
                    (here / name).unlink()
                else:
                    remove_tree(here / name)
                dirs.remove(name)
        for name in files:
            if name.startswith(".env") or is_credential_file(name):
                (here / name).unlink()


def standalone_git_dir(repo, clone):
    """Give a clone of a worktree or submodule its own git directory, so no git write in the clone reaches the original.

    A worktree's clone gets copies of the shared config and refs and reads the shared objects through
    objects/info/alternates, read-only, as git clone --reference does."""
    dot_git = clone / ".git"
    if not dot_git.is_file():
        return
    git_dir = git(repo, "rev-parse", "--absolute-git-dir").decode().strip()
    common = git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir").decode().strip()
    dot_git.unlink()
    copy_tree(git_dir, dot_git, "the repository's git directory")
    if os.path.realpath(git_dir) != os.path.realpath(common):
        for name in ("commondir", "gitdir"):
            (dot_git / name).unlink(missing_ok=True)
        shared = Path(common)
        for name in ("config", "packed-refs", "shallow", "refs", "info"):
            own = dot_git / name
            if not (shared / name).exists() or (own.exists() and not own.is_dir()):
                continue
            mine = dot_git / f"{name}.worktree"
            if own.is_dir():
                own.rename(mine)
            copy_tree(shared / name, own, "the repository's shared git data")
            if mine.is_dir():
                copy_tree(Path(f"{mine}/."), own, "the worktree's own git data")
                remove_tree(mine)
        (dot_git / "objects" / "info").mkdir(parents=True, exist_ok=True)
        (dot_git / "objects" / "info" / "alternates").write_text(
            os.path.realpath(shared / "objects") + "\n", encoding="utf-8")
    subprocess.run(["git", "config", "--file", str(dot_git / "config"), "--unset", "core.worktree"],
                   env=git_env(), capture_output=True)


def mark_untracked(clone):
    untracked = git(clone, "ls-files", "-z", "--others", "--exclude-standard")
    if untracked.strip(b"\0"):
        git(clone, "add", "-N", "--pathspec-from-file=-", "--pathspec-file-nul", stdin=untracked)


def xml_text(text):
    return html.escape(text, quote=True)


def project_exclusions(repo, ignored):
    """Return the folders and the file names the generated project excludes.

    Besides the folders Git ignores and the fixed ones, every linked folder is excluded, since the IDE
    follows a link wherever it points, and so is the name of each linked file whose target lies outside
    the repository or under an excluded folder."""
    ignored_dirs = {entry.rstrip("/") for entry in ignored if entry.endswith("/")}
    folders = {folder for folder in ignored_dirs if folder.split("/")[-1] != "node_modules"}
    folders |= {".idea", *SECRET_FOLDERS}
    names = {".env*", *CREDENTIAL_NAMES}

    def outside(target):
        if not target.startswith(str(repo) + "/"):
            return True
        relative = target[len(str(repo)) + 1:]
        parts = relative.split("/")
        return any("/".join(parts[:end]) in folders for end in range(1, len(parts) + 1)) \
            or any(part.startswith(".env") or is_credential_file(part) for part in parts)

    links = []
    for folder, dirs, files in os.walk(repo):
        here = Path(folder)
        for name in list(dirs):
            relative = (here / name).relative_to(repo).as_posix()
            if name in (".git", "node_modules") or relative in folders:
                dirs.remove(name)
            elif (here / name).is_symlink() or (name == "secrets" and here.name == "_support"):
                folders.add(relative)
                dirs.remove(name)
        links += [here / name for name in files if (here / name).is_symlink()]
    names |= {link.name for link in links if outside(os.path.realpath(link))}
    return sorted(folders), [".env*", *CREDENTIAL_NAMES, *sorted(names - {".env*", *CREDENTIAL_NAMES})]


def write_project(repo, project, ignored):
    """Write a JetBrains project whose one content root is the repository, with the excluded folders and names."""
    folders, patterns = project_exclusions(repo, ignored)
    unsafe = [text for text in [str(repo), *folders, *patterns] if XML_UNSAFE.search(text)]
    if unsafe:
        raise Refusal(f"Refused: the path {unsafe[0]!r} holds a character a JetBrains project file cannot "
                      "store, so the IDE would load no project; rename it, or pass --path to a folder "
                      "outside it.")
    idea = project / ".idea"
    idea.mkdir(parents=True)
    for name in PROJECT_SETTINGS:
        if (repo / ".idea" / name).exists():
            copy_tree(repo / ".idea" / name, idea / name, f"the repository's .idea/{name}")
    root = f"file://{repo}"
    lines = ['<?xml version="1.0" encoding="UTF-8"?>', '<module type="WEB_MODULE" version="4">',
             '  <component name="NewModuleRootManager">', f'    <content url="{xml_text(root)}">']
    lines += [f'      <excludeFolder url="{xml_text(root + "/" + folder)}" />' for folder in folders]
    lines += [f'      <excludePattern pattern="{xml_text(pattern)}" />' for pattern in patterns]
    lines += ["    </content>", '    <orderEntry type="sourceFolder" forTests="false" />', "  </component>",
              "</module>"]
    (idea / "jetbrains-inspect.iml").write_text("\n".join(lines) + "\n", encoding="utf-8",
                                                errors="surrogateescape")
    (idea / "modules.xml").write_text(
        '<?xml version="1.0" encoding="UTF-8"?>\n<project version="4">\n'
        '  <component name="ProjectModuleManager">\n    <modules>\n'
        '      <module fileurl="file://$PROJECT_DIR$/.idea/jetbrains-inspect.iml"'
        ' filepath="$PROJECT_DIR$/.idea/jetbrains-inspect.iml" />\n'
        '    </modules>\n  </component>\n</project>\n', encoding="utf-8")


def scope_pattern(files):
    return "||".join("file:" + SCOPE_UNSAFE.sub("*", path) for path in files)


def properties_value(path):
    return str(path).replace("\\", "\\\\")


def isolate(ide, work):
    """Write the IDE's temporary configuration and return the environment that points the IDE to it."""
    root = work / f"ide-{ide.code}"
    root.mkdir()
    config = root / "config"
    source = Path.home() / "Library" / "Application Support" / CONFIG_VENDOR.get(ide.code, "JetBrains") / ide.data_dir
    if source.is_dir():
        copy_tree(source, config, f"{ide.name}'s configuration")
    else:
        config.mkdir()
    paths = {"idea.config.path": config, "idea.plugins.path": config / "plugins",
             "idea.system.path": root / "system", "idea.log.path": root / "log"}
    properties = root / "idea.properties"
    properties.write_text("".join(f"{key}={properties_value(value)}\n" for key, value in paths.items()),
                          encoding="utf-8")
    env = git_env()
    env[f"{ide.env_base}_PROPERTIES"] = str(properties)
    return env


def signal_group(process, signum):
    try:
        os.killpg(process.pid, signum)
        return True
    except (ProcessLookupError, PermissionError):
        return False


def stop_group(process):
    """Stop every process left in the IDE's process group: SIGTERM, then SIGKILL after a grace period."""
    if not signal_group(process, signal.SIGTERM):
        return
    end = time.monotonic() + KILL_GRACE_SECONDS
    try:
        process.wait(timeout=KILL_GRACE_SECONDS)
    except subprocess.TimeoutExpired:
        pass
    while time.monotonic() < end:
        if not signal_group(process, 0):
            return
        time.sleep(0.2)
    signal_group(process, signal.SIGKILL)
    try:
        process.wait(timeout=KILL_GRACE_SECONDS)
    except subprocess.TimeoutExpired:
        pass


def run_ide(ide, command, env, log_path, deadline):
    remaining = deadline - time.monotonic()
    if remaining <= 0:
        raise RunFailure(f"{ide.label} did not start: the {TOTAL_SECONDS // 60}-minute limit was spent "
                         "by the runs before it; narrow the scope with --path or --ide.")
    with open(log_path, "wb") as log:
        try:
            process = subprocess.Popen(command, env=env, stdout=log, stderr=subprocess.STDOUT,
                                       stdin=subprocess.DEVNULL, start_new_session=True)
        except OSError as error:
            raise RunFailure(f"{ide.label} could not start ({error.strerror or error}).")
        try:
            code = process.wait(timeout=remaining)
        except subprocess.TimeoutExpired:
            ignore_stop_signals()
            stop_group(process)
            raise RunFailure(f"{ide.label} did not finish within the {TOTAL_SECONDS // 60}-minute "
                             f"limit and was stopped; its log is {log_path}. Narrow the scope with --path.")
        except BaseException:
            ignore_stop_signals()
            stop_group(process)
            raise
        stop_group(process)
    if code != 0:
        raise RunFailure(f"{ide.label} exited with code {code}; its log is {log_path}.")


def strip_html(text, element):
    text = text.replace("#ref", element or "").replace("#loc", "")
    text = html.unescape(HTML_TAG.sub("", text))
    text = CONTROL_CHARS.sub("?", " ".join(text.split()))
    return text if len(text) <= DESCRIPTION_LIMIT else text[:DESCRIPTION_LIMIT - 1] + "…"


def user_homes():
    homes = {str(Path.home())}
    try:
        import pwd
        homes.add(pwd.getpwuid(os.getuid()).pw_dir)
    except (ImportError, KeyError):
        pass
    return sorted(homes)


def relative_file(raw, project, root):
    """Return the finding's path relative to the inspected root, and whether it maps there."""
    path = raw[len("file://"):] if raw.startswith("file://") else raw
    candidates = [path.replace("$PROJECT_DIR$", str(project))]
    if "$USER_HOME$" in path:
        candidates = [candidates[0].replace("$USER_HOME$", home) for home in user_homes()]
    for candidate in candidates:
        if not candidate.startswith("/"):
            continue
        for full in (os.path.normpath(candidate), os.path.realpath(candidate)):
            for base in (str(root), os.path.realpath(root)):
                if full.startswith(base + "/"):
                    return full[len(base) + 1:], True
    return path, False


def read_findings(out_dir, project, root, code, ignored):
    findings, unreadable = [], 0
    for report in sorted(out_dir.glob("*.json")):
        if report.name.startswith("."):
            continue
        try:
            data = json.loads(report.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            unreadable += 1
            continue
        problems = data.get("problems", []) if isinstance(data, dict) else data
        if not isinstance(problems, list):
            unreadable += 1
            continue
        for problem in problems:
            if not isinstance(problem, dict):
                continue
            problem_class = problem.get("problem_class") or {}
            path, inside = relative_file(str(problem.get("file") or "?"), project, root)
            findings.append({
                "path": path,
                "file": CONTROL_CHARS.sub("?", path),
                "inside": inside,
                "ignored": inside and ignored_by_git(path, ignored),
                "line": problem.get("line") if isinstance(problem.get("line"), int) else "?",
                "inspection": problem_class.get("id") or report.stem,
                "severity": str(problem_class.get("severity") or "?").upper(),
                "description": strip_html(str(problem.get("description") or ""),
                                          str(problem.get("highlighted_element") or "")),
                "ide": code,
            })
    return findings, unreadable


def is_test_file(path):
    parts = path.split("/")
    return any(part in TEST_DIRS for part in parts[:-1]) or bool(TEST_FILE.search(parts[-1]))


def severity_rank(severity):
    return SEVERITY_ORDER.index(severity) if severity in SEVERITY_ORDER else len(SEVERITY_ORDER)


def ignored_paths(repo):
    """Return the files and folders (ending in /) Git ignores, folders collapsed into one entry."""
    return set(nul_list(git(repo, "ls-files", "-z", "--others", "--ignored", "--exclude-standard",
                            "--directory")))


def ignored_by_git(path, ignored):
    parts = path.split("/")
    return path in ignored or any("/".join(parts[:end]) + "/" in ignored for end in range(1, len(parts)))


def same_path(path):
    return unicodedata.normalize("NFC", path)


def filter_findings(findings, owner, own_profile, changed):
    kept, seen = [], set()
    left_out = {"in files Git ignores": 0, "outside the changed files": 0, "grammar and spelling": 0,
                "DuplicatedCode in tests": 0, "duplicates": 0}
    changed = None if changed is None else {same_path(path) for path in changed}
    for finding in findings:
        tech = technology_of(finding["file"])
        if finding["ignored"]:
            left_out["in files Git ignores"] += 1
        elif changed is not None and finding["inside"] and same_path(finding["path"]) not in changed:
            left_out["outside the changed files"] += 1
        elif own_profile and finding["inspection"] in GRAMMAR_INSPECTIONS:
            left_out["grammar and spelling"] += 1
        elif finding["inspection"] == "DuplicatedCode" and is_test_file(finding["file"]):
            left_out["DuplicatedCode in tests"] += 1
        elif tech in owner and owner[tech] != finding["ide"]:
            left_out["duplicates"] += 1
        elif (finding["file"], finding["line"], finding["inspection"], finding["description"]) in seen:
            left_out["duplicates"] += 1
        else:
            seen.add((finding["file"], finding["line"], finding["inspection"], finding["description"]))
            kept.append(finding)
    kept.sort(key=lambda f: (severity_rank(f["severity"]), f["file"],
                             f["line"] if isinstance(f["line"], int) else 0))
    return kept, left_out


def finding_line(finding):
    return f"{finding['file']}:{finding['line']} — {finding['description']}"


def size(lines):
    return sum(len(line.encode("utf-8")) + 1 for line in lines)


def summary(head, findings, left_out, report_dir):
    counts = {}
    for finding in findings:
        key = (finding["severity"], finding["inspection"])
        counts[key] = counts.get(key, 0) + 1
    by_severity = {}
    for finding in findings:
        by_severity[finding["severity"]] = by_severity.get(finding["severity"], 0) + 1
    totals = ", ".join(f"{severity} {count}" for severity, count in
                       sorted(by_severity.items(), key=lambda item: severity_rank(item[0])))
    filtered = ", ".join(f"{count} {what}" for what, count in left_out.items() if count)
    lines = list(head)
    lines.append(f"Findings: {len(findings)}" + (f" ({totals})" if totals else "")
                 + (f"; left out by filter: {filtered}" if filtered else ""))
    if not findings:
        lines.append(f"Full report: {report_dir}")
        return lines
    lines.append("By inspection:")
    ordered = sorted(counts.items(), key=lambda item: (severity_rank(item[0][0]), -item[1], item[0][1]))
    for shown, ((severity, inspection), count) in enumerate(ordered):
        line = f"  {count:>5}  {severity:<12} {inspection}"
        if size(lines) + size([line]) > COUNTS_LIMIT:
            lines.append(f"  … {len(ordered) - shown} more inspections in findings.txt")
            break
        lines.append(line)
    tail_budget = 200 + len(str(report_dir).encode("utf-8"))
    lines.append("Findings:")
    current, written = None, 0
    for finding in findings:
        block = []
        if finding["severity"] != current:
            block.append(f"{finding['severity']}:")
        block.append("  " + finding_line(finding))
        if size(lines) + size(block) + tail_budget > SUMMARY_LIMIT:
            break
        lines.extend(block)
        current = finding["severity"]
        written += 1
    if written < len(findings):
        lines.append(f"{len(findings) - written} findings left out of this summary to keep it under "
                     f"{SUMMARY_LIMIT:,} bytes; findings.txt in the report lists them all.")
    lines.append(f"Full report: {report_dir}")
    return lines


def write_findings(report_dir, findings):
    with open(report_dir / "findings.txt", "w", encoding="utf-8") as out:
        for finding in findings:
            out.write(f"{finding['severity']}\t{finding['inspection']}\t{finding_line(finding)}\n")


def resolve_repo(raw):
    repo = Path(raw).expanduser()
    if not repo.is_dir() or not (repo / ".git").exists():
        raise Refusal(f"Refused: {raw} is not the top folder of a Git repository; pass --repo with "
                      "the folder that holds .git.")
    git(repo, "rev-parse", "--git-dir")
    return Path(os.path.realpath(repo))


def resolve_folder(repo, raw):
    if raw is None:
        return None
    folder = Path(raw)
    target = Path(os.path.realpath(repo / folder))
    if folder.is_absolute() or not target.is_dir() or (target != repo and repo not in target.parents):
        raise Refusal(f"Refused: --path {raw} is not a folder inside the repository; give an "
                      "existing folder relative to the repository.")
    return target.relative_to(repo).as_posix()


def raise_interrupted(signum, _frame):
    raise Interrupted(signum)


def ignore_stop_signals():
    for signum in STOP_SIGNALS:
        signal.signal(signum, signal.SIG_IGN)


def command_run(args):
    started = time.monotonic()
    deadline = started + TOTAL_SECONDS
    if sys.platform != "darwin":
        raise Refusal("Refused: jetbrains-inspect runs only on macOS for now; nothing was run.")
    repo = resolve_repo(args.repo)
    folder = resolve_folder(repo, args.path)
    files = folder_files(repo, folder) if folder is not None else changed_files(repo)
    scope = f"folder {folder}" if folder is not None else "uncommitted changes"
    if not files and folder is not None:
        print(f"Nothing to inspect: the {scope} hold no files.")
        return 0
    if not files:
        ides, every_file = find_ides(args.apps_dirs), folder_files(repo, ".")
        folders = inspectable_folders(repo, every_file, ides, args.ide)
        print("Nothing to inspect: the uncommitted changes hold no files, so no IDE ran.")
        if not folders:
            whole = any(techs for _, techs in plan_runs(every_file, ides, args.ide)[0])
            print("No project folder holds code an installed IDE inspects; pass --path . to inspect "
                  "the whole repository." if whole else
                  "No installed IDE inspects the code of this repository.")
            return 0
        print("Folders an installed IDE inspects; pass one with --path, or --path . for the whole "
              "repository:")
        for name, technologies, names in folders[:FOLDER_LIST_LIMIT]:
            print(f"  {CONTROL_CHARS.sub('?', name)} — {', '.join(technologies)} · {', '.join(names)}")
        if len(folders) > FOLDER_LIST_LIMIT:
            print(f"  … and {len(folders) - FOLDER_LIST_LIMIT} more")
        return 0
    runs, uncovered, owner = plan_runs(files, find_ides(args.apps_dirs), args.ide)
    if not runs:
        if uncovered:
            raise Refusal(f"Refused: no installed IDE inspects {', '.join(uncovered)}; install "
                          f"{install_hint(uncovered)} from JetBrains Toolbox, or pass --ide with "
                          "an installed product code.")
        print(f"Nothing to inspect: none of the {len(files)} files in the {scope} is in a technology "
              f"this script maps ({', '.join(TECHNOLOGIES)}); pass --ide to choose an IDE.")
        return 0
    for ide, _ in runs:
        if not ide.env_base or not ide.data_dir:
            raise Refusal(f"Refused: {ide.name}'s product-info.json lacks envVarBaseName or "
                          "dataDirectoryName, so its run could not be kept out of your IDE settings; "
                          "update the IDE.")
    own_profile = not (repo / ".idea" / "inspectionProfiles").is_dir()

    work = Path(os.path.realpath(tempfile.mkdtemp(prefix="jetbrains-inspect-")))
    report_dir = Path(os.path.realpath(tempfile.mkdtemp(prefix="jetbrains-inspect-report-")))
    head = [f"JetBrains inspections · {scope}"
            + (" (every problem in the changed files, not only new ones)" if folder is None else "")]
    findings, unreadable, ran = [], 0, False
    try:
        for signum in STOP_SIGNALS:
            signal.signal(signum, raise_interrupted)
        profile_path = work / "inspection-profile.xml"
        if own_profile:
            profile_path.write_text(OWN_PROFILE, encoding="utf-8")
        project = clone = None
        for ide, technologies in runs:
            on_copy = ide.code not in PROJECT_CODES
            if on_copy and clone is None:
                clone = work / "repo" / repo.name
                clone.parent.mkdir()
                copy_tree(repo, clone, "the repository")
                standalone_git_dir(repo, clone)
                drop_secrets(clone)
                if folder is None:
                    mark_untracked(clone)
            if not on_copy and project is None:
                project = work / "project"
                project_ignored = ignored_paths(repo)
                write_project(repo, project, project_ignored)
            opened, root = (clone, clone) if on_copy else (project, repo)
            env = isolate(ide, work)
            out_dir = report_dir / ide.code
            out_dir.mkdir()
            profile = ["-e"] if not own_profile else [str(profile_path)]
            if folder is not None:
                target = ["-d", str(root / folder)]
            elif on_copy:
                target = ["-changes"]
            else:
                pattern = scope_pattern(files)
                target = ["-scope", pattern] if len(pattern.encode("utf-8", "surrogateescape")) <= SCOPE_LIMIT \
                    else ["-d", str(repo)]
            command = [str(ide.inspect), str(opened), *profile, str(out_dir), *target,
                       "-format", "json", "-v0"]
            run_started = time.monotonic()
            ran = True
            run_ide(ide, command, env, report_dir / f"{ide.code}.log", deadline)
            remove_tree(work / f"ide-{ide.code}")
            ignored = ignored_paths(clone) if on_copy else project_ignored
            found, bad = read_findings(out_dir, opened, root, ide.code, ignored)
            findings.extend(found)
            unreadable += bad
            head.append(f"Ran: {ide.label} ({ide.code}) on {', '.join(technologies) or 'the whole scope'}"
                        f"{' on a copy of the repository' if on_copy else ''}"
                        f" · {round(time.monotonic() - run_started)} s")
    except Interrupted as stop:
        raise RunFailure(f"Interrupted by {stop}; the run was stopped and its temporary folders "
                         f"deleted. Report folder: {report_dir}")
    except RunFailure as failure:
        raise RunFailure(f"{failure} Report folder: {report_dir}")
    except Refusal as refusal:
        if ran:
            raise RunFailure(f"{refusal} An earlier IDE had already run. Report folder: {report_dir}")
        remove_tree(report_dir)
        raise
    finally:
        ignore_stop_signals()
        remove_tree(work)
        if work.exists():
            print(f"Could not delete the temporary folder {work}; delete it by hand.", file=sys.stderr)
    if uncovered:
        head.append(f"Not inspected: {', '.join(uncovered)}, which no installed IDE covers; install "
                    f"{install_hint(uncovered)} from JetBrains Toolbox.")
    if not own_profile:
        head.append("Profile: the repository's .idea/inspectionProfiles")
    if unreadable:
        head.append(f"{unreadable} report files could not be read; see {report_dir}.")
    kept, left_out = filter_findings(findings, owner, own_profile, files if folder is None else None)
    outside = sum(not finding["inside"] for finding in kept)
    if outside:
        head.append(f"{outside} findings name a path outside the repository; they are shown as the IDE wrote it.")
    write_findings(report_dir, kept)
    print("\n".join(summary(head, kept, left_out, report_dir)))
    return 0


def parse_args(argv):
    parser = argparse.ArgumentParser(description="Run JetBrains IDE inspections without their interface.")
    commands = parser.add_subparsers(dest="command", required=True)
    for name in ("ides", "run"):
        sub = commands.add_parser(name)
        sub.add_argument("--apps-dir", dest="apps_dirs", action="append", type=Path,
                         help="folder holding IDE .app bundles; repeatable")
        if name == "run":
            sub.add_argument("--repo", required=True, help="top folder of the Git repository")
            sub.add_argument("--path", help="folder to inspect, relative to the repository")
            sub.add_argument("--ide", help="product code of the IDE to use, such as WS or GO")
    args = parser.parse_args(argv)
    args.apps_dirs = args.apps_dirs or default_apps_dirs()
    return args


def main(argv=None):
    args = parse_args(argv)
    try:
        return command_ides(args) if args.command == "ides" else command_run(args)
    except Refusal as refusal:
        print(refusal)
        return 2
    except RunFailure as failure:
        print(f"Failed: {failure}")
        return 1


if __name__ == "__main__":
    sys.exit(main())
