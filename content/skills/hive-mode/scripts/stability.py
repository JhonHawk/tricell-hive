#!/usr/bin/env python3
"""Measure how often integrated work is reverted or reworked on a base branch.

Usage:
  python3 stability.py --base BRANCH [--repo DIR] [--days 90] [--rework-days 7] [--full]

An integration is a first-parent commit of the base inside the window: a merge
or a single (squash or direct) commit. It reads only local refs, preferring
origin/<base>, and never fetches.

- Reverted after merge: a revert commit whose body names a commit that was
  already on the base before its integration.
- In-branch revert: a revert of commits that never reached the base.
- Unresolved revert: a revert subject that names no commit git can resolve.
- Rework: a fix integration (a fix/ or hotfix/ branch, or a fix: subject)
  whose files, leaving out lockfiles, changelogs, manifests and files most
  integrations touch, cross those of an integration up to --rework-days
  earlier. Its share divides by every integration of the window, and the
  previous window of the same length is shown beside it.

Prints one line by default; --full adds each revert and rework pair. Exits 2
with "Stability: not measured (<reason>)" when the history cannot be read.
"""

import argparse
import os
import re
import subprocess
import sys
import time

DAY = 86400
LOCKFILES = {"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lockb", "bun.lock", "go.sum",
             "Cargo.lock", "poetry.lock", "uv.lock", "Pipfile.lock", "Gemfile.lock", "composer.lock",
             "pubspec.lock", "Podfile.lock", "mix.lock", "flake.lock"}
MANIFESTS = {"package.json", "go.mod", "Cargo.toml", "pyproject.toml", "Pipfile", "Gemfile",
             "composer.json", "pubspec.yaml", "Podfile", "mix.exs", "flake.nix", "VERSION"}
FREQUENT_SHARE = 0.25
FREQUENT_MIN_INTEGRATIONS = 40

MERGE_BRANCH = [re.compile(r"^Merge pull request #\d+ from [^/\s]+/(\S+)"),
                re.compile(r"^Merge branch '([^']+)'"),
                re.compile(r"^Merge remote-tracking branch '(?:[^/']+/)?([^']+)'")]
FIX_BRANCH = re.compile(r"^(fix|hotfix)/", re.I)
FIX_SUBJECT = re.compile(r"^(fix|hotfix)(\([^)]*\))?!?:", re.I)
REVERT_SUBJECT = re.compile(r'^(revert(\(|:|!)|Revert ")', re.I)
REVERTS_COMMIT = re.compile(r"This reverts commit ([0-9a-f]{7,40})")
REVERTS_LINE = re.compile(r"^\s*Reverts?\b(.*)$", re.M)
HEX_WORD = re.compile(r"\b[0-9a-f]{7,40}\b")


class NotMeasured(Exception):
    pass


def git(repo, *args, check=True, stdin=None):
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    env["GIT_TERMINAL_PROMPT"] = "0"
    try:
        proc = subprocess.run(["git", "-c", "core.fsmonitor=false", "-C", repo, *args],
                              capture_output=True, encoding="utf-8", errors="replace", env=env,
                              timeout=120, input=stdin)
    except FileNotFoundError:
        raise NotMeasured("git not found")
    except subprocess.TimeoutExpired:
        raise NotMeasured(f"git {args[0]} timed out")
    if check and proc.returncode != 0:
        raise NotMeasured(f"git {args[0]} failed: {proc.stderr.strip()[:200]}")
    return proc


def base_ref(repo, base):
    if git(repo, "rev-parse", "--is-inside-work-tree", check=False).returncode != 0:
        raise NotMeasured("not a git repository")
    if git(repo, "rev-parse", "--is-shallow-repository").stdout.strip() == "true":
        raise NotMeasured("shallow clone")
    for ref in (f"refs/remotes/origin/{base}", f"refs/heads/{base}"):
        if git(repo, "rev-parse", "--verify", "-q", ref, check=False).returncode == 0:
            return ref
    raise NotMeasured(f"base branch {base} not found")


