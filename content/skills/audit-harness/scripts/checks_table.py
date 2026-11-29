#!/usr/bin/env python3
"""Check that a repository with CI workflows keeps a checks-by-path table in its AGENTS.md.

The table maps changed paths to the command that checks them, so an agent knows the
scope of a change without running the whole suite. Its header holds the cells
`Changed paths` and `Check`, under any heading.

Subcommand:
  check <repo>  Exit 0 when the repository has no `.github/workflows/*.yml` (printing
                `no CI workflows`) or its `AGENTS.md` holds the table. Exit 1 when it
                has workflows and no table, printing each workflow job with its `run:`
                lines and `on.*.paths` filters as candidate rows. Exit 2 when an input
                cannot be read.

The script only reads; it installs nothing and uses no network. It reads each workflow
line by line and does not parse YAML.
"""

import argparse
import pathlib
import re
import sys

FENCE_RE = re.compile(r"^\s*(```|~~~)")
KEY_RE = re.compile(r"^(\s*)([A-Za-z0-9_-]+):\s*(.*?)\s*$")
ITEM_RE = re.compile(r"^(\s*)-\s+(.*?)\s*$")
BLOCK_RE = re.compile(r"^[|>](?:\d[+-]?|[+-]\d?)?$")
OTHER_CI = (".gitlab-ci.yml", ".circleci/config.yml", "azure-pipelines.yml")


class Unreadable(Exception):
    pass


def read_text(path):
    try:
        return path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as exc:
        raise Unreadable(f"{path}: {exc.__class__.__name__}") from exc


def printable(text):
    return "".join(c if c.isprintable() else repr(c)[1:-1] for c in text)


def cells(line):
    stripped = line.strip()
    if not stripped.startswith("|"):
        return None
    return [cell.strip() for cell in stripped.strip("|").split("|")]


def has_table(text):
    """True when a markdown table outside a fence has the header cells `Changed paths` and `Check`."""
    fenced = False
    for line in text.splitlines():
        if FENCE_RE.match(line):
            fenced = not fenced
            continue
        header = None if fenced else cells(line)
        if header and "Changed paths" in header and "Check" in header:
            return True
    return False


def strip_comment(value):
    """Drop a trailing YAML comment: a `#` after whitespace, outside a leading quoted scalar."""
    value = value.strip()
    if value[:1] in ("'", '"'):
        end = value.find(value[0], 1)
        if end != -1:
            return value[: end + 1]
    return re.split(r"\s#", value, maxsplit=1)[0].strip()


def unquote(value):
    value = strip_comment(value)
    if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":
        return value[1:-1]
    return value


def inline_list(value):
    value = strip_comment(value)
    if value.startswith("[") and value.endswith("]"):
        return [unquote(part) for part in value[1:-1].split(",") if part.strip()]
    return [unquote(value)] if value else []


def parse_workflow(text):
    """Return (filters, jobs): the `paths:` filters and, per job, its name and `run:` lines."""
    filters = []
    jobs = []
    in_jobs = False
    jobs_indent = None
    job = None
    block = None  # (owner indent, target list) while reading a block scalar
    paths_indent = None
    lines = text.splitlines()
    for line in lines:
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        indent = len(line) - len(line.lstrip())
        if block is not None:
            if indent > block[0]:
                block[1].append(line.strip())
                continue
            block = None
        if paths_indent is not None:
            item = ITEM_RE.match(line)
            if item and len(item.group(1)) >= paths_indent:
                filters.append(unquote(item.group(2)))
                continue
            paths_indent = None
        key = KEY_RE.match(line)
        if not key:
            item = ITEM_RE.match(line)
            if item and job is not None:
                inner = KEY_RE.match(item.group(2))
                if inner and inner.group(2) == "run" and strip_comment(inner.group(3)):
                    block = _run(job, strip_comment(inner.group(3)), indent)
            continue
        name, value = key.group(2), strip_comment(key.group(3))
        if indent == 0:
            in_jobs = name == "jobs"
            jobs_indent = None
            job = None
            continue
        if name in ("paths", "paths-ignore") and not in_jobs:
            label = "" if name == "paths" else "!"
            if value:
                filters.extend(label + path for path in inline_list(value))
            else:
                paths_indent = indent
            continue
        if not in_jobs:
            continue
        if jobs_indent is None:
            jobs_indent = indent
        if indent == jobs_indent:
            job = {"id": name, "runs": []}
            jobs.append(job)
        elif job is not None and name == "run" and value:
            block = _run(job, value, indent)
    return filters, jobs


def _run(job, value, indent):
    if BLOCK_RE.match(value):
        job["runs"].append([])
        return (indent, job["runs"][-1])
    job["runs"].append([unquote(value)])
    return None


def inside(root, path):
    try:
        path.resolve().relative_to(root.resolve())
    except (OSError, ValueError):
        return False
    return True


def workflows(root):
    """Regular, non-link workflow files whose real path stays inside the repository."""
    folder = root / ".github" / "workflows"
    if not folder.is_dir() or not inside(root, folder):
        return []
    return sorted(
        p for p in folder.iterdir()
        if p.suffix in (".yml", ".yaml") and not p.is_symlink() and p.is_file() and inside(root, p)
    )


def other_ci(root):
    return [rel for rel in OTHER_CI if (root / rel).is_file() and not (root / rel).is_symlink() and inside(root, root / rel)]


def check(path):
    root = pathlib.Path(path)
    if not root.is_dir():
        raise Unreadable(f"{path}: not a directory")
    files = workflows(root)
    others = other_ci(root)
    if not files and not others:
        print("no CI workflows")
        return 0
    entry = root / "AGENTS.md"
    if entry.is_file() and has_table(read_text(entry)):
        print("ok: AGENTS.md holds a checks-by-path table")
        return 0
    print("finding: the repository has CI workflows and its AGENTS.md has no table with the header cells `Changed paths` and `Check`")
    for rel in others:
        print(f"finding: found the CI file {rel}; its rows are not proposed, only GitHub Actions workflows are read")
    if files:
        print("candidate rows from the workflows:")
    for file in files:
        filters, jobs = parse_workflow(read_text(file))
        shown = ", ".join(f"`{printable(p)}`" for p in filters) or "no paths filter"
        print(f"- {printable(file.name)} · paths: {shown}")
        for job in jobs:
            print(f"  - job {printable(job['id'])}")
            for run in job["runs"]:
                for command in run:
                    print(f"    run: {printable(command)}")
    return 1


def main(argv=None):
    parser = argparse.ArgumentParser(description="Check for a checks-by-path table in AGENTS.md.")
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("check").add_argument("path")
    args = parser.parse_args(argv)
    try:
        return check(args.path)
    except Unreadable as exc:
        print(f"error: {printable(str(exc))}")
        return 2


if __name__ == "__main__":
    sys.exit(main())
