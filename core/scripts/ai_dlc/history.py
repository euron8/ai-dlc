"""The commits of a repository: read from git, or given literally.

Extending: add a method to History with a default that raises NotImplementedError naming it, then to each one here;
build Commit and Change by keyword and give a new field a default. A history written elsewhere proves itself by
inheriting ai_dlc.tests.contracts.HistoryContract with one make() factory.
"""
import datetime
import os
from dataclasses import dataclass
from typing import Dict, List, Mapping, Optional, Sequence, Tuple, Union

from ai_dlc.runner import Runner, SubprocessRunner
from ai_dlc.tree import GitTree, MemTree, Tree, TreeError, git_env


class HistoryError(Exception):
    """A question git, or the literal history, could not answer. Never an empty answer."""

    def __init__(self, message: str, argv: Sequence[str] = (), stderr: str = ""):
        super().__init__(message)
        self.argv = tuple(argv)
        self.stderr = stderr


@dataclass(frozen=True)
class Commit:
    sha: str
    parents: Tuple[str, ...] = ()
    subject: str = ""
    body: str = ""
    author_date: str = ""


@dataclass(frozen=True)
class Change:
    """status is one letter: A added, D deleted, M modified, T type changed, R renamed (old_path is the old name)."""
    status: str
    path: str
    old_path: Optional[str] = None


class History:
    def commits(self, rev_range: str) -> List[Commit]:
        """The commits of <a>..<b>, or of everything reachable from <b>; a child always comes before its parents.

        body has no trailing newline; author_date is ISO 8601 with a numeric offset."""
        raise NotImplementedError("History.commits")

    def changed(self, base: str, tip: str) -> List[Change]:
        """What differs between two trees, renames detected, sorted by path."""
        raise NotImplementedError("History.changed")

    def blob(self, ref: str, path: str) -> Optional[bytes]:
        """The file's content at ref, or None when that ref has no such file. An unknown ref raises HistoryError."""
        raise NotImplementedError("History.blob")

    def merge_base(self, a: str, b: str) -> Optional[str]:
        """A best common ancestor, or None when the two share none."""
        raise NotImplementedError("History.merge_base")

    def is_ancestor(self, a: str, b: str) -> bool:
        """Whether a is b or an ancestor of b."""
        raise NotImplementedError("History.is_ancestor")

    def tree(self, ref: str) -> Tree:
        """The files at ref. The caller closes it."""
        raise NotImplementedError("History.tree")


class GitHistory(History):
    _FIELDS = "%H%x00%P%x00%s%x00%b%x00%ad"

    def __init__(self, repo: str, runner: Optional[Runner] = None):
        if not repo:
            raise HistoryError("no repository path was given")
        self.repo = repo
        self._runner = runner or SubprocessRunner()

    def _git(self, *args, ok=(0,)):
        argv = ("git", "-C", self.repo) + args
        done = self._runner.run(argv, env=git_env())
        if done.rc not in ok:
            stderr = done.stderr.decode("utf-8", "replace")
            raise HistoryError("%s exited %d: %s" % (" ".join(argv), done.rc, stderr.strip()), argv, stderr)
        return done

    @staticmethod
    def _rev(rev):
        if not rev or rev[0] in "-^" or "\0" in rev:
            raise HistoryError("not a revision: %r" % rev)
        return rev

    def commits(self, rev_range):
        # git log answers a tree, a blob or a negated revision with no commit and status 0.
        if ":" in self._rev(rev_range):
            raise HistoryError("not a revision of commits: %r" % rev_range)
        base, dots, tip = rev_range.partition("..")
        for end in (base, tip) if dots else (base,):
            self._git("rev-parse", "--verify", self._rev(end or "HEAD") + "^{commit}")
        out = self._git("log", "-z", "--topo-order", "--no-show-signature", "--no-color", "--no-notes",
                        "--encoding=UTF-8", "--date=raw", "--format=tformat:" + self._FIELDS,
                        rev_range, "--").stdout.decode("utf-8", "surrogateescape")
        fields = out.split("\0")
        if fields.pop() != "" or len(fields) % 5:
            raise HistoryError("git log answered %d fields, not five a commit" % len(fields))
        return [Commit(sha=fields[i], parents=tuple(fields[i + 1].split()), subject=fields[i + 2],
                       body=fields[i + 3].rstrip("\n"), author_date=_iso(fields[i + 4]))
                for i in range(0, len(fields), 5)]

    def changed(self, base, tip):
        out = self._git("diff-tree", "-r", "-z", "-M", "-l0", "--name-status", "--no-ext-diff",
                        self._rev(base), self._rev(tip), "--").stdout
        fields = [os.fsdecode(f) for f in out.split(b"\0")]
        if fields.pop() != "":
            raise HistoryError("git diff-tree answered an unfinished row")
        found, at = [], 0
        while at < len(fields):
            status = fields[at][:1]
            if status in ("R", "C"):
                found.append(Change(status=status, path=fields[at + 2], old_path=fields[at + 1]))
                at += 3
            else:
                found.append(Change(status=status, path=fields[at + 1]))
                at += 2
        return sorted(found, key=lambda c: c.path)

    def blob(self, ref, path):
        if "\0" in path:
            raise HistoryError("not a file path: %r" % path)
        rows = self._git("--literal-pathspecs", "ls-tree", "-z", "--full-tree", self._rev(ref), "--", path).stdout
        for row in rows.split(b"\0"):
            head, _, name = row.partition(b"\t")
            if name == os.fsencode(path) and head.split(b" ")[1] == b"blob":
                return self._git("cat-file", "blob", head.split(b" ")[2].decode("ascii")).stdout
        return None

    def merge_base(self, a, b):
        done = self._git("merge-base", self._rev(a), self._rev(b), ok=(0, 1))
        return done.stdout.decode("ascii").strip() or None

    def is_ancestor(self, a, b):
        return self._git("merge-base", "--is-ancestor", self._rev(a), self._rev(b), ok=(0, 1)).rc == 0

    def tree(self, ref):
        try:
            return GitTree(self.repo, ref, self._runner)
        except TreeError as error:
            raise HistoryError(str(error), ("git", "-C", self.repo, "ls-tree", ref), str(error)) from error