def integrations(repo, ref, since):
    """Return the first-parent commits of ref committed in the last `since` days, newest first.

    Filters by each commit's own date: a `--since` walk stops at the first older commit.
    """
    cutoff = time.time() - since * DAY
    chosen = []
    for line in git(repo, "log", "--first-parent", "--format=%H %ct", ref).stdout.splitlines():
        sha, _, stamp = line.partition(" ")
        if stamp and int(stamp) >= cutoff:
            chosen.append(sha)
    if not chosen:
        return {}
    out = git(repo, "log", "--no-walk=unsorted", "--stdin", "--diff-merges=first-parent", "--name-only",
              "--format=%x00%H%x1f%P%x1f%ct%x1f%s", stdin="\n".join(chosen) + "\n").stdout
    found = {}
    for record in out.split("\0")[1:]:
        header, _, files = record.partition("\n")
        sha, parents, stamp, subject = header.split("\x1f", 3)
        found[sha] = {"sha": sha, "parents": parents.split(), "time": int(stamp), "subject": subject,
                      "files": {f for f in files.split("\n") if f}}
    return found


def is_fix(item):
    if len(item["parents"]) > 1:
        for pattern in MERGE_BRANCH:
            match = pattern.match(item["subject"])
            if match:
                return bool(FIX_BRANCH.match(match.group(1)))
        return False
    return bool(FIX_SUBJECT.match(item["subject"]))


def common_files(window):
    common = set()
    if len(window) >= FREQUENT_MIN_INTEGRATIONS:
        counts = {}
        for item in window:
            for name in item["files"]:
                counts[name] = counts.get(name, 0) + 1
        common = {name for name, n in counts.items() if n >= FREQUENT_SHARE * len(window)}
    return common


def is_common(name, frequent):
    base = os.path.basename(name)
    return name in frequent or base in LOCKFILES or base in MANIFESTS or base.upper().startswith("CHANGELOG")


def rework(window, everything, rework_days):
    """Return [(fix, earlier integration, shared files)]."""
    frequent = common_files(window)
    fixes = [item for item in window if is_fix(item)]
    pairs = []
    for fix in fixes:
        earlier = sorted((i for i in everything.values()
                          if i["sha"] != fix["sha"] and fix["time"] - rework_days * DAY <= i["time"] < fix["time"]),
                         key=lambda i: -i["time"])
        for item in earlier:
            shared = sorted(n for n in fix["files"] & item["files"] if not is_common(n, frequent))
            if shared:
                pairs.append((fix, item, shared))
                break
    return pairs


def revert_commits(repo, ref, stop):
    """Return the revert commits ref holds that stop does not: those the window's integrations brought."""
    out = git(repo, "log", "--format=%x00%H%x1f%s%x1f%b", ref, *([f"^{stop}"] if stop else [])).stdout
    found = []
    for record in out.split("\0")[1:]:
        sha, subject, body = record.split("\x1f", 2)
        if REVERT_SUBJECT.match(subject) or REVERTS_COMMIT.search(body):
            found.append({"sha": sha, "subject": subject, "body": body})
    return found


def named_targets(body):
    names = REVERTS_COMMIT.findall(body)
    for line in REVERTS_LINE.findall(body):
        names.extend(HEX_WORD.findall(line))
    return list(dict.fromkeys(names))


def integration_of(repo, ref, sha, known):
    """Return the oldest first-parent commit that holds sha: sha itself, or the merge that brought it."""
    if sha in known:
        return sha
    descendants = set(git(repo, "rev-list", "--ancestry-path", f"{sha}..{ref}").stdout.split())
    holders = [s for s in known if s in descendants]
    return holders[-1] if holders else None


