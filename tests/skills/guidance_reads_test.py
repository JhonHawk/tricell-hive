from pathlib import Path
import json
import os
import subprocess
import sys
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/audit-harness/scripts/guidance_reads.py"
sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder

SECRETS = ["hunter2pass", "abcTOKENxyz123456789", "private message text"]


def claude_lines(cwd, session, events, sidechain=False):
    """One Claude Code transcript. An event is ("read", path), ("skill", name), ("bash", command),
    ("typed", name), ("attached", name, base_dir) or ("say", text)."""
    lines = []
    for i, event in enumerate(events):
        kind = event[0]
        base = {"cwd": cwd, "sessionId": session, "isSidechain": sidechain, "timestamp": f"2026-11-2{i % 9}T10:00:00Z"}
        if kind in ("read", "skill", "bash"):
            name, key = {"read": ("Read", "file_path"), "skill": ("Skill", "skill"), "bash": ("Bash", "command")}[kind]
            lines.append({**base, "type": "assistant", "message": {"content": [
                {"type": "tool_use", "id": f"t{i}", "name": name, "input": {key: event[1]}}]}})
        elif kind == "typed":
            lines.append({**base, "type": "user", "message": {"content":
                f"<command-message>{event[1]}</command-message>\n<command-name>/{event[1]}</command-name>"}})
        elif kind == "attached":
            lines.append({**base, "type": "attachment", "attachment": {"type": "invoked_skills", "skills": [
                {"name": event[1], "path": f"userSettings:{event[1]}",
                 "content": f"Base directory for this skill: {event[2]}\n\n# private message text"}]}})
        else:
            lines.append({**base, "type": "user", "message": {"content": [{"type": "text", "text": event[1]}]}})
    return "\n".join(json.dumps(line) for line in lines) + "\n"


def codex_lines(cwd, commands, source="cli"):
    lines = [{"timestamp": "2026-11-26T09:00:00Z", "type": "session_meta",
              "payload": {"id": "cx", "cwd": cwd, "source": source}}]
    for i, argv in enumerate(commands):
        lines.append({"timestamp": "2026-11-26T09:00:05Z", "type": "event_msg",
                      "payload": {"type": "item_completed", "item": {"type": "CommandExecution", "id": f"c{i}",
                                  "command": argv, "cwd": "file://" + cwd, "exit_code": 0,
                                  "aggregated_output": "private message text"}}})
    return "\n".join(json.dumps(line) for line in lines) + "\n"


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)
    return path


class GuidanceReadsTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        base = Path(os.path.realpath(self.tmp.name))
        self.base = base
        self.root = base / "shop"
        skills = self.root / ".agents" / "skills"
        write(skills / "review" / "SKILL.md", "# review\n" + "x" * 300)
        write(skills / "review" / "references" / "deep.md", "# deep\n")
        write(skills / "review" / "references" / "unused.md", "# unused\n" + "y" * 900)
        write(skills / "ship" / "SKILL.md", "# ship\n")
        write(skills / "plan" / "SKILL.md", "# plan\n")
        write(skills / "plan" / "references" / "shell.md", "# shell\n")
        write(skills / "plan" / "references" / "codex.md", "# codex\n")
        write(skills / "plan" / "references" / "sub.md", "# sub\n")
        write(skills / "never" / "SKILL.md", "# never\n")
        write(self.root / "AGENTS.md", "# agents\n" + "a" * 100)
        write(self.root / "CLAUDE.md", "@AGENTS.md\n")
        write(self.root / ".claude" / "rules" / "always.md", "# always\n")
        write(self.root / ".claude" / "rules" / "web.md", "---\npaths:\n  - \"web/**\"\n---\n# web\n")
        write(self.root / "packages" / "api" / "CLAUDE.md", "# api\n")
        write(self.root / "node_modules" / "dep" / "CLAUDE.md", "# vendored\n")
        self.skills = skills

        self.claude = base / "claude"
        self.codex = base / "codex"
        folder = self.claude / "projects" / "-shop"
        root = str(self.root)
        write(folder / "s1.jsonl", claude_lines(root, "s1", [
            ("read", str(skills / "review" / "references" / "deep.md")),
            ("skill", "review"),
            ("say", "private message text hunter2pass"),
            ("bash", "deploy --token abcTOKENxyz123456789"),
            ("bash", "cd .agents/skills/plan && sed -n 1,40p references/shell.md | head -5"),
            ("bash", "wc -c .agents/skills/plan/references/codex.md"),
        ]))
        write(folder / "s2.jsonl", claude_lines(root, "s2", [
            ("typed", "ship"),
            ("attached", "plan", str(skills / "plan")),
            ("read", str(skills / "review" / "references" / "deep.md")),
        ]))
        write(folder / "s2" / "subagents" / "agent-a.jsonl", claude_lines(root, "s2", [
            ("read", str(skills / "plan" / "references" / "sub.md")),
        ], sidechain=True))
        # A session elsewhere and one outside the window do not count.
        write(self.claude / "projects" / "-elsewhere" / "s3.jsonl", claude_lines(str(base / "elsewhere"), "s3", [
            ("read", str(skills / "never" / "SKILL.md")),
        ]))
        old = write(folder / "s4.jsonl", claude_lines(root, "s4", [("read", str(skills / "never" / "SKILL.md"))]))
        past = time.time() - 60 * 86400
        os.utime(old, (past, past))

        day = self.codex / "sessions" / "2026" / "11" / "26"
        write(day / "rollout-2026-11-26T09-00-00-cx1.jsonl", codex_lines(root, [
            ["/bin/zsh", "-lc", f"cat {skills / 'plan' / 'references' / 'codex.md'}"],
        ]))
        write(day / "rollout-2026-11-26T10-00-00-cx2.jsonl", codex_lines(root, [
            ["/bin/zsh", "-lc", "sed -n 1,5p .agents/skills/review/SKILL.md"],
        ], source={"subagent": {"thread_spawn": {}}}))

    def tearDown(self):
        self.tmp.cleanup()

    def run_script(self, *extra, guidance=()):
        result = subprocess.run(
            [sys.executable, "-I", str(SCRIPT), "--root", str(self.root), "--days", "30",
             *[a for g in guidance for a in ("--guidance", str(g))],
             "--claude-home", str(self.claude), "--codex-home", str(self.codex), *extra],
            capture_output=True, text=True, check=False)
        self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout, json.loads(result.stdout)

    def opened(self, out):
        return {row["path"].split(".agents/skills/")[-1]: row for row in out["opened"]}

    def test_counts_each_kind_of_open_by_session(self):
        _, out = self.run_script()
        opened = self.opened(out)
        self.assertEqual(opened["review/references/deep.md"]["sessions"], 2)
        self.assertEqual(opened["review/references/deep.md"]["via"], ["read"])
        self.assertEqual(opened["review/SKILL.md"]["via"], ["shell", "skill"])
        self.assertEqual(opened["review/SKILL.md"]["sessions"], 2, "the Codex subagent's shell read counts")
        self.assertEqual(opened["ship/SKILL.md"]["via"], ["typed"])
        self.assertEqual(opened["plan/SKILL.md"]["via"], ["attached"])
        self.assertEqual(opened["plan/references/shell.md"]["via"], ["shell"], "a cd moves where a relative path resolves")
        self.assertEqual(opened["plan/references/sub.md"]["via"], ["read"], "a Claude subagent's read counts")
        self.assertEqual(opened["plan/references/codex.md"]["via"], ["shell"], "a Codex shell read counts; wc is no read")
        self.assertEqual(opened["plan/references/codex.md"]["sessions"], 1)
        self.assertRegex(opened["review/references/deep.md"]["last"], r"^2026-11-2\d$")

    def test_lists_files_no_session_opened_largest_first(self):
        _, out = self.run_script()
        never = [row["path"].split(".agents/skills/")[-1] for row in out["never_opened"]]
        self.assertEqual(never, ["review/references/unused.md", "never/SKILL.md"])
        self.assertEqual(out["never_opened"][0]["bytes"], len("# unused\n" + "y" * 900))

    def test_reports_startup_and_host_loaded_files_apart(self):
        _, out = self.run_script()
        startup = {row["path"]: row["bytes"] for row in out["startup"]}
        self.assertEqual(startup, {"AGENTS.md": 109, "CLAUDE.md": 11, ".claude/rules/always.md": 9})
        loaded = {row["path"]: row["why"] for row in out["host_loaded"]}
        self.assertEqual(loaded, {".claude/rules/web.md": "paths", "packages/api/CLAUDE.md": "nested"})

    def test_shell_reads_follow_shell_grammar(self):
        loop = self.skills / "loop"
        for name in "abcdefgh":
            write(loop / f"{name}.md", f"# {name}\n")
        write(loop / "ghost.md", "# ghost\n")
        folder = self.claude / "projects" / "-shop"
        write(folder / "s6.jsonl", claude_lines(str(self.root), "s6", [
            ("bash", "for f in 1; do sed -n 1,5p .agents/skills/loop/a.md; done"),
            ("bash", "if true; then cat .agents/skills/loop/b.md; fi"),
            ("bash", "(cd .agents/skills/loop && cat c.md); cat .agents/skills/loop/d.md"),
            ("bash", "sed -n '1,9p' \\\n  .agents/skills/loop/e.md"),
            ("bash", "grep -q x <<< word; cat .agents/skills/loop/h.md"),
            ("bash", "git commit -F - <<'EOF'\ncat .agents/skills/loop/ghost.md\ncd /elsewhere\nEOF\ncat .agents/skills/loop/f.md"),
        ]))
        day = self.codex / "sessions" / "2026" / "11" / "27"
        write(day / "rollout-2026-11-27T09-00-00-cx3.jsonl", codex_lines(str(self.root), [
            ["python3", "-c", "cat .agents/skills/loop/ghost.md"],
            ["/bin/bash", "-c", "cat .agents/skills/loop/g.md"],
        ]))
        _, out = self.run_script(guidance=[loop])
        opened = {row["path"].rsplit("/", 1)[-1] for row in out["opened"]}
        self.assertEqual(opened, {f"{n}.md" for n in "abcdefgh"})
        self.assertEqual([row["path"].rsplit("/", 1)[-1] for row in out["never_opened"]], ["ghost.md"])

    def test_heredocs_end_where_the_shell_ends_them(self):
        docs = self.skills / "docs"
        for name in "abcdefghijklmnopqr":
            write(docs / f"{name}.md", f"# {name}\n")
        write(docs / "ghost.md", "# ghost\n")
        d = ".agents/skills/docs"
        folder = self.claude / "projects" / "-shop"
        write(folder / "s7.jsonl", claude_lines(str(self.root), "s7", [
            ("bash", f'git commit -m "handle << shift"\ncat {d}/a.md'),
            ("bash", f'python3 -c "x = 1 << n"\ncat {d}/b.md'),
            ("bash", f"cat <<'END-OF-TEXT'\nhello\nEND-OF-TEXT\ncat {d}/c.md"),
            ("bash", f"cat <<'EOF'\nline \\\nEOF\ncat {d}/d.md"),
            ("bash", f"(cd {d} && cat zz.md)>/dev/null; cat {d}/e.md"),
            ("bash", f"cat <<\\EOF\ncd /elsewhere\nEOF\ncat {d}/f.md"),
            ("bash", f"cat <<EOF\n  EOF\ncat {d}/ghost.md\nEOF\ncat {d}/g.md"),
            ("bash", f"cat <<EOF > notes.txt && cat {d}/h.md\nbody\nEOF"),
            ("bash", f"git commit -m \"$(cat <<'EOF'\ncat {d}/ghost.md\ncd /elsewhere\nEOF\n)\"\ncat {d}/i.md"),
            ("bash", f"grep -n '<<' notes.txt\ncat {d}/j.md"),
            ("bash", f"git commit -m 'one\ncat {d}/ghost.md\ncd /elsewhere'\ncat {d}/k.md"),
            ("bash", f"mask=$((1 << bits))\ncat {d}/l.md"),
            ("bash", f"((cd {d} && cat m.md) || true)\ncat {d}/n.md"),
            ("bash", f"lines=$((cat {d}/o.md; cat {d}/p.md) | wc -l)\ncat {d}/q.md"),
            ("bash", f"next=$(( $(cat {d}/r.md | wc -l) + 1 ))"),
        ]))
        _, out = self.run_script(guidance=[docs])
        opened = {row["path"].rsplit("/", 1)[-1] for row in out["opened"]}
        self.assertEqual(opened, {f"{n}.md" for n in "abcdefghijklmnopqr"})

    def test_git_listing_runs_no_repository_fsmonitor_command(self):
        subprocess.run(["git", "init", "-q", str(self.root)], check=True)
        marker = self.base / "ran"
        hook = write(self.base / "fsmonitor.sh", f"#!/bin/sh\ntouch {marker}\n")
        hook.chmod(0o755)
        subprocess.run(["git", "-C", str(self.root), "config", "core.fsmonitor", str(hook)], check=True)
        self.run_script()
        self.assertFalse(marker.exists())

    def test_nested_entries_skip_what_git_ignores(self):
        write(self.root / ".gitignore", "scratch/\n")
        write(self.root / "scratch" / "AGENTS.md", "# ignored\n")
        subprocess.run(["git", "init", "-q", str(self.root)], check=True)
        _, out = self.run_script()
        loaded = {row["path"] for row in out["host_loaded"]}
        self.assertEqual(loaded, {".claude/rules/web.md", "packages/api/CLAUDE.md"})

    def test_counts_sessions_per_host_with_subagents(self):
        _, out = self.run_script()
        self.assertEqual(out["hosts"]["claude-code"], {"sessions": 2, "subagents": 1, "unreadable": 0})
        self.assertEqual(out["hosts"]["codex"], {"sessions": 1, "subagents": 1, "unreadable": 0})

    def test_named_guidance_folder_replaces_the_default(self):
        _, out = self.run_script(guidance=[self.skills / "plan"])
        names = {row["path"].split(".agents/skills/")[-1] for row in out["opened"] + out["never_opened"]}
        self.assertEqual(names, {"plan/SKILL.md", "plan/references/shell.md", "plan/references/codex.md",
                                 "plan/references/sub.md"})

    def test_output_holds_no_message_text_or_secret(self):
        raw, _ = self.run_script()
        for secret in SECRETS:
            self.assertNotIn(secret, raw)

    def test_default_output_is_capped_at_realistic_volume_and_full_writes_a_file(self):
        for n in range(400):
            write(self.skills / f"bulk-{n:03d}" / "SKILL.md", f"# bulk {n}\n" + "z" * n)
        for n in range(150):
            write(self.root / ".claude" / "rules" / f"always-on-rule-{n:03d}.md", "# rule\n")
        folder = self.claude / "projects" / "-shop"
        for s in range(150):
            write(folder / f"busy{s}.jsonl", claude_lines(str(self.root), f"busy{s}", [
                ("read", str(self.skills / f"bulk-{(s * 7 + k) % 200:03d}" / "SKILL.md")) for k in range(20)]))

        raw, out = self.run_script()
        self.assertLessEqual(len(raw.encode()), 8192)
        self.assertGreater(out["omitted"]["opened"], 0)
        self.assertGreater(out["omitted"]["never_opened"], 0)
        self.assertGreater(out["omitted"]["startup"], 0)
        self.assertNotIn("full", out)

        _, short = self.run_script("--full")
        path = Path(short["full"])
        try:
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            full = json.loads(path.read_text())
            self.assertEqual(len(full["opened"]) + len(full["never_opened"]), 409)
            self.assertNotIn("omitted", full)
        finally:
            path.unlink()


if __name__ == "__main__":
    unittest.main()
