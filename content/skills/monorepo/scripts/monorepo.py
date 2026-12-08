#!/usr/bin/env python3
"""Plan the conversion of several Git repositories into one monorepo; write nothing.

plan (default): inventory each repository, list what collides between them,
give the viability conditions its files can show, and, with --history, print
the import commands. It reads local Git data and files only: it never fetches,
pushes, or changes a repository. --out FILE writes the full detail as JSON;
--json prints that detail instead of the summary.
"""

import argparse
import datetime
import json
import os
import re
import shlex
import subprocess
import sys
from collections import defaultdict

try:
    import tomllib
except ImportError:
    tomllib = None

SUBCOMMANDS = ("plan",)
MANIFESTS = ("package.json", "go.mod", "pyproject.toml", "pubspec.yaml")
SKIPPED_DIRS = {"node_modules", "vendor", ".dart_tool"}
NAME_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]*$")
DEST_PART_RE = re.compile(r"^[A-Za-z0-9_@+][A-Za-z0-9._@+-]*$")
LOCAL_SPEC_PREFIXES = ("workspace:", "file:", "link:", "portal:")
REGISTRY = {"npm": "npm", "pnpm": "npm", "yarn": "npm", "dart": "pub", "flutter": "pub", "python": "pypi", "uv": "pypi", "go": "go"}
SECRET_RES = (re.compile(r"\bsecrets\.([A-Za-z_][A-Za-z0-9_]*)"), re.compile(r"\bsecrets\[\s*['\"]([A-Za-z_][A-Za-z0-9_]*)['\"]\s*\]"))
SAMPLE = 3
MAX_READ = 1 << 20


class Failure(Exception):
    pass


def git(path, *args):
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    env.update(GIT_TERMINAL_PROMPT="0", GIT_OPTIONAL_LOCKS="0")
    command = ["git", "-c", "core.fsmonitor=false", "-C", path, *args]
    try:
        return subprocess.run(command, text=True, encoding="utf-8", errors="replace", capture_output=True,
                              env=env, timeout=300, stdin=subprocess.DEVNULL)
    except (OSError, subprocess.SubprocessError) as error:
        raise Failure(f"git {' '.join(args)} failed to run: {error}")


def git_out(path, *args):
    result = git(path, *args)
    return result.stdout if result.returncode == 0 else ""


def read_text(path):
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            return handle.read(MAX_READ)
    except OSError:
        return ""


def sample(items, n=SAMPLE):
    items = list(items)
    text = ", ".join(items[:n])
    return text + (f", … (+{len(items) - n})" if len(items) > n else "")


def redact_url(url):
    """Drop user and password from a URL so a token in a remote never reaches the output."""
    return re.sub(r"^([A-Za-z][A-Za-z0-9+.-]*://)[^/@]*@", r"\1", url.strip())


def remote_path(url):
    """host/owner/repo of a remote URL, lower-cased, or '' for a local path."""
    url = redact_url(url)
    match = re.match(r"^[A-Za-z][A-Za-z0-9+.-]*://([^/:]+)(?::\d+)?/(.+?)(?:\.git)?/?$", url)
    if not match:
        match = re.match(r"^(?:[^@/]+@)?([^/:]+):(?!/)(.+?)(?:\.git)?/?$", url)
    if not match or match.group(1) in ("", "localhost") or "." not in match.group(1):
        return ""
    return f"{match.group(1)}/{match.group(2)}".lower()


def parse_repo_args(items):
    repos, names, dests = [], {}, {}
    for item in items:
        src, sep, dest = item.rpartition("=")
        if not sep:
            src, dest = item, ""
        src = os.path.abspath(os.path.expanduser(src))
        if not os.path.isdir(src):
            raise Failure(f"repository directory not found: {src}")
        dest = dest.strip().strip("/") or os.path.basename(src.rstrip(os.sep))
        parts = dest.split("/")
        if not all(DEST_PART_RE.match(part) for part in parts):
            raise Failure(f"destination must be a relative path of letters, digits and . _ - @ + (no '..', no leading '-' or '.'): {dest}")
        name = parts[-1]
        if not NAME_RE.match(name):
            raise Failure(f"the last part of a destination names the repository and its tag prefix; it must match {NAME_RE.pattern}: {dest}")
        if name in names:
            raise Failure(f"two repositories end in the same name '{name}' ({names[name]}, {dest}); their tag prefixes would collide")
        for other in dests:
            if dest == other or dest.startswith(other + "/") or other.startswith(dest + "/"):
                raise Failure(f"destinations overlap: {other} and {dest}")
        names[name], dests[dest] = dest, src
        repos.append({"src": src, "dest": dest, "name": name})
    if not repos:
        raise Failure("pass at least one --repo <path>=<dest>")
    return repos