def classify_reverts(repo, ref, everything, stop):
    found = []
    for revert in revert_commits(repo, ref, stop):
        integration = integration_of(repo, ref, revert["sha"], everything)
        if integration not in everything or not everything[integration]["parents"]:
            continue
        before = everything[integration]["parents"][0]
        resolved = []
        for name in named_targets(revert["body"]):
            proc = git(repo, "rev-parse", "--verify", "-q", f"{name}^{{commit}}", check=False)
            if proc.returncode == 0:
                resolved.append(proc.stdout.strip())
        if not resolved:
            kind = "unresolved"
        elif any(git(repo, "merge-base", "--is-ancestor", t, before, check=False).returncode == 0
                 for t in resolved):
            kind = "after merge"
        else:
            kind = "in-branch"
        found.append({**revert, "integration": integration, "kind": kind, "targets": resolved})
    return found


def plural(n, word):
    return f"{n} {word}{'' if n == 1 else 's'}"


def percent(part, whole):
    return f"{100 * part / whole:.1f}%"


def report(repo, base, days, rework_days, full):
    ref = base_ref(repo, base)
    everything = integrations(repo, ref, 2 * days + rework_days)
    start = time.time() - days * DAY
    current = [i for i in everything.values() if i["time"] >= start]
    previous = [i for i in everything.values() if start - days * DAY <= i["time"] < start]
    in_window = {i["sha"] for i in current}
    reverts = []
    if current:
        stop = current[-1]["parents"][0] if current[-1]["parents"] else None
        reverts = [r for r in classify_reverts(repo, ref, everything, stop) if r["integration"] in in_window]

    pairs = rework(current, everything, rework_days)
    previous_pairs = rework(previous, everything, rework_days)
    if not current:
        rework_part = "rework not measured (no integrations)"
    elif not any(is_fix(i) for i in everything.values()):
        rework_part = "rework not measured (no fix/ branch or fix: subject)"
    else:
        if not previous:
            before = f"previous {days} days: no integrations"
        elif not any(is_fix(i) for i in previous):
            before = f"previous {days} days: not measured"
        else:
            before = f"previous {days} days {percent(len(previous_pairs), len(previous))}"
        rework_part = f"{len(pairs)} rework ({percent(len(pairs), len(current))}; {before})"
    counts = {kind: sum(1 for r in reverts if r["kind"] == kind)
              for kind in ("after merge", "in-branch", "unresolved")}
    lines = [f"Stability ({days} days, {base}): {plural(len(current), 'integration')} · "
             f"{counts['after merge']} reverted after merge · {rework_part} · "
             f"{plural(counts['in-branch'], 'in-branch revert')} · "
             f"{plural(counts['unresolved'], 'unresolved revert')}"]
    if full:
        lines.append(f"\nBase: {ref} (local refs, no fetch)")
        for title, kind in (("Reverted after merge", "after merge"), ("In-branch reverts", "in-branch"),
                            ("Unresolved reverts", "unresolved")):
            rows = [f"  {r['integration'][:10]} {r['sha'][:10]} {r['subject']}"
                    + (f" · reverts {', '.join(t[:10] for t in r['targets'])}" if r["targets"] else "")
                    for r in reverts if r["kind"] == kind]
            lines.append(f"\n{title}:\n" + ("\n".join(rows) if rows else "  none"))
        rows = [f"  {fix['sha'][:10]} {fix['subject']} <- {item['sha'][:10]} {item['subject']} · "
                + ", ".join(shared[:5]) + (f" (+{len(shared) - 5})" if len(shared) > 5 else "")
                for fix, item, shared in pairs]
        lines.append("\nRework:\n" + ("\n".join(rows) if rows else "  none"))
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--base", required=True)
    parser.add_argument("--repo", default=".")
    parser.add_argument("--days", type=int, default=90)
    parser.add_argument("--rework-days", type=int, default=7)
    parser.add_argument("--full", action="store_true")
    args = parser.parse_args()
    if not os.path.isdir(args.repo):
        print("Stability: not measured (not a git repository)")
        return 2
    try:
        print(report(args.repo, args.base, args.days, args.rework_days, args.full))
    except NotMeasured as reason:
        print(f"Stability: not measured ({reason})")
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
