"""deps -- the package files a module loads, for the rule that gives a fixture its wrapper's files.

    ai_dlc_py <scripts dir> deps <module>...

prints one line a file, `<module><TAB><path below the scripts dir>`: ai_dlc/__init__.py and __main__.py, the module (a
subpackage named here whole, without its tests), and every package file those import, followed through. Imports are
read from the syntax tree, wherever in a file they stand. Not found by any reading of the source: a module imported by
a computed name, and a data file opened at run time.

Status 0, or 2 when a name is no module of the package or a file it reaches cannot be read or parsed: that module
prints no line of its own and gets one on stderr, `ai-dlc: deps: <module>: <why>`; the others are printed as usual.
The pre-push hook and hermetic-run.sh call this once for a batch of declarations and refuse a fixture whose module has
no line.
"""
import ast
import os
import re
import sys
from typing import Iterator, List

from ai_dlc import say


class DepsError(Exception):
    pass


def _resolve(package: str, dotted: str) -> List[str]:
    """The files, below the package, that importing the dotted name loads: each parent's __init__.py, then the module's
    file or its own __init__.py. A name with no file gives the parents only."""
    found = ["__init__.py"]
    parts = dotted.split(".")
    for depth, part in enumerate(parts):
        base = "/".join(parts[:depth + 1])
        if depth == len(parts) - 1 and os.path.isfile(os.path.join(package, base + ".py")):
            found.append(base + ".py")
        else:
            found.append(base + "/__init__.py")
    return [rel for rel in found if os.path.isfile(os.path.join(package, rel))]


def _imports(package: str, rel: str) -> Iterator[str]:
    """The dotted names below the package that the file imports."""
    path = os.path.join(package, rel)
    try:
        with open(path, encoding="utf-8") as handle:
            tree = ast.parse(handle.read(), path)
    except SyntaxError as error:
        raise DepsError("%s: line %s: %s" % (path, error.lineno, error.msg))
    except (OSError, ValueError) as error:
        raise DepsError("%s: %s" % (path, " ".join(str(error).split())))
    here = rel.split("/")[:-1]
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                if alias.name.startswith("ai_dlc."):
                    yield alias.name[len("ai_dlc."):]
        elif isinstance(node, ast.ImportFrom):
            named = node.module.split(".") if node.module else []
            if node.level == 0:
                if named[:1] != ["ai_dlc"]:
                    continue
                base = named[1:]
            elif node.level - 1 > len(here):
                continue
            else:
                base = here[:len(here) - (node.level - 1)] + named
            if base:
                yield ".".join(base)
            for alias in node.names:
                if alias.name != "*":
                    yield ".".join(base + [alias.name])


def _whole(package: str, name: str) -> Iterator[str]:
    """Every file of the subpackage but its tests."""
    for base, dirs, files in os.walk(os.path.join(package, name)):
        dirs[:] = sorted(d for d in dirs if d not in ("__pycache__", "tests"))
        for leaf in sorted(files):
            if leaf.endswith(".py") and not leaf.startswith("test_"):
                yield os.path.relpath(os.path.join(base, leaf), package).replace(os.sep, "/")


def files_for(package: str, module: str) -> List[str]:
    """The paths below the package directory that running the module loads, in the order found."""
    if not re.match(r"[a-z_][a-z0-9_]*\Z", module):
        raise DepsError("%r is not a module name" % module)
    order = []  # type: List[str]

    def add(rel: str) -> None:
        if rel not in order:
            order.append(rel)

    add("__init__.py")
    if os.path.isfile(os.path.join(package, "__main__.py")):
        add("__main__.py")
    own = [rel for rel in _resolve(package, module) if rel != "__init__.py"]
    if not own:
        raise DepsError("no module ai_dlc.%s" % module)
    for rel in own + list(_whole(package, module)):
        add(rel)
    at = 0
    while at < len(order):
        for dotted in _imports(package, order[at]):
            for rel in _resolve(package, dotted):
                add(rel)
        at += 1
    return order


def main(argv: List[str]) -> int:
    if not argv:
        say("ai-dlc: deps: usage: deps <module>...")
        return 2
    package = os.path.dirname(__file__)
    status = 0
    for module in argv:
        try:
            found = files_for(package, module)
        except DepsError as error:
            say("ai-dlc: deps: %s: %s" % (module, error))
            status = 2
            continue
        sys.stdout.write("".join("%s\tai_dlc/%s\n" % (module, rel) for rel in found))
    return status