def default_branch(top):
    head = git_out(top, "symbolic-ref", "--short", "refs/remotes/origin/HEAD").strip()
    if head.startswith("origin/"):
        return head[len("origin/"):]
    return git_out(top, "symbolic-ref", "--short", "HEAD").strip() or "HEAD"


def strip_yaml_comment(line):
    return "" if line.lstrip().startswith("#") else re.sub(r"\s+#.*$", "", line)


def unquote(value):
    value = value.strip()
    return value[1:-1] if len(value) >= 2 and value[0] == value[-1] and value[0] in "'\"" else value


def read_pubspec(text):
    """The keys a conversion needs from a pubspec.yaml: name, publish_to, workspace, first-level dependencies."""
    top, deps, flutter = {}, {}, False
    section = dep = None
    entry_indent = None
    for raw in text.splitlines():
        line = strip_yaml_comment(raw).rstrip()
        if not line.strip():
            continue
        indent = len(line) - len(line.lstrip(" "))
        key, sep, value = line.strip().partition(":")
        key, value = unquote(key), unquote(value)
        if indent == 0:
            section = key if key in ("dependencies", "dev_dependencies") else None
            entry_indent = dep = None
            if sep:
                top[key] = value
            continue
        if section is None or not sep:
            continue
        if entry_indent is None:
            entry_indent = indent
        if indent == entry_indent:
            dep = key
            deps[dep] = value or None
        elif dep is not None:
            if key == "sdk" and dep == "flutter":
                flutter = True
            if key == "version":
                deps[dep] = value
            elif key in ("path", "git", "sdk"):
                deps[dep] = None
    return top, {k: v for k, v in deps.items() if v}, flutter


def read_go_mod(text):
    module, deps, block = "", {}, False
    for raw in text.splitlines():
        line = raw.split("//", 1)[0].strip()
        indirect = "// indirect" in raw
        if line.startswith("module "):
            module = unquote(line.split(None, 1)[1])
        elif line.startswith("require ("):
            block = True
        elif block and line == ")":
            block = False
        elif (block or line.startswith("require ")) and line and not indirect:
            fields = line.split()
            if fields[0] == "require":
                fields = fields[1:]
            if len(fields) >= 2:
                deps[fields[0]] = fields[1]
    return module, deps


def pep508(requirement):
    match = re.match(r"^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(.*)$", requirement)
    if not match:
        return None, None
    return re.sub(r"[-_.]+", "-", match.group(1)).lower(), match.group(2).strip() or "*"


def folders_up(where):
    """where, then each folder above it up to the repository root ('')."""
    parts = [] if where == "." else where.split("/")
    return ["/".join(parts[:depth]) for depth in range(len(parts), -1, -1)]


def nearest(files, where, names):
    """The name among names found in where or the closest folder above it, or None."""
    for folder in folders_up(where):
        for name in names:
            if (f"{folder}/{name}" if folder else name) in files:
                return name
    return None


def js_manager(top, files, where):
    lock = nearest(files, where, ("pnpm-lock.yaml", "pnpm-workspace.yaml", "yarn.lock", "package-lock.json"))
    if lock:
        return {"pnpm-lock.yaml": "pnpm", "pnpm-workspace.yaml": "pnpm", "yarn.lock": "yarn"}.get(lock, "npm")
    for folder in folders_up(where):
        rel = f"{folder}/package.json" if folder else "package.json"
        if rel not in files:
            continue
        try:
            declared = json.loads(read_text(os.path.join(top, rel)) or "{}").get("packageManager", "")
        except (ValueError, AttributeError):
            continue
        if isinstance(declared, str) and declared.split("@", 1)[0] in ("pnpm", "yarn", "npm"):
            return declared.split("@", 1)[0]
    return "npm"


