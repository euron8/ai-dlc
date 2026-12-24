"""What every Tree and every History must answer. A TestCase inherits one of these with a make() factory.

Not a test module itself, so discovery runs a contract only through the classes that inherit it.
"""
from ai_dlc.history import Change, HistoryError
from ai_dlc.tree import TreeError

FILES = {"a.txt": b"one\ntwo\n", "dir/run.sh": b"#!/bin/sh\n", "dir/sub/z.bin": b"\x00\xff\r\n", "dir.txt": b"",
         "sp ace/caf\u00e9.md": "caf\u00e9\n".encode("utf-8")}
EXECUTABLE = ("dir/run.sh",)


class TreeContract:
    def make(self, files, executable):
        """A tree holding exactly files (path -> bytes), those in executable marked so."""
        raise NotImplementedError("make")

    def tree(self):
        tree = self.make(FILES, EXECUTABLE)
        self.addCleanup(tree.close)
        return tree

    def test_paths_are_sorted_and_filtered_by_prefix(self):
        tree = self.tree()
        self.assertEqual(tree.paths(), sorted(FILES))
        self.assertEqual(tree.paths("dir/"), ["dir/run.sh", "dir/sub/z.bin"])
        self.assertEqual(tree.paths("dir"), ["dir.txt", "dir/run.sh", "dir/sub/z.bin"])
        self.assertEqual(tree.paths("dir/s"), ["dir/sub/z.bin"])
        self.assertEqual(tree.paths("nowhere/"), [])

    def test_contents(self):
        tree = self.tree()
        self.assertEqual({path: tree.read_bytes(path) for path in tree.paths()}, FILES)
        self.assertEqual(tree.read_bytes("a.txt"), FILES["a.txt"])
        self.assertEqual(tree.read_text("sp ace/caf\u00e9.md"), "caf\u00e9\n")

    def test_exists(self):
        tree = self.tree()
        self.assertEqual([tree.exists(p) for p in ("a.txt", "dir", "dir/sub", "di", "dir/none")],
                         [True, True, True, False, False])

    def test_executable(self):
        tree = self.tree()
        self.assertEqual([p for p in tree.paths() if tree.is_executable(p)], list(EXECUTABLE))

    def test_a_missing_path_raises(self):
        tree = self.tree()
        self.assertEqual(tree.read_bytes("dir.txt"), b"")
        for ask in (tree.read_bytes, tree.read_text, tree.is_executable):
            for path in ("gone.txt", "dir", "dir/gone"):
                with self.assertRaises(TreeError) as caught:
                    ask(path)
                self.assertIn(path, str(caught.exception))

    def test_a_path_out_of_the_tree_raises(self):
        tree = self.tree()
        for path in ("", "/a.txt", "../a.txt", "./a.txt", "dir//run.sh", "dir/"):
            with self.assertRaises(TreeError):
                tree.read_bytes(path)

    def test_text_that_is_not_utf8_raises(self):
        with self.assertRaises(TreeError) as caught:
            self.tree().read_text("dir/sub/z.bin")
        self.assertIn("dir/sub/z.bin", str(caught.exception))

    def test_close_twice(self):
        tree = self.tree()
        tree.read_bytes("a.txt")
        tree.close()
        tree.close()


LONG = "".join("line %d\n" % n for n in range(40))
# Oldest first: (name, parent names, subject, body, date, files).
COMMITS = (
    ("root", (), "first", "", "2026-01-01T00:00:00+00:00", {"keep.txt": "k\n", "old name.txt": LONG, "gone.txt": "g\n"}),
    ("main", ("root",), "second: moves", "body line one\n\nbody line two", "2026-01-02T03:04:05+05:30",
     {"keep.txt": "k2\n", "new name.txt": LONG, "caf\u00e9.txt": "c\n"}),
    ("side", ("root",), "a side branch", "", "2026-01-03T00:00:00-02:00",
     {"keep.txt": "k\n", "old name.txt": LONG, "gone.txt": "g\n", "side.txt": "s\n"}),
    ("merge", ("main", "side"), "merge", "", "2026-01-04T00:00:00+00:00",
     {"keep.txt": "k2\n", "new name.txt": LONG, "caf\u00e9.txt": "c\n", "side.txt": "s\n"}),
    ("island", (), "no shared root", "", "2026-01-05T00:00:00+00:00", {"island.txt": "i\n"}),
)


