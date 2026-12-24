import contextlib
import io
import os
import tempfile
import unittest

from ai_dlc import deps
from ai_dlc.tests.repo import write


class FilesForTest(unittest.TestCase):
    def package(self, files):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        base = {"__init__.py": "", "__main__.py": "from ai_dlc import say\n"}
        base.update(files)
        write(scratch.name, base)
        return scratch.name

    def test_a_module_with_no_package_import(self):
        package = self.package({"alone.py": "import os\nimport ai_dlc\nfrom json import loads\n", "other.py": ""})
        self.assertEqual(deps.files_for(package, "alone"), ["__init__.py", "__main__.py", "alone.py"])

    def test_every_import_form_is_followed_through(self):
        package = self.package({
            "m.py": "import ai_dlc.a\nfrom ai_dlc import b, say\nfrom ai_dlc.c import (\n    name,\n    d,\n)\n"
                    "from . import e\nfrom .f import thing\n",
            "a.py": "from ai_dlc import g\n", "b.py": "", "c/__init__.py": "name = 1\n", "c/d.py": "", "e.py": "",
            "f.py": "thing = 1\n", "g.py": "", "unused.py": ""})
        self.assertEqual(deps.files_for(package, "m"), [
            "__init__.py", "__main__.py", "m.py", "a.py", "b.py", "c/__init__.py", "c/d.py", "e.py", "f.py", "g.py"])

    def test_an_import_is_found_wherever_it_stands(self):
        package = self.package({
            "m.py": "def f():\n    from ai_dlc import a\nif f:\n    import ai_dlc.b\nwith open(__file__):\n"
                    "    from ai_dlc import c\ntry:\n    from ai_dlc import d\nexcept ImportError:\n    from ai_dlc import e\n"
                    "TEXT = '''\nfrom ai_dlc import (never\n'''\n# from ai_dlc import never\n",
            "a.py": "", "b.py": "", "c.py": "", "d.py": "", "e.py": "", "never.py": ""})
        self.assertEqual(deps.files_for(package, "m"),
                         ["__init__.py", "__main__.py", "m.py", "a.py", "b.py", "c.py", "d.py", "e.py"])

    def test_relative_imports_inside_a_subpackage(self):
        package = self.package({
            "m.py": "from ai_dlc.sub.x import go\n", "sub/__init__.py": "", "sub/x.py": "from . import y\nfrom .. import top\n"
            "from ..other import z\nfrom .... import beyond\n", "sub/y.py": "", "sub/unnamed.py": "", "top.py": "",
            "other/__init__.py": "", "other/z.py": "", "beyond.py": ""})
        self.assertEqual(deps.files_for(package, "m"), [
            "__init__.py", "__main__.py", "m.py", "sub/__init__.py", "sub/x.py", "sub/y.py", "top.py",
            "other/__init__.py", "other/z.py"])

    def test_a_named_subpackage_is_whole_without_its_tests_and_an_imported_one_is_not(self):
        files = {"rev/__init__.py": "", "rev/x.py": "", "rev/y.py": "", "rev/deep/__init__.py": "", "rev/deep/z.py": "",
                 "rev/tests/__init__.py": "", "rev/tests/test_x.py": "", "rev/test_y.py": "",
                 "user.py": "from ai_dlc.rev import x\n"}
        package = self.package(files)
        self.assertEqual(deps.files_for(package, "rev"), [
            "__init__.py", "__main__.py", "rev/__init__.py", "rev/x.py", "rev/y.py", "rev/deep/__init__.py",
            "rev/deep/z.py"])
        self.assertEqual(deps.files_for(package, "user"),
                         ["__init__.py", "__main__.py", "user.py", "rev/__init__.py", "rev/x.py"])

    def test_a_cycle_ends(self):
        package = self.package({"a.py": "from ai_dlc import b\n", "b.py": "from ai_dlc import a\n"})
        self.assertEqual(deps.files_for(package, "a"), ["__init__.py", "__main__.py", "a.py", "b.py"])

    def test_refusals(self):
        package = self.package({"bad.py": "def f(:\n", "user.py": "from ai_dlc import bad\n", "gone.py": "import ai_dlc.nowhere\n"})
        with self.assertRaisesRegex(deps.DepsError, r"^no module ai_dlc\.absent$"):
            deps.files_for(package, "absent")
        with self.assertRaisesRegex(deps.DepsError, r"is not a module name$"):
            deps.files_for(package, "../x")
        with self.assertRaisesRegex(deps.DepsError, r"bad\.py: line 1: "):
            deps.files_for(package, "user")
        # A name with no file is an attribute, or an import that fails when it runs: neither is a file to list.
        self.assertEqual(deps.files_for(package, "gone"), ["__init__.py", "__main__.py", "gone.py"])


class MainTest(unittest.TestCase):
    def run_main(self, argv):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            status = deps.main(argv)
        return status, out.getvalue(), err.getvalue()

    def test_the_real_package(self):
        status, out, err = self.run_main(["deps", "deps"])
        self.assertEqual((status, err), (0, ""))
        self.assertEqual(out, "deps\tai_dlc/__init__.py\ndeps\tai_dlc/__main__.py\ndeps\tai_dlc/deps.py\n" * 2)
        for line in out.splitlines():
            self.assertTrue(os.path.isfile(os.path.join(os.path.dirname(os.path.dirname(deps.__file__)), line.split("\t")[1])))

    def test_a_bad_name_has_no_line_of_its_own_and_the_others_are_printed(self):
        status, out, err = self.run_main(["no_such_module", "deps"])
        self.assertEqual(status, 2)
        self.assertEqual(out, "deps\tai_dlc/__init__.py\ndeps\tai_dlc/__main__.py\ndeps\tai_dlc/deps.py\n")
        self.assertEqual(err, "ai-dlc: deps: no_such_module: no module ai_dlc.no_such_module\n")
        self.assertEqual(self.run_main([])[:2], (2, ""))
