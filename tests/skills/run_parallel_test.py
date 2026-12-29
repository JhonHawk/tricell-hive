from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest

RUNNER = Path(__file__).resolve().parent / "run_parallel.py"


class RunParallelTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name).resolve()
        self.tests = self.root / "tests" / "skills"
        self.tests.mkdir(parents=True)
        shutil.copy(RUNNER, self.tests)

    def write(self, path, text):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(textwrap.dedent(text))

    def run_it(self, *paths):
        done = subprocess.run([sys.executable, "-B", str(self.tests / "run_parallel.py"), *paths],
                              cwd=self.root, capture_output=True, text=True, timeout=60)
        return done.returncode, done.stdout + done.stderr

    def passing(self, name, body="pass"):
        self.write(f"tests/skills/{name}", f"""\
            import unittest
            class Case(unittest.TestCase):
                def test_one(self):
                    {body}
            """)

    def test_every_discovered_test_is_accounted_for(self):
        self.write("tests/skills/many_test.py", """\
            import unittest
            class Many(unittest.TestCase):
                pass
            for n in range(20):
                setattr(Many, f"test_{n}", lambda self: None)
            class Browser(unittest.TestCase):
                @classmethod
                def setUpClass(cls):
                    raise unittest.SkipTest("no browser")
                def test_a(self): self.fail("ran")
                def test_b(self): self.fail("ran")
            """)
        code, out = self.run_it()
        self.assertEqual(code, 0, out)
        self.assertIn("Ran 20 tests", out)
        self.assertIn("22 discovered", out)

    def test_a_class_with_a_shared_fixture_stays_in_one_process(self):
        self.write("tests/skills/shared_test.py", """\
            import pathlib, unittest
            class Base(unittest.TestCase):
                @classmethod
                def setUpClass(cls):
                    with open(pathlib.Path(__file__).with_name("setups"), "a") as f:
                        f.write("x")
            class Shared(Base):
                pass
            for n in range(20):
                setattr(Shared, f"test_{n}", lambda self: None)
            """)
        code, out = self.run_it()
        self.assertEqual(code, 0, out)
        self.assertEqual((self.tests / "setups").read_text(), "x")

    def test_a_failure_is_shown_and_fails_the_run(self):
        self.passing("good_test.py")
        self.passing("bad_test.py", 'self.fail("the reason")')
        code, out = self.run_it()
        self.assertEqual(code, 1, out)
        self.assertIn("bad_test.Case.test_one", out)
        self.assertIn("the reason", out)

    def test_a_process_that_dies_names_the_tests_it_left(self):
        self.passing("dies_test.py", "import os; os._exit(0)")
        code, out = self.run_it()
        self.assertEqual(code, 1, out)
        self.assertIn("without accounting for 1 of its 1 tests", out)
        self.assertIn("dies_test.Case.test_one", out)

    def test_a_test_file_that_cannot_load_fails_the_run(self):
        self.passing("good_test.py")
        self.write("tests/skills/broken_test.py", "import nothing_by_this_name\n")
        code, out = self.run_it()
        self.assertEqual(code, 1, out)
        self.assertIn("nothing_by_this_name", out)

    def selection_tree(self):
        self.write("content/skills/a/scripts/reader.py", "")
        self.write("content/skills/a/scripts/layout.py", 'load("reader")\n')
        self.write("content/skills/a/scripts/page.py", 'HELPER = "layout.py"\n')
        self.write("content/skills/a/scripts/alone.py", "")
        self.write("content/skills/a/assets/reader.json", "{}")
        self.passing("page_test.py", 'SCRIPT = "a/scripts/page.py"')
        self.passing("other_test.py", 'SCRIPT = "a/scripts/unrelated.py"')

    def test_a_script_runs_the_tests_that_reach_it_through_other_scripts(self):
        self.selection_tree()
        code, out = self.run_it("content/skills/a/scripts/reader.py")
        self.assertEqual(code, 0, out)
        self.assertIn("Selected 1 test files: page_test.py", out)
        self.assertIn("Ran 1 tests", out)

    def test_a_test_file_runs_itself(self):
        self.selection_tree()
        code, out = self.run_it("tests/skills/other_test.py")
        self.assertEqual(code, 0, out)
        self.assertIn("Selected 1 test files: other_test.py", out)

    def test_a_path_without_known_tests_runs_the_whole_suite_and_says_so(self):
        self.selection_tree()
        for path in ("content/skills/a/scripts/alone.py", "content/skills/a/assets/reader.json"):
            with self.subTest(path=path):
                code, out = self.run_it("tests/skills/other_test.py", path)
                self.assertEqual(code, 0, out)
                self.assertIn(f"Whole suite: no test file can be tied to {path}", out)
                self.assertIn("Ran 2 tests", out)


if __name__ == "__main__":
    unittest.main()
