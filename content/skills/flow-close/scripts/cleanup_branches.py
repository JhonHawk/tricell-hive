#!/usr/bin/env python3
"""Plan and optionally execute branch and worktree cleanup for flow-close.

Usage:
  python3 cleanup_branches.py --repo DIR --base BRANCH [--env-branch BRANCH]...
                              [--active-branch BRANCH]... [--open-pr-base BRANCH]...
                              [--merged-pr BRANCH=SHA]... [--candidate BRANCH]...
                              [--worktree BRANCH PATH]... [--destination FINGERPRINT]
                              [--apply | --verify | --resume]

By default runs in dry-run mode and builds a JSON plan of `worktrees` and
`branches` with their action (`remove_worktree`, `delete_branch`, or `keep`)
and reason, and `base_update` with what would happen to the base in the main
checkout (`fast_forward`, `current` or `keep`, judged from the refs already
fetched). With `--apply`, it first fetches the base from origin and
fast-forwards the main checkout's base when that checkout is on it, has no
commits missing from origin, and no incoming file is changed, untracked or
ignored there; then it executes only the safe removals and deletions.

`--verify` reports exact resource status without changing Git. `--apply` adds
that status as read-back. `--resume` reads one authorized resource row from
stdin and acts on that resource alone, without updating the base.

Every mode writes its JSON result to `--out FILE`, or to a new file in the
system's temporary folder, and prints a short summary that names that file;
`--json` prints the JSON instead. `--merged-prs-file FILE` reads the rows of
merged_prs.py (`[{"branch": ..., "oid": ...}]`) as `--merged-pr` values. A plan
or an apply drops each merged PR branch that is neither a local branch, nor a
worktree's branch, nor advertised by origin, and counts it in `swept_absent`.

In both modes `stray_clones` lists each full clone of the same origin under the
worktree folders of the main checkout and of its parent folder, with its
branch, whether it holds changes and how many commits are on no remote. The
helper never removes, moves or switches a clone; a folder or entry it
cannot read is listed with `error` instead.
"""

import argparse
import filecmp
import fnmatch
import hashlib
import json
import os
import pathlib
import re
import select
import shutil
import stat
import subprocess
import sys
import tempfile
import time
from urllib.parse import unquote, urlsplit

DISPOSABLE_BUILD_DIRS = {"node_modules", ".venv", "venv", "dist", "build", ".next", "target", "out", "coverage",
                         ".dart_tool", ".gradle", "storybook-static", "Pods", ".symlinks", ".cxx", ".kotlin"}