def read_packages(top, files, remote, warnings):
    packages, workspace = [], "pnpm-workspace.yaml" in files or "go.work" in files
    for rel in sorted(files):
        parts = rel.split("/")
        if parts[-1] not in MANIFESTS or SKIPPED_DIRS.intersection(parts[:-1]):
            continue
        text = read_text(os.path.join(top, rel))
        where = "/".join(parts[:-1]) or "."
        if parts[-1] == "package.json":
            try:
                data = json.loads(text)
            except ValueError:
                warnings.append(f"{rel} is not valid JSON; skipped")
                continue
            if not isinstance(data, dict):
                continue
            workspace = workspace or "workspaces" in data
            deps = {}
            for field in ("dependencies", "devDependencies"):
                if isinstance(data.get(field), dict):
                    deps.update({k: v for k, v in data[field].items() if isinstance(v, str)})
            name = data.get("name") if isinstance(data.get("name"), str) else ""
            publishes = "npm" if name and data.get("private") is not True else ""
            packages.append({"ecosystem": js_manager(top, files, where), "name": name, "path": where, "publishes": publishes, "deps": deps})
        elif parts[-1] == "go.mod":
            module, deps = read_go_mod(text)
            base = remote_path(remote)
            publishes = "Go module path" if base and (module.lower() == base or module.lower().startswith(base + "/")) else ""
            packages.append({"ecosystem": "go", "name": module, "path": where, "publishes": publishes, "deps": deps})
        elif parts[-1] == "pyproject.toml":
            if tomllib is None:
                warnings.append(f"{rel} not read: reading TOML needs Python 3.11 or later")
                continue
            try:
                data = tomllib.loads(text)
            except (tomllib.TOMLDecodeError, ValueError):
                warnings.append(f"{rel} is not valid TOML; skipped")
                continue
            project = data.get("project") if isinstance(data.get("project"), dict) else {}
            workspace = workspace or "workspace" in data.get("tool", {}).get("uv", {})
            deps = {}
            for requirement in project.get("dependencies", []) if isinstance(project.get("dependencies"), list) else []:
                name, spec = pep508(str(requirement))
                if name:
                    deps[name] = spec
            name = pep508(str(project.get("name", "")))[0] or ""
            publishes = "PyPI" if project and "build-system" in data else ""
            python = "uv" if nearest(files, where, ("uv.lock",)) else "python"
            packages.append({"ecosystem": python, "name": name, "path": where, "publishes": publishes, "deps": deps})
        else:
            top_keys, deps, flutter = read_pubspec(text)
            workspace = workspace or "workspace" in top_keys
            name = top_keys.get("name", "")
            publishes = "pub.dev" if name and top_keys.get("publish_to", "") != "none" else ""
            packages.append({"ecosystem": "flutter" if flutter else "dart", "name": name, "path": where, "publishes": publishes, "deps": deps})
    return packages, workspace


def read_ci(top, files):
    github = sorted(f for f in files if f.startswith(".github/workflows/") and f.endswith((".yml", ".yaml")))
    gitlab = [f for f in (".gitlab-ci.yml",) if f in files]
    secrets = set()
    for rel in github:
        text = read_text(os.path.join(top, rel))
        for pattern in SECRET_RES:
            secrets.update(pattern.findall(text))
    secrets.discard("GITHUB_TOKEN")
    return {"github": github, "gitlab": gitlab, "secret_names": sorted(secrets)}


