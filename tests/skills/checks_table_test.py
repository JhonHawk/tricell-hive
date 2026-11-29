import pathlib
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/audit-harness/scripts/checks_table.py"

WORKFLOW = """name: ci
on:
  pull_request:
    paths:
      - 'src/**'
      - "docs/**"
  push:
    paths: [lib/**, tests/**]
jobs:
  unit:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: npm ci
      - name: Test
        run: |
          npm test
          npm run lint
  build:
    runs-on: ubuntu-latest
    steps:
      - run: npm run build
"""

TABLE = "| Changed paths | Check |\n| --- | --- |\n| `src/**` | `npm test` |\n"


def run(path):
    result = subprocess.run([sys.executable, "-I", str(SCRIPT), "check", str(path)], capture_output=True, text=True)
    return result.returncode, result.stdout + result.stderr


def write(root, rel, text):
    path = pathlib.Path(root, rel)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


class ChecksTableTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.root = self._tmp.name

    def test_no_workflows_passes(self):
        write(self.root, "AGENTS.md", "# Project\n")
        self.assertEqual(run(self.root), (0, "no CI workflows\n"))

    def test_workflows_without_a_table_list_candidate_rows(self):
        write(self.root, "AGENTS.md", "# Project\n\nRun the tests.\n")
        write(self.root, ".github/workflows/ci.yml", WORKFLOW)
        code, out = run(self.root)
        self.assertEqual(code, 1)
        for expected in ("`src/**`", "`docs/**`", "`lib/**`", "`tests/**`", "job unit", "run: npm ci", "run: npm test", "run: npm run lint", "job build", "run: npm run build"):
            self.assertIn(expected, out)

    def test_workflows_without_agents_file_fail(self):
        write(self.root, ".github/workflows/ci.yml", WORKFLOW)
        self.assertEqual(run(self.root)[0], 1)

    def test_table_under_any_heading_passes(self):
        write(self.root, "AGENTS.md", "## Verification\n\nText.\n\n" + TABLE)
        write(self.root, ".github/workflows/ci.yml", WORKFLOW)
        self.assertEqual(run(self.root)[0], 0)

    def test_table_without_the_check_column_or_inside_a_fence_does_not_count(self):
        other = "| Path | Owner |\n| --- | --- |\n| `src/**` | team |\n"
        fenced = "```markdown\n" + TABLE + "```\n"
        write(self.root, ".github/workflows/ci.yml", WORKFLOW)
        for text in (other, fenced):
            write(self.root, "AGENTS.md", text)
            self.assertEqual(run(self.root)[0], 1, text)

    def test_unreadable_input_exits_2(self):
        self.assertEqual(run(pathlib.Path(self.root, "missing"))[0], 2)
        write(self.root, "AGENTS.md", "x")
        write(self.root, ".github/workflows/ci.yml", WORKFLOW)
        pathlib.Path(self.root, "AGENTS.md").write_bytes(b"\xff\xfe\x00bad")
        self.assertEqual(run(self.root)[0], 2)

    def test_control_characters_in_a_command_do_not_add_output_lines(self):
        write(self.root, ".github/workflows/ci.yml", "jobs:\n  a:\n    steps:\n      - run: echo \x1b[31mred\n")
        self.assertNotIn("\x1b", run(self.root)[1])

    def test_workflow_file_name_is_printed_without_control_characters(self):
        write(self.root, ".github/workflows/a\x1b[31mb.yml", WORKFLOW)
        self.assertNotIn("\x1b", run(self.root)[1])

    def test_symlinked_workflow_is_not_followed_outside_the_repository(self):
        with tempfile.TemporaryDirectory() as outside:
            write(outside, "secret.yml", "jobs:\n  leak:\n    steps:\n      - run: echo outside-sentinel\n")
            folder = pathlib.Path(self.root, ".github/workflows")
            folder.mkdir(parents=True)
            (folder / "link.yml").symlink_to(pathlib.Path(outside, "secret.yml"))
            code, out = run(self.root)
        self.assertNotIn("outside-sentinel", out)
        self.assertEqual((code, out), (0, "no CI workflows\n"))

    def test_valid_yaml_forms_give_the_right_rows(self):
        write(self.root, ".github/workflows/ci.yml", """on:
  push:
    paths:
      - 'src/**' # the sources
      - lib/** # the library
jobs:
  a:
    defaults:
      run:
        shell: bash
    steps:
      - run: |2-
            indented
      - run: | # keep
          make test
      - run: make lint # trailing
""")
        code, out = run(self.root)
        self.assertEqual(code, 1)
        self.assertIn("`src/**`, `lib/**`", out)
        self.assertIn("run: indented", out)
        self.assertIn("run: make test", out)
        self.assertIn("run: make lint\n", out)
        self.assertNotIn("shell: bash", out)
        self.assertNotIn("run: \n", out)
        self.assertNotIn("keep", out)

    def test_other_ci_systems_without_a_table_exit_1_without_rows(self):
        for rel in (".gitlab-ci.yml", ".circleci/config.yml", "azure-pipelines.yml"):
            with self.subTest(rel), tempfile.TemporaryDirectory() as root:
                write(root, rel, "script: [make test]\n")
                code, out = run(root)
                self.assertEqual(code, 1)
                self.assertIn(rel, out)
                self.assertIn("not proposed", out)
                self.assertNotIn("make test", out)


if __name__ == "__main__":
    unittest.main()
