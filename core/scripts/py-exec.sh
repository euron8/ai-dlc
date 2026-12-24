#!/usr/bin/env bash
# py-exec.sh -- the one way a core script starts its Python. Sourced; defines ai_dlc_py and runs nothing.
#
#   ai_dlc_py <scripts dir> <name> [args...]      run main() of the module or subpackage ai_dlc/<name>
#   ai_dlc_py <scripts dir> --unit-tests          run every unit test in the package
#
# Its status is the program's own. Status 2, with one line on stderr: <scripts dir> has no ai_dlc/, or PATH has no
# python3 that can be executed. ai_dlc/ refuses a Python below 3.9 the same way. Status 126 is the shell's word for a
# python3 it could not start, and is given as 2 with that line after the shell's own.
# A crash inside the module's main is its own traceback and status 1; a module that cannot be imported, or whose main
# returns no exit status, is one line and status 2.
#
# THE WRAPPER FORM. A script whose logic is in the package keeps this and nothing else (<x> is its name, <x_main> its
# function, <module> its name in the package):
#
#   <x_main>() {
#     local d
#     case "${BASH_SOURCE[0]}" in */*) d="${BASH_SOURCE[0]%/*}" ;; *) d=. ;; esac
#     { [ -f "$d/py-exec.sh" ] && [ -f "$d/ai_dlc/__main__.py" ]; } || d="${AI_DLC_PY_HOME:-}"
#     { [ -n "$d" ] && [ -f "$d/py-exec.sh" ] && [ -f "$d/ai_dlc/__main__.py" ]; } || {
#       echo "<x>.sh: no py-exec.sh and ai_dlc/ beside this script and AI_DLC_PY_HOME names none" >&2; return 2; }
#     . "$d/py-exec.sh"; ai_dlc_py "$d" <module> "$@"
#   }
#   [ "${BASH_SOURCE[0]}" = "$0" ] || return 0
#   <x_main> "$@"
#
# THE CALL IS SPELLED ONE WAY, in any script that calls this launcher, a wrapper or not: `ai_dlc_py "$d" <module>`, the
# directory in a variable named d inside double quotes, one space each side of it, the module a bare lowercase word, on
# a line that is not a comment. From every call so spelled the pre-push hook and hermetic-run.sh give a fixture that
# declares the script by a file line this launcher, python3 and the package files those modules import, which the
# package lists itself (ai_dlc/deps.py). A call spelled any other way gives the fixture none of them.
#
# AI_DLC_PY_HOME is for a copy of a wrapper made without the package; fixtures set it through fx_py_home
# (fixtures/lib/py-home.sh). KNOWN LIMIT: a fixture that copies a wrapper without the package and alters the copy still
# runs the unaltered package through that setting, and reads green.
# A wrapper reached through a symlink to the script FILE looks for the package beside the link, so it prints the refusal
# line and returns 2 where the shell script it replaced ran. A symlinked directory is fine. Intended.

ai_dlc_py() {
  local d="$1" py="" rc=0 why=""; shift
  # Named through $PWD, so the package sees a link in the path as the shell does.
  case "$d" in /*) ;; *) d="$PWD/$d" ;; esac
  if [ ! -f "$d/ai_dlc/__main__.py" ]; then why="py-exec.sh: no $d/ai_dlc/__main__.py"
  else
    py="$(command -v python3 2>/dev/null)" || py=""
    # With nothing executable of that name on PATH, bash 3.2 names a file it cannot run.
    case "$py" in "") rc=126 ;; */*) [ -x "$py" ] || rc=126 ;; esac
    # In ( ): bash 3.2 can read a plain child's status as an earlier child's when the process number is reused, so a
    # script that loads this file after running a command could read a failing Python as 0. No `exec` inside: with
    # it a python3 the shell cannot start gives 1, not 126.
    [ "$rc" -ne 0 ] || ( python3 -I -B "$d/ai_dlc/__main__.py" "$@" ) || rc=$?
    [ "$rc" -ne 126 ] || why="py-exec.sh: no python3 on PATH; ai-dlc needs Python 3.9 or newer"
  fi
  [ -n "$why" ] || return "$rc"
  # A closed stderr loses the line, never the status, under set -e too.
  echo "$why" >&2 || :
  return 2
}