def _iso(raw: str) -> str:
    """git's raw date, `<seconds> <+hhmm>`, as ISO 8601: git's own ISO spelling of UTC differs between versions."""
    seconds, zone = raw.split(" ")
    offset = datetime.timedelta(hours=int(zone[1:3]), minutes=int(zone[3:5]))
    where = datetime.timezone(-offset if zone[0] == "-" else offset)
    return datetime.datetime.fromtimestamp(int(seconds), where).isoformat()


class MemHistory(History):
    """Commits given oldest first, each with its whole tree (path -> content). A rename is one content that moved.

    A revision is a sha, a name in refs, or HEAD, the last commit given."""

    def __init__(self, commits: Sequence[Tuple[Commit, Mapping[str, Union[str, bytes]]]],
                 refs: Optional[Mapping[str, str]] = None):
        self._order = [commit for commit, _files in commits]
        self._commits = {commit.sha: commit for commit in self._order}
        self._trees = {commit.sha: MemTree(files) for commit, files in commits}
        self._refs: Dict[str, str] = dict(refs or {})
        if self._order:
            self._refs.setdefault("HEAD", self._order[-1].sha)
        seen: set = set()
        for commit in self._order:
            if not seen.issuperset(commit.parents):
                raise HistoryError("%s comes before one of its parents" % commit.sha)
            seen.add(commit.sha)

    def _sha(self, rev):
        sha = self._refs.get(rev, rev)
        if sha not in self._commits:
            raise HistoryError("no revision %r in this history" % rev, stderr="unknown revision %s" % rev)
        return sha

    def _reach(self, rev):
        seen, todo = set(), [self._sha(rev)]
        while todo:
            sha = todo.pop()
            if sha not in seen:
                seen.add(sha)
                todo.extend(self._commits[sha].parents)
        return seen

    def commits(self, rev_range):
        base, dots, tip = rev_range.partition("..")
        if tip.startswith("."):
            raise HistoryError("a three-dot range is not supported: %r" % rev_range)
        wanted = self._reach((tip or "HEAD") if dots else base)
        if dots:
            wanted -= self._reach(base or "HEAD")
        return [commit for commit in reversed(self._order) if commit.sha in wanted]

    def changed(self, base, tip):
        old, new = self._trees[self._sha(base)], self._trees[self._sha(tip)]
        before, after = set(old.paths()), set(new.paths())
        found = [Change(status="M", path=p) for p in before & after if old.read_bytes(p) != new.read_bytes(p)]
        gone = {}
        for path in sorted(before - after, reverse=True):
            gone.setdefault(old.read_bytes(path), []).append(path)
        for path in sorted(after - before):
            source = gone.get(new.read_bytes(path))
            if source:
                found.append(Change(status="R", path=path, old_path=source.pop()))
            else:
                found.append(Change(status="A", path=path))
        found.extend(Change(status="D", path=p) for paths in gone.values() for p in paths)
        return sorted(found, key=lambda c: c.path)

    def blob(self, ref, path):
        tree = self._trees[self._sha(ref)]
        return tree.read_bytes(path) if path in tree.paths() else None

    def merge_base(self, a, b):
        shared = self._reach(a) & self._reach(b)
        return next((commit.sha for commit in reversed(self._order) if commit.sha in shared), None)

    def is_ancestor(self, a, b):
        return self._sha(a) in self._reach(b)

    def tree(self, ref):
        return self._trees[self._sha(ref)]
