import ast
import os
import shutil
import subprocess
import sys
import tempfile
import unittest

import ai_dlc
from ai_dlc.runner import SubprocessRunner
from ai_dlc.tests.repo import write

PACKAGE = os.path.dirname(os.path.abspath(ai_dlc.__file__))


class CheckFloorTest(unittest.TestCase):
    def test_both_sides(self):
        self.assertRegex(ai_dlc.check_floor((3, 8, 18)), r"^ai-dlc: needs Python 3\.9 or newer; this is .+ 3\.8\.18$")
        self.assertIsNone(ai_dlc.check_floor((3, 9, 0)))
        self.assertIsNone(ai_dlc.check_floor((4, 0, 0)))


class SyntaxTest(unittest.TestCase):
    """A partial guard: the parser refuses newer grammar, not a library call the floor lacks. The real check is this
    suite run by hand under a 3.9 interpreter (/usr/bin/python3 is 3.9.6)."""

    def parse(self, source, name="<seed>"):
        return ast.parse(source, name, feature_version=(3, 9))

    def test_every_file_parses_at_the_floor(self):
        with self.assertRaises(SyntaxError):
            self.parse("match x:\n    case 1:\n        pass\n")
        parsed = 0
        for base, _dirs, files in os.walk(PACKAGE):
            for name in files:
                if name.endswith(".py"):
                    with open(os.path.join(base, name), encoding="utf-8") as handle:
                        self.parse(handle.read(), name)
                    parsed += 1
        self.assertGreater(parsed, 0)

    def newer(self, source):
        return [type(node).__name__ for node in ast.walk(self.parse(source))
                if isinstance(node, (ast.JoinedStr, ast.AnnAssign, ast.NamedExpr))
                or getattr(node, "annotation", None) is not None or getattr(node, "returns", None) is not None]

    def test_what_runs_before_the_floor_check_is_old_syntax(self):
        self.assertEqual(self.newer("f'{x}'"), ["JoinedStr"])
        self.assertEqual(self.newer("x: int = 1\n(y := 2)"), ["AnnAssign", "NamedExpr"])
        self.assertEqual(self.newer("def f(a: int): pass"), ["arg"])
        for name in ("__init__.py", "__main__.py"):
            with open(os.path.join(PACKAGE, name), encoding="utf-8") as handle:
                self.assertEqual(self.newer(handle.read()), [], name)


class DispatchTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.scripts = os.path.join(scratch.name, "scripts")
        os.makedirs(self.scripts + "/ai_dlc")
        for name in ("__init__.py", "__main__.py"):
            shutil.copy(os.path.join(PACKAGE, name), self.scripts + "/ai_dlc")
        write(self.scripts + "/ai_dlc", {
            "three.py": "import sys\ndef main(argv):\n    print(argv)\n    return 3\n",
            "library.py": "VALUE = 1\n", "constant.py": "main = 3\n",
            "sub/__init__.py": "from ai_dlc.sub import part\ndef main(argv):\n    return part.CODE + len(argv)\n",
            "sub/part.py": "CODE = 5\n"})

    def run_main(self, *argv, cwd=None):
        return SubprocessRunner().run([sys.executable, "-I", "-B", self.scripts + "/ai_dlc/__main__.py"] + list(argv),
                                      cwd=cwd)

    def refused(self, done, words):
        self.assertEqual((done.rc, done.stdout), (2, b""), done.stderr)
        self.assertEqual(done.stderr.count(b"\n"), 1)
        self.assertIn(words, done.stderr)

    def test_a_module_gets_its_arguments_and_gives_its_status(self):
        done = self.run_main("three", "a", "--b")
        self.assertEqual((done.rc, done.stdout), (3, b"['a', '--b']\n"), done.stderr)

    def test_a_subpackage_is_dispatched_the_same_way(self):
        self.assertEqual(self.run_main("sub", "x").rc, 6)

    def test_refusals(self):
        self.refused(self.run_main("nowhere"), b"no module ai_dlc.nowhere")
        self.refused(self.run_main("library"), b"ai_dlc.library has no main")
        self.refused(self.run_main("constant"), b"ai_dlc.constant has no main")
        for bad in ("a.b", "../three", "Three", "9", "three\n", "", "--help"):
            self.refused(self.run_main(bad), b"is not a module name")
        self.refused(self.run_main(), b"is not a module name")
        self.refused(self.run_main("--unit-tests", "x"), b"takes no argument")

    def test_unit_tests_finds_a_subpackages_tests(self):
        self.refused_empty(self.run_main("--unit-tests"))
        body = "import unittest\nclass T(unittest.TestCase):\n    def test_a(self): self.assertEqual(1, %d)\n"
        write(self.scripts + "/ai_dlc", {"sub/tests/__init__.py": "", "sub/tests/test_sub.py": body % 1})
        done = self.run_main("--unit-tests")
        self.assertEqual(done.rc, 0, done.stderr)
        self.assertRegex(done.stderr, rb"(?m)^Ran 1 test in ")
        write(self.scripts + "/ai_dlc", {"tests/__init__.py": "", "tests/test_red.py": body % 2})
        done = self.run_main("--unit-tests")
        self.assertEqual(done.rc, 1)
        self.assertRegex(done.stderr, rb"(?m)^Ran 2 tests in ")

    def test_a_test_file_discovery_would_skip_is_refused(self):
        body = "import unittest\nclass T(unittest.TestCase):\n    def test_a(self): self.assertEqual(1, %d)\n"
        write(self.scripts + "/ai_dlc", {"tests/__init__.py": "", "tests/test_ok.py": body % 1})
        for path in ("sub/deep/tests/test_red.py", "tests/test_a-b.py"):
            write(self.scripts + "/ai_dlc", {path: body % 2})
            self.refused(self.run_main("--unit-tests"), path.encode("ascii") + b" would not run")
            os.unlink(self.scripts + "/ai_dlc/" + path)
        self.assertEqual(self.run_main("--unit-tests").rc, 0)

    def test_a_run_whose_every_test_is_skipped_is_refused(self):
        body = "import unittest\nclass T(unittest.TestCase):\n    @unittest.skip('x')\n    def test_a(self): self.fail()\n"
        write(self.scripts + "/ai_dlc", {"tests/__init__.py": "", "tests/test_a.py": body})
        done = self.run_main("--unit-tests")
        self.assertEqual(done.rc, 2, done.stderr)
        self.assertIn(b"every one was skipped", done.stderr)
        write(self.scripts + "/ai_dlc", {"tests/test_a.py": body + "    def test_b(self): pass\n"})
        self.assertEqual(self.run_main("--unit-tests").rc, 0)

    def test_only_an_exit_status_is_passed_on(self):
        for value in ("None", "'found 3'", "2.0", "256", "-1"):
            write(self.scripts + "/ai_dlc", {"odd.py": "def main(argv):\n    return %s\n" % value})
            self.refused(self.run_main("odd"), b"odd: main returned " + value.encode("ascii"))

    def test_a_module_that_cannot_be_imported_is_one_line_and_status_2(self):
        write(self.scripts + "/ai_dlc", {
            "early.py": "import nosuchthing\n", "torn.py": "def f(:\n", "raises.py": "raise RuntimeError('two\\nlines')\n"})
        self.refused(self.run_main("early"), b"ai-dlc: early: ModuleNotFoundError: No module named 'nosuchthing'\n")
        self.refused(self.run_main("torn"), b"ai-dlc: torn: SyntaxError: ")
        self.refused(self.run_main("raises"), b"ai-dlc: raises: RuntimeError: two lines\n")

    def test_what_main_raises_is_pythons_to_report(self):
        write(self.scripts + "/ai_dlc", {"late.py": "def main(argv):\n    raise RuntimeError('late')\n",
                                         "leave.py": "import sys\ndef main(argv):\n    sys.exit(4)\n"})
        done = self.run_main("late")
        self.assertEqual((done.rc, done.stdout), (1, b""))
        self.assertTrue(done.stderr.startswith(b"Traceback (most recent call last):\n"), done.stderr)
        self.assertTrue(done.stderr.endswith(b"\nRuntimeError: late\n"), done.stderr)
        self.assertEqual(self.run_main("leave").rc, 4)

    def test_a_refusal_keeps_its_status_when_stderr_cannot_take_it(self):
        shutil.copy(os.path.join(PACKAGE, "root.py"), self.scripts + "/ai_dlc")
        write(self.scripts + "/ai_dlc", {"where.py": "from ai_dlc import root\ndef main(argv):\n    root.require()\n"})
        env = {k: v for k, v in os.environ.items() if k not in ("AI_DLC_PROJECT_ROOT", "CLAUDE_PROJECT_DIR", "PWD")}

        def unwritable():
            os.dup2(os.open(os.devnull, os.O_RDONLY), 2)

        for spoil in (lambda: os.close(2), unwritable):
            for name in ("nowhere", "where"):
                done = subprocess.run([sys.executable, "-I", "-B", self.scripts + "/ai_dlc/__main__.py", name], cwd="/",
                                      env=env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, preexec_fn=spoil)
                self.assertEqual((done.returncode, done.stdout), (2, b""), name)

    def refused_empty(self, done):
        self.assertNotEqual(done.rc, 0)
        self.assertIn(b"no unit test was found", done.stderr)

    def test_the_directory_may_be_relative_or_cross_a_link(self):
        top = os.path.dirname(self.scripts)
        done = SubprocessRunner().run([sys.executable, "-I", "-B", "scripts/ai_dlc/__main__.py", "three"], cwd=top)
        self.assertEqual(done.rc, 3, done.stderr)
        os.makedirs(top + "/far/away")
        os.symlink(top + "/far/away", top + "/link")
        done = SubprocessRunner().run([sys.executable, "-I", "-B", top + "/link/../../scripts/ai_dlc/__main__.py", "three"])
        self.assertEqual(done.rc, 3, done.stderr)
