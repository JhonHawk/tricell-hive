#!/usr/bin/env python3
"""Count which guidance files agents opened in a project's sessions, from session transcripts.

Reads the Claude Code and Codex transcripts of the last N days whose session
started in a project root, below it or above it, subagents included, and
counts, for each Markdown file under the guidance folders, the sessions that
opened it: a Read call, a Skill call, a typed command (<command-name>), an
invoked_skills attachment, or a shell command that reads the file (cat, sed,
head, tail, less, more, bat, nl, awk). It lists apart the files no session
opened, the files the host loads at startup, and those it loads without a read
(rules with `paths`, nested CLAUDE.md or AGENTS.md), with their bytes. It reads
only tool names, the paths in their inputs, typed command names and attached
skill directories, never message text, and runs no transcript command.
"""

import argparse
import importlib.util
import json
import os
import re
import shlex
import subprocess
import sys
import tempfile
import time
from pathlib import Path

LIMIT = 25
CAPPED = ("opened", "never_opened", "startup", "host_loaded")
NOT_COVERED = ["grok", "pi", "opencode", "cursor", "antigravity"]
READERS = {"cat", "sed", "head", "tail", "less", "more", "bat", "nl", "awk"}
PREFIXES = {"sudo", "env", "command", "builtin", "exec", "time", "nohup"}
ASSIGN = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*=")
KEYWORDS = {"do", "then", "else", "elif", "if", "while", "until", "!", "{", "}"}
REDIRECT = re.compile(r"&>>?|<<<|<<-?|<>|>>|>\||[<>]&?")
ARITHMETIC, PAREN = re.compile(r"\$?\(\("), re.compile(r"""'[^']*'|"(?:\\.|[^"\\])*"|\\.|[()]""", re.DOTALL)
LITERAL, ESCAPED = re.compile(r"[^']*"), re.compile(r"[^'\\]*(?:\\.[^'\\]*)*", re.DOTALL)  # '…' and $'…'
LINE = re.compile(r"[^\n]*")
TYPED = re.compile(r"<command-name>/?([^<\s]+)</command-name>")
BASE_DIR = "Base directory for this skill: "
SKIP_DIRS = {"node_modules", "vendor", "dist", "build", "target", "venv", "__pycache__"}
ENTRY_FILES = ("AGENTS.md", "CLAUDE.md", "CLAUDE.local.md")


def _load(name):
    path = Path(__file__).resolve().parent / f"{name}.py"
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load {path}")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


TRANSCRIPTS = _load("transcripts")
EXTRACT = _load("extract_candidates")


def real(path):
    return os.path.realpath(os.path.expanduser(path))


def walk_md(top):
    """Markdown files under top, skipping hidden and dependency folders."""
    for folder, dirs, files in os.walk(top):
        dirs[:] = sorted(d for d in dirs if not d.startswith(".") and d not in SKIP_DIRS)
        for name in sorted(files):
            if name.endswith(".md"):
                yield os.path.join(folder, name)


class Guidance:
    """The measured files: every Markdown file under the guidance folders, keyed by real path."""

    def __init__(self, folders):
        self.files = {}
        self.by_name = {}
        for folder in folders:
            top = real(folder)
            if not os.path.isdir(top):
                continue
            for path in walk_md(top):
                self.files.setdefault(real(path), path)
            for skill in [top] + [os.path.join(top, d) for d in sorted(os.listdir(top))]:
                entry = os.path.join(skill, "SKILL.md")
                if os.path.isfile(entry):
                    self.by_name.setdefault(os.path.basename(skill), set()).add(real(entry))

    def match(self, path):
        key = real(path)
        return key if key in self.files else None


def arithmetic_end(command, at):
    """Where the "((…))" or "$((…))" at a position ends. None for anything else, such as a subshell inside another."""
    depth = 0
    for paren in PAREN.finditer(command, at) if ARITHMETIC.match(command, at) else ():
        depth += {"(": 1, ")": -1}.get(paren.group(), 0)
        if paren.group() == ")" and depth == 1:
            return paren.end() + 1 if command.startswith(")", paren.end()) else None
    return None