class HistoryContract:
    def make(self, commits):
        """(a history holding commits, a dict from each commit's name to its sha). HEAD is the commit named merge."""
        raise NotImplementedError("make")

    def setUp(self):
        super().setUp()
        self.history, self.sha = self.make(COMMITS)

    def names(self, commits):
        back = {sha: name for name, sha in self.sha.items()}
        return [back[commit.sha] for commit in commits]

    def test_commit_fields(self):
        got = {self.names([commit])[0]: commit for commit in self.history.commits("HEAD")}
        for name, parents, subject, body, date, _files in COMMITS:
            if name != "island":
                self.assertEqual(
                    (got[name].parents, got[name].subject, got[name].body, got[name].author_date),
                    (tuple(self.sha[p] for p in parents), subject, body, date))

    def test_ranges(self):
        every = self.names(self.history.commits("HEAD"))
        self.assertEqual((every[0], every[-1], sorted(every)), ("merge", "root", ["main", "merge", "root", "side"]))
        self.assertEqual(self.names(self.history.commits("%(root)s..%(main)s" % self.sha)), ["main"])
        self.assertEqual(self.names(self.history.commits("%(main)s..%(merge)s" % self.sha)), ["merge", "side"])
        self.assertEqual(self.history.commits("%(main)s..%(root)s" % self.sha), [])

    def test_changed(self):
        self.assertEqual(self.history.changed(self.sha["root"], self.sha["main"]), [
            Change(status="A", path="caf\u00e9.txt"), Change(status="D", path="gone.txt"),
            Change(status="M", path="keep.txt"),
            Change(status="R", path="new name.txt", old_path="old name.txt")])
        self.assertEqual(self.history.changed("HEAD", "HEAD"), [])

    def test_blob(self):
        self.assertEqual(self.history.blob(self.sha["root"], "keep.txt"), b"k\n")
        self.assertEqual(self.history.blob("HEAD", "caf\u00e9.txt"), b"c\n")
        self.assertIsNone(self.history.blob("HEAD", "gone.txt"))
        self.assertIsNone(self.history.blob("HEAD", "k*"))

    def test_ancestry(self):
        sha = self.sha
        self.assertEqual(self.history.merge_base(sha["main"], sha["side"]), sha["root"])
        self.assertIsNone(self.history.merge_base(sha["main"], sha["island"]))
        self.assertEqual([self.history.is_ancestor(sha[a], sha[b]) for a, b in
                          (("root", "merge"), ("side", "merge"), ("main", "main"), ("main", "side"), ("merge", "root"))],
                         [True, True, True, False, False])

    def test_tree(self):
        tree = self.history.tree(self.sha["side"])
        self.addCleanup(tree.close)
        self.assertEqual(tree.paths(), ["gone.txt", "keep.txt", "old name.txt", "side.txt"])
        self.assertEqual(tree.read_bytes("side.txt"), b"s\n")

    def test_an_unknown_revision_raises(self):
        bad = "no-such-revision"
        for ask in (lambda: self.history.commits(bad), lambda: self.history.commits("HEAD.." + bad),
                    lambda: self.history.changed("HEAD", bad), lambda: self.history.blob(bad, "keep.txt"),
                    lambda: self.history.merge_base("HEAD", bad), lambda: self.history.is_ancestor(bad, "HEAD"),
                    lambda: self.history.tree(bad)):
            with self.assertRaises(HistoryError) as caught:
                ask()
            self.assertIn(bad, str(caught.exception))
