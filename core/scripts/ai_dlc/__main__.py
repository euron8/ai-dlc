"""The one entry: python3 -I -B <scripts dir>/ai_dlc/__main__.py <name>|--unit-tests [args...]

<name> is a module of this package, or a subpackage, exposing main(argv) -> int. core/scripts/py-exec.sh starts it.
A module that cannot be imported, or whose main returns no exit status, is one line on stderr and status 2. What main
raises is left to Python: its traceback and status 1.
Old syntax only (see __init__.py).
"""
import os
import sys


def _package_parent():
    """The directory holding ai_dlc/, spelled as it was given: normalizing a path that crosses a link can name another."""
    path = __file__
    if not os.path.isabs(path):
        path = os.path.join(os.getcwd(), path)
    return os.path.dirname(os.path.dirname(path))


def _refuse(text):
    from ai_dlc import say
    say("ai-dlc: %s" % text)
    return 2


def _undiscovered(top):
    """The first test file discovery would pass over without a word."""
    outside = set()
    for base, dirs, files in os.walk(top):
        dirs.sort()
        if os.path.dirname(base) in outside or "__init__.py" not in files:
            outside.add(base)
        for name in sorted(files):
            if name.startswith("test_") and name.endswith(".py") and (base in outside or not name[:-3].isidentifier()):
                return os.path.join(base, name)
    return None


def _unit_tests(parent):
    import unittest

    class Counted(unittest.TextTestResult):
        passed = 0

        def addSuccess(self, test):
            super().addSuccess(test)
            self.passed += 1

    top = os.path.join(parent, "ai_dlc")
    missed = _undiscovered(top)
    if missed is not None:
        return _refuse("%s would not run: it needs a module's name, and an __init__.py in every directory above it" % missed)
    suite = unittest.TestLoader().discover(top, pattern="test_*.py", top_level_dir=parent)
    result = unittest.TextTestRunner(stream=sys.stderr or open(os.devnull, "w"), resultclass=Counted).run(suite)
    if result.testsRun == 0:
        return _refuse("no unit test was found under %s" % top)
    if not result.wasSuccessful():
        return 1
    if result.passed == 0:
        return _refuse("no unit test under %s passed: every one was skipped" % top)
    return 0


def _run(argv):
    # First, before any import that is not the standard library's: under -I the script's directory is not on sys.path.
    parent = _package_parent()
    sys.path.insert(0, parent)
    from ai_dlc import check_floor, say
    refusal = check_floor(sys.version_info)
    if refusal is not None:
        say(refusal)
        return 2
    import importlib
    import importlib.util
    import re
    name = argv[1] if len(argv) > 1 else ""
    if name == "--unit-tests":
        if len(argv) > 2:
            return _refuse("--unit-tests takes no argument")
        return _unit_tests(parent)
    if not re.match(r"[a-z_][a-z0-9_]*\Z", name):
        return _refuse("%r is not a module name" % name)
    if importlib.util.find_spec("ai_dlc." + name) is None:
        return _refuse("no module ai_dlc.%s" % name)
    try:
        module = importlib.import_module("ai_dlc." + name)
    except Exception as error:
        return _refuse("%s: %s: %s" % (name, type(error).__name__, " ".join(str(error).split())))
    if not callable(getattr(module, "main", None)):
        return _refuse("ai_dlc.%s has no main and cannot be run" % name)
    status = module.main(argv[2:])
    if not isinstance(status, int) or not 0 <= status <= 255:
        return _refuse("%s: main returned %.80r, not an exit status" % (name, status))
    return status


if __name__ == "__main__":
    sys.exit(_run(sys.argv))
