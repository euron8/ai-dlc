# shellcheck shell=bash
# core/fixtures/lib/py-home.sh -- where a wrapper copied without its Python package finds that package.
#
# fx_py_home <fixture dir>   exports AI_DLC_PY_HOME, the scripts directory of the tree the fixture runs in; status 1 and
#                            one line on stderr, nothing exported, when that directory lacks py-exec.sh or the package.
#
# Source lib/layout.sh first, and call this after the fixture's own AI_DLC_* unset loop, which would drop it.
fx_py_home() {
  local r d
  r="$(cd "$1/../../.." 2>/dev/null && pwd)" || { echo "fx_py_home: no tree above $1" >&2; return 1; }
  if fx_dist_layout "$1"; then d="$r/core/scripts"; else d="$r/scripts/ai-dlc"; fi
  { [ -f "$d/py-exec.sh" ] && [ -f "$d/ai_dlc/__main__.py" ]; } || {
    echo "fx_py_home: $d lacks py-exec.sh or ai_dlc/__main__.py" >&2; return 1; }
  export AI_DLC_PY_HOME="$d"
}
