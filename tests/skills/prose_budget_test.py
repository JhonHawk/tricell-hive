from pathlib import Path
import os
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
SNIPPET = ROOT / "content/skills/audit-harness/assets/prose-budget.sh"


class ProseBudgetTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = Path(self.tmp.name)
        (self.repo / "skills" / "review").mkdir(parents=True)
        (self.repo / "AGENTS.md").write_text("a" * 100)
        (self.repo / "skills" / "review" / "SKILL.md").write_text("b" * 50)

    def tearDown(self):
        self.tmp.cleanup()

    def run_snippet(self, budget, env=None):
        if budget is not None:
            (self.repo / "prose-budget.txt").write_text(budget)
        result = subprocess.run(["sh", str(SNIPPET)], cwd=self.repo, capture_output=True, text=True,
                                env={**os.environ, **(env or {})}, check=False)
        return result.returncode, result.stdout + result.stderr

    def test_passes_when_every_file_is_within_its_budget(self):
        code, out = self.run_snippet("# guidance budget\n\nAGENTS.md 100\nskills/review/SKILL.md 80\n")
        self.assertEqual(code, 0, out)
        self.assertIn("2 files within budget", out)

    def test_fails_naming_the_file_its_size_budget_and_fix(self):
        code, out = self.run_snippet("AGENTS.md 99\nskills/review/SKILL.md 80")
        self.assertEqual(code, 1)
        self.assertIn("AGENTS.md is 100 bytes, over its budget of 99", out)
        self.assertIn("cut it, or raise its line in prose-budget.txt in the same pull request", out)
        self.assertNotIn("SKILL.md is", out)

    def test_fails_when_a_listed_file_is_missing(self):
        code, out = self.run_snippet("AGENTS.md 100\nskills/gone/SKILL.md 10\n")
        self.assertEqual(code, 1)
        self.assertIn("skills/gone/SKILL.md is listed in prose-budget.txt but missing", out)

    def test_fails_on_a_malformed_line(self):
        for line in ("AGENTS.md", "AGENTS.md lots", "AGENTS.md 10 extra", "AGENTS.md 99999999999999999999"):
            code, out = self.run_snippet(f"{line}\n")
            self.assertEqual(code, 1, line)
            self.assertIn("prose-budget.txt:1 is not '<path> <max bytes>'", out)

    def test_fails_without_a_budget_file_and_reads_another_path(self):
        code, out = self.run_snippet(None)
        self.assertEqual(code, 1)
        self.assertIn("prose-budget.txt not found", out)
        (self.repo / "ci").mkdir()
        (self.repo / "ci" / "budget").write_text("AGENTS.md 100\n")
        code, out = self.run_snippet(None, env={"PROSE_BUDGET": "ci/budget"})
        self.assertEqual(code, 0, out)


if __name__ == "__main__":
    unittest.main()
