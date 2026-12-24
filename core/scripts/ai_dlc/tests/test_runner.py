import sys
import tempfile
import unittest

from ai_dlc.finding import Finding
from ai_dlc.runner import Call, FakeRunner, Result, Runner, Session, SubprocessRunner


class SubprocessRunnerTest(unittest.TestCase):
    ECHO = "import sys; d = sys.stdin.buffer.read(); sys.stdout.buffer.write(d + b'!'); sys.stderr.write('e'); sys.exit(3)"

    def test_run(self):
        done = SubprocessRunner().run([sys.executable, "-I", "-c", self.ECHO], stdin=b"in")
        self.assertEqual(done, Result(rc=3, stdout=b"in!", stderr=b"e"))

    def test_no_stdin_is_an_empty_one(self):
        self.assertEqual(SubprocessRunner().run([sys.executable, "-I", "-c", self.ECHO]).stdout, b"!")

    def test_cwd_and_env(self):
        code = "import os; print(os.path.samefile(os.getcwd(), %r), sorted(k for k in os.environ if k.startswith('T_')))"
        with tempfile.TemporaryDirectory() as scratch:
            done = SubprocessRunner().run([sys.executable, "-I", "-c", code % scratch], cwd=scratch, env={"T_A": "1"})
        self.assertEqual((done.rc, done.stdout), (0, b"True ['T_A']\n"))

    def test_an_absent_program_is_127(self):
        done = SubprocessRunner().run(["/nonexistent/program"])
        self.assertEqual(done.rc, 127)
        self.assertIn(b"/nonexistent/program", done.stderr)

    def test_a_session(self):
        code = "import sys\nfor l in sys.stdin: print(l.strip().upper()); print('rest', flush=True)\nsys.exit(4)"
        session = SubprocessRunner().start([sys.executable, "-I", "-c", code])
        self.assertEqual((session.ask(b"one\n"), session.read(5)), (b"ONE\n", b"rest\n"))
        self.assertEqual((session.ask(b"two\n"), session.read(5)), (b"TWO\n", b"rest\n"))
        self.assertEqual((session.close().rc, session.close().rc), (4, 4))
        self.assertEqual(session.ask(b"three\n"), b"")


class FakeRunnerTest(unittest.TestCase):
    def test_a_table(self):
        runner = FakeRunner({("git", "x"): Result(rc=1, stderr=b"no")})
        self.assertEqual(runner.run(["git", "x"], cwd="/c", stdin=b"i").rc, 1)
        self.assertEqual(runner.calls, [Call(argv=("git", "x"), cwd="/c", stdin=b"i")])
        with self.assertRaisesRegex(AssertionError, "no answer"):
            runner.run(["git", "y"])

    def test_the_bases_name_what_is_missing(self):
        with self.assertRaisesRegex(NotImplementedError, r"Runner\.run"):
            Runner().run(["x"])
        with self.assertRaisesRegex(NotImplementedError, r"Runner\.start"):
            Runner().start(["x"])
        with self.assertRaisesRegex(NotImplementedError, r"Session\.close"):
            Session().close()


class FindingTest(unittest.TestCase):
    def test_defaults_and_frozen(self):
        finding = Finding(code="A1", message="m")
        self.assertEqual((finding.path, finding.line, finding.severity), (None, None, "error"))
        with self.assertRaises(AttributeError):
            finding.code = "B"
