"""Starting other programs. Code takes a Runner, so a test can answer for the program.

Result is constructed by keyword; new fields get defaults. A method added to Runner later gets a default that raises
NotImplementedError naming it.
"""
import subprocess
import tempfile
from dataclasses import dataclass
from typing import Any, Callable, List, Mapping, Optional, Sequence, Tuple, Union


@dataclass(frozen=True)
class Result:
    rc: int
    stdout: bytes = b""
    stderr: bytes = b""


@dataclass(frozen=True)
class Call:
    argv: Tuple[str, ...]
    cwd: Optional[str] = None
    env: Optional[Mapping[str, str]] = None
    stdin: Optional[bytes] = None


class Session:
    """A program kept running and asked repeatedly. close() ends it and returns its Result (stdout already read)."""

    def ask(self, line: bytes) -> bytes:
        """Write line, return the first line of the answer; b"" when the program is gone."""
        raise NotImplementedError("Session.ask")

    def read(self, size: int) -> bytes:
        raise NotImplementedError("Session.read")

    def close(self) -> Result:
        raise NotImplementedError("Session.close")


class Runner:
    def run(self, argv: Sequence[str], cwd: Optional[str] = None, env: Optional[Mapping[str, str]] = None,
            stdin: Optional[bytes] = None) -> Result:
        """Run to the end. env replaces the environment; stdin None is an empty input. An absent program is rc 127."""
        raise NotImplementedError("Runner.run")

    def start(self, argv: Sequence[str], cwd: Optional[str] = None,
              env: Optional[Mapping[str, str]] = None) -> Session:
        """Start a program that answers one line at a time."""
        raise NotImplementedError("Runner.start")


class _Process(Session):
    def __init__(self, argv, cwd, env):
        self._err = tempfile.TemporaryFile()
        try:
            self._proc = subprocess.Popen(list(argv), cwd=cwd, env=env, stdin=subprocess.PIPE,
                                          stdout=subprocess.PIPE, stderr=self._err)
        except OSError:
            self._err.close()
            raise
        self._result: Optional[Result] = None

    def ask(self, line):
        try:
            self._proc.stdin.write(line)
            self._proc.stdin.flush()
        except (BrokenPipeError, ValueError):
            return b""
        return self._proc.stdout.readline()

    def read(self, size):
        return self._proc.stdout.read(size)

    def close(self):
        if self._result is None:
            try:
                self._proc.stdin.close()
            except BrokenPipeError:
                pass
            self._proc.stdout.close()
            rc = self._proc.wait()
            self._err.seek(0)
            self._result = Result(rc=rc, stderr=self._err.read())
            self._err.close()
        return self._result


class SubprocessRunner(Runner):
    def run(self, argv, cwd=None, env=None, stdin=None):
        try:
            done = subprocess.run(list(argv), cwd=cwd, env=env, input=stdin if stdin is not None else b"",
                                  stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        except OSError as error:
            return Result(rc=127, stderr=str(error).encode("utf-8", "replace"))
        return Result(rc=done.returncode, stdout=done.stdout, stderr=done.stderr)

    def start(self, argv, cwd=None, env=None):
        return _Process(argv, cwd, env)


class _FakeSession(Session):
    def __init__(self, result):
        self._result = result
        self._rest = result.stdout

    def ask(self, line):
        first, newline, self._rest = self._rest.partition(b"\n")
        return first + newline

    def read(self, size):
        out, self._rest = self._rest[:size], self._rest[size:]
        return out

    def close(self):
        return self._result


class FakeRunner(Runner):
    """Answers from a table (argv tuple -> Result) or a callable taking the Call. Every call is kept in .calls."""

    def __init__(self, answers: Union[Mapping[Tuple[str, ...], Result], Callable[[Call], Result]]):
        self._answers: Any = answers
        self.calls: List[Call] = []

    def _answer(self, call):
        self.calls.append(call)
        if callable(self._answers):
            return self._answers(call)
        if call.argv not in self._answers:
            raise AssertionError("FakeRunner has no answer for %r" % (call.argv,))
        return self._answers[call.argv]

    def run(self, argv, cwd=None, env=None, stdin=None):
        return self._answer(Call(argv=tuple(argv), cwd=cwd, env=env, stdin=stdin))

    def start(self, argv, cwd=None, env=None):
        return _FakeSession(self._answer(Call(argv=tuple(argv), cwd=cwd, env=env)))
