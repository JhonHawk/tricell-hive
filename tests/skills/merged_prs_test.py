import json
from pathlib import Path
import subprocess
import sys
import unittest


SCRIPT = Path(__file__).resolve().parents[2] / "content/skills/flow-close/scripts/merged_prs.py"
OID = "a" * 40


def pull(branch, *, origin=10, author=3, base="development", merged=True, oid=OID):
    return {
        "merged_at": "2026-12-01T00:00:00Z" if merged else None,
        "head": {"ref": branch, "sha": oid, "repo": {"id": origin}},
        "base": {"ref": base, "repo": {"id": 10}},
        "user": {"id": author},
    }


def select(pages):
    return subprocess.run(
        [sys.executable, "-I", str(SCRIPT), "--repo-id", "10", "--author-id", "3", "--base", "development"],
        input=json.dumps(pages), capture_output=True, text=True,
    )


class MergedPRsTest(unittest.TestCase):
    def test_selects_across_pages_without_authorizing_a_forks_identical_tip(self):
        pages = [[pull("foreign", origin=11), pull("someone-else", author=4), pull("closed", merged=False)],
                 [pull("eligible"), pull("wrong-base", base="release")]]
        result = select(pages)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout), [{"branch": "eligible", "oid": OID}])

    def test_branch_reused_by_another_author_is_not_a_sweep_candidate(self):
        pages = [[pull("shared"), pull("other")], [pull("shared", author=4, base="release", merged=False)]]
        result = select(pages)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout), [{"branch": "other", "oid": OID}])

    def test_uncertain_history_only_blocks_the_affected_branches(self):
        hidden = pull("hidden")
        hidden["head"]["repo"] = None
        result = select([[pull("verified"), pull("hidden"), hidden, pull("old=branch")],
                         [pull("reused"), pull("reused", oid="b" * 40)]])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout), [{"branch": "verified", "oid": OID}])
        self.assertIn("old=branch", result.stderr)
        self.assertIn("hidden", result.stderr)
        self.assertIn("reused", result.stderr)

    def test_incomplete_page_never_returns_partial_authority(self):
        for pages in ([], [[pull("eligible")], None]):
            with self.subTest(pages=pages):
                result = select(pages)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(result.stdout, "")
