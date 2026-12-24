"""A set of files read by relative path: on disk, at a git ref, or held in memory.

Extending: add a method to Tree with a default that raises NotImplementedError naming it, then to each tree here.
A tree written elsewhere proves itself by inheriting ai_dlc.tests.contracts.TreeContract with one make() factory.
"""
import os
import re
from typing import Dict, Iterable, List, Mapping, Optional, Tuple, Union

from ai_dlc.runner import Runner, SubprocessRunner

GIT_LOCATION_VARS = ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY")


class TreeError(Exception):
    """A path that is not there, or a tree that could not be read. Never an empty answer."""


def git_env() -> Dict[str, str]:
    """The environment without the variables a git hook exports: they would point git at the hook's repository."""
    return {k: v for k, v in os.environ.items() if k not in GIT_LOCATION_VARS}


def _checked(path: str) -> str:
    if not path or path.startswith("/") or any(part in ("", ".", "..") for part in path.split("/")):
        raise TreeError("not a relative file path: %r" % path)
    return path


class Tree:
    """Files only. A symbolic link is a file whose content is its target, as git stores it."""

    def paths(self, prefix: str = "") -> List[str]:
        """Every file whose path starts with the text prefix, sorted, relative, with /."""
        raise NotImplementedError("Tree.paths")

    def exists(self, path: str) -> bool:
        """Whether path is a file, or a directory with a file under it."""
        raise NotImplementedError("Tree.exists")

    def read_bytes(self, path: str) -> bytes:
        raise NotImplementedError("Tree.read_bytes")

    def is_executable(self, path: str) -> bool:
        raise NotImplementedError("Tree.is_executable")

    def read_text(self, path: str) -> str:
        """The file as UTF-8, line ends untouched. Bytes that are not UTF-8 raise TreeError."""
        data = self.read_bytes(path)
        try:
            return data.decode("utf-8")
        except UnicodeDecodeError as error:
            raise TreeError("%s is not UTF-8: %s" % (path, error)) from error

    def close(self) -> None:
        """Release what the tree holds open. Safe to call twice."""

    def __enter__(self):
        return self

    def __exit__(self, *_exc):
        self.close()


class DiskTree(Tree):
    """The files under root, less anything named .git. The listing is taken afresh at every call. A name is held only
    in the spelling its directory lists, on a disk that ignores case too."""

    def __init__(self, root: str):
        if not os.path.isdir(root):
            raise TreeError("no directory %s" % root)
        self.root = root
        self._tracked: Optional[List[str]] = None

    @classmethod
    def tracked(cls, root: str, runner: Optional[Runner] = None) -> "DiskTree":
        """Only the files git tracks under root, listed now; a tracked file deleted from disk is left out."""
        tree = cls(root)
        argv = ("git", "-C", root, "ls-files", "-z")
        done = (runner or SubprocessRunner()).run(argv, env=git_env())
        if done.rc != 0:
            raise TreeError("%s exited %d: %s" % (" ".join(argv), done.rc, _text(done.stderr)))
        names = {os.fsdecode(name) for name in done.stdout.split(b"\0") if name}
        tree._tracked = sorted(name for name in names if tree._is_file(name))
        return tree

    def _full(self, path):
        return os.path.join(self.root, path)

    def _is_file(self, path):
        full = self._full(path)
        return os.path.islink(full) or os.path.isfile(full)

    def _walk(self, prefix):
        top = prefix.rpartition("/")[0]
        for base, dirs, files in os.walk(self._full(top) if top else self.root, onerror=_walk_failed):
            links = [d for d in dirs if os.path.islink(os.path.join(base, d))]
            dirs[:] = [d for d in dirs if d != ".git" and d not in links]
            rel = os.path.relpath(base, self.root)
            for name in files + links:
                path = name if rel == "." else "%s/%s" % (rel.replace(os.sep, "/"), name)
                if name != ".git" and self._is_file(path):
                    yield path

    def paths(self, prefix=""):
        if self._tracked is not None:
            return [p for p in self._tracked if p.startswith(prefix)]
        top = prefix.rpartition("/")[0]
        if top and not self._plain_dir(top):
            return []
        return sorted(p for p in self._walk(prefix) if p.startswith(prefix))

    def _plain_dir(self, path):
        """A directory reached through no link and no .git, which is what the listing walks into."""
        at = self.root
        for part in path.split("/"):
            if part in ("", ".", "..", ".git") or not _lists(at, part):
                return False
            at = os.path.join(at, part)
            if os.path.islink(at) or not os.path.isdir(at):
                return False
        return True

    def _holds(self, path):
        if self._tracked is not None:
            return path in self._tracked and self._is_file(path)
        parent, _, name = path.rpartition("/")
        return (name != ".git" and (not parent or self._plain_dir(parent))
                and _lists(self._full(parent) if parent else self.root, name) and self._is_file(path))

    def exists(self, path):
        return self._holds(_checked(path)) or bool(self.paths(path + "/"))

    def _found(self, path):
        if not self._holds(_checked(path)):
            raise TreeError("no file %s under %s" % (path, self.root))
        return self._full(path)

    def read_bytes(self, path):
        full = self._found(path)
        try:
            if os.path.islink(full):
                return os.fsencode(os.readlink(full))
            with open(full, "rb") as handle:
                return handle.read()
        except OSError as error:
            raise TreeError("cannot read %s: %s" % (full, error)) from error

    def is_executable(self, path):
        full = self._found(path)
        return not os.path.islink(full) and bool(os.stat(full).st_mode & 0o100)