def inventory(repo):
    top = git_out(repo["src"], "rev-parse", "--show-toplevel").strip()
    if not top:
        raise Failure(f"not a Git repository: {repo['src']}")
    top = os.path.abspath(top)
    warnings = []
    remote = git_out(top, "config", "--get", "remote.origin.url").strip()
    base = default_branch(top)
    commit = git_out(top, "rev-parse", "--verify", "-q", f"refs/heads/{base}^{{commit}}").strip()
    if not commit:
        commit = git_out(top, "rev-parse", "--verify", "-q", f"refs/remotes/origin/{base}^{{commit}}").strip()
        if not commit:
            raise Failure(f"{top} has no commit on its base branch {base}")
        warnings.append(f"no local branch {base}: create it from origin/{base} before importing")
    else:
        counts = git_out(top, "rev-list", "--left-right", "--count", f"refs/heads/{base}...refs/remotes/origin/{base}").split()
        if len(counts) == 2 and counts[1] != "0":
            warnings.append(f"local {base} is {counts[1]} commits behind origin/{base} as of the last fetch: update it before importing")
    refs = git_out(top, "for-each-ref", "--format=%(refname)").splitlines()
    heads = {r[len("refs/heads/"):] for r in refs if r.startswith("refs/heads/")}
    remotes = {r[len("refs/remotes/origin/"):] for r in refs if r.startswith("refs/remotes/origin/")} - {"HEAD"}
    tags = sorted(r[len("refs/tags/"):] for r in refs if r.startswith("refs/tags/"))
    uncommitted = len([l for l in git_out(top, "status", "--porcelain").splitlines() if l.strip()])
    if uncommitted:
        warnings.append(f"{uncommitted} uncommitted or untracked paths: the import takes committed {base} only")
    files = {f for f in git_out(top, "ls-files", "-z").split("\0") if f}
    submodules = []
    if ".gitmodules" in files:
        submodules = re.findall(r"^\s*path\s*=\s*(.+?)\s*$", read_text(os.path.join(top, ".gitmodules")), re.M)
    attributes = "\n".join(read_text(os.path.join(top, f)) for f in sorted(files) if f.split("/")[-1] == ".gitattributes")
    packages, workspace = read_packages(top, files, remote, warnings)
    return {
        "name": repo["name"], "src": top, "dest": repo["dest"], "remote": redact_url(remote), "base": base,
        "commit": commit, "commit_date": git_out(top, "log", "-1", "--format=%cs", commit).strip(),
        "other_branches": sorted((heads | remotes) - {base}), "tags": tags, "uncommitted": uncommitted,
        "submodules": submodules, "lfs": "filter=lfs" in attributes, "export_ignore": "export-ignore" in attributes,
        "ci": read_ci(top, files), "ecosystems": sorted({p["ecosystem"] for p in packages}),
        "workspace": workspace, "packages": packages, "warnings": warnings,
    }


def across(repos):
    names, tags, deps = defaultdict(set), defaultdict(set), defaultdict(lambda: defaultdict(set))
    for repo in repos:
        own = {(REGISTRY[p["ecosystem"]], p["name"]) for p in repo["packages"] if p["name"]}
        for key in own:
            names[key].add(repo["name"])
        for tag in repo["tags"]:
            tags[tag].add(repo["name"])
        for package in repo["packages"]:
            registry = REGISTRY[package["ecosystem"]]
            for dep, spec in package["deps"].items():
                if (registry, dep) in own or spec.startswith(LOCAL_SPEC_PREFIXES):
                    continue
                deps[(registry, dep)][repo["name"]].add(spec)
    package_names = [{"registry": r, "name": n, "repos": sorted(rs)} for (r, n), rs in sorted(names.items()) if len(rs) > 1]
    shared_tags = sorted(t for t, rs in tags.items() if len(rs) > 1)
    ranges = []
    for (registry, dep), by_repo in sorted(deps.items()):
        specs = set().union(*by_repo.values())
        if len(by_repo) > 1 and len(specs) > 1:
            ranges.append({"registry": registry, "name": dep, "specs": {r: sorted(s) for r, s in sorted(by_repo.items())}})
    return {"package_names": package_names, "tags": shared_tags, "dependency_ranges": ranges}


def viability(repos):
    publishing = [f"{r['name']} ({p['name']} {p['publishes']})" for r in repos for p in r["packages"] if p["publishes"]]
    ci = [f"{r['name']} {len(r['ci']['github']) + len(r['ci']['gitlab'])}" for r in repos]
    return {
        "same_writers": "ask the user: can the same people write to every repository, with no client or third party needing only one?",
        "path_deploys": "ask the user: can each deployment be selected by path in one CI? CI files per repository: " + ", ".join(ci),
        "no_publication_contract": ("fails: publication signals in " + ", ".join(publishing)) if publishing else
        "no publication signal in the files; ask whether a fork, a client or an outside consumer depends on one repository",
        "verdict": "not decided by the script: answer the questions, then apply project-layout's viability test",
    }


