"""Find and read the Claude Code and Codex session transcripts of a project.

Shared by the audit-harness scripts that read transcripts. It reads only and
never runs a command a transcript records.
"""

import datetime
import json
import urllib.parse


def as_path(cwd):
    """Codex records a command's directory as a file:// URL."""
    if isinstance(cwd, str) and cwd.startswith("file://"):
        return urllib.parse.unquote(urllib.parse.urlparse(cwd).path)
    return cwd if isinstance(cwd, str) else ""


def in_roots(cwd, roots):
    return bool(cwd) and any(cwd == r or cwd.startswith(r + "/") for r in roots)


def near_roots(cwd, roots):
    """A session started in a root, below one, or in a folder above one may run commands in a root."""
    return in_roots(cwd, roots) or any(bool(cwd) and r.startswith(cwd.rstrip("/") + "/") for r in roots)


def day(stamp, path):
    if isinstance(stamp, str) and len(stamp) >= 10:
        return stamp[:10]
    return datetime.date.fromtimestamp(path.stat().st_mtime).isoformat()


def read_jsonl(path):
    with open(path, encoding="utf-8", errors="replace") as handle:
        for line in handle:
            try:
                yield json.loads(line)
            except ValueError:
                continue


def text_of(content):
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        return "\n".join(i.get("text", "") for i in content if isinstance(i, dict))
    return ""


def first_cwd(path, field):
    for n, record in enumerate(read_jsonl(path)):
        cwd = field(record)
        if cwd:
            return cwd
        if n > 200:
            return ""
    return ""


def claude_sessions(home, roots, cutoff, stats, subagents=False):
    """Yield (path, start directory, is_subagent) for each Claude Code transcript changed since cutoff
    whose session started near a root; with subagents, each such session's subagent transcripts follow it."""
    projects = home / "projects"
    if not projects.is_dir():
        return
    for folder in projects.iterdir():
        if not folder.is_dir():
            continue
        for path in folder.glob("*.jsonl"):
            try:
                if path.stat().st_mtime < cutoff:
                    continue
                start = first_cwd(path, lambda r: r.get("cwd"))
                if not near_roots(start, roots):
                    continue
            except OSError:
                stats["unreadable"] += 1
                continue
            stats["read"] += 1
            yield path, start, False
            if subagents:
                for child in sorted((folder / path.stem / "subagents").glob("*.jsonl")):
                    stats["read"] += 1
                    yield child, start, True


def codex_sessions(home, roots, cutoff, stats, subagents=False):
    """Yield (path, session_meta payload, is_subagent) for each Codex transcript changed since cutoff
    whose session started near a root; subagent sessions only with subagents."""
    sessions = home / "sessions"
    if not sessions.is_dir():
        return
    for path in sessions.rglob("rollout-*.jsonl"):
        try:
            if path.stat().st_mtime < cutoff:
                continue
            meta = next((r.get("payload") or {} for r in read_jsonl(path) if r.get("type") == "session_meta"), {})
        except OSError:
            stats["unreadable"] += 1
            continue
        source = meta.get("source")
        child = isinstance(source, dict) and "subagent" in source
        if not near_roots(as_path(meta.get("cwd")), roots) or (child and not subagents):
            continue
        stats["read"] += 1
        yield path, meta, child
