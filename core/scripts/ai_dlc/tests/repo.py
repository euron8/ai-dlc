"""A small real repository for a test, built through SubprocessRunner with a fixed identity."""
import os

from ai_dlc.runner import SubprocessRunner
from ai_dlc.tree import git_env


class Repo:
    def __init__(self, path):
        self.path = path
        self.git("init", "-q")

    def git(self, *args, date="2026-01-01T00:00:00+00:00"):
        env = git_env()
        env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1", GIT_AUTHOR_NAME="t", GIT_COMMITTER_NAME="t",
                   GIT_AUTHOR_EMAIL="t@example.invalid", GIT_COMMITTER_EMAIL="t@example.invalid",
                   GIT_AUTHOR_DATE=date, GIT_COMMITTER_DATE=date)
        done = SubprocessRunner().run(("git", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "-C", self.path) + args,
                                      env=env)
        if done.rc != 0:
            raise AssertionError("git %s exited %d: %s" % (" ".join(args), done.rc, done.stderr.decode("utf-8", "replace")))
        return done.stdout.decode("utf-8").strip()

    def write(self, files, executable=()):
        write(self.path, files, executable)

    def commit(self, files, parents, message, date, executable=()):
        """Commit exactly files, whatever the work tree held, with the given parents. Prints nothing; returns the sha."""
        for name in self.git("ls-files", "-z").split("\0"):
            if name:
                os.unlink(os.path.join(self.path, name))
        self.write(files, executable)
        self.git("add", "-A")
        tree = self.git("write-tree")
        flags = [word for parent in parents for word in ("-p", parent)]
        return self.git("commit-tree", tree, *flags, "-m", message, date=date)


def write(root, files, executable=()):
    for path, content in files.items():
        full = os.path.join(root, path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "wb") as handle:
            handle.write(content.encode("utf-8") if isinstance(content, str) else content)
        os.chmod(full, 0o755 if path in executable else 0o644)