def target_state(target, repos):
    if not target:
        return {"path": "", "exists": False, "notes": ["no --target: commands use the placeholder <monorepo>"]}
    path = os.path.abspath(os.path.expanduser(target))
    for repo in repos:
        if path == repo["src"] or path.startswith(repo["src"] + os.sep):
            raise Failure(f"the target must not be inside a source repository: {repo['src']}")
    if not os.path.isdir(path):
        return {"path": path, "exists": False, "notes": ["target does not exist: create it with git init and a first commit before the first merge"]}
    top = git_out(path, "rev-parse", "--show-toplevel").strip()
    if not top or os.path.realpath(top) != os.path.realpath(path):
        return {"path": path, "exists": True, "notes": ["target is not the root of a Git repository: run git init there and make a first commit"]}
    notes = []
    if not git_out(path, "rev-parse", "--verify", "-q", "HEAD").strip():
        notes.append("target has no commit yet: make a first commit before the first merge")
    if git_out(path, "status", "--porcelain").strip():
        notes.append("target has uncommitted changes: commit or stash them first")
    taken = [r["dest"] for r in repos if os.path.lexists(os.path.join(path, r["dest"]))]
    if taken:
        notes.append("destinations already present in the target: " + ", ".join(taken))
    existing = {r[len("refs/tags/"):] for r in git_out(path, "for-each-ref", "--format=%(refname)", "refs/tags").splitlines()}
    clashes = sorted(f"{r['name']}-{t}" for r in repos for t in r["tags"] if f"{r['name']}-{t}" in existing)
    if clashes:
        notes.append("prefixed tags already in the target: " + sample(clashes))
    return {"path": path, "exists": True, "notes": notes}


def commands(repos, history, target, scratch):
    lines = [f"MONO={shlex.quote(target or '<monorepo>')} SCRATCH={shlex.quote(scratch or '<scratch>')}"]
    provenance = []
    today = datetime.date.today().isoformat()
    for repo in repos:
        name, dest, src, base = repo["name"], repo["dest"], shlex.quote(repo["src"]), shlex.quote(repo["base"])
        lines.append(f"# {name} -> {dest}")
        if history == "keep":
            clone = f'"$SCRATCH/{name}"'
            lines += [
                f"git clone --no-local --branch {base} -- {src} {clone}",
                f"git -C {clone} filter-repo --to-subdirectory-filter {dest} --tag-rename :{name}-",
                f'git -C "$MONO" fetch --tags {clone}',
                f'git -C "$MONO" fetch {clone} {base}',
                f'git -C "$MONO" merge --allow-unrelated-histories --no-edit -m "Import {name} into {dest}" FETCH_HEAD',
            ]
        else:
            lines += [
                f'mkdir -p "$MONO/{dest}"',
                f'git -C {src} archive --format=tar {repo["commit"]} | tar -x -C "$MONO/{dest}"',
            ]
            provenance.append(f"- `{dest}`: copied from {repo['remote'] or repo['src']} at {repo['commit']} ({repo['commit_date']}) on {today}")
    return lines, provenance


def repo_warnings(repo, history):
    warnings = list(repo["warnings"])
    if repo["submodules"]:
        warnings.append("submodules " + sample(repo["submodules"]) + (": git archive leaves them out" if history == "copy" else ": only their pointers are imported"))
    if repo["lfs"]:
        warnings.append("Git LFS: objects move separately (references/import.md)")
    if history == "copy" and repo["export_ignore"]:
        warnings.append("export-ignore attributes: git archive drops those paths")
    return warnings


