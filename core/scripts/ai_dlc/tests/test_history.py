import os
import tempfile
import unittest
from unittest import mock

from ai_dlc.history import Change, Commit, GitHistory, History, HistoryError, MemHistory
from ai_dlc.runner import FakeRunner, Result
from ai_dlc.tests.contracts import COMMITS, HistoryContract
from ai_dlc.tests.repo import Repo


def literal(commits):
    sha = {row[0]: format(at + 1, "040x") for at, row in enumerate(commits)}
    rows = [(Commit(sha=sha[name], parents=tuple(sha[p] for p in parents), subject=subject, body=body, author_date=date),
             files) for name, parents, subject, body, date, files in commits]
    return rows, sha


class MemHistoryTest(HistoryContract, unittest.TestCase):
    def make(self, commits):
        rows, sha = literal(commits)
        return MemHistory(rows, refs={"HEAD": sha["merge"]}), sha

    def test_head_is_the_last_commit(self):
        rows, sha = literal(COMMITS[:2])
        self.assertEqual(MemHistory(rows).commits("HEAD")[0].sha, sha["main"])

    def test_a_parent_comes_first(self):
        rows, _sha = literal(COMMITS[:2])
        with self.assertRaises(HistoryError):
            MemHistory(rows[::-1])

    def test_a_three_dot_range_is_refused(self):
        with self.assertRaisesRegex(HistoryError, "three-dot"):
            self.history.commits("HEAD...HEAD")


class GitHistoryTest(HistoryContract, unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        scratch = tempfile.TemporaryDirectory()
        cls.addClassCleanup(scratch.cleanup)
        cls.repo = Repo(scratch.name)
        cls.shas = {}
        for name, parents, subject, body, date, files in COMMITS:
            message = subject + ("\n\n" + body if body else "")
            cls.shas[name] = cls.repo.commit(files, [cls.shas[p] for p in parents], message, date)
        cls.repo.git("update-ref", "HEAD", cls.shas["merge"])

    def make(self, commits):
        return GitHistory(self.repo.path), self.shas

    def test_a_hooks_variables_are_ignored(self):
        with mock.patch.dict(os.environ, GIT_DIR="/nonexistent/hook", GIT_INDEX_FILE="/nonexistent/index"):
            self.assertEqual(self.history.blob("HEAD", "keep.txt"), b"k2\n")
            self.assertEqual(self.names(self.history.commits("HEAD"))[0], "merge")

    def test_a_directory_is_not_a_file(self):
        sha = self.repo.commit({"d/f": "x"}, (), "directory", "2026-01-06T00:00:00+00:00")
        self.assertEqual((self.history.blob(sha, "d"), self.history.blob(sha, "d/f")), (None, b"x"))

    def test_an_empty_repository_path_raises(self):
        self.addCleanup(os.chdir, os.getcwd())
        os.chdir(self.repo.path)
        with self.assertRaises(HistoryError):
            GitHistory("")

    def test_what_is_not_a_commit_is_refused_by_commits(self):
        tree = self.repo.git("rev-parse", "HEAD^{tree}")
        for rev in ("^HEAD", "HEAD:", "HEAD:keep.txt", tree, "HEAD.." + tree, tree + "..HEAD", "HEAD..^HEAD", "a\0b"):
            with self.subTest(rev=rev), self.assertRaises(HistoryError):
                self.history.commits(rev)
        self.assertEqual(len(self.history.commits("..")), 0)

    def test_an_option_or_a_negated_revision_is_not_a_revision(self):
        with self.assertRaises(HistoryError):
            self.history.commits("--all")
        with self.assertRaises(HistoryError):
            self.history.changed("^HEAD", "HEAD")

    def test_a_path_with_a_nul_raises(self):
        with self.assertRaises(HistoryError):
            self.history.blob("HEAD", "a\0b")


class GitHistoryFailureTest(unittest.TestCase):
    def test_a_failing_git_raises_with_its_words(self):
        runner = FakeRunner(lambda call: Result(rc=128, stderr=b"fatal: boom\n"))
        history = GitHistory("/repo", runner)
        for ask in (lambda: history.commits("HEAD"), lambda: history.changed("a", "b"), lambda: history.blob("a", "f"),
                    lambda: history.merge_base("a", "b"), lambda: history.is_ancestor("a", "b"),
                    lambda: history.tree("a")):
            with self.assertRaises(HistoryError) as caught:
                ask()
            self.assertEqual(caught.exception.argv[:3], ("git", "-C", "/repo"))
            self.assertIn("boom", caught.exception.stderr)
        self.assertEqual(len(runner.calls), 6)

    def test_a_torn_log_raises(self):
        for torn in (b"sha\0", b"sha\0parent\0subject\0body\0date"):
            with self.assertRaises(HistoryError):
                GitHistory("/repo", FakeRunner(lambda call: Result(rc=0, stdout=torn))).commits("HEAD")


class ThrowawayHistoryTest(HistoryContract, unittest.TestCase):
    """The contract is usable by a history this package does not know: here, one that forwards to another."""

    def make(self, commits):
        rows, sha = literal(commits)
        inner = MemHistory(rows, refs={"HEAD": sha["merge"]})

        class Forward(History):
            def commits(self, rev_range):
                return inner.commits(rev_range)

            def changed(self, base, tip):
                return inner.changed(base, tip)

            def blob(self, ref, path):
                return inner.blob(ref, path)

            def merge_base(self, a, b):
                return inner.merge_base(a, b)

            def is_ancestor(self, a, b):
                return inner.is_ancestor(a, b)

            def tree(self, ref):
                return inner.tree(ref)

        return Forward(), sha


class HistoryBaseTest(unittest.TestCase):
    def test_a_missing_method_names_itself(self):
        for name, args in (("commits", ("HEAD",)), ("changed", ("a", "b")), ("blob", ("a", "f")),
                           ("merge_base", ("a", "b")), ("is_ancestor", ("a", "b")), ("tree", ("a",))):
            with self.assertRaisesRegex(NotImplementedError, r"History\.%s" % name):
                getattr(History(), name)(*args)

    def test_records_need_only_what_identifies_them(self):
        self.assertEqual(Commit(sha="a").parents, ())
        self.assertIsNone(Change(status="M", path="f").old_path)