def shell_reads(command, cwd):
    """The Markdown paths a shell command reads with a reading program, resolved against the directory it ran in.

    Quotes are followed over the whole command, so a quoted operator is text and what "$(…)" runs is a command.
    Arithmetic is read as quoted text. Comments and heredoc bodies are skipped, control keywords before a program
    are dropped, and a cd inside parentheses ends with them.
    """
    found, outer, heredocs = [], [], []
    here, words, word, quoted, redirect = cwd or None, [], None, False, ""

    def end_word():
        nonlocal word, redirect
        if word is None:
            return
        if redirect in ("<<", "<<-"):
            heredocs.append((word, redirect == "<<-"))
        elif not redirect:
            words.append(word)
        word, redirect = None, ""

    def end_command():
        nonlocal here, words, redirect
        end_word()
        rest, words, redirect = words, [], ""
        while rest and (rest[0] in PREFIXES or rest[0] in KEYWORDS or ASSIGN.match(rest[0])):
            rest.pop(0)
        if rest and rest[0] in ("cd", "pushd"):
            here = EXTRACT.cd_target(rest[1:], here)
        elif rest and os.path.basename(rest[0]) in READERS:
            for name in rest[1:]:
                if name.endswith(".md") and not name.startswith("-") and "$" not in name:
                    name = os.path.expanduser(name)
                    if os.path.isabs(name):
                        found.append(name)
                    elif here:
                        found.append(os.path.join(here, name))

    at, end = 0, len(command)
    while at < end:
        char, at = command[at], at + 1
        if char == "\\":
            if command[at:at + 1] != "\n":
                word = (word or "") + command[at:at + 1]
            at += 1
        elif char == '"':
            word, quoted = word or "", not quoted
        elif (char == "$" or not quoted) and (stop := arithmetic_end(command, at - 1)):
            found += shell_reads('"%s"' % command[at:stop], here)
            word, at = (word or "") + "$", stop
        elif command.startswith("(", at) and (char == "$" or char in "<>" and not quoted):
            outer.append((here, words, (word or "") + "$", quoted, redirect))
            words, word, quoted, redirect, at = [], None, False, "", at + 1
        elif quoted:
            word += char
        elif char == "'":
            text = (ESCAPED if word and word.endswith("$") else LITERAL).match(command, at).group()
            word, at = (word or "") + text, at + len(text) + 1
            quoted = at > end
        elif char == "\n":
            end_command()
            for delimiter, tabs in heredocs:
                line = None
                while at < end and line != delimiter:
                    line = LINE.match(command, at).group()
                    at += len(line) + 1
                    line = line.lstrip("\t") if tabs else line
            heredocs.clear()
        elif char.isspace():
            end_word()
        elif char == "#" and word is None:
            at = LINE.match(command, at).end()
        elif REDIRECT.match(command, at - 1):
            end_word()
            redirect = REDIRECT.match(command, at - 1).group()
            at += len(redirect) - 1
        elif char in ";&|(":
            end_command()
            if char == "(":
                outer.append((here, [], None, False, ""))
        elif char == ")":
            end_command()
            if outer:
                here, words, word, quoted, redirect = outer.pop()
        else:
            word = (word or "") + char
    if not quoted:
        end_command()
    return found


class Opens:
    def __init__(self, guidance):
        self.guidance = guidance
        self.rows = {}

    def add(self, key, session, date, via):
        if key is None:
            return
        row = self.rows.setdefault(key, {"sessions": set(), "last": "", "via": set()})
        row["sessions"].add(session)
        row["last"] = max(row["last"], date)
        row["via"].add(via)

    def path(self, path, session, date, via):
        self.add(self.guidance.match(path), session, date, via)

    def skill(self, name, session, date, via):
        for key in self.guidance.by_name.get(name, ()):
            self.add(key, session, date, via)