def summary(report):
    out = [f"monorepo plan · {len(report['repos'])} repositories · history {report['history'] or 'not chosen'} · read only, nothing written"]
    for repo in report["repos"]:
        ci = repo["ci"]
        published = [f"{p['name']} ({p['publishes']})" for p in repo["packages"] if p["publishes"]]
        out += [
            "",
            f"{repo['name']}: {repo['src']} -> {repo['dest']}",
            f"  base {repo['base']} @{repo['commit'][:10]} · remote {repo['remote'] or 'none'}",
            f"  ecosystems {', '.join(repo['ecosystems']) or 'none found'}{' (already a workspace)' if repo['workspace'] else ''} · "
            f"packages {len(repo['packages'])}: {sample(p['name'] or p['path'] for p in repo['packages']) or '—'}",
            f"  publishes: {sample(published) or 'no signal'}",
            f"  tags {len(repo['tags'])} · other branches {len(repo['other_branches'])} · uncommitted {repo['uncommitted']}"
            f" · submodules {len(repo['submodules'])} · LFS {'yes' if repo['lfs'] else 'no'}",
            f"  CI: GitHub {len(ci['github'])}, GitLab {len(ci['gitlab'])} · secret names: {sample(ci['secret_names'], 5) or 'none'}",
        ]
        out += [f"  warn: {w}" for w in repo_warnings(repo, report["history"])]
    shared = report["across"]
    out += ["", "Across repositories",
            "  package names in two or more: " + (sample(f"{c['name']} [{c['registry']}] ({', '.join(c['repos'])})" for c in shared["package_names"]) or "none"),
            f"  tags in two or more: {len(shared['tags'])}" + (f" ({sample(shared['tags'])}); the <name>- prefix of --history keep keeps them apart" if shared["tags"] else ""),
            f"  dependency ranges that differ: {len(shared['dependency_ranges'])}" + (" · " + sample(
                (f"{c['name']} [{c['registry']}] " + "; ".join(f"{r} {' '.join(s)}" for r, s in c["specs"].items()) for c in shared["dependency_ranges"]), 2)
                if shared["dependency_ranges"] else "")]
    v = report["viability"]
    out += ["", "Viability (project-layout references/migrate.md, three conditions)",
            f"  1 same writers: {v['same_writers']}", f"  2 path-selected deploys: {v['path_deploys']}",
            f"  3 no publication contract: {v['no_publication_contract']}", f"  verdict: {v['verdict']}"]
    out += ["", "Target: " + (report["target"]["path"] or "not given")] + [f"  note: {n}" for n in report["target"]["notes"]]
    if report["history"]:
        out += ["", f"Commands (history {report['history']}), in order, one merge per repository:"] + [f"  {c}" for c in report["commands"]]
        if report["history"] == "keep":
            out.append("  needs git-filter-repo; check it with flow-build's check_package.py before installing it")
        if report["provenance"]:
            out += ["Provenance lines for _support/docs/monorepo-import.md:"] + [f"  {p}" for p in report["provenance"]]
    else:
        out += ["", "No commands: choose --history keep (with Git history) or copy (current state with provenance)."]
    out.append("Full detail: --out FILE writes it as JSON.")
    return "\n".join(out) + "\n"


def cmd_plan(args):
    specs = parse_repo_args(args.repo or [])
    repos = [inventory(spec) for spec in specs]
    target = target_state(args.target, repos)
    report = {"history": args.history or "", "repos": repos, "across": across(repos), "viability": viability(repos), "target": target}
    report["commands"], report["provenance"] = commands(repos, args.history, target["path"], args.scratch) if args.history else ([], [])
    if args.out:
        with open(args.out, "w", encoding="utf-8") as handle:
            json.dump(report, handle, indent=2, ensure_ascii=False)
            handle.write("\n")
    if args.json:
        json.dump(report, sys.stdout, indent=2, ensure_ascii=False)
        sys.stdout.write("\n")
    else:
        sys.stdout.write(summary(report))
        if args.out:
            print(f"wrote {args.out}")
    return 0


def build_parser():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command")
    p = sub.add_parser("plan", help="inventory, collisions, viability and import commands; writes nothing")
    p.add_argument("--repo", action="append", help="<path>=<dest>: a local clone and its directory in the monorepo, such as apps/web (repeatable; dest defaults to the folder name)")
    p.add_argument("--target", help="the monorepo's local directory, existing or not")
    p.add_argument("--history", choices=("keep", "copy"), help="keep: import with Git history; copy: current state with provenance")
    p.add_argument("--scratch", help="directory for the disposable clones of --history keep")
    p.add_argument("--json", action="store_true", help="print the full detail as JSON instead of the summary")
    p.add_argument("--out", help="also write the full detail as JSON to this file")
    return parser


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    if argv and argv[0] not in SUBCOMMANDS and argv[0] not in ("-h", "--help"):
        argv.insert(0, "plan")
    args = build_parser().parse_args(argv)
    if not args.command:
        build_parser().print_help()
        return 0
    try:
        return cmd_plan(args)
    except Failure as error:
        print(f"error: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
