"""Which project a script was started for: the order and the markers of the shell scripts' own root block
(core/scripts/gate-run.sh). Standard library and the package's own __init__ only.
"""
import os
import sys
from typing import Mapping, Optional

from ai_dlc import say


def scripts_dir() -> str:
    """The directory holding this package, named as it was reached: a link in the path stays in it."""
    path = __file__ if os.path.isabs(__file__) else os.path.join(logical_cwd(), __file__)
    return _as_cd(os.path.dirname(os.path.dirname(path)))


def _as_cd(path: str) -> str:
    """The name the shell's `cd <path> && pwd` prints: dots removed from the text, or the real path where that names
    nothing."""
    plain = os.path.normpath(path)
    return plain if os.path.isdir(plain) else os.path.realpath(path)


def logical_cwd(env: Optional[Mapping[str, str]] = None) -> str:
    """The working directory as the shell's `pwd` prints it: $PWD exactly as written where it is absolute and names this
    directory, else the real path; "" where the directory is gone, from which nothing resolves."""
    pwd = (os.environ if env is None else env).get("PWD", "")
    try:
        real = os.getcwd()
    except OSError:
        return ""
    try:
        return pwd if pwd.startswith("/") and os.path.samefile(pwd, real) else real
    except OSError:
        return real


def _walk_up(path: str) -> Optional[str]:
    while path not in ("", "/", "//", "."):
        if (os.path.exists(path + "/.git") or os.path.isdir(path + "/.claude")
                or os.path.isdir(path + "/core/skills/ai-dlc")):
            return path
        path = os.path.dirname(path)
    return None


def resolve(script_dir: Optional[str] = None, env: Optional[Mapping[str, str]] = None,
            cwd: Optional[str] = None) -> Optional[str]:
    """AI_DLC_PROJECT_ROOT; the walk up from the scripts directory; CLAUDE_PROJECT_DIR; the walk up from the working
    directory; None. A value from the environment is returned as it is written."""
    env = os.environ if env is None else env
    return (env.get("AI_DLC_PROJECT_ROOT") or _walk_up(script_dir or scripts_dir())
            or env.get("CLAUDE_PROJECT_DIR") or _walk_up(cwd or logical_cwd(env)))


def require(script_dir: Optional[str] = None, env: Optional[Mapping[str, str]] = None,
            cwd: Optional[str] = None) -> str:
    """resolve(), or the shell block's refusal on stderr and exit 2."""
    found = resolve(script_dir, env, cwd)
    if found is None:
        say("ERROR: cannot resolve the project root from %s (no .git or\n"
            "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." % (script_dir or scripts_dir()))
        sys.exit(2)
    return found