def scan_claude(home, roots, cutoff, opens, stats):
    for path, start, child in TRANSCRIPTS.claude_sessions(home, roots, cutoff, stats, subagents=True):
        session = ("claude-code", str(path))
        stats["subagents" if child else "sessions"] += 1
        for record in TRANSCRIPTS.read_jsonl(path):
            date = TRANSCRIPTS.day(record.get("timestamp"), path)
            attachment = record.get("attachment")
            if isinstance(attachment, dict) and attachment.get("type") == "invoked_skills":
                for skill in attachment.get("skills") or []:
                    if not isinstance(skill, dict):
                        continue
                    first = str(skill.get("content") or "").split("\n", 1)[0]
                    if first.startswith(BASE_DIR):
                        opens.path(os.path.join(first[len(BASE_DIR):].strip(), "SKILL.md"), session, date, "attached")
                    else:
                        opens.skill(str(skill.get("name") or ""), session, date, "attached")
            content = (record.get("message") or {}).get("content")
            if record.get("type") == "user":
                for name in TYPED.findall(TRANSCRIPTS.text_of(content)):
                    opens.skill(name, session, date, "typed")
            if not isinstance(content, list):
                continue
            for item in content:
                if not isinstance(item, dict) or item.get("type") != "tool_use":
                    continue
                tool_input = item.get("input") or {}
                name = item.get("name")
                if name == "Read" and isinstance(tool_input.get("file_path"), str):
                    opens.path(tool_input["file_path"], session, date, "read")
                elif name == "Skill" and isinstance(tool_input.get("skill"), str):
                    opens.skill(tool_input["skill"], session, date, "skill")
                elif name == "Bash" and isinstance(tool_input.get("command"), str):
                    for read in shell_reads(tool_input["command"], record.get("cwd") or start):
                        opens.path(read, session, date, "shell")


def scan_codex(home, roots, cutoff, opens, stats):
    for path, meta, child in TRANSCRIPTS.codex_sessions(home, roots, cutoff, stats, subagents=True):
        session = ("codex", str(path))
        stats["subagents" if child else "sessions"] += 1
        for record in TRANSCRIPTS.read_jsonl(path):
            payload = record.get("payload") or {}
            item = payload.get("item") or {}
            if payload.get("type") != "item_completed" or item.get("type") != "CommandExecution":
                continue
            argv = item.get("command") or []
            if isinstance(argv, str):
                command = argv
            elif len(argv) >= 3 and os.path.basename(str(argv[0])) in EXTRACT.SHELLS and argv[1] in ("-c", "-lc", "-ic"):
                command = str(argv[2])
            else:
                command = shlex.join(str(a) for a in argv)
            cwd = TRANSCRIPTS.as_path(item.get("cwd")) or TRANSCRIPTS.as_path(meta.get("cwd"))
            date = TRANSCRIPTS.day(record.get("timestamp"), path)
            for read in shell_reads(command, cwd):
                opens.path(read, session, date, "shell")


def has_paths(path):
    """Whether a rule file's frontmatter scopes it with `paths`."""
    try:
        with open(path, encoding="utf-8", errors="replace") as handle:
            if handle.readline().strip() != "---":
                return False
            for line in handle:
                if line.strip() == "---":
                    return False
                if line.startswith("paths:"):
                    return True
    except OSError:
        return False
    return False


def entry_files(root):
    """The files a host loads from a project root: at startup, and without a read (scoped rules, nested entries)."""
    startup, loaded = [], []
    for name in ENTRY_FILES:
        for path in (os.path.join(root, name), os.path.join(root, ".claude", name)):
            if os.path.isfile(path):
                startup.append(path)
    rules = os.path.join(root, ".claude", "rules")
    for path in walk_md(rules) if os.path.isdir(rules) else []:
        (loaded.append((path, "paths")) if has_paths(path) else startup.append(path))
    loaded.extend((path, "nested") for path in nested_entries(root))
    return startup, loaded


def nested_entries(root):
    """Entry files below the root, in folders Git does not ignore when the root is a repository."""
    listed = subprocess.run(["git", "-c", "core.fsmonitor=false", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--",
                             *[f"*{n}" for n in ENTRY_FILES]], capture_output=True, text=True, check=False)
    if listed.returncode == 0:
        found = []
        for rel in sorted(set(filter(None, listed.stdout.split("\0")))):
            parts = rel.split("/")
            if len(parts) > 1 and parts[-1] in ENTRY_FILES and not any(
                    p.startswith(".") or p in SKIP_DIRS for p in parts[:-1]):
                found.append(os.path.join(root, *parts))
        return found
    found = []
    for folder, dirs, files in os.walk(root):
        dirs[:] = sorted(d for d in dirs if not d.startswith(".") and d not in SKIP_DIRS)
        if folder != root:
            found.extend(os.path.join(folder, n) for n in ENTRY_FILES if n in files)
    return found