DISPOSABLE_CACHE_DIRS = {".turbo", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache"}
DISPOSABLE_FILE_GLOBS = ("*.tsbuildinfo", "next-env.d.ts", "*.pyc", ".DS_Store", ".flutter-plugins",
                         ".flutter-plugins-dependencies", "GeneratedPluginRegistrant.*", "gradlew", "gradlew.bat",
                         "gradle-wrapper.jar", "Generated.xcconfig", "flutter_export_environment.sh")
DISPOSABLE_PATH_PAIRS = {("flutter", "ephemeral"), ("Flutter", "ephemeral")}
SECRET_FILE_GLOBS = (".env", ".env.*", "*.env", "local.properties")
SECRET_DIR = ("_support", "secrets")
UNIQUE_WALK_LIMIT = 2000


def run_git(repo, *args, timeout=None, input_data=None, errors=None):
    git = shutil.which("git") or "git"
    try:
        proc = subprocess.run(
            [git, "-C", str(repo), *args],
            **({"stdin": subprocess.DEVNULL} if input_data is None else {"input": input_data}),
            capture_output=True,
            text=True,
            errors=errors,
            timeout=timeout,
        )
    except subprocess.TimeoutExpired:
        return 124, "", "Git command timed out"
    return proc.returncode, proc.stdout, proc.stderr.strip()


DOCKER_DESKTOP_CONTEXT = "desktop-linux"
DOCKER_ERRORS = (OSError, subprocess.TimeoutExpired, ValueError, AttributeError, TypeError)


def docker_output(docker, context, *args):
    proc = subprocess.run([docker, *(["--context", context] if context else []), *args], stdin=subprocess.DEVNULL,
                          capture_output=True, text=True, errors="surrogateescape", timeout=15)
    if proc.returncode != 0:
        raise ValueError(proc.stderr.strip() or "docker failed")
    return proc.stdout


def context_mounts(docker, context):
    """What a context's containers mount. None when it lists some and does not describe them, tried twice since
    one can go away after the list; a context that does not answer raises."""
    listed = False
    for _ in range(2):
        try:
            ids = docker_output(docker, context, "ps", "-aq").split()
            listed = listed or bool(ids)
            return container_mounts(docker, context, ids)
        except DOCKER_ERRORS:
            if not listed:
                raise
    return None


def container_mounts(docker, context, ids):
    containers = json.loads(docker_output(docker, context, "inspect", *ids)) if ids else []
    mounts, volumes = [], {}
    for container in containers:
        name = container.get("Name", "").lstrip("/")
        for mount in container.get("Mounts") or []:
            if mount.get("Type") == "volume" and mount.get("Name"):
                volumes.setdefault(mount["Name"], []).append(name)
            elif mount.get("Source"):
                mounts.append((name, mount["Source"]))
    for volume in json.loads(docker_output(docker, context, "volume", "inspect", *volumes)) if volumes else []:
        options = volume.get("Options") or {}
        if "bind" in (options.get("o") or "").split(",") and options.get("device"):
            mounts += [(name, options["device"]) for name in volumes.get(volume.get("Name"), [])]
    return mounts


def default_container_mounts():
    """Returns 0 only when Docker Desktop's containers were read, since only its VM is exempted; the
    mounts also hold those of the current context, which keep a worktree whatever the engine. They are
    None when a context has containers whose mounts it does not say."""
    docker = shutil.which("docker")
    if not docker:
        return 1, []
    code, mounts = 0, []
    for context in (None, DOCKER_DESKTOP_CONTEXT):
        try:
            found = context_mounts(docker, context)
        except DOCKER_ERRORS:
            code = 1 if context else code
            continue
        if found is None:
            return 1, None
        mounts += found
    return code, sorted(set(mounts))


def default_process_state():
    return (*default_lsof_runner(), default_container_mounts())


def default_lsof_runner():
    lsof = shutil.which("lsof")
    if not lsof:
        return 1, "lsof not found"
    try:
        proc = subprocess.run(
            [lsof, "-nP", "-F0pcn"],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            errors="surrogateescape",
            timeout=15,
        )
    except (OSError, subprocess.TimeoutExpired):
        return 1, "lsof failed"
    if proc.returncode != 0 or proc.stderr:
        return 1, proc.stderr.strip() or "lsof failed"
    return 0, proc.stdout


def parse_worktrees(repo):
    code, out, err = run_git(repo, "worktree", "list", "--porcelain", "-z")
    if code != 0:
        raise RuntimeError(err or "git worktree list failed")
    items = []
    current = {}
    for line in out.split("\0"):
        if not line:
            if current:
                items.append(current)
                current = {}
            continue
        if line.startswith("worktree "):
            current["path"] = line[len("worktree ") :]
        elif line.startswith("HEAD "):
            current["head"] = line[len("HEAD ") :].strip()
        elif line.startswith("branch "):
            ref = line[len("branch ") :].strip()
            if ref.startswith("refs/heads/"):
                current["branch"] = ref[len("refs/heads/") :]
            else:
                current["branch"] = ref
        elif line == "bare":
            current["bare"] = True
        elif line == "locked" or line.startswith("locked "):
            current["locked"] = True
    if current:
        items.append(current)
    return items


def is_disposable_ignored_path(rel_path):
    parts = pathlib.PurePosixPath(rel_path.strip("/")).parts
    if not parts:
        return False
    if any(p in DISPOSABLE_BUILD_DIRS or p in DISPOSABLE_CACHE_DIRS for p in parts):
        return True
    if any(parts[i:i + 2] in DISPOSABLE_PATH_PAIRS for i in range(len(parts) - 1)):
        return True
    name = parts[-1]
    return any(fnmatch.fnmatch(name, pat) for pat in DISPOSABLE_FILE_GLOBS)


def dir_matches_main(main_dir, wt_dir):
    if not main_dir.is_dir() or not wt_dir.is_dir():
        return False
    def raise_walk_error(error):
        raise error

    for root, dirs, files in os.walk(wt_dir, onerror=raise_walk_error):
        rel = pathlib.Path(root).relative_to(wt_dir)
        target_root = main_dir / rel
        if target_root.is_symlink() or not target_root.is_dir():
            return False
        for dname in dirs:
            if (pathlib.Path(root) / dname).is_symlink() or (target_root / dname).is_symlink():
                return False
        for fname in files:
            wfile = pathlib.Path(root) / fname
            mfile = target_root / fname
            if (wfile.is_symlink() or mfile.is_symlink() or not mfile.is_file()
                    or not wfile.is_file() or not filecmp.cmp(str(mfile), str(wfile), shallow=False)):
                return False
    return True


def matches_main_checkout(main_path, wt_path, rel_path):
    if not main_path:
        return False
    parts = pathlib.PurePosixPath(rel_path).parts
    if not parts or "/" in parts or ".." in parts:
        return False
    m_target, w_target = pathlib.Path(main_path), pathlib.Path(wt_path)
    try:
        for part in parts:
            m_target, w_target = m_target / part, w_target / part
            if any(stat.S_ISLNK(target.lstat().st_mode) for target in (m_target, w_target)):
                return False
    except FileNotFoundError:
        return False
    if w_target.is_file():
        return m_target.is_file() and filecmp.cmp(str(m_target), str(w_target), shallow=False)
    if w_target.is_dir():
        return dir_matches_main(m_target, w_target)
    return False


def is_secret_path(rel_path):
    parts = pathlib.PurePosixPath(rel_path.strip("/")).parts
    if any(parts[i:i + 2] == SECRET_DIR for i in range(len(parts) - 1)) and len(parts) > 2:
        return True
    return bool(parts) and any(fnmatch.fnmatch(parts[-1], pat) for pat in SECRET_FILE_GLOBS)


def main_links(main_path, rel):
    """A main checkout path that is a symlink may resolve into the worktree, whose removal would break it."""
    if not main_path:
        return False
    target = pathlib.Path(main_path)
    for part in pathlib.PurePosixPath(rel).parts:
        target = target / part
        if target.is_symlink():
            return True
        if not target.exists():
            return False
    return False


def sort_ignored_file(main_path, wt_path, rel, rescue, unique):
    secret = is_secret_path(rel)
    if not secret and is_disposable_ignored_path(rel):
        return
    mode = (pathlib.Path(wt_path) / rel).lstat().st_mode
    if not stat.S_ISREG(mode) and not stat.S_ISDIR(mode):
        unique.append(rel)
    elif matches_main_checkout(main_path, wt_path, rel):
        return
    elif secret and stat.S_ISREG(mode) and not main_links(main_path, rel):
        rescue.append(rel)
    else:
        unique.append(rel)


def unique_ignored_files(main_path, wt_path, rel, rescue, unique):
    root = pathlib.Path(wt_path)
    for current, dirs, files in os.walk(root / rel, onerror=lambda error: (_ for _ in ()).throw(error)):
        for name in sorted(files) + sorted(d for d in dirs if (pathlib.Path(current) / d).is_symlink()):
            sort_ignored_file(main_path, wt_path, (pathlib.Path(current) / name).relative_to(root).as_posix(),
                              rescue, unique)
            if len(rescue) + len(unique) > UNIQUE_WALK_LIMIT:
                unique.append(f"{rel} (more files)")
                return
        dirs[:] = [d for d in dirs if not (pathlib.Path(current) / d).is_symlink()
                   and not is_disposable_ignored_path((pathlib.Path(current) / d).relative_to(root).as_posix())]


SECRET_SEARCH_SKIPS = ("node_modules", ".venv", "venv", "Pods", ".symlinks", ".gradle", ".dart_tool",
                       *sorted(DISPOSABLE_CACHE_DIRS))


def secret_files_in(checkout):
    """Secret-named ignored files at any depth, such as `build/.env` that a folder entry would hide, outside
    dependency folders whose packages ship sample `.env` files."""
    specs = [f":(glob)**/{pat}" for pat in SECRET_FILE_GLOBS] + [f":(glob)**/{'/'.join(SECRET_DIR)}/**"]
    specs += [f":(exclude,glob)**/{name}/**" for name in SECRET_SEARCH_SKIPS]
    code, out, err = run_git(checkout, "--no-optional-locks", "ls-files", "--others", "--ignored",
                             "--exclude-standard", "-z", "--", *specs, timeout=120)
    if code != 0:
        raise OSError(err or "git ls-files failed")
    return [rel for rel in out.split("\0") if rel]


def main_secret_link_into(main_path, wt_path):
    """A secret-named link in the main checkout that resolves into the worktree, such as `.env -> <wt>/api/.env`."""
    if not main_path:
        return None
    prefix = os.path.realpath(wt_path).rstrip("/") + "/"
    for rel in secret_files_in(main_path):
        path = pathlib.Path(main_path) / rel
        if path.is_symlink() and os.path.realpath(path).startswith(prefix):
            return rel
    return None


def inspect_worktree_cleanliness(main_path, wt_path):
    code, out, err = run_git(wt_path, "--no-optional-locks", "status", "--ignored=matching",
                             "--untracked-files=all", "--porcelain=v1", "-z")
    if code != 0:
        return False, f"git status failed: {err}", []
    rescue, unique = [], []
    try:
        for line in out.split("\0"):
            if len(line) < 4:
                continue
            status = line[:2]
            rel = line[3:]
            if status == "??":
                return False, f"untracked entry: {rel}", []
            if status != "!!":
                return False, f"uncommitted change ({status.strip()}): {rel}", []
            path = pathlib.Path(wt_path) / rel
            if path.is_dir() and not path.is_symlink():
                if not is_disposable_ignored_path(rel) and not matches_main_checkout(main_path, wt_path, rel):
                    unique_ignored_files(main_path, wt_path, rel.rstrip("/"), rescue, unique)
            else:
                sort_ignored_file(main_path, wt_path, rel, rescue, unique)
        for rel in secret_files_in(wt_path):
            if is_disposable_ignored_path(rel) and rel not in rescue:
                sort_ignored_file(main_path, wt_path, rel, rescue, unique)
        linked = main_secret_link_into(main_path, wt_path)
        if linked:
            unique.append(f"{linked} (main checkout link into the worktree)")
    except OSError:
        return False, "git status failed: cannot verify ignored material", []
    unique = list(dict.fromkeys(unique))
    if unique:
        return False, f"non-disposable ignored entry differs from main checkout: {', '.join(unique)}", []
    return True, None, list(dict.fromkeys(rescue))


def rescue_name(branch, rel):
    parts = pathlib.PurePosixPath(rel).parts
    for i in range(len(parts) - 1):
        if parts[i:i + 2] == SECRET_DIR:
            parts = parts[i + 2:]
            break
    return f"{branch.replace('/', '-')}-{'-'.join(parts)}"


def ensure_ignored(main, names):
    """Each destination is checked, since a negated pattern can unignore one file of an ignored folder."""
    paths = ["/".join(SECRET_DIR) + "/" + name for name in names]
    def ignored():
        codes = [run_git(main, "check-ignore", "-q", "--no-index", "--", path)[0] for path in paths]
        if any(code not in (0, 1) for code in codes):
            raise OSError("check-ignore failed")
        return all(code == 0 for code in codes)
    if ignored():
        return
    code, common, _ = run_git(main, "rev-parse", "--path-format=absolute", "--git-common-dir")
    if code != 0:
        raise OSError("git common dir unavailable")
    exclude = pathlib.Path(common.strip(), "info", "exclude")
    exclude.parent.mkdir(parents=True, exist_ok=True)
    with exclude.open("a") as handle:
        handle.write(f"\n/{'/'.join(SECRET_DIR)}/\n")
    if not ignored():
        raise OSError("secret folder is not ignored")


def ensure_secret_dir(main, names):
    ensure_ignored(main, names)
    target = pathlib.Path(main, *SECRET_DIR)
    target.mkdir(parents=True, exist_ok=True)
    target.chmod(0o700)
    return target


def copy_regular_file(source, dest):
    fd = os.open(source, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0))
    with os.fdopen(fd, "rb") as src:
        if not stat.S_ISREG(os.fstat(src.fileno()).st_mode):
            raise OSError("not a regular file")
        out_fd = os.open(dest, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        try:
            with os.fdopen(out_fd, "wb") as out:
                shutil.copyfileobj(src, out)
        except OSError:
            dest.unlink(missing_ok=True)
            raise
    os.chmod(dest, 0o600)


def rescue_files(main, wt_path, branch, rels):
    """Copies only: `git worktree remove` deletes the originals, so a refused removal keeps both copies."""
    if not rels:
        return None, []
    if not main:  # a bare repository has no checkout to keep them in
        return "rescue_failed", []
    try:
        target = ensure_secret_dir(main, [rescue_name(branch, rel) for rel in rels])
    except OSError:
        return "rescue_failed", []
    moved = []
    for rel in rels:
        source, dest = pathlib.Path(wt_path) / rel, target / rescue_name(branch, rel)
        try:
            if dest.exists() or dest.is_symlink():
                if (dest.is_file() and not dest.is_symlink() and source.is_file() and not source.is_symlink()
                        and filecmp.cmp(str(source), str(dest), shallow=False)):
                    continue
                return "rescue_target_exists", moved
            copy_regular_file(source, dest)
        except OSError:
            return "rescue_failed", moved
        moved.append(str(dest))
    return None, moved


DOCKER_DESKTOP_DISK = os.path.expanduser("~/Library/Containers/com.docker.docker/Data/vms/")
VM_COMMAND = "com.apple.Virtua"


def worktree_has_active_path(wt_path, lsof_code, lsof_out, container_mounts=None):
    """Docker Desktop's VM keeps file-sharing handles after its containers stop, so it holds a worktree
    only while a container, running or stopped, mounts a path inside it."""
    if lsof_code != 0:
        return True, "process check could not run (lsof unavailable or failed)"
    real_wt = os.path.realpath(wt_path)
    prefix = real_wt.rstrip("/") + "/"

    def inside(path):
        path = os.path.realpath(path)
        return path == real_wt or path.startswith(prefix)

    mounts_code, mounts = container_mounts or (1, [])
    if mounts is None:
        return True, "container check could not run (docker lists containers and does not say what they mount)"
    mounting = sorted({name for name, source in mounts if inside(source)})
    if mounting:
        return True, f"container mounts worktree: {', '.join(mounting)}"
    no_container_reaches = mounts_code == 0 and not any(
        prefix.startswith(os.path.realpath(source).rstrip("/") + "/") for _, source in mounts)
    holders, docker_vms, pid, command = {}, set(), None, ""
    for field in lsof_out.split("\0"):
        field = field.lstrip("\n")
        if field.startswith("p"):
            pid, command = field[1:], ""
        elif field.startswith("c"):
            command = field[1:]
        elif field.startswith("n/"):
            if command.startswith(VM_COMMAND) and field[1:].startswith(DOCKER_DESKTOP_DISK) and field.endswith(".raw"):
                docker_vms.add(pid)
            if inside(field[1:]):
                holders[pid] = command
    if not holders or (no_container_reaches and set(holders) <= docker_vms):
        return False, None
    named = ", ".join(f"{command or 'unknown'} ({pid})" for pid, command in sorted(holders.items())[:3])
    named += f" +{len(holders) - 3} more" if len(holders) > 3 else ""
    return True, f"running process uses worktree: {named}"


def read_agents_env_branches(repo):
    agents_file = pathlib.Path(repo) / "AGENTS.md"
    if not agents_file.is_file():
        return set()
    envs = set()
    for line in agents_file.read_text(encoding="utf-8").splitlines():
        m = re.match(r"^\s*-\s*Environments:\s*(.+?)\s*$", line)
        if not m:
            continue
        for part in re.split(r"\s*(?:→|->|,)\s*", m.group(1)):
            name = part.strip()
            if name:
                envs.add(name)
    return envs


FAST_FORWARD = re.compile(r"(?:merge|pull|fetch)\b.*: [Ff]ast-forward\b")


def base_holding(repo, base_ref, tip):
    """The commit where the base is now, when it holds the tip."""
    code, oid, _ = run_git(repo, "rev-parse", "--verify", "--quiet", base_ref)
    oid = oid.strip()
    held = code == 0 and OID.fullmatch(oid) and run_git(repo, "merge-base", "--is-ancestor", tip, oid)[0] == 0
    return oid if held else None


def fast_forwarded_into(repo, fetched_base, ref, pr_head, tip):
    """Whether the branch only fast-forwarded from its merged PR head to a tip that the fetched base holds.
    Its reflog tells: a newer branch of the same name, or one reset after a dropped commit, can have that tip too."""
    if not fetched_base or not base_holding(repo, fetched_base, tip):
        return False
    _, moves, _ = run_git(
        repo, "log", "--walk-reflogs", "--no-show-signature", "--format=%H %gs", ref, "--", errors="replace"
    )
    for oid, _, move in (line.partition(" ") for line in moves.splitlines()):
        if oid == pr_head:
            return True
        if not FAST_FORWARD.match(move):
            return False
    return False


def branch_plan(repo, branch, base, expected, pr_merged, origin, origin_issue, heads=None, fetched_base=None):
    ref = full_branch(repo, branch)
    code, out, _ = run_git(repo, "for-each-ref", "--format=%(objectname)%09%(refname)", ref)
    local_status, local_oid = observed_ref(code, out, ref, None)
    entry = {"branch": branch, "action": "keep", "authorized_oid": expected,
             "local_oid": local_oid, "remote_oid": None}
    if local_status == "unverified":
        return {**entry, "reason": "local_ref_unavailable"}
    if origin_issue and origin_issue != "no_origin":
        return {**entry, "reason": origin_issue}
    remote_status, remote_oid, reason = (
        remote_ref(repo, origin, ref, heads) if origin else ("unverified", None, "no_origin")
    )
    entry.update(remote_oid=remote_oid, remote_status=remote_status)
    if reason not in (None, "remote_ref_not_advertised", "no_origin"):
        return {**entry, "reason": reason}

    if expected:
        if local_oid and local_oid != expected:
            if not pr_merged or not fast_forwarded_into(repo, fetched_base, ref, expected, local_oid):
                reason = "local branch head differs from merged PR headRefOid" if pr_merged else "head_changed"
                return {**entry, "reason": reason}
            entry["base_ref"] = fetched_base
        if remote_oid and remote_oid != expected:
            reason = "remote branch head differs from merged PR headRefOid" if pr_merged else "head_changed"
            return {**entry, "reason": reason}
    if not pr_merged:
        if not local_oid:
            return {**entry, "reason": "ownership_unverified" if remote_oid else "no_branch"}
        if remote_oid and remote_oid != local_oid:
            return {**entry, "reason": "head_changed"}
        base_ref = full_branch(repo, base)
        if not base_holding(repo, base_ref, local_oid):
            return {**entry, "reason": "branch has commits not merged into base"}
        entry.update(base_ref=base_ref, authorized_oid=local_oid)
        if origin and remote_status != "absent":
            return {**entry, "reason": reason or "remote_integration_not_atomic"}
    if not local_oid and not remote_oid:
        return {**entry, "reason": "no_branch"}
    return {**entry, "action": "delete_branch", "has_local": bool(local_oid),
            "delete_remote": bool(remote_oid), "reason": "merged into base"}


def plan_cleanup(
    repo,
    base="development",
    env_branches=None,
    active_branches=None,
    open_pr_bases=None,
    merged_prs=None,
    candidates=None,
    lsof_runner=None,
    destination=None,
    candidate_oid=None,
    heads=None,
    read_origin=False,
    fetched_base=None,
):
    env_branches = set(env_branches or []) | read_agents_env_branches(repo)
    active_branches = set(active_branches or [])
    open_pr_bases = set(open_pr_bases or [])
    scopes = dict.fromkeys(candidates or [], candidate_oid)
    scopes.update(merged_prs or {})
    lsof_runner = lsof_runner or default_process_state

    worktrees = parse_worktrees(repo)
    main_checkout = first_checkout(worktrees)
    protected = {base, "master", "main"} | env_branches
    origin, origin_issue = single_origin(repo) if scopes or read_origin else (None, None)
    current_destination = fingerprint(origin) if origin else None
    if destination and destination != current_destination:
        if origin_issue in (None, "no_origin"):
            origin_issue = IDENTITY_CHANGED

    code, out, _ = run_git(repo, "for-each-ref", "--format=%(refname:strip=2)", "refs/heads")
    if code != 0:
        raise ValueError("local branch inventory unavailable")
    branches = set(out.splitlines()) | scopes.keys()
    looked_up = (branches - protected - open_pr_bases - active_branches) & scopes.keys()
    if heads is None and origin and not origin_issue and looked_up:
        heads = remote_heads(repo, origin)
    branch_plans = {}
    for branch in sorted(branches - protected):
        if branch in open_pr_bases:
            reason = "used as base of an open pull request"
        elif branch in active_branches:
            reason = "named in active work/checkpoint"
        elif branch not in scopes:
            reason = "branch is not in merged PRs or explicit cleanup candidates"
        else:
            branch_plans[branch] = branch_plan(
                repo, branch, base, scopes[branch], branch in (merged_prs or {}), origin, origin_issue, heads,
                fetched_base,
            )
            continue
        branch_plans[branch] = {"branch": branch, "action": "keep", "reason": reason}

    wt_plans = []
    processes = lsof_runner() if any(wt.get("branch") in scopes for wt in worktrees[1:]) else (0, "")
    for idx, wt in enumerate(worktrees):
        branch, path = wt.get("branch"), wt["path"]
        entry = branch_plans.get(branch, {})
        if idx == 0:
            if entry.get("action") == "delete_branch":
                entry.update(action="keep", reason="protected_worktree")
            continue
        if branch in protected:
            reason = "protected branch"
        elif branch is None:
            reason = "detached HEAD worktree"
        elif entry.get("action") != "delete_branch":
            reason = entry.get("reason", "remaining")
        elif wt.get("locked"):
            reason = "worktree_locked"
        else:
            busy, reason = worktree_has_active_path(path, *processes)
            if not busy:
                clean, reason, rescue = inspect_worktree_cleanliness(main_checkout, path)
                if clean:
                    wt_plans.append({"path": path, "branch": branch, "action": "remove_worktree",
                                     "reason": "clean merged worktree", "rescue": rescue})
                    continue
        if entry.get("action") == "delete_branch":
            entry.update(action="keep", reason=reason)
        wt_plans.append({"path": path, "branch": branch, "action": "keep", "reason": reason})

    return {
        "repo": str(repo), "base": base, "main_checkout": main_checkout,
        "repository": repository_identity(repo), "destination": destination or current_destination,
        "destination_issue": origin_issue, "worktrees": wt_plans, "branches": list(branch_plans.values()),
    }


def apply_cleanup(repo, plan):
    errors, removed_worktrees, deleted_branches, remote_deleted = [], [], [], []
    local_deleted, rescued = [], []
    metadata_retained = []
    origin, issue = single_origin(repo)

    def retain(entry, reason):
        entry.update(action="keep", reason=reason)
        errors.append(f"cleanup {entry['branch']}: {reason}")

    if plan["destination_issue"] not in (None, "no_origin"):
        errors.append(plan["destination_issue"])
    for entry in plan["branches"]:
        if entry["action"] != "delete_branch":
            continue
        branch, local_oid, remote_oid = entry["branch"], entry["local_oid"], entry["remote_oid"]
        if not plan["repository"] or repository_identity(repo) != plan["repository"]:
            retain(entry, IDENTITY_CHANGED)
            continue
        actual_destination = fingerprint(origin) if origin else None
        if issue not in (None, "no_origin") or actual_destination != plan["destination"]:
            retain(entry, issue or IDENTITY_CHANGED)
            continue
        ref = full_branch(repo, branch)
        base_ref = entry.get("base_ref")
        if base_ref and not base_holding(repo, base_ref, local_oid):
            retain(entry, "integration_unverified")
            continue
        code, out, _ = run_git(repo, "for-each-ref", "--format=%(objectname)%09%(refname)", ref)
        if observed_ref(code, out, ref, None) != (("present", local_oid) if local_oid else ("absent", None)):
            retain(entry, "head_changed")
            continue
        status, oid, reason = remote_ref(repo, origin, ref) if origin else ("unverified", None, "no_origin")
        if (reason not in (None, "remote_ref_not_advertised", "no_origin")
                or (status, oid) != (entry["remote_status"], remote_oid)):
            retain(entry, reason or "head_changed")
            continue
        inventory = worktree_inventory(repo)
        planned = {wt["path"]: wt for wt in plan["worktrees"]
                   if wt["branch"] == branch and wt["action"] == "remove_worktree"}
        attached = {path for path, wt in (inventory or {}).items() if wt.get("branch") == branch}
        if inventory is None or detached_operation_present(inventory):
            retain(entry, "worktree_unverified")
            continue
        if attached != planned.keys() or len(attached) > 1:
            retain(entry, "worktree_ownership_changed")
            continue
        for path, wt in planned.items():
            item = inventory[path]
            main = first_checkout(inventory.values())
            current, head, _ = run_git(path, "symbolic-ref", "--quiet", "HEAD")
            located, root, _ = run_git(path, "rev-parse", "--show-toplevel")
            if (
                path == main or item.get("head") != local_oid or item.get("bare")
                or repository_identity(path) != plan["repository"] or current != 0 or head.rstrip("\n") != ref
                or located != 0 or root.rstrip("\n") != path
            ):
                blocker = "worktree_ownership_changed"
            elif item.get("locked"):
                blocker = "worktree_locked"
            else:
                clean, reason, rescue = inspect_worktree_cleanliness(main, path)
                busy, cwd_reason = worktree_has_active_path(path, *default_process_state()) if clean else (False, None)
                blocker = safe_blocker(cwd_reason or reason) if busy or not clean else None
                if not blocker:
                    blocker, moved = rescue_files(main, path, branch, rescue)
                    rescued += moved
            if not blocker:
                code, _, _ = run_git(repo, "worktree", "remove", "--", path)
                blocker = "worktree_remove_refused" if code else None
            if blocker:
                wt.update(action="keep", reason=blocker)
                retain(entry, blocker)
                break
            removed_worktrees.append(path)
        if entry["action"] == "keep":
            continue
        inventory = worktree_inventory(repo)
        if not local_deletion_safe(inventory, branch):
            retain(entry, "worktree_unverified" if inventory is None else "worktree_ownership_changed")
            continue
        if remote_oid:
            deleted = delete_remote_ref(repo, origin, ref, remote_oid)
            if not deleted:
                retain(entry, "cleanup_refused")
                continue
            remote_deleted.append(branch)
            if not prune_tracking_ref(repo, origin, branch, ref, remote_oid):
                metadata_retained.append({"branch": branch, "kind": "remote_tracking_ref"})
        if local_oid:
            inventory = worktree_inventory(repo)
            if not local_deletion_safe(inventory, branch):
                retain(entry, "worktree_unverified" if inventory is None else "worktree_ownership_changed")
                continue
            if base_ref:
                base_oid = base_holding(repo, base_ref, local_oid)
                if not base_oid:
                    retain(entry, "integration_unverified")
                    continue
                code, _, _ = run_git(
                    repo, "update-ref", "--no-deref", "--stdin",
                    input_data=f"verify {base_ref} {base_oid}\ndelete {ref} {local_oid}\n",
                )
            else:
                code, _, _ = run_git(repo, "update-ref", "--no-deref", "-d", ref, local_oid)
            if code != 0:
                retain(entry, "local_delete_refused")
                continue
            current = worktree_inventory(repo)
            if not local_deletion_safe(current, branch):
                restored = (
                    repository_identity(repo) == plan["repository"]
                    and run_git(repo, "update-ref", "--no-deref", ref, local_oid, "")[0] == 0
                )
                if not restored:
                    local_deleted.append(branch)
                blocker = "worktree_unverified" if current is None else "worktree_ownership_changed"
                retain(entry, blocker if restored else "local_recovery_unverified")
                continue
            local_deleted.append(branch)
            if not prune_branch_config(repo, branch, ref):
                metadata_retained.append({"branch": branch, "kind": "local_branch_config"})
        deleted_branches.append(branch)

    return {
        "ok": not errors, "removed_worktrees": removed_worktrees,
        "deleted_branches": deleted_branches, "remote_deleted": remote_deleted,
        "local_deleted": local_deleted, "metadata_retained": metadata_retained, "errors": errors,
        "rescued": rescued,
    }


def main_checkout_of(repo):
    return first_checkout(parse_worktrees(repo))


def first_checkout(worktrees):
    """The main checkout, which Git lists before the other worktrees, or None in a bare repository."""
    main = next(iter(worktrees), None)
    return main["path"] if main and not main.get("bare") else None


STRAY_CLONE_DIRS = (".worktrees", ".claude/worktrees", ".grok/worktrees")
SCP_LIKE_URL = re.compile(r"^(?:[^@/]+@)?([^:/]+):(?!//)(.+)$")


def normalize_remote(url):
    """Compare remotes by host and path, without scheme, user or `.git` suffix."""
    url = (url or "").strip()
    if not url:
        return None
    if url.startswith("file://"):
        url = url[len("file://"):]
    if "://" in url:
        rest = url.split("://", 1)[1]
        host, _, path = rest.partition("/")
        key = host.rsplit("@", 1)[-1].lower() + "/" + path
    elif os.path.isabs(url) or url.startswith("."):
        key = os.path.realpath(url)
    else:
        match = SCP_LIKE_URL.match(url)
        key = (match.group(1).lower() + "/" + match.group(2)) if match else url
    key = key.rstrip("/")
    if key.endswith(".git"):
        key = key[: -len(".git")]
    return key.rstrip("/")


def plan_stray_clones(main_checkout):
    """Full clones of this repository's origin under its worktree folders."""
    if not main_checkout:
        return []
    code, origin, _ = run_git(main_checkout, "config", "--get", "remote.origin.url")
    target = normalize_remote(origin) if code == 0 else None
    if not target:
        return []
    main = pathlib.Path(main_checkout)
    folders = [main / rel for rel in STRAY_CLONE_DIRS] + [main.parent / ".worktrees"]
    clones, seen = [], set()
    for folder in folders:
        try:
            if not folder.is_dir():
                continue
            entries = sorted(folder.iterdir())
        except OSError as exc:
            clones.append({"path": str(folder), "error": str(exc)})
            continue
        for entry in entries:
            try:
                if not (entry / ".git").is_dir() or entry.resolve() in seen:
                    continue
                seen.add(entry.resolve())
            except (OSError, RuntimeError) as exc:
                clones.append({"path": str(entry), "error": str(exc)})
                continue
            code, url, _ = run_git(str(entry), "config", "--get", "remote.origin.url")
            if code != 0 or normalize_remote(url) != target:
                continue
            _, branch, _ = run_git(str(entry), "branch", "--show-current")
            _, status, _ = run_git(str(entry), "status", "--porcelain")
            _, unpushed, _ = run_git(str(entry), "rev-list", "--count", "--branches", "--not", "--remotes")
            branch, unpushed = branch.strip(), unpushed.strip()
            clones.append({
                "path": str(entry),
                "branch": branch or None,
                "dirty": bool(status.strip()),
                "unpushed": int(unpushed) if unpushed.isdigit() else None,
            })
    return clones


def status_paths(checkout):
    """Paths the checkout holds locally: changed, staged, untracked or ignored.

    With -uall, git lists each untracked or ignored file, not its folder.
    """
    code, out, err = run_git(checkout, "status", "--porcelain=v1", "-z", "-uall", "--ignored")
    if code != 0:
        raise RuntimeError(err or "git status failed")
    paths, tokens = set(), out.split("\0")
    i = 0
    while i < len(tokens):
        entry = tokens[i]
        i += 1
        if len(entry) < 4:
            continue
        paths.add(entry[3:])
        if entry[0] in "RC":
            paths.add(tokens[i])
            i += 1
    return paths


def plan_base(main_checkout, base):
    """Decide, without changing anything, whether the base can be fast-forwarded."""
    if not main_checkout:
        return {"action": "keep", "checkout": None, "reason": "no main checkout"}
    entry = {"checkout": main_checkout}
    remote_ref = f"refs/remotes/origin/{base}"
    code, out, _ = run_git(main_checkout, "rev-parse", "--verify", "--quiet", remote_ref)
    if code != 0:
        return {**entry, "action": "keep", "reason": f"no origin/{base}"}
    remote = out.strip()
    code, out, _ = run_git(main_checkout, "symbolic-ref", "--quiet", "HEAD")
    current = out.strip().removeprefix("refs/heads/") if code == 0 else ""
    if current != base:
        return {**entry, "action": "keep", "reason": f"main checkout on {current or 'a detached HEAD'}"}
    _, out, _ = run_git(main_checkout, "rev-parse", "HEAD")
    head = out.strip()
    counts = {}
    for name, span in (("ahead", f"{remote_ref}..HEAD"), ("behind", f"HEAD..{remote_ref}")):
        code, out, err = run_git(main_checkout, "rev-list", "--count", span)
        if code != 0:
            return {**entry, "action": "keep", "reason": err or "git rev-list failed"}
        counts[name] = int(out.strip())
    if counts["ahead"]:
        return {**entry, "action": "keep", "reason": f"local {base} has {counts['ahead']} commits not on origin"}
    if not counts["behind"]:
        return {**entry, "action": "current", "from": head, "to": head, "commits": 0}
    code, out, err = run_git(main_checkout, "diff", "--name-only", "-z", "HEAD", remote_ref)
    if code != 0:
        return {**entry, "action": "keep", "reason": err or "git diff failed"}
    incoming = {p for p in out.split("\0") if p}
    try:
        clashes = sorted(incoming & status_paths(main_checkout))
    except RuntimeError as exc:
        return {**entry, "action": "keep", "reason": str(exc)}
    if clashes:
        return {**entry, "action": "keep", "reason": "incoming changes touch local files", "paths": clashes}
    return {**entry, "action": "fast_forward", "from": head, "to": remote, "commits": counts["behind"]}


def update_base(repo, base, origin=None):
    """Fetch the base and fast-forward the main checkout when plan_base allows it.

    Returns the base entry and an error message, or None when nothing failed.
    """
    checkout = main_checkout_of(repo)
    if not checkout:
        return plan_base(None, base), None
    code, _, _ = run_git(checkout, "remote", "get-url", "origin")
    if code != 0:
        return {"action": "keep", "checkout": checkout, "reason": "no origin remote"}, None
    if origin:
        run = lambda *args: run_origin(checkout, origin, *args)
    else:
        run = lambda *args: run_git(checkout, *args)
    target = origin or "origin"
    code, _, err = run("ls-remote", "--exit-code", "--refs", "--", target, f"refs/heads/{base}")
    if code == 2:
        return {"action": "keep", "checkout": checkout, "reason": f"no origin/{base}"}, None
    if code == 0:
        code, _, err = run("fetch", "--quiet", "--", target, f"+refs/heads/{base}:refs/remotes/origin/{base}")
    if code != 0:
        reason = f"cannot fetch origin/{base}"
        return {"action": "keep", "checkout": checkout, "reason": reason}, reason
    entry = {**plan_base(checkout, base), "fetched": True}
    if entry["action"] != "fast_forward":
        return entry, None
    # Merge the exact commit plan_base checked: a short name such as
    # origin/<base> would resolve a tag of that name first.
    code, _, err = run_git(checkout, "merge", "--ff-only", "--no-overwrite-ignore", entry["to"])
    if code != 0:
        reason = f"git merge --ff-only {entry['to']} failed: {err}"
        return {**entry, "action": "keep", "reason": reason}, reason
    return entry, None


def parse_merged_pr_arg(items):
    result = {}
    for item in items or []:
        if "=" not in item:
            raise ValueError("invalid --merged-pr, expected BRANCH=HEAD_SHA")
        branch, sha = item.split("=", 1)
        branch, sha = branch.strip(), sha.strip()
        if branch in result and result[branch] != sha:
            raise ValueError("conflicting merged PR heads")
        result[branch] = sha
    return result


OID = re.compile(r"(?:[0-9a-f]{40}|[0-9a-f]{64})\Z")
RESOURCE_KINDS = ("local_branch", "remote_branch", "worktree")
REAPPEARED = "resource_reappeared"
IDENTITY_CHANGED = "identity_changed"


def fingerprint(value):
    return hashlib.sha256(os.fsencode(value)).hexdigest()


def repository_identity(repo):
    code, path, _ = run_git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
    return fingerprint(os.path.realpath(path.rstrip("\n"))) if code == 0 and path else None


def full_branch(repo, branch):
    ref = f"refs/heads/{branch}"
    code, _, _ = run_git(repo, "check-ref-format", ref)
    if not branch or branch.startswith("-") or code != 0:
        raise ValueError("invalid branch")
    return ref


def safe_locator(repo, url):
    if not url or url.startswith("-") or "=" in url or any(ord(char) < 32 or ord(char) == 127 for char in url):
        return None
    if "://" in url:
        parsed = urlsplit(url)
        if parsed.query or parsed.fragment or parsed.password is not None:
            return None
        if parsed.scheme == "file":
            if parsed.netloc not in ("", "localhost"):
                return None
            url = unquote(parsed.path)
            if not url.startswith("/") or "=" in url or any(ord(char) < 32 for char in url):
                return None
        elif parsed.scheme in ("http", "https", "git", "ssh") and parsed.hostname and parsed.path:
            if parsed.username is not None and (
                parsed.scheme != "ssh" or not re.fullmatch(r"[A-Za-z0-9_.-]+", parsed.username)
            ):
                return None
            return url
        else:
            return None
    if re.fullmatch(r"(?:[A-Za-z0-9_.-]+@)?[A-Za-z0-9_.-]+:[^:]+", url):
        return url
    if "::" in url or re.match(r"^[^/]+:", url):
        return None
    return os.path.realpath(os.path.join(repo, url))


def single_origin(repo):
    code, names, _ = run_git(repo, "remote")
    if code != 0:
        return None, "origin_unavailable"
    if not names.strip():
        return None, "no_origin"
    locators = []
    for flags in ((), ("--push",)):
        code, urls, _ = run_git(repo, "remote", "get-url", "--all", *flags, "origin")
        lines = urls.splitlines()
        if code != 0 or len(lines) != 1:
            return None, "origin_unavailable" if code != 0 else "origin_ambiguous"
        try:
            locators.append(safe_locator(repo, lines[0]))
        except (ValueError, OSError):
            return None, "origin_ambiguous"
    fetch, push = locators
    if not fetch or fetch != push:
        return None, "origin_ambiguous"
    code, rewrites, _ = run_git(repo, "config", "--null", "--get-regexp", r"^url\..*\.(insteadof|pushinsteadof)$")
    if code not in (0, 1):
        return None, "origin_ambiguous"
    for entry in rewrites.split("\0"):
        if not entry:
            continue
        key, separator, prefix = entry.partition("\n")
        if not separator or (prefix == fetch and key.rsplit(".", 1)[0] != f"url.{fetch}"):
            return None, "origin_ambiguous"
    return fetch, None


def run_origin(repo, origin, *args):
    redirect = ("-c", f"http.{origin}.followRedirects=false") if origin.startswith(("http://", "https://")) else ()
    return run_git(
        repo, "-c", f"url.{origin}.insteadOf={origin}", "-c", f"url.{origin}.pushInsteadOf={origin}",
        "-c", "push.pushOption=", "-c", "http.followRedirects=false", *redirect, *args, timeout=30,
    )


def observed_ref(code, output, ref, missing_code):
    if code == missing_code and not output.strip():
        return "absent", None
    if code != 0:
        return "unverified", None
    if missing_code is not None and not output.strip():
        return "unverified", None
    matches = []
    for line in output.splitlines():
        oid, separator, name = line.partition("\t")
        if not separator or not OID.fullmatch(oid) or not name.startswith("refs/"):
            return "unverified", None
        if name == ref:
            matches.append(oid)
    if not matches:
        return "absent", None
    if len(matches) == 1 and OID.fullmatch(matches[0]):
        return "present", matches[0]
    return "unverified", None


def remote_heads(repo, origin):
    try:
        code, out, _ = run_origin(repo, origin, "ls-remote", "--heads", "--refs", "--", origin)
    except ValueError:
        return None
    if code != 0:
        return None
    heads = {}
    for line in out.splitlines():
        oid, separator, name = line.partition("\t")
        if not separator or not OID.fullmatch(oid) or not name.startswith("refs/heads/") or name in heads:
            return None
        heads[name] = oid
    return heads


def remote_ref(repo, origin, ref, heads=None):
    if heads is None:
        code, out, _ = run_origin(repo, origin, "ls-remote", "--exit-code", "--refs", "--", origin, ref)
        status, oid = observed_ref(code, out, ref, 2)
    else:
        oid = heads.get(ref)
        status = "present" if oid else "absent"
    if status != "absent":
        return status, oid, "remote_ref_unavailable" if status == "unverified" else None
    if os.path.isabs(origin):
        code, refs, _ = run_git(
            origin, f"--git-dir={origin}", "for-each-ref", "--format=%(objectname)%09%(refname)", ref
        )
        direct, direct_oid = observed_ref(code, refs, ref, None)
        if direct == "absent":
            return "absent", None, None
        if direct == "present":
            return "present", direct_oid, "remote_ref_hidden"
        return "unverified", None, "remote_ref_unavailable"
    return "unverified", None, "remote_ref_not_advertised"


def delete_remote_ref(repo, origin, ref, expected):
    code, out, _ = run_origin(
        repo, origin, "push", "--porcelain", "--no-follow-tags", "--recurse-submodules=no",
        f"--force-with-lease={ref}:{expected}", "--", origin, f":{ref}",
    )
    return code == 0 and any(line.startswith(f"-\t:{ref}\t") for line in out.splitlines())


def prune_tracking_ref(repo, origin, branch, ref, expected):
    tracking = f"refs/remotes/origin/{branch}"

    def direct_ref():
        return run_git(repo, "symbolic-ref", "--quiet", tracking)[0] == 1

    if not direct_ref():
        return False
    code, out, _ = run_git(repo, "for-each-ref", "--format=%(objectname)%09%(refname)", tracking)
    status, oid = observed_ref(code, out, tracking, None)
    if status == "absent":
        return True
    if status != "present" or oid != expected or single_origin(repo) != (origin, None):
        return False
    code, out, _ = run_git(repo, "config", "--get-all", "remote.origin.fetch")
    if code or out.rstrip("\n").removeprefix("+") not in (
        "refs/heads/*:refs/remotes/origin/*", f"{ref}:{tracking}",
    ):
        return False
    status, _, reason = remote_ref(repo, origin, ref)
    if not (status == "absent" or reason == "remote_ref_not_advertised"):
        return False
    return prepared_ref_transaction(repo, f"delete {tracking} {expected}", direct_ref, commit=True)


def prune_branch_config(repo, branch, ref):
    section = f"branch.{branch}"
    code, _, _ = run_git(repo, "config", "--local", "--no-includes", "--name-only",
                         "--get-regexp", rf"^{re.escape(section)}\.[^.]+$")
    if code:
        return code == 1
    return prepared_ref_transaction(
        repo, f"verify {ref}",
        lambda: run_git(repo, "config", "--local", "--remove-section", section, timeout=5)[0] == 0,
    )


def transaction_response(stdout, expected):
    deadline = time.monotonic() + 5
    output = b""
    while output != expected:
        remaining = deadline - time.monotonic()
        if remaining <= 0 or not select.select([stdout], [], [], remaining)[0]:
            return False
        part = os.read(stdout.fileno(), len(expected) + 1)
        if not part:
            return False
        output += part
        if not expected.startswith(output):
            return False
    return True


def prepared_ref_transaction(repo, operation, action, *, commit=False):
    git = shutil.which("git") or "git"
    try:
        with subprocess.Popen(
            [git, "-C", str(repo), "update-ref", "--no-deref", "--stdin"],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, bufsize=0,
        ) as transaction:
            try:
                transaction.stdin.write(os.fsencode(f"start\n{operation}\nprepare\n"))
                if not transaction_response(transaction.stdout, b"start: ok\nprepare: ok\n") or not action():
                    return False
                if not commit:
                    return True
                transaction.stdin.write(b"commit\n")
                return transaction_response(transaction.stdout, b"commit: ok\n")
            finally:
                transaction.stdin.close()
                try:
                    transaction.wait(timeout=1)
                except subprocess.TimeoutExpired:
                    transaction.kill()
    except (OSError, ValueError):
        return False


def safe_blocker(reason):
    if reason in {
        IDENTITY_CHANGED, "origin_ambiguous", "origin_unavailable", "head_changed",
        "worktree_ownership_changed", "worktree_unverified", "worktree_locked",
        "worktree_remove_refused", "protected_worktree", "cleanup_refused",
        "worktree_in_use", "local_delete_refused", "local_recovery_unverified", "ownership_unverified",
        "integration_unverified", "remote_integration_not_atomic", "remote_ref_not_advertised",
        "rescue_target_exists", "rescue_failed",
    }:
        return reason
    for prefix, category in (
        ("uncommitted change", "uncommitted_changes"),
        ("untracked entry", "untracked_material"),
        ("non-disposable ignored", "protected_ignored_material"),
        ("running process", "worktree_in_use"),
        ("container mounts", "worktree_in_use"),
        ("process check", "worktree_unverified"),
        ("container check", "worktree_unverified"),
        ("git status failed", "worktree_unverified"),
        ("protected branch", "protected_branch"),
        ("used as base", "protected_branch"),
        ("named in active", "protected_branch"),
    ):
        if reason and reason.startswith(prefix):
            return category
    return "remaining"


def worktree_inventory(repo):
    try:
        return {item["path"]: item for item in parse_worktrees(repo)}
    except (ValueError, RuntimeError, OSError):
        return None


def detached_operation_present(inventory):
    for item in inventory.values():
        if item.get("branch") or item.get("bare"):
            continue
        path = item["path"]
        code, out, _ = run_git(
            path, "rev-parse", "--path-format=absolute",
            "--git-path", "rebase-merge/head-name", "--git-path", "rebase-apply/head-name",
            "--git-path", "BISECT_START", "--git-path", "sequencer/head",
        )
        state_paths = out.splitlines()
        if code or len(state_paths) != 4:
            return True
        for state_path in state_paths:
            try:
                os.lstat(state_path)
            except FileNotFoundError:
                continue
            except OSError:
                return True
            return True
    return False


def local_deletion_safe(inventory, branch):
    return (inventory is not None and not any(wt.get("branch") == branch for wt in inventory.values())
            and not detached_operation_present(inventory))


def worktree_blocker(main, path, process_state, item=None):
    if path == main:
        return "protected_worktree"
    if item and item.get("locked"):
        return "worktree_locked"
    busy, reason = worktree_has_active_path(path, *process_state)
    if busy:
        return safe_blocker(reason)
    clean, reason, _ = inspect_worktree_cleanliness(main, path)
    return None if clean else safe_blocker(reason)


def resource_row(repo, branch, kind, identity, *, ref, origin, origin_issue, protected, expected, path=None,
                 inventory=None, blocker=None, heads=None):
    row = {"kind": kind, "branch": branch, "repository": identity}
    if kind == "worktree":
        if path:
            row["path"] = path
        if inventory is None:
            status, oid, reason = "unverified", None, "worktree_unverified"
        elif path is None:
            status, oid, reason = "not_applicable", None, "no_worktree"
        elif path in inventory:
            item = inventory[path]
            if item.get("branch") != branch or item.get("bare"):
                status, oid, reason = "present", None, "worktree_ownership_changed"
            else:
                status, oid, reason = "present", item.get("head"), blocker
        else:
            try:
                os.lstat(path)
                status, oid, reason = "present", None, "worktree_ownership_changed"
            except FileNotFoundError:
                status, oid, reason = "absent", None, None
            except OSError:
                status, oid, reason = "unverified", None, "worktree_unverified"
    elif kind == "local_branch":
        code, out, _ = run_git(repo, "for-each-ref", "--format=%(objectname)%09%(refname)", ref)
        status, oid = observed_ref(code, out, ref, None)
        reason = "local_ref_unavailable" if status == "unverified" else None
    elif origin_issue:
        status, oid, reason = "unverified", None, origin_issue
    else:
        row["destination"] = fingerprint(origin)
        status, oid, reason = remote_ref(repo, origin, ref, heads)
    if status == "present":
        reason = (
            "protected_branch" if branch in protected else
            "head_changed" if expected and oid and oid != expected else
            reason or "remaining"
        )
    row.update(status=status, reason=reason)
    row["absence_seen"] = status == "absent"
    if oid is not None:
        row["oid"] = oid
    if expected:
        row["authorized_oid"] = expected
    return row


def hygiene_readback(repo, fetched_base, scopes, paths, protected, plan=None):
    identity = repository_identity(repo)
    if identity is None:
        raise ValueError("repository identity unavailable")
    inventory = worktree_inventory(repo)
    origin, issue = single_origin(repo)
    worktree_keep, branch_keep = {}, {}
    remote_deleted, local_deleted, removed_worktrees = set(), set(), set()
    destination = None
    if plan is not None:
        destination = plan["destination"]
        if destination and (not origin or fingerprint(origin) != destination):
            issue = issue or IDENTITY_CHANGED
        remote_deleted = set(plan["applied"]["remote_deleted"])
        local_deleted = set(plan["applied"]["local_deleted"])
        removed_worktrees = set(plan["applied"]["removed_worktrees"])
        branch_keep = {item["branch"]: safe_blocker(item["reason"]) for item in plan["branches"]
                       if item["action"] == "keep"}
        for item in plan["worktrees"]:
            if item.get("branch") in scopes:
                paths.setdefault(item["branch"], set()).add(item["path"])
                if item["action"] == "keep":
                    worktree_keep[item["path"]] = safe_blocker(item["reason"])
    if inventory is not None:
        for path, item in inventory.items():
            if item.get("branch") in scopes:
                paths.setdefault(item["branch"], set()).add(path)
    main = first_checkout((inventory or {}).values())
    processes = default_process_state() if any(paths.values()) else (0, "")
    heads = remote_heads(repo, origin) if origin and not issue and scopes else None
    rows = []
    for branch, expected in sorted(scopes.items()):
        ref = full_branch(repo, branch)
        for kind in RESOURCE_KINDS:
            worktree_paths = sorted(paths.get(branch, ())) if kind == "worktree" else []
            for path in worktree_paths or [None]:
                blocker = worktree_keep.get(path)
                if path and inventory and path in inventory and inventory[path].get("branch") == branch:
                    blocker = blocker or worktree_blocker(main, path, processes, inventory[path])
                row = resource_row(
                    repo, branch, kind, identity, ref=ref, origin=origin, origin_issue=issue,
                    protected=protected, expected=expected, path=path, inventory=inventory, blocker=blocker,
                    heads=heads,
                )
                if (kind != "remote_branch" and row["reason"] == "head_changed"
                        and fast_forwarded_into(repo, fetched_base, ref, expected, row["oid"])):
                    row["reason"] = blocker or "remaining"
                if destination and kind == "remote_branch":
                    row["destination"] = destination
                if kind == "remote_branch" and branch in remote_deleted:
                    row["absence_seen"] = True
                    if row["reason"] == "remote_ref_not_advertised":
                        row.update(status="absent", reason=None)
                if ((kind == "local_branch" and branch in local_deleted)
                        or (kind == "worktree" and path in removed_worktrees)):
                    row["absence_seen"] = True
                if row["absence_seen"] and row["status"] == "present":
                    row["reason"] = REAPPEARED
                if row["status"] == "present" and row["reason"] == "remaining" and branch in branch_keep:
                    row["reason"] = branch_keep[branch]
                if (kind == "local_branch" and row["status"] == "absent"
                        and branch_keep.get(branch) == "local_recovery_unverified"):
                    row.update(status="unverified", reason=branch_keep[branch])
                rows.append(row)
    return {"resources": rows}


def resume_resource(repo, scopes, protected, resource, paths, explicit_oid, selected):
    if not isinstance(selected, dict):
        raise ValueError("select one authorized resource row")
    kind, branch = resource
    if kind not in RESOURCE_KINDS or branch not in scopes or (kind, branch) != (
        selected.get("kind"), selected.get("branch")
    ):
        raise ValueError("resource is outside the authorized selector")
    if selected.get("status") not in ("present", "absent", "unverified"):
        raise ValueError("resource has no retryable status")
    ref = full_branch(repo, branch)
    path = selected.get("path") if kind == "worktree" else None
    if kind == "worktree" and (
        not isinstance(path, str) or not os.path.isabs(path) or paths.get(branch) != {os.path.realpath(path)}
    ):
        raise ValueError("select an exact worktree path")
    if path is not None:
        path = os.path.realpath(path)

    identity = repository_identity(repo)
    origin, issue = single_origin(repo) if kind == "remote_branch" else (None, None)
    expected = scopes[branch]
    recorded = selected.get("authorized_oid")
    if not isinstance(recorded, str) or not OID.fullmatch(recorded):
        recorded = None
    authorized = expected or explicit_oid
    if explicit_oid and expected and explicit_oid != expected:
        raise ValueError("retry OID differs from the merged PR")
    if not recorded:
        recorded = authorized
    absence_seen = selected.get("absence_seen") is True or selected.get("status") == "absent"
    absence_seen |= selected.get("reason") == REAPPEARED
    binding = {}
    for key in ("repository", "destination"):
        value = selected.get(key)
        if isinstance(value, str) and OID.fullmatch(value):
            binding[key] = value

    def finish(row, *, deleted=False):
        row = {**row, **binding}
        row.pop("authorized_oid", None)
        if recorded:
            row["authorized_oid"] = recorded
        if deleted and row["reason"] == "remote_ref_not_advertised":
            row.update(status="absent", reason=None)
        row["absence_seen"] = absence_seen or deleted or row["status"] == "absent"
        if row["absence_seen"] and row["status"] == "present":
            row["reason"] = REAPPEARED
        return row["status"] == "absent", row

    def unverified(reason):
        row = {"kind": kind, "branch": branch, "status": "unverified", "reason": reason}
        if path is not None:
            row["path"] = path
        return finish(row)

    if not identity or binding.get("repository") != identity:
        return unverified(IDENTITY_CHANGED)
    if kind == "remote_branch" and (not origin or binding.get("destination") != fingerprint(origin)):
        return unverified(issue or IDENTITY_CHANGED)

    inventory = worktree_inventory(repo)
    main = first_checkout((inventory or {}).values())

    def observe():
        blocker = None
        if path and inventory and path in inventory and inventory[path].get("branch") == branch:
            blocker = worktree_blocker(main, path, default_process_state(), inventory[path])
        return resource_row(
            repo, branch, kind, identity, ref=ref, origin=origin, origin_issue=issue,
            protected=protected, expected=expected, path=path, inventory=inventory, blocker=blocker,
        )

    row = observe()
    if row["status"] != "present" or absence_seen or branch in protected or row["reason"] == "remote_ref_hidden":
        return finish(row)
    live = row.get("oid")
    if not authorized or (recorded is not None and recorded != authorized):
        row["reason"] = "ownership_unverified"
        return finish(row)
    recorded = authorized
    if live != recorded:
        row["reason"] = "head_changed"
        return finish(row)
    if kind != "remote_branch":
        if row["reason"] == "remaining":
            row["reason"] = "local_retry_unsafe"
        return finish(row)
    if expected is None:
        row["reason"] = "remote_integration_not_atomic"
        return finish(row)
    current_inventory = worktree_inventory(repo)
    if current_inventory is None or detached_operation_present(current_inventory):
        row["reason"] = "worktree_unverified"
        return finish(row)
    current_main = first_checkout(current_inventory.values())
    attached = [item for item in current_inventory.values() if item.get("branch") == branch]
    processes = default_process_state() if attached else (0, "")
    for item in attached:
        blocker = worktree_blocker(current_main, item["path"], processes, item)
        if blocker:
            row["reason"] = blocker
            return finish(row)
    deleted = delete_remote_ref(repo, origin, ref, recorded)
    remaining = observe()
    if remaining["status"] == "present" and not deleted and remaining["reason"] == "remaining":
        remaining["reason"] = "head_changed" if remaining.get("oid") != recorded else "cleanup_refused"
    return finish(remaining, deleted=deleted)


def drop_absent_merged(repo, merged_prs, sweepable, destination=None):
    """Drop the sweepable merged PR branches the plan would report as `no_branch`.

    Returns the kept rows, the dropped count, the origin heads listing and the
    reason the sweep was skipped. A branch leaves only when it is no local
    branch, no worktree's branch, and origin proves it absent or does not
    advertise it, the same evidence the plan accepts for `no_branch`.
    """
    candidates = sweepable & merged_prs.keys()
    if not candidates:
        return merged_prs, 0, None, None
    origin, issue = single_origin(repo)
    if issue or not origin:
        return merged_prs, 0, None, issue or "no_origin"
    if destination and fingerprint(origin) != destination:
        return merged_prs, 0, None, IDENTITY_CHANGED
    heads = remote_heads(repo, origin)
    if heads is None:
        return merged_prs, 0, None, "remote_listing_unavailable"
    code, out, _ = run_git(repo, "for-each-ref", "--format=%(refname:strip=2)", "refs/heads")
    if code != 0:
        return merged_prs, 0, heads, "local_listing_unavailable"
    present = set(out.splitlines()) | {wt["branch"] for wt in parse_worktrees(repo) if wt.get("branch")}
    gone = set()
    for branch in candidates - present:
        status, _, reason = remote_ref(repo, origin, f"refs/heads/{branch}", heads)
        if status == "absent" or reason == "remote_ref_not_advertised":
            gone.add(branch)
    kept = {branch: oid for branch, oid in merged_prs.items() if branch not in gone}
    return kept, len(gone), heads, None


def read_merged_prs_file(path):
    with open(path, encoding="utf-8") as handle:
        rows = json.load(handle)
    if not isinstance(rows, list) or not all(
        isinstance(row, dict) and isinstance(row.get("branch"), str) and isinstance(row.get("oid"), str)
        for row in rows
    ):
        raise ValueError("merged PR file must hold branch and oid rows")
    return [f"{row['branch']}={row['oid']}" for row in rows]


def capped(lines, limit=10):
    return lines[:limit] + ([f"- +{len(lines) - limit} more in the file"] if len(lines) > limit else [])


def listed(names, limit=10):
    names = sorted(names)
    more = f" (+{len(names) - limit} more)" if len(names) > limit else ""
    return ", ".join(names[:limit]) + more


def summarize_rows(rows, error=None):
    if error:
        return [f"read-back: unavailable ({error})"]
    counts = {}
    for row in rows:
        counts[row.get("status")] = counts.get(row.get("status"), 0) + 1
    lines = ["read-back: " + ", ".join(f"{status} {n}" for status, n in sorted(counts.items(), key=str))]
    open_rows = [row for row in rows if row.get("status") in ("present", "unverified")]
    for row in open_rows[:10]:
        lines.append(f"- {row['kind']} {row['branch']}: {row.get('status')} ({row.get('reason')})")
    if len(open_rows) > 10:
        lines.append(f"- +{len(open_rows) - 10} more in the file")
    return lines


def shortened(line, limit=400):
    return line if len(line) <= limit else line[:limit - 30].rstrip(", ") + " … (full list in the JSON file)"


def summarize(result):
    if "branches" not in result:
        rows = result.get("hygiene", {}).get("resources", [])
        return [f"ok: {str(result.get('ok')).lower()}", *summarize_rows(rows, result.get("hygiene", {}).get("error"))]
    branches, worktrees = result["branches"], result["worktrees"]
    deleting = [b for b in branches if b["action"] == "delete_branch"]
    removing = [w for w in worktrees if w["action"] == "remove_worktree"]
    kept = [b for b in branches if b["action"] == "keep" and b.get("reason") != "no_branch"]
    absent = result.get("swept_absent", 0) + sum(1 for b in branches if b.get("reason") == "no_branch")
    applied = result.get("applied")
    if applied is None:
        lines = [f"plan: {len(deleting)} branches to delete, {len(removing)} worktrees to remove, "
                 f"{len(kept)} kept, {absent} already gone"]
        rows = []
        for b in deleting:
            where = "+".join(p for p, on in (("local", b.get("has_local")), ("origin", b.get("delete_remote"))) if on)
            rows.append(f"- delete {b['branch']} ({where or 'none'})")
        rows += [f"- remove worktree of {w['branch']}" + (f", moving {len(w['rescue'])} secret or config files to "
                 f"{'/'.join(SECRET_DIR)}/ of the main checkout" if w.get("rescue") else "") for w in removing]
        lines += capped(rows)
    else:
        local, remote = set(applied.get("local_deleted", [])), set(applied.get("remote_deleted", []))
        lines = [f"apply: {len(local | remote)} branches deleted, {len(applied.get('removed_worktrees', []))} "
                 f"worktrees removed, {len(kept)} kept, {absent} already gone"]
        rows = []
        for b in deleting:
            done = "+".join(p for p, on in (("local", b["branch"] in local), ("origin", b["branch"] in remote)) if on)
            planned = "+".join(p for p, on in (("local", b.get("has_local")), ("origin", b.get("delete_remote"))) if on)
            state = f"deleted {done}" if done == planned else f"planned {planned}, deleted {done or 'none'}"
            rows.append(f"- {b['branch']}: {state}")
        removed = applied.get("removed_worktrees", [])
        rows += [f"- worktree of {w['branch']}: " + ("removed" if w.get("path") in removed else "not removed")
                 for w in removing]
        rows += [f"- moved to the main checkout: {path}" for path in applied.get("rescued", [])]
        lines += capped(rows)
    by_reason = {}
    for b in kept:
        by_reason.setdefault(b.get("reason"), []).append(b["branch"])
    lines += capped([shortened(f"- keep {listed(names)}: {reason}")
                     for reason, names in sorted(by_reason.items(), key=lambda item: str(item[0]))])
    for w in worktrees:
        if w["action"] == "keep" and w.get("branch") not in {b["branch"] for b in kept}:
            lines.append(shortened(f"- keep worktree of {w.get('branch') or 'detached HEAD'}: {w.get('reason')}"))
    base = result.get("base_update") or {}
    lines.append(f"- base {result.get('base')}: {base.get('action')}" + (f" ({base['reason']})" if base.get("reason") else ""))
    if result.get("sweep_skipped"):
        lines.append(f"- sweep skipped ({result['sweep_skipped']}): every merged PR branch was looked up")
    if result.get("stray_clones"):
        lines.append(f"- stray clones: {len(result['stray_clones'])}")
    if result.get("destination"):
        lines.append(f"destination: {result['destination']}")
    if applied is not None:
        lines.append(f"applied: ok {str(applied.get('ok')).lower()}, errors {len(applied.get('errors', []))}")
        lines += capped([f"- error: {error}" for error in applied.get("errors", [])])
        hygiene = result.get("hygiene", {})
        lines.extend(summarize_rows(hygiene.get("resources", []), hygiene.get("error")))
    return lines


def check_out_path(path):
    if path and (os.path.lexists(path) or not os.path.isdir(os.path.dirname(os.path.abspath(path)))):
        raise ValueError("--out must name a new file in an existing folder")


def emit(result, args):
    if args.json:
        print(json.dumps(result, indent=2))
        return
    try:
        if args.out:
            flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0)
            path, fd = args.out, os.open(args.out, flags, 0o600)
        else:
            fd, path = tempfile.mkstemp(prefix="cleanup-branches-", suffix=".json")
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            json.dump(result, handle, indent=2)
    except OSError as exc:
        print(f"cannot write the JSON result ({exc.strerror}); it follows in full")
        print(json.dumps(result, indent=2))
        return
    print("\n".join([*summarize(result), f"full: {path}"]))


