import os
import tempfile
import unittest
from unittest import mock

from ai_dlc.runner import FakeRunner, Result, SubprocessRunner
from ai_dlc.tests.contracts import EXECUTABLE, FILES, TreeContract
from ai_dlc.tests.repo import Repo, write
from ai_dlc.tree import DiskTree, GitTree, MemTree, Tree, TreeError


class MemTreeTest(TreeContract, unittest.TestCase):
    def make(self, files, executable):
        return MemTree(files, executable)

    def test_text_is_stored_as_utf8(self):
        self.assertEqual(MemTree({"a": "\u00e9"}).read_bytes("a"), b"\xc3\xa9")

    def test_an_executable_path_must_be_in_the_tree(self):
        with self.assertRaises(TreeError):
            MemTree({"a": ""}, executable=["b"])


class DiskTreeTest(TreeContract, unittest.TestCase):
    def make(self, files, executable):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        write(scratch.name, files, executable)
        return DiskTree(scratch.name)

    def test_the_git_directory_is_not_listed(self):
        tree = self.make({"a": b"", ".git/config": b"", "sub/.git": b"gitdir: x"}, ())
        self.assertEqual(tree.paths(), ["a"])
        self.assertFalse(tree.exists(".git"))
        with self.assertRaises(TreeError):
            tree.read_bytes(".git/config")

    def test_a_link_is_its_target(self):
        tree = self.make({"dir/a": b"content"}, ())
        os.symlink("dir/a", os.path.join(tree.root, "file link"))
        os.symlink("dir", os.path.join(tree.root, "dir link"))
        self.assertEqual(tree.paths(), ["dir link", "dir/a", "file link"])
        self.assertEqual((tree.read_bytes("file link"), tree.read_bytes("dir link")), (b"dir/a", b"dir"))
        with self.assertRaises(TreeError):
            tree.read_bytes("dir link/a")

    def test_a_name_is_held_only_as_it_is_spelled(self):
        tree = self.make({"readme.md": b"r", "dir/a": b"a"}, ())
        self.assertTrue(tree.exists("readme.md") and tree.exists("dir/a") and tree.exists("dir"))
        for path in ("README.MD", "DIR/a", "dir/A", "DIR"):
            with self.subTest(path=path):
                self.assertFalse(tree.exists(path))
                with self.assertRaises(TreeError):
                    tree.read_bytes(path)
        self.assertEqual((tree.paths("DIR/"), tree.paths("dir/")), ([], ["dir/a"]))

    def test_no_directory(self):
        with self.assertRaises(TreeError):
            DiskTree("/nonexistent/ai-dlc")