def show(path, roots):
    """A path relative to its root, or with the home folder as ~, any secret-like part masked."""
    path = os.path.normpath(path)
    for root in sorted(roots, key=len, reverse=True):
        if path.startswith(root + os.sep):
            path = os.path.relpath(path, root)
            break
    else:
        home = str(Path.home())
        if path.startswith(home + os.sep):
            path = "~" + path[len(home):]
    return "/".join(EXTRACT.REDACTED if EXTRACT.secret_like(part) else part for part in path.split("/"))


def size(path):
    try:
        return os.path.getsize(path)
    except OSError:
        return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", action="append", required=True, help="project root; repeat for a workspace root")
    parser.add_argument("--guidance", action="append",
                        help="folder of guidance files to measure; repeat (default: each root's .agents/skills and .claude/skills)")
    parser.add_argument("--days", type=int, default=30)
    parser.add_argument("--full", action="store_true", help="write every row to a file in the temporary folder and name it")
    parser.add_argument("--claude-home", default=os.environ.get("CLAUDE_CONFIG_DIR") or str(Path.home() / ".claude"))
    parser.add_argument("--codex-home", default=os.environ.get("CODEX_HOME") or str(Path.home() / ".codex"))
    args = parser.parse_args()

    roots = set()
    for root in args.root:
        clean = os.path.normpath(os.path.expanduser(root))
        roots.update({clean, os.path.realpath(clean)})
    folders = args.guidance or [os.path.join(r, *p) for r in args.root for p in ((".agents", "skills"), (".claude", "skills"))]
    guidance = Guidance(folders)
    opens = Opens(guidance)
    cutoff = time.time() - args.days * 86400
    hosts = {h: {"sessions": 0, "subagents": 0, "unreadable": 0, "read": 0} for h in ("claude-code", "codex")}
    scan_claude(Path(args.claude_home), roots, cutoff, opens, hosts["claude-code"])
    scan_codex(Path(args.codex_home), roots, cutoff, opens, hosts["codex"])
    for stats in hosts.values():
        stats.pop("read")

    measured = set(guidance.files)
    opened = sorted(((guidance.files[k], r) for k, r in opens.rows.items()),
                    key=lambda item: (-len(item[1]["sessions"]), item[0]))
    never = sorted((p for k, p in guidance.files.items() if k not in opens.rows), key=lambda p: (-size(p), p))
    startup, loaded = [], []
    for root in sorted({os.path.realpath(r) for r in roots}):
        s, l = entry_files(root)
        startup += [p for p in s if real(p) not in measured]
        loaded += [(p, why) for p, why in l if real(p) not in measured]

    full = {
        "roots": sorted(set(args.root)), "window_days": args.days, "hosts": hosts, "not_covered": NOT_COVERED,
        "guidance": [show(real(f), roots) for f in folders if os.path.isdir(real(f))],
        "files": len(measured), "bytes": sum(size(p) for p in guidance.files.values()),
        "never_opened_bytes": sum(size(p) for p in never),
        "opened": [{"path": show(p, roots), "bytes": size(p), "sessions": len(r["sessions"]), "last": r["last"],
                    "via": sorted(r["via"])} for p, r in opened],
        "never_opened": [{"path": show(p, roots), "bytes": size(p)} for p in never],
        "startup": [{"path": show(p, roots), "bytes": size(p)} for p in startup],
        "host_loaded": [{"path": show(p, roots), "bytes": size(p), "why": why} for p, why in loaded],
    }
    out = {k: (v[:LIMIT] if isinstance(v, list) and k in CAPPED else v)
           for k, v in full.items()}
    omitted = {k: len(full[k]) - LIMIT for k in CAPPED if len(full[k]) > LIMIT}
    if omitted:
        out["omitted"] = omitted
    if args.full:
        handle, name = tempfile.mkstemp(prefix="guidance-reads-", suffix=".json")
        with os.fdopen(handle, "w", encoding="utf-8") as stream:
            json.dump(full, stream, ensure_ascii=False, indent=1)
        out["full"] = name
    json.dump(out, sys.stdout, ensure_ascii=False, separators=(",", ":"))
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
