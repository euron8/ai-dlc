"""The ai-dlc package. Python 3.9 or newer, standard library only.

This file and __main__.py are read by any Python 3 before the floor is checked, so both keep to old syntax: no
f-string, no annotation, no walrus.
"""
import sys

FLOOR = (3, 9)


def check_floor(version_info):
    """The one-line refusal for an interpreter below FLOOR, or None. version_info is sys.version_info or a tuple."""
    if tuple(version_info[:2]) >= FLOOR:
        return None
    return "ai-dlc: needs Python %d.%d or newer; this is %s %s" % (
        FLOOR[0], FLOOR[1], sys.executable or "python3", ".".join(str(p) for p in version_info[:3]))


def say(text):
    """One line on stderr. Where stderr is closed or cannot be written the line is lost, and the caller's status stands."""
    try:
        if sys.stderr is not None:
            sys.stderr.write(text + "\n")
            sys.stderr.flush()
    except (OSError, ValueError):
        # Left in place, the text still held would fail again at exit and change the status.
        sys.stderr = None