def main(argv=None):
    parser = argparse.ArgumentParser(description="Plan and execute branch and worktree cleanup.")
    parser.add_argument("--repo", default=".", help="Repository path")
    parser.add_argument("--base", required=True, help="Base branch name")
    parser.add_argument("--env-branch", action="append", default=[], help="Environment branch to exclude")
    parser.add_argument("--active-branch", action="append", default=[], help="Branch named in active plan/checkpoint")
    parser.add_argument("--open-pr-base", action="append", default=[], help="Branch used as base of an open PR")
    parser.add_argument("--merged-pr", action="append", default=[], help="Merged PR mapping BRANCH=HEAD_SHA")
    parser.add_argument("--candidate", action="append", default=[], help="Explicit non-PR candidate for local-only ancestry cleanup")
    parser.add_argument("--worktree", action="append", nargs=2, metavar=("BRANCH", "PATH"), default=[],
                        help="Include the exact path of a worktree already recorded for a selected branch")
    parser.add_argument("--resource", nargs=2, metavar=("KIND", "BRANCH"),
                        help="Independently authorized resource selector for a retry")
    parser.add_argument("--authorized-oid", help="Original non-PR retry OID (one --candidate for full cleanup)")
    parser.add_argument("--destination", help="Verified push destination fingerprint for full cleanup")
    parser.add_argument("--merged-prs-file", help="JSON rows of merged_prs.py, read as --merged-pr values")
    parser.add_argument("--out", help="Write the JSON result here instead of a new temporary file")
    parser.add_argument("--json", action="store_true", help="Print the JSON result instead of the summary")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--apply", action="store_true", help="Execute removals and branch deletions")
    mode.add_argument("--verify", action="store_true", help="Read current status for the selected resources only")
    mode.add_argument("--resume", action="store_true", help="Retry only the authorized resource row read from stdin")
    args = parser.parse_args(argv)

    try:
        if args.resume != bool(args.resource):
            raise ValueError("retry requires an explicit resource selector")
        check_out_path(args.out)
        file_rows = read_merged_prs_file(args.merged_prs_file) if args.merged_prs_file else []
        named = set(parse_merged_pr_arg(args.merged_pr))
        merged_prs = parse_merged_pr_arg(args.merged_pr + file_rows)
        full_retry = bool(args.authorized_oid and not args.resume)
        if args.authorized_oid is not None and (
            not OID.fullmatch(args.authorized_oid)
            or (full_retry and (args.verify or merged_prs or len(args.candidate) != 1 or not args.destination))
        ):
            raise ValueError("invalid authorized retry OID or missing full cleanup binding")
        scopes = dict.fromkeys(args.candidate, args.authorized_oid if full_retry else None)
        scopes.update(merged_prs)
        paths = {}
        full_branch(args.repo, args.base)
        for branch, expected in scopes.items():
            full_branch(args.repo, branch)
            if expected is not None and not OID.fullmatch(expected):
                raise ValueError("invalid merged PR head")
        if args.destination and (args.verify or args.resume or not re.fullmatch(r"[0-9a-f]{64}", args.destination)):
            raise ValueError("invalid full cleanup destination fingerprint")
        if args.apply and merged_prs and not args.destination:
            raise ValueError("merged PR cleanup requires a verified destination fingerprint")
        if args.apply or args.verify or args.resume:
            for branch, path in args.worktree:
                if branch not in scopes or not os.path.isabs(path):
                    raise ValueError("worktree is outside the selected work")
                paths.setdefault(branch, set()).add(os.path.realpath(path))
        # Read the protected environment branches before the fast-forward can
        # change AGENTS.md, so --apply protects what the dry run protected.
        env_branches = set(args.env_branch) | read_agents_env_branches(args.repo)
        protected = env_branches | {args.base, "main", "master", *args.active_branch, *args.open_pr_base}
        fetched_base = f"refs/remotes/origin/{args.base}"
        if args.verify or args.resume:
            if not scopes:
                raise ValueError("select the branches of this work")
            if args.verify:
                emit({"ok": True, "hygiene": hygiene_readback(args.repo, fetched_base, scopes, paths, protected)}, args)
                return 0
            raw = sys.stdin.read(65537)
            if not raw or len(raw) > 65536:
                raise ValueError("select one authorized resource row")
            ok, row = resume_resource(
                args.repo, scopes, protected, args.resource, paths, args.authorized_oid, json.loads(raw)
            )
            emit({"ok": ok, "hygiene": {"resources": [row]}}, args)
            return 0 if ok else 1
        sweepable = set(parse_merged_pr_arg(file_rows)) - named - set(args.candidate) - {b for b, _ in args.worktree}
        merged_prs, swept_absent, heads, sweep_skipped = drop_absent_merged(
            args.repo, merged_prs, sweepable, args.destination if args.apply else None
        )
        scopes = dict.fromkeys(args.candidate, args.authorized_oid if full_retry else None)
        scopes.update(merged_prs)
        if args.apply:
            origin, issue = single_origin(args.repo) if scopes or swept_absent else (None, None)
            if args.destination and (issue or not origin or fingerprint(origin) != args.destination):
                base_update, base_error = {"action": "keep", "reason": issue or IDENTITY_CHANGED}, None
            else:
                base_update, base_error = update_base(args.repo, args.base, origin)
            if not base_update.get("fetched"):
                fetched_base = None
        else:
            base_update, base_error = plan_base(main_checkout_of(args.repo), args.base), None
        plan = plan_cleanup(
            args.repo,
            base=args.base,
            env_branches=env_branches,
            active_branches=args.active_branch,
            open_pr_bases=args.open_pr_base,
            merged_prs=merged_prs,
            candidates=args.candidate,
            destination=args.destination,
            candidate_oid=args.authorized_oid if full_retry else None,
            heads=heads,
            read_origin=bool(swept_absent),
            fetched_base=fetched_base,
        )
    except (ValueError, RuntimeError, OSError) as exc:
        error = "cannot verify the selected resources" if args.verify or args.resume else str(exc)
        print(json.dumps({"ok": False, "error": error}), file=sys.stderr)
        return 2

    plan["base_update"] = base_update
    plan["swept_absent"] = swept_absent
    plan["sweep_skipped"] = sweep_skipped
    plan["stray_clones"] = plan_stray_clones(main_checkout_of(args.repo))
    if args.apply:
        applied = apply_cleanup(args.repo, plan)
        if base_error:
            applied["errors"].insert(0, base_error)
            applied["ok"] = False
        plan["applied"] = applied
        try:
            receipt_scopes = {**scopes, **{
                row["branch"]: row["authorized_oid"] for row in plan["branches"]
                if row["branch"] in scopes and row.get("authorized_oid")
            }}
            plan["hygiene"] = hygiene_readback(
                args.repo, fetched_base, receipt_scopes, paths, protected | read_agents_env_branches(args.repo), plan
            )
        except (ValueError, RuntimeError, OSError):
            plan["hygiene"] = {"resources": [], "error": "resource_readback_unavailable"}
        emit(plan, args)
        return 0 if applied["ok"] else 1

    emit(plan, args)
    return 0


if __name__ == "__main__":
    sys.exit(main())
