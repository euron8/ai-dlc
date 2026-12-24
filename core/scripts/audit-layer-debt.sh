#!/usr/bin/env bash
# audit-layer-debt.sh — the OPEN obligations the layer adjudications left behind.
#
# The report's logic, and the reasons for each of its rules, are in ai_dlc/audit_layer_debt.py beside this file. This
# wrapper finds the package and starts it; it decides nothing about the report.
#
# Usage: audit-layer-debt.sh [--register <file>] [--json]
# Exit:  0 report produced (with or without findings) · 2 no register, usage, or no usable Python

ald_main() {
  local d
  case "${BASH_SOURCE[0]}" in */*) d="${BASH_SOURCE[0]%/*}" ;; *) d=. ;; esac
  { [ -f "$d/py-exec.sh" ] && [ -f "$d/ai_dlc/__main__.py" ]; } || d="${AI_DLC_PY_HOME:-}"
  { [ -n "$d" ] && [ -f "$d/py-exec.sh" ] && [ -f "$d/ai_dlc/__main__.py" ]; } || {
    echo "audit-layer-debt.sh: no py-exec.sh and ai_dlc/ beside this script and AI_DLC_PY_HOME names none" >&2; return 2; }
  . "$d/py-exec.sh"; ai_dlc_py "$d" audit_layer_debt "$@"
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ald_main "$@"