def _lists(directory, name):
    try:
        return name in os.listdir(directory)
    except OSError as error:
        _walk_failed(error)


def _walk_failed(error):
    raise TreeError("cannot list %s: %s" % (error.filename, error))


def _text(data: bytes) -> str:
    return data.decode("utf-8", "replace").strip()


class GitTree(Tree):
    """The files of one ref; submodule entries are left out. Contents come from one cat-file process, started at the
    first read. It runs until close(): a tree that is never closed leaves it behind."""

    def __init__(self, repo: str, ref: str, runner: Optional[Runner] = None):
        self.repo = repo
        self.ref = ref
        self._runner = runner or SubprocessRunner()
        self._session = None
        self._closed = False
        if not repo:
            raise TreeError("no repository path was given")
        if not ref or ref.startswith("-"):
            raise TreeError("not a ref: %r" % ref)
        argv = ("git", "-C", repo, "ls-tree", "-r", "-z", "--full-tree", ref)
        done = self._runner.run(argv, env=git_env())
        if done.rc != 0:
            raise TreeError("%s exited %d: %s" % (" ".join(argv), done.rc, _text(done.stderr)))
        self._files: Dict[str, Tuple[str, str]] = {}
        for row in done.stdout.split(b"\0"):
            if row:
                head, _, name = row.partition(b"\t")
                mode, kind, sha = head.decode("ascii").split(" ")
                if kind == "blob":
                    self._files[os.fsdecode(name)] = (mode, sha)

    def paths(self, prefix=""):
        return sorted(p for p in self._files if p.startswith(prefix))

    def exists(self, path):
        return _checked(path) in self._files or any(p.startswith(path + "/") for p in self._files)

    def _found(self, path):
        if _checked(path) not in self._files:
            raise TreeError("no file %s at %s" % (path, self.ref))
        return self._files[path]

    def read_bytes(self, path):
        sha = self._found(path)[1]
        if self._closed:
            raise TreeError("the tree at %s is closed" % self.ref)
        if self._session is None:
            try:
                self._session = self._runner.start(("git", "-C", self.repo, "cat-file", "--batch"), env=git_env())
            except OSError as error:
                raise TreeError("cannot start git cat-file: %s" % error) from error
        head = self._session.ask(sha.encode("ascii") + b"\n")
        match = re.match(rb"([0-9a-f]+) blob ([0-9]+)\n\Z", head)
        if match is None or match.group(1).decode("ascii") != sha:
            raise TreeError("git cat-file --batch gave no blob for %s at %s: %s" % (path, self.ref, _text(head)))
        size = int(match.group(2))
        data = self._session.read(size + 1)
        if len(data) != size + 1:
            raise TreeError("git cat-file --batch stopped inside %s at %s" % (path, self.ref))
        return data[:size]

    def is_executable(self, path):
        return self._found(path)[0] == "100755"

    def close(self):
        self._closed = True
        if self._session is not None:
            self._session.close()
            self._session = None


class MemTree(Tree):
    """Files given literally: path -> bytes, or text stored as UTF-8."""

    def __init__(self, mapping: Mapping[str, Union[str, bytes]], executable: Iterable[str] = ()):
        self._files = {_checked(p): c.encode("utf-8") if isinstance(c, str) else bytes(c) for p, c in mapping.items()}
        self._executable = frozenset(executable)
        for path in self._executable:
            self._found(path)

    def paths(self, prefix=""):
        return sorted(p for p in self._files if p.startswith(prefix))

    def exists(self, path):
        return _checked(path) in self._files or any(p.startswith(path + "/") for p in self._files)

    def _found(self, path):
        if _checked(path) not in self._files:
            raise TreeError("no file %s in this tree" % path)
        return self._files[path]

    def read_bytes(self, path):
        return self._found(path)

    def is_executable(self, path):
        self._found(path)
        return path in self._executable
