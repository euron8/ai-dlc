import contextlib
import io
import os
import subprocess
import tempfile
import unittest
from unittest import mock

from ai_dlc import root

# No directory above it can carry a marker, whatever the machine keeps above its temporary directory.
BARE = "/nonexistent/ai-dlc/scripts"


class RootCase(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.top = os.path.realpath(scratch.name)
        self.addCleanup(os.chdir, os.getcwd())

    def dir(self, *parts):
        path = os.path.join(self.top, *parts)
        os.makedirs(path, exist_ok=True)
        return path


class ResolveTest(RootCase):
    def test_each_rung_in_order(self):
        scripts = self.dir("installed", "scripts", "ai-dlc")
        work = self.dir("work", "deep", "er")
        self.dir("installed", ".claude")
        self.dir("work", ".git")
        both = {"AI_DLC_PROJECT_ROOT": "/set/../as written", "CLAUDE_PROJECT_DIR": "/claude"}
        claude = {"AI_DLC_PROJECT_ROOT": "", "CLAUDE_PROJECT_DIR": "/claude"}
        self.assertEqual(root.resolve(scripts, both, work), "/set/../as written")
        self.assertEqual(root.resolve(scripts, claude, work), self.top + "/installed")
        self.assertEqual(root.resolve(BARE, claude, work), "/claude")
        self.assertEqual(root.resolve(BARE, {}, work), self.top + "/work")

    def test_nothing_resolves(self):
        self.assertIsNone(root.resolve(BARE, {}, BARE))
        self.assertIsNone(root.resolve("/", {}, "/"))

    def test_the_markers(self):
        for name, marker in (("a", ".git"), ("b", ".claude"), ("c", "core/skills/ai-dlc")):
            below = self.dir(name, "x", "y")
            self.dir(name, marker)
            self.assertEqual(root.resolve(below, {}, "/"), os.path.join(self.top, name))
        below = self.dir("worktree", "x")
        for name in (".git", ".claude"):
            with open(os.path.join(self.top, "worktree", name), "w") as handle:
                handle.write("gitdir: x\n")
            found = root.resolve(below, {}, "/")
            os.unlink(os.path.join(self.top, "worktree", name))
            self.assertEqual(found == self.top + "/worktree", name == ".git")

    def test_the_package_finds_its_own_scripts_directory(self):
        with mock.patch.object(root, "__file__", self.dir("p", "s", "ai_dlc") + "/root.py"):
            self.dir("p", ".claude")
            self.assertEqual(root.scripts_dir(), self.top + "/p/s")
            self.assertEqual(root.resolve(env={}, cwd="/"), self.top + "/p")

    def test_a_scripts_directory_reached_through_dots_and_a_link(self):
        self.dir("p", "s", "ai_dlc")
        self.dir("elsewhere", "deep")
        os.symlink(self.top + "/elsewhere/deep", self.top + "/link")
        for given, want in (("/p/x/../s", "/p/s"), ("/link/../../p/s", "/p/s")):
            with mock.patch.object(root, "__file__", self.top + given + "/ai_dlc/root.py"):
                self.assertEqual(root.scripts_dir(), self.top + want)


class LogicalCwdTest(RootCase):
    def setUp(self):
        super().setUp()
        self.real = self.dir("real", "sub")
        self.dir("real", ".git")
        os.symlink(self.top + "/real", self.top + "/link")
        os.chdir(self.real)

    def found(self, pwd):
        return root.resolve(BARE, {} if pwd is None else {"PWD": pwd})

    def named(self, pwd, want):
        """The name logical_cwd gives, and the one the shell prints when it inherits the same PWD."""
        self.assertEqual(root.logical_cwd({"PWD": pwd}), want)
        if os.path.exists("/bin/bash"):
            shell = subprocess.run(["/bin/bash", "-c", "pwd"], env=dict(os.environ, PWD=pwd), stdin=subprocess.DEVNULL,
                                   stdout=subprocess.PIPE, universal_newlines=True, check=True)
            self.assertEqual(shell.stdout, want + "\n")

    def kept(self, pwd, found):
        self.named(self.top + pwd, self.top + pwd)
        self.assertEqual(self.found(self.top + pwd), self.top + found)

    def test_the_link_is_kept(self):
        self.kept("/link/sub", "/link")

    def test_a_dot_is_kept(self):
        self.kept("/./link/./sub", "/./link/.")

    def test_a_dot_dot_is_kept(self):
        self.kept("/real/../link/sub", "/real/../link")

    def test_a_double_slash_is_kept(self):
        self.kept("//link//sub", "//link")

    def test_a_trailing_slash_is_kept(self):
        self.kept("/link/sub/", "/link")
        os.chdir(self.top + "/real")
        self.kept("/link/", "/link/")

    def test_a_pwd_that_does_not_name_this_directory_is_ignored(self):
        other = self.dir("other", "sub")
        self.dir("other", ".git")
        self.assertEqual(self.found(None), self.top + "/real")
        for pwd in ("", other, self.top + "/gone"):
            with self.subTest(pwd=pwd):
                self.named(pwd, self.real)
                self.assertEqual(self.found(pwd), self.top + "/real")

    def test_a_relative_pwd_is_ignored(self):
        # Not compared with the shell: /bin/bash 3.2 prints a relative PWD that names this directory as it is written.
        for pwd in (".", "../sub", "link/sub"):
            with self.subTest(pwd=pwd):
                self.assertEqual(root.logical_cwd({"PWD": pwd}), self.real)
                self.assertEqual(self.found(pwd), self.top + "/real")


class RequireTest(RootCase):
    def test_the_refusal(self):
        err = io.StringIO()
        with contextlib.redirect_stderr(err), self.assertRaises(SystemExit) as caught:
            root.require(BARE, {}, BARE)
        self.assertEqual(caught.exception.code, 2)
        self.said(err)

    def test_a_deleted_directory_is_the_same_refusal(self):
        gone = self.dir("p", "gone")
        self.dir("p", ".git")
        os.chdir(gone)
        os.rmdir(gone)
        for env in ({}, {"PWD": gone}):
            err = io.StringIO()
            with contextlib.redirect_stderr(err), self.assertRaises(SystemExit) as caught:
                root.require(BARE, env)
            self.assertEqual(caught.exception.code, 2)
            self.said(err)
        self.assertEqual(root.resolve(BARE, {"CLAUDE_PROJECT_DIR": "/c"}), "/c")

    def said(self, err):
        self.assertEqual(err.getvalue(), "ERROR: cannot resolve the project root from %s (no .git or\n"
                         "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root.\n" % BARE)

    def test_the_answer(self):
        self.assertEqual(root.require("/", {"AI_DLC_PROJECT_ROOT": "/r"}, "/"), "/r")