class _RepoCase(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        scratch = tempfile.TemporaryDirectory()
        cls.addClassCleanup(scratch.cleanup)
        cls.repo = Repo(scratch.name)
        cls.sha = cls.repo.commit(FILES, (), "files", "2026-01-01T00:00:00+00:00", EXECUTABLE)


class TrackedDiskTreeTest(TreeContract, _RepoCase):
    def make(self, files, executable):
        return DiskTree.tracked(self.repo.path)

    def test_an_untracked_file_is_not_in_it(self):
        extra = os.path.join(self.repo.path, "untracked")
        write(self.repo.path, {"untracked": b"u"})
        self.addCleanup(os.unlink, extra)
        self.assertIn("untracked", DiskTree(self.repo.path).paths())
        tree = DiskTree.tracked(self.repo.path)
        self.assertEqual(tree.paths(), sorted(FILES))
        with self.assertRaises(TreeError):
            tree.read_bytes("untracked")

    def test_a_failing_git_raises(self):
        runner = FakeRunner(lambda call: Result(rc=128, stderr=b"fatal: boom"))
        with self.assertRaises(TreeError) as caught:
            DiskTree.tracked(self.repo.path, runner)
        self.assertIn("boom", str(caught.exception))


class GitTreeTest(TreeContract, _RepoCase):
    def make(self, files, executable):
        return GitTree(self.repo.path, self.sha, SubprocessRunner())

    def test_a_hooks_variables_are_ignored(self):
        bogus = dict.fromkeys(("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY"),
                              "/nonexistent/hook")
        with mock.patch.dict(os.environ, bogus):
            with GitTree(self.repo.path, self.sha) as tree:
                self.assertEqual(tree.read_bytes("a.txt"), FILES["a.txt"])
            self.assertEqual(DiskTree.tracked(self.repo.path).paths(), sorted(FILES))

    def test_one_process_serves_every_read_and_ends_at_close(self):
        started = []

        class Counting(SubprocessRunner):
            def start(self, argv, cwd=None, env=None):
                started.append(super().start(argv, cwd, env))
                return started[-1]

        tree = GitTree(self.repo.path, self.sha, Counting())
        self.assertEqual(started, [])
        for path in tree.paths():
            tree.read_bytes(path)
        self.assertEqual(len(started), 1)
        tree.close()
        self.assertEqual(started[0].close().rc, 0)
        with self.assertRaises(TreeError) as caught:
            tree.read_bytes("a.txt")
        self.assertIn("closed", str(caught.exception))

    def test_an_empty_repository_path_raises(self):
        self.addCleanup(os.chdir, os.getcwd())
        os.chdir(self.repo.path)
        with self.assertRaises(TreeError):
            GitTree("", self.sha)
        with self.assertRaises(TreeError):
            DiskTree.tracked("")

    def test_an_unknown_ref_raises(self):
        for ref in ("no-such-ref", "--help", ""):
            with self.assertRaises(TreeError):
                GitTree(self.repo.path, ref)


class GitTreeFailureTest(unittest.TestCase):
    SHA = "a" * 40

    def tree(self, answer):
        listing = Result(rc=0, stdout=("100644 blob %s\tf" % self.SHA).encode("ascii") + b"\0")
        self.runner = FakeRunner(lambda call: answer if "cat-file" in call.argv else listing)
        return GitTree("/repo", "HEAD", self.runner)

    def test_a_failing_git_raises(self):
        with self.assertRaises(TreeError) as caught:
            GitTree("/repo", "HEAD", FakeRunner(lambda call: Result(rc=128, stderr=b"fatal: boom")))
        self.assertIn("boom", str(caught.exception))

    def test_the_answer_is_checked(self):
        good = ("%s blob 3\nabc\n" % self.SHA).encode("ascii")
        self.assertEqual(self.tree(Result(rc=0, stdout=good)).read_bytes("f"), b"abc")
        self.assertEqual(self.runner.calls[-1].argv, ("git", "-C", "/repo", "cat-file", "--batch"))
        for bad in (b"", good[:-2], b"%s missing\n" % self.SHA.encode("ascii"), good.replace(b"a" * 40, b"b" * 40)):
            with self.assertRaises(TreeError):
                self.tree(Result(rc=0, stdout=bad)).read_bytes("f")


class ThrowawayTreeTest(TreeContract, unittest.TestCase):
    """The contract is usable by a tree this package does not know."""

    def make(self, files, executable):
        class Rows(Tree):
            def paths(self, prefix=""):
                return sorted(p for p in files if p.startswith(prefix))

            def exists(self, path):
                return path in files or bool(self.paths(path + "/"))

            def _row(self, path):
                if path not in files:
                    raise TreeError("no row %s" % path)
                return files[path]

            def read_bytes(self, path):
                return self._row(path)

            def is_executable(self, path):
                return self._row(path) is not None and path in executable

        return Rows()


class TreeBaseTest(unittest.TestCase):
    def test_a_missing_method_names_itself(self):
        for name, args in (("paths", ()), ("exists", ("a",)), ("read_bytes", ("a",)), ("is_executable", ("a",))):
            with self.assertRaisesRegex(NotImplementedError, r"Tree\.%s" % name):
                getattr(Tree(), name)(*args)
